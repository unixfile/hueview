package hueview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// xmlSpans lexes XML as chroma's XML lexer does. Its rules live in
// chroma's lexers/embedded/xml.xml, with dot_all; this follows them state
// by state, quirks included: an attribute without a value is errors, one
// a character each, and a value after = runs to the next space or >,
// < included. It departs on the first DOCTYPE, whose internal subset
// chroma's <![^>]*> cuts at its first >.
func xmlSpans(code string) lex {
	l := newLex(code)
	x := &l
	s := code
	st := xmlRoot
	doctype := false // a <!DOCTYPE has been met
	for i := 0; i < len(s); {
		e := -1
		switch st {
		case xmlRoot:
			if !doctype && strings.HasPrefix(s[i:], "<!DOCTYPE") {
				doctype = true
				e = xmlDoctype(x, s, i)
			}
			if e < 0 {
				e, st = xmlRootStep(x, s, i)
			}
		case xmlComment:
			// [^-]+, --> and -, all comment
			switch {
			case strings.HasPrefix(s[i:], "-->"):
				e, st = i+3, xmlRoot
			case s[i] == '-':
				e = i + 1
			default:
				e = i + strings.IndexByte(s[i:]+"-", '-')
			}
			x.emit(chroma.Comment, i, e)
		case xmlTag:
			if k := spaceEnd(s, i); k > i {
				// \s+
				e = k
				x.emit(chroma.Text, i, e)
			} else if k := wordEnd(s, i, isHTMLName); k > i && spaceEnd(s, k) < len(s) && s[spaceEnd(s, k)] == '=' {
				// [\w.:-]+\s*=
				e, st = spaceEnd(s, k)+1, xmlAttr
				x.emit(chroma.NameAttribute, i, e)
			} else if k := xmlTagEnd(s, i); k > 0 {
				// /?\s*>
				e, st = k, xmlRoot
				x.emit(chroma.NameTag, i, e)
			}
		case xmlAttr:
			if k := spaceEnd(s, i); k > i {
				// \s+
				e = k
				x.emit(chroma.Text, i, e)
				break
			}
			// ".*?", '.*?' and [^\s>]+
			if s[i] == '"' || s[i] == '\'' {
				if k := strings.IndexByte(s[i+1:], s[i]); k >= 0 {
					e = i + 1 + k + 1
				}
			}
			if e < 0 {
				if k := wordEnd(s, i, func(r rune) bool { return r != '>' && !isSpace(r) }); k > i {
					e = k
				}
			}
			if e >= 0 {
				x.emit(chroma.LiteralString, i, e)
				st = xmlTag
			}
		}
		if e < 0 {
			// No rule matches. A newline would take the lexer back to
			// root, but every state but root takes \s.
			_, n := runeAt(s, i)
			x.emit(chroma.Error, i, i+n)
			e = i + n
		}
		i = e
	}
	return l
}

type xmlState uint8

const (
	xmlRoot xmlState = iota
	xmlComment
	xmlTag
	xmlAttr
)

// xmlRootStep matches root's rules at i and returns where the match ends,
// or -1, and the state after it.
func xmlRootStep(x *lex, s string, i int) (int, xmlState) {
	if s[i] != '<' && s[i] != '&' {
		// [^<&]+
		e := i + 1
		for e < len(s) && s[e] != '<' && s[e] != '&' {
			e++
		}
		x.emit(chroma.Text, i, e)
		return e, xmlRoot
	}
	if s[i] == '&' {
		// &\S*?;
		for k := i + 1; k < len(s); {
			r, n := runeAt(s, k)
			if r == ';' {
				x.emit(chroma.NameEntity, i, k+1)
				return k + 1, xmlRoot
			}
			if isSpace(r) {
				break
			}
			k += n
		}
		return -1, xmlRoot
	}
	// <!\[CDATA\[.*?\]\]>
	if strings.HasPrefix(s[i:], "<![CDATA[") {
		if c := strings.Index(s[i+9:], "]]>"); c >= 0 {
			e := i + 9 + c + 3
			x.emit(chroma.CommentPreproc, i, e)
			return e, xmlRoot
		}
	}
	if strings.HasPrefix(s[i:], "<!--") {
		x.emit(chroma.Comment, i, i+4)
		return i + 4, xmlComment
	}
	// <\?.*?\?>
	if strings.HasPrefix(s[i:], "<?") {
		if c := strings.Index(s[i+2:], "?>"); c >= 0 {
			e := i + 2 + c + 2
			x.emit(chroma.CommentPreproc, i, e)
			return e, xmlRoot
		}
	}
	// <![^>]*>
	if strings.HasPrefix(s[i:], "<!") {
		if c := strings.IndexByte(s[i+2:], '>'); c >= 0 {
			e := i + 2 + c + 1
			x.emit(chroma.CommentPreproc, i, e)
			return e, xmlRoot
		}
	}
	// <\s*[\w:.-]+
	k := spaceEnd(s, i+1)
	if e := wordEnd(s, k, isHTMLName); e > k {
		x.emit(chroma.NameTag, i, e)
		return e, xmlTag
	}
	// <\s*/\s*[\w:.-]+\s*>
	if g, ok := htmlClose(s, i, ""); ok {
		x.emit(chroma.NameTag, i, g[6])
		return g[6], xmlRoot
	}
	return -1, xmlRoot
}

// xmlDoctype lexes a DOCTYPE with an internal subset at i, as tree-sitter
// reads it: one declaration from <!DOCTYPE to the > after the subset's ],
// with the subset's comments as comments. It returns where it ends, or -1
// where there is no subset or it does not close, and emits nothing then.
func xmlDoctype(x *lex, s string, i int) int {
	// <!DOCTYPE\s, then quoted strings or [^"'\[<>] up to the [
	r, n := runeAt(s, i+9)
	if n == 0 || !isSpace(r) {
		return -1
	}
	k := xmlQuoted(s, i+9+n, "[<>")
	if k < 0 || k >= len(s) || s[k] != '[' {
		return -1
	}
	k++
	var comments [][2]int
	for k < len(s) {
		switch {
		case strings.HasPrefix(s[k:], "<!--"):
			c := strings.Index(s[k+4:], "-->")
			if c < 0 {
				return -1
			}
			comments = append(comments, [2]int{k, k + 4 + c + 3})
			k += 4 + c + 3
		case strings.HasPrefix(s[k:], "<?"):
			c := strings.Index(s[k+2:], "?>")
			if c < 0 {
				return -1
			}
			k += 2 + c + 2
		case strings.HasPrefix(s[k:], "<!"):
			// a declaration: quoted strings or [^"'>] up to its >
			k = xmlQuoted(s, k+2, ">")
			if k < 0 || k >= len(s) {
				return -1
			}
			k++
		case s[k] == ']':
			e := spaceEnd(s, k+1)
			if e >= len(s) || s[e] != '>' {
				return -1
			}
			at := i
			for _, c := range comments {
				x.emit(chroma.CommentPreproc, at, c[0])
				x.emit(chroma.Comment, c[0], c[1])
				at = c[1]
			}
			x.emit(chroma.CommentPreproc, at, e+1)
			return e + 1
		case s[k] == '<' || s[k] == '>':
			return -1
		default:
			k++
		}
	}
	return -1
}

// xmlQuoted skips quoted strings and other bytes from i and returns the
// first byte of stop outside quotes, len(s) at the end, or -1 for a quote
// that does not close.
func xmlQuoted(s string, i int, stop string) int {
	for i < len(s) {
		switch c := s[i]; {
		case c == '"' || c == '\'':
			e := strings.IndexByte(s[i+1:], c)
			if e < 0 {
				return -1
			}
			i += 1 + e + 1
		case strings.IndexByte(stop, c) >= 0:
			return i
		default:
			i++
		}
	}
	return i
}

// xmlTagEnd matches /?\s*> at i and returns where it ends, or -1.
func xmlTagEnd(s string, i int) int {
	k := i
	if s[k] == '/' {
		k++
	}
	k = spaceEnd(s, k)
	if k < len(s) && s[k] == '>' {
		return k + 1
	}
	return -1
}
