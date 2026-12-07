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

// Status возвращает изменённые и проиндексированные отслеживаемые файлы
// (термин «грязное дерево»). Неотслеживаемые файлы не учитываются. Пути —
// относительно корня репозитория.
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
			i++ // следующая запись — старый путь
		}
	}
	return files, nil
}

// Files — список файлов проекта (TREE-01).
type Files struct {
	Paths      []string        // отсортированы, без повторов, без удалённых с диска
	Submodules map[string]bool // пути подмодулей
	Tracked    int             // число отслеживаемых файлов (ENV-07)
}

// ListFiles возвращает отслеживаемые и неигнорируемые неотслеживаемые файлы
// относительно папки Runner.Dir. Файлы, удалённые с диска, не попадают.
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
	// Формат --stage: "<mode> <object> <stage>\t<path>".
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

// Branch — локальная или удалённая ветка (BR-01).
type Branch struct {
	Remote  string // пусто у локальной
	Short   string // имя без remote
	Current bool
	Time    time.Time
	Subject string
}

// Name — имя для показа: "main" или "origin/feature".
func (b Branch) Name() string {
	if b.Remote == "" {
		return b.Short
	}
	return b.Remote + "/" + b.Short
}

// Branches возвращает ветки по дате последнего коммита, свежие первыми.
// Удалённая ветка, у которой есть локальная с тем же именем, пропускается (BR-02).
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

// DirtyError — переключение отклонено: в дереве есть изменения (BR-04).
type DirtyError struct {
	Files []string
}

func (e *DirtyError) Error() string {
	return fmt.Sprintf("есть изменённые файлы: %d", len(e.Files))
}

// Switch переключает рабочую папку на ветку (BR-03, BR-05). Чистота дерева
// проверяется непосредственно перед командой.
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

// HasCommits сообщает, есть ли в репозитории коммиты.
func (r Runner) HasCommits(ctx context.Context) (bool, error) {
	_, err := r.Run(ctx, "rev-parse", "--verify", "-q", "HEAD")
	var gerr *Error
	if errors.As(err, &gerr) && gerr.ExitCode == 1 {
		return false, nil
	}
	return err == nil, err
}

// RecentFiles возвращает файлы из n последних не-merge коммитов HEAD,
// затронувших папку Runner.Dir, в порядке git log, без повторов (FILT-02).
// Пути — относительно Runner.Dir. Проверку, что файл есть на диске, делает
// вызывающий код по списку ListFiles.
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

// ResolveHead узнаёт ветку у git, когда .git/HEAD не читается напрямую.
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

// Version возвращает версию git как [major, minor].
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
		return [2]int{}, fmt.Errorf("не разобрать версию git: %q", s)
	}
	parts := strings.SplitN(f[2], ".", 3)
	var v [2]int
	for i := 0; i < 2 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return [2]int{}, fmt.Errorf("не разобрать версию git: %q", s)
		}
		v[i] = n
	}
	return v, nil
}

// MinVersion — минимальная версия git (раздел 6 ТЗ: команда switch).
var MinVersion = [2]int{2, 23}

// VersionOK сообщает, что версия не ниже MinVersion.
func VersionOK(v [2]int) bool {
	return v[0] > MinVersion[0] || v[0] == MinVersion[0] && v[1] >= MinVersion[1]
}
