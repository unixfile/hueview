package hueview

import "strings"

// csString ends the string that starts at i, with all the forms C# has, or
// returns i. A string is one token, the code in an interpolated string's
// holes included. One that cannot hold a line break ends with its line where
// it is left open, and takes the newline, as chroma's rule for "..." does;
// closed is then false, and the interpolated strings around it end with it.
func csString(s string, i int) (end int, closed bool) {
	if i > 0 && s[i-1] == '$' && strings.HasPrefix(s[i:], "$$") {
		// The first of these dollars started none either. Counting them
		// from each would take quadratic time.
		return i, false
	}
	k := i
	at := s[k] == '@'
	if at {
		k++
	}
	dollars := 0
	for k < len(s) && s[k] == '$' {
		k++
		dollars++
	}
	if dollars == 1 && !at && k < len(s) && s[k] == '@' {
		at = true
		k++
	}
	quotes := 0
	for k+quotes < len(s) && s[k+quotes] == '"' {
		quotes++
	}
	switch {
	case quotes == 0 || at && dollars > 1:
		return i, false
	case at && dollars == 1:
		return csText(s, k+1, csKind{verbatim: true, lines: true, dollars: 1})
	case at:
		if e := csVerbatim(s, k+1); e >= 0 {
			return csUTF8(s, e), true
		}
		return i, false
	case quotes >= 3:
		// A raw string goes over lines if its quotes end theirs.
		k += quotes
		e := k
		for e < len(s) && s[e] != '\n' && isSpaceAt(s, e) {
			_, n := runeAt(s, e)
			e += n
		}
		end, closed = csText(s, k, csKind{lines: e < len(s) && s[e] == '\n', dollars: dollars, quotes: quotes})
		if closed && dollars == 0 {
			end = csUTF8(s, end)
		}
		return end, closed
	case dollars == 1:
		return csText(s, k+1, csKind{dollars: 1})
	case dollars > 1:
		return i, false
	}
	end, closed = csQuoted(s, i)
	if closed {
		end = csUTF8(s, end)
	}
	return end, closed
}

func isSpaceAt(s string, i int) bool {
	r, _ := runeAt(s, i)
	return isSpace(r)
}

// csUTF8 matches ([uU]8)? at i, the suffix of a UTF-8 string.
func csUTF8(s string, i int) int {
	if i+1 < len(s) && (s[i] == 'u' || s[i] == 'U') && s[i+1] == '8' {
		return i + 2
	}
	return i
}

// csQuoted ends the text that opens with the quote at i, at the next such
// quote no backslash escapes, or open, past its line's newline.
func csQuoted(s string, i int) (end int, closed bool) {
	end, closed = lineString(s, i, false)
	if !closed && end < len(s) {
		end++
	}
	return end, closed
}

// csKind is the form of a string past its opening quotes: whether it is
// verbatim, whether it may go over lines, how many dollars it has, and how
// many quotes if it is raw.
type csKind struct {
	verbatim, lines bool
	dollars, quotes int
}

// csText ends the interpolated or raw string whose text starts at k.
func csText(s string, k int, kind csKind) (end int, closed bool) {
	run := func(c byte) int {
		n := 0
		for k+n < len(s) && s[k+n] == c {
			n++
		}
		return n
	}
	for k < len(s) {
		switch c := s[k]; {
		case c == '"' && kind.quotes > 0:
			n := run('"')
			k += n
			if n >= kind.quotes {
				return k, true
			}
		case c == '"':
			k++
			if !kind.verbatim || k >= len(s) || s[k] != '"' {
				return k, true
			}
			k++
		case c == '\n' && !kind.lines:
			return k + 1, false
		case c == '\\' && kind.escapes() && k+1 < len(s) && s[k+1] != '\n':
			k += 2
		case c == '{' && kind.dollars > 0:
			n := run('{')
			k += n
			// A raw string's hole has a brace for each dollar; in others
			// two braces are one of the text.
			if kind.quotes > 0 && n < kind.dollars || kind.quotes == 0 && n%2 == 0 {
				continue
			}
			var ok bool
			if k, ok = csHole(s, k, kind); !ok {
				return k, false
			}
		default:
			k++
		}
	}
	return k, false
}

func (k csKind) escapes() bool { return !k.verbatim && k.quotes == 0 }

// csHole ends the hole whose code starts at k, in a string of kind: after
// its }, or before what ends the string in the hole's format. ok is false
// where a string in the hole is left open, and end is then its end.
func csHole(s string, k int, kind csKind) (end int, ok bool) {
	depth := 0
	for k < len(s) {
		switch s[k] {
		case '(', '[', '{':
			depth++
		case ')', ']':
			depth = max(depth-1, 0)
		case '}':
			if depth == 0 {
				return k + 1, true
			}
			depth--
		case ':':
			if depth == 0 {
				return csFormat(s, k+1, kind), true
			}
		case '"', '$', '@', '\'':
			e, closed := k, false
			if s[k] == '\'' {
				e, closed = csQuoted(s, k)
			} else {
				e, closed = csString(s, k)
			}
			if e > k {
				if !closed {
					return e, false
				}
				k = e
				continue
			}
		case '/':
			if strings.HasPrefix(s[k:], "//") {
				k = lineEnd(s, k)
				continue
			}
			if strings.HasPrefix(s[k:], "/*") {
				e := strings.Index(s[k+2:], "*/")
				if e < 0 {
					return len(s), false
				}
				k += e + 4
				continue
			}
		}
		k++
	}
	return k, false
}

// csFormat ends a hole's format, eg D2 in {day:D2}, that starts at k: after
// its }, or before a quote or newline that the string's text has to judge.
func csFormat(s string, k int, kind csKind) int {
	for k < len(s) {
		switch c := s[k]; {
		case c == '}':
			return k + 1
		case c == '"':
			if !kind.verbatim || k+1 >= len(s) || s[k+1] != '"' {
				return k
			}
			k++
		case c == '\n' && !kind.lines:
			return k
		case c == '\\' && kind.escapes() && k+1 < len(s) && s[k+1] != '\n':
			k++
		}
		k++
	}
	return k
}

// csVerbatim matches (""|[^"])*" at i, the body and close of a verbatim
// string, or returns -1. With no lone closing quote, the engine closes
// the string at the first quote of the last "" pair.
func csVerbatim(s string, i int) int {
	pair := func(p int) int {
		if strings.HasPrefix(s[p:], `""`) {
			return p + 2
		}
		return -1
	}
	other := func(p int) int {
		if s[p] == '"' {
			return -1
		}
		_, n := runeAt(s, p)
		return p + n
	}
	close := func(p int) int {
		if s[p] == '"' {
			return p + 1
		}
		return -1
	}
	return starLoop(s, i, pair, other, close)
}
