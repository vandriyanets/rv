package app

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"rv/internal/fuzzy"
	"rv/internal/git"
	"rv/internal/keymap"
	"rv/internal/sanitize"
)

// modal — окно поверх экрана (UI-04). В окне работают только привязки
// modal и выход, печатаемые символы уходят в поле ввода (KEY-01).
type modal interface {
	key(m *Model, msg tea.KeyPressMsg, action string) tea.Cmd
	// render возвращает заголовок, строки содержимого (со стилями, ширины
	// не больше inner) и подсказку внизу.
	render(m *Model, inner, maxRows int) (title string, rows []string, footer string)
	// width — желаемая внутренняя ширина окна.
	width(m *Model) int
}

// inputHolder — окно с полем ввода (для вставки из буфера).
type inputHolder interface {
	field() *textInput
	changed(m *Model)
}

// ---- поле ввода ----

// textInput — однострочное поле: Backspace, Ctrl+U — очистить, Ctrl+W —
// удалить слово. Эти клавиши не переназначаются.
type textInput struct {
	value []rune
}

func (t *textInput) String() string { return string(t.value) }

func (t *textInput) set(s string) { t.value = []rune(s) }

// handle возвращает true, если клавиша относится к полю ввода.
func (t *textInput) handle(msg tea.KeyPressMsg) bool {
	switch {
	case msg.Code == tea.KeyBackspace && msg.Mod == 0:
		if len(t.value) > 0 {
			t.value = t.value[:len(t.value)-1]
		}
	case msg.Keystroke() == "ctrl+u":
		t.value = nil
	case msg.Keystroke() == "ctrl+w":
		i := len(t.value)
		for i > 0 && unicode.IsSpace(t.value[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(t.value[i-1]) {
			i--
		}
		t.value = t.value[:i]
	case msg.Text != "" && !msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt):
		t.insert(msg.Text)
	default:
		return false
	}
	return true
}

func (t *textInput) insert(s string) {
	for _, r := range sanitize.OneLine(s) {
		if unicode.IsPrint(r) {
			t.value = append(t.value, r)
		}
	}
}

func (m *Model) renderInput(t *textInput, inner int) string {
	cursor := m.st.selection.Render(" ")
	text := m.st.text.Render(truncLeft(t.String(), inner-3))
	return m.st.accent.Render("> ") + text + cursor
}

// ---- список строк (сообщения, предупреждения, справка, отказ) ----

type listModal struct {
	title  string
	lines  []string
	offset int
}

func newListModal(title string, lines []string) *listModal {
	return &listModal{title: title, lines: lines}
}

func (l *listModal) width(m *Model) int {
	w := strWidth(l.title) + 4
	for _, s := range l.lines {
		w = max(w, strWidth(s))
	}
	return min(max(w, 40), 100)
}

func (l *listModal) key(m *Model, _ tea.KeyPressMsg, action string) tea.Cmd {
	page := max(m.height-8, 1)
	switch action {
	case "up":
		l.offset--
	case "down":
		l.offset++
	case "page_up":
		l.offset -= page
	case "page_down":
		l.offset += page
	case "accept", "cancel":
		m.closeModal()
	}
	l.offset = min(max(l.offset, 0), max(len(l.lines)-page, 0))
	return nil
}

func (l *listModal) render(m *Model, inner, maxRows int) (string, []string, string) {
	l.offset = min(l.offset, max(len(l.lines)-maxRows, 0))
	end := min(l.offset+maxRows, len(l.lines))
	rows := make([]string, 0, end-l.offset)
	for _, s := range l.lines[l.offset:end] {
		rows = append(rows, m.st.text.Render(trunc(s, inner, m.g.ellipsis)))
	}
	footer := m.km.Hint(keymap.Modal, "accept", m.g.ascii) + " / " + m.km.Hint(keymap.Modal, "cancel", m.g.ascii) + " — закрыть"
	if len(l.lines) > maxRows {
		footer = m.km.Hint(keymap.Modal, "up", m.g.ascii) + " " + m.km.Hint(keymap.Modal, "down", m.g.ascii) +
			fmt.Sprintf(" — прокрутка (%d–%d из %d)   ", l.offset+1, end, len(l.lines)) + footer
	}
	return l.title, rows, footer
}

// ---- ввод значения (переход к строке, N коммитов) ----

type inputModal struct {
	title  string
	input  textInput
	accept func(string) tea.Cmd
}

func newInputModal(title, value string, accept func(string) tea.Cmd) *inputModal {
	im := &inputModal{title: title, accept: accept}
	im.input.set(value)
	return im
}

func (im *inputModal) field() *textInput { return &im.input }
func (im *inputModal) changed(*Model)    {}

func (im *inputModal) width(m *Model) int { return min(max(strWidth(im.title)+4, 40), 80) }

func (im *inputModal) key(m *Model, msg tea.KeyPressMsg, action string) tea.Cmd {
	if im.input.handle(msg) {
		return nil
	}
	switch action {
	case "accept":
		m.closeModal()
		return im.accept(im.input.String())
	case "cancel":
		m.closeModal()
	}
	return nil
}

func (im *inputModal) render(m *Model, inner, _ int) (string, []string, string) {
	footer := m.km.Hint(keymap.Modal, "accept", m.g.ascii) + " — применить   " +
		m.km.Hint(keymap.Modal, "cancel", m.g.ascii) + " — отмена"
	return im.title, []string{m.renderInput(&im.input, inner)}, footer
}

// ---- окно веток (BR-01, BR-08) ----

type branchModal struct {
	proj     int
	projName string
	loading  bool
	err      error
	all      []git.Branch
	names    []string
	input    textInput
	matches  []fuzzy.Match
	sel      int
	offset   int
}

func newBranchModal(p *project) *branchModal {
	return &branchModal{proj: p.idx, projName: p.name, loading: true}
}

func (b *branchModal) field() *textInput { return &b.input }
func (b *branchModal) changed(*Model)    { b.refilter() }

func (b *branchModal) setBranches(bs []git.Branch, err error) {
	b.loading, b.err, b.all = false, err, bs
	b.names = make([]string, len(bs))
	for i, br := range bs {
		b.names[i] = br.Name()
	}
	b.refilter()
}

func (b *branchModal) refilter() {
	b.matches = fuzzy.Find(b.input.String(), b.names)
	b.sel, b.offset = 0, 0
}

func (b *branchModal) width(m *Model) int { return min(m.width-6, 110) }

func (b *branchModal) key(m *Model, msg tea.KeyPressMsg, action string) tea.Cmd {
	if b.input.handle(msg) {
		b.refilter()
		return nil
	}
	page := max(m.height-10, 1)
	switch action {
	case "up":
		b.sel--
	case "down":
		b.sel++
	case "page_up":
		b.sel -= page
	case "page_down":
		b.sel += page
	case "cancel":
		m.closeModal()
		return nil
	case "accept":
		if len(b.matches) == 0 {
			return nil
		}
		br := b.all[b.matches[b.sel].Index]
		m.closeModal()
		if br.Current {
			return m.setStatus("Уже на ветке "+sanitize.OneLine(br.Short), statusInfo)
		}
		return m.switchTo(m.projects[b.proj], br)
	}
	b.sel = min(max(b.sel, 0), max(len(b.matches)-1, 0))
	return nil
}

func (b *branchModal) render(m *Model, inner, maxRows int) (string, []string, string) {
	title := "Ветки: " + sanitize.OneLine(b.projName)
	rows := []string{
		m.renderInput(&b.input, inner),
		m.st.dim.Render(trunc("Удалённые ветки — по состоянию последнего fetch.", inner, m.g.ellipsis)),
	}
	listRows := maxRows - len(rows)
	switch {
	case b.loading:
		rows = append(rows, m.st.dim.Render("Загрузка"+m.g.ellipsis))
	case b.err != nil:
		rows = append(rows, m.st.err.Render(trunc(sanitize.OneLine(b.err.Error()), inner, m.g.ellipsis)))
	case len(b.matches) == 0:
		rows = append(rows, m.st.dim.Render("Нет подходящих веток"))
	default:
		if b.sel < b.offset {
			b.offset = b.sel
		}
		if b.sel >= b.offset+listRows {
			b.offset = b.sel - listRows + 1
		}
		nameW := min(max(inner*45/100, 16), 50)
		now := m.now()
		for i := b.offset; i < len(b.matches) && i < b.offset+listRows; i++ {
			mt := b.matches[i]
			br := b.all[mt.Index]
			selected := i == b.sel
			rows = append(rows, m.branchRow(br, b.names[mt.Index], mt.Positions, selected, inner, nameW, now))
		}
	}
	footer := m.km.Hint(keymap.Modal, "accept", m.g.ascii) + " — переключить   " +
		m.km.Hint(keymap.Modal, "cancel", m.g.ascii) + " — закрыть   буквы — поиск"
	return title, rows, footer
}

func (m *Model) branchRow(br git.Branch, name string, pos []int, selected bool, inner, nameW int, now time.Time) string {
	base, hl, dim := m.st.text, m.st.accent.Bold(true), m.st.dim
	if selected {
		base = base.Background(m.st.theme.SelectionBg)
		hl = hl.Background(m.st.theme.SelectionBg)
		dim = dim.Background(m.st.theme.SelectionBg)
	}
	marker := "  "
	if br.Current {
		marker = m.g.current + " "
	}
	var b strings.Builder
	b.WriteString(base.Render(marker))
	shown := trunc(sanitize.OneLine(name), nameW, m.g.ellipsis)
	isPos := map[int]bool{}
	for _, p := range pos {
		isPos[p] = true
	}
	for i, r := range shown {
		if isPos[i] {
			b.WriteString(hl.Render(string(r)))
		} else {
			b.WriteString(base.Render(string(r)))
		}
	}
	used := 2 + strWidth(shown)
	b.WriteString(base.Render(strings.Repeat(" ", max(nameW-strWidth(shown), 0)+2)))
	used += max(nameW-strWidth(shown), 0) + 2
	age := fmt.Sprintf("%-8s", age(now, br.Time))
	b.WriteString(dim.Render(age))
	used += strWidth(age)
	if rest := inner - used; rest > 0 {
		subj := trunc(sanitize.OneLine(br.Subject), rest, m.g.ellipsis)
		b.WriteString(dim.Render(subj))
		used += strWidth(subj)
	}
	if used < inner {
		b.WriteString(base.Render(strings.Repeat(" ", inner-used)))
	}
	return b.String()
}

// age — возраст коммита: «5 мин», «3 ч», «2 дн», «4 нед», «6 мес», «2 г».
func age(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d мин", max(int(d.Minutes()), 0))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d ч", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%d дн", int(d.Hours()/24))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%d нед", int(d.Hours()/24/7))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%d мес", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%d г", int(d.Hours()/24/365))
}

// ---- справка (KEY-05) ----

func (m *Model) helpModal() modal {
	var lines []string
	section := func(title string, ctx keymap.Context) {
		lines = append(lines, title)
		for _, a := range keymap.Actions {
			if a.Context != ctx || a.Stage > keymap.Stage {
				continue
			}
			keys := m.km.Hint(ctx, a.ID, m.g.ascii)
			if keys == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("  %-22s %s", keys, a.Title))
		}
		lines = append(lines, "")
	}
	section("Везде", keymap.Global)
	section("Дерево файлов", keymap.Tree)
	section("Просмотр файла", keymap.Viewer)
	section("Окна", keymap.Modal)
	lines = append(lines,
		"Поле ввода: Backspace, Ctrl+U — очистить, Ctrl+W — удалить слово.",
		"",
		"Настройки: "+sanitize.OneLine(m.cfg.Path),
		"Пример со значениями по умолчанию: rv --print-config",
		"Клавиши переназначаются в [keys.<контекст>]; \"none\" снимает привязку.",
	)
	return newListModal("Справка rv", lines)
}
