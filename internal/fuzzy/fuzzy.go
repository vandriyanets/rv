// Package fuzzy is fuzzy matching: pattern characters in order, case
// insensitive. Bonuses for segment starts (after / - _ . or space), case
// changes and consecutive matches (BR-01, later SRCH-01).
package fuzzy

import (
	"sort"
	"unicode"
	"unicode/utf8"
)

// Match is a match against Items[Index].
type Match struct {
	Index     int
	Score     int
	Positions []int // byte positions of the matched characters
}

// Find returns matches, best first; equal scores keep the original order.
// An empty pattern matches everything.
func Find(pattern string, items []string) []Match {
	pat := []rune(lower(pattern))
	out := make([]Match, 0, len(items))
	for i, s := range items {
		if len(pat) == 0 {
			out = append(out, Match{Index: i})
			continue
		}
		if score, pos, ok := match(pat, s); ok {
			out = append(out, Match{Index: i, Score: score, Positions: pos})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Score > out[b].Score })
	return out
}

func lower(s string) string {
	r := []rune(s)
	for i := range r {
		r[i] = unicode.ToLower(r[i])
	}
	return string(r)
}

// match tries to start at every occurrence of the first character and keeps the best.
func match(pat []rune, s string) (int, []int, bool) {
	best, bestPos, found := -1, []int(nil), false
	for start := 0; start < len(s); {
		r, size := utf8.DecodeRuneInString(s[start:])
		if unicode.ToLower(r) == pat[0] {
			if score, pos, ok := matchFrom(pat, s, start); ok && score > best {
				best, bestPos, found = score, pos, true
			}
		}
		start += size
	}
	return best, bestPos, found
}

func matchFrom(pat []rune, s string, start int) (int, []int, bool) {
	pos := make([]int, 0, len(pat))
	score, pi, prev := 0, 0, -2
	var prevRune rune
	if start > 0 {
		prevRune, _ = utf8.DecodeLastRuneInString(s[:start])
	}
	for i := start; i < len(s) && pi < len(pat); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.ToLower(r) == pat[pi] {
			score++
			switch {
			case i == 0 || isSep(prevRune):
				score += 8
			case unicode.IsUpper(r) && unicode.IsLower(prevRune):
				score += 6
			}
			if prev == i-utf8.RuneLen(prevRune) && pi > 0 {
				score += 5
			}
			pos = append(pos, i)
			prev = i
			pi++
		}
		prevRune = r
		i += size
	}
	if pi < len(pat) {
		return 0, nil, false
	}
	// Shorter strings rank higher when everything else is equal.
	score -= utf8.RuneCountInString(s) / 16
	return score, pos, true
}

func isSep(r rune) bool {
	switch r {
	case '/', '-', '_', '.', ' ', '\\':
		return true
	}
	return false
}
