package tree

import (
	"strconv"
)

// Project is the content of one project in the tree.
type Project struct {
	Label string // root label when there are several projects (TREE-04)
	Root  *Node
	// Message is shown instead of the content: "No files in last N commits",
	// "No commits yet" (FILT-04).
	Message string
}

// Row is a tree line on screen.
type Row struct {
	Project int
	Node    *Node // nil for a message line
	Depth   int
	Open    bool   // the folder is expanded
	Root    bool   // the project root line
	Label   string // root or message text
}

// IsFile reports that the line is a file.
func (r Row) IsFile() bool { return r.Node != nil && !r.Node.Dir && !r.Root }

// Tree is a tree with expanded folders, a cursor and scrolling.
type Tree struct {
	projects []Project
	rows     []Row

	expanded   map[string]bool // expanded folders of the full tree
	filterMode bool
	collapsed  map[string]bool // in the filter: collapsed by hand, not remembered (FILT-07)

	cursor int
	top    int
	height int
}

// New creates an empty tree.
func New() *Tree {
	return &Tree{expanded: map[string]bool{}, collapsed: map[string]bool{}, height: 1}
}

func key(project int, path string) string {
	return strconv.Itoa(project) + "\x00" + path
}

func (t *Tree) rowKey(r Row) string {
	if r.Node == nil {
		return key(r.Project, "\x00msg")
	}
	if r.Root {
		return key(r.Project, "\x00root")
	}
	return key(r.Project, r.Node.Path)
}

func (t *Tree) isOpen(project int, path string) bool {
	k := key(project, path)
	if t.filterMode {
		return !t.collapsed[k]
	}
	if path == "\x00root" {
		return !t.collapsed[k]
	}
	return t.expanded[k]
}

func (t *Tree) setOpen(project int, path string, open bool) {
	k := key(project, path)
	if t.filterMode || path == "\x00root" {
		if open {
			delete(t.collapsed, k)
		} else {
			t.collapsed[k] = true
		}
		return
	}
	if open {
		t.expanded[k] = true
	} else {
		delete(t.expanded, k)
	}
}

// SetProjects replaces the content; expanded folders and the cursor are kept (TREE-05, TREE-07).
func (t *Tree) SetProjects(ps []Project) {
	var curKey string
	var curNode *Node
	var curProject int
	if r, ok := t.Current(); ok {
		curKey, curNode, curProject = t.rowKey(r), r.Node, r.Project
	}
	t.projects = ps
	t.rebuild()
	if curKey != "" && t.moveToKey(curKey) {
		return
	}
	// The node is gone: find the nearest parent folder that still exists.
	for n := curNode; n != nil; n = n.Parent {
		if n.Path != "" && t.moveToKey(key(curProject, n.Path)) {
			return
		}
	}
	t.clamp()
}

// SetFilterMode turns on filter mode: all folders are expanded and expansion
// is not remembered. Turning it off restores the expansion of the full tree.
func (t *Tree) SetFilterMode(on bool) {
	if t.filterMode == on {
		return
	}
	t.filterMode = on
	t.collapsed = map[string]bool{}
}

// FilterMode reports whether filter mode is on.
func (t *Tree) FilterMode() bool { return t.filterMode }

func (t *Tree) rebuild() {
	t.rows = t.rows[:0]
	multi := len(t.projects) > 1
	for pi, p := range t.projects {
		depth := 0
		if multi {
			open := t.isOpen(pi, "\x00root")
			root := p.Root
			if root == nil {
				root = &Node{Dir: true}
			}
			t.rows = append(t.rows, Row{Project: pi, Node: root, Root: true, Open: open, Label: p.Label})
			if !open {
				continue
			}
			depth = 1
		}
		if p.Message != "" {
			t.rows = append(t.rows, Row{Project: pi, Depth: depth, Label: p.Message})
			continue
		}
		if p.Root != nil {
			t.addChildren(pi, p.Root, depth)
		}
	}
}

func (t *Tree) addChildren(pi int, n *Node, depth int) {
	for _, c := range n.Children {
		open := c.Dir && t.isOpen(pi, c.Path)
		t.rows = append(t.rows, Row{Project: pi, Node: c, Depth: depth, Open: open})
		if open {
			if c.Pending {
				t.rows = append(t.rows, Row{Project: pi, Depth: depth + 1, Label: "…"})
				continue
			}
			t.addChildren(pi, c, depth+1)
		}
	}
}

func (t *Tree) moveToKey(k string) bool {
	for i, r := range t.rows {
		if t.rowKey(r) == k {
			t.cursor = i
			t.scroll()
			return true
		}
	}
	return false
}

func (t *Tree) clamp() {
	if t.cursor >= len(t.rows) {
		t.cursor = len(t.rows) - 1
	}
	if t.cursor < 0 {
		t.cursor = 0
	}
	t.scroll()
}

// SetHeight sets the number of visible lines.
func (t *Tree) SetHeight(h int) {
	if h < 1 {
		h = 1
	}
	t.height = h
	t.scroll()
}

func (t *Tree) scroll() {
	if t.cursor < t.top {
		t.top = t.cursor
	}
	if t.cursor >= t.top+t.height {
		t.top = t.cursor - t.height + 1
	}
	if max := len(t.rows) - t.height; t.top > max {
		t.top = max
	}
	if t.top < 0 {
		t.top = 0
	}
}

// Rows returns all lines.
func (t *Tree) Rows() []Row { return t.rows }

// Visible returns the visible lines and the cursor index among them (-1 if not visible).
func (t *Tree) Visible() ([]Row, int) {
	end := t.top + t.height
	if end > len(t.rows) {
		end = len(t.rows)
	}
	if t.top >= end {
		return nil, -1
	}
	return t.rows[t.top:end], t.cursor - t.top
}

// Current returns the line under the cursor.
func (t *Tree) Current() (Row, bool) {
	if t.cursor < 0 || t.cursor >= len(t.rows) {
		return Row{}, false
	}
	return t.rows[t.cursor], true
}

// Move moves the cursor by delta lines.
func (t *Tree) Move(delta int) {
	t.cursor += delta
	t.clamp()
}

// Page moves the cursor by a page.
func (t *Tree) Page(dir int) { t.Move(dir * t.height) }

// Top and Bottom move to the start and the end.
func (t *Tree) Top()    { t.cursor = 0; t.clamp() }
func (t *Tree) Bottom() { t.cursor = len(t.rows) - 1; t.clamp() }

// Expand expands the folder under the cursor; on an expanded one it moves to the first child.
func (t *Tree) Expand() {
	r, ok := t.Current()
	if !ok || r.Node == nil || !(r.Node.Dir || r.Root) {
		return
	}
	if !r.Open {
		t.toggle(r)
		return
	}
	if t.cursor+1 < len(t.rows) && t.rows[t.cursor+1].Depth > r.Depth {
		t.Move(1)
	}
}

// Collapse collapses an expanded folder or moves to the parent.
func (t *Tree) Collapse() {
	r, ok := t.Current()
	if !ok {
		return
	}
	if r.Node != nil && (r.Node.Dir || r.Root) && r.Open {
		t.toggle(r)
		return
	}
	for i := t.cursor - 1; i >= 0; i-- {
		if t.rows[i].Depth < r.Depth && t.rows[i].Project == r.Project {
			t.cursor = i
			t.scroll()
			return
		}
	}
}

// Activate is Enter: for a folder it toggles expansion and returns nil,
// for a file it returns the node to open.
func (t *Tree) Activate() (Row, bool) {
	r, ok := t.Current()
	if !ok || r.Node == nil {
		return Row{}, false
	}
	if r.Node.Dir || r.Root {
		t.toggle(r)
		return Row{}, false
	}
	return r, true
}

func (t *Tree) toggle(r Row) {
	k := t.rowKey(r)
	if r.Root {
		t.setOpen(r.Project, "\x00root", !r.Open)
	} else {
		t.setOpen(r.Project, r.Node.Path, !r.Open)
	}
	t.rebuild()
	t.moveToKey(k)
}

// Reveal expands folders down to the file and puts the cursor on it (TREE-06).
// It returns false if the file is not in the tree.
func (t *Tree) Reveal(project int, path string) bool {
	if project < 0 || project >= len(t.projects) || t.projects[project].Root == nil {
		return false
	}
	n := t.projects[project].Root.Find(path)
	if n == nil {
		return false
	}
	if len(t.projects) > 1 {
		t.setOpen(project, "\x00root", true)
	}
	for p := n.Parent; p != nil && p.Path != ""; p = p.Parent {
		t.setOpen(project, p.Path, true)
	}
	t.rebuild()
	return t.moveToKey(key(project, path))
}

// Has reports whether the file is in the tree.
func (t *Tree) Has(project int, path string) bool {
	if project < 0 || project >= len(t.projects) || t.projects[project].Root == nil {
		return false
	}
	return t.projects[project].Root.Find(path) != nil
}
