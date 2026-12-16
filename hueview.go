// Package hueview lexes source code into chroma's tokens, typed as
// chroma types them, 10 to 150 times faster for the languages it has a
// lexer of its own for. Other languages go through chroma.
package hueview

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// Tokens lexes code with hueview's lexer for chroma's lexer l, or with l
// where hueview has none. Line ends come out as \n, as chroma gives them.
func Tokens(l chroma.Lexer, code string) []chroma.Token {
	if own := ownLexers[l]; own != nil {
		return own(ensureLF(code))
	}
	it, err := chroma.Coalesce(l).Tokenise(nil, code)
	if err != nil {
		return []chroma.Token{{Type: chroma.Text, Value: code}}
	}
	return it.Tokens()
}

// Lexer returns chroma's lexer l with hueview's lexer behind its
// Tokenise, so it fits wherever chroma takes a lexer, eg a formatter. It
// returns l itself where hueview has no lexer for it.
func Lexer(l chroma.Lexer) chroma.Lexer {
	own := ownLexers[l]
	if own == nil {
		return l
	}
	return &lexer{l, own}
}

// lexer is chroma's lexer with an own lexer for Tokenise; the rest,
// eg Config and AnalyseText, is chroma's.
type lexer struct {
	chroma.Lexer
	own func(string) []chroma.Token
}

// Tokenise lexes text with the own lexer, which starts in the root
// state. A call that asks for another state, a nested lexer or line ends
// kept as they are goes to chroma's lexer.
func (l *lexer) Tokenise(o *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	if o != nil && (o.State != "" && o.State != "root" || o.Nested || !o.EnsureLF && strings.Contains(text, "\r")) {
		return l.Lexer.Tokenise(o, text)
	}
	return chroma.Literator(l.own(ensureLF(text))...), nil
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
