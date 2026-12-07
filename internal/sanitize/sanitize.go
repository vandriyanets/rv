// Пакет sanitize очищает текст из файлов и git перед выводом на экран (SEC-01).
//
// Заменяются на «�»: управляющие символы C0 (U+0000–001F, в том числе ESC,
// кроме табуляции), DEL (U+007F), C1 (U+0080–009F), символы управления
// направлением текста (U+202A–202E, U+2066–2069) и неверные байты UTF-8.
// Файл с escape-последовательностями не может управлять терминалом, а код с
// невидимой сменой направления показывается так, как его видит компилятор.
package sanitize

import (
	"strings"
	"unicode/utf8"
)

// Replacement — символ, которым заменяется всё опасное и неверное.
const Replacement = '�'

// bad сообщает, нужно ли заменить руну.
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

// clean сообщает, что строку можно вернуть без копирования.
func clean(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 && c != '\t' || c == 0x7f {
			return false
		}
		if c >= 0x80 {
			// Медленный путь для не-ASCII.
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

// String возвращает s, в которой опасные символы и неверный UTF-8 заменены на «�».
// Табуляция сохраняется: её раскрывает просмотрщик.
func String(s string) string {
	if clean(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		// Настоящий U+FFFD в тексте имеет size 3 и проходит как есть.
		if r == utf8.RuneError && size == 1 || bad(r) {
			b.WriteRune(Replacement)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// OneLine — String для однострочных полей (имена файлов, веток, темы коммитов):
// табуляция тоже заменяется пробелом, чтобы не ломать колонки.
func OneLine(s string) string {
	return strings.ReplaceAll(String(s), "\t", " ")
}
