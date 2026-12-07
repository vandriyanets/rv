// Пакет testgit строит временные git-репозитории для тестов. Здесь git
// вызывается напрямую, мимо белого списка internal/git: init, add, commit и
// т. п. нужны только для подготовки данных и только в t.TempDir. В коде rv
// пакет не используется.
package testgit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Base — время первого коммита; каждый следующий на час позже.
var Base = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// Repo — временный репозиторий.
type Repo struct {
	t       testing.TB
	Dir     string
	commits int
}

// Env — окружение без глобального и системного конфига, с фиксированным автором.
func Env() []string {
	env := []string{}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
}

// Skip пропускает тест, если git не установлен.
func Skip(t testing.TB) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git не установлен")
	}
}

// New создаёт пустой репозиторий с веткой main.
func New(t testing.TB) *Repo {
	t.Helper()
	Skip(t)
	r := &Repo{t: t, Dir: t.TempDir()}
	r.Git("init", "-q", "-b", "main")
	return r
}

// Open оборачивает существующую папку (например, клон).
func Open(t testing.TB, dir string) *Repo {
	return &Repo{t: t, Dir: dir}
}

// Git выполняет команду git в репозитории и возвращает stdout.
func (r *Repo) Git(args ...string) string {
	r.t.Helper()
	return r.gitEnv(nil, args...)
}

func (r *Repo) gitEnv(extra []string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.Dir
	cmd.Env = append(Env(), extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// Write создаёт или перезаписывает файл (папки создаются).
func (r *Repo) Write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.Dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// Remove удаляет файл с диска.
func (r *Repo) Remove(path string) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.Dir, filepath.FromSlash(path))); err != nil {
		r.t.Fatal(err)
	}
}

// Read возвращает содержимое файла.
func (r *Repo) Read(path string) string {
	r.t.Helper()
	b, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(path)))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

// Commit добавляет все изменения и коммитит их; дата растёт на час с каждым коммитом.
func (r *Repo) Commit(msg string) string {
	r.t.Helper()
	r.Git("add", "-A")
	date := Base.Add(time.Duration(r.commits) * time.Hour).Format(time.RFC3339)
	r.commits++
	r.gitEnv([]string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date},
		"commit", "-q", "--allow-empty", "-m", msg)
	return strings.TrimSpace(r.Git("rev-parse", "HEAD"))
}

// CommitFiles пишет файлы и коммитит их одним коммитом.
func (r *Repo) CommitFiles(msg string, files map[string]string) string {
	r.t.Helper()
	for p, c := range files {
		r.Write(p, c)
	}
	return r.Commit(msg)
}

// Clone клонирует репозиторий во временную папку.
func (r *Repo) Clone() *Repo {
	r.t.Helper()
	dst := filepath.Join(r.t.TempDir(), "clone")
	r.Git("clone", "-q", r.Dir, dst)
	return &Repo{t: r.t, Dir: dst, commits: r.commits + 100}
}

// String — для сообщений тестов.
func (r *Repo) String() string { return fmt.Sprintf("repo(%s)", r.Dir) }
