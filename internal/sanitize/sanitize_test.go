package sanitize

import (
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	const r = "�"
	tests := []struct {
		name, in, want string
	}{
		{"ascii без изменений", "func main() {}", "func main() {}"},
		{"табуляция сохраняется", "\tx\ty", "\tx\ty"},
		{"кириллица и CJK", "привет 世界", "привет 世界"},
		{"очистка экрана", "a\x1b[2Jb", "a" + r + "[2Jb"},
		{"заголовок окна OSC", "\x1b]0;evil\x07", r + "]0;evil" + r},
		{"CR и LF", "a\rb\nc", "a" + r + "b" + r + "c"},
		{"NUL", "a\x00b", "a" + r + "b"},
		{"DEL", "a\x7fb", "a" + r + "b"},
		{"C1 CSI", "a\u009b2Jb", "a" + r + "2Jb"},
		{"смена направления RLO", "x‮y", "x" + r + "y"},
		{"изолят FSI…PDI", "⁨x⁩", r + "x" + r},
		{"неверный UTF-8", "a\xffb\xc3", "a" + r + "b" + r},
		{"настоящий U+FFFD остаётся", "a" + r + "b", "a" + r + "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := String(tt.in); got != tt.want {
				t.Errorf("String(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestStringNoEscapeLeaks(t *testing.T) {
	in := "\x1b[2J\x1b]0;title\x07\x9b31m\x1bP+q\x1b\\"
	if out := String(in); strings.ContainsAny(out, "\x1b\x07\u009b") {
		t.Errorf("в выводе остались управляющие символы: %q", out)
	}
}

func TestOneLine(t *testing.T) {
	if got := OneLine("a\tb\x1b"); got != "a b�" {
		t.Errorf("OneLine = %q", got)
	}
}
