package viewer

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Segment is the part of a logical line that takes one screen row.
type Segment struct {
	Start, End int // byte bounds in the line
	Col        int // column where the segment starts in the logical line (for tabs)
}

// Row is a screen row of the viewer.
type Row struct {
	Line  int // logical line index; -1 is an empty row after the end of the file
	Seg   int // segment number in the line
	First bool
	Segment
}

// View is the cursor and scrolling of a document with wrapped lines (VIEW-02, VIEW-03, VIEW-07).
type View struct {
	doc      *Doc
	tabWidth int
	width    int // width of the area including line numbers
	height   int

	cursor  int // logical line of the cursor
	topLine int // first visible screen row: the line and its segment
	topSeg  int

	cache map[int][]Segment
}

// New creates a view of a document.
func New(doc *Doc, tabWidth int) *View {
	if tabWidth < 1 {
		tabWidth = 4
	}
	return &View{doc: doc, tabWidth: tabWidth, width: 80, height: 1, cache: map[int][]Segment{}}
}

// Doc returns the document.
func (v *View) Doc() *Doc { return v.doc }

// Cursor is the logical line of the cursor (zero based).
func (v *View) Cursor() int { return v.cursor }

// LineCount is the number of lines.
func (v *View) LineCount() int { return len(v.doc.Lines) }

// Gutter is the width of the line number column including the space after it.
func (v *View) Gutter() int {
	return len(strconv.Itoa(max(len(v.doc.Lines), 1))) + 1
}

// TextWidth is the text width without line numbers.
func (v *View) TextWidth() int {
	if w := v.width - v.Gutter(); w > 1 {
		return w
	}
	return 1
}

// SetSize sets the area size.
func (v *View) SetSize(w, h int) {
	if h < 1 {
		h = 1
	}
	if w != v.width {
		v.cache = map[int][]Segment{}
	}
	v.width, v.height = w, h
	v.clampTop()
}

// Replace puts in a reloaded document; the cursor stays in place (VIEW-08).
func (v *View) Replace(doc *Doc) {
	v.doc = doc
	v.cache = map[int][]Segment{}
	if v.cursor >= len(doc.Lines) {
		v.cursor = max(len(doc.Lines)-1, 0)
	}
	if v.topLine >= len(doc.Lines) {
		v.topLine, v.topSeg = max(len(doc.Lines)-1, 0), 0
	}
	v.topSeg = min(v.topSeg, max(v.rows(v.topLine)-1, 0))
	v.ensureVisible()
}

// Segments wraps a line to the text width (VIEW-03, VIEW-04).
func (v *View) Segments(line int) []Segment {
	if segs, ok := v.cache[line]; ok {
		return segs
	}
	segs := wrap(v.doc.Lines[line], v.TextWidth(), v.tabWidth)
	if len(v.cache) > 4096 {
		v.cache = map[int][]Segment{}
	}
	v.cache[line] = segs
	return segs
}

func (v *View) rows(line int) int {
	if line < 0 || line >= len(v.doc.Lines) {
		return 1
	}
	return len(v.Segments(line))
}

// wrap splits a line into segments at most width columns wide.
func wrap(s string, width, tab int) []Segment {
	if isPlainASCII(s) {
		if len(s) <= width {
			return []Segment{{Start: 0, End: len(s)}}
		}
		segs := make([]Segment, 0, len(s)/width+1)
		for i := 0; i < len(s); i += width {
			segs = append(segs, Segment{Start: i, End: min(i+width, len(s)), Col: i})
		}
		return segs
	}
	var segs []Segment
	start, startCol, col := 0, 0, 0
	for i := 0; i < len(s); {
		cluster, w := clusterAt(s[i:], col, tab)
		if col-startCol+w > width && col > startCol {
			segs = append(segs, Segment{Start: start, End: i, Col: startCol})
			start, startCol = i, col
			if cluster == "\t" {
				// A tab at the start of a segment: its width counts from the new column.
				_, w = clusterAt(s[i:], col, tab)
			}
		}
		col += w
		i += len(cluster)
	}
	return append(segs, Segment{Start: start, End: len(s), Col: startCol})
}

// clusterAt returns the first grapheme of the string and its width at column col.
func clusterAt(s string, col, tab int) (string, int) {
	if s[0] == '\t' {
		return "\t", tab - col%tab
	}
	if s[0] < 0x80 {
		return s[:1], 1
	}
	cluster, w := ansi.FirstGraphemeCluster(s, ansi.WcWidth)
	if cluster == "" {
		return s[:1], 1
	}
	return cluster, w
}

func isPlainASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c >= 0x7f {
			return false
		}
	}
	return true
}

// Expand returns the segment text with tabs expanded. Columns count from
// the start of the logical line.
func (v *View) Expand(line string, seg Segment) string {
	s, _ := ExpandFrom(line[seg.Start:seg.End], seg.Col, v.tabWidth)
	return s
}

// ExpandFrom expands tabs in a piece of a line that starts at column col.
// It returns the text and the column after it.
func ExpandFrom(part string, col, tab int) (string, int) {
	if !strings.Contains(part, "\t") {
		if isPlainASCII(part) {
			return part, col + len(part)
		}
		return part, col + ansi.StringWidthWc(part)
	}
	var b strings.Builder
	for i := 0; i < len(part); {
		cluster, w := clusterAt(part[i:], col, tab)
		if cluster == "\t" {
			b.WriteString(strings.Repeat(" ", w))
		} else {
			b.WriteString(cluster)
		}
		col += w
		i += len(cluster)
	}
	return b.String(), col
}

// TabWidth is the tab width.
func (v *View) TabWidth() int { return v.tabWidth }

// Rows returns the visible screen rows.
func (v *View) Rows() []Row {
	out := make([]Row, 0, v.height)
	line, seg := v.topLine, v.topSeg
	for len(out) < v.height {
		if line >= len(v.doc.Lines) {
			out = append(out, Row{Line: -1})
			continue
		}
		segs := v.Segments(line)
		out = append(out, Row{Line: line, Seg: seg, First: seg == 0, Segment: segs[seg]})
		seg++
		if seg >= len(segs) {
			line, seg = line+1, 0
		}
	}
	return out
}

// ---- cursor movement ----

// rowsBefore is the number of screen rows from the top of the area to the start
// of line. It is negative for the partly scrolled top line; for lines above the
// area it means nothing, so callers check line >= topLine.
func (v *View) rowsBefore(line int) int {
	n := -v.topSeg
	for l := v.topLine; l < line; l++ {
		n += v.rows(l)
		if n > v.height {
			return n
		}
	}
	return n
}

// onScreen reports that at least part of the line is visible.
func (v *View) onScreen(line int) bool {
	return line >= v.topLine && v.rowsBefore(line) < v.height
}

// lineStartVisible reports that the first screen row of line is visible.
func (v *View) lineStartVisible(line int) bool {
	if line < v.topLine || line == v.topLine && v.topSeg > 0 {
		return false
	}
	return v.rowsBefore(line) < v.height
}

// lineEndVisible reports that the last screen row of line is visible.
func (v *View) lineEndVisible(line int) bool {
	if line < v.topLine {
		return false
	}
	return v.rowsBefore(line)+v.rows(line) <= v.height
}

// Down moves down: a long line scrolls first, then the cursor moves to the
// next line (VIEW-03).
func (v *View) Down() {
	if len(v.doc.Lines) == 0 {
		return
	}
	if v.onScreen(v.cursor) && !v.lineEndVisible(v.cursor) {
		v.scrollRows(1)
		return
	}
	if v.cursor < len(v.doc.Lines)-1 {
		v.cursor++
		v.revealDown()
	}
}

// Up moves up, the mirror of Down.
func (v *View) Up() {
	if len(v.doc.Lines) == 0 {
		return
	}
	if v.topLine == v.cursor && v.topSeg > 0 {
		v.scrollRows(-1)
		return
	}
	if v.cursor > 0 {
		v.cursor--
		v.revealUp()
	}
}

// revealDown scrolls until the cursor line is fully visible; a line above
// the screen is shown from its start.
func (v *View) revealDown() {
	for !v.lineEndVisible(v.cursor) {
		if v.topLine == v.cursor && v.topSeg == 0 {
			return
		}
		if !v.scrollRows(1) {
			return
		}
	}
}

// revealUp shows a cursor line that went above the area: a short one in full,
// a long one from its end, so that "up" keeps scrolling through it.
func (v *View) revealUp() {
	if v.lineStartVisible(v.cursor) {
		return
	}
	v.topLine, v.topSeg = v.cursor, 0
	if r := v.rows(v.cursor); r > v.height {
		v.topSeg = r - v.height
	}
}

// scrollRows moves the visible area by n screen rows.
func (v *View) scrollRows(n int) bool {
	moved := false
	for ; n > 0; n-- {
		if v.atBottom() {
			break
		}
		v.topSeg++
		if v.topSeg >= v.rows(v.topLine) {
			v.topLine, v.topSeg = v.topLine+1, 0
		}
		moved = true
	}
	for ; n < 0; n++ {
		if v.topLine == 0 && v.topSeg == 0 {
			break
		}
		v.topSeg--
		if v.topSeg < 0 {
			v.topLine--
			v.topSeg = v.rows(v.topLine) - 1
		}
		moved = true
	}
	return moved
}

// atBottom reports that the last screen row of the file is already at the bottom.
func (v *View) atBottom() bool {
	n := -v.topSeg
	for l := v.topLine; l < len(v.doc.Lines); l++ {
		n += v.rows(l)
		if n > v.height {
			return false
		}
	}
	return true
}

// clampTop removes empty space below the end of the file if the file is longer than the screen.
func (v *View) clampTop() {
	if len(v.doc.Lines) == 0 {
		v.topLine, v.topSeg = 0, 0
		return
	}
	// Count height rows back from the end of the file.
	n := 0
	l := len(v.doc.Lines) - 1
	for ; l >= 0; l-- {
		n += v.rows(l)
		if n >= v.height {
			break
		}
	}
	if l < 0 {
		v.topLine, v.topSeg = 0, 0
		return
	}
	maxLine, maxSeg := l, n-v.height
	if v.topLine > maxLine || v.topLine == maxLine && v.topSeg > maxSeg {
		v.topLine, v.topSeg = maxLine, maxSeg
	}
}

// ensureVisible brings the cursor line into the visible area if it is not visible.
func (v *View) ensureVisible() {
	if !v.lineStartVisible(v.cursor) {
		v.topLine, v.topSeg = v.cursor, 0
	}
	v.clampTop()
}

// visibleLines is how many logical lines are visible on screen (at least 1).
func (v *View) visibleLines() int {
	n, rows := 0, -v.topSeg
	for l := v.topLine; l < len(v.doc.Lines) && rows < v.height; l++ {
		rows += v.rows(l)
		n++
	}
	return max(n-1, 1)
}

// PageDown and PageUp move by a page.
func (v *View) PageDown() {
	if len(v.doc.Lines) == 0 {
		return
	}
	step := v.visibleLines()
	v.cursor = min(v.cursor+step, len(v.doc.Lines)-1)
	v.topLine, v.topSeg = v.cursor, 0
	v.clampTop()
}

func (v *View) PageUp() {
	if len(v.doc.Lines) == 0 {
		return
	}
	step := v.visibleLines()
	v.cursor = max(v.cursor-step, 0)
	v.topLine, v.topSeg = v.cursor, 0
	v.clampTop()
}

// Top and Bottom go to the start and the end of the file.
func (v *View) Top() {
	v.cursor, v.topLine, v.topSeg = 0, 0, 0
}

func (v *View) Bottom() {
	if len(v.doc.Lines) == 0 {
		return
	}
	v.cursor = len(v.doc.Lines) - 1
	v.topLine, v.topSeg = v.cursor, 0
	v.clampTop()
}

// Goto goes to line n (one based); the line is placed a third down the screen.
func (v *View) Goto(n int) {
	if len(v.doc.Lines) == 0 {
		return
	}
	v.cursor = min(max(n-1, 0), len(v.doc.Lines)-1)
	v.topLine, v.topSeg = v.cursor, 0
	for back := v.height / 3; back > 0; back-- {
		if !v.scrollRows(-1) {
			break
		}
	}
	v.clampTop()
}
