// Пакет highlight — обёртка над chroma и темы rv (VIEW-01, UI-05).
//
// Язык определяется по имени файла, затем по содержимому (shebang). Токены
// chroma сводятся к нескольким классам, а цвета классов задаёт тема rv, а не
// стиль chroma.
package highlight

import (
	"path/filepath"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Class — класс токена для раскраски.
type Class uint8

const (
	Plain Class = iota
	Keyword
	Type
	String
	Number
	Constant
	Comment
	Preproc
	Function
	Builtin
	Tag
	Attribute
	Operator
	Punctuation
	Inserted
	Deleted
	Heading
	numClasses
)

// Span — участок строки одного класса; границы — байты в строке.
type Span struct {
	Start, End int
	Class      Class
}

// analyseLimit — сколько байт начала файла смотреть при определении языка по содержимому.
const analyseLimit = 4 << 10

// Lexer подбирает лексер по имени файла, затем по содержимому. nil — язык не определён.
func Lexer(path, text string) chroma.Lexer {
	if l := lexers.Match(filepath.Base(path)); l != nil {
		return l
	}
	head := text
	if len(head) > analyseLimit {
		head = head[:analyseLimit]
	}
	if strings.HasPrefix(head, "#!") {
		if l := shebangLexer(head); l != nil {
			return l
		}
		if l := lexers.Analyse(head); l != nil {
			return l
		}
	}
	return nil
}

// shebangLexer берёт интерпретатор из первой строки: "#!/usr/bin/env python3" → python.
func shebangLexer(head string) chroma.Lexer {
	line, _, _ := strings.Cut(head[2:], "\n")
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return nil
	}
	prog := filepath.Base(fields[0])
	if prog == "env" {
		prog = ""
		for _, f := range fields[1:] {
			if !strings.HasPrefix(f, "-") {
				prog = filepath.Base(f)
				break
			}
		}
	}
	prog = strings.TrimRight(prog, "0123456789.")
	aliases := map[string]string{"sh": "bash", "dash": "bash", "ksh": "bash", "zsh": "zsh", "node": "javascript", "nodejs": "javascript", "deno": "typescript", "tclsh": "tcl", "wish": "tcl"}
	if a, ok := aliases[prog]; ok {
		prog = a
	}
	if prog == "" {
		return nil
	}
	return lexers.Get(prog)
}

// Language — название языка для показа или пусто.
func Language(l chroma.Lexer) string {
	if l == nil {
		return ""
	}
	return l.Config().Name
}

// Highlight раскрашивает строки документа. Возвращает по срезу Span на
// строку; nil — язык не определён.
func Highlight(path string, lines []string) ([][]Span, string) {
	text := strings.Join(lines, "\n") + "\n"
	lexer := Lexer(path, text)
	if lexer == nil {
		return nil, ""
	}
	it, err := chroma.Coalesce(lexer).Tokenise(nil, text)
	if err != nil {
		return nil, Language(lexer)
	}
	spans := make([][]Span, len(lines))
	line, off := 0, 0
	add := func(start, end int, c Class) {
		if line >= len(spans) || start >= end || c == Plain {
			return
		}
		s := spans[line]
		if n := len(s); n > 0 && s[n-1].Class == c && s[n-1].End == start {
			s[n-1].End = end
			return
		}
		spans[line] = append(s, Span{Start: start, End: end, Class: c})
	}
	for tok := it(); tok != chroma.EOF; tok = it() {
		c := classify(tok.Type)
		v := tok.Value
		for {
			i := strings.IndexByte(v, '\n')
			if i < 0 {
				add(off, off+len(v), c)
				off += len(v)
				break
			}
			add(off, off+i, c)
			line, off = line+1, 0
			v = v[i+1:]
		}
	}
	return spans, Language(lexer)
}

func classify(t chroma.TokenType) Class {
	switch {
	case t == chroma.CommentPreproc || t == chroma.CommentPreprocFile:
		return Preproc
	case t.InCategory(chroma.Comment):
		return Comment
	case t == chroma.KeywordType:
		return Type
	case t == chroma.KeywordConstant:
		return Constant
	case t.InCategory(chroma.Keyword):
		return Keyword
	case t.InSubCategory(chroma.LiteralString):
		return String
	case t.InSubCategory(chroma.LiteralNumber):
		return Number
	case t.InCategory(chroma.Literal):
		return Constant
	case t == chroma.NameFunction || t == chroma.NameFunctionMagic:
		return Function
	case t == chroma.NameClass || t == chroma.NameNamespace:
		return Type
	case t == chroma.NameBuiltin || t == chroma.NameBuiltinPseudo:
		return Builtin
	case t == chroma.NameConstant:
		return Constant
	case t == chroma.NameTag:
		return Tag
	case t == chroma.NameAttribute:
		return Attribute
	case t == chroma.NameDecorator:
		return Preproc
	case t.InCategory(chroma.Operator):
		return Operator
	case t == chroma.Punctuation:
		return Punctuation
	case t == chroma.GenericInserted:
		return Inserted
	case t == chroma.GenericDeleted:
		return Deleted
	case t == chroma.GenericHeading || t == chroma.GenericSubheading:
		return Heading
	}
	return Plain
}
