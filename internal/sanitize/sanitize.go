// Package sanitize cleans text from files and git before it reaches the screen (SEC-01).
//
// Replaced with "�": C0 control characters (U+0000–001F, ESC included,
// tab excluded), DEL (U+007F), C1 (U+0080–009F), text direction controls
// (U+202A–202E, U+2066–2069) and invalid UTF-8 bytes.
// A file with escape sequences cannot control the terminal, and code with an
// invisible direction change is shown the way the compiler sees it.
package sanitize

import (
	"strings"
	"unicode/utf8"
)

// Replacement is the character that replaces everything unsafe or invalid.
const Replacement = '�'

// bad reports whether the rune must be replaced.
func bad(r rune) bool {
	switch {
	case r == '\t':
		return false
	case r < 0x20, r == 0x7f:
		return true
	case r >= 0x80 && r <= 0x9f:
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}

// clean reports that the string can be returned without copying.
func clean(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 && c != '\t' || c == 0x7f {
			return false
		}
		if c >= 0x80 {
			// Slow path for non-ASCII.
			for _, r := range s[i:] {
				if r == utf8.RuneError || bad(r) {
					return false
				}
			}
			return true
		}
	}
	return true
}

// String returns s with unsafe characters and invalid UTF-8 replaced by "�".
// Tabs are kept: the viewer expands them.
func String(s string) string {
	if clean(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		// A real U+FFFD in the text has size 3 and passes as is.
		if r == utf8.RuneError && size == 1 || bad(r) {
			b.WriteRune(Replacement)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// OneLine is String for single-line fields (file names, branches, commit subjects):
// tabs are replaced with spaces too, so columns stay aligned.
func OneLine(s string) string {
	return strings.ReplaceAll(String(s), "\t", " ")
}
