package hueview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// tomlTokens lexes TOML as chroma's TOML lexer does. Its rules live in
// chroma's lexers/embedded/toml.xml, one state of them; this follows them
// in order, quirks included: a date needs a time and a zone, and a date
// without them is three integers, the last two signed. It departs on
// strings: one left open ends at its line, and a multi-line string runs
// to its closing quotes.
func tomlSpans(code string) lex {
	l := newLex(code)
	t := &l
	s := code
	for i := 0; i < len(s); {
		tt, e := tomlStep(s, i)
		if e < 0 {
			_, n := runeAt(s, i)
			tt, e = chroma.Error, i+n
		}
		t.emit(tt, i, e)
		i = e
	}
	return *t
}

func tomlStep(s string, i int) (chroma.TokenType, int) {
	if e := spaceEnd(s, i); e > i {
		return chroma.Text, e
	}
	ch := s[i]
	if ch == '#' {
		return chroma.Comment, lineEnd(s, i)
	}
	for _, w := range []string{"false", "true"} {
		if strings.HasPrefix(s[i:], w) && !wordAt(s, i+len(w)) {
			return chroma.KeywordConstant, i + len(w)
		}
	}
	if e := tomlDate(s, i); e >= 0 {
		return chroma.LiteralDate, e
	}
	k := i
	if ch == '+' || ch == '-' {
		k++
	}
	if k < len(s) && isDigit(s[k]) {
		// [0-9](_?\d)*
		e := k + 1
		for {
			p := e
			if p < len(s) && s[p] == '_' {
				p++
			}
			if r, n := runeAt(s, p); n > 0 && isUniDigit(r) {
				e = p + n
				continue
			}
			break
		}
		if e < len(s) && s[e] == '.' {
			if f := digitsEnd(s, e+1); f > e+1 {
				return chroma.LiteralNumberFloat, f
			}
		}
		return chroma.LiteralNumberInteger, e
	}
	if ch == '"' || ch == '\'' {
		t := chroma.LiteralStringDouble
		if ch == '\'' {
			t = chroma.LiteralStringSingle
		}
		if strings.HasPrefix(s[i:], strings.Repeat(s[i:i+1], 3)) {
			return t, tomlMultiline(s, i)
		}
		// A departure: a string left open ends at its line, where chroma
		// runs on to the next quote. A literal string has no escapes, so
		// one whose closing quote reads as escaped, eg 'C:\', ends at the
		// line's last quote, where chroma's rule backtracks to.
		e, closed := lineString(s, i, false)
		if !closed && ch == '\'' {
			if k := strings.LastIndexByte(s[i+1:e], '\''); k >= 0 {
				e = i + 1 + k + 1
			}
		}
		return t, e
	}
	if strings.IndexByte(".,=[]{}", ch) >= 0 {
		return chroma.Punctuation, i + 1
	}
	if e := runOf(s, i, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"); e > i {
		return chroma.NameOther, e
	}
	return chroma.None, -1
}

// tomlMultiline ends the multi-line string whose three quotes are at i:
// at the next three quotes and up to two more, which belong to the
// string, or at the end of the source. A basic string's backslash escapes
// the next byte. A departure: chroma has no rule for these strings, and
// reads them as an empty string and one that runs on to the next quote.
func tomlMultiline(s string, i int) int {
	q := s[i]
	for k := i + 3; k < len(s); k++ {
		if q == '"' && s[k] == '\\' {
			k++
			continue
		}
		if strings.HasPrefix(s[k:], s[i:i+3]) {
			e := k + 3
			for n := 0; n < 2 && e < len(s) && s[e] == q; n++ {
				e++
			}
			return e
		}
	}
	return len(s)
}

// tomlDate matches \d\d\d\d-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d\+)?
// (Z|[+-]\d{2}:\d{2}) at i, or returns -1.
func tomlDate(s string, i int) int {
	k := i
	digits := func(n int) bool {
		for ; n > 0; n-- {
			r, w := runeAt(s, k)
			if w == 0 || !isUniDigit(r) {
				return false
			}
			k += w
		}
		return true
	}
	lit := func(c byte) bool {
		if k < len(s) && s[k] == c {
			k++
			return true
		}
		return false
	}
	if !(digits(4) && lit('-') && digits(2) && lit('-') && digits(2) && lit('T') && digits(2) && lit(':') &&
		digits(2) && lit(':') && digits(2)) {
		return -1
	}
	save := k
	if !(lit('.') && digits(1) && lit('+')) {
		k = save
	}
	if lit('Z') {
		return k
	}
	if k < len(s) && (s[k] == '+' || s[k] == '-') {
		k++
		if digits(2) && lit(':') && digits(2) {
			return k
		}
	}
	return -1
}
