package app

import (
	"fmt"
	"os"
	"path/filepath"

	"rv/internal/config"
	"rv/internal/git"
)

// Target — проект, переданный rv.
type Target struct {
	Dir  string // абсолютный путь папки проекта
	Name string // имя в интерфейсе: алиас или имя папки
}

// Plan — что открыть при старте.
type Plan struct {
	Targets     []Target
	OpenFile    string // абсолютный путь файла из аргументов (RUN-03)
	OpenProject int
	Branch      string // RUN-05: переключиться после старта
}

// Resolve разбирает позиционные аргументы (RUN-01…05).
func Resolve(args []string, cfg config.Config, cwd string) (Plan, error) {
	var p Plan
	if len(args) == 0 {
		args = []string{cwd}
	}
	abs := func(a string) string {
		a = config.ExpandHome(a)
		if !filepath.IsAbs(a) {
			a = filepath.Join(cwd, a)
		}
		return filepath.Clean(a)
	}
	exists := func(a string) bool {
		_, err := os.Stat(abs(a))
		return err == nil
	}
	_, isAlias := cfg.Projects[args[len(args)-1]]
	if len(args) == 2 && !exists(args[1]) && !isAlias {
		p.Branch = args[1]
		args = args[:1]
	}

	add := func(t Target) int {
		key := t.Dir
		if real, err := filepath.EvalSymlinks(t.Dir); err == nil {
			key = real
		}
		for i, e := range p.Targets {
			ek := e.Dir
			if real, err := filepath.EvalSymlinks(e.Dir); err == nil {
				ek = real
			}
			if ek == key {
				return i // повторы схлопываются (RUN-02)
			}
		}
		p.Targets = append(p.Targets, t)
		return len(p.Targets) - 1
	}

	for _, a := range args {
		path := abs(a)
		fi, err := os.Stat(path)
		if err == nil {
			if fi.IsDir() {
				add(Target{Dir: path, Name: dirName(path)})
				continue
			}
			// Файл: проект — корень его репозитория или папка файла (RUN-03).
			dir := filepath.Dir(path)
			if repo, ok := git.Discover(dir); ok {
				dir = repo.Root
			}
			i := add(Target{Dir: dir, Name: dirName(dir)})
			if p.OpenFile == "" {
				p.OpenFile, p.OpenProject = path, i
			}
			continue
		}
		if pr, ok := cfg.Projects[a]; ok {
			dir := abs(pr.Path)
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				return p, fmt.Errorf("алиас %s: папка %s не найдена", a, dir)
			}
			add(Target{Dir: dir, Name: a})
			continue
		}
		return p, fmt.Errorf("нет такой папки, файла или алиаса: %s", a)
	}
	return p, nil
}

func dirName(dir string) string {
	if b := filepath.Base(dir); b != "" && b != "." {
		return b
	}
	return dir
}
