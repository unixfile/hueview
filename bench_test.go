package hueview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
)

// benchSample is a source file from testdata/bench, which holds one for
// each language hueview has a lexer for. SOURCES there says where each is
// from.
type benchSample struct {
	name, code string
	lexer      chroma.Lexer
}

func benchSamples(tb testing.TB) []benchSample {
	files, err := os.ReadDir("testdata/bench")
	if err != nil {
		tb.Fatal(err)
	}
	var out []benchSample
	for _, f := range files {
		if f.IsDir() || f.Name() == "SOURCES" {
			continue
		}
		b, err := os.ReadFile(filepath.Join("testdata/bench", f.Name()))
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, benchSample{f.Name(), string(b), codeLexer(f.Name())})
	}
	return out
}

// chromaTokens lexes code with chroma's own lexer l, as Tokens does for a
// language hueview has no lexer for.
func chromaTokens(tb testing.TB, l chroma.Lexer, code string) []chroma.Token {
	it, err := chroma.Coalesce(l).Tokenise(nil, code)
	if err != nil {
		tb.Fatal(err)
	}
	return it.Tokens()
}

// BenchmarkLex times hueview and chroma from a source to its tokens, per
// language. benchstat -col /lexer sets the two side by side.
func BenchmarkLex(b *testing.B) {
	for _, s := range benchSamples(b) {
		lines := strings.Count(s.code, "\n")
		for _, x := range []struct {
			name string
			lex  func()
		}{
			{"hueview", func() { Tokens(s.lexer, s.code) }},
			{"chroma", func() { chromaTokens(b, s.lexer, s.code) }},
		} {
			b.Run("lang="+langName(s.lexer)+"/lexer="+x.name, func(b *testing.B) {
				// Chroma compiles a lexer's rules on its first use.
				chromaTokens(b, s.lexer, "x\n")
				b.ReportAllocs()
				for b.Loop() {
					x.lex()
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/1000/float64(b.N)/float64(lines), "µs/line")
			})
		}
	}
}

// The benchmark covers each language hueview has a lexer for once, and
// the two lexers it compares do the same work: they give the same tokens,
// but for the listed departures, which the reference holds.
func TestBenchSamples(t *testing.T) {
	seen := map[chroma.Lexer]string{}
	for _, s := range benchSamples(t) {
		if ownLexers[s.lexer] == nil {
			t.Errorf("%s: hueview has no lexer for it", s.name)
			continue
		}
		if other := seen[s.lexer]; other != "" {
			t.Errorf("%s and %s are both %s", other, s.name, langName(s.lexer))
		}
		seen[s.lexer] = s.name
		if d := diffChroma(s.lexer, s.code, chromaTokens(t, refLexer(s.lexer), s.code)); d != "" {
			t.Errorf("%s:%s", s.name, d)
		}
	}
	for l := range ownLexers {
		if seen[l] == "" {
			t.Errorf("%s: no sample in testdata/bench", langName(l))
		}
	}
}
