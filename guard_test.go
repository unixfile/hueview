package hueview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// within fails t when f takes over 10 s, where chroma's lexer would loop.
func within(t *testing.T, name string, f func() []chroma.Token) []chroma.Token {
	t.Helper()
	c := make(chan []chroma.Token, 1)
	go func() { c <- f() }()
	select {
	case toks := <-c:
		return toks
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no end after 10 s", name)
		return nil
	}
}

// Each text in testdata/endless makes chroma v2.27.0 loop forever; through
// hueview it ends, and its tokens hold the text.
func TestChromaEndless(t *testing.T) {
	files, _ := filepath.Glob("testdata/endless/*")
	cases := map[string]string{"a.jsonata": "a § b"}
	for _, f := range files {
		if filepath.Base(f) == "README" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		cases[f] = string(b)
	}
	lang := func(f string) chroma.Lexer {
		if f == "a.jsonata" {
			return lexers.Match(f)
		}
		return lexers.Get(strings.Split(filepath.Base(f), "-")[0])
	}
	for f, text := range cases {
		l := lang(f)
		if l == nil {
			t.Fatalf("%s: no lexer", f)
		}
		got := joined(within(t, f, func() []chroma.Token { return Tokens(l, text) }))
		if want := ensureLF(text); strings.TrimSuffix(got, "\n") != strings.TrimSuffix(want, "\n") {
			t.Errorf("%s: Tokens holds %q, want %q", f, got, want)
		}
		toks := within(t, f, func() []chroma.Token {
			it, err := Lexer(l).Tokenise(nil, text)
			if err != nil {
				t.Fatal(err)
			}
			return it.Tokens()
		})
		if strings.TrimSuffix(joined(toks), "\n") != strings.TrimSuffix(ensureLF(text), "\n") {
			t.Errorf("%s: Lexer's tokens hold other text", f)
		}
	}
	md := "# a\n\n```jsonata\na § b\n```\n"
	got := joined(within(t, "markdown", func() []chroma.Token { return Tokens(lexers.Get("markdown"), md) }))
	if got != md {
		t.Errorf("a fenced block of JSONata: %q, want %q", got, md)
	}
}

// The guard changes nothing where chroma moves on, empty tokens included.
func TestChromaGuardKeepsTokens(t *testing.T) {
	for name, src := range map[string]string{
		"haskell":    "module M where\nf :: Int -> Int\nf x = x + 1 -- c\n",
		"sml":        "val x = 1\nfun f y = y\n",
		"ini":        "[a]\nb = c\n; d\n",
		"elixir":     "defmodule A do\n  def f(x), do: \"#{x}\"\nend\n",
		"powershell": "$a = @{ b = 1 }\nWrite-Host \"$a\"\n",
	} {
		l := lexers.Get(name)
		it, err := chroma.Coalesce(l).Tokenise(nil, src)
		if err != nil {
			t.Fatal(err)
		}
		want := it.Tokens()
		if got := Tokens(l, src); !equalTokens(got, want) {
			t.Errorf("%s: %v, want chroma's %v", name, got, want)
		}
	}
}

func equalTokens(a, b []chroma.Token) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
