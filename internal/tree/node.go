// Пакет tree — дерево файлов проекта, раскрытие папок, курсор и фильтр
// (TREE-01…07, FILT-01, FILT-04, FILT-07).
package tree

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Node — папка или файл.
type Node struct {
	Name      string
	Path      string // относительно проекта, разделитель "/"; "" у корня
	Dir       bool
	Submodule bool
	// Pending — папка из первого кадра, содержимое которой ещё не пришло (TREE-05).
	Pending  bool
	Children []*Node
	Parent   *Node
}

// Build строит дерево из списка путей файлов.
func Build(paths []string, submodules map[string]bool) *Node {
	root := &Node{Dir: true}
	dirs := map[string]*Node{"": root}
	var ensureDir func(p string) *Node
	ensureDir = func(p string) *Node {
		if n, ok := dirs[p]; ok {
			return n
		}
		parentPath, name := splitPath(p)
		parent := ensureDir(parentPath)
		n := &Node{Name: name, Path: p, Dir: true, Parent: parent}
		parent.Children = append(parent.Children, n)
		dirs[p] = n
		return n
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		parentPath, name := splitPath(p)
		parent := ensureDir(parentPath)
		parent.Children = append(parent.Children, &Node{
			Name: name, Path: p, Parent: parent, Submodule: submodules[p],
		})
	}
	sortTree(root)
	return root
}

// BuildTop читает только верхний уровень папки — для первого кадра (TREE-05).
// Папки помечаются Pending. Имена из ignore и .git пропускаются.
func BuildTop(dir string, ignore []string) *Node {
	root := &Node{Dir: true}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return root
	}
	skip := ignoreSet(ignore)
	for _, e := range entries {
		if skip[e.Name()] {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			if fi, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && fi.IsDir() {
				// Ссылка на папку: обход её не раскрывает, показываем как файл.
				isDir = false
			}
		}
		root.Children = append(root.Children, &Node{
			Name: e.Name(), Path: e.Name(), Dir: isDir, Pending: isDir, Parent: root,
		})
	}
	sortTree(root)
	return root
}

func ignoreSet(ignore []string) map[string]bool {
	m := map[string]bool{".git": true}
	for _, n := range ignore {
		m[n] = true
	}
	return m
}

// Walk обходит папку вне git (TREE-01): каталоги из ignore пропускаются,
// ссылки на папки не раскрываются, файлов не больше limit.
func Walk(dir string, ignore []string, limit int) (paths []string, truncated bool, err error) {
	skip := ignoreSet(ignore)
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil // нет прав на подпапку — пропускаем
		}
		if p == dir {
			return nil
		}
		if d.IsDir() {
			if skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if len(paths) >= limit {
			truncated = true
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(dir, p)
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(paths)
	return paths, truncated, err
}

func splitPath(p string) (dir, name string) {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}

// less: сначала папки, потом файлы; без учёта регистра (TREE-02).
func less(a, b *Node) bool {
	if a.Dir != b.Dir {
		return a.Dir
	}
	la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
	if la != lb {
		return la < lb
	}
	return a.Name < b.Name
}

func sortTree(n *Node) {
	sort.Slice(n.Children, func(i, j int) bool { return less(n.Children[i], n.Children[j]) })
	for _, c := range n.Children {
		if c.Dir {
			sortTree(c)
		}
	}
}

// Find находит узел по пути.
func (n *Node) Find(path string) *Node {
	if path == "" {
		return n
	}
	cur := n
	for _, part := range strings.Split(path, "/") {
		var next *Node
		for _, c := range cur.Children {
			if c.Name == part {
				next = c
				break
			}
		}
		if next == nil {
			return nil
		}
		cur = next
	}
	return cur
}
