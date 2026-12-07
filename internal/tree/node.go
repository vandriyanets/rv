// Package tree is the project file tree: expanded folders, cursor and filter
// (TREE-01…07, FILT-01, FILT-04, FILT-07).
package tree

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Node is a folder or a file.
type Node struct {
	Name      string
	Path      string // relative to the project, "/" separator; "" for the root
	Dir       bool
	Submodule bool
	// Pending marks a folder from the first frame whose contents have not arrived yet (TREE-05).
	Pending  bool
	Children []*Node
	Parent   *Node
}

// Build builds a tree from a list of file paths.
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

// BuildTop reads only the top level of a folder, for the first frame (TREE-05).
// Folders are marked Pending. Names from ignore and .git are skipped.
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
				// A link to a folder: the walk does not follow it, so it is shown as a file.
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

// Walk walks a folder outside git (TREE-01): folders from ignore are skipped,
// links to folders are not followed, at most limit files.
func Walk(dir string, ignore []string, limit int) (paths []string, truncated bool, err error) {
	skip := ignoreSet(ignore)
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil // no access to a subfolder: skip it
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

// less puts folders first, then files; case insensitive (TREE-02).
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

// Find finds a node by path.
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
