package keymap

import (
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"ctrl+q":      "ctrl+q",
		"Ctrl+Q":      "ctrl+q",
		"alt+b":       "alt+b",
		"Alt+B":       "alt+shift+b",
		"shift+alt+b": "alt+shift+b",
		"shift+F5":    "shift+f5",
		"F1":          "f1",
		"?":           "?",
		"w":           "w",
		"W":           "W",
		"shift+w":     "W",
		"PgDn":        "pgdown",
		"PageUp":      "pgup",
		"escape":      "esc",
		" ":           "space",
		"alt+,":       "alt+,",
		"ctrl++":      "ctrl++",
		"+":           "+",
		"ctrl+home":   "ctrl+home",
	}
	for in, want := range tests {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "hyper+x", "ctrl+foo", "shift+/", "ctrl+\x01"} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("Normalize(%q): ошибки нет", bad)
		}
	}
}

func TestDefaultsAreReliable(t *testing.T) {
	for _, a := range Actions {
		for _, key := range a.Default {
			norm, err := Normalize(key)
			if err != nil || norm != key {
				t.Errorf("%s/%s: клавиша %q не в нормальной форме (%q, %v)", a.Context, a.ID, key, norm, err)
			}
			if r := unreliable(key); r != "" {
				t.Errorf("%s/%s: %s ненадёжна: %s", a.Context, a.ID, key, r)
			}
			if wtReserved[key] {
				t.Errorf("%s/%s: %s занята Windows Terminal", a.Context, a.ID, key)
			}
		}
	}
}

func TestLookupContexts(t *testing.T) {
	k := Default()
	check := func(ctx Context, key, want string) {
		t.Helper()
		got, ok := k.Lookup(ctx, key)
		if want == "" && ok {
			t.Errorf("Lookup(%s, %q) = %q, want ничего", ctx, key, got)
		}
		if want != "" && got != want {
			t.Errorf("Lookup(%s, %q) = %q, want %q", ctx, key, got, want)
		}
	}
	check(Tree, "w", "up")
	check(Tree, "up", "up")
	check(Tree, "d", "expand")
	check(Tree, "a", "collapse")
	check(Tree, "s", "down")
	check(Tree, "alt+b", "pick_branch") // глобальная работает в дереве
	check(Viewer, "w", "")              // W/A/S/D — только в дереве
	check(Viewer, "ctrl+g", "goto_line")
	check(Modal, "esc", "cancel")
	check(Modal, "ctrl+q", "quit") // выход работает в окнах
	check(Modal, "alt+b", "")      // остальные глобальные — нет
	check(Global, "ctrl+p", "")    // поиск — этап 2, не привязан
}

// Caps Lock: заглавные W/A/S/D работают как строчные (KEY-09).
func TestLookupCapsLock(t *testing.T) {
	k := Default()
	for key, want := range map[string]string{"W": "up", "A": "collapse", "S": "down", "D": "expand"} {
		if got, _ := k.Lookup(Tree, key); got != want {
			t.Errorf("Lookup(tree, %q) = %q, want %q", key, got, want)
		}
	}
}

func TestUserBindings(t *testing.T) {
	k, warns := New(map[string]map[string]string{
		"tree":   {"j": "down", "k": "up", "w": "none"},
		"global": {"ctrl+r": "refresh", "F2": "find_file"},
	})
	if len(warns) > 0 {
		t.Fatalf("предупреждения: %q", warns)
	}
	if a, _ := k.Lookup(Tree, "j"); a != "down" {
		t.Errorf("j = %q", a)
	}
	if a, ok := k.Lookup(Tree, "w"); ok {
		t.Errorf("w после none = %q", a)
	}
	if a, _ := k.Lookup(Tree, "s"); a != "down" {
		t.Error("привязки по умолчанию потеряны")
	}
	if a, _ := k.Lookup(Viewer, "ctrl+r"); a != "refresh" {
		t.Errorf("ctrl+r = %q", a)
	}
	if _, ok := k.Lookup(Global, "f2"); ok {
		t.Error("действие этапа 2 привязано")
	}
}

func TestUserBindingWarnings(t *testing.T) {
	_, warns := New(map[string]map[string]string{
		"sidebar": {"x": "up"},
		"tree": {
			"ctrl+i":       "up",      // = Tab
			"ctrl+shift+x": "down",    // = Ctrl+X
			"ctrl+b":       "top",     // префикс tmux
			"alt+up":       "top",     // занято WT
			"ctrl+shift+t": "top",     // занято WT
			"x":            "fly",     // неизвестное действие
			"hyper+x":      "up",      // неразборчиво
			"Ctrl+E":       "bottom",  // ok
			"ctrl+e":       "page_up", // дубль Ctrl+E
		},
	})
	joined := strings.Join(warns, "\n")
	for _, want := range []string{
		"keys.sidebar: неизвестный контекст",
		"Ctrl+I неотличимо от Tab",
		"Ctrl+Shift+буква",
		"префикс tmux",
		"Alt+↑ занято Windows Terminal",
		"Ctrl+Shift+T занято Windows Terminal",
		`неизвестное действие "fly"`,
		"неизвестный модификатор",
		"уже назначена",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("нет предупреждения %q в:\n%s", want, joined)
		}
	}
}

func TestDisplayAndHint(t *testing.T) {
	k := Default()
	if got := k.Hint(Tree, "up", false); got != "W/↑" {
		t.Errorf("Hint(tree, up) = %q", got)
	}
	if got := k.Hint(Global, "quit", false); got != "Ctrl+Q/Ctrl+C" {
		t.Errorf("Hint(global, quit) = %q", got)
	}
	if got := Display("alt+,", false); got != "Alt+," {
		t.Errorf("Display = %q", got)
	}
	if got := Display("shift+f5", true); got != "Shift+F5" {
		t.Errorf("Display = %q", got)
	}
	if got := Display("down", true); got != "Down" {
		t.Errorf("Display ascii = %q", got)
	}
}
