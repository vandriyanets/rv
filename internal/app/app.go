// Пакет app — модель Bubble Tea: экран, панели, окна (раздел 5.2 ТЗ).
//
// Вся работа с git и файлами идёт в командах Bubble Tea, Update не
// блокируется (раздел 11, NFR-02). Первый кадр строится без запуска git:
// ветка читается из .git/HEAD, дерево — из верхнего уровня папки (GIT-04, TREE-05).
package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"rv/internal/config"
	"rv/internal/git"
	"rv/internal/highlight"
	"rv/internal/keymap"
	"rv/internal/sanitize"
	"rv/internal/tree"
	"rv/internal/viewer"
)

// Минимальный размер окна (UI-06).
const (
	minWidth  = 80
	minHeight = 24
)

const (
	pollInterval   = time.Second     // ENV-08
	statusDuration = 5 * time.Second // UI-03
)

type focusKind int

const (
	focusTree focusKind = iota
	focusViewer
)

type statusKind int

const (
	statusInfo statusKind = iota
	statusWarn
	statusError
)

// Options — параметры запуска.
type Options struct {
	Config         config.Config
	ConfigWarnings []string
	Plan           Plan
	StartupTrace   bool // RUN-09: выйти после первого кадра
	// NoTimers отключает опрос и таймеры сообщений (для тестов).
	NoTimers bool
	// Now — текущее время (для возраста веток); nil — time.Now.
	Now func() time.Time
}

// Model — состояние rv.
type Model struct {
	cfg config.Config
	km  *keymap.Keymap
	g   glyphs
	st  styles

	projects []*project
	tree     *tree.Tree
	filter   bool
	recentN  int

	view     *viewer.View
	openProj int
	openRel  string // путь относительно проекта, "/" — разделитель
	openAbs  string
	reveal   bool // показать открытый файл в дереве, когда придёт список
	spans    [][]highlight.Span

	focus   focusKind
	sidebar bool
	width   int
	height  int

	modal  modal
	queue  []modal
	status struct {
		text string
		kind statusKind
		seq  int
	}

	pendingBranch   string
	mntWarned       bool
	switching       bool
	quitAfterSwitch bool
	trace           bool
	noTimers        bool
	now             func() time.Time
	// FrameAt — когда построен первый полный кадр (для --startup-trace).
	FrameAt time.Time
}

// New строит модель для первого кадра. Git здесь не запускается.
func New(o Options) *Model {
	cfg := o.Config
	km, kwarns := keymap.New(cfg.Keys)
	g := newGlyphs(cfg.Glyphs)
	m := &Model{
		cfg:           cfg,
		km:            km,
		g:             g,
		st:            newStyles(highlight.ByName(cfg.Theme), g),
		tree:          tree.New(),
		recentN:       cfg.RecentCommits,
		sidebar:       true,
		pendingBranch: o.Plan.Branch,
		trace:         o.StartupTrace,
		noTimers:      o.NoTimers,
		now:           o.Now,
	}
	if m.now == nil {
		m.now = time.Now
	}
	for i, t := range o.Plan.Targets {
		m.projects = append(m.projects, newProject(i, t, cfg.Ignore))
	}
	m.syncTree()

	warns := append([]string{}, o.ConfigWarnings...)
	base := filepath.Base(cfg.Path)
	if base == "" || base == "." {
		base = "config.toml"
	}
	for _, w := range kwarns {
		warns = append(warns, base+": "+w)
	}
	if len(warns) > 0 {
		lines := []string{"Настройки: " + cfg.Path, ""}
		for _, w := range warns {
			lines = append(lines, sanitize.OneLine(w))
		}
		m.pushModal(newListModal("Предупреждения настроек", lines))
	}

	if o.Plan.OpenFile != "" && len(m.projects) > 0 {
		p := m.projects[o.Plan.OpenProject]
		rel, err := filepath.Rel(p.dir, o.Plan.OpenFile)
		if err == nil {
			m.openProj, m.openRel, m.openAbs = p.idx, filepath.ToSlash(rel), o.Plan.OpenFile
			m.reveal = true
		}
	}
	return m
}

// Init запускает фоновую загрузку.
func (m *Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	anyGit := false
	for _, p := range m.projects {
		cmds = append(cmds, p.loadFiles(m.cfg.Ignore), p.loadStatus(), p.readHead())
		anyGit = anyGit || p.isGit()
	}
	if anyGit {
		cmds = append(cmds, checkVersion)
	}
	if m.openAbs != "" {
		cmds = append(cmds, m.loadDoc(m.openAbs, false))
	}
	if m.pendingBranch != "" {
		cmds = append(cmds, m.startupSwitch())
	}
	for _, p := range m.projects {
		if p.onMnt && !m.mntWarned {
			m.mntWarned = true // ENV-03: один раз за сессию
			cmds = append(cmds, m.setStatus("Проект на диске Windows: git и чтение файлов будут медленными. Лучше клонировать в ~/", statusWarn))
		}
	}
	cmds = append(cmds, m.tick())
	return tea.Batch(cmds...)
}

// ---- сообщения ----

type docMsg struct {
	path string
	doc  *viewer.Doc
	keep bool // перечитан: курсор остаётся на месте
}

type highlightMsg struct {
	path  string
	mod   time.Time
	size  int64
	spans [][]highlight.Span
}

type pollMsg struct {
	file   fileStamp
	stamps []git.Stamp
}

type fileStamp struct {
	mod     time.Time
	size    int64
	missing bool
}

type statusClearMsg struct{ seq int }

type versionMsg struct {
	v   [2]int
	err error
}

type editorMsg struct {
	err  error
	prog string
}

func checkVersion() tea.Msg {
	v, err := git.Runner{Dir: os.TempDir()}.Version(bg)
	return versionMsg{v: v, err: err}
}

// Update обрабатывает сообщения.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		if m.trace {
			return m, tea.Quit
		}
		return m, nil
	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	case tea.PasteMsg:
		if ih, ok := m.modal.(inputHolder); ok {
			ih.field().insert(msg.Content)
			ih.changed(m)
		}
		return m, nil
	case tea.FocusMsg:
		// Пользователь вернулся из редактора: обновить грязность и список файлов.
		var cmds []tea.Cmd
		for _, p := range m.projects {
			if p.isGit() {
				cmds = append(cmds, p.loadStatus(), p.loadFiles(m.cfg.Ignore))
			}
		}
		return m, tea.Batch(cmds...)
	case filesMsg:
		return m, m.onFiles(msg)
	case statusMsg:
		if p := m.project(msg.proj); p != nil && msg.seq == p.statusSeq && msg.err == nil {
			p.dirty, p.dirtyReady = msg.files, true
		}
		return m, nil
	case headMsg:
		if p := m.project(msg.proj); p != nil && msg.err == nil {
			p.head = msg.head
			m.syncTree()
		}
		return m, nil
	case recentMsg:
		m.onRecent(msg)
		return m, nil
	case docMsg:
		return m, m.onDoc(msg)
	case highlightMsg:
		if m.view != nil && msg.path == m.openAbs {
			d := m.view.Doc()
			if d.ModTime.Equal(msg.mod) && d.Size == msg.size {
				m.spans = msg.spans
			}
		}
		return m, nil
	case pollMsg:
		return m, m.onPoll(msg)
	case statusClearMsg:
		if msg.seq == m.status.seq {
			m.status.text = ""
		}
		return m, nil
	case versionMsg:
		switch {
		case errors.Is(msg.err, git.ErrGitNotFound):
			m.pushModal(newListModal("Нет git", []string{msg.err.Error()}))
		case msg.err == nil && !git.VersionOK(msg.v):
			m.pushModal(newListModal("Старый git", []string{fmt.Sprintf(
				"Нужен git %d.%d или новее (команда switch), установлен %d.%d.",
				git.MinVersion[0], git.MinVersion[1], msg.v[0], msg.v[1])}))
		}
		return m, nil
	case branchesMsg:
		return m, m.onBranches(msg)
	case switchMsg:
		return m, m.onSwitch(msg)
	case editorMsg:
		if msg.err != nil {
			return m, m.setStatus(editorError(msg.prog, msg.err), statusError)
		}
		return m, nil
	}
	return m, nil
}

func (m *Model) project(i int) *project {
	if i < 0 || i >= len(m.projects) {
		return nil
	}
	return m.projects[i]
}

func (m *Model) onFiles(msg filesMsg) tea.Cmd {
	p := m.project(msg.proj)
	if p == nil || msg.seq != p.filesSeq {
		return nil
	}
	if msg.err != nil {
		return m.setStatus(p.name+": не получить список файлов: "+sanitize.OneLine(msg.err.Error()), statusError)
	}
	p.files, p.subs, p.tracked = msg.files.Paths, msg.files.Submodules, msg.files.Tracked
	p.fileSet = make(map[string]bool, len(p.files))
	for _, f := range p.files {
		p.fileSet[f] = true
	}
	p.root = tree.Build(p.files, p.subs)
	p.filesReady = true
	m.syncTree()
	if m.reveal && m.openProj == p.idx {
		m.reveal = false
		m.tree.Reveal(p.idx, m.openRel) // TREE-06
	}
	if msg.truncated {
		return m.setStatus(fmt.Sprintf("%s: больше %d файлов, показаны первые %d", p.name, walkLimit, walkLimit), statusWarn)
	}
	return nil
}

func (m *Model) onRecent(msg recentMsg) {
	p := m.project(msg.proj)
	if p == nil || msg.seq != p.recentSeq {
		return
	}
	switch {
	case msg.err != nil:
		p.recentState, p.recentErr = stateError, sanitize.OneLine(msg.err.Error())
	case msg.noCommits:
		p.recentState, p.recent = stateNoCommits, nil
	default:
		p.recentState, p.recent = stateReady, msg.files
	}
	m.syncTree()
}

// syncTree перестраивает содержимое дерева из состояния проектов.
func (m *Model) syncTree() {
	ps := make([]tree.Project, 0, len(m.projects))
	for _, p := range m.projects {
		tp := tree.Project{Label: p.name}
		if b := p.branchLabel(); b != "" {
			tp.Label += " (" + b + ")"
		}
		switch {
		case m.filter && p.isGit():
			switch {
			case p.recentState == stateNoCommits:
				tp.Message = "В репозитории нет коммитов"
			case p.recentState == stateError:
				tp.Message = "Ошибка git: " + p.recentErr
			case p.recentState != stateReady || !p.filesReady:
				tp.Message = "Загрузка" + m.g.ellipsis
			default:
				if files := p.existingRecent(); len(files) > 0 {
					tp.Root = tree.Build(files, p.subs)
				} else {
					tp.Message = fmt.Sprintf("Нет файлов в последних %d коммитах", m.recentN)
				}
			}
		case p.filesReady:
			tp.Root = p.root
		default:
			tp.Root = p.top
		}
		ps = append(ps, tp)
	}
	m.tree.SetProjects(ps)
}

// ---- открытие файла ----

func (m *Model) limits() viewer.Limits {
	return viewer.Limits{HighlightMaxKB: m.cfg.HighlightMaxKB, OpenMaxMB: m.cfg.OpenMaxMB}
}

func (m *Model) loadDoc(path string, keep bool) tea.Cmd {
	lim := m.limits()
	return func() tea.Msg {
		return docMsg{path: path, doc: viewer.Load(path, lim), keep: keep}
	}
}

func (m *Model) openFile(proj int, rel string) tea.Cmd {
	p := m.project(proj)
	if p == nil {
		return nil
	}
	abs := filepath.Join(p.dir, filepath.FromSlash(rel))
	if abs == m.openAbs && m.view != nil {
		return nil
	}
	m.openProj, m.openRel, m.openAbs = proj, rel, abs
	return m.loadDoc(abs, false)
}

func (m *Model) onDoc(msg docMsg) tea.Cmd {
	if msg.path != m.openAbs {
		return nil // пользователь уже открыл другой файл
	}
	if msg.keep && m.view != nil {
		m.view.Replace(msg.doc)
	} else {
		m.view = viewer.New(msg.doc, m.cfg.TabWidth)
	}
	m.spans = nil
	m.layout()
	d := msg.doc
	if d.Kind != viewer.Text || d.NoHighlight || len(d.Lines) == 0 {
		return nil
	}
	lines, path, mod, size := d.Lines, d.Path, d.ModTime, d.Size
	return func() tea.Msg {
		spans, _ := highlight.Highlight(path, lines)
		return highlightMsg{path: path, mod: mod, size: size, spans: spans}
	}
}

// ---- опрос изменений (ENV-08, VIEW-08, BR-07) ----

func (m *Model) tick() tea.Cmd {
	if m.noTimers {
		return nil
	}
	path := m.openAbs
	repos := make([]*git.Repo, len(m.projects))
	for i, p := range m.projects {
		repos[i] = p.repo
	}
	return tea.Tick(pollInterval, func(time.Time) tea.Msg {
		return poll(path, repos)
	})
}

func poll(path string, repos []*git.Repo) pollMsg {
	var msg pollMsg
	if path != "" {
		fi, err := os.Stat(path)
		if err != nil {
			msg.file.missing = true
		} else {
			msg.file = fileStamp{mod: fi.ModTime(), size: fi.Size()}
		}
	}
	msg.stamps = make([]git.Stamp, len(repos))
	for i, r := range repos {
		if r != nil {
			msg.stamps[i] = r.Stamp()
		}
	}
	return msg
}

func (m *Model) onPoll(msg pollMsg) tea.Cmd {
	var cmds []tea.Cmd
	if m.view != nil && m.openAbs != "" {
		d := m.view.Doc()
		switch {
		case msg.file.missing && d.Kind != viewer.Missing:
			cmds = append(cmds, m.loadDoc(m.openAbs, true))
		case !msg.file.missing && (d.Kind == viewer.Missing || !msg.file.mod.Equal(d.ModTime) || msg.file.size != d.Size):
			cmds = append(cmds, m.loadDoc(m.openAbs, true))
		}
	}
	for i, s := range msg.stamps {
		p := m.project(i)
		if p == nil || !p.isGit() {
			continue
		}
		old := p.stamp
		p.stamp = s
		switch {
		case s.HeadChanged(old):
			before := p.head.Branch
			cmds = append(cmds, m.refreshProject(p)...)
			if p.head.Branch != before && p.head.Branch != "" {
				cmds = append(cmds, m.setStatus("Ветка переключена: "+sanitize.OneLine(p.head.Branch), statusInfo))
			}
		case s.IndexChanged(old):
			cmds = append(cmds, p.loadStatus(), p.loadFiles(m.cfg.Ignore))
		}
	}
	cmds = append(cmds, m.tick())
	return tea.Batch(cmds...)
}

// refreshProject — после переключения ветки или смены HEAD: список файлов,
// грязность, фильтр и открытый файл пересчитываются (BR-06, FILT-06).
func (m *Model) refreshProject(p *project) []tea.Cmd {
	cmds := []tea.Cmd{p.readHead(), p.loadFiles(m.cfg.Ignore), p.loadStatus()}
	if p.isGit() {
		p.stamp = p.repo.Stamp()
	}
	if m.filter {
		cmds = append(cmds, p.loadRecent(m.recentN))
	}
	if m.openAbs != "" && m.openProj == p.idx {
		cmds = append(cmds, m.loadDoc(m.openAbs, true))
	}
	m.syncTree()
	return cmds
}

// ---- нижняя строка ----

func (m *Model) setStatus(text string, kind statusKind) tea.Cmd {
	m.status.seq++
	m.status.text, m.status.kind = text, kind
	if m.noTimers {
		return nil
	}
	seq := m.status.seq
	return tea.Tick(statusDuration, func(time.Time) tea.Msg { return statusClearMsg{seq: seq} })
}

// ---- окна ----

func (m *Model) pushModal(md modal) {
	if m.modal == nil {
		m.modal = md
		return
	}
	m.queue = append(m.queue, md)
}

func (m *Model) closeModal() {
	m.modal = nil
	if len(m.queue) > 0 {
		m.modal, m.queue = m.queue[0], m.queue[1:]
	}
}

// ---- размеры ----

func (m *Model) sidebarWidth() int {
	if !m.sidebar {
		return 0
	}
	w := m.width * 30 / 100
	return min(max(w, 22), 48)
}

func (m *Model) bodyHeight() int { return max(m.height-2, 1) }

func (m *Model) viewerWidth() int {
	if sw := m.sidebarWidth(); sw > 0 {
		return m.width - sw - 1
	}
	return m.width
}

func (m *Model) layout() {
	m.tree.SetHeight(m.bodyHeight())
	if m.view != nil {
		m.view.SetSize(m.viewerWidth(), m.bodyHeight())
	}
}

// activeProject — проект файла в фокусе или строки дерева под курсором.
func (m *Model) activeProject() *project {
	if len(m.projects) == 0 {
		return nil
	}
	if (m.focus == focusViewer || !m.sidebar) && m.view != nil {
		return m.projects[m.openProj]
	}
	if r, ok := m.tree.Current(); ok {
		return m.projects[r.Project]
	}
	if m.view != nil {
		return m.projects[m.openProj]
	}
	return m.projects[0]
}

func (m *Model) anyGit() bool {
	for _, p := range m.projects {
		if p.isGit() {
			return true
		}
	}
	return false
}

func plural(n int, one, few, many string) string {
	n %= 100
	if n >= 11 && n <= 14 {
		return many
	}
	switch n % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	}
	return many
}

func trimLines(s string) []string {
	return strings.Split(strings.TrimRight(s, "\n"), "\n")
}
