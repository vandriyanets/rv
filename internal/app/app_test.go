package app

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"rv/internal/config"
	"rv/internal/git"
	"rv/internal/testgit"
)

// ---- stage 1 golden frames (section 10) ----

func TestGoldenEmptyView(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	golden(t, "empty_view", screen(m))
}

func TestGoldenFileWithWrap(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "s", "s", "s", "enter", "tab", "down", "down", "down", "down", "down")
	if m.openRel != "main.go" {
		t.Fatalf("open: %q", m.openRel)
	}
	golden(t, "file_wrapped", screen(m))
}

func TestGoldenTreeWithFilter(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "recent_commits = 1")
	press(m, "alt+c")
	golden(t, "tree_filter", screen(m))
}

func TestGoldenBranches(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "alt+b")
	golden(t, "branches", screen(m))
}

func TestGoldenRefusal(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	r.Write("go.mod", "module changed\n")
	press(m, "alt+b")
	typeText(m, "login")
	press(m, "enter")
	golden(t, "refusal", screen(m))
}

func TestGoldenHelp(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "f1")
	golden(t, "help", screen(m))
}

// ---- behavior ----

func TestTooSmallWindow(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	m.Update(tea.WindowSizeMsg{Width: 79, Height: 30})
	if !strings.Contains(screen(m), "Window too small") {
		t.Errorf("no small window message:\n%s", screen(m))
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if strings.Contains(screen(m), "too small") {
		t.Error("message stayed after the window grew")
	}
}

// Switching a branch through the window: search, Enter, state recomputed (BR-01, BR-06).
func TestSwitchBranch(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	press(m, "alt+b")
	typeText(m, "login")
	press(m, "enter")
	if m.modal != nil {
		t.Fatalf("window did not close:\n%s", screen(m))
	}
	if got := m.projects[0].head.Branch; got != "feature/login" {
		t.Errorf("branch %q", got)
	}
	s := screen(m)
	if !strings.Contains(s, "Switched to branch feature/login") {
		t.Errorf("no message:\n%s", s)
	}
	// feature/login has no util changes: the file list is recomputed, the file is still there.
	if !m.projects[0].fileSet["internal/util/strings.go"] {
		t.Error("file list not recomputed")
	}
}

// Dirty tree: refusal, the file is unchanged, the window lists the file (BR-04, section 10).
func TestRefusalKeepsFiles(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	r.Write("go.mod", "module changed\n")
	press(m, "alt+b")
	typeText(m, "login")
	press(m, "enter")
	s := screen(m)
	for _, want := range []string{"Branch not switched", "go.mod", "rv changed nothing"} {
		if !strings.Contains(s, want) {
			t.Errorf("refusal window has no %q:\n%s", want, s)
		}
	}
	if r.Read("go.mod") != "module changed\n" {
		t.Error("file changed")
	}
	if m.projects[0].head.Branch != "main" {
		t.Errorf("branch changed: %s", m.projects[0].head.Branch)
	}
}

// RUN-05: rv <project> <branch> switches the branch after startup.
func TestStartupBranch(t *testing.T) {
	r := demoRepo(t)
	cfg := config.Default()
	m := New(Options{
		Config:   cfg,
		Plan:     Plan{Targets: []Target{{Dir: r.Dir, Name: "demo"}}, Branch: "feature/login"},
		NoTimers: true,
	})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	drain(m, m.Init())
	if got := m.projects[0].head.Branch; got != "feature/login" {
		t.Errorf("branch after startup: %q", got)
	}
}

// Filter: N=1 shows only files of the last commit; turning it off restores
// the previous expansion (FILT-01, FILT-07).
func TestFilterToggle(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "recent_commits = 1")
	press(m, "s", "d") // internal expanded
	before := screen(m)
	press(m, "alt+c")
	s := screen(m)
	if !strings.Contains(s, "strings.go") || strings.Contains(s, "README.md") || !strings.Contains(s, "last 1 commit") {
		t.Errorf("filter N=1:\n%s", s)
	}
	press(m, "alt+c")
	if after := screen(m); after != before {
		t.Errorf("tree differs after turning off:\n%s\nbefore:\n%s", after, before)
	}
}

// Alt+N sets N and turns the filter on (FILT-03).
func TestSetRecentN(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "alt+n", "ctrl+u")
	typeText(m, "2")
	press(m, "enter")
	if !m.filter || m.recentN != 2 {
		t.Fatalf("filter=%v N=%d", m.filter, m.recentN)
	}
	s := screen(m)
	if !strings.Contains(s, "main.go") || strings.Contains(s, "README.md") {
		t.Errorf("N=2:\n%s", s)
	}
}

// Empty repository: a message instead of the tree (FILT-04).
func TestFilterEmptyRepo(t *testing.T) {
	r := testgit.New(t)
	r.Write("a.txt", "x")
	m := testModel(t, r.Dir, "")
	press(m, "alt+c")
	if !strings.Contains(screen(m), "No commits yet") {
		t.Errorf("no message:\n%s", screen(m))
	}
}

// Outside git the filter does not turn on, and rv explains why (FILT-05).
func TestFilterOutsideGit(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644)
	if _, ok := git.Discover(dir); ok {
		t.Skip("temp folder is inside a git repository")
	}
	m := testModel(t, dir, "")
	press(m, "alt+c")
	if m.filter || !strings.Contains(screen(m), "only in git projects") {
		t.Errorf("filter=%v\n%s", m.filter, screen(m))
	}
}

// A file with escape sequences does not reach the terminal as control (SEC-01, section 10).
func TestEscapeSequencesSanitized(t *testing.T) {
	r := testgit.New(t)
	r.CommitFiles("evil", map[string]string{"evil.txt": "clear\x1b[2J title\x1b]0;pwned\x07 end\n"})
	m := testModel(t, r.Dir, "")
	press(m, "enter")
	raw := m.Render()
	for _, bad := range []string{"\x1b[2J", "\x1b]0;", "\x07"} {
		if strings.Contains(raw, bad) {
			t.Errorf("output contains %q", bad)
		}
	}
	if !strings.Contains(screen(m), "clear\uFFFD[2J title\uFFFD]0;pwned\uFFFD end") {
		t.Errorf("file text not shown:\n%s", screen(m))
	}
}

// A file changed on disk is reloaded, the cursor stays (VIEW-08).
func TestReloadOnChange(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	press(m, "s", "s", "s", "enter", "tab", "down", "down")
	r.Write("main.go", "package main\n\n// new\n\nfunc main() {}\n")
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(r.Dir, "main.go"), future, future)
	drain(m, m.onPoll(poll(m.openAbs, []*git.Repo{m.projects[0].repo})))
	if !strings.Contains(screen(m), "// new") || m.view.Cursor() != 2 {
		t.Errorf("cursor %d\n%s", m.view.Cursor(), screen(m))
	}
	os.Remove(filepath.Join(r.Dir, "main.go"))
	drain(m, m.onPoll(poll(m.openAbs, []*git.Repo{m.projects[0].repo})))
	if !strings.Contains(screen(m), "File is not on disk") {
		t.Errorf("deleted file:\n%s", screen(m))
	}
}

// HEAD changed outside rv: the state is refreshed (BR-07), including a new commit.
func TestExternalHeadChange(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "recent_commits = 1")
	press(m, "alt+c")
	r.Git("switch", "-q", "feature/login")
	drain(m, m.onPoll(poll("", []*git.Repo{m.projects[0].repo})))
	if m.projects[0].head.Branch != "feature/login" || !strings.Contains(screen(m), "Switched to branch feature/login") {
		t.Errorf("branch %q\n%s", m.projects[0].head.Branch, screen(m))
	}
	r.CommitFiles("new commit", map[string]string{"fresh.go": "package fresh\n"})
	drain(m, m.onPoll(poll("", []*git.Repo{m.projects[0].repo})))
	if !strings.Contains(screen(m), "fresh.go") {
		t.Errorf("filter did not see the new commit:\n%s", screen(m))
	}
}

// A file from the arguments is opened and shown in the tree (RUN-03, TREE-06).
func TestOpenFileFromArgs(t *testing.T) {
	r := demoRepo(t)
	file := filepath.Join(r.Dir, "internal", "util", "strings.go")
	plan, err := Resolve([]string{file}, config.Default(), r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	m := New(Options{Config: config.Default(), Plan: plan, NoTimers: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	drain(m, m.Init())
	row, _ := m.tree.Current()
	if m.openRel != "internal/util/strings.go" || row.Node == nil || row.Node.Path != "internal/util/strings.go" {
		t.Errorf("open %q, tree cursor on %+v", m.openRel, row.Node)
	}
}

func TestConfigWarningsModal(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "theme = \"pink\"\n[keys.tree]\n\"ctrl+i\" = \"up\"\n")
	s := screen(m)
	if !strings.Contains(s, "Settings warnings") || !strings.Contains(s, "theme") || !strings.Contains(s, "Ctrl+I") {
		t.Errorf("warnings window:\n%s", s)
	}
	press(m, "esc")
	if m.modal != nil {
		t.Error("window did not close")
	}
}

// Without an open file the hint is built from the current keymap (VIEW-10).
func TestHintUsesCurrentKeymap(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "[keys.global]\n\"ctrl+r\" = \"pick_branch\"\n\"alt+b\" = \"none\"\n")
	s := screen(m)
	if !strings.Contains(s, "Ctrl+R") || strings.Contains(s, "Alt+B") {
		t.Errorf("hint does not follow the current keymap:\n%s", s)
	}
}

// Input does not wait for git (NFR-02): a slow git does not slow down Update.
func TestUpdateDoesNotWaitForGit(t *testing.T) {
	r := demoRepo(t)
	slow := t.TempDir()
	script := "#!/bin/sh\nsleep 2\nexec " + gitPath(t) + " \"$@\"\n"
	os.WriteFile(filepath.Join(slow, "git"), []byte(script), 0o755)
	t.Setenv("PATH", slow+":"+os.Getenv("PATH"))

	m := New(Options{Config: config.Default(), Plan: Plan{Targets: []Target{{Dir: r.Dir, Name: "demo"}}}, NoTimers: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_ = m.Init() // commands are not run: git is "working" in the background
	for _, k := range []string{"s", "d", "alt+c", "alt+b", "esc", "f5", "w", "tab"} {
		start := time.Now()
		m.handleKey(keyMsg(k))
		m.Render()
		if d := time.Since(start); d > 33*time.Millisecond {
			t.Errorf("key %s: %s", k, d)
		}
	}
}

func gitPath(t *testing.T) string {
	testgit.Skip(t)
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if p := filepath.Join(dir, "git"); fileExists(p) {
			return p
		}
	}
	t.Skip("git not found")
	return ""
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// ---- argument resolution (RUN-01…05) ----

func TestResolve(t *testing.T) {
	r := demoRepo(t)
	other := t.TempDir()
	cfg := config.Default()
	cfg.Projects["api"] = config.Project{Path: other}

	p, err := Resolve(nil, cfg, r.Dir)
	if err != nil || len(p.Targets) != 1 || p.Targets[0].Dir != r.Dir {
		t.Errorf("no arguments: %+v %v", p, err)
	}
	p, _ = Resolve([]string{r.Dir, r.Dir + "/", "."}, cfg, r.Dir)
	if len(p.Targets) != 1 {
		t.Errorf("duplicates not collapsed: %+v", p.Targets)
	}
	p, _ = Resolve([]string{"api"}, cfg, r.Dir)
	if len(p.Targets) != 1 || p.Targets[0].Name != "api" || p.Targets[0].Dir != other {
		t.Errorf("alias: %+v", p.Targets)
	}
	p, _ = Resolve([]string{"internal/util/strings.go"}, cfg, r.Dir)
	if p.OpenFile != filepath.Join(r.Dir, "internal/util/strings.go") || p.Targets[0].Dir != r.Dir {
		t.Errorf("file: %+v", p)
	}
	p, _ = Resolve([]string{r.Dir, "feature/login"}, cfg, r.Dir)
	if p.Branch != "feature/login" || len(p.Targets) != 1 {
		t.Errorf("project and branch: %+v", p)
	}
	p, _ = Resolve([]string{r.Dir, "api"}, cfg, r.Dir)
	if p.Branch != "" || len(p.Targets) != 2 {
		t.Errorf("second argument is an alias: %+v", p)
	}
	if _, err := Resolve([]string{"nope-xyz"}, cfg, r.Dir); err == nil {
		t.Error("nonexistent argument accepted")
	}
	// An existing path with an alias name wins over the alias (RUN-04).
	os.Mkdir(filepath.Join(r.Dir, "api"), 0o755)
	p, _ = Resolve([]string{"api"}, cfg, r.Dir)
	if p.Targets[0].Dir != filepath.Join(r.Dir, "api") {
		t.Errorf("path does not win over the alias: %+v", p.Targets)
	}
}

// ---- editor (VIEW-09, SEC-02) ----

func TestEditorArgs(t *testing.T) {
	tests := []struct {
		tmpl string
		want []string
	}{
		{"code -g {file}:{line}", []string{"code", "-g", "/a b/c.go:7"}},
		{"subl", []string{"subl", "/a b/c.go"}},
		{`"/opt/my editor/bin" --line {line} --col {col} {file}`, []string{"/opt/my editor/bin", "--line", "7", "--col", "3", "/a b/c.go"}},
		{`vim '+call cursor({line}, {col})' {file}`, []string{"vim", "+call cursor(7, 3)", "/a b/c.go"}},
	}
	for _, tt := range tests {
		got, err := EditorArgs(tt.tmpl, "/a b/c.go", 7, 3)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("EditorArgs(%q) = %q, %v; want %q", tt.tmpl, got, err, tt.want)
		}
	}
	// Quotes and ; in the path do not become part of a command: there is no shell.
	got, _ := EditorArgs("code -g {file}:{line}", `/x/"; rm -rf ~; echo ".go`, 1, 1)
	if len(got) != 3 {
		t.Errorf("path split into arguments: %q", got)
	}
	if _, err := EditorArgs(`code "unclosed`, "/f", 1, 1); err == nil {
		t.Error("unclosed quote accepted")
	}
}

// ---- color (ENV-05) ----

func TestColorProfile(t *testing.T) {
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}
	cases := []struct {
		setting string
		env     map[string]string
		want    colorprofile.Profile
	}{
		{"auto", map[string]string{"WT_SESSION": "x"}, colorprofile.TrueColor},
		{"auto", map[string]string{"COLORTERM": "truecolor"}, colorprofile.TrueColor},
		{"auto", map[string]string{"COLORTERM": "24bit"}, colorprofile.TrueColor},
		{"auto", map[string]string{}, colorprofile.ANSI256},
		{"256", map[string]string{"WT_SESSION": "x"}, colorprofile.ANSI256},
		{"truecolor", map[string]string{}, colorprofile.TrueColor},
	}
	for _, c := range cases {
		if got := ColorProfile(c.setting, env(c.env)); got != c.want {
			t.Errorf("ColorProfile(%s, %v) = %v, want %v", c.setting, c.env, got, c.want)
		}
	}
}

// ASCII UI symbols (ENV-06): with glyphs = "ascii" every screen is pure ASCII.
func TestASCIIGlyphs(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, `glyphs = "ascii"`)
	check := func(what string) {
		t.Helper()
		s := screen(m)
		for _, r := range s {
			if r > 0x7e {
				t.Errorf("%s: non-ASCII UI character %q in the frame:\n%s", what, r, s)
				return
			}
		}
	}
	press(m, "s", "d")
	check("tree")
	press(m, "alt+b")
	check("branches")
	press(m, "esc", "f1")
	check("help")
	press(m, "esc")
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	check("small window")
}

// KEY-09, section 9: in the tree w/a/s/d, W/A/S/D (Caps Lock, Shift) and arrows
// do the same.
func TestWASDEquivalence(t *testing.T) {
	r := demoRepo(t)
	steps := []string{"down", "right", "down", "down", "up", "left", "up", "down"}
	variants := map[string]func(string) tea.KeyPressMsg{
		"arrows": func(s string) tea.KeyPressMsg { return keyMsg(s) },
		"wasd": func(s string) tea.KeyPressMsg {
			return keyMsg(map[string]string{"up": "w", "left": "a", "down": "s", "right": "d"}[s])
		},
		"capslock": func(s string) tea.KeyPressMsg {
			c := map[string]rune{"up": 'w', "left": 'a', "down": 's', "right": 'd'}[s]
			return tea.KeyPressMsg{Code: c, Text: strings.ToUpper(string(c)), Mod: tea.ModCapsLock}
		},
		"shift": func(s string) tea.KeyPressMsg {
			c := map[string]rune{"up": 'w', "left": 'a', "down": 's', "right": 'd'}[s]
			return tea.KeyPressMsg{Code: c, ShiftedCode: c - 32, Text: strings.ToUpper(string(c)), Mod: tea.ModShift}
		},
	}
	frames := map[string][]string{}
	for name, mk := range variants {
		m := testModel(t, r.Dir, "")
		for _, s := range steps {
			drain(m, m.handleKey(mk(s)))
			frames[name] = append(frames[name], screen(m))
		}
	}
	for name, fr := range frames {
		for i := range fr {
			if fr[i] != frames["arrows"][i] {
				t.Fatalf("%s, step %d (%s): frame differs from arrows:\n%s\narrows:\n%s",
					name, i+1, steps[i], fr[i], frames["arrows"][i])
			}
		}
	}
	// The steps really move the cursor: the final frame differs from the first.
	if frames["arrows"][0] == frames["arrows"][1] {
		t.Error("D/→ changed nothing")
	}
}

// Alt+0 hides the tree, the file takes the full width, focus is not lost (UI-02).
func TestToggleSidebar(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "s", "s", "s", "enter", "alt+0")
	s := screen(m)
	if strings.Contains(s, "README.md") || !strings.HasPrefix(strings.Split(s, "\n")[1], "1 package main") {
		t.Errorf("tree not hidden:\n%s", s)
	}
	press(m, "down", "down")
	if m.view.Cursor() != 2 {
		t.Errorf("arrows with the tree hidden: cursor %d", m.view.Cursor())
	}
	press(m, "alt+0")
	if !strings.Contains(screen(m), "README.md") {
		t.Error("tree did not come back")
	}
}

// A paste goes to the window input field; control characters are dropped.
func TestPasteIntoInput(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "alt+b")
	m.Update(tea.PasteMsg{Content: "log\x1b[2Jin\n"})
	bm := m.modal.(*branchModal)
	if got := bm.input.String(); strings.ContainsAny(got, "\x1b\n") || !strings.HasPrefix(got, "log") {
		t.Errorf("field after paste: %q", got)
	}
}

// GIT-03: quitting during git switch waits for it to finish.
func TestQuitWaitsForSwitch(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	press(m, "alt+b")
	typeText(m, "login")
	cmd := m.handleKey(keyMsg("enter")) // switch started but not run yet
	if !m.switching {
		t.Fatal("switch did not start")
	}
	if q := m.handleKey(keyMsg("ctrl+q")); q != nil {
		if _, isQuit := q().(tea.QuitMsg); isQuit {
			t.Fatal("quit did not wait for git switch")
		}
	}
	var quit bool
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, x := range msg {
				run(x)
			}
		case tea.QuitMsg:
			quit = true
		case nil:
		default:
			_, next := m.Update(msg)
			run(next)
		}
	}
	run(cmd)
	if !quit {
		t.Error("rv did not quit after git switch")
	}
	if b := r.Git("branch", "--show-current"); strings.TrimSpace(b) != "feature/login" {
		t.Errorf("branch %q", b)
	}
}

// NFR-08: with a 1 MB file open (highlighted) the process uses at most 200 MB.
func TestMemoryWith1MBFile(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; b.Len() < 1000<<10; i++ {
		fmt.Fprintf(&b, "func f%d(x int) string { return fmt.Sprint(\"line\", x) } // %d\n", i, i)
	}
	os.WriteFile(filepath.Join(dir, "big.go"), []byte(b.String()), 0o644)
	m := testModel(t, dir, "")
	press(m, "enter")
	if m.openRel != "big.go" || len(m.spans) == 0 {
		t.Fatalf("file not open or not highlighted: %q, spans %d", m.openRel, len(m.spans))
	}
	press(m, "tab", "end")
	m.Render()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	runtime.KeepAlive(m) // the model with the file must be alive during the measurement
	t.Logf("memory from the OS: %d MB, heap: %d MB", ms.Sys>>20, ms.HeapAlloc>>20)
	if ms.Sys > 200<<20 {
		t.Errorf("memory %d MB, budget 200 MB", ms.Sys>>20)
	}
}

// ENV-03: a Windows drive is /mnt/<letter>, not any folder in /mnt.
func TestMntDetection(t *testing.T) {
	for path, want := range map[string]bool{
		"/mnt/c": true, "/mnt/c/work/api": true, "/mnt/D/x": true,
		"/mnt/wsl": false, "/mnt/cc": false, "/home/u/mnt/c": false,
	} {
		if got := mntRe.MatchString(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

// ENV-07: on /mnt more than half the files "modified" gives the autocrlf hint.
func TestRefusalAutocrlfHint(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	p := m.projects[0]
	has := func() bool {
		lm := m.refusalModal(p, "main", []string{"a", "b", "c"}).(*listModal)
		return strings.Contains(strings.Join(lm.lines, "\n"), "core.autocrlf")
	}
	if has() {
		t.Error("hint outside /mnt")
	}
	p.onMnt = true
	if p.tracked != 5 || !has() {
		t.Errorf("no hint: tracked=%d", p.tracked)
	}
}
