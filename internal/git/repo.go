package git

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Repo — расположение репозитория, найденное без запуска git (GIT-04).
type Repo struct {
	Root      string // рабочее дерево: папка, где лежит .git
	GitDir    string // .git или .git/worktrees/<имя>
	CommonDir string // общий каталог объектов и веток
}

// Discover ищет репозиторий, поднимаясь от dir к корню файловой системы.
// Поддерживает .git-файл (gitdir: …) у worktree и подмодулей.
func Discover(dir string) (*Repo, bool) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, false
	}
	for {
		dotgit := filepath.Join(dir, ".git")
		if fi, err := os.Stat(dotgit); err == nil {
			gitDir := dotgit
			if !fi.IsDir() {
				gitDir, err = readGitFile(dotgit)
				if err != nil {
					return nil, false
				}
			}
			if _, err := os.Stat(filepath.Join(gitDir, "HEAD")); err == nil {
				return &Repo{Root: dir, GitDir: gitDir, CommonDir: commonDir(gitDir)}, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, false
		}
		dir = parent
	}
}

func readGitFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(b), "\n")
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
	if !ok {
		return "", errors.New("неизвестный формат .git-файла")
	}
	p := strings.TrimSpace(rest)
	if !filepath.IsAbs(p) {
		p = filepath.Join(filepath.Dir(path), p)
	}
	return filepath.Clean(p), nil
}

func commonDir(gitDir string) string {
	b, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return gitDir
	}
	p := strings.TrimSpace(string(b))
	if !filepath.IsAbs(p) {
		p = filepath.Join(gitDir, p)
	}
	return filepath.Clean(p)
}

// Head — состояние HEAD.
type Head struct {
	Branch   string // имя ветки; пусто при detached
	Detached bool
	SHA      string // известен при detached
	// Unknown — HEAD не читается из файла (например, хранилище reftable):
	// ветку нужно узнать у git (ResolveHead).
	Unknown bool
}

// ReadHead читает .git/HEAD без запуска git.
func (r *Repo) ReadHead() (Head, error) {
	b, err := os.ReadFile(filepath.Join(r.GitDir, "HEAD"))
	if err != nil {
		return Head{}, err
	}
	s := strings.TrimSpace(string(b))
	if ref, ok := strings.CutPrefix(s, "ref:"); ok {
		ref = strings.TrimSpace(ref)
		name, ok := strings.CutPrefix(ref, "refs/heads/")
		if !ok || name == ".invalid" {
			return Head{Unknown: true}, nil
		}
		return Head{Branch: name}, nil
	}
	if isHex(s) {
		return Head{Detached: true, SHA: s}, nil
	}
	return Head{Unknown: true}, nil
}

func isHex(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Stamp — отпечаток файлов, по которым видно изменения HEAD и индекса
// (ENV-08, BR-07): HEAD меняется при переключении, logs/HEAD — при любом
// движении HEAD, включая новый коммит в текущей ветке.
type Stamp struct {
	Head, HeadLog, Index fileStamp
}

type fileStamp struct {
	mod  time.Time
	size int64
	ok   bool
}

func statFile(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{mod: fi.ModTime(), size: fi.Size(), ok: true}
}

// Stamp читает отпечаток состояния репозитория.
func (r *Repo) Stamp() Stamp {
	return Stamp{
		Head:    statFile(filepath.Join(r.GitDir, "HEAD")),
		HeadLog: statFile(filepath.Join(r.GitDir, "logs", "HEAD")),
		Index:   statFile(filepath.Join(r.GitDir, "index")),
	}
}

// HeadChanged сообщает, что HEAD переехал (ветка или коммит).
func (s Stamp) HeadChanged(old Stamp) bool {
	return s.Head != old.Head || s.HeadLog != old.HeadLog
}

// IndexChanged сообщает, что изменился индекс.
func (s Stamp) IndexChanged(old Stamp) bool {
	return s.Index != old.Index
}

// splitNUL делит вывод с -z на записи, пропуская пустые.
func splitNUL(b []byte) []string {
	parts := bytes.Split(b, []byte{0})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) > 0 {
			out = append(out, string(p))
		}
	}
	return out
}
