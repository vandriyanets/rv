// Пакет keymap — контексты клавиш, раскладка по умолчанию (раздел 9 ТЗ) и
// проверка пользовательских привязок (KEY-01…09).
package keymap

import (
	"fmt"
	"sort"
	"strings"
)

// Context — набор привязок.
type Context string

const (
	Global  Context = "global"
	Tree    Context = "tree"
	Viewer  Context = "viewer"
	Modal   Context = "modal"
	Changes Context = "changes" // этап 3
	Repos   Context = "repos"   // этап 5
)

// Stage — реализованный этап: действия следующих этапов известны (их можно
// упомянуть в конфиге без предупреждения), но не привязаны и не показываются.
const Stage = 1

// Action — действие, на которое можно назначить клавишу.
type Action struct {
	Context Context
	ID      string
	Title   string
	Stage   int
	Default []string
}

// Actions — все действия в порядке раздела 9 ТЗ.
var Actions = []Action{
	{Global, "quit", "Выход", 1, []string{"ctrl+q", "ctrl+c"}},
	{Global, "help", "Справка", 1, []string{"f1", "?"}},
	{Global, "toggle_sidebar", "Показать/скрыть панель", 1, []string{"alt+0"}},
	{Global, "switch_focus", "Фокус: панель / файл", 1, []string{"tab"}},
	{Global, "pick_branch", "Переключить ветку", 1, []string{"alt+b"}},
	{Global, "recent_toggle", "Фильтр N коммитов вкл/выкл", 1, []string{"alt+c"}},
	{Global, "recent_set", "Задать N", 1, []string{"alt+n"}},
	{Global, "refresh", "Обновить", 1, []string{"f5"}},
	{Global, "open_in_editor", "Открыть в редакторе", 1, []string{"ctrl+e"}},
	{Global, "mode_tree", "Режим дерева", 3, []string{"alt+1"}},
	{Global, "mode_changes", "Режим Changes", 3, []string{"alt+2"}},
	{Global, "mode_repos", "Режим Repos", 5, []string{"alt+3"}},
	{Global, "find_file", "Найти файл", 2, []string{"ctrl+p"}},
	{Global, "search_text", "Поиск по содержимому", 2, []string{"ctrl+f"}},
	{Global, "search_word_under_cursor", "Слово под курсором", 2, []string{"shift+f12"}},
	{Global, "history_back", "Назад", 2, []string{"alt+,"}},
	{Global, "history_forward", "Вперёд", 2, []string{"alt+."}},
	{Global, "fetch", "Fetch", 3, []string{"shift+f5"}},

	{Tree, "up", "Вверх", 1, []string{"w", "up"}},
	{Tree, "down", "Вниз", 1, []string{"s", "down"}},
	{Tree, "page_up", "Страница вверх", 1, []string{"pgup"}},
	{Tree, "page_down", "Страница вниз", 1, []string{"pgdown"}},
	{Tree, "top", "В начало", 1, []string{"home"}},
	{Tree, "bottom", "В конец", 1, []string{"end"}},
	{Tree, "expand", "Раскрыть", 1, []string{"d", "right"}},
	{Tree, "collapse", "Свернуть / к родителю", 1, []string{"a", "left"}},
	{Tree, "open", "Открыть файл / раскрыть папку", 1, []string{"enter", "space"}},

	{Viewer, "up", "Строка вверх", 1, []string{"up"}},
	{Viewer, "down", "Строка вниз", 1, []string{"down"}},
	{Viewer, "page_up", "Страница вверх", 1, []string{"pgup"}},
	{Viewer, "page_down", "Страница вниз", 1, []string{"pgdown"}},
	{Viewer, "top", "Начало файла", 1, []string{"home", "ctrl+home"}},
	{Viewer, "bottom", "Конец файла", 1, []string{"end", "ctrl+end"}},
	{Viewer, "goto_line", "Перейти к строке", 1, []string{"ctrl+g"}},
	{Viewer, "next_hunk", "Следующий блок правок", 3, []string{"f7"}},
	{Viewer, "prev_hunk", "Предыдущий блок правок", 3, []string{"shift+f7"}},
	{Viewer, "next_changed_file", "Следующий изменённый файл", 3, []string{"f8"}},
	{Viewer, "prev_changed_file", "Предыдущий изменённый файл", 3, []string{"shift+f8"}},
	{Viewer, "toggle_diff", "Полный файл / diff", 3, []string{"ctrl+d"}},
	{Viewer, "toggle_deleted_lines", "Раскрыть удалённые строки", 3, []string{"space"}},

	{Changes, "pick_base_from_log", "База — коммит из лога", 3, []string{"ctrl+l"}},
	{Changes, "base_last_commit", "База — последний коммит", 3, []string{"ctrl+k"}},

	{Repos, "toggle_mark", "Отметить", 5, []string{"space"}},
	{Repos, "mark_all", "Отметить все", 5, []string{"alt+a"}},
	{Repos, "group_fetch", "Fetch", 5, []string{"ctrl+r"}},
	{Repos, "group_pull", "Pull", 5, []string{"ctrl+u"}},
	{Repos, "group_checkout", "Checkout", 5, []string{"ctrl+o"}},

	{Modal, "up", "Вверх по списку", 1, []string{"up"}},
	{Modal, "down", "Вниз по списку", 1, []string{"down"}},
	{Modal, "page_up", "Страница вверх", 1, []string{"pgup"}},
	{Modal, "page_down", "Страница вниз", 1, []string{"pgdown"}},
	{Modal, "accept", "Выбрать", 1, []string{"enter"}},
	{Modal, "cancel", "Закрыть", 1, []string{"esc"}},
}

// None снимает привязку (KEY-03).
const None = "none"

// Keymap — действующие привязки.
type Keymap struct {
	binds map[Context]map[string]string // клавиша → действие или None
}

func findAction(ctx Context, id string) (Action, bool) {
	for _, a := range Actions {
		if a.Context == ctx && a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

// Default — раскладка по умолчанию.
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

// New дополняет раскладку по умолчанию привязками из [keys.<контекст>]
// (KEY-03) и проверяет их (KEY-04). Неверная привязка пропускается с
// предупреждением, остальные работают.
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
			warn("keys.%s: неизвестный контекст", cname)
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
				warn("%s: клавиша уже назначена записью %q", where, prev)
				continue
			}
			seen[key] = raw
			if action != None {
				a, ok := findAction(ctx, action)
				if !ok && ctx != Global && ctx != Modal {
					a, ok = findAction(Global, action)
				}
				if !ok {
					warn("%s: неизвестное действие %q для контекста %s", where, action, cname)
					continue
				}
				if a.Stage > Stage {
					continue // действие следующих этапов принимается молча
				}
			}
			if reason := wtReservedReason(key); reason != "" {
				warn("%s: %s; сочетание можно освободить в настройках Windows Terminal", where, reason)
				continue
			}
			if reason := unreliable(key); reason != "" {
				warn("%s: ненадёжное сочетание: %s", where, reason)
				continue
			}
			k.set(ctx, key, action)
		}
	}
	return k, warns
}

func wtReservedReason(key string) string {
	if wtReserved[key] {
		return Display(key, false) + " занято Windows Terminal"
	}
	return ""
}

// Lookup находит действие для клавиши (KEY-01). В tree и viewer привязка
// контекста перекрывает глобальную. В окнах работают только привязки modal
// и выход. Одиночная заглавная латинская буква без своей привязки
// ищется как строчная: Caps Lock не мешает W/A/S/D (KEY-09).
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

// Keys возвращает клавиши действия в контексте, в порядке раскладки по
// умолчанию, затем пользовательские.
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

// First — первая клавиша действия для короткой подсказки: «W», «Alt+B».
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

// Hint — клавиши действия для подсказок: «Alt+B» или «W/↑».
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
