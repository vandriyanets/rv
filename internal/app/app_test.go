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

// ---- golden-кадры этапа 1 (раздел 10) ----

func TestGoldenEmptyView(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	golden(t, "empty_view", screen(m))
}

func TestGoldenFileWithWrap(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "s", "s", "s", "enter", "tab", "down", "down", "down", "down", "down")
	if m.openRel != "main.go" {
		t.Fatalf("открыт %q", m.openRel)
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

// ---- поведение ----

func TestTooSmallWindow(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	m.Update(tea.WindowSizeMsg{Width: 79, Height: 30})
	if !strings.Contains(screen(m), "Окно слишком маленькое") {
		t.Errorf("нет сообщения о маленьком окне:\n%s", screen(m))
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if strings.Contains(screen(m), "маленькое") {
		t.Error("после увеличения окна сообщение осталось")
	}
}

// Переключение ветки через окно: поиск, Enter, пересчёт состояния (BR-01, BR-06).
func TestSwitchBranch(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	press(m, "alt+b")
	typeText(m, "login")
	press(m, "enter")
	if m.modal != nil {
		t.Fatalf("окно не закрылось:\n%s", screen(m))
	}
	if got := m.projects[0].head.Branch; got != "feature/login" {
		t.Errorf("ветка %q", got)
	}
	s := screen(m)
	if !strings.Contains(s, "Ветка переключена: feature/login") {
		t.Errorf("нет сообщения:\n%s", s)
	}
	// В feature/login нет изменений util: список файлов пересчитан, файл всё ещё есть.
	if !m.projects[0].fileSet["internal/util/strings.go"] {
		t.Error("список файлов не пересчитан")
	}
}

// Грязное дерево: отказ, файл не изменён, окно перечисляет файл (BR-04, раздел 10).
func TestRefusalKeepsFiles(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	r.Write("go.mod", "module changed\n")
	press(m, "alt+b")
	typeText(m, "login")
	press(m, "enter")
	s := screen(m)
	for _, want := range []string{"Ветка не переключена", "go.mod", "rv ничего не менял"} {
		if !strings.Contains(s, want) {
			t.Errorf("в окне отказа нет %q:\n%s", want, s)
		}
	}
	if r.Read("go.mod") != "module changed\n" {
		t.Error("файл изменён")
	}
	if m.projects[0].head.Branch != "main" {
		t.Errorf("ветка сменилась: %s", m.projects[0].head.Branch)
	}
}

// RUN-05: rv <проект> <ветка> переключает ветку после старта.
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
		t.Errorf("ветка после старта: %q", got)
	}
}

// Фильтр: N=1 — только файлы последнего коммита; выключение возвращает
// прежнее раскрытие (FILT-01, FILT-07).
func TestFilterToggle(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "recent_commits = 1")
	press(m, "s", "d") // internal раскрыт
	before := screen(m)
	press(m, "alt+c")
	s := screen(m)
	if !strings.Contains(s, "strings.go") || strings.Contains(s, "README.md") || !strings.Contains(s, "последние 1 коммит") {
		t.Errorf("фильтр N=1:\n%s", s)
	}
	press(m, "alt+c")
	if after := screen(m); after != before {
		t.Errorf("после выключения дерево другое:\n%s\nбыло:\n%s", after, before)
	}
}

// Alt+N задаёт N и включает фильтр (FILT-03).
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

// Пустой репозиторий: сообщение вместо дерева (FILT-04).
func TestFilterEmptyRepo(t *testing.T) {
	r := testgit.New(t)
	r.Write("a.txt", "x")
	m := testModel(t, r.Dir, "")
	press(m, "alt+c")
	if !strings.Contains(screen(m), "В репозитории нет коммитов") {
		t.Errorf("нет сообщения:\n%s", screen(m))
	}
}

// Вне git фильтр не включается, rv объясняет почему (FILT-05).
func TestFilterOutsideGit(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644)
	if _, ok := git.Discover(dir); ok {
		t.Skip("временная папка внутри git-репозитория")
	}
	m := testModel(t, dir, "")
	press(m, "alt+c")
	if m.filter || !strings.Contains(screen(m), "только в git-проектах") {
		t.Errorf("filter=%v\n%s", m.filter, screen(m))
	}
}

// Файл с escape-последовательностями не попадает в терминал как управление (SEC-01, раздел 10).
func TestEscapeSequencesSanitized(t *testing.T) {
	r := testgit.New(t)
	r.CommitFiles("evil", map[string]string{"evil.txt": "clear\x1b[2J title\x1b]0;pwned\x07 end\n"})
	m := testModel(t, r.Dir, "")
	press(m, "enter")
	raw := m.Render()
	for _, bad := range []string{"\x1b[2J", "\x1b]0;", "\x07"} {
		if strings.Contains(raw, bad) {
			t.Errorf("в выводе есть %q", bad)
		}
	}
	if !strings.Contains(screen(m), "clear\uFFFD[2J title\uFFFD]0;pwned\uFFFD end") {
		t.Errorf("текст файла не показан:\n%s", screen(m))
	}
}

// Изменение файла на диске: перечитывается, курсор на месте (VIEW-08).
func TestReloadOnChange(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	press(m, "s", "s", "s", "enter", "tab", "down", "down")
	r.Write("main.go", "package main\n\n// new\n\nfunc main() {}\n")
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(r.Dir, "main.go"), future, future)
	drain(m, m.onPoll(poll(m.openAbs, []*git.Repo{m.projects[0].repo})))
	if !strings.Contains(screen(m), "// new") || m.view.Cursor() != 2 {
		t.Errorf("курсор %d\n%s", m.view.Cursor(), screen(m))
	}
	os.Remove(filepath.Join(r.Dir, "main.go"))
	drain(m, m.onPoll(poll(m.openAbs, []*git.Repo{m.projects[0].repo})))
	if !strings.Contains(screen(m), "Файла нет на диске") {
		t.Errorf("удалённый файл:\n%s", screen(m))
	}
}

// HEAD изменился вне rv: состояние обновляется (BR-07), в том числе новый коммит.
func TestExternalHeadChange(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "recent_commits = 1")
	press(m, "alt+c")
	r.Git("switch", "-q", "feature/login")
	drain(m, m.onPoll(poll("", []*git.Repo{m.projects[0].repo})))
	if m.projects[0].head.Branch != "feature/login" || !strings.Contains(screen(m), "Ветка переключена: feature/login") {
		t.Errorf("ветка %q\n%s", m.projects[0].head.Branch, screen(m))
	}
	r.CommitFiles("новый коммит", map[string]string{"fresh.go": "package fresh\n"})
	drain(m, m.onPoll(poll("", []*git.Repo{m.projects[0].repo})))
	if !strings.Contains(screen(m), "fresh.go") {
		t.Errorf("фильтр не увидел новый коммит:\n%s", screen(m))
	}
}

// Файл из аргумента открывается и показывается в дереве (RUN-03, TREE-06).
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
		t.Errorf("открыт %q, курсор дерева на %+v", m.openRel, row.Node)
	}
}

func TestConfigWarningsModal(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "theme = \"pink\"\n[keys.tree]\n\"ctrl+i\" = \"up\"\n")
	s := screen(m)
	if !strings.Contains(s, "Предупреждения настроек") || !strings.Contains(s, "theme") || !strings.Contains(s, "Ctrl+I") {
		t.Errorf("окно предупреждений:\n%s", s)
	}
	press(m, "esc")
	if m.modal != nil {
		t.Error("окно не закрылось")
	}
}

// Без открытого файла подсказка строится из текущей раскладки (VIEW-10).
func TestHintUsesCurrentKeymap(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "[keys.global]\n\"ctrl+r\" = \"pick_branch\"\n\"alt+b\" = \"none\"\n")
	s := screen(m)
	if !strings.Contains(s, "Ctrl+R") || strings.Contains(s, "Alt+B") {
		t.Errorf("подсказка не из текущей раскладки:\n%s", s)
	}
}

// Ввод не ждёт git (NFR-02): git с задержкой не тормозит Update.
func TestUpdateDoesNotWaitForGit(t *testing.T) {
	r := demoRepo(t)
	slow := t.TempDir()
	script := "#!/bin/sh\nsleep 2\nexec " + gitPath(t) + " \"$@\"\n"
	os.WriteFile(filepath.Join(slow, "git"), []byte(script), 0o755)
	t.Setenv("PATH", slow+":"+os.Getenv("PATH"))

	m := New(Options{Config: config.Default(), Plan: Plan{Targets: []Target{{Dir: r.Dir, Name: "demo"}}}, NoTimers: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_ = m.Init() // команды не выполняются: git «работает» в фоне
	for _, k := range []string{"s", "d", "alt+c", "alt+b", "esc", "f5", "w", "tab"} {
		start := time.Now()
		m.handleKey(keyMsg(k))
		m.Render()
		if d := time.Since(start); d > 33*time.Millisecond {
			t.Errorf("клавиша %s: %s", k, d)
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
	t.Skip("git не найден")
	return ""
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// ---- разбор аргументов (RUN-01…05) ----

func TestResolve(t *testing.T) {
	r := demoRepo(t)
	other := t.TempDir()
	cfg := config.Default()
	cfg.Projects["api"] = config.Project{Path: other}

	p, err := Resolve(nil, cfg, r.Dir)
	if err != nil || len(p.Targets) != 1 || p.Targets[0].Dir != r.Dir {
		t.Errorf("без аргументов: %+v %v", p, err)
	}
	p, _ = Resolve([]string{r.Dir, r.Dir + "/", "."}, cfg, r.Dir)
	if len(p.Targets) != 1 {
		t.Errorf("повторы не схлопнуты: %+v", p.Targets)
	}
	p, _ = Resolve([]string{"api"}, cfg, r.Dir)
	if len(p.Targets) != 1 || p.Targets[0].Name != "api" || p.Targets[0].Dir != other {
		t.Errorf("алиас: %+v", p.Targets)
	}
	p, _ = Resolve([]string{"internal/util/strings.go"}, cfg, r.Dir)
	if p.OpenFile != filepath.Join(r.Dir, "internal/util/strings.go") || p.Targets[0].Dir != r.Dir {
		t.Errorf("файл: %+v", p)
	}
	p, _ = Resolve([]string{r.Dir, "feature/login"}, cfg, r.Dir)
	if p.Branch != "feature/login" || len(p.Targets) != 1 {
		t.Errorf("проект и ветка: %+v", p)
	}
	p, _ = Resolve([]string{r.Dir, "api"}, cfg, r.Dir)
	if p.Branch != "" || len(p.Targets) != 2 {
		t.Errorf("второй аргумент — алиас: %+v", p)
	}
	if _, err := Resolve([]string{"nope-xyz"}, cfg, r.Dir); err == nil {
		t.Error("несуществующий аргумент принят")
	}
	// Существующий путь с именем алиаса важнее алиаса (RUN-04).
	os.Mkdir(filepath.Join(r.Dir, "api"), 0o755)
	p, _ = Resolve([]string{"api"}, cfg, r.Dir)
	if p.Targets[0].Dir != filepath.Join(r.Dir, "api") {
		t.Errorf("путь не важнее алиаса: %+v", p.Targets)
	}
}

// ---- редактор (VIEW-09, SEC-02) ----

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
	// Кавычки и ; в пути не становятся частью команды: оболочки нет.
	got, _ := EditorArgs("code -g {file}:{line}", `/x/"; rm -rf ~; echo ".go`, 1, 1)
	if len(got) != 3 {
		t.Errorf("путь разбит на аргументы: %q", got)
	}
	if _, err := EditorArgs(`code "unclosed`, "/f", 1, 1); err == nil {
		t.Error("незакрытая кавычка принята")
	}
}

// ---- цвет (ENV-05) ----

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

// ASCII-символы интерфейса (ENV-06).
func TestASCIIGlyphs(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, `glyphs = "ascii"`)
	press(m, "s", "d")
	s := screen(m)
	for _, r := range s {
		if r > 0x7e && !(r >= 0x400 && r <= 0x4ff) && r != '—' && r != '–' && r != '×' {
			t.Errorf("не-ASCII символ интерфейса %q в кадре:\n%s", r, s)
			break
		}
	}
}

// KEY-09, раздел 9: в дереве w/a/s/d, W/A/S/D (Caps Lock, Shift) и стрелки
// дают одинаковые действия.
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
				t.Fatalf("%s, шаг %d (%s): кадр отличается от стрелок:\n%s\nстрелки:\n%s",
					name, i+1, steps[i], fr[i], frames["arrows"][i])
			}
		}
	}
	// Шаги действительно двигают курсор: итоговый кадр не равен начальному.
	if frames["arrows"][0] == frames["arrows"][1] {
		t.Error("D/→ ничего не изменили")
	}
}

// Alt+0 скрывает дерево, файл занимает всю ширину, Tab не теряет фокус (UI-02).
func TestToggleSidebar(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "s", "s", "s", "enter", "alt+0")
	s := screen(m)
	if strings.Contains(s, "README.md") || !strings.HasPrefix(strings.Split(s, "\n")[1], "1 package main") {
		t.Errorf("панель не скрыта:\n%s", s)
	}
	press(m, "down", "down")
	if m.view.Cursor() != 2 {
		t.Errorf("стрелки при скрытой панели: курсор %d", m.view.Cursor())
	}
	press(m, "alt+0")
	if !strings.Contains(screen(m), "README.md") {
		t.Error("панель не вернулась")
	}
}

// Вставка из буфера идёт в поле ввода окна; управляющие символы отбрасываются.
func TestPasteIntoInput(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	press(m, "alt+b")
	m.Update(tea.PasteMsg{Content: "log\x1b[2Jin\n"})
	bm := m.modal.(*branchModal)
	if got := bm.input.String(); strings.ContainsAny(got, "\x1b\n") || !strings.HasPrefix(got, "log") {
		t.Errorf("поле после вставки: %q", got)
	}
}

// GIT-03: выход во время git switch ждёт его окончания.
func TestQuitWaitsForSwitch(t *testing.T) {
	r := demoRepo(t)
	m := testModel(t, r.Dir, "")
	press(m, "alt+b")
	typeText(m, "login")
	cmd := m.handleKey(keyMsg("enter")) // switch запущен, но не выполнен
	if !m.switching {
		t.Fatal("переключение не началось")
	}
	if q := m.handleKey(keyMsg("ctrl+q")); q != nil {
		if _, isQuit := q().(tea.QuitMsg); isQuit {
			t.Fatal("выход не дождался git switch")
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
		t.Error("после git switch rv не вышел")
	}
	if b := r.Git("branch", "--show-current"); strings.TrimSpace(b) != "feature/login" {
		t.Errorf("ветка %q", b)
	}
}

// NFR-08: с открытым файлом 1 МБ (с подсветкой) память процесса не больше 200 МБ.
func TestMemoryWith1MBFile(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; b.Len() < 1000<<10; i++ {
		fmt.Fprintf(&b, "func f%d(x int) string { return fmt.Sprint(\"строка\", x) } // %d\n", i, i)
	}
	os.WriteFile(filepath.Join(dir, "big.go"), []byte(b.String()), 0o644)
	m := testModel(t, dir, "")
	press(m, "enter")
	if m.openRel != "big.go" || len(m.spans) == 0 {
		t.Fatalf("файл не открыт или не подсвечен: %q, spans %d", m.openRel, len(m.spans))
	}
	press(m, "tab", "end")
	m.Render()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	runtime.KeepAlive(m) // модель с файлом должна быть жива во время замера
	t.Logf("память от ОС: %d МБ, куча: %d МБ", ms.Sys>>20, ms.HeapAlloc>>20)
	if ms.Sys > 200<<20 {
		t.Errorf("память %d МБ, бюджет 200 МБ", ms.Sys>>20)
	}
}

// ENV-03: диск Windows — /mnt/<буква>, а не любая папка в /mnt.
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

// ENV-07: на /mnt больше половины файлов «изменены» — подсказка про autocrlf.
func TestRefusalAutocrlfHint(t *testing.T) {
	m := testModel(t, demoRepo(t).Dir, "")
	p := m.projects[0]
	has := func() bool {
		lm := m.refusalModal(p, "main", []string{"a", "b", "c"}).(*listModal)
		return strings.Contains(strings.Join(lm.lines, "\n"), "core.autocrlf")
	}
	if has() {
		t.Error("подсказка вне /mnt")
	}
	p.onMnt = true
	if p.tracked != 5 || !has() {
		t.Errorf("нет подсказки: tracked=%d", p.tracked)
	}
}
