package hueview

import (
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

func joined(toks []chroma.Token) string {
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(t.Value)
	}
	return b.String()
}

// Tokens takes the own lexer where hueview has one, with line ends as \n,
// and chroma's lexer for any other language.
func TestTokens(t *testing.T) {
	py := "def f(x):\r\n    return x  # c\r\n"
	toks := Tokens(lexers.Get("python"), py)
	if got, want := joined(toks), strings.ReplaceAll(py, "\r\n", "\n"); got != want {
		t.Errorf("python: text %q, want %q", got, want)
	}
	if !slices.Equal(toks, pyTokens(ensureLF(py))) {
		t.Errorf("python: not the own lexer's tokens")
	}
	hs := lexers.Get("haskell")
	if ownLexers[hs] != nil {
		t.Fatal("haskell has an own lexer; pick another language")
	}
	src := "main = putStrLn \"hi\" -- c\n"
	it, err := chroma.Coalesce(hs).Tokenise(nil, src)
	if err != nil {
		t.Fatal(err)
	}
	if got := Tokens(hs, src); !slices.Equal(got, it.Tokens()) {
		t.Errorf("haskell: %v, want chroma's %v", got, it.Tokens())
	}
}

// Spans gives each own lexer's tokens as spans that cover the source with
// line ends as \n; JavaScript's added newline stays out of them. A
// language without an own lexer gets no spans.
func TestSpans(t *testing.T) {
	for _, c := range []struct{ lang, code string }{
		{"go", "package p\r\n\nfunc f() { _ = len(x) }\r\n"},
		{"python", "def f(x):\r\n    return x  # c\r\n"},
		{"javascript", "let r = /a/g; // no final newline"},
		{"html", "<p>x</p><script>let y = 1</script>\n"},
	} {
		code := c.code
		src, spans, ok := Spans(lexers.Get(c.lang), code)
		if !ok {
			t.Errorf("%s: no own lexer", c.lang)
			continue
		}
		if want := ensureLF(code); src != want {
			t.Errorf("%s: src %q, want %q", c.lang, src, want)
		}
		var toks []chroma.Token
		at := 0
		for _, sp := range spans {
			if sp.Start != at || sp.End < sp.Start {
				t.Fatalf("%s: span %v after offset %d", c.lang, sp, at)
			}
			toks = append(toks, chroma.Token{Type: sp.Type, Value: src[sp.Start:sp.End]})
			at = sp.End
		}
		if at != len(src) {
			t.Errorf("%s: spans end at %d of %d", c.lang, at, len(src))
		}
		if want := Tokens(lexers.Get(c.lang), code); !slices.Equal(toks, want) {
			t.Errorf("%s: spans give %v, want Tokens' %v", c.lang, toks, want)
		}
	}
	if src, spans, ok := Spans(lexers.Get("haskell"), "main = pure ()\n"); ok || src != "" || spans != nil {
		t.Errorf("haskell: %q %v %v, want nothing", src, spans, ok)
	}
}

// Lexer wraps chroma's lexer around the own one: chroma's config, the
// own lexer's tokens, and chroma's own lexer for a state other than root.
func TestLexer(t *testing.T) {
	py := lexers.Get("python")
	l := Lexer(py)
	if l == py {
		t.Fatal("python: no wrapper")
	}
	if l.Config() != py.Config() {
		t.Errorf("config not chroma's")
	}
	src := "import os\nx = f\"{os.sep!r}\"\n"
	it, err := l.Tokenise(nil, src)
	if err != nil {
		t.Fatal(err)
	}
	if got := it.Tokens(); !slices.Equal(got, pyTokens(src)) {
		t.Errorf("tokens: %v, want the own lexer's", got)
	}
	it, err = l.Tokenise(&chroma.TokeniseOptions{State: "strings-double", EnsureLF: true}, "a\" x")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := py.Tokenise(&chroma.TokeniseOptions{State: "strings-double", EnsureLF: true}, "a\" x")
	if got := it.Tokens(); !slices.Equal(got, want.Tokens()) {
		t.Errorf("state strings-double: %v, want chroma's %v", got, want.Tokens())
	}
	if hs := lexers.Get("haskell"); Lexer(hs) != (unstuck{hs}) {
		t.Errorf("haskell: %T, want chroma's lexer behind the guard alone, as hueview has no lexer for it", Lexer(hs))
	}
}

// The wrapper fits chroma's formatter and gives the HTML chroma's lexer
// gives, on a source where the own lexer matches chroma token for token.
func TestLexerFormats(t *testing.T) {
	src := "for f in *.md; do echo \"$f\"; done # c\n"
	sh := lexers.Get("bash")
	render := func(l chroma.Lexer) string {
		it, err := chroma.Coalesce(l).Tokenise(nil, src)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if err := html.New().Format(&b, styles.Fallback, it); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if got, want := render(Lexer(sh)), render(sh); got != want {
		t.Errorf("html:\n got %s\nwant %s", got, want)
	}
}
