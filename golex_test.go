package hueview

import (
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Go's listed departures: each source is one token to Go and to
// tree-sitter's Go grammar, 0.25.0, and several or another to chroma, whose
// rules predate most of these number forms.
func TestGoDepartures(t *testing.T) {
	for _, c := range []struct {
		src  string
		want chroma.TokenType
	}{
		{"0o755", chroma.LiteralNumberOct},
		{"0O17", chroma.LiteralNumberOct},
		{"0_7", chroma.LiteralNumberOct},
		{"01_7", chroma.LiteralNumberOct},
		{"0B101", chroma.LiteralNumberBin},
		{"0x1p-2", chroma.LiteralNumberFloat},
		{"0X1.8P+1", chroma.LiteralNumberFloat},
		{"1_000.5", chroma.LiteralNumberFloat},
		{"1_0e1_0", chroma.LiteralNumberFloat},
		{"1.e3", chroma.LiteralNumberFloat},
		{"1.5e3i", chroma.LiteralNumber},
		{"1_000i", chroma.LiteralNumber},
		{"0x3i", chroma.LiteralNumber},
		{"0b111i", chroma.LiteralNumber},
		{"0o17i", chroma.LiteralNumber},
		{"/* a *\\\n/ b */", chroma.CommentMultiline},
	} {
		if got := Tokens(lexers.Go, c.src); len(got) != 1 || got[0] != (chroma.Token{Type: c.want, Value: c.src}) {
			t.Errorf("%q: %v, want one %v", c.src, got, c.want)
		}
		it, err := lexers.Go.Tokenise(nil, c.src)
		if err != nil {
			t.Fatal(err)
		}
		if got := it.Tokens(); len(got) == 1 {
			t.Errorf("%q: chroma now gives one token too, %v; drop the departure", c.src, got)
		}
	}
	if got := Tokens(lexers.Go, "Φx(1)")[0]; got != (chroma.Token{Type: chroma.NameFunction, Value: "Φx"}) {
		t.Errorf("Φx(1): starts with %v, want a function", got)
	}
}
