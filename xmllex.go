package hueview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// xmlSpans lexes XML as chroma's XML lexer does. Its rules live in
// chroma's lexers/embedded/xml.xml, with dot_all; this follows them state
// by state, quirks included: an attribute without a value is errors, one
// a character each, and a value after = runs to the next space or >,
// < included.
func xmlSpans(code string) lex {
	l := newLex(code)
	x := &l
	s := code
	st := xmlRoot
	for i := 0; i < len(s); {
		e := -1
		switch st {
		case xmlRoot:
			e, st = xmlRootStep(x, s, i)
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
