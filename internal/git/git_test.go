package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"rv/internal/testgit"
)

var ctx = context.Background()

func TestCheckRejectsDangerousCommands(t *testing.T) {
	bad := [][]string{
		{"reset", "--hard"},
		{"reset"},
		{"stash"},
		{"stash", "pop"},
		{"checkout", "--", "file.go"},
		{"checkout", "main"},
		{"switch", "--force", "main"},
		{"switch", "-f", "main"},
		{"switch", "--discard-changes", "main"},
		{"switch", "-c", "new"},
		{"switch", "--orphan", "x"},
		{"switch", "-main"},
		{"switch", "--track", "-x"},
		{"switch", "a", "b"},
		{"log", "--output=/tmp/x"},
		{"status", "--force"},
		{"clean", "-fd"},
		{"restore", "."},
		{"commit", "-m", "x"},
		{"push"},
		{"rebase", "main"},
		{"merge", "x"},
		{"branch", "-D", "x"},
		{"worktree", "add", "x"},
		{"remote", "add", "x", "y"},
		{"config", "user.name"},
		{},
	}
	for _, args := range bad {
		if _, err := Check(args); err == nil {
			t.Errorf("Check(%q): command let through", args)
		}
	}
}

func TestCheckAllowsWhitelist(t *testing.T) {
	good := [][]string{
		{"status", "--porcelain=v1", "-z", "--untracked-files=no"},
		{"ls-files", "-z", "--stage"},
		{"log", "-n", "5", "--", "."},
		{"for-each-ref", "refs/heads"},
		{"rev-parse", "--abbrev-ref", "HEAD"},
		{"remote", "get-url", "origin"},
		{"switch", "main"},
		{"switch", "--track", "origin/feature"},
		{"switch", "--detach", "abc123"},
		{"version"},
	}
	for _, args := range good {
		if _, err := Check(args); err != nil {
			t.Errorf("Check(%q): %v", args, err)
		}
	}
}

// The package rejects the command before running it: no git process starts.
func TestRunRejectsBeforeExec(t *testing.T) {
	r := Runner{Dir: "/nonexistent-dir-for-rv-test"}
	_, err := r.Run(ctx, "reset", "--hard")
	var na *NotAllowedError
	if !errors.As(err, &na) {
		t.Fatalf("error %v, want NotAllowedError", err)
	}
}

func TestEnviron(t *testing.T) {
	env := Environ([]string{"HOME=/h", "GIT_DIR=/x", "LC_ALL=ru_RU.UTF-8", "PATH=/bin"})
	joined := strings.Join(env, "\n")
	for _, want := range []string{"HOME=/h", "PATH=/bin", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C"} {
		if !strings.Contains(joined, want) {
			t.Errorf("environment has no %s", want)
		}
	}
	for _, bad := range []string{"GIT_DIR=/x", "LC_ALL=ru_RU.UTF-8"} {
		if strings.Contains(joined, bad) {
			t.Errorf("environment still has %s", bad)
		}
	}
}

func TestDiscoverAndHead(t *testing.T) {
	repo := testgit.New(t)
	repo.CommitFiles("init", map[string]string{"sub/dir/a.go": "package a\n"})

	r, ok := Discover(filepath.Join(repo.Dir, "sub", "dir"))
	if !ok {
		t.Fatal("repository not found from a subfolder")
	}
	if r.Root != repo.Dir {
		t.Errorf("Root = %s, want %s", r.Root, repo.Dir)
	}
	h, err := r.ReadHead()
	if err != nil || h.Branch != "main" || h.Detached {
		t.Errorf("ReadHead = %+v, %v", h, err)
	}

	sha := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
	repo.Git("switch", "-q", "--detach", "HEAD")
	h, _ = r.ReadHead()
	if !h.Detached || h.SHA != sha {
		t.Errorf("detached: ReadHead = %+v", h)
	}
}

func TestDiscoverWorktree(t *testing.T) {
	repo := testgit.New(t)
	repo.CommitFiles("init", map[string]string{"a.txt": "a"})
	wt := filepath.Join(t.TempDir(), "wt")
	repo.Git("worktree", "add", "-q", "-b", "side", wt)

	r, ok := Discover(wt)
	if !ok {
		t.Fatal("worktree not found")
	}
	if r.Root != wt || r.CommonDir != filepath.Join(repo.Dir, ".git") {
		t.Errorf("Repo = %+v", r)
	}
	h, _ := r.ReadHead()
	if h.Branch != "side" {
		t.Errorf("worktree branch = %+v", h)
	}
}

func TestDiscoverOutsideGit(t *testing.T) {
	if _, ok := Discover(t.TempDir()); ok {
		// The temp folder may be inside another repository; then the test is moot.
		t.Skip("temp folder is inside a git repository")
	}
}

func TestStampSeesNewCommit(t *testing.T) {
	repo := testgit.New(t)
	repo.CommitFiles("one", map[string]string{"a": "1"})
	r, _ := Discover(repo.Dir)
	before := r.Stamp()
	repo.CommitFiles("two", map[string]string{"a": "2"})
	after := r.Stamp()
	if !after.HeadChanged(before) {
		t.Error("new commit on the current branch not visible in the stamp")
	}
}

func TestStatusAndListFiles(t *testing.T) {
	repo := testgit.New(t)
	repo.Write(".gitignore", "*.log\n")
	repo.CommitFiles("init", map[string]string{"a.go": "a", "dir/b.go": "b", "gone.go": "g"})
	repo.Write("a.go", "changed")
	repo.Write("new.txt", "untracked")
	repo.Write("debug.log", "ignored")
	repo.Remove("gone.go")

	run := Runner{Dir: repo.Dir}
	st, err := run.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.go", "gone.go"}; !reflect.DeepEqual(st, want) {
		t.Errorf("Status = %q, want %q", st, want)
	}

	f, err := run.ListFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".gitignore", "a.go", "dir/b.go", "new.txt"}; !reflect.DeepEqual(f.Paths, want) {
		t.Errorf("ListFiles = %q, want %q", f.Paths, want)
	}
	if f.Tracked != 4 {
		t.Errorf("Tracked = %d, want 4", f.Tracked)
	}

	// Project in a subfolder: paths relative to it (RUN-08).
	sub, err := Runner{Dir: filepath.Join(repo.Dir, "dir")}.ListFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"b.go"}; !reflect.DeepEqual(sub.Paths, want) {
		t.Errorf("ListFiles in subfolder = %q, want %q", sub.Paths, want)
	}
}

func TestBranches(t *testing.T) {
	origin := testgit.New(t)
	origin.CommitFiles("init", map[string]string{"a": "1"})
	origin.Git("branch", "feature")
	origin.Git("switch", "-q", "-c", "fresh")
	origin.CommitFiles("fresh work", map[string]string{"a": "2"})
	origin.Git("switch", "-q", "main")

	clone := origin.Clone()
	clone.Git("switch", "-q", "-c", "local-only")
	clone.CommitFiles("local work", map[string]string{"b": "1"})

	bs, err := Runner{Dir: clone.Dir}.Branches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range bs {
		names = append(names, b.Name())
		if b.Name() == "local-only" && !b.Current {
			t.Error("current branch not marked")
		}
	}
	// main exists locally, so origin/main is hidden (BR-02); newest first.
	want := []string{"local-only", "origin/fresh", "main", "origin/feature"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("branches %q, want %q", names, want)
	}
	if bs[0].Subject != "local work" {
		t.Errorf("subject = %q", bs[0].Subject)
	}
}

// Dirty tree: switch refused, file untouched (BR-03, BR-04, NFR-09).
func TestSwitchRefusesDirtyTree(t *testing.T) {
	repo := testgit.New(t)
	repo.CommitFiles("init", map[string]string{"a.go": "main version"})
	repo.Git("branch", "other")
	repo.Write("a.go", "my local edit")

	err := Runner{Dir: repo.Dir}.Switch(ctx, Branch{Short: "other"})
	var de *DirtyError
	if !errors.As(err, &de) {
		t.Fatalf("error %v, want DirtyError", err)
	}
	if !reflect.DeepEqual(de.Files, []string{"a.go"}) {
		t.Errorf("files in refusal: %q", de.Files)
	}
	if got := repo.Read("a.go"); got != "my local edit" {
		t.Errorf("file changed: %q", got)
	}
	if h, _ := (&Repo{GitDir: filepath.Join(repo.Dir, ".git")}).ReadHead(); h.Branch != "main" {
		t.Errorf("branch changed: %+v", h)
	}
}

// An untracked file does not block a switch.
func TestSwitchIgnoresUntracked(t *testing.T) {
	repo := testgit.New(t)
	repo.CommitFiles("init", map[string]string{"a.go": "a"})
	repo.Git("branch", "other")
	repo.Write("notes.txt", "untracked")

	if err := (Runner{Dir: repo.Dir}).Switch(ctx, Branch{Short: "other"}); err != nil {
		t.Fatal(err)
	}
	if h, _ := (&Repo{GitDir: filepath.Join(repo.Dir, ".git")}).ReadHead(); h.Branch != "other" {
		t.Errorf("branch = %+v", h)
	}
	if repo.Read("notes.txt") != "untracked" {
		t.Error("untracked file changed")
	}
}

// A remote branch without a local one is switched to with a tracking branch.
func TestSwitchRemoteCreatesTracking(t *testing.T) {
	origin := testgit.New(t)
	origin.CommitFiles("init", map[string]string{"a": "1"})
	origin.Git("branch", "feature")
	clone := origin.Clone()

	err := Runner{Dir: clone.Dir}.Switch(ctx, Branch{Remote: "origin", Short: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	up := strings.TrimSpace(clone.Git("rev-parse", "--abbrev-ref", "feature@{upstream}"))
	if up != "origin/feature" {
		t.Errorf("upstream = %q", up)
	}
}

// A refusal by git itself is shown with its message (BR-05).
func TestSwitchGitRefusal(t *testing.T) {
	repo := testgit.New(t)
	repo.CommitFiles("init", map[string]string{"a": "1"})
	repo.Git("switch", "-q", "-c", "other")
	repo.CommitFiles("add x", map[string]string{"x.txt": "tracked in other"})
	repo.Git("switch", "-q", "main")
	repo.Write("x.txt", "untracked here")

	err := Runner{Dir: repo.Dir}.Switch(ctx, Branch{Short: "other"})
	var gerr *Error
	if !errors.As(err, &gerr) || !strings.Contains(gerr.Message(), "x.txt") {
		t.Fatalf("error %v, want a git message about x.txt", err)
	}
	if repo.Read("x.txt") != "untracked here" {
		t.Error("untracked file overwritten")
	}
}

func TestRecentFiles(t *testing.T) {
	repo := testgit.New(t)
	repo.CommitFiles("c1", map[string]string{"old.go": "1", "keep.go": "1"})
	repo.CommitFiles("c2", map[string]string{"sub/two.go": "2", "rename_me.go": "r"})
	repo.Git("branch", "side")
	repo.Git("mv", "rename_me.go", "renamed.go")
	repo.Commit("c3 rename")
	repo.Git("switch", "-q", "side")
	repo.CommitFiles("side work", map[string]string{"side.go": "s"})
	repo.Git("switch", "-q", "main")
	repo.Git("merge", "-q", "--no-ff", "-m", "merge side", "side")
	repo.CommitFiles("c4", map[string]string{"sub/four.go": "4"})

	run := Runner{Dir: repo.Dir}
	// N=2: c4 and side work (the merge is skipped).
	got, err := run.RecentFiles(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"sub/four.go", "side.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("N=2: %q, want %q", got, want)
	}
	// N=3: a rename gives the deleted and the new path; the caller drops the deleted one.
	got, _ = run.RecentFiles(ctx, 3)
	if want := []string{"sub/four.go", "side.go", "rename_me.go", "renamed.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("N=3: %q, want %q", got, want)
	}
	// Subfolder: paths relative to it, only commits that touched it count.
	got, _ = Runner{Dir: filepath.Join(repo.Dir, "sub")}.RecentFiles(ctx, 2)
	if want := []string{"four.go", "two.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("subfolder: %q, want %q", got, want)
	}
}

func TestHasCommits(t *testing.T) {
	repo := testgit.New(t)
	run := Runner{Dir: repo.Dir}
	if ok, err := run.HasCommits(ctx); ok || err != nil {
		t.Errorf("empty repository: %v, %v", ok, err)
	}
	repo.Commit("first")
	if ok, err := run.HasCommits(ctx); !ok || err != nil {
		t.Errorf("after commit: %v, %v", ok, err)
	}
}

func TestVersion(t *testing.T) {
	testgit.Skip(t)
	v, err := Runner{Dir: os.TempDir()}.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !VersionOK(v) {
		t.Errorf("git version %v is below %v", v, MinVersion)
	}
	if p, _ := parseVersion("git version 2.22.5"); VersionOK(p) {
		t.Error("2.22 accepted")
	}
}
