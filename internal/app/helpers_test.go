package app

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"rv/internal/config"
	"rv/internal/testgit"
)

var update = flag.Bool("update", false, "перезаписать golden-файлы")

// demoRepo — репозиторий для тестов экрана: несколько коммитов, ветки, длинная строка.
func demoRepo(t *testing.T) *testgit.Repo {
	t.Helper()
	r := testgit.New(t)
	r.CommitFiles("Начальная структура", map[string]string{
		"go.mod":                   "module demo\n\ngo 1.27\n",
		"README.md":                "# demo\n\nПример проекта для тестов rv.\n",
		"internal/util/strings.go": "package util\n\n// Upper переводит строку в верхний регистр.\nfunc Upper(s string) string { return s }\n",
		"docs/guide.md":            "# Руководство\n",
	})
	r.CommitFiles("Добавить main", map[string]string{
		"main.go": "package main\n\nimport \"fmt\"\n\nfunc main() {\n\t// " +
			strings.Repeat("очень длинный комментарий ", 8) + "\n\tfmt.Println(\"привет\", 42)\n}\n",
	})
	r.Git("branch", "feature/login")
	r.CommitFiles("Обновить util", map[string]string{
		"internal/util/strings.go": "package util\n\nimport \"strings\"\n\n// Upper переводит строку в верхний регистр.\nfunc Upper(s string) string { return strings.ToUpper(s) }\n",
	})
	r.Git("branch", "release/1.0")
	return r
}

func testModel(t *testing.T, dir string, cfgText string) *Model {
	t.Helper()
	cfg, warns := config.Parse(cfgText)
	cfg.Path = "/home/user/.config/rv/config.toml"
	m := New(Options{
		Config:         cfg,
		ConfigWarnings: warns,
		Plan:           Plan{Targets: []Target{{Dir: dir, Name: "demo"}}},
		NoTimers:       true,
		Now:            func() time.Time { return testgit.Base.Add(10 * 24 * time.Hour) },
	})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	drain(m, m.Init())
	return m
}

// drain выполняет команды синхронно и передаёт результаты в Update.
func drain(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			drain(m, c)
		}
	case tea.QuitMsg:
	default:
		_, next := m.Update(msg)
		drain(m, next)
	}
}

// press нажимает клавиши по их записи в Bubble Tea: "alt+b", "enter", "w".
func press(m *Model, keys ...string) {
	for _, k := range keys {
		drain(m, m.handleKey(keyMsg(k)))
	}
}

func keyMsg(k string) tea.KeyPressMsg {
	named := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "up": tea.KeyUp,
		"down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "space": tea.KeySpace,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
		"backspace": tea.KeyBackspace, "f1": tea.KeyF1, "f5": tea.KeyF5,
	}
	var mod tea.KeyMod
	for {
		switch {
		case strings.HasPrefix(k, "ctrl+"):
			mod |= tea.ModCtrl
			k = k[5:]
			continue
		case strings.HasPrefix(k, "alt+"):
			mod |= tea.ModAlt
			k = k[4:]
			continue
		case strings.HasPrefix(k, "shift+"):
			mod |= tea.ModShift
			k = k[6:]
			continue
		}
		break
	}
	if c, ok := named[k]; ok {
		return tea.KeyPressMsg{Code: c, Mod: mod}
	}
	r := []rune(k)[0]
	msg := tea.KeyPressMsg{Code: r, Mod: mod}
	if mod == 0 {
		msg.Text = k
	}
	return msg
}

// typeText вводит текст в поле окна.
func typeText(m *Model, s string) {
	for _, r := range s {
		drain(m, m.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)}))
	}
}

// screen — кадр без управляющих последовательностей, с обрезанными хвостовыми пробелами.
func screen(m *Model) string {
	lines := strings.Split(ansi.Strip(m.Render()), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		os.MkdirAll("testdata", 0o755)
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("нет golden-файла %s (запустите go test ./internal/app -update): %v", path, err)
	}
	if string(want) != got {
		t.Errorf("кадр %s отличается от golden.\n--- получено:\n%s\n--- ожидалось:\n%s", name, got, want)
	}
}
