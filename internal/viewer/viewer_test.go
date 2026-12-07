package viewer

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, content []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

var lim = Limits{HighlightMaxKB: 1, OpenMaxMB: 1}

func TestLoadText(t *testing.T) {
	d := Load(write(t, []byte("\xef\xbb\xbfline1\r\nline2\x1b[2J\r\nbad\xff\n")), lim)
	want := []string{"line1", "line2�[2J", "bad�"}
	if d.Kind != Text || !reflect.DeepEqual(d.Lines, want) {
		t.Errorf("Load = %v %q, want %q", d.Kind, d.Lines, want)
	}
	if d.NoHighlight {
		t.Error("small file not highlighted")
	}
}

func TestLoadKinds(t *testing.T) {
	if d := Load(write(t, []byte("abc\x00def")), lim); d.Kind != Binary {
		t.Errorf("binary: %v", d.Kind)
	}
	if d := Load(write(t, []byte(strings.Repeat("a", 2<<20))), lim); d.Kind != TooLarge {
		t.Errorf("large: %v", d.Kind)
	}
	if d := Load(write(t, []byte(strings.Repeat("a\n", 1000))), lim); !d.NoHighlight {
		t.Error("file larger than highlight_max_kb is highlighted")
	}
	if d := Load(filepath.Join(t.TempDir(), "nope"), lim); d.Kind != Missing {
		t.Errorf("no file: %v", d.Kind)
	}
	if d := Load(t.TempDir(), lim); d.Kind != Directory {
		t.Errorf("folder: %v", d.Kind)
	}
	if d := Load(write(t, nil), lim); d.Kind != Text || len(d.Lines) != 0 {
		t.Errorf("empty: %v %q", d.Kind, d.Lines)
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		width int
		want  []Segment
	}{
		{"short", "abc", 10, []Segment{{0, 3, 0}}},
		{"ascii", strings.Repeat("x", 25), 10, []Segment{{0, 10, 0}, {10, 20, 10}, {20, 25, 20}}},
		// CJK takes two columns per character (VIEW-04).
		{"cjk", "世界世界世", 4, []Segment{{0, 6, 0}, {6, 12, 4}, {12, 15, 8}}},
		// a wide character is not split at the boundary
		{"cjk does not fit", "a世界", 2, []Segment{{0, 1, 0}, {1, 4, 1}, {4, 7, 3}}},
		{"tab", "\tab", 5, []Segment{{0, 2, 0}, {2, 3, 5}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrap(tt.line, tt.width, 4); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrap(%q, %d) = %v, want %v", tt.line, tt.width, got, tt.want)
			}
		})
	}
}

func TestExpandTabs(t *testing.T) {
	v := New(&Doc{Lines: []string{"a\tb\tc"}}, 4)
	if got := v.Expand("a\tb\tc", Segment{0, 5, 0}); got != "a   b   c" {
		t.Errorf("Expand = %q", got)
	}
}

func doc(lines ...string) *Doc { return &Doc{Kind: Text, Lines: lines} }

// visible returns the visible rows as "line:segment".
func visible(v *View) string {
	var parts []string
	for _, r := range v.Rows() {
		if r.Line < 0 {
			parts = append(parts, "~")
			continue
		}
		parts = append(parts, fmt.Sprintf("%d:%d", r.Line, r.Seg))
	}
	return strings.Join(parts, " ")
}

// A long line: "down" scrolls through it first, then moves on (VIEW-03).
func TestLongLineScrolling(t *testing.T) {
	v := New(doc("short", strings.Repeat("x", 50), "after"), 4)
	v.SetSize(12, 3) // numbers: 2 columns, text: 10, so the long line takes 5 screen rows
	steps := []struct {
		move   func()
		cursor int
		rows   string
	}{
		{nil, 0, "0:0 1:0 1:1"},
		{v.Down, 1, "1:0 1:1 1:2"},
		{v.Down, 1, "1:1 1:2 1:3"},
		{v.Down, 1, "1:2 1:3 1:4"},
		{v.Down, 2, "1:3 1:4 2:0"},
		{v.Down, 2, "1:3 1:4 2:0"}, // end of file
		{v.Up, 1, "1:2 1:3 1:4"},
		{v.Up, 1, "1:1 1:2 1:3"},
		{v.Up, 1, "1:0 1:1 1:2"},
		{v.Up, 0, "0:0 1:0 1:1"},
	}
	for i, s := range steps {
		if s.move != nil {
			s.move()
		}
		if v.Cursor() != s.cursor || visible(v) != s.rows {
			t.Fatalf("step %d: cursor %d, rows %q; want %d, %q", i, v.Cursor(), visible(v), s.cursor, s.rows)
		}
	}
}

func TestPagingAndGoto(t *testing.T) {
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = fmt.Sprint(i + 1)
	}
	v := New(doc(lines...), 4)
	v.SetSize(40, 10)
	v.PageDown()
	if v.Cursor() != 9 {
		t.Errorf("PageDown: cursor %d", v.Cursor())
	}
	v.Bottom()
	if v.Cursor() != 99 || visible(v) != "90:0 91:0 92:0 93:0 94:0 95:0 96:0 97:0 98:0 99:0" {
		t.Errorf("Bottom: %d %q", v.Cursor(), visible(v))
	}
	v.Goto(50)
	if v.Cursor() != 49 || !strings.HasPrefix(visible(v), "46:0") {
		t.Errorf("Goto(50): %d %q", v.Cursor(), visible(v))
	}
	v.Goto(100000)
	if v.Cursor() != 99 {
		t.Errorf("Goto past the end: %d", v.Cursor())
	}
	v.Top()
	if v.Cursor() != 0 || !strings.HasPrefix(visible(v), "0:0") {
		t.Errorf("Top: %d", v.Cursor())
	}
	v.PageUp()
	if v.Cursor() != 0 {
		t.Errorf("PageUp at the start: %d", v.Cursor())
	}
}

func TestShortFileFillsWithTilde(t *testing.T) {
	v := New(doc("a", "b"), 4)
	v.SetSize(20, 4)
	if got := visible(v); got != "0:0 1:0 ~ ~" {
		t.Errorf("short file: %q", got)
	}
}

// A reloaded file: the cursor stays on its line (VIEW-08).
func TestReplaceKeepsCursor(t *testing.T) {
	v := New(doc("1", "2", "3", "4", "5"), 4)
	v.SetSize(20, 2)
	v.Goto(4)
	v.Replace(doc("1", "2", "3", "4", "5", "6"))
	if v.Cursor() != 3 {
		t.Errorf("cursor %d", v.Cursor())
	}
	v.Replace(doc("1", "2"))
	if v.Cursor() != 1 {
		t.Errorf("file got shorter: cursor %d", v.Cursor())
	}
}

func TestResizeRewraps(t *testing.T) {
	v := New(doc(strings.Repeat("y", 30)), 4)
	v.SetSize(12, 5)
	if n := len(v.Segments(0)); n != 3 {
		t.Errorf("%d segments", n)
	}
	v.SetSize(32, 5)
	if n := len(v.Segments(0)); n != 1 {
		t.Errorf("%d segments after widening", n)
	}
}

// gen1MB writes a file of about 1 MB that looks like code: various line lengths, tabs, Greek text.
func gen1MB(t testing.TB) string {
	var b strings.Builder
	for i := 0; b.Len() < 1<<20; i++ {
		fmt.Fprintf(&b, "\tfunc f%d(x int) string { return fmt.Sprint(\"γραμμή %d\", x) } // %s\n", i, i, strings.Repeat("σχόλιο ", i%20))
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "big.go")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func open1MB(path string) *View {
	d := Load(path, Limits{HighlightMaxKB: 1024, OpenMaxMB: 50})
	v := New(d, 4)
	v.SetSize(100, 40)
	v.Goto(len(d.Lines) / 2)
	v.Rows()
	return v
}

// NFR-03: a file up to 1 MB is shown within 100 ms (highlighting may come later).
func TestOpen1MBBudget(t *testing.T) {
	path := gen1MB(t)
	d := time.Hour
	for i := 0; i < 3; i++ {
		start := time.Now()
		v := open1MB(path)
		d = min(d, time.Since(start))
		if v.Doc().Kind != Text {
			t.Fatalf("kind %v", v.Doc().Kind)
		}
	}
	t.Logf("1 MB: %s", d)
	if d > 100*time.Millisecond {
		t.Errorf("opening 1 MB took %s, budget 100 ms", d)
	}
}

func BenchmarkOpen1MB(b *testing.B) {
	path := gen1MB(b)
	for i := 0; i < b.N; i++ {
		open1MB(path)
	}
}
