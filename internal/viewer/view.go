package viewer

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Segment — часть логической строки, занимающая одну экранную строку.
type Segment struct {
	Start, End int // байтовые границы в строке
	Col        int // колонка начала сегмента в логической строке (для табуляции)
}

// Row — экранная строка области просмотра.
type Row struct {
	Line  int // индекс логической строки; -1 — пустая строка за концом файла
	Seg   int // номер сегмента в строке
	First bool
	Segment
}

// View — курсор и прокрутка документа с переносом строк (VIEW-02, VIEW-03, VIEW-07).
type View struct {
	doc      *Doc
	tabWidth int
	width    int // ширина области вместе с номерами строк
	height   int

	cursor  int // логическая строка курсора
	topLine int // первая видимая экранная строка: строка и её сегмент
	topSeg  int

	cache map[int][]Segment
}

// New создаёт вид документа.
func New(doc *Doc, tabWidth int) *View {
	if tabWidth < 1 {
		tabWidth = 4
	}
	return &View{doc: doc, tabWidth: tabWidth, width: 80, height: 1, cache: map[int][]Segment{}}
}

// Doc возвращает документ.
func (v *View) Doc() *Doc { return v.doc }

// Cursor — логическая строка курсора (с нуля).
func (v *View) Cursor() int { return v.cursor }

// LineCount — число строк.
func (v *View) LineCount() int { return len(v.doc.Lines) }

// Gutter — ширина колонки номеров вместе с пробелом после неё.
func (v *View) Gutter() int {
	return len(strconv.Itoa(max(len(v.doc.Lines), 1))) + 1
}

// TextWidth — ширина текста без номеров.
func (v *View) TextWidth() int {
	if w := v.width - v.Gutter(); w > 1 {
		return w
	}
	return 1
}

// SetSize задаёт размер области.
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

// Replace подставляет перечитанный документ, курсор остаётся на месте (VIEW-08).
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

// Segments переносит строку по ширине текста (VIEW-03, VIEW-04).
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

// wrap делит строку на сегменты шириной не больше width колонок.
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
				// Табуляция в начале сегмента: ширина считается от новой колонки.
				_, w = clusterAt(s[i:], col, tab)
			}
		}
		col += w
		i += len(cluster)
	}
	return append(segs, Segment{Start: start, End: len(s), Col: startCol})
}

// clusterAt возвращает первую графему строки и её ширину на колонке col.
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

// Expand возвращает текст сегмента с раскрытой табуляцией. Колонки
// считаются от начала логической строки.
func (v *View) Expand(line string, seg Segment) string {
	s, _ := ExpandFrom(line[seg.Start:seg.End], seg.Col, v.tabWidth)
	return s
}

// ExpandFrom раскрывает табуляцию в куске строки, который начинается на
// колонке col. Возвращает текст и колонку после него.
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

// TabWidth — ширина табуляции.
func (v *View) TabWidth() int { return v.tabWidth }

// Rows возвращает видимые экранные строки.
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

// ---- движение курсора ----

// rowsBefore — сколько экранных строк от верха области до начала line.
// Для верхней частично прокрученной строки значение отрицательное; для строк
// выше области — нет смысла, вызывающий код проверяет line >= topLine.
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

// onScreen — хотя бы часть строки видна.
func (v *View) onScreen(line int) bool {
	return line >= v.topLine && v.rowsBefore(line) < v.height
}

// lineStartVisible — видна первая экранная строка line.
func (v *View) lineStartVisible(line int) bool {
	if line < v.topLine || line == v.topLine && v.topSeg > 0 {
		return false
	}
	return v.rowsBefore(line) < v.height
}

// lineEndVisible — видна последняя экранная строка line.
func (v *View) lineEndVisible(line int) bool {
	if line < v.topLine {
		return false
	}
	return v.rowsBefore(line)+v.rows(line) <= v.height
}

// Down — вниз: длинная строка сначала прокручивается, потом курсор
// переходит на следующую (VIEW-03).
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

// Up — вверх, симметрично Down.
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

// revealDown прокручивает, пока строка курсора не станет видна целиком;
// строка выше экрана показывается с начала.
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

// revealUp показывает строку курсора, ушедшую выше области: короткую —
// целиком, длинную — с конца, чтобы «вверх» дальше прокручивал её.
func (v *View) revealUp() {
	if v.lineStartVisible(v.cursor) {
		return
	}
	v.topLine, v.topSeg = v.cursor, 0
	if r := v.rows(v.cursor); r > v.height {
		v.topSeg = r - v.height
	}
}

// scrollRows сдвигает видимую область на n экранных строк.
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

// atBottom — последняя экранная строка файла уже внизу экрана.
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

// clampTop убирает пустоту под концом файла, если файл длиннее экрана.
func (v *View) clampTop() {
	if len(v.doc.Lines) == 0 {
		v.topLine, v.topSeg = 0, 0
		return
	}
	// Отсчитываем height строк от конца файла.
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

// ensureVisible ставит строку курсора в видимую область, если её не видно.
func (v *View) ensureVisible() {
	if !v.lineStartVisible(v.cursor) {
		v.topLine, v.topSeg = v.cursor, 0
	}
	v.clampTop()
}

// visibleLines — сколько логических строк видно на экране (не меньше 1).
func (v *View) visibleLines() int {
	n, rows := 0, -v.topSeg
	for l := v.topLine; l < len(v.doc.Lines) && rows < v.height; l++ {
		rows += v.rows(l)
		n++
	}
	return max(n-1, 1)
}

// PageDown и PageUp — на страницу.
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

// Top и Bottom — начало и конец файла.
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

// Goto переходит к строке n (с единицы); строка ставится в треть экрана.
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
