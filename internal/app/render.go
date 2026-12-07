package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"rv/internal/highlight"
	"rv/internal/keymap"
	"rv/internal/sanitize"
	"rv/internal/tree"
	"rv/internal/viewer"
)

// ---- width and truncation (character width as the terminal sees it, wcwidth) ----

func strWidth(s string) int { return ansi.StringWidthWc(s) }

// trunc cuts plain text to w columns with an ellipsis at the end.
func trunc(s string, w int, tail string) string {
	if w <= 0 {
		return ""
	}
	if strWidth(s) <= w {
		return s
	}
	if strWidth(tail) >= w {
		return ansi.TruncateWc(s, w, "")
	}
	return ansi.TruncateWc(s, w, tail)
}

// truncLeft keeps the end of the text: "…/long/path/file.go".
func truncLeft(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := strWidth(s)
	if sw <= w {
		return s
	}
	return ansi.TruncateLeftWc(s, sw-w, "")
}

func pad(s string, w int) string {
	if d := w - strWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// part is a piece of a line with its own style.
type part struct {
	text string
	st   lipgloss.Style
}

// line builds a line exactly w wide: pieces are cut, the rest is filled with fill.
func line(parts []part, w int, fill lipgloss.Style, tail string) string {
	var b strings.Builder
	used := 0
	for _, p := range parts {
		if used >= w {
			break
		}
		t := p.text
		if used+strWidth(t) > w {
			t = trunc(t, w-used, tail)
		}
		b.WriteString(p.st.Render(t))
		used += strWidth(t)
	}
	if used < w {
		b.WriteString(fill.Render(strings.Repeat(" ", w-used)))
	}
	return b.String()
}

// ---- View ----

// View draws the screen.
func (m *Model) View() tea.View {
	var content string
	switch {
	case m.width == 0 || m.height == 0:
		content = ""
	case m.width < minWidth || m.height < minHeight:
		content = m.renderTooSmall()
	default:
		content = m.render()
	}
	if m.trace && m.FrameAt.IsZero() && m.width > 0 {
		m.FrameAt = time.Now()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.ReportFocus = true
	return v
}

// Render is the screen content without mode escape sequences (for tests).
func (m *Model) Render() string { return m.View().Content }

func (m *Model) renderTooSmall() string {
	x := "×"
	if m.g.ascii {
		x = "x"
	}
	msg := fmt.Sprintf("Window too small: need at least %d%s%d", minWidth, x, minHeight)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, trunc(msg, m.width, m.g.ellipsis))
}

func (m *Model) render() string {
	bodyH := m.bodyHeight()
	rows := make([]string, 0, m.height)
	rows = append(rows, m.renderTop())

	sw := m.sidebarWidth()
	vw := m.viewerWidth()
	var left []string
	if sw > 0 {
		left = m.renderTree(sw, bodyH)
	}
	right := m.renderViewer(vw, bodyH)
	sep := m.st.sep.Render(m.g.sep)
	for i := 0; i < bodyH; i++ {
		if sw > 0 {
			rows = append(rows, left[i]+sep+right[i])
		} else {
			rows = append(rows, right[i])
		}
	}
	rows = append(rows, m.renderBottom())
	if m.modal != nil {
		rows = m.overlay(rows)
	}
	return strings.Join(rows, "\n")
}

// ---- top bar (UI-01) ----

func (m *Model) renderTop() string {
	st := m.st
	var left []part
	add := func(text string, s lipgloss.Style) { left = append(left, part{text, s}) }
	sep := " " + m.g.sep + " "
	if p := m.activeProject(); p != nil {
		add(" "+sanitize.OneLine(p.name), st.barAccent)
		if p.isGit() {
			add(sep, st.barDim)
			label := sanitize.OneLine(p.branchLabel())
			if p.head.Detached {
				add(label, st.barWarn)
			} else {
				add(label, st.bar)
			}
			if p.dirtyReady && len(p.dirty) > 0 {
				n := len(p.dirty)
				add(sep, st.barDim)
				add(fmt.Sprintf("%d modified", n), st.barWarn)
			}
		}
	}
	if m.filter {
		add(sep, st.barDim)
		add(fmt.Sprintf("last %d %s", m.recentN, plural(m.recentN, "commit", "commits")), st.barWarn)
	}

	var right []part
	if m.view != nil && m.openRel != "" {
		d := m.view.Doc()
		info := ""
		if d.Kind == viewer.Text && len(d.Lines) > 0 {
			info = fmt.Sprintf("%d/%d", m.view.Cursor()+1, len(d.Lines))
		}
		if d.NoHighlight {
			right = append(right, part{"no highlighting" + sep, st.barDim})
		}
		path := sanitize.OneLine(m.openRel)
		if len(m.projects) > 1 {
			path = sanitize.OneLine(m.projects[m.openProj].name) + "/" + path
		}
		right = append(right, part{path, st.bar}, part{"  " + info + " ", st.barDim})
	}

	leftW := 0
	for _, p := range left {
		leftW += strWidth(p.text)
	}
	rightW := 0
	for _, p := range right {
		rightW += strWidth(p.text)
	}
	// The path is cut from the left if it does not fit.
	if avail := m.width - leftW - 2; rightW > avail && len(right) > 0 {
		pi := len(right) - 2
		over := rightW - avail
		pw := strWidth(right[pi].text)
		right[pi].text = m.g.ellipsis + truncLeft(right[pi].text, max(pw-over-strWidth(m.g.ellipsis), 0))
		rightW = 0
		for _, p := range right {
			rightW += strWidth(p.text)
		}
	}
	gap := max(m.width-leftW-rightW, 0)
	all := append(left, part{strings.Repeat(" ", gap), st.bar})
	all = append(all, right...)
	return line(all, m.width, st.bar, m.g.ellipsis)
}

// ---- tree ----

func (m *Model) renderTree(w, h int) []string {
	rows, ci := m.tree.Visible()
	out := make([]string, 0, h)
	focused := m.focus == focusTree
	for i, r := range rows {
		out = append(out, m.treeRow(r, i == ci, focused, w))
	}
	blank := strings.Repeat(" ", w)
	for len(out) < h {
		out = append(out, blank)
	}
	return out
}

func (m *Model) treeRow(r tree.Row, cursor, focused bool, w int) string {
	st := m.st.text
	indent := strings.Repeat("  ", r.Depth)
	var text string
	switch {
	case r.Root:
		g := m.g.closed
		if r.Open {
			g = m.g.open
		}
		text = indent + g + " " + sanitize.OneLine(r.Label)
		st = m.st.accent.Bold(true)
	case r.Node == nil:
		text = indent + "  " + r.Label
		st = m.st.dim.Italic(true)
	case r.Node.Dir:
		g := m.g.closed
		if r.Open {
			g = m.g.open
		}
		text = indent + g + " " + sanitize.OneLine(r.Node.Name)
		st = m.st.dir
	default:
		text = indent + "  " + sanitize.OneLine(r.Node.Name)
		if r.Node.Submodule {
			st = m.st.dim
		}
		if r.Project == m.openProj && r.Node.Path == m.openRel && m.view != nil {
			st = m.st.openFile // TREE-06
		}
	}
	text = pad(trunc(" "+text, w, m.g.ellipsis), w)
	if cursor {
		if focused {
			st = st.Background(m.st.theme.SelectionBg)
		} else {
			st = st.Background(m.st.theme.CursorLineBg)
		}
	}
	return st.Render(text)
}

// ---- viewer ----

func (m *Model) renderViewer(w, h int) []string {
	if m.view == nil {
		return m.renderHint(w, h)
	}
	d := m.view.Doc()
	var stub string
	switch d.Kind {
	case viewer.Binary:
		stub = "Binary file, " + humanSize(d.Size)
	case viewer.TooLarge:
		stub = fmt.Sprintf("File is larger than %d MB (%s): not opened", m.cfg.OpenMaxMB, humanSize(d.Size))
	case viewer.Missing:
		stub = "File is not on disk"
	case viewer.Directory:
		stub = "This is a folder or a submodule"
	case viewer.Failed:
		stub = "Cannot read the file: " + sanitize.OneLine(fmt.Sprint(d.Err))
	default:
		if len(d.Lines) == 0 {
			stub = "Empty file"
		}
	}
	if stub != "" {
		return center([]string{m.st.dim.Render(trunc(stub, w-2, m.g.ellipsis))}, w, h)
	}

	gutter := m.view.Gutter()
	focused := m.focus == focusViewer || !m.sidebar
	out := make([]string, 0, h)
	for _, r := range m.view.Rows() {
		if r.Line < 0 {
			out = append(out, m.st.lineNr.Render(pad("~", w)))
			continue
		}
		onCursor := focused && r.Line == m.view.Cursor()
		var num string
		if r.First {
			num = fmt.Sprintf("%*d ", gutter-1, r.Line+1)
		} else {
			num = fmt.Sprintf("%*s ", gutter-1, m.g.wrap)
			if strWidth(num) > gutter {
				num = strings.Repeat(" ", gutter)
			}
		}
		nst := m.st.lineNr
		if onCursor {
			nst = nst.Background(m.st.theme.CursorLineBg).Foreground(m.st.theme.Text)
		}
		var spans []highlight.Span
		if r.Line < len(m.spans) {
			spans = m.spans[r.Line]
		}
		out = append(out, nst.Render(num)+m.renderSegment(d.Lines[r.Line], r.Segment, spans, onCursor, w-gutter))
	}
	return out
}

// renderSegment draws a line segment with highlighting; tabs are expanded.
func (m *Model) renderSegment(text string, seg viewer.Segment, spans []highlight.Span, cursor bool, w int) string {
	classes := m.st.classes
	if cursor {
		classes = m.st.classesOnCursor
	}
	var b strings.Builder
	col, used := seg.Col, 0
	tab := m.view.TabWidth()
	emit := func(s string, cl highlight.Class) {
		if s == "" {
			return
		}
		var exp string
		start := col
		exp, col = viewer.ExpandFrom(s, col, tab)
		used += col - start
		b.WriteString(classes[cl].Render(exp))
	}
	pos := seg.Start
	for _, sp := range spans {
		if sp.End <= pos {
			continue
		}
		if sp.Start >= seg.End {
			break
		}
		if sp.Start > pos {
			emit(text[pos:sp.Start], highlight.Plain)
			pos = sp.Start
		}
		end := min(sp.End, seg.End)
		emit(text[pos:end], sp.Class)
		pos = end
	}
	if pos < seg.End {
		emit(text[pos:seg.End], highlight.Plain)
	}
	if used < w {
		fill := strings.Repeat(" ", w-used)
		if cursor {
			b.WriteString(m.st.cursorLine.Render(fill))
		} else {
			b.WriteString(fill)
		}
	}
	return b.String()
}

// renderHint is the hint shown when no file is open (VIEW-10).
func (m *Model) renderHint(w, h int) []string {
	type item struct {
		ctx    keymap.Context
		action string
		text   string
	}
	items := []item{
		{keymap.Tree, "up", "up the tree"},
		{keymap.Tree, "down", "down the tree"},
		{keymap.Tree, "expand", "expand folder"},
		{keymap.Tree, "collapse", "collapse folder"},
		{keymap.Tree, "open", "open file"},
		{keymap.Global, "switch_focus", "focus: tree or file"},
		{keymap.Global, "pick_branch", "switch branch"},
		{keymap.Global, "recent_toggle", "only files from recent commits"},
		{keymap.Global, "recent_set", "how many commits"},
		{keymap.Global, "open_in_editor", "open in editor"},
		{keymap.Global, "help", "all keys"},
		{keymap.Global, "quit", "quit"},
	}
	keyW := 0
	for _, it := range items {
		keyW = max(keyW, strWidth(m.km.Hint(it.ctx, it.action, m.g.ascii)))
	}
	lines := []string{m.st.accent.Bold(true).Render("rv: code viewer"), ""}
	for _, it := range items {
		k := m.km.Hint(it.ctx, it.action, m.g.ascii)
		if k == "" {
			continue
		}
		lines = append(lines, m.st.key.Render(pad(k, keyW))+"  "+m.st.dim.Render(it.text))
	}
	return center(lines, w, h)
}

// center puts the lines in the middle of a w x h area.
func center(lines []string, w, h int) []string {
	maxW := 0
	for _, l := range lines {
		maxW = max(maxW, lipgloss.Width(l))
	}
	left := max((w-maxW)/2, 0)
	top := max((h-len(lines))/2, 0)
	out := make([]string, 0, h)
	blank := strings.Repeat(" ", w)
	for len(out) < top {
		out = append(out, blank)
	}
	for _, l := range lines {
		if len(out) >= h {
			break
		}
		lw := lipgloss.Width(l)
		if left+lw > w {
			l = ansi.TruncateWc(l, w-left, "")
			lw = lipgloss.Width(l)
		}
		out = append(out, strings.Repeat(" ", left)+l+strings.Repeat(" ", max(w-left-lw, 0)))
	}
	for len(out) < h {
		out = append(out, blank)
	}
	return out
}

func humanSize(n int64) string {
	switch {
	case n < 1<<10:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

// ---- bottom bar (UI-03) ----

func (m *Model) renderBottom() string {
	st := m.st
	if m.status.text != "" {
		s := st.bar
		switch m.status.kind {
		case statusWarn:
			s = st.barWarn
		case statusError:
			s = st.barErr
		}
		return line([]part{{" " + sanitize.OneLine(m.status.text), s}}, m.width, st.bar, m.g.ellipsis)
	}
	type hint struct {
		keys, text string
	}
	first := func(ctx keymap.Context, action string) string { return m.km.First(ctx, action, m.g.ascii) }
	pair := func(ctx keymap.Context, a, b string) string {
		x, y := first(ctx, a), first(ctx, b)
		if x == "" || y == "" {
			return x + y
		}
		return x + "/" + y
	}
	var hints []hint
	if m.focus == focusViewer || !m.sidebar {
		hints = []hint{
			{first(keymap.Viewer, "goto_line"), "go to line"},
			{first(keymap.Global, "switch_focus"), "to tree"},
		}
	} else {
		hints = []hint{
			{pair(keymap.Tree, "up", "down"), "move"},
			{first(keymap.Tree, "open"), "open"},
		}
	}
	hints = append(hints,
		hint{first(keymap.Global, "open_in_editor"), "editor"},
		hint{first(keymap.Global, "pick_branch"), "branch"},
		hint{first(keymap.Global, "recent_toggle"), "filter"},
		hint{first(keymap.Global, "help"), "help"},
		hint{first(keymap.Global, "quit"), "quit"},
	)
	parts := []part{{" ", st.bar}}
	for _, h := range hints {
		if h.keys == "" {
			continue
		}
		if len(parts) > 1 {
			parts = append(parts, part{"  ", st.bar})
		}
		parts = append(parts, part{h.keys, st.barAccent}, part{" " + h.text, st.barDim})
	}
	return line(parts, m.width, st.bar, m.g.ellipsis)
}

// ---- windows over the screen (UI-04) ----

func (m *Model) overlay(rows []string) []string {
	md := m.modal
	inner := min(md.width(m), m.width-6)
	maxRows := max(m.height-8, 1)
	title, body, footer := md.render(m, inner, maxRows)

	content := make([]string, 0, len(body)+4)
	content = append(content, m.st.modalTitle.Render(trunc(title, inner, m.g.ellipsis)), "")
	for _, b := range body {
		if lw := lipgloss.Width(b); lw < inner {
			b += strings.Repeat(" ", inner-lw)
		}
		content = append(content, b)
	}
	content = append(content, "", m.st.dim.Render(trunc(footer, inner, m.g.ellipsis)))
	// In lipgloss v2 the width includes the border and padding.
	box := m.st.modal.Width(inner + 4).Render(strings.Join(content, "\n"))
	boxLines := strings.Split(box, "\n")
	bw := lipgloss.Width(boxLines[0])
	x := max((m.width-bw)/2, 0)
	y := max((m.height-len(boxLines))/2, 0)
	for i, bl := range boxLines {
		r := y + i
		if r >= len(rows) {
			break
		}
		left := ansi.TruncateWc(rows[r], x, "")
		right := ansi.TruncateLeftWc(rows[r], x+bw, "")
		rows[r] = left + "\x1b[m" + bl + "\x1b[m" + right
	}
	return rows
}
