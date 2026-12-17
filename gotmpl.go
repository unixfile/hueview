package hueview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// goRaw lexes a raw string of Go's, from its first backquote to its last.
// Chroma reads the text between them as a Go template; its rules live in
// chroma's lexers/embedded/go_template.xml, quirks included: a ( left open
// in an action takes the rest of the string, }} too, and a number is one
// only after a -.
func goRaw(x *lex, from, to int) {
	x.emit(chroma.LiteralString, from, from+1)
	s := x.src[:to-1]
	// openComment is set once a {{/* has no end; no later one has.
	openComment := false
	for i := from + 1; i < len(s); {
		k := strings.Index(s[i:], "{{")
		if k < 0 {
			x.emit(chroma.LiteralString, i, len(s))
			break
		}
		x.emit(chroma.LiteralString, i, i+k)
		i += k
		// {{(- )?/\*(.|\n)*?\*/( -)?}}
		e := i + 2
		if strings.HasPrefix(s[e:], "- ") {
			e += 2
		}
		if !openComment && strings.HasPrefix(s[e:], "/*") {
			if e := goTemplateCommentEnd(s, e+2); e > 0 {
				x.emit(chroma.CommentMultiline, i, e)
				i = e
				continue
			}
			openComment = true
		}
		e = i + 2
		if e < len(s) && s[e] == '-' {
			e++
		}
		x.emit(chroma.CommentPreproc, i, e)
		i = goAction(x, s, e)
	}
	x.emit(chroma.LiteralString, to-1, to)
}

// goTemplateCommentEnd returns the end of the first */}} or */ -}} from i,
// or -1.
func goTemplateCommentEnd(s string, i int) int {
	for {
		k := strings.Index(s[i:], "*/")
		if k < 0 {
			return -1
		}
		i += k + 2
		for _, close := range []string{"}}", " -}}"} {
			if strings.HasPrefix(s[i:], close) {
				return i + len(close)
			}
		}
	}
}

var goTemplateKeywords = setOf("range", "if", "else", "while", "with", "template", "end", "true", "false", "nil",
	"and", "call", "html", "index", "js", "len", "not", "or", "print", "printf", "println", "urlquery", "eq", "ne",
	"lt", "le", "gt", "ge", "block", "break", "continue", "define", "slice")

// goAction lexes a template action from i, after its {{, and returns where
// it ends: after its }} or at the end of s.
func goAction(x *lex, s string, i int) int {
	// Chroma's [^\W\d]\w* means to leave out a digit at the start, but
	// its regular expressions take one, so a name is any word.
	name := func(i int) int { return isWordEnd(s, i) }
	depth := 0
	for i < len(s) {
		c := s[i]
		t, e := chroma.Error, i
		switch {
		case depth == 0 && strings.HasPrefix(s[i:], "}}"):
			x.emit(chroma.CommentPreproc, i, i+2)
			return i + 2
		case depth == 0 && strings.HasPrefix(s[i:], "-}}"):
			x.emit(chroma.CommentPreproc, i, i+3)
			return i + 3
		case c == '(':
			t, e = chroma.Operator, i+1
			depth++
		case c == ')' && depth > 0:
			t, e = chroma.Operator, i+1
			depth--
		case c == '|' || c == '=' || c == ',':
			t, e = chroma.Operator, i+1
		case strings.HasPrefix(s[i:], ":="):
			t, e = chroma.Operator, i+2
		case c == '.':
			t, e = chroma.NameAttribute, name(i+1)
		case c == '$':
			// $x is a name; $ and the .x after it are attributes.
			t, e = chroma.NameOther, name(i+1)
			if e == i+1 {
				t = chroma.NameAttribute
			}
		case c == '"':
			t, e = chroma.LiteralString, jsString(s, i)
		case c == '\'':
			t, e = chroma.LiteralStringChar, goTemplateChar(s, i)
		case c == '-':
			e, t = goTemplateNumber(s, i)
		default:
			if e = spaceEnd(s, i); e > i {
				t = chroma.TextWhitespace
			} else if e = name(i); e > i {
				t = chroma.NameOther
				if goTemplateKeywords.has(s[i:e]) {
					t = chroma.Keyword
				}
			}
		}
		if e == i {
			_, n := runeAt(s, i)
			t, e = chroma.Error, i+n
		}
		x.emit(t, i, e)
		i = e
	}
	return i
}

// goTemplateNumber follows the template's number rules in their order for a
// number after the - at i. It returns i where none matches.
func goTemplateNumber(s string, i int) (int, chroma.TokenType) {
	at := func(i int, set string) bool { return i < len(s) && strings.IndexByte(set, s[i]) >= 0 }
	// exponent ends [eE][-+]\d+ at i, its sign optional or not, or gives i.
	exponent := func(i int, signed bool) int {
		if !at(i, "eE") {
			return i
		}
		k := i + 1
		if at(k, "+-") {
			k++
		} else if signed {
			return i
		}
		if e := wordEnd(s, k, isUniDigit); e > k {
			return e
		}
		return i
	}
	j := i + 1
	d := wordEnd(s, j, isUniDigit)
	if d == j {
		// -?\.\d+([eE][+\-]?\d+)?
		if at(j, ".") {
			if f := wordEnd(s, j+1, isUniDigit); f > j+1 {
				return exponent(f, false), chroma.LiteralNumberFloat
			}
		}
		return i, chroma.Error
	}
	if at(d, ".") {
		f := wordEnd(s, d+1, isUniDigit)
		if e := exponent(f, true); at(e, "i") {
			return e + 1, chroma.LiteralNumber
		}
		if f > d+1 {
			f = exponent(f, false)
		}
		return f, chroma.LiteralNumberFloat
	}
	if e := exponent(d, true); at(e, "i") {
		return e + 1, chroma.LiteralNumber
	}
	if e := exponent(d, false); e > d {
		return e, chroma.LiteralNumberFloat
	}
	run := func(k int, set string) int {
		for at(k, set) {
			k++
		}
		return k
	}
	switch {
	case s[j] == '0':
		if e := run(j+1, "01234567"); e > j+1 {
			return e, chroma.LiteralNumberOct
		}
		if at(j+1, "xX") {
			if e := run(j+2, "0123456789abcdefABCDEF"); e > j+2 {
				return e, chroma.LiteralNumberHex
			}
		}
		if at(j+1, "b") {
			if e := run(j+2, "01_"); e > j+2 {
				return e, chroma.LiteralNumberBin
			}
		}
		return j + 1, chroma.LiteralNumberInteger
	case isDigit(s[j]):
		return run(j+1, "0123456789"), chroma.LiteralNumberInteger
	}
	return i, chroma.Error
}

// goTemplateChar returns the end of a character at i, or i.
func goTemplateChar(s string, i int) int {
	k := i + 1
	if k == len(s) {
		return i
	}
	if s[k] != '\\' {
		_, n := runeAt(s, k)
		k += n
	} else {
		k++
		if k == len(s) {
			return i
		}
		digits, least, most := "0123456789abcdefABCDEF", 0, 0
		switch c := s[k]; {
		case c == 'x':
			least, most = 2, 2
		case c == 'u':
			least, most = 4, 4
		case c == 'U':
			least, most = 8, 8
		case c >= '0' && c <= '7':
			digits, most = "01234567", 2
		case strings.IndexByte(`'"\abfnrtv`, c) < 0:
			return i
		}
		k++
		n := 0
		for n < most && k < len(s) && strings.IndexByte(digits, s[k]) >= 0 {
			k++
			n++
		}
		if n < least {
			return i
		}
	}
	if k < len(s) && s[k] == '\'' {
		return k + 1
	}
	return i
}
