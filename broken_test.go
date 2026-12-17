package hueview

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
)

// A lexer meets broken code whenever someone is in the middle of an edit.
// These tests cut a piece out of a clean source and compare its colours
// with the clean ones: before the cut they hold, after it they recover.

// damage is one cut: src[from:to] goes away.
type damage struct {
	kind     string
	from, to int
}

// damageKinds are the cuts damages makes: a whole line, a bracket in code
// and a string's closing quote.
var damageKinds = []string{"line", "bracket", "quote"}

// damages picks up to n cuts of each kind, spread evenly over src, whose
// bytes have the token types typ.
func damages(src string, typ []chroma.TokenType, n int) []damage {
	sites := map[string][]damage{}
	add := func(kind string, from, to int) { sites[kind] = append(sites[kind], damage{kind, from, to}) }
	at := 0
	for _, line := range strings.SplitAfter(src, "\n") {
		if strings.TrimSpace(line) != "" {
			add("line", at, at+len(line))
		}
		at += len(line)
	}
	for i := range len(src) {
		switch src[i] {
		case '(', ')', '[', ']', '{', '}':
			if !isQuoted(typ[i]) {
				add("bracket", i, i+1)
			}
		case '"', '\'', '`':
			if i > 0 && isString(typ[i-1]) && isString(typ[i]) && (i+1 == len(src) || !isString(typ[i+1])) {
				add("quote", i, i+1)
			}
		}
	}
	var out []damage
	for _, k := range damageKinds {
		s := sites[k]
		m := min(n, len(s))
		for j := range m {
			out = append(out, s[(2*j+1)*len(s)/(2*m)])
		}
	}
	return out
}

func isString(t chroma.TokenType) bool { return t.InSubCategory(chroma.LiteralString) }

func isQuoted(t chroma.TokenType) bool { return isString(t) || t.InCategory(chroma.Comment) }

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

// typesOf gives each byte of src the type of its token.
func typesOf(own func(string) lex, src string) []chroma.TokenType {
	out := make([]chroma.TokenType, len(src))
	for _, sp := range own(src).spans {
		for i := sp.Start; i < sp.End; i++ {
			out[i] = sp.Type
		}
	}
	return out
}

// spread lexes src without d and counts the lines whose colours change,
// against clean, the types of src. back counts from the cut's line up to
// the first change, and leaves out a change that starts in the string or
// comment the cut is in. after counts from the cut down to the last
// change; 1 is the cut's own line. Spaces show no colour and don't count.
func spread(own func(string) lex, src string, clean []chroma.TokenType, d damage) (back, after int) {
	broken := typesOf(own, src[:d.from]+src[d.to:])
	for i := range d.from {
		if clean[i] == broken[i] || isBlank(src[i]) {
			continue
		}
		for k := i; k < d.from; k++ {
			if !isQuoted(clean[k]) && !isBlank(src[k]) {
				back = strings.Count(src[i:d.from], "\n")
				break
			}
		}
		break
	}
	for i := len(src) - 1; i >= d.to; i-- {
		if clean[i] != broken[i-(d.to-d.from)] && !isBlank(src[i]) {
			after = 1 + strings.Count(src[d.to:i], "\n")
			break
		}
	}
	return back, after
}

// brokenSpread is how many lines change colour, at worst, when a sample in
// testdata/broken loses any one line, bracket or closing quote.
type brokenSpread struct{ back, line, bracket, quote int }

// brokenSamples holds each sample's spread. A change that raises a number
// makes broken code look worse; one that lowers it updates the number.
var brokenSamples = map[string]brokenSpread{
	"Dockerfile": {0, 1, 1, 2},
	"Makefile":   {0, 0, 1, 2},
	"a.c":        {0, 9, 1, 1},
	"a.cpp":      {0, 0, 2, 1},
	"a.cs":       {0, 0, 2, 1},
	"a.css":      {0, 4, 5, 11},
	"a.go":       {0, 7, 0, 7},
	"a.html":     {0, 0, 1, 8},
	"a.java":     {0, 0, 1, 10},
	"a.js":       {0, 0, 1, 9},
	"a.json":     {0, 9, 10, 7},
	"a.kt":       {0, 0, 1, 1},
	"a.lua":      {0, 1, 1, 12},
	// A fence whose closing line goes loses its colours from the top.
	"a.md":   {2, 6, 1, 12},
	"a.nix":  {0, 7, 5, 10},
	"a.php":  {0, 1, 1, 8},
	"a.py":   {0, 9, 1, 9},
	"a.rb":   {0, 0, 1, 8},
	"a.rs":   {0, 0, 3, 7},
	"a.sh":   {0, 0, 4, 8},
	"a.sql":  {0, 0, 1, 6},
	"a.toml": {0, 2, 0, 13},
	"a.ts":   {0, 0, 1, 9},
	"a.xml":  {0, 0, 0, 3},
	"a.yaml": {0, 2, 0, 4},
}

// Every own lexer keeps the colours above a cut and recovers below it
// within the lines brokenSamples allows.
func TestBrokenCode(t *testing.T) {
	seen := map[chroma.Lexer]bool{}
	files, err := os.ReadDir("testdata/broken")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		l := codeLexer(f.Name())
		own := ownLexers[l]
		if own == nil {
			t.Errorf("%s: no own lexer", f.Name())
			continue
		}
		seen[l] = true
		b, err := os.ReadFile(filepath.Join("testdata/broken", f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		clean := typesOf(own, src)
		var got brokenSpread
		worst := map[string]damage{}
		for _, d := range damages(src, clean, len(src)) {
			back, after := spread(own, src, clean, d)
			raise := func(key string, p *int, v int) {
				if v > *p {
					*p, worst[key] = v, d
				}
			}
			raise("back", &got.back, back)
			raise(d.kind, map[string]*int{"line": &got.line, "bracket": &got.bracket, "quote": &got.quote}[d.kind], after)
		}
		if want := brokenSamples[f.Name()]; got != want {
			t.Errorf("%s: spread %+v, want %+v", f.Name(), got, want)
			for k, d := range worst {
				t.Logf("  %s: line %d without %q", k, 1+strings.Count(src[:d.from], "\n"), src[d.from:d.to])
			}
		}
	}
	for l := range ownLexers {
		if !seen[l] {
			t.Errorf("%s: no sample in testdata/broken", langName(l))
		}
	}
}

// TestBrokenCorpus reports how far damage spreads in the files and
// directories HUEVIEW_BROKEN names, four cuts of each kind a file; without
// it the test is skipped. It judges nothing: how far an open string runs
// depends on the language as well as the lexer.
func TestBrokenCorpus(t *testing.T) {
	roots := strings.Fields(os.Getenv(envPrefix + "BROKEN"))
	if len(roots) == 0 {
		t.Skip("set " + envPrefix + "BROKEN to files or directories to damage")
	}
	type tally struct {
		back  int
		after []int
	}
	tallies := map[string]*tally{}
	for _, root := range roots {
		filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || !e.Type().IsRegular() {
				return nil
			}
			l := codeLexer(p)
			own := ownLexers[l]
			if own == nil {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil || len(b) > maxCode || !isText(b) {
				return nil
			}
			src := ensureLF(string(b))
			clean := typesOf(own, src)
			for _, d := range damages(src, clean, 4) {
				back, after := spread(own, src, clean, d)
				k := langName(l) + " " + d.kind
				tl := tallies[k]
				if tl == nil {
					tl = &tally{}
					tallies[k] = tl
				}
				if back > 0 {
					tl.back++
				}
				tl.after = append(tl.after, after)
			}
			return nil
		})
	}
	names := make([]string, 0, len(tallies))
	for n := range tallies {
		names = append(names, n)
	}
	sort.Strings(names)
	t.Logf("%-18s %6s %6s %6s %6s %6s", "lines changed", "cuts", "back", "median", "90%", "most")
	for _, n := range names {
		a := tallies[n].after
		slices.Sort(a)
		t.Logf("%-18s %6d %6d %6d %6d %6d", n, len(a), tallies[n].back, a[len(a)/2], a[len(a)*9/10], a[len(a)-1])
	}
}
