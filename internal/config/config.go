// Package config loads and validates ~/.config/rv/config.toml (spec section 8).
//
// An error in one setting does not break the others: that setting gets its
// default value and a warning (CFG-02). Key bindings are only read here as
// strings; the keymap package validates them.
package config

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Project is a short project name: rv <alias>.
type Project struct {
	Path       string
	BaseBranch string // stage 3
}

// URLRule is a rule for parsing a PR link (stage 4).
type URLRule struct {
	Name, Pattern, Remote, PRRef string
}

// Config holds all rv settings.
type Config struct {
	Editor        string
	Theme         string // dark | light
	Color         string // auto | truecolor | 256
	Glyphs        string // unicode | ascii
	TabWidth      int
	RecentCommits int
	Ignore        []string
	Roots         []string // stage 4
	ScanDepth     int      // stage 4

	HighlightMaxKB int
	OpenMaxMB      int
	DiffContext    int // stage 3

	FetchIntervalMin int // stage 3
	ParallelJobs     int // stage 5

	SearchMaxResults int // stage 2
	HistorySize      int // stage 2

	Projects map[string]Project
	URLRules []URLRule

	// Keys are the bindings from [keys.<context>]: key -> action.
	Keys map[string]map[string]string

	// Path is the settings file path (shown in help).
	Path string
}

// Default returns the default values.
func Default() Config {
	return Config{
		Editor:           "code -g {file}:{line}",
		Theme:            "dark",
		Color:            "auto",
		Glyphs:           "unicode",
		TabWidth:         4,
		RecentCommits:    10,
		Ignore:           []string{".git", "node_modules", "vendor", "dist", "build", "target"},
		Roots:            []string{"~/src"},
		ScanDepth:        3,
		HighlightMaxKB:   1024,
		OpenMaxMB:        50,
		DiffContext:      3,
		FetchIntervalMin: 10,
		ParallelJobs:     8,
		SearchMaxResults: 5000,
		HistorySize:      100,
		Projects:         map[string]Project{},
		Keys:             map[string]map[string]string{},
	}
}

// Sample is an example config with the default values (--print-config, CFG-05).
//
//go:embed sample.toml
var Sample string

// DefaultPath is $XDG_CONFIG_HOME/rv/config.toml or ~/.config/rv/config.toml (CFG-01).
func DefaultPath() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "rv", "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "rv", "config.toml")
	}
	return filepath.Join(home, ".config", "rv", "config.toml")
}

// Load reads the settings. explicit is the path from --config, or empty.
// A missing default file is not an error (CFG-02).
func Load(explicit string) (Config, []string) {
	path := explicit
	if path == "" {
		path = DefaultPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		c := Default()
		c.Path = path
		if os.IsNotExist(err) && explicit == "" {
			return c, nil
		}
		return c, []string{fmt.Sprintf("%s: %v; using default values", path, err)}
	}
	c, warns := Parse(string(data))
	c.Path = path
	for i, w := range warns {
		warns[i] = filepath.Base(path) + ": " + w
	}
	return c, warns
}

// Parse parses TOML. Invalid TOML gives all default values and a warning;
// an invalid value gives the default for that setting.
func Parse(data string) (Config, []string) {
	c := Default()
	var raw map[string]any
	if _, err := toml.Decode(data, &raw); err != nil {
		return c, []string{fmt.Sprintf("cannot parse TOML: %v; using all default values", err)}
	}
	p := &parser{}
	for _, k := range sortedKeys(raw) {
		v := raw[k]
		switch k {
		case "editor":
			c.Editor = p.str(k, v, c.Editor)
		case "theme":
			c.Theme = p.enum(k, v, c.Theme, "dark", "light")
		case "color":
			c.Color = p.enum(k, v, c.Color, "auto", "truecolor", "256")
		case "glyphs":
			c.Glyphs = p.enum(k, v, c.Glyphs, "unicode", "ascii")
		case "tab_width":
			c.TabWidth = p.intRange(k, v, c.TabWidth, 1, 16)
		case "recent_commits":
			c.RecentCommits = p.intRange(k, v, c.RecentCommits, 1, 10000)
		case "ignore":
			c.Ignore = p.strList(k, v, c.Ignore)
		case "roots":
			c.Roots = p.strList(k, v, c.Roots)
		case "scan_depth":
			c.ScanDepth = p.intRange(k, v, c.ScanDepth, 1, 10)
		case "viewer":
			p.table(k, v, map[string]func(string, any){
				"highlight_max_kb": func(n string, v any) { c.HighlightMaxKB = p.intRange(n, v, c.HighlightMaxKB, 1, 1<<20) },
				"open_max_mb":      func(n string, v any) { c.OpenMaxMB = p.intRange(n, v, c.OpenMaxMB, 1, 1<<12) },
				"diff_context":     func(n string, v any) { c.DiffContext = p.intRange(n, v, c.DiffContext, 0, 1000) },
			})
		case "git":
			p.table(k, v, map[string]func(string, any){
				"fetch_interval_min": func(n string, v any) { c.FetchIntervalMin = p.intRange(n, v, c.FetchIntervalMin, 0, 1440) },
				"parallel_jobs":      func(n string, v any) { c.ParallelJobs = p.intRange(n, v, c.ParallelJobs, 1, 64) },
			})
		case "search":
			p.table(k, v, map[string]func(string, any){
				"max_results":  func(n string, v any) { c.SearchMaxResults = p.intRange(n, v, c.SearchMaxResults, 1, 1000000) },
				"history_size": func(n string, v any) { c.HistorySize = p.intRange(n, v, c.HistorySize, 1, 10000) },
			})
		case "projects":
			c.Projects = p.projects(k, v)
		case "url_rules":
			c.URLRules = p.urlRules(k, v)
		case "keys":
			c.Keys = p.keys(k, v)
		default:
			p.warn("%s: unknown key", k)
		}
	}
	return c, p.warns
}

// topLevel are the top-level keys: if one appears inside a table, the user
// most likely wrote it after a [table].
var topLevel = map[string]bool{
	"editor": true, "theme": true, "color": true, "glyphs": true, "tab_width": true,
	"recent_commits": true, "ignore": true, "roots": true, "scan_depth": true,
}

type parser struct {
	warns []string
}

func (p *parser) warn(format string, a ...any) {
	p.warns = append(p.warns, fmt.Sprintf(format, a...))
}

func (p *parser) unknown(name string) {
	_, key, _ := strings.Cut(name, ".")
	if topLevel[key] {
		p.warn("%s: unknown key; top-level keys go before the first [table]", name)
		return
	}
	p.warn("%s: unknown key", name)
}

func (p *parser) str(name string, v any, def string) string {
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		p.warn("%s: expected a non-empty string; using %q", name, def)
		return def
	}
	return s
}

func (p *parser) enum(name string, v any, def string, allowed ...string) string {
	s, ok := v.(string)
	if ok {
		for _, a := range allowed {
			if s == a {
				return s
			}
		}
	}
	p.warn("%s: allowed values are %s; using %q", name, strings.Join(quoteAll(allowed), ", "), def)
	return def
}

func (p *parser) intRange(name string, v any, def, lo, hi int) int {
	n, ok := v.(int64)
	if !ok || n < int64(lo) || n > int64(hi) {
		p.warn("%s: expected an integer from %d to %d; using %d", name, lo, hi, def)
		return def
	}
	return int(n)
}

func (p *parser) strList(name string, v any, def []string) []string {
	arr, ok := v.([]any)
	if !ok {
		p.warn("%s: expected a list of strings; using the default", name)
		return def
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			p.warn("%s: expected a list of strings; using the default", name)
			return def
		}
		out = append(out, s)
	}
	return out
}

func (p *parser) table(name string, v any, fields map[string]func(string, any)) {
	m, ok := v.(map[string]any)
	if !ok {
		p.warn("%s: expected a table [%s]", name, name)
		return
	}
	for _, k := range sortedKeys(m) {
		full := name + "." + k
		if f, ok := fields[k]; ok {
			f(full, m[k])
		} else {
			p.unknown(full)
		}
	}
}

func (p *parser) projects(name string, v any) map[string]Project {
	out := map[string]Project{}
	m, ok := v.(map[string]any)
	if !ok {
		p.warn("%s: expected a table [projects.<alias>]", name)
		return out
	}
	for _, alias := range sortedKeys(m) {
		pname := name + "." + alias
		var pr Project
		p.table(pname, m[alias], map[string]func(string, any){
			"path":        func(n string, v any) { pr.Path = p.str(n, v, "") },
			"base_branch": func(n string, v any) { pr.BaseBranch = p.str(n, v, "") },
		})
		if pr.Path == "" {
			p.warn("%s: no path; project skipped", pname)
			continue
		}
		pr.Path = ExpandHome(pr.Path)
		out[alias] = pr
	}
	return out
}

func (p *parser) urlRules(name string, v any) []URLRule {
	arr, ok := v.([]map[string]any)
	if !ok {
		p.warn("%s: expected an array of tables [[url_rules]]", name)
		return nil
	}
	var out []URLRule
	for i, m := range arr {
		var r URLRule
		p.table(fmt.Sprintf("%s[%d]", name, i), m, map[string]func(string, any){
			"name":    func(n string, v any) { r.Name = p.str(n, v, "") },
			"pattern": func(n string, v any) { r.Pattern = p.str(n, v, "") },
			"remote":  func(n string, v any) { r.Remote = p.str(n, v, "") },
			"pr_ref":  func(n string, v any) { r.PRRef = p.str(n, v, "") },
		})
		out = append(out, r)
	}
	return out
}

func (p *parser) keys(name string, v any) map[string]map[string]string {
	out := map[string]map[string]string{}
	m, ok := v.(map[string]any)
	if !ok {
		p.warn("%s: expected a table [keys.<context>]", name)
		return out
	}
	for _, ctx := range sortedKeys(m) {
		cm, ok := m[ctx].(map[string]any)
		if !ok {
			p.warn("%s.%s: expected a table of keys", name, ctx)
			continue
		}
		binds := map[string]string{}
		for _, key := range sortedKeys(cm) {
			action, ok := cm[key].(string)
			if !ok {
				p.warn("%s.%s.%q: the action must be a string", name, ctx, key)
				continue
			}
			binds[key] = action
		}
		out[ctx] = binds
	}
	return out
}

// ExpandHome expands ~/ at the start of a path.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}
