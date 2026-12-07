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
		t.Fatalf("пример настроек даёт предупреждения: %q", warns)
	}
	if !reflect.DeepEqual(c, Default()) {
		t.Errorf("пример не совпадает со значениями по умолчанию:\n%+v\n%+v", c, Default())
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
		t.Fatalf("предупреждения: %q", warns)
	}
	if c.Editor != "subl {file}:{line}" || c.Theme != "light" || c.Color != "256" || c.Glyphs != "ascii" ||
		c.TabWidth != 8 || c.RecentCommits != 25 || c.HighlightMaxKB != 10 {
		t.Errorf("значения не прочитаны: %+v", c)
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

// Неверное значение — значение по умолчанию для этого пункта и предупреждение;
// остальные пункты читаются (CFG-02).
func TestParseBadValues(t *testing.T) {
	c, warns := Parse(`
theme = "solarized"
tab_width = "four"
recent_commits = 0
color = "truecolor"
`)
	if c.Theme != "dark" || c.TabWidth != 4 || c.RecentCommits != 10 {
		t.Errorf("неверные значения не заменены: %+v", c)
	}
	if c.Color != "truecolor" {
		t.Errorf("верное значение потеряно: color = %q", c.Color)
	}
	if len(warns) != 3 {
		t.Errorf("предупреждений %d, want 3: %q", len(warns), warns)
	}
}

func TestParseBrokenTOML(t *testing.T) {
	c, warns := Parse("theme = \"light\"\nthis is not toml\n")
	if !reflect.DeepEqual(c, Default()) {
		t.Errorf("при битом TOML не все значения по умолчанию: %+v", c)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "TOML") {
		t.Errorf("предупреждения: %q", warns)
	}
}

// Неизвестный ключ — предупреждение; ключ верхнего уровня после таблицы — с подсказкой (CFG-03).
func TestParseUnknownKeys(t *testing.T) {
	_, warns := Parse(`
colour = "auto"
[viewer]
theme = "light"
foo = 1
`)
	joined := strings.Join(warns, "\n")
	for _, want := range []string{"colour: неизвестный ключ", "viewer.theme: неизвестный ключ; ключи верхнего уровня", "viewer.foo: неизвестный ключ"} {
		if !strings.Contains(joined, want) {
			t.Errorf("нет предупреждения %q в %q", want, warns)
		}
	}
}

// Ключи следующих этапов принимаются молча (CFG-03).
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
		t.Errorf("предупреждения для ключей будущих этапов: %q", warns)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	// Нет файла — без предупреждений.
	c, warns := Load("")
	if len(warns) > 0 || c.Path != filepath.Join(dir, "rv", "config.toml") {
		t.Errorf("нет файла: %q, path %s", warns, c.Path)
	}

	// Явный --config с несуществующим файлом — предупреждение.
	if _, warns := Load(filepath.Join(dir, "missing.toml")); len(warns) != 1 {
		t.Errorf("явный путь без файла: %q", warns)
	}

	path := filepath.Join(dir, "rv", "config.toml")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("theme = \"light\"\nbogus = 1\n"), 0o644)
	c, warns = Load("")
	if c.Theme != "light" || len(warns) != 1 || !strings.HasPrefix(warns[0], "config.toml: ") {
		t.Errorf("загрузка: theme=%s warns=%q", c.Theme, warns)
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
