// Package keymap holds key contexts, the default layout (spec section 9) and
// validation of user bindings (KEY-01…09).
package keymap

import (
	"fmt"
	"sort"
	"strings"
)

// Context is a set of bindings.
type Context string

const (
	Global  Context = "global"
	Tree    Context = "tree"
	Viewer  Context = "viewer"
	Modal   Context = "modal"
	Changes Context = "changes" // stage 3
	Repos   Context = "repos"   // stage 5
)

// Stage is the implemented stage: actions of later stages are known (they can
// be named in the config without a warning) but are not bound or shown.
const Stage = 1

// Action is an action that a key can be bound to.
type Action struct {
	Context Context
	ID      string
	Title   string
	Stage   int
	Default []string
}

// Actions lists all actions in the order of spec section 9.
var Actions = []Action{
	{Global, "quit", "Quit", 1, []string{"ctrl+q", "ctrl+c"}},
	{Global, "help", "Help", 1, []string{"f1", "?"}},
	{Global, "toggle_sidebar", "Show/hide tree", 1, []string{"alt+0"}},
	{Global, "switch_focus", "Focus: tree / file", 1, []string{"tab"}},
	{Global, "pick_branch", "Switch branch", 1, []string{"alt+b"}},
	{Global, "recent_toggle", "Last N commits filter on/off", 1, []string{"alt+c"}},
	{Global, "recent_set", "Set N", 1, []string{"alt+n"}},
	{Global, "refresh", "Refresh", 1, []string{"f5"}},
	{Global, "open_in_editor", "Open in editor", 1, []string{"ctrl+e"}},
	{Global, "mode_tree", "Tree mode", 3, []string{"alt+1"}},
	{Global, "mode_changes", "Changes mode", 3, []string{"alt+2"}},
	{Global, "mode_repos", "Repos mode", 5, []string{"alt+3"}},
	{Global, "find_file", "Find file", 2, []string{"ctrl+p"}},
	{Global, "search_text", "Search file contents", 2, []string{"ctrl+f"}},
	{Global, "search_word_under_cursor", "Search word under cursor", 2, []string{"shift+f12"}},
	{Global, "history_back", "Back", 2, []string{"alt+,"}},
	{Global, "history_forward", "Forward", 2, []string{"alt+."}},
	{Global, "fetch", "Fetch", 3, []string{"shift+f5"}},

	{Tree, "up", "Up", 1, []string{"w", "up"}},
	{Tree, "down", "Down", 1, []string{"s", "down"}},
	{Tree, "page_up", "Page up", 1, []string{"pgup"}},
	{Tree, "page_down", "Page down", 1, []string{"pgdown"}},
	{Tree, "top", "To the top", 1, []string{"home"}},
	{Tree, "bottom", "To the bottom", 1, []string{"end"}},
	{Tree, "expand", "Expand", 1, []string{"d", "right"}},
	{Tree, "collapse", "Collapse / to parent", 1, []string{"a", "left"}},
	{Tree, "open", "Open file / expand folder", 1, []string{"enter", "space"}},

	{Viewer, "up", "Line up", 1, []string{"up"}},
	{Viewer, "down", "Line down", 1, []string{"down"}},
	{Viewer, "page_up", "Page up", 1, []string{"pgup"}},
	{Viewer, "page_down", "Page down", 1, []string{"pgdown"}},
	{Viewer, "top", "Start of file", 1, []string{"home", "ctrl+home"}},
	{Viewer, "bottom", "End of file", 1, []string{"end", "ctrl+end"}},
	{Viewer, "goto_line", "Go to line", 1, []string{"ctrl+g"}},
	{Viewer, "next_hunk", "Next hunk", 3, []string{"f7"}},
	{Viewer, "prev_hunk", "Previous hunk", 3, []string{"shift+f7"}},
	{Viewer, "next_changed_file", "Next changed file", 3, []string{"f8"}},
	{Viewer, "prev_changed_file", "Previous changed file", 3, []string{"shift+f8"}},
	{Viewer, "toggle_diff", "Full file / diff", 3, []string{"ctrl+d"}},
	{Viewer, "toggle_deleted_lines", "Show deleted lines", 3, []string{"space"}},

	{Changes, "pick_base_from_log", "Base: commit from the log", 3, []string{"ctrl+l"}},
	{Changes, "base_last_commit", "Base: last commit", 3, []string{"ctrl+k"}},

	{Repos, "toggle_mark", "Mark", 5, []string{"space"}},
	{Repos, "mark_all", "Mark all", 5, []string{"alt+a"}},
	{Repos, "group_fetch", "Fetch", 5, []string{"ctrl+r"}},
	{Repos, "group_pull", "Pull", 5, []string{"ctrl+u"}},
	{Repos, "group_checkout", "Checkout", 5, []string{"ctrl+o"}},

	{Modal, "up", "Up the list", 1, []string{"up"}},
	{Modal, "down", "Down the list", 1, []string{"down"}},
	{Modal, "page_up", "Page up", 1, []string{"pgup"}},
	{Modal, "page_down", "Page down", 1, []string{"pgdown"}},
	{Modal, "accept", "Select", 1, []string{"enter"}},
	{Modal, "cancel", "Close", 1, []string{"esc"}},
}

// None removes a binding (KEY-03).
const None = "none"

// Keymap holds the active bindings.
type Keymap struct {
	binds map[Context]map[string]string // key -> action or None
}

func findAction(ctx Context, id string) (Action, bool) {
	for _, a := range Actions {
		if a.Context == ctx && a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

// Default returns the default layout.
func Default() *Keymap {
	k := &Keymap{binds: map[Context]map[string]string{}}
	for _, a := range Actions {
		if a.Stage > Stage {
			continue
		}
		for _, key := range a.Default {
			k.set(a.Context, key, a.ID)
		}
	}
	return k
}

func (k *Keymap) set(ctx Context, key, action string) {
	if k.binds[ctx] == nil {
		k.binds[ctx] = map[string]string{}
	}
	k.binds[ctx][key] = action
}

var contexts = map[Context]bool{Global: true, Tree: true, Viewer: true, Modal: true, Changes: true, Repos: true}

// New extends the default layout with bindings from [keys.<context>]
// (KEY-03) and validates them (KEY-04). An invalid binding is skipped with a
// warning; the others work.
func New(user map[string]map[string]string) (*Keymap, []string) {
	k := Default()
	var warns []string
	warn := func(format string, a ...any) { warns = append(warns, fmt.Sprintf(format, a...)) }

	ctxNames := make([]string, 0, len(user))
	for c := range user {
		ctxNames = append(ctxNames, c)
	}
	sort.Strings(ctxNames)
	for _, cname := range ctxNames {
		ctx := Context(cname)
		if !contexts[ctx] {
			warn("keys.%s: unknown context", cname)
			continue
		}
		rawKeys := make([]string, 0, len(user[cname]))
		for r := range user[cname] {
			rawKeys = append(rawKeys, r)
		}
		sort.Strings(rawKeys)
		seen := map[string]string{}
		for _, raw := range rawKeys {
			action := user[cname][raw]
			where := fmt.Sprintf("keys.%s.%q", cname, raw)
			key, err := Normalize(raw)
			if err != nil {
				warn("%s: %v", where, err)
				continue
			}
			if prev, dup := seen[key]; dup {
				warn("%s: key is already bound by entry %q", where, prev)
				continue
			}
			seen[key] = raw
			if action != None {
				a, ok := findAction(ctx, action)
				if !ok && ctx != Global && ctx != Modal {
					a, ok = findAction(Global, action)
				}
				if !ok {
					warn("%s: unknown action %q for context %s", where, action, cname)
					continue
				}
				if a.Stage > Stage {
					continue // actions of later stages are accepted silently
				}
			}
			if reason := wtReservedReason(key); reason != "" {
				warn("%s: %s; you can free the key in the Windows Terminal settings", where, reason)
				continue
			}
			if reason := unreliable(key); reason != "" {
				warn("%s: unreliable key: %s", where, reason)
				continue
			}
			k.set(ctx, key, action)
		}
	}
	return k, warns
}

func wtReservedReason(key string) string {
	if wtReserved[key] {
		return Display(key, false) + " is taken by Windows Terminal"
	}
	return ""
}

// Lookup finds the action for a key (KEY-01). In tree and viewer a context
// binding overrides the global one. In windows only modal bindings and quit
// work. A single uppercase Latin letter without its own binding is looked up
// as lowercase, so Caps Lock does not break W/A/S/D (KEY-09).
func (k *Keymap) Lookup(ctx Context, key string) (string, bool) {
	if a, ok := k.lookup(ctx, key); ok {
		return a, true
	}
	if len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z' {
		return k.lookup(ctx, strings.ToLower(key))
	}
	return "", false
}

func (k *Keymap) lookup(ctx Context, key string) (string, bool) {
	if a, ok := k.binds[ctx][key]; ok {
		if a == None {
			return "", false
		}
		return a, true
	}
	if ctx == Global {
		return "", false
	}
	a, ok := k.binds[Global][key]
	if !ok || a == None {
		return "", false
	}
	if ctx == Modal && a != "quit" {
		return "", false
	}
	return a, true
}

// Keys returns the keys of an action in a context: default layout order
// first, then user keys.
func (k *Keymap) Keys(ctx Context, action string) []string {
	var out []string
	seen := map[string]bool{}
	if a, ok := findAction(ctx, action); ok {
		for _, key := range a.Default {
			if k.binds[ctx][key] == action {
				out = append(out, key)
				seen[key] = true
			}
		}
	}
	var extra []string
	for key, a := range k.binds[ctx] {
		if a == action && !seen[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

// First is the first key of an action for a short hint: "W", "Alt+B".
func (k *Keymap) First(ctx Context, action string, ascii bool) string {
	keys := k.Keys(ctx, action)
	if len(keys) == 0 && ctx != Global {
		keys = k.Keys(Global, action)
	}
	if len(keys) == 0 {
		return ""
	}
	return Display(keys[0], ascii)
}

// Hint is the keys of an action for hints: "Alt+B" or "W/↑".
func (k *Keymap) Hint(ctx Context, action string, ascii bool) string {
	keys := k.Keys(ctx, action)
	if len(keys) == 0 && ctx != Global {
		keys = k.Keys(Global, action)
	}
	parts := make([]string, len(keys))
	for i, key := range keys {
		parts[i] = Display(key, ascii)
	}
	return strings.Join(parts, "/")
}
