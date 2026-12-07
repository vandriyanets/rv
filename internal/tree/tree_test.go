package tree

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// names returns the visible lines as "indent+name", folders with "/".
func names(t *Tree) []string {
	var out []string
	for _, r := range t.Rows() {
		s := strings.Repeat("  ", r.Depth)
		switch {
		case r.Root:
			s += "[" + r.Label + "]"
		case r.Node == nil:
			s += "(" + r.Label + ")"
		case r.Node.Dir:
			s += r.Node.Name + "/"
		default:
			s += r.Node.Name
		}
		out = append(out, s)
	}
	return out
}

func cur(t *Tree) string {
	r, _ := t.Current()
	if r.Node == nil {
		return "(" + r.Label + ")"
	}
	return r.Node.Path
}

func single(paths ...string) *Tree {
	t := New()
	t.SetHeight(100)
	t.SetProjects([]Project{{Root: Build(paths, nil)}})
	return t
}

func TestBuildSorting(t *testing.T) {
	tr := single("b.go", "A.go", "zdir/x", "Adir/y", "a.go", "README")
	want := []string{"Adir/", "zdir/", "A.go", "a.go", "b.go", "README"}
	if got := names(tr); !reflect.DeepEqual(got, want) {
		t.Errorf("order %q, want %q", got, want)
	}
}

func TestExpandCollapseNavigation(t *testing.T) {
	tr := single("src/app/main.go", "src/util.go", "go.mod")
	// src/ is collapsed
	if got := names(tr); !reflect.DeepEqual(got, []string{"src/", "go.mod"}) {
		t.Fatalf("start: %q", got)
	}
	tr.Expand() // expand src
	tr.Expand() // to the first child: app/
	if cur(tr) != "src/app" {
		t.Fatalf("cursor %q", cur(tr))
	}
	tr.Expand() // expand app
	tr.Move(1)  // main.go
	if cur(tr) != "src/app/main.go" {
		t.Fatalf("cursor %q", cur(tr))
	}
	tr.Collapse() // file: to the parent
	if cur(tr) != "src/app" {
		t.Fatalf("to parent: %q", cur(tr))
	}
	tr.Collapse() // collapse app
	want := []string{"src/", "  app/", "  util.go", "go.mod"}
	if got := names(tr); !reflect.DeepEqual(got, want) {
		t.Errorf("after collapse %q", got)
	}
	tr.Bottom()
	if r, ok := tr.Activate(); !ok || r.Node.Path != "go.mod" {
		t.Errorf("Activate on a file: %+v %v", r, ok)
	}
	tr.Top()
	if _, ok := tr.Activate(); ok {
		t.Error("Activate on a folder returned a file")
	}
	if got := names(tr); got[0] != "src/" || len(got) != 2 {
		t.Errorf("Enter on a folder did not collapse it: %q", got)
	}
}

// A rebuild keeps expanded folders and the cursor (TREE-05, TREE-07).
func TestRebuildKeepsState(t *testing.T) {
	tr := single("a/x.go", "a/y.go", "b/z.go")
	tr.Expand()
	tr.Move(2) // a/y.go
	tr.SetProjects([]Project{{Root: Build([]string{"a/new.go", "a/x.go", "a/y.go", "b/z.go", "c.go"}, nil)}})
	if cur(tr) != "a/y.go" {
		t.Errorf("cursor %q", cur(tr))
	}
	if got := names(tr); got[1] != "  new.go" {
		t.Errorf("expansion lost: %q", got)
	}
	// The file is gone: the cursor goes to the nearest folder.
	tr.SetProjects([]Project{{Root: Build([]string{"a/x.go", "b/z.go"}, nil)}})
	if cur(tr) != "a" && cur(tr) != "a/x.go" {
		t.Errorf("cursor after removal %q", cur(tr))
	}
}

// First frame: top-level folders without content, then the full list.
func TestPendingThenFull(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"src/main.go", "node_modules/x/y.js", "README.md"} {
		full := filepath.Join(dir, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, nil, 0o644)
	}
	tr := New()
	tr.SetHeight(50)
	tr.SetProjects([]Project{{Root: BuildTop(dir, []string{"node_modules"})}})
	tr.Expand()
	if got := names(tr); !reflect.DeepEqual(got, []string{"src/", "  (…)", "README.md"}) {
		t.Fatalf("first frame %q", got)
	}
	tr.SetProjects([]Project{{Root: Build([]string{"README.md", "src/main.go"}, nil)}})
	if got := names(tr); !reflect.DeepEqual(got, []string{"src/", "  main.go", "README.md"}) {
		t.Errorf("after load %q", got)
	}
}

// Filter: all folders expanded; turning it off restores the full tree expansion (FILT-01, FILT-07).
func TestFilterMode(t *testing.T) {
	full := Build([]string{"a/x.go", "b/deep/y.go", "c.go"}, nil)
	tr := New()
	tr.SetHeight(50)
	tr.SetProjects([]Project{{Root: full}})
	tr.Expand() // expand a in the full tree

	tr.SetFilterMode(true)
	tr.SetProjects([]Project{{Root: Build([]string{"b/deep/y.go"}, nil)}})
	if got := names(tr); !reflect.DeepEqual(got, []string{"b/", "  deep/", "    y.go"}) {
		t.Fatalf("filter %q", got)
	}
	tr.Top()
	tr.Collapse() // collapse b in the filter: not remembered

	tr.SetFilterMode(false)
	tr.SetProjects([]Project{{Root: full}})
	want := []string{"a/", "  x.go", "b/", "c.go"}
	if got := names(tr); !reflect.DeepEqual(got, want) {
		t.Errorf("after turning off %q, want %q", got, want)
	}

	tr.SetFilterMode(true)
	tr.SetProjects([]Project{{Root: Build([]string{"b/deep/y.go"}, nil)}})
	if got := names(tr); len(got) != 3 {
		t.Errorf("collapse in the filter was remembered: %q", got)
	}
}

func TestMessageAndMultiProject(t *testing.T) {
	tr := New()
	tr.SetHeight(50)
	tr.SetProjects([]Project{
		{Label: "api (main)", Root: Build([]string{"a.go"}, nil)},
		{Label: "web (dev)", Message: "No files in last 10 commits"},
	})
	want := []string{"[api (main)]", "  a.go", "[web (dev)]", "  (No files in last 10 commits)"}
	if got := names(tr); !reflect.DeepEqual(got, want) {
		t.Errorf("several projects %q, want %q", got, want)
	}
}

func TestReveal(t *testing.T) {
	tr := single("a/b/c/file.go", "z.go")
	if !tr.Reveal(0, "a/b/c/file.go") || cur(tr) != "a/b/c/file.go" {
		t.Fatalf("Reveal: cursor %q", cur(tr))
	}
	if tr.Reveal(0, "missing.go") {
		t.Error("Reveal found a file that does not exist")
	}
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	var paths []string
	for i := 0; i < 50; i++ {
		paths = append(paths, fmt.Sprintf("f%02d", i))
	}
	tr := single(paths...)
	tr.SetHeight(10)
	tr.Page(1)
	tr.Page(1)
	rows, ci := tr.Visible()
	if len(rows) != 10 || ci < 0 || ci >= 10 || cur(tr) != "f20" {
		t.Errorf("scrolling: %d lines, cursor %d (%s)", len(rows), ci, cur(tr))
	}
	tr.Bottom()
	if _, ci := tr.Visible(); ci != 9 {
		t.Errorf("at the end the cursor is on %d", ci)
	}
}

func TestWalk(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"a.txt", "sub/b.txt", "node_modules/c.js", "sub/vendor/d.go"} {
		full := filepath.Join(dir, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, nil, 0o644)
	}
	got, truncated, err := Walk(dir, []string{"node_modules", "vendor"}, 100)
	if err != nil || truncated {
		t.Fatal(err, truncated)
	}
	if want := []string{"a.txt", "sub/b.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Walk = %q", got)
	}
	_, truncated, _ = Walk(dir, nil, 2)
	if !truncated {
		t.Error("limit did not work")
	}
}
