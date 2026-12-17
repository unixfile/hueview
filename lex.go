package hueview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// ownLexers holds a lexer of hueview's own for each chroma lexer it
// replaces. Each types tokens as chroma's does, so the colours stay the
// same. Chroma lexes these languages at 3 to 123 µs a line, the own
// lexers at 0.2 to 2. Markdown's lexer joins in mdlex.go's init,
// since it looks lexers up here for fenced code.
var ownLexers = map[chroma.Lexer]func(string) lex{
	lexers.Go:                goSpans,
	lexers.Get("python"):     pySpans,
	lexers.Get("javascript"): jsSpans,
	lexers.Get("bash"):       shSpans,
	lexers.Get("c"):          cSpans,
	lexers.Get("cpp"):        cppSpans,
	lexers.Get("typescript"): tsSpans,
	lexers.Get("json"):       jsonSpans,
	lexers.Get("rust"):       rustSpans,
	lexers.Get("java"):       javaSpans,
	lexers.Get("css"):        cssSpans,
	lexers.Get("yaml"):       yamlSpans,
	lexers.Get("ruby"):       rubySpans,
	lexers.Get("php"):        phpSpans,
	lexers.Get("csharp"):     csSpans,
	lexers.Get("kotlin"):     ktSpans,
	lexers.Get("nix"):        nixSpans,
	lexers.Get("makefile"):   makeSpans,
	lexers.Get("toml"):       tomlSpans,
	lexers.Get("docker"):     dockerSpans,
	lexers.Get("lua"):        luaSpans,
	lexers.Get("html"):       htmlSpans,
	lexers.Get("mysql"):      mysqlSpans,
	lexers.Get("xml"):        xmlSpans,
}

// ensureLF turns \r\n and a lone \r into \n, as chroma does to every
// source before it lexes.
func ensureLF(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// byteOrderMark may start a file, and is no part of its code.
const byteOrderMark = "\ufeff"

// lexFile lexes a whole source with an own lexer. A byte order mark at its
// start is plain text, where chroma's rules mostly make it an error, and
// the lexer reads the source as if it started after the mark.
func lexFile(own func(string) lex, code string) lex {
	rest, marked := strings.CutPrefix(code, byteOrderMark)
	if !marked {
		return own(code)
	}
	const n = len(byteOrderMark)
	l := own(rest)
	out := lex{src: code, spans: make([]Span, 0, len(l.spans)+1)}
	out.emit(chroma.Text, 0, n)
	for _, sp := range l.spans {
		out.emit(sp.Type, sp.Start+n, sp.End+n)
	}
	return out
}

// lex collects the tokens of one source as spans of it, merging
// neighbours of one type; tokens slices the source once at the end.
type lex struct {
	src   string
	spans []Span
}

// newLex makes room for the spans up front: JavaScript runs about one
// span to four bytes, Python and shell one to six or seven.
func newLex(code string) lex {
	return lex{src: code, spans: make([]Span, 0, len(code)/4+16)}
}

func (l *lex) emit(t chroma.TokenType, from, to int) {
	if to <= from {
		return
	}
	if n := len(l.spans); n > 0 && l.spans[n-1].Type == t && l.spans[n-1].End == from {
		l.spans[n-1].End = to
		return
	}
	l.spans = append(l.spans, Span{t, from, to})
}

func (l *lex) tokens() []chroma.Token {
	out := make([]chroma.Token, len(l.spans))
	for i, sp := range l.spans {
		out[i] = chroma.Token{Type: sp.Type, Value: l.src[sp.Start:sp.End]}
	}
	return out
}

// runeAt decodes the rune at i and its size.
func runeAt(s string, i int) (rune, int) {
	if i >= len(s) {
		return utf8.RuneError, 0
	}
	if c := s[i]; c < utf8.RuneSelf {
		return rune(c), 1
	}
	return utf8.DecodeRuneInString(s[i:])
}

// wordEnd returns the end of the run of runes from i that ok accepts.
func wordEnd(s string, i int, ok func(rune) bool) int {
	for i < len(s) {
		r, n := runeAt(s, i)
		if !ok(r) {
			break
		}
		i += n
	}
	return i
}

// spaceEnd is wordEnd with isSpace, and isWordEnd with isWord. They test
// ASCII bytes in a table and call nothing, since these runs take most of
// the lexers' scanning.
func spaceEnd(s string, i int) int { return classEnd(s, i, asciiSpace, isSpace) }

func isWordEnd(s string, i int) int { return classEnd(s, i, asciiWord, isWord) }

func classEnd(s string, i int, class uint8, ok func(rune) bool) int {
	for i < len(s) {
		if c := s[i]; c < utf8.RuneSelf {
			if asciiClass[c]&class == 0 {
				return i
			}
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if !ok(r) {
			return i
		}
		i += n
	}
	return i
}

// asciiClass holds isWord and isSpace for each ASCII byte.
var asciiClass = func() (t [utf8.RuneSelf]uint8) {
	for c := range t {
		if slowWord(rune(c)) {
			t[c] |= asciiWord
		}
		if unicode.IsSpace(rune(c)) {
			t[c] |= asciiSpace
		}
	}
	return t
}()

const (
	asciiWord = 1 << iota
	asciiSpace
)

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// isUniDigit is \d as .NET reads it: any decimal digit.
func isUniDigit(r rune) bool { return unicode.IsDigit(r) }

// isSpace is \s: space, tab, newline, return, form feed and vertical tab,
// and Unicode spaces.
func isSpace(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 0 && asciiClass[r]&asciiSpace != 0
	}
	return unicode.IsSpace(r)
}

// isWord is \w as chroma's regular expressions read it, and what \b counts
// as a word: letters, digits, marks, connectors and the zero-width joiners.
func isWord(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 0 && asciiClass[r]&asciiWord != 0
	}
	return slowWord(r)
}

func slowWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Pc, r) ||
		r == '\u200c' || r == '\u200d'
}

// lineString ends the string that opens with the quote at i, for the
// languages whose strings end at their line: at the first quote no
// backslash escapes, closed, or else at the end of its line, open. A
// backslash escapes a line end, and the string goes on, where escapedLF.
func lineString(s string, i int, escapedLF bool) (end int, closed bool) {
	q := s[i]
	for k := i + 1; k < len(s); k++ {
		switch s[k] {
		case '\\':
			if k+1 < len(s) && (s[k+1] != '\n' || escapedLF) {
				k++
			}
		case q:
			return k + 1, true
		case '\n':
			return k, false
		}
	}
	return len(s), false
}

// lineEnd returns the index of the next newline at or after i, or the end.
func lineEnd(s string, i int) int {
	for i < len(s) && s[i] != '\n' {
		i++
	}
	return i
}

// wordSet is a set of words for the lexers' keyword lists. Most lookups
// miss, and a miss is mostly settled by the word's length and first byte;
// a hit takes one hash of four bytes and one comparison. Go's map hashes
// the whole word and took a sixth of the lexers' time.
type wordSet struct {
	lens  uint64    // bit n for a word of n bytes, bit 63 for 63 and over
	first [4]uint64 // bit c for a word that starts with byte c
	shift uint8
	slots []string
}

func setOf(words ...string) *wordSet {
	w := &wordSet{shift: 32}
	for 1<<(32-w.shift) < 4*len(words) {
		w.shift--
	}
	w.slots = make([]string, 1<<(32-w.shift))
	mask := uint32(len(w.slots) - 1)
	for _, word := range words {
		if w.has(word) {
			continue
		}
		w.lens |= 1 << min(len(word), 63)
		w.first[word[0]>>6] |= 1 << (word[0] & 63)
		h := w.hash(word)
		for w.slots[h] != "" {
			h = (h + 1) & mask
		}
		w.slots[h] = word
	}
	return w
}

func (w *wordSet) has(s string) bool {
	n := len(s)
	if n == 0 || w.lens&(1<<min(n, 63)) == 0 || w.first[s[0]>>6]&(1<<(s[0]&63)) == 0 {
		return false
	}
	mask := uint32(len(w.slots) - 1)
	for h := w.hash(s); ; h = (h + 1) & mask {
		switch w.slots[h] {
		case s:
			return true
		case "":
			return false
		}
	}
}

func (w *wordSet) hash(s string) uint32 {
	n := len(s)
	k := uint32(n) | uint32(s[0])<<8 | uint32(s[n/2])<<16 | uint32(s[n-1])<<24
	return k * 0x9e3779b1 >> w.shift
}

// The lexers' token forms, for lexers that nest others and for tests.
var (
	goTokens     = tokensOf(goSpans)
	pyTokens     = tokensOf(pySpans)
	jsTokens     = tokensOf(jsSpans)
	shTokens     = tokensOf(shSpans)
	cTokens      = tokensOf(cSpans)
	cppTokens    = tokensOf(cppSpans)
	tsTokens     = tokensOf(tsSpans)
	jsonTokens   = tokensOf(jsonSpans)
	rustTokens   = tokensOf(rustSpans)
	javaTokens   = tokensOf(javaSpans)
	cssTokens    = tokensOf(cssSpans)
	yamlTokens   = tokensOf(yamlSpans)
	rubyTokens   = tokensOf(rubySpans)
	phpTokens    = tokensOf(phpSpans)
	csTokens     = tokensOf(csSpans)
	ktTokens     = tokensOf(ktSpans)
	nixTokens    = tokensOf(nixSpans)
	makeTokens   = tokensOf(makeSpans)
	tomlTokens   = tokensOf(tomlSpans)
	dockerTokens = tokensOf(dockerSpans)
	luaTokens    = tokensOf(luaSpans)
	htmlTokens   = tokensOf(htmlSpans)
	mysqlTokens  = tokensOf(mysqlSpans)
	mdTokens     = tokensOf(mdSpans)
	xmlTokens    = tokensOf(xmlSpans)
)

// tokensOf turns a lexer's spans into chroma's tokens.
func tokensOf(spans func(string) lex) func(string) []chroma.Token {
	return func(code string) []chroma.Token {
		l := spans(code)
		return l.tokens()
	}
}
