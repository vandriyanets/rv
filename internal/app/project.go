package app

import (
	"context"
	"regexp"

	tea "charm.land/bubbletea/v2"

	"rv/internal/git"
	"rv/internal/tree"
)

// walkLimit is how many files to walk in a folder outside git (TREE-01).
const walkLimit = 200000

type loadState int

const (
	stateNone loadState = iota
	stateLoading
	stateReady
	stateNoCommits
	stateError
)

// project is the state of one open project.
type project struct {
	idx  int
	dir  string
	name string
	repo *git.Repo // nil outside git
	run  git.Runner

	head  git.Head
	stamp git.Stamp

	top        *tree.Node // first frame: top level only (TREE-05)
	root       *tree.Node // full tree
	files      []string
	fileSet    map[string]bool
	subs       map[string]bool
	tracked    int
	filesReady bool
	filesSeq   int

	dirty      []string
	dirtyReady bool
	statusSeq  int

	recentState loadState
	recent      []string // raw list from git log
	recentErr   string
	recentSeq   int

	onMnt bool
}

var mntRe = regexp.MustCompile(`^/mnt/[a-zA-Z](/|$)`)

func newProject(i int, t Target, ignore []string) *project {
	p := &project{idx: i, dir: t.Dir, name: t.Name, run: git.Runner{Dir: t.Dir}}
	if repo, ok := git.Discover(t.Dir); ok {
		p.repo = repo
		p.head, _ = repo.ReadHead()
		p.stamp = repo.Stamp()
	}
	p.top = tree.BuildTop(t.Dir, ignore)
	p.onMnt = mntRe.MatchString(t.Dir)
	return p
}

func (p *project) isGit() bool { return p.repo != nil }

// ---- messages from background commands ----

type filesMsg struct {
	proj, seq int
	files     git.Files
	truncated bool
	err       error
}

type statusMsg struct {
	proj, seq int
	files     []string
	err       error
}

type headMsg struct {
	proj int
	head git.Head
	err  error
}

type recentMsg struct {
	proj, seq int
	files     []string
	noCommits bool
	err       error
}

var bg = context.Background()

func (p *project) loadFiles(ignore []string) tea.Cmd {
	p.filesSeq++
	seq, idx, run, dir, isGit := p.filesSeq, p.idx, p.run, p.dir, p.isGit()
	return func() tea.Msg {
		if isGit {
			f, err := run.ListFiles(bg)
			return filesMsg{proj: idx, seq: seq, files: f, err: err}
		}
		paths, truncated, err := tree.Walk(dir, ignore, walkLimit)
		return filesMsg{proj: idx, seq: seq, files: git.Files{Paths: paths}, truncated: truncated, err: err}
	}
}

func (p *project) loadStatus() tea.Cmd {
	if !p.isGit() {
		return nil
	}
	p.statusSeq++
	seq, idx, run := p.statusSeq, p.idx, p.run
	return func() tea.Msg {
		files, err := run.Status(bg)
		return statusMsg{proj: idx, seq: seq, files: files, err: err}
	}
}

func (p *project) loadRecent(n int) tea.Cmd {
	if !p.isGit() {
		return nil
	}
	p.recentSeq++
	p.recentState = stateLoading
	seq, idx, run := p.recentSeq, p.idx, p.run
	return func() tea.Msg {
		ok, err := run.HasCommits(bg)
		if err != nil {
			return recentMsg{proj: idx, seq: seq, err: err}
		}
		if !ok {
			return recentMsg{proj: idx, seq: seq, noCommits: true}
		}
		files, err := run.RecentFiles(bg, n)
		return recentMsg{proj: idx, seq: seq, files: files, err: err}
	}
}

// readHead rereads HEAD from the file; if the file cannot be read directly
// (reftable), it returns a command that asks git.
func (p *project) readHead() tea.Cmd {
	if !p.isGit() {
		return nil
	}
	h, err := p.repo.ReadHead()
	if err == nil && !h.Unknown {
		p.head = h
		return nil
	}
	idx, run := p.idx, p.run
	return func() tea.Msg {
		h, err := run.ResolveHead(bg)
		return headMsg{proj: idx, head: h, err: err}
	}
}

// existingRecent returns the filter files that exist in the working tree now (FILT-02).
func (p *project) existingRecent() []string {
	var out []string
	for _, f := range p.recent {
		if p.fileSet[f] {
			out = append(out, f)
		}
	}
	return out
}

// branchLabel is the branch, or detached @ sha, for display.
func (p *project) branchLabel() string {
	switch {
	case !p.isGit():
		return ""
	case p.head.Detached:
		sha := p.head.SHA
		if len(sha) > 7 {
			sha = sha[:7]
		}
		return "detached @ " + sha
	case p.head.Branch != "":
		return p.head.Branch
	}
	return "?"
}
