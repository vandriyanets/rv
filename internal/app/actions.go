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
	// Context action names and global ones do not overlap: anything that is not
	// a context action is handled by global.
	action, ok := m.km.Lookup(ctx, key)
	if !ok {
		return nil
	}
	if ctx == keymap.Tree {
		return m.treeAction(action)
	}
	return m.viewerAction(action)
}

// quit exits rv. A running git switch is not interrupted (GIT-03): rv waits
// for it and exits right after.
func (m *Model) quit() tea.Cmd {
	if m.switching {
		m.quitAfterSwitch = true
		return m.setStatus("Will quit when the branch switch finishes"+m.g.ellipsis, statusInfo)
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
				return m.setStatus("Open a file first", statusInfo)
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
			fmt.Sprintf("Files from the last N commits: N from 1 to 10000 (now %d)", m.recentN),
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
			fmt.Sprintf("Go to line: 1-%d", v.LineCount()), "", m.gotoLine))
	default:
		return m.global(action)
	}
	return nil
}

func (m *Model) gotoLine(s string) tea.Cmd {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 {
		return m.setStatus("The line number must be an integer greater than 0", statusError)
	}
	if m.view != nil {
		m.view.Goto(n)
		m.focus = focusViewer
	}
	return nil
}

// ---- last N commits filter (FILT) ----

func (m *Model) toggleFilter() tea.Cmd {
	if !m.filter && !m.anyGit() {
		return m.setStatus("The commit filter works only in git projects: there is no git here", statusWarn)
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
		return m.setStatus("N must be an integer from 1 to 10000", statusError)
	}
	if !m.anyGit() {
		return m.setStatus("The commit filter works only in git projects: there is no git here", statusWarn)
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

// ---- refresh (F5) ----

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
	cmds = append(cmds, m.setStatus("Refreshed", statusInfo))
	return tea.Batch(cmds...)
}

// ---- branches (BR) ----

type branchesMsg struct {
	proj     int
	branches []git.Branch
	err      error
	startup  bool // RUN-05: find the branch and switch to it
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
		return m.setStatus("The project is not in git: no branches", statusWarn)
	}
	if m.switching {
		return m.setStatus("A switch is already running", statusInfo)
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
	return m.setStatus("Branch "+name+" not switched: the project is not in git", statusError)
}

func (m *Model) onBranches(msg branchesMsg) tea.Cmd {
	if msg.startup {
		name := m.pendingBranch
		m.pendingBranch = ""
		if msg.err != nil {
			return m.setStatus("Cannot get the branch list: "+sanitize.OneLine(msg.err.Error()), statusError)
		}
		b, ok := findBranch(msg.branches, name)
		if !ok {
			return m.setStatus("Branch not found: "+sanitize.OneLine(name), statusError)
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

// findBranch finds a branch by name: local, then "remote/name", then a remote
// branch with that name (origin first).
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
		m.setStatus("Switching to "+sanitize.OneLine(b.Name())+m.g.ellipsis, statusInfo),
		func() tea.Msg { return switchMsg{proj: idx, branch: b, err: run.Switch(bg, b)} },
	)
}

func (m *Model) onSwitch(msg switchMsg) tea.Cmd {
	m.switching = false
	if m.quitAfterSwitch {
		return tea.Quit
	}
	m.status.text = "" // "Switching to …" is no longer true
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
		cmds = append(cmds, m.setStatus("Switched to branch "+sanitize.OneLine(msg.branch.Short), statusInfo))
		return tea.Batch(cmds...)
	case errors.As(msg.err, &dirty):
		m.pushModal(m.refusalModal(p, target, dirty.Files))
		return tea.Batch(p.loadStatus())
	case errors.As(msg.err, &gerr):
		lines := []string{"git refused to switch to " + target + ":", ""}
		for _, l := range trimLines(gerr.Message()) {
			lines = append(lines, sanitize.OneLine(l))
		}
		lines = append(lines, "", "rv changed nothing.")
		m.pushModal(newListModal("Branch not switched", lines))
		return nil
	default:
		return m.setStatus("Branch not switched: "+sanitize.OneLine(msg.err.Error()), statusError)
	}
}

// refusalModal is the refusal window for a dirty tree (BR-04, ENV-07).
func (m *Model) refusalModal(p *project, target string, files []string) modal {
	lines := []string{
		"Switching to " + target + " was not done:",
		"the working tree has modified files.",
		"",
	}
	const shown = 20
	for i, f := range files {
		if i == shown {
			rest := len(files) - shown
			lines = append(lines, fmt.Sprintf("%s and %d more", m.g.ellipsis, rest))
			break
		}
		lines = append(lines, "  "+sanitize.OneLine(f))
	}
	lines = append(lines, "", "rv changed nothing. Commit or stash your changes and try again.")
	if p.onMnt && p.tracked > 0 && len(files)*2 > p.tracked {
		lines = append(lines, "",
			"More than half of the files show as modified. The repository is probably",
			"used by both Windows git and WSL git: check core.autocrlf and core.filemode.")
	}
	return newListModal("Branch not switched", lines)
}
