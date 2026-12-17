package hueview

import (
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// unstuck is chroma's lexer with a guard against a loop that never ends.
// chroma v2.27.0 loops forever where a rule matches nothing and leaves the
// state as it was, eg JSONata's last rule on "a § b"; v3 moves on one
// character. After maxEmpty empty tokens in a row, unstuck gives the next
// character as an error and lexes the rest afresh from the first state.
type unstuck struct{ chroma.Lexer }

// maxEmpty is far above the empty tokens a lexing that moves on gives in
// a row; chroma takes about 0.4 ms for them.
const maxEmpty = 100

func (u unstuck) Tokenise(o *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	opts := chroma.TokeniseOptions{State: "root", EnsureLF: true}
	if o != nil {
		opts = *o
	}
	if opts.State == "" {
		opts.State = "root"
	}
	if opts.EnsureLF {
		text = ensureLF(text)
	}
	it, err := u.Lexer.Tokenise(&opts, text)
	if err != nil {
		return nil, err
	}
	// chroma lexes runes, so a token's runes are the text it took.
	var runes []rune
	pos, empty := 0, 0
	return func() chroma.Token {
		for {
			t := it()
			if t == chroma.EOF || t.Value != "" {
				pos += utf8.RuneCountInString(t.Value)
				empty = 0
				return t
			}
			if empty++; empty < maxEmpty {
				return t
			}
			empty = 0
			if runes == nil {
				runes = []rune(text)
			}
			if pos >= len(runes) {
				return chroma.EOF
			}
			pos++
			rest, err := u.Lexer.Tokenise(&opts, string(runes[pos:]))
			if err != nil {
				rest = chroma.Literator(chroma.Token{Type: chroma.Text, Value: string(runes[pos:])})
			}
			it = rest
			return chroma.Token{Type: chroma.Error, Value: string(runes[pos-1])}
		}
	}, nil
}

// SetRegistry and SetAnalyser keep the guard around chroma's lexer.
func (u unstuck) SetRegistry(r *chroma.LexerRegistry) chroma.Lexer {
	return unstuck{u.Lexer.SetRegistry(r)}
}

func (u unstuck) SetAnalyser(f func(string) float32) chroma.Lexer {
	return unstuck{u.Lexer.SetAnalyser(f)}
}
