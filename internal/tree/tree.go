package tree

import (
	"strconv"
)

// Project — содержимое одного проекта в дереве.
type Project struct {
	Label string // подпись корня, когда проектов несколько (TREE-04)
	Root  *Node
	// Message показывается вместо содержимого: «Нет файлов в последних N
	// коммитах», «В репозитории нет коммитов» (FILT-04).
	Message string
}

// Row — строка дерева на экране.
type Row struct {
	Project int
	Node    *Node // nil у строки-сообщения
	Depth   int
	Open    bool   // папка раскрыта
	Root    bool   // строка-корень проекта
	Label   string // текст корня или сообщения
}

// IsFile сообщает, что строка — файл.
func (r Row) IsFile() bool { return r.Node != nil && !r.Node.Dir && !r.Root }

// Tree — дерево с раскрытием, курсором и прокруткой.
type Tree struct {
	projects []Project
	rows     []Row

	expanded   map[string]bool // раскрытые папки полного дерева
	filterMode bool
	collapsed  map[string]bool // в фильтре: свёрнутые вручную, не запоминаются (FILT-07)

	cursor int
	top    int
	height int
}

// New создаёт пустое дерево.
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

// SetProjects заменяет содержимое; раскрытые папки и курсор сохраняются (TREE-05, TREE-07).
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
	// Узла больше нет: ищем ближайшую сохранившуюся папку-предка.
	for n := curNode; n != nil; n = n.Parent {
		if n.Path != "" && t.moveToKey(key(curProject, n.Path)) {
			return
		}
	}
	t.clamp()
}

// SetFilterMode включает режим фильтра: все папки раскрыты, раскрытие не
// запоминается. При выключении возвращается раскрытие полного дерева.
func (t *Tree) SetFilterMode(on bool) {
	if t.filterMode == on {
		return
	}
	t.filterMode = on
	t.collapsed = map[string]bool{}
}

// FilterMode сообщает, включён ли режим фильтра.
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

// SetHeight задаёт число видимых строк.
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

// Rows возвращает все строки.
func (t *Tree) Rows() []Row { return t.rows }

// Visible возвращает видимые строки и индекс курсора среди них (-1, если не виден).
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

// Current возвращает строку под курсором.
func (t *Tree) Current() (Row, bool) {
	if t.cursor < 0 || t.cursor >= len(t.rows) {
		return Row{}, false
	}
	return t.rows[t.cursor], true
}

// Move сдвигает курсор на delta строк.
func (t *Tree) Move(delta int) {
	t.cursor += delta
	t.clamp()
}

// Page сдвигает курсор на страницу.
func (t *Tree) Page(dir int) { t.Move(dir * t.height) }

// Top и Bottom — в начало и конец.
func (t *Tree) Top()    { t.cursor = 0; t.clamp() }
func (t *Tree) Bottom() { t.cursor = len(t.rows) - 1; t.clamp() }

// Expand раскрывает папку под курсором, а у раскрытой переходит к первому вложенному.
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

// Collapse сворачивает раскрытую папку или переходит к родителю.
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

// Activate — Enter: у папки переключает раскрытие и возвращает nil,
// у файла возвращает узел, который нужно открыть.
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

// Reveal раскрывает папки до файла и ставит на него курсор (TREE-06).
// Возвращает false, если файла нет в дереве.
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

// Has сообщает, есть ли файл в дереве.
func (t *Tree) Has(project int, path string) bool {
	if project < 0 || project >= len(t.projects) || t.projects[project].Root == nil {
		return false
	}
	return t.projects[project].Root.Find(path) != nil
}
