package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSampleParsesToDefaults(t *testing.T) {
	c, warns := Parse(Sample)
	if len(warns) > 0 {
		t.Fatalf("sample config gives warnings: %q", warns)
	}
	if !reflect.DeepEqual(c, Default()) {
		t.Errorf("sample does not match the defaults:\n%+v\n%+v", c, Default())
	}
}

func TestParseValues(t *testing.T) {
	c, warns := Parse(`
editor = "subl {file}:{line}"
theme = "light"
color = "256"
glyphs = "ascii"
tab_width = 8
recent_commits = 25
ignore = ["node_modules"]

[viewer]
highlight_max_kb = 10

[projects.api]
path = "/srv/api"

[keys.tree]
"j" = "down"
"x" = "none"
`)
	if len(warns) > 0 {
		t.Fatalf("warnings: %q", warns)
	}
	if c.Editor != "subl {file}:{line}" || c.Theme != "light" || c.Color != "256" || c.Glyphs != "ascii" ||
		c.TabWidth != 8 || c.RecentCommits != 25 || c.HighlightMaxKB != 10 {
		t.Errorf("values not read: %+v", c)
	}
	if !reflect.DeepEqual(c.Ignore, []string{"node_modules"}) {
		t.Errorf("ignore = %q", c.Ignore)
	}
	if c.Projects["api"].Path != "/srv/api" {
		t.Errorf("projects = %+v", c.Projects)
	}
	if c.Keys["tree"]["j"] != "down" || c.Keys["tree"]["x"] != "none" {
		t.Errorf("keys = %+v", c.Keys)
	}
}

// An invalid value gives the default for that setting and a warning;
// other settings are read (CFG-02).
func TestParseBadValues(t *testing.T) {
	c, warns := Parse(`
theme = "solarized"
tab_width = "four"
recent_commits = 0
color = "truecolor"
`)
	if c.Theme != "dark" || c.TabWidth != 4 || c.RecentCommits != 10 {
		t.Errorf("invalid values not replaced: %+v", c)
	}
	if c.Color != "truecolor" {
		t.Errorf("valid value lost: color = %q", c.Color)
	}
	if len(warns) != 3 {
		t.Errorf("%d warnings, want 3: %q", len(warns), warns)
	}
}

func TestParseBrokenTOML(t *testing.T) {
	c, warns := Parse("theme = \"light\"\nthis is not toml\n")
	if !reflect.DeepEqual(c, Default()) {
		t.Errorf("invalid TOML did not give all defaults: %+v", c)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "TOML") {
		t.Errorf("warnings: %q", warns)
	}
}

// An unknown key gives a warning; a top-level key after a table gets a hint (CFG-03).
func TestParseUnknownKeys(t *testing.T) {
	_, warns := Parse(`
colour = "auto"
[viewer]
theme = "light"
foo = 1
`)
	joined := strings.Join(warns, "\n")
	for _, want := range []string{"colour: unknown key", "viewer.theme: unknown key; top-level keys", "viewer.foo: unknown key"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no warning %q in %q", want, warns)
		}
	}
}

// Keys of later stages are accepted silently (CFG-03).
func TestParseFutureKeysSilently(t *testing.T) {
	_, warns := Parse(`
roots = ["~/code"]
scan_depth = 2
[viewer]
diff_context = 5
[git]
fetch_interval_min = 0
parallel_jobs = 4
[search]
max_results = 10
history_size = 5
[projects.web]
path = "~/web"
base_branch = "develop"
[[url_rules]]
name = "x"
pattern = "y"
remote = "z"
pr_ref = "w"
`)
	if len(warns) > 0 {
		t.Errorf("warnings for keys of later stages: %q", warns)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	// No file: no warnings.
	c, warns := Load("")
	if len(warns) > 0 || c.Path != filepath.Join(dir, "rv", "config.toml") {
		t.Errorf("no file: %q, path %s", warns, c.Path)
	}

	// An explicit --config with a missing file gives a warning.
	if _, warns := Load(filepath.Join(dir, "missing.toml")); len(warns) != 1 {
		t.Errorf("explicit path without a file: %q", warns)
	}

	path := filepath.Join(dir, "rv", "config.toml")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("theme = \"light\"\nbogus = 1\n"), 0o644)
	c, warns = Load("")
	if c.Theme != "light" || len(warns) != 1 || !strings.HasPrefix(warns[0], "config.toml: ") {
		t.Errorf("load: theme=%s warns=%q", c.Theme, warns)
	}
}

func TestExpandHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	if got := ExpandHome("~/src"); got != filepath.Join(home, "src") {
		t.Errorf("ExpandHome = %s", got)
	}
	if got := ExpandHome("/abs/~x"); got != "/abs/~x" {
		t.Errorf("ExpandHome = %s", got)
	}
}
