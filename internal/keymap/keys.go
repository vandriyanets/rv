package keymap

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// named holds the names of special keys (as Bubble Tea v2 writes them) and their synonyms.
var named = map[string]string{
	"up": "up", "down": "down", "left": "left", "right": "right",
	"pgup": "pgup", "pageup": "pgup", "pgdown": "pgdown", "pgdn": "pgdown", "pagedown": "pgdown",
	"home": "home", "end": "end", "enter": "enter", "return": "enter", "tab": "tab",
	"esc": "esc", "escape": "esc", "space": "space", "backspace": "backspace",
	"delete": "delete", "del": "delete", "insert": "insert", "ins": "insert",
}

func init() {
	for i := 1; i <= 20; i++ {
		f := fmt.Sprintf("f%d", i)
		named[f] = f
	}
}

// Normalize turns a key from the config into the form Bubble Tea v2 sends
// (KeyPressMsg.String): modifiers in the order ctrl, alt, shift; shift+letter
// is an uppercase letter.
func Normalize(s string) (string, error) {
	if s == " " {
		return "space", nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty key")
	}
	var parts []string
	if strings.HasSuffix(s, "++") {
		parts = append(strings.Split(strings.TrimSuffix(s, "++"), "+"), "+")
	} else {
		parts = strings.Split(s, "+")
	}
	if len(s) == 1 {
		parts = []string{s}
	}
	base := parts[len(parts)-1]
	var ctrl, alt, shift bool
	for _, m := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "ctrl", "control":
			ctrl = true
		case "alt", "opt", "option":
			alt = true
		case "shift":
			shift = true
		default:
			return "", fmt.Errorf("unknown modifier %q in %q", m, s)
		}
	}

	if n, ok := named[strings.ToLower(base)]; ok {
		base = n
	} else if utf8.RuneCountInString(base) == 1 {
		r, _ := utf8.DecodeRuneInString(base)
		if !unicode.IsPrint(r) {
			return "", fmt.Errorf("unreadable key %q", s)
		}
		switch {
		case unicode.IsLetter(r) && (ctrl || alt):
			// Ctrl+B and Ctrl+b are the same; Alt+B is alt+shift+b.
			if unicode.IsUpper(r) && !ctrl {
				shift = true
			}
			base = string(unicode.ToLower(r))
		case unicode.IsLetter(r) && shift:
			// The terminal sends shift+w as "W".
			base, shift = string(unicode.ToUpper(r)), false
		case shift && !ctrl && !alt:
			return "", fmt.Errorf("%q: write the character itself, for example \"?\" instead of \"shift+/\"", s)
		}
	} else {
		return "", fmt.Errorf("unreadable key %q", s)
	}

	var b strings.Builder
	if ctrl {
		b.WriteString("ctrl+")
	}
	if alt {
		b.WriteString("alt+")
	}
	if shift {
		b.WriteString("shift+")
	}
	b.WriteString(base)
	return b.String(), nil
}

// unreliable lists keys that the terminal cannot tell apart or intercepts (KEY-06).
func unreliable(k string) string {
	switch k {
	case "ctrl+i":
		return "Ctrl+I cannot be told apart from Tab"
	case "ctrl+m":
		return "Ctrl+M cannot be told apart from Enter"
	case "ctrl+h":
		return "Ctrl+H cannot be told apart from Backspace"
	case "ctrl+[":
		return "Ctrl+[ cannot be told apart from Esc"
	case "ctrl+j":
		return "Ctrl+J cannot be told apart from a line feed"
	case "ctrl+b", "ctrl+a":
		return "it is the tmux or screen prefix"
	case "ctrl+z":
		return "Ctrl+Z suspends the program"
	}
	if rest, ok := strings.CutPrefix(k, "ctrl+shift+"); ok && len(rest) == 1 && isLetter(rest) {
		return "Ctrl+Shift+letter cannot be told apart from Ctrl+letter"
	}
	if rest, ok := strings.CutPrefix(k, "ctrl+"); ok && utf8.RuneCountInString(rest) == 1 && !isLetter(rest) {
		return "terminals pass Ctrl+digit and Ctrl+symbol unreliably"
	}
	return ""
}

func isLetter(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r < utf8.RuneSelf && unicode.IsLetter(r)
}

// wtReserved lists keys taken by Windows Terminal by default (KEY-07).
var wtReserved = func() map[string]bool {
	m := map[string]bool{}
	add := func(keys ...string) {
		for _, k := range keys {
			m[k] = true
		}
	}
	for _, a := range []string{"up", "down", "left", "right"} {
		add("alt+"+a, "alt+shift+"+a)
	}
	add("alt+shift+d", "alt+shift+-", "alt+shift++", "alt+_", "alt++", "ctrl+alt+left",
		"ctrl+tab", "ctrl+shift+tab", "ctrl+v", "ctrl+insert", "shift+insert",
		"ctrl++", "ctrl+-", "ctrl+0", "ctrl+=", "ctrl+,", "ctrl+alt+,",
		"alt+space", "alt+enter", "f11", "alt+f4")
	for i := 1; i <= 8; i++ {
		add(fmt.Sprintf("ctrl+alt+%d", i))
	}
	for i := 1; i <= 9; i++ {
		add(fmt.Sprintf("ctrl+shift+%d", i))
	}
	for _, k := range []string{"t", "d", "w", "f", "a", "m", "c", "v", "space", ",", "up", "down", "pgup", "pgdown", "home", "end"} {
		add("ctrl+shift+" + k)
	}
	return m
}()

// Display is the key label for help and the bottom bar: Ctrl+Q, Alt+B, ↑.
func Display(k string, ascii bool) string {
	arrows := map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}
	if ascii {
		arrows = map[string]string{"up": "Up", "down": "Down", "left": "Left", "right": "Right"}
	}
	words := map[string]string{
		"pgup": "PgUp", "pgdown": "PgDn", "home": "Home", "end": "End", "enter": "Enter",
		"tab": "Tab", "esc": "Esc", "space": "Space", "backspace": "Backspace",
		"delete": "Del", "insert": "Ins", "ctrl": "Ctrl", "alt": "Alt", "shift": "Shift",
	}
	var parts []string
	if strings.HasSuffix(k, "++") {
		parts = append(strings.Split(strings.TrimSuffix(k, "++"), "+"), "+")
	} else {
		parts = strings.Split(k, "+")
	}
	if k == "+" {
		parts = []string{"+"}
	}
	for i, p := range parts {
		switch {
		case arrows[p] != "":
			parts[i] = arrows[p]
		case words[p] != "":
			parts[i] = words[p]
		case len(p) >= 2 && p[0] == 'f' && p[1] >= '0' && p[1] <= '9':
			parts[i] = "F" + p[1:]
		case len(p) == 1 && p[0] >= 'a' && p[0] <= 'z':
			parts[i] = strings.ToUpper(p)
		}
	}
	return strings.Join(parts, "+")
}
