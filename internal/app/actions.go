package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"rv/internal/git"
	"rv/internal/keymap"
	"rv/internal/sanitize"
)

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	if m.modal != nil {
		action, _ := m.km.Lookup(keymap.Modal, key)
		if action == "quit" {
			return m.quit()
		}
		return m.modal.key(m, msg, action)
	}
	if m.width < minWidth || m.height < minHeight {
		if a, _ := m.km.Lookup(keymap.Global, key); a == "quit" {
			return m.quit()
		}
		return nil
	}
	ctx := keymap.Tree
	if m.focus == focusViewer || !m.sidebar {
		ctx = keymap.Viewer
	}
	// Имена действий контекстов и global не пересекаются: всё, что не
	// действие контекста, обрабатывает global.
	action, ok := m.km.Lookup(ctx, key)
	if !ok {
		return nil
	}
	if ctx == keymap.Tree {
		return m.treeAction(action)
	}
	return m.viewerAction(action)
}

// quit завершает rv. Идущий git switch не прерывается (GIT-03): rv
// дожидается его и выходит сразу после.
func (m *Model) quit() tea.Cmd {
	if m.switching {
		m.quitAfterSwitch = true
		return m.setStatus("Выход после окончания переключения ветки"+m.g.ellipsis, statusInfo)
	}
	return tea.Quit
}

func (m *Model) global(action string) tea.Cmd {
	switch action {
	case "quit":
		return m.quit()
	case "help":
		m.pushModal(m.helpModal())
	case "toggle_sidebar":
		m.sidebar = !m.sidebar
		if !m.sidebar {
			m.focus = focusViewer
		}
		m.layout()
	case "switch_focus":
		if !m.sidebar {
			return nil
		}
		if m.focus == focusTree {
			if m.view == nil {
				return m.setStatus("Сначала откройте файл", statusInfo)
			}
			m.focus = focusViewer
		} else {
			m.focus = focusTree
		}
	case "pick_branch":
		return m.openBranches()
	case "recent_toggle":
		return m.toggleFilter()
	case "recent_set":
		m.pushModal(newInputModal(
			fmt.Sprintf("Файлы из N последних коммитов: N от 1 до 10000 (сейчас %d)", m.recentN),
			strconv.Itoa(m.recentN), m.setRecentN))
	case "refresh":
		return m.refreshAll()
	case "open_in_editor":
		return m.openInEditor()
	}
	return nil
}

func (m *Model) treeAction(action string) tea.Cmd {
	switch action {
	case "up":
		m.tree.Move(-1)
	case "down":
		m.tree.Move(1)
	case "page_up":
		m.tree.Page(-1)
	case "page_down":
		m.tree.Page(1)
	case "top":
		m.tree.Top()
	case "bottom":
		m.tree.Bottom()
	case "expand":
		m.tree.Expand()
	case "collapse":
		m.tree.Collapse()
	case "open":
		if r, ok := m.tree.Activate(); ok {
			return m.openFile(r.Project, r.Node.Path)
		}
	default:
		return m.global(action)
	}
	return nil
}

func (m *Model) viewerAction(action string) tea.Cmd {
	v := m.view
	if v == nil {
		return m.global(action)
	}
	switch action {
	case "up":
		v.Up()
	case "down":
		v.Down()
	case "page_up":
		v.PageUp()
	case "page_down":
		v.PageDown()
	case "top":
		v.Top()
	case "bottom":
		v.Bottom()
	case "goto_line":
		if v.LineCount() == 0 {
			return nil
		}
		m.pushModal(newInputModal(
			fmt.Sprintf("Перейти к строке: 1–%d", v.LineCount()), "", m.gotoLine))
	default:
		return m.global(action)
	}
	return nil
}

func (m *Model) gotoLine(s string) tea.Cmd {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 {
		return m.setStatus("Номер строки — целое число больше 0", statusError)
	}
	if m.view != nil {
		m.view.Goto(n)
		m.focus = focusViewer
	}
	return nil
}

// ---- фильтр N коммитов (FILT) ----

func (m *Model) toggleFilter() tea.Cmd {
	if !m.filter && !m.anyGit() {
		return m.setStatus("Фильтр по коммитам работает только в git-проектах: здесь git нет", statusWarn)
	}
	m.filter = !m.filter
	m.tree.SetFilterMode(m.filter)
	var cmds []tea.Cmd
	if m.filter {
		for _, p := range m.projects {
			cmds = append(cmds, p.loadRecent(m.recentN))
		}
	}
	m.syncTree()
	return tea.Batch(cmds...)
}

func (m *Model) setRecentN(s string) tea.Cmd {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 10000 {
		return m.setStatus("N — целое число от 1 до 10000", statusError)
	}
	if !m.anyGit() {
		return m.setStatus("Фильтр по коммитам работает только в git-проектах: здесь git нет", statusWarn)
	}
	m.recentN = n
	if !m.filter {
		m.filter = true
		m.tree.SetFilterMode(true)
	}
	var cmds []tea.Cmd
	for _, p := range m.projects {
		cmds = append(cmds, p.loadRecent(n))
	}
	m.syncTree()
	return tea.Batch(cmds...)
}

// ---- обновление (F5) ----

func (m *Model) refreshAll() tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range m.projects {
		cmds = append(cmds, p.readHead(), p.loadFiles(m.cfg.Ignore), p.loadStatus())
		if p.isGit() {
			p.stamp = p.repo.Stamp()
		}
		if m.filter {
			cmds = append(cmds, p.loadRecent(m.recentN))
		}
	}
	if m.openAbs != "" {
		cmds = append(cmds, m.loadDoc(m.openAbs, true))
	}
	m.syncTree()
	cmds = append(cmds, m.setStatus("Обновлено", statusInfo))
	return tea.Batch(cmds...)
}

// ---- ветки (BR) ----

type branchesMsg struct {
	proj     int
	branches []git.Branch
	err      error
	startup  bool // RUN-05: найти ветку и переключиться
}

type switchMsg struct {
	proj   int
	branch git.Branch
	err    error
}

func loadBranches(p *project, startup bool) tea.Cmd {
	idx, run := p.idx, p.run
	return func() tea.Msg {
		bs, err := run.Branches(bg)
		return branchesMsg{proj: idx, branches: bs, err: err, startup: startup}
	}
}

func (m *Model) openBranches() tea.Cmd {
	p := m.activeProject()
	if p == nil || !p.isGit() {
		return m.setStatus("Проект не в git: веток нет", statusWarn)
	}
	if m.switching {
		return m.setStatus("Переключение уже идёт", statusInfo)
	}
	m.pushModal(newBranchModal(p))
	return loadBranches(p, false)
}

func (m *Model) startupSwitch() tea.Cmd {
	for _, p := range m.projects {
		if p.isGit() {
			return loadBranches(p, true)
		}
	}
	name := m.pendingBranch
	m.pendingBranch = ""
	return m.setStatus("Ветка "+name+" не переключена: проект не в git", statusError)
}

func (m *Model) onBranches(msg branchesMsg) tea.Cmd {
	if msg.startup {
		name := m.pendingBranch
		m.pendingBranch = ""
		if msg.err != nil {
			return m.setStatus("Не получить список веток: "+sanitize.OneLine(msg.err.Error()), statusError)
		}
		b, ok := findBranch(msg.branches, name)
		if !ok {
			return m.setStatus("Ветка не найдена: "+sanitize.OneLine(name), statusError)
		}
		if b.Current {
			return nil
		}
		return m.switchTo(m.projects[msg.proj], b)
	}
	if bm, ok := m.modal.(*branchModal); ok && bm.proj == msg.proj {
		bm.setBranches(msg.branches, msg.err)
	}
	return nil
}

// findBranch ищет ветку по имени: локальная, затем «remote/имя», затем
// удалённая с таким именем (сначала origin).
func findBranch(bs []git.Branch, name string) (git.Branch, bool) {
	for _, b := range bs {
		if b.Remote == "" && b.Short == name {
			return b, true
		}
	}
	for _, b := range bs {
		if b.Name() == name {
			return b, true
		}
	}
	var found *git.Branch
	for i, b := range bs {
		if b.Remote != "" && b.Short == name && (found == nil || b.Remote == "origin") {
			found = &bs[i]
		}
	}
	if found != nil {
		return *found, true
	}
	return git.Branch{}, false
}

func (m *Model) switchTo(p *project, b git.Branch) tea.Cmd {
	m.switching = true
	idx, run := p.idx, p.run
	return tea.Batch(
		m.setStatus("Переключение на "+sanitize.OneLine(b.Name())+m.g.ellipsis, statusInfo),
		func() tea.Msg { return switchMsg{proj: idx, branch: b, err: run.Switch(bg, b)} },
	)
}

func (m *Model) onSwitch(msg switchMsg) tea.Cmd {
	m.switching = false
	if m.quitAfterSwitch {
		return tea.Quit
	}
	m.status.text = "" // «Переключение на …» больше не актуально
	p := m.project(msg.proj)
	if p == nil {
		return nil
	}
	target := sanitize.OneLine(msg.branch.Name())
	var dirty *git.DirtyError
	var gerr *git.Error
	switch {
	case msg.err == nil:
		cmds := m.refreshProject(p)
		cmds = append(cmds, m.setStatus("Ветка переключена: "+sanitize.OneLine(msg.branch.Short), statusInfo))
		return tea.Batch(cmds...)
	case errors.As(msg.err, &dirty):
		m.pushModal(m.refusalModal(p, target, dirty.Files))
		return tea.Batch(p.loadStatus())
	case errors.As(msg.err, &gerr):
		lines := []string{"git отказался переключать на " + target + ":", ""}
		for _, l := range trimLines(gerr.Message()) {
			lines = append(lines, sanitize.OneLine(l))
		}
		lines = append(lines, "", "rv ничего не менял.")
		m.pushModal(newListModal("Ветка не переключена", lines))
		return nil
	default:
		return m.setStatus("Ветка не переключена: "+sanitize.OneLine(msg.err.Error()), statusError)
	}
}

// refusalModal — окно отказа при грязном дереве (BR-04, ENV-07).
func (m *Model) refusalModal(p *project, target string, files []string) modal {
	lines := []string{
		"Переключение на " + target + " не выполнено:",
		"в рабочей папке есть изменённые файлы.",
		"",
	}
	const shown = 20
	for i, f := range files {
		if i == shown {
			rest := len(files) - shown
			lines = append(lines, fmt.Sprintf("%s и ещё %d", m.g.ellipsis, rest))
			break
		}
		lines = append(lines, "  "+sanitize.OneLine(f))
	}
	lines = append(lines, "", "rv ничего не менял. Закоммитьте или отложите правки и повторите.")
	if p.onMnt && p.tracked > 0 && len(files)*2 > p.tracked {
		lines = append(lines, "",
			"Изменёнными числятся больше половины файлов. Похоже, репозиторием",
			"пользуются и Windows-git, и WSL-git: проверьте core.autocrlf и core.filemode.")
	}
	return newListModal("Ветка не переключена", lines)
}
