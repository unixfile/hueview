package hueview

import (
	"strings"
	"sync"
	"sync/atomic"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

func init() { ownLexers[lexers.Get("markdown")] = mdSpans }

// mdSpans lexes Markdown as chroma's Markdown lexer does. Its rules live
// in chroma's lexers/markdown.go: a front matter block goes to the YAML
// lexer, a fenced block with a language to that language's lexer, and
// the rest follows the two states root and inline, quirks included, but
// for a fence with any info string after its backticks, which chroma
// misses. Each
// rule after root's line rules is tried at every byte, so \s* in a list
// rule takes blank lines before the item, and an emphasis may start at
// the newline that ends the line before.
func mdSpans(code string) lex {
	l := newLex(code)
	m := mdLex{&l, code, new(len(code) + 1)}
	i := 0
	if n := mdFrontMatter(code); n > 0 {
		m.nest(yamlSpans, 0, n)
		i = n
	}
	for i < len(code) {
		if e := m.rootStep(i); e > i {
			i = e
			continue
		}
		i = m.inlineStep(i, len(code))
	}
	return l
}

type mdLex struct {
	*lex
	s string
	// noClose is where a fence's closing line was last looked for and not
	// found: none follows any later line either.
	noClose *int
}

// mdFrontMatter is the length of the front matter at the start of s, a
// line --- to the next line ---, both included, or 0 where there is none.
func mdFrontMatter(s string) int {
	if !strings.HasPrefix(s, "---\n") {
		return 0
	}
	for i := 4; i < len(s); {
		e := strings.IndexByte(s[i:], '\n')
		if e < 0 {
			return 0
		}
		if s[i:i+e] == "---" {
			return i + e + 1
		}
		i += e + 1
	}
	return 0
}

// nest emits the spans spans gives for s[from:to].
func (m mdLex) nest(spans func(string) lex, from, to int) {
	for _, sp := range spans(m.s[from:to]).spans {
		m.emit(sp.Type, from+sp.Start, from+sp.End)
	}
}

// rootStep tries root's own rules at i and returns where the match ends,
// or -1.
func (m mdLex) rootStep(i int) int {
	s := m.s
	if e := m.comment(i, len(s)); e > 0 {
		return e
	}
	if i > 0 && s[i-1] != '\n' {
		return -1
	}
	// ^(#[^#].+\n) and ^(#{2,6}.+\n)
	if s[i] == '#' {
		if r, n := runeAt(s, i+1); n > 0 && r != '#' {
			j := i + 1 + n
			if r == '\n' {
				j = i + 2
			}
			if e := lineEnd(s, j); e > j && e < len(s) {
				m.emit(chroma.GenericHeading, i, e+1)
				return e + 1
			}
		} else if r == '#' {
			if e := lineEnd(s, i); e-i >= 3 && e < len(s) {
				m.emit(chroma.GenericSubheading, i, e+1)
				return e + 1
			}
		}
	}
	w := spaceEnd(s, i)
	if w < len(s) && (s[w] == '*' || s[w] == '-') {
		// ^(\s*)([*-] )(\[[ xX]\])( .+\n)
		if strings.HasPrefix(s[w+1:], " [") && w+5 < len(s) && strings.IndexByte(" xX", s[w+3]) >= 0 &&
			s[w+4] == ']' && s[w+5] == ' ' {
			if e := lineEnd(s, w+6); e > w+6 && e < len(s) {
				m.emit(chroma.Text, i, w)
				m.emit(chroma.Keyword, w, w+5)
				m.inline(w+5, e+1)
				return e + 1
			}
		}
		// ^(\s*)([*-])(\s)(.+\n)
		if r, n := runeAt(s, w+1); n > 0 && isSpace(r) {
			j := w + 1 + n
			if e := lineEnd(s, j); e > j && e < len(s) {
				m.emit(chroma.Text, i, w)
				m.emit(chroma.Keyword, w, w+1)
				m.emit(chroma.Text, w+1, j)
				m.inline(j, e+1)
				return e + 1
			}
		}
	}
	// ^(\s*)([0-9]+\.)( .+\n)
	if d := digitEnd(s, w); d > w && strings.HasPrefix(s[d:], ". ") {
		if e := lineEnd(s, d+2); e > d+2 && e < len(s) {
			m.emit(chroma.Text, i, w)
			m.emit(chroma.Keyword, w, d+1)
			m.inline(d+1, e+1)
			return e + 1
		}
	}
	// ^(\s*>\s)(.+\n)
	if w < len(s) && s[w] == '>' {
		if r, n := runeAt(s, w+1); n > 0 && isSpace(r) {
			j := w + 1 + n
			if e := lineEnd(s, j); e > j && e < len(s) {
				m.emit(chroma.Keyword, i, j)
				m.emit(chroma.GenericEmph, j, e+1)
				return e + 1
			}
		}
	}
	if !strings.HasPrefix(s[i:], "```") {
		return -1
	}
	// A departure: ^(```[ \t]*+)([\w#+.-]*+)([^`\n]*+\n)([\w\W]*?)(^```$),
	// the code in the lexer the second group names, chroma's rule since
	// its commit 3d8d5b7. v2.27.0 takes a fence only with nothing or one
	// \w+ word after its backticks.
	b := i + 3
	for b < len(s) && (s[b] == ' ' || s[b] == '\t') {
		b++
	}
	n := wordEnd(s, b, isFenceNameRune)
	e := n
	for e < len(s) && s[e] != '`' && s[e] != '\n' {
		e++
	}
	if e >= len(s) || s[e] != '\n' {
		return -1
	}
	c := m.fenceClose(e + 1)
	if c < 0 {
		return -1
	}
	m.emit(chroma.String, i, e+1)
	m.code(mdLexer(s[b:n]), e+1, c)
	m.emit(chroma.String, c, c+3)
	return c + 3
}

// isFenceNameRune is [\w#+.-], a rune of the lexer's name after a fence's
// backticks.
func isFenceNameRune(r rune) bool { return isWord(r) || r == '#' || r == '+' || r == '.' || r == '-' }

// mdLexers caches lexers.Get by a fenced block's language name. A name
// that is not a lexer's name or alias, eg mjs, sends chroma through
// every lexer's file name patterns, which takes 5 ms.
var mdLexers sync.Map

// mdLexers holds at most this many names, as a document can name any.
const mdLexersMax = 1024

var mdLexersLen atomic.Int32

// mdLexer is chroma's lexer for a fenced block's language name, or nil.
func mdLexer(name string) chroma.Lexer {
	if name == "" {
		return nil
	}
	if v, ok := mdLexers.Load(name); ok {
		l, _ := v.(chroma.Lexer) // nil for a name chroma has no lexer for
		return l
	}
	l := lexers.Get(name)
	if mdLexersLen.Load() < mdLexersMax {
		if _, loaded := mdLexers.LoadOrStore(name, l); !loaded {
			mdLexersLen.Add(1)
		}
	}
	return l
}

// fenceClose is mdFenceClose, which it skips from a line where it found
// none before, so a document of unclosed fences lexes in linear time.
func (m mdLex) fenceClose(i int) int {
	if i >= *m.noClose {
		return -1
	}
	c := mdFenceClose(m.s, i)
	if c < 0 {
		*m.noClose = i
	}
	return c
}

// mdFenceClose is the start of the first line from i that is ```, or -1.
func mdFenceClose(s string, i int) int {
	for i < len(s) {
		if strings.HasPrefix(s[i:], "```") && (i+3 == len(s) || s[i+3] == '\n') {
			return i
		}
		e := strings.IndexByte(s[i:], '\n')
		if e < 0 {
			break
		}
		i += e + 1
	}
	return -1
}

// code emits a fenced block's code, s[from:to], as lexer l lexes it, or
// as text where chroma has no lexer by the block's name.
func (m mdLex) code(l chroma.Lexer, from, to int) {
	if l == nil {
		m.emit(chroma.Text, from, to)
		return
	}
	if own := ownLexers[l]; own != nil {
		m.nest(own, from, to)
		return
	}
	code := m.s[from:to]
	it, err := unstuck{l}.Tokenise(nil, code)
	if err != nil {
		m.emit(chroma.Text, from, to)
		return
	}
	var spans []Span
	k := from
	for _, tok := range it.Tokens() {
		// chroma's Ruby lexer emits some text twice, the second time as
		// None; the source holds it once.
		if tok.Type == chroma.None {
			continue
		}
		if !strings.HasPrefix(m.s[k:to], tok.Value) {
			// A lexer that changed the text, eg a byte that is not UTF-8,
			// gets its code as text.
			m.emit(chroma.Text, from, to)
			return
		}
		spans = append(spans, Span{tok.Type, k, k + len(tok.Value)})
		k += len(tok.Value)
	}
	for _, sp := range spans {
		m.emit(sp.Type, sp.Start, sp.End)
	}
	m.emit(chroma.Text, k, to)
}

// inline lexes s[from:to] in the inline state alone, as chroma's
// UsingSelf("inline") does a list item's text.
func (m mdLex) inline(from, to int) {
	for i := from; i < to; {
		i = m.inlineStep(i, to)
	}
}

// comment matches <!--[\w\W]*?--> at i, before end, and returns where it
// ends, or -1.
func (m mdLex) comment(i, end int) int {
	s := m.s[:end]
	if !strings.HasPrefix(s[i:], "<!--") {
		return -1
	}
	c := strings.Index(s[i+4:], "-->")
	if c < 0 {
		return -1
	}
	e := i + 4 + c + 3
	m.emit(chroma.CommentMultiline, i, e)
	return e
}

// inlineStep matches the inline rules at i, in a text that ends at end,
// and returns where the match ends. The last rule takes one character.
func (m mdLex) inlineStep(i, end int) int {
	s := m.s[:end]
	if e := m.comment(i, end); e > 0 {
		return e
	}
	r, n := runeAt(s, i)
	switch {
	case r == '\\':
		// \\.
		if r2, n2 := runeAt(s, i+1); n2 > 0 && r2 != '\n' {
			m.emit(chroma.Text, i, i+1+n2)
			return i + 1 + n2
		}
	case isSpace(r):
		if e := m.emphasis(s, i, i+n); e > 0 {
			return e
		}
	case r == '`':
		// `[^`]+`
		if c := strings.IndexByte(s[i+1:], '`'); c > 0 {
			m.emit(chroma.LiteralStringBacktick, i, i+1+c+1)
			return i + 1 + c + 1
		}
	case r == '@' || r == '#':
		// [@#][\w/:]+
		e := wordEnd(s, i+1, func(r rune) bool { return r == '/' || r == ':' || isWord(r) })
		if e > i+1 {
			m.emit(chroma.NameEntity, i, e)
			return e
		}
	case r == '!' || r == '[':
		if e := m.link(s, i); e > 0 {
			return e
		}
	}
	m.emit(chroma.Text, i, i+n)
	return i + n
}

// emphasis matches the rules that start with (\s), the space s[i:d]:
// emphasis, strong and deleted text. It returns where the match ends, or
// -1.
func (m mdLex) emphasis(s string, i, d int) int {
	if d >= len(s) {
		return -1
	}
	// A closing delimiter needs a character after it that is not a word
	// character, (?=\W|\n).
	closes := func(k int) bool {
		r, n := runeAt(s, k)
		return n > 0 && !isWord(r)
	}
	// (\s)(\*|_)((?:(?!\2).)*)(\2)((?=\W|\n))
	if c := s[d]; c == '*' || c == '_' {
		k := d + 1
		for k < len(s) && s[k] != c && s[k] != '\n' {
			k++
		}
		if k < len(s) && s[k] == c && closes(k+1) {
			m.emit(chroma.Text, i, d)
			m.emit(chroma.GenericEmph, d, k+1)
			return k + 1
		}
	}
	// (\s)((\*\*|__).*?)\3((?=\W|\n))
	for _, delim := range []string{"**", "__"} {
		if !strings.HasPrefix(s[d:], delim) {
			continue
		}
		for k := d + 2; ; k++ {
			if strings.HasPrefix(s[k:], delim) && closes(k+2) {
				m.emit(chroma.Text, i, d)
				m.emit(chroma.GenericStrong, d, k+2)
				return k + 2
			}
			if k >= len(s) || s[k] == '\n' {
				break
			}
		}
	}
	// (\s)(~~[^~]+~~)((?=\W|\n))
	if strings.HasPrefix(s[d:], "~~") {
		if c := strings.IndexByte(s[d+2:], '~'); c > 0 {
			k := d + 2 + c
			if strings.HasPrefix(s[k:], "~~") && closes(k+2) {
				m.emit(chroma.Text, i, d)
				m.emit(chroma.GenericDeleted, d, k+2)
				return k + 2
			}
		}
	}
	return -1
}

// link matches (!?\[)([^]]+)(\])(\()([^)]+)(\)) at i and returns where it
// ends, or -1.
func (m mdLex) link(s string, i int) int {
	p := i
	if s[p] == '!' {
		p++
	}
	if p >= len(s) || s[p] != '[' {
		return -1
	}
	b := strings.IndexByte(s[p+1:], ']')
	if b <= 0 {
		return -1
	}
	b += p + 1
	if !strings.HasPrefix(s[b:], "](") {
		return -1
	}
	c := strings.IndexByte(s[b+2:], ')')
	if c <= 0 {
		return -1
	}
	c += b + 2
	m.emit(chroma.Text, i, p+1)
	m.emit(chroma.NameTag, p+1, b)
	m.emit(chroma.Text, b, b+2)
	m.emit(chroma.NameAttribute, b+2, c)
	m.emit(chroma.Text, c, c+1)
	return c + 1
}

// digitEnd is the end of the run of ASCII digits from i.
func digitEnd(s string, i int) int {
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}
