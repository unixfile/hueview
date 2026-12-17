// Package hueview lexes source code into chroma's tokens, typed as
// chroma types them, 10 to 200 times faster for the languages it has a
// lexer of its own for. Other languages go through chroma.
package hueview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// Tokens lexes code with hueview's lexer for chroma's lexer l, or with l
// where hueview has none, behind a guard against a rule that loops
// forever. Line ends come out as \n, as chroma gives them.
func Tokens(l chroma.Lexer, code string) []chroma.Token {
	if own := ownLexers[l]; own != nil {
		x := lexFile(own, ensureLF(code))
		return x.tokens()
	}
	it, err := chroma.Coalesce(unstuck{l}).Tokenise(nil, code)
	if err != nil {
		return []chroma.Token{{Type: chroma.Text, Value: code}}
	}
	return it.Tokens()
}

// Span is a run of a source that one token type colours: the token
// chroma.Token{Type: Type, Value: src[Start:End]}.
type Span struct {
	Type       chroma.TokenType
	Start, End int
}

// Spans lexes code with hueview's lexer for chroma's lexer l, as Tokens
// does, and returns the source it lexed, code with line ends as \n, and
// the spans that cover it in order. It makes no strings, so a caller that
// writes each span out, eg as HTML, saves what Tokens allocates. ok is
// false where hueview has no lexer of its own for l; Spans then lexes
// nothing, and Tokens is the way to chroma's lexer.
func Spans(l chroma.Lexer, code string) (src string, spans []Span, ok bool) {
	own := ownLexers[l]
	if own == nil {
		return "", nil, false
	}
	src = ensureLF(code)
	return src, lexFile(own, src).spans, true
}

// Lexer returns chroma's lexer l with hueview's lexer behind its
// Tokenise, so it fits wherever chroma takes a lexer, eg a formatter.
// Where hueview has no lexer for it, it returns l behind a guard against
// a rule that loops forever.
func Lexer(l chroma.Lexer) chroma.Lexer {
	own := ownLexers[l]
	if own == nil {
		return unstuck{l}
	}
	return &lexer{l, own}
}

// lexer is chroma's lexer with an own lexer for Tokenise; the rest,
// eg Config and AnalyseText, is chroma's.
type lexer struct {
	chroma.Lexer
	own func(string) lex
}

// Tokenise lexes text with the own lexer, which starts in the root
// state. A call that asks for another state, a nested lexer or line ends
// kept as they are goes to chroma's lexer.
func (l *lexer) Tokenise(o *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	if o != nil && (o.State != "" && o.State != "root" || o.Nested || !o.EnsureLF && strings.Contains(text, "\r")) {
		return unstuck{l.Lexer}.Tokenise(o, text)
	}
	x := lexFile(l.own, ensureLF(text))
	return chroma.Literator(x.tokens()...), nil
}

// SetRegistry and SetAnalyser keep the wrapper around chroma's lexer.
func (l *lexer) SetRegistry(r *chroma.LexerRegistry) chroma.Lexer {
	l.Lexer = l.Lexer.SetRegistry(r)
	return l
}

func (l *lexer) SetAnalyser(f func(string) float32) chroma.Lexer {
	l.Lexer = l.Lexer.SetAnalyser(f)
	return l
}
