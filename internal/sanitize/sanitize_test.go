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
		{"ascii unchanged", "func main() {}", "func main() {}"},
		{"tab kept", "\tx\ty", "\tx\ty"},
		{"greek and CJK", "γειά 世界", "γειά 世界"},
		{"clear screen", "a\x1b[2Jb", "a" + r + "[2Jb"},
		{"OSC window title", "\x1b]0;evil\x07", r + "]0;evil" + r},
		{"CR and LF", "a\rb\nc", "a" + r + "b" + r + "c"},
		{"NUL", "a\x00b", "a" + r + "b"},
		{"DEL", "a\x7fb", "a" + r + "b"},
		{"C1 CSI", "a\u009b2Jb", "a" + r + "2Jb"},
		{"RLO direction override", "x\u202ey", "x" + r + "y"},
		{"FSI…PDI isolate", "\u2068x\u2069", r + "x" + r},
		{"invalid UTF-8", "a\xffb\xc3", "a" + r + "b" + r},
		{"real U+FFFD stays", "a" + r + "b", "a" + r + "b"},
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
		t.Errorf("control characters left in output: %q", out)
	}
}

func TestOneLine(t *testing.T) {
	if got := OneLine("a\tb\x1b"); got != "a b�" {
		t.Errorf("OneLine = %q", got)
	}
}
