package highlight

import (
	"testing"
)

func classAt(spans []Span, off int) Class {
	for _, s := range spans {
		if off >= s.Start && off < s.End {
			return s.Class
		}
	}
	return Plain
}

func TestHighlightGo(t *testing.T) {
	lines := []string{
		"package main",
		"",
		"// comment",
		`func main() { s := "hi"; n := 42 }`,
	}
	spans, lang := Highlight("main.go", lines)
	if lang != "Go" {
		t.Fatalf("язык %q", lang)
	}
	if len(spans) != len(lines) {
		t.Fatalf("строк подсветки %d", len(spans))
	}
	checks := []struct {
		line, off int
		want      Class
	}{
		{0, 0, Keyword},  // package
		{2, 3, Comment},  // comment
		{3, 0, Keyword},  // func
		{3, 5, Function}, // main
		{3, 20, String},  // "hi"
		{3, 31, Number},  // 42
	}
	for _, c := range checks {
		if got := classAt(spans[c.line], c.off); got != c.want {
			t.Errorf("строка %d, байт %d (%q): класс %d, want %d", c.line, c.off, lines[c.line][c.off:], got, c.want)
		}
	}
}

// Язык по shebang, если имя файла ничего не говорит (VIEW-01).
func TestHighlightShebang(t *testing.T) {
	_, lang := Highlight("deploy", []string{"#!/usr/bin/env python3", "print('x')"})
	if lang != "Python" {
		t.Errorf("язык по shebang: %q", lang)
	}
	_, lang = Highlight("notes", []string{"just text"})
	if lang != "" {
		t.Errorf("язык обычного текста: %q", lang)
	}
}

// Многострочный токен делится по строкам.
func TestHighlightMultilineToken(t *testing.T) {
	lines := []string{"x = 1", "/* a", "b */", "y = 2"}
	spans, _ := Highlight("a.c", lines)
	if classAt(spans[1], 0) != Comment || classAt(spans[2], 0) != Comment {
		t.Errorf("многострочный комментарий: %v %v", spans[1], spans[2])
	}
	if classAt(spans[3], 4) != Number {
		t.Errorf("после комментария: %v", spans[3])
	}
}

func TestThemes(t *testing.T) {
	for _, th := range []Theme{Dark, Light} {
		for cl := Class(0); cl < numClasses; cl++ {
			if th.Classes[cl] == nil {
				t.Errorf("тема %s: нет цвета класса %d", th.Name, cl)
			}
		}
	}
	if ByName("light").Name != "light" || ByName("other").Name != "dark" {
		t.Error("ByName")
	}
}
