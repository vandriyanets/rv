package fuzzy

import (
	"reflect"
	"testing"
)

func names(items []string, ms []Match) []string {
	var out []string
	for _, m := range ms {
		out = append(out, items[m.Index])
	}
	return out
}

func TestFind(t *testing.T) {
	items := []string{"main", "feature/login", "origin/feature/logout", "fix-lint", "release/1.2"}
	if got := names(items, Find("", items)); !reflect.DeepEqual(got, items) {
		t.Errorf("пустой шаблон: %q", got)
	}
	got := names(items, Find("flog", items))
	if len(got) != 2 || got[0] != "feature/login" {
		t.Errorf("flog: %q", got)
	}
	if got := names(items, Find("REL", items)); len(got) == 0 || got[0] != "release/1.2" {
		t.Errorf("регистр: %q", got)
	}
	if got := Find("xyz", items); len(got) != 0 {
		t.Errorf("нет совпадений: %v", got)
	}
}

func TestSegmentBonus(t *testing.T) {
	items := []string{"aXbXc", "a/b/c"}
	got := names(items, Find("abc", items))
	if got[0] != "a/b/c" {
		t.Errorf("начала сегментов должны быть выше: %q", got)
	}
}

func TestPositions(t *testing.T) {
	m := Find("fl", []string{"feature/login"})
	if len(m) != 1 || !reflect.DeepEqual(m[0].Positions, []int{0, 8}) {
		t.Errorf("позиции: %+v", m)
	}
}
