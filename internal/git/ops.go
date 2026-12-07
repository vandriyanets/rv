package git

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Status returns modified and staged tracked files (a "dirty tree").
// Untracked files do not count. Paths are relative to the repository
// root.
func (r Runner) Status(ctx context.Context) ([]string, error) {
	out, err := r.Run(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=no")
	if err != nil {
		return nil, err
	}
	entries := splitNUL(out)
	files := make([]string, 0, len(entries))
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		files = append(files, e[3:])
		if e[0] == 'R' || e[0] == 'C' {
			i++ // the next record is the old path
		}
	}
	return files, nil
}

// Files is the list of project files (TREE-01).
type Files struct {
	Paths      []string        // sorted, unique, without files deleted from disk
	Submodules map[string]bool // submodule paths
	Tracked    int             // number of tracked files (ENV-07)
}

// ListFiles returns tracked and non-ignored untracked files relative to
// Runner.Dir. Files deleted from disk are left out.
func (r Runner) ListFiles(ctx context.Context) (Files, error) {
	var (
		wg                   sync.WaitGroup
		staged, others, gone []byte
		errS, errO, errD     error
	)
	wg.Add(3)
	go func() { defer wg.Done(); staged, errS = r.Run(ctx, "ls-files", "-z", "--stage") }()
	go func() {
		defer wg.Done()
		others, errO = r.Run(ctx, "ls-files", "-z", "--others", "--exclude-standard")
	}()
	go func() { defer wg.Done(); gone, errD = r.Run(ctx, "ls-files", "-z", "--deleted") }()
	wg.Wait()
	if err := errors.Join(errS, errO, errD); err != nil {
		return Files{}, err
	}

	deleted := map[string]bool{}
	for _, p := range splitNUL(gone) {
		deleted[p] = true
	}
	f := Files{Submodules: map[string]bool{}}
	seen := map[string]bool{}
	// --stage format: "<mode> <object> <stage>\t<path>".
	for _, e := range splitNUL(staged) {
		meta, path, ok := strings.Cut(e, "\t")
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		f.Tracked++
		if deleted[path] {
			continue
		}
		if strings.HasPrefix(meta, "160000 ") {
			f.Submodules[path] = true
		}
		f.Paths = append(f.Paths, path)
	}
	for _, p := range splitNUL(others) {
		if !seen[p] {
			seen[p] = true
			f.Paths = append(f.Paths, p)
		}
	}
	sort.Strings(f.Paths)
	return f, nil
}

// Branch is a local or remote branch (BR-01).
type Branch struct {
	Remote  string // empty for a local branch
	Short   string // name without the remote
	Current bool
	Time    time.Time
	Subject string
}

// Name is the display name: "main" or "origin/feature".
func (b Branch) Name() string {
	if b.Remote == "" {
		return b.Short
	}
	return b.Remote + "/" + b.Short
}

// Branches returns branches by last commit date, newest first. A remote
// branch that has a local branch with the same name is skipped (BR-02).
func (r Runner) Branches(ctx context.Context) ([]Branch, error) {
	out, err := r.Run(ctx, "for-each-ref", "--sort=-committerdate",
		"--format=%(refname)%00%(committerdate:unix)%00%(HEAD)%00%(contents:subject)%00",
		"refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	tok := strings.Split(string(out), "\x00")
	var all []Branch
	local := map[string]bool{}
	for i := 0; i+3 < len(tok); i += 4 {
		ref := strings.TrimLeft(tok[i], "\n")
		var b Branch
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			b.Short = strings.TrimPrefix(ref, "refs/heads/")
			local[b.Short] = true
		case strings.HasPrefix(ref, "refs/remotes/"):
			remote, short, ok := strings.Cut(strings.TrimPrefix(ref, "refs/remotes/"), "/")
			if !ok || short == "HEAD" {
				continue
			}
			b.Remote, b.Short = remote, short
		default:
			continue
		}
		if sec, err := strconv.ParseInt(tok[i+1], 10, 64); err == nil {
			b.Time = time.Unix(sec, 0)
		}
		b.Current = tok[i+2] == "*"
		b.Subject = strings.ReplaceAll(strings.TrimSpace(tok[i+3]), "\n", " ")
		all = append(all, b)
	}
	branches := all[:0]
	for _, b := range all {
		if b.Remote != "" && local[b.Short] {
			continue
		}
		branches = append(branches, b)
	}
	return branches, nil
}

// DirtyError means the switch was refused: the tree has changes (BR-04).
type DirtyError struct {
	Files []string
}

func (e *DirtyError) Error() string {
	return fmt.Sprintf("modified files: %d", len(e.Files))
}

// Switch switches the working tree to a branch (BR-03, BR-05). The tree is
// checked for changes right before the command.
func (r Runner) Switch(ctx context.Context, b Branch) error {
	files, err := r.Status(ctx)
	if err != nil {
		return err
	}
	if len(files) > 0 {
		return &DirtyError{Files: files}
	}
	if b.Remote == "" {
		_, err = r.Run(ctx, "switch", b.Short)
	} else {
		_, err = r.Run(ctx, "switch", "--track", b.Name())
	}
	return err
}

// HasCommits reports whether the repository has commits.
func (r Runner) HasCommits(ctx context.Context) (bool, error) {
	_, err := r.Run(ctx, "rev-parse", "--verify", "-q", "HEAD")
	var gerr *Error
	if errors.As(err, &gerr) && gerr.ExitCode == 1 {
		return false, nil
	}
	return err == nil, err
}

// RecentFiles returns files from the last n non-merge commits of HEAD that
// touched Runner.Dir, in git log order, without duplicates (FILT-02).
// Paths are relative to Runner.Dir. The caller checks that a file exists on
// disk using the ListFiles result.
func (r Runner) RecentFiles(ctx context.Context, n int) ([]string, error) {
	out, err := r.Run(ctx, "log", "-n", strconv.Itoa(n), "--no-merges",
		"--name-only", "--no-renames", "--relative", "--format=", "-z", "--", ".")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var files []string
	for _, p := range splitNUL(out) {
		p = strings.Trim(p, "\n")
		if p != "" && !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	return files, nil
}

// ResolveHead asks git for the branch when .git/HEAD cannot be read directly.
func (r Runner) ResolveHead(ctx context.Context) (Head, error) {
	out, err := r.Run(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return Head{}, err
	}
	name := strings.TrimSpace(string(out))
	if name != "HEAD" {
		return Head{Branch: name}, nil
	}
	out, err = r.Run(ctx, "rev-parse", "HEAD")
	if err != nil {
		return Head{}, err
	}
	return Head{Detached: true, SHA: strings.TrimSpace(string(out))}, nil
}

// Version returns the git version as [major, minor].
func (r Runner) Version(ctx context.Context) ([2]int, error) {
	out, err := r.Run(ctx, "version")
	if err != nil {
		return [2]int{}, err
	}
	return parseVersion(string(out))
}

func parseVersion(s string) ([2]int, error) {
	f := strings.Fields(s)
	if len(f) < 3 {
		return [2]int{}, fmt.Errorf("cannot parse git version: %q", s)
	}
	parts := strings.SplitN(f[2], ".", 3)
	var v [2]int
	for i := 0; i < 2 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return [2]int{}, fmt.Errorf("cannot parse git version: %q", s)
		}
		v[i] = n
	}
	return v, nil
}

// MinVersion is the minimum git version (spec section 6: the switch command).
var MinVersion = [2]int{2, 23}

// VersionOK reports that the version is at least MinVersion.
func VersionOK(v [2]int) bool {
	return v[0] > MinVersion[0] || v[0] == MinVersion[0] && v[1] >= MinVersion[1]
}
