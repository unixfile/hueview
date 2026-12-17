package hueview

import (
	"cmp"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// TestOwnLexersMatchChroma compares hueview's lexers with chroma's, byte
// by byte, by the type of each byte's token.
// HUEVIEW_LEXCHECK names the files and directories to compare, eg
// HUEVIEW_LEXCHECK=/usr/lib/python3.11; without it the test is skipped. It
// reports the share of bytes that differ per language, the types they
// differ in with an example, and the files with the most of them. chroma's
// side is refLexer's, with the departures doc/speed.md lists; bytes in Go's
// count apart.
func TestOwnLexersMatchChroma(t *testing.T) {
	roots := strings.Fields(os.Getenv(envPrefix + "LEXCHECK"))
	if len(roots) == 0 {
		t.Skip("set " + envPrefix + "LEXCHECK to files or directories to compare")
	}
	type file struct {
		path  string
		wrong int
	}
	type pair struct{ want, got chroma.TokenType }
	type tally struct {
		files, bytes, wrong, departed int
		pairs                         map[pair]int
		example                       map[pair]string
		worst                         []file
	}
	var mu sync.Mutex
	tallies := map[string]*tally{}
	check := func(p string) {
		lexer := codeLexer(p)
		own := ownLexers[lexer]
		if own == nil {
			return
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) > maxCode || !isText(b) {
			return
		}
		it, err := chroma.Coalesce(refLexer(lexer)).Tokenise(nil, string(b))
		if err != nil {
			return
		}
		code := ensureLF(string(b))
		mine := tokensOf(own)(code)
		if joined(mine) != code {
			t.Errorf("%s: text not preserved", p)
			return
		}
		want, got := tokenTypes(it.Tokens(), len(code)), tokenTypes(mine, len(code))
		departed := depart(lexer, mine, want, got)
		diffs := typeDiffs(want, got)
		mu.Lock()
		defer mu.Unlock()
		name := langName(lexer)
		tl := tallies[name]
		if tl == nil {
			tl = &tally{pairs: map[pair]int{}, example: map[pair]string{}}
			tallies[name] = tl
		}
		tl.files++
		tl.bytes += len(code)
		tl.departed += departed
		wrong := 0
		for _, d := range diffs {
			k := pair{d.want, d.got}
			if tl.pairs[k] == 0 {
				tl.example[k] = fmt.Sprintf("%s:%s", p, d.in(code))
			}
			tl.pairs[k] += d.to - d.from
			wrong += d.to - d.from
		}
		tl.wrong += wrong
		if wrong > 0 {
			tl.worst = append(tl.worst, file{p, wrong})
		}
	}
	paths := make(chan string)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for p := range paths {
				check(p)
			}
		})
	}
	for _, root := range roots {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				paths <- p
			}
			return nil
		})
	}
	close(paths)
	wg.Wait()
	for _, n := range slices.Sorted(maps.Keys(tallies)) {
		tl := tallies[n]
		t.Logf("%s: %d files, %d bytes, %d differ (%.4f%%), in %d files, and %d in listed departures", n, tl.files, tl.bytes,
			tl.wrong, 100*float64(tl.wrong)/float64(max(tl.bytes, 1)), len(tl.worst), tl.departed)
		pairs := slices.SortedFunc(maps.Keys(tl.pairs), func(a, b pair) int {
			return cmp.Or(tl.pairs[b]-tl.pairs[a], strings.Compare(tl.example[a], tl.example[b]))
		})
		for _, k := range pairs {
			t.Logf("  %d bytes, eg %s", tl.pairs[k], tl.example[k])
		}
		slices.SortFunc(tl.worst, func(a, b file) int {
			return cmp.Or(b.wrong-a.wrong, strings.Compare(a.path, b.path))
		})
		for _, f := range tl.worst[:min(len(tl.worst), 5)] {
			t.Logf("  %d in %s", f.wrong, f.path)
		}
	}
}

// depart sets want to got wherever a token of toks is one of the departures
// from chroma that doc/speed.md lists, and returns how many bytes differed
// there. Only Go has such tokens, and Markdown, which may hold Go.
func depart(l chroma.Lexer, toks []chroma.Token, want, got []chroma.TokenType) int {
	if l != lexers.Go && l != lexers.Get("markdown") {
		return 0
	}
	n, at := 0, 0
	for _, tok := range toks {
		from, to := at, at+len(tok.Value)
		at = to
		if slices.Equal(want[from:to], got[from:to]) || !goDeparts(tok, want[from:to]) {
			continue
		}
		for i := from; i < to; i++ {
			if want[i] != got[i] {
				want[i] = got[i]
				n++
			}
		}
	}
	return n
}

// goDeparts reports whether hueview lexes tok otherwise than chroma, whose
// types for its bytes are want, on purpose: a number that chroma splits,
// though Go has it as one, or a function whose name starts outside ASCII.
func goDeparts(tok chroma.Token, want []chroma.TokenType) bool {
	switch {
	case tok.Type.InSubCategory(chroma.LiteralNumber):
		split := slices.ContainsFunc(want, func(t chroma.TokenType) bool { return t != want[0] })
		return split && goNumber(tok.Value)
	case tok.Type == chroma.NameFunction:
		return tok.Value[0] >= utf8.RuneSelf && !slices.ContainsFunc(want, func(t chroma.TokenType) bool { return t != chroma.NameOther })
	}
	return false
}

// goNumber reports whether s is one number in Go.
func goNumber(s string) bool {
	var sc scanner.Scanner
	errs := 0
	sc.Init(token.NewFileSet().AddFile("", -1, len(s)), []byte(s), func(token.Position, string) { errs++ }, 0)
	_, tok, lit := sc.Scan()
	return errs == 0 && lit == s && (tok == token.INT || tok == token.FLOAT || tok == token.IMAG)
}

// tokenTypes gives each byte of a source of n bytes the type of its token.
func tokenTypes(toks []chroma.Token, n int) []chroma.TokenType {
	out := make([]chroma.TokenType, 0, n)
	for _, tok := range toks {
		if tok.Type == chroma.None {
			// chroma's Ruby lexer emits the delimiter of % a b twice,
			// the second time as None; the own lexer keeps the text.
			continue
		}
		for range len(tok.Value) {
			out = append(out, tok.Type)
		}
	}
	for len(out) < n {
		out = append(out, chroma.None)
	}
	return out[:n]
}

// typeDiff is a run of a source that chroma types want and hueview got.
type typeDiff struct {
	from, to  int
	want, got chroma.TokenType
}

func typeDiffs(want, got []chroma.TokenType) []typeDiff {
	var out []typeDiff
	for i := range want {
		if want[i] == got[i] {
			continue
		}
		if n := len(out) - 1; n >= 0 && out[n].to == i && out[n].want == want[i] && out[n].got == got[i] {
			out[n].to++
			continue
		}
		out = append(out, typeDiff{i, i + 1, want[i], got[i]})
	}
	return out
}

// in describes the run as code's line number, text and two types.
func (d typeDiff) in(code string) string {
	return fmt.Sprintf("%d: %.60q: want %v, got %v", 1+strings.Count(code[:d.from], "\n"), code[d.from:d.to], d.want, d.got)
}

// diffChroma lexes code with hueview's lexer and compares its types with
// those of toks, chroma's tokens for it. It returns a line for each run
// that differs outside a listed departure, or "".
func diffChroma(l chroma.Lexer, code string, toks []chroma.Token) string {
	var b strings.Builder
	mine := tokensOf(ownLexers[l])(code)
	want, got := tokenTypes(toks, len(code)), tokenTypes(mine, len(code))
	depart(l, mine, want, got)
	for _, d := range typeDiffs(want, got) {
		b.WriteString("\n  " + d.in(code))
	}
	return b.String()
}

// The own lexers give every byte of these samples the type chroma gives
// it, with the listed departures; TestOwnLexersMatchChroma checks whole
// trees when asked.
func TestOwnLexersSamples(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"a.py", "#!/usr/bin/env python3\nfrom . import x as y, z\nimport os.path\n\n@dataclass\nclass A(B):\n" +
			"    \"\"\"Doc.\"\"\"\n    def __init__(self, n=0x1F, f=1_0.5e3j):\n        yield from range(n)\n" +
			"        return f\"a{n!r:>3}b{{c}}\" % self.match + rb'\\d' + '\\x41\\q'  # c\n"},
		{"b.py", "class E(Exception):\n    '''doc %s {}'''\n    def go(cls, *a):\n        raise ValueError('%-5.2f %(k)s %d%% %y %' % a) or x.self or x.OSError\n" +
			"\"{} {0.a[k]!r:>{w}} {x:*^+#010,.2f} {{no}} {a[]} {a.} {a[b}\".format(self), b'%s {}', f'{x:>5}%s }} } {{', rf\"{y}\"\n" +
			"'{a[' + ']}'\n\"{a[0]x} {b[c[0].d[1]} {!s:} {!z}\"\n"},
		{"a.go", "//go:build x\n\n// Package p\npackage p // c\n\nimport \"fmt\"\n\n/* m\n */\ntype T[K comparable] struct{ a map[string]chan int }\n" +
			"\nconst c, d = 1_0 + 0x1F - 0b1*017/'a'%'\\n', iota\n\nvar x interface{ ~int | any }\n\n" +
			"func (t *T[K]) F(a ...int) (n int, err error) {\n\tn &^= 1 &^ 2\n\tn ^= 3 ^ 4\n\tn |= 5 | 6\n\tn <<= 1.5e3 + 2i\n" +
			"\tn++\nl:\n\tfor i := range a {\n\t\tif !(i <= n && n != 0 || n < 1) {\n\t\t\tgoto l\n\t\t}\n\t}\n" +
			"\tdefer fmt.Println (len(a), `raw\n`, int (n), nil, <-ch)\n\treturn\n}\n"},
		{"b.go", "package p\n\nvar a = `{` + `{{{x}}}` + `\n{{- if and (eq .A $b.C) (not $) | len -}} t {{else}}{{/* c */ }} */ -}}\"`\n" +
			"var b = `{{ $x := \"q\\\"}}\" , 'c' '\\n' '\\x41' '\\u12' '' ''' -}}{{with_ iffy if.x}}{{- /* d\n*/}}{{( }} ) }}{{ ) : - {{`\n" +
			"var c = `{{1 -2i 3.e+4i 5E-6i -.5e1 .5 7.8e9 7.e 1e2 -017 08 0x1F 0xg 0b1_0 0B1 -0 1_0 ٣ ٣. -1 -1.5 -1.e -2.5e+3i -2.e-3i -6E-7i -8i -9e1 -.5i -09 -0x1Fg -0xg -0b1_2 -٣ -٣. -}} - }}` + `{{/* e */` + `{{-}}`\n" +
			"var d = \"{{.A}}\" + `{{` + `}}` + `{{a\u200cb if\u200d \u200c}}`\n"},
		{"c.go", "x :=\u00a008\n"},
		{"c.js", "if\u200d (a) /b/g\u200d\n"},
		{"c.py", "'%(a\u200cb)s {a\u200db}'\n"},
		{"c.html", "<p\u200c a\u200d=b>\n"},
		{"c.sh", "if\u200d a; $a\u200cb\n"},
		{"a.js", "#!/usr/bin/env node\nconst re = /a[/]b/g, n = 0x1F + 1.5e3;\nlet s = `t${a + `n${b}`}u` + \"q\\\"\" + 'x';\n" +
			"if (a) { y = a / 2 } // c\n/* m\n */ function f$_x(a) { return typeof a === 'undefined' ? NaN : this }\n"},
		{"a.sh", "#!/bin/sh\nfor f in *.md; do echo \"$f ${x:-y} $(ls -l) $((1 + 2#10))\"; done\nX+=1 cat <<EOF\nhi $USER\nEOF\n" +
			"if [ -n \"$1\" ]; then exit 2; fi # c\nlocal v=$'a\\n' w='b' `pwd`\n"},
		{"b.js", "x = [\n\t/a/v,\n\n\t/b/,\n];\n"},
		{"a.ts", "import { a } from 'b';\nexport function f<T>(x: T): Array<string> {\n  const r = /a[/]b/g, n = 0x1F + 1.5e3;\n" +
			"  return `t${x}\\n` + \"q\\\"\" ? a : b;\n}\n<div className=\"x\" onClick={() => f()}>hi</div>\n"},
		{"a.json", "{\"a\": [1, -2.5e3, true, null, \"x\\\"y\"], // c\n \"b\": {}}\n"},
		{"a.c", "#include <stdio.h>\n  /* c */ #define X(a) \\\n  (a) // c\n#if 0\nskip\n#endif\nstatic int\nf(int a) {\n" +
			"\tchar *s = L\"x\\n\\x41\\q\" \"y\";\n\treturn a ? b : 0x1FUL + 07 + 1.5e3f + .5 + 'c' + '\\012';\n}\n" +
			"size_t g(void);\nint h(a)\nint a;\n{ out: goto out; }\n"},
		{"a.md", "---\ntitle: x\n---\n# Title\n## Sub #\n#\nnext\n<!-- c\n-->\n- [x] done *now*\n  * a **b** ~~c~~ `d`\n" +
			"1. one [l](u) ![i](p)\n> q *e*\ntext\n*e* @who #tag a\\*b\n```\nplain\n```\n```go\nfunc f() {}\n```\n" +
			"```nosuchlang\nx\n```\n```nosuchlang\ny\n```\n```c\nint x;\n"},
		{"a.xml", "<?xml version=\"1.0\"?>\n<!DOCTYPE r [ <!ENTITY e \"x\"> ]>\n<!-- c - d -->\n<r:a xmlns:r='u' b = \"1\" c=2 d>\n" +
			"  t &amp; &e; & x<![CDATA[ <y> ]]>\n  <e/><f / ><g\n  h=\"i\nj\"/>\n</r:a >\n< /k>\n<l m=>n</l>\n"},
	} {
		l := codeLexer(c.name)
		it, err := chroma.Coalesce(refLexer(l)).Tokenise(nil, c.src)
		if err != nil {
			t.Fatal(err)
		}
		if d := diffChroma(l, c.src, it.Tokens()); d != "" {
			t.Errorf("%s:%s", c.name, d)
		}
	}
}

// The JSON lexer reads a long run of letters outside a string in linear
// time. It once read the rest of the run again at each letter, so 64 KB
// of "0x" took 9.6 s and the 1 MB dirview allows a code page would take
// most of an hour; fixed, 1 MB takes about 0.1 s. The bound leaves room
// for a slow machine and the race detector.
func TestJSONLexesALongWordInLinearTime(t *testing.T) {
	src := strings.Repeat("0x", maxCode/2)
	start := time.Now()
	jsonTokens(src)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("1 MB of 0x took %v", d)
	}
}

// So does the Python lexer with a string of open str.format fields, whose
// keys run to a ] that may be the file's last byte or missing.
func TestPythonLexesOpenFieldsInLinearTime(t *testing.T) {
	for _, src := range []string{
		"'" + strings.Repeat("{a[", maxCode/3),
		"'" + strings.Repeat("{a[", maxCode/3) + "]",
		"'" + strings.Repeat("{a[", maxCode/6) + strings.Repeat("[x]", maxCode/6),
		"'" + strings.Repeat("{a[x][", maxCode/6),
	} {
		start := time.Now()
		pyTokens(src)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("1 MB of %.12s took %v", src, d)
		}
	}
}
