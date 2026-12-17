package hueview

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// The comparisons with chroma compare with refLexer's lexers: chroma's,
// with the rules hueview departs on rewritten as hueview reads them. Each
// rewrite names the rule it replaces, so a chroma whose rules changed
// fails here rather than passing by chance. Go's departures are no rules
// of chroma's; depart in lexcheck_test.go accepts them.

// refLexer is the reference for chroma's lexer l.
func refLexer(l chroma.Lexer) chroma.Lexer {
	if r := refLexers()[l]; r != nil {
		return r
	}
	return l
}

// refLexers holds a reference for each of chroma's lexers, registered
// together, so the own lexers' references nest each other as hueview's
// lexers do, eg HTML's script. A lexer hueview has none of its own for
// keeps chroma's rules and its registry, as hueview hands it to chroma.
var refLexers = sync.OnceValue(func() map[chroma.Lexer]chroma.Lexer {
	reg := chroma.NewLexerRegistry()
	out := map[chroma.Lexer]chroma.Lexer{}
	for _, l := range lexers.GlobalLexerRegistry.Lexers {
		var ref chroma.Lexer = pinned{l}
		if ownLexers[l] != nil {
			ref = marked{refOwn(l)}
		}
		out[l] = reg.Register(ref)
	}
	return out
})

// pinned is a lexer that keeps its registry when another registers it.
type pinned struct{ chroma.Lexer }

func (p pinned) SetRegistry(*chroma.LexerRegistry) chroma.Lexer { return p }

// marked is a lexer that takes a byte order mark at the start of a file,
// not of a nested block, as plain text, and lexes the file after it.
type marked struct{ chroma.Lexer }

func (m marked) SetRegistry(r *chroma.LexerRegistry) chroma.Lexer {
	return marked{m.Lexer.SetRegistry(r)}
}

func (m marked) Tokenise(o *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	rest, ok := strings.CutPrefix(text, byteOrderMark)
	if !ok || o != nil && o.Nested {
		return m.Lexer.Tokenise(o, text)
	}
	it, err := m.Lexer.Tokenise(o, rest)
	if err != nil {
		return nil, err
	}
	return chroma.Concaterator(chroma.Literator(chroma.Token{Type: chroma.Text, Value: byteOrderMark}), it), nil
}

// refOwn copies chroma's lexer l with its rules rewritten.
func refOwn(l chroma.Lexer) chroma.Lexer {
	rl, ok := l.(*chroma.RegexLexer)
	if !ok {
		// Markdown's lexer wraps its rules to split off front matter.
		v := reflect.ValueOf(l).Elem()
		inner := v.Field(0).Interface().(*chroma.RegexLexer)
		w := reflect.New(v.Type())
		w.Elem().Field(0).Set(reflect.ValueOf(refOwn(inner)))
		return w.Interface().(chroma.Lexer)
	}
	rules, err := rl.Rules()
	if err != nil {
		panic(err)
	}
	rules = rules.Clone()
	if p := refRewrites[rl.Config().Name]; p != nil {
		p(rules)
	}
	ref := chroma.MustNewLexer(rl.Config(), func() chroma.Rules { return rules })
	if rl.Config().Name == "C#" {
		return csRef{ref}
	}
	return ref
}

// replaceRule puts with in place of the rule of state whose pattern is
// old.
func replaceRule(rules chroma.Rules, state, old string, with ...chroma.Rule) {
	for i, r := range rules[state] {
		if r.Pattern == old {
			rules[state] = append(rules[state][:i:i], append(with, rules[state][i+1:]...)...)
			return
		}
	}
	panic(fmt.Sprintf("no rule %s in state %s", old, state))
}

// chroma's rules for strings in double and single quotes.
const (
	chromaDQ = `"(\\\\|\\"|[^"])*"`
	chromaSQ = `'(\\\\|\\'|[^'])*'`
)

// lineStringRules are the rules for a string with quote q that ends at
// its line, as lineString reads it: closed, then open up to the line end.
func lineStringRules(q string, escapedLF bool, t chroma.Emitter, closed, open chroma.Mutator) []chroma.Rule {
	// A backslash at the end of the line is the string's last byte, or
	// with escapedLF only at the end of the source.
	esc, end := `\\[^\n]`, `\\?(?=\n|\z)`
	if escapedLF {
		esc, end = `\\[\w\W]`, `(?:(?=\n)|\\?\z)`
	}
	body := q + `(?:` + esc + `|[^` + q + `\\\n])*`
	return []chroma.Rule{
		{Pattern: body + q, Type: t, Mutator: closed},
		{Pattern: body + end, Type: t, Mutator: open},
	}
}

// replaceStrings rewrites a state's two string rules to end at the line.
func replaceStrings(rules chroma.Rules, state string, escapedLF bool) {
	replaceRule(rules, state, chromaDQ, lineStringRules(`"`, escapedLF, chroma.LiteralStringDouble, nil, nil)...)
	replaceRule(rules, state, chromaSQ, lineStringRules(`'`, escapedLF, chroma.LiteralStringSingle, nil, nil)...)
}

// popIf pops depth states when ok accepts the text the rule matched.
func popIf(depth int, ok func(string) bool) chroma.Mutator {
	return chroma.MutatorFunc(func(s *chroma.LexerState) error {
		if ok(s.Groups[0]) {
			s.Stack = s.Stack[:len(s.Stack)-depth]
		}
		return nil
	})
}

// endsWith reports whether a string's text ends in c before any blanks.
func endsWith(c string) func(string) bool {
	return func(s string) bool { return strings.HasSuffix(strings.TrimRight(s, " \t"), c) }
}

// The XML subset's items, for the lookahead that the whole DOCTYPE closes.
const (
	xmlDoctypeHead = `<!DOCTYPE\s(?>"[^"]*"|'[^']*'|[^"'\[<>])*\[`
	xmlDecl        = `<!(?>"[^"]*"|'[^']*'|[^"'>])*>`
	xmlSubsetItem  = `(?><!--[\w\W]*?-->|<\?[\w\W]*?\?>|<!(?!--)(?>"[^"]*"|'[^']*'|[^"'>])*>|[^\]<>])`
)

// refRewrites rewrites the rules of each lexer, by chroma's name for it.
var refRewrites = map[string]func(chroma.Rules){
	"C#":         csRefRules,
	"JavaScript": func(r chroma.Rules) { replaceStrings(r, "root", true) },
	"TypeScript": func(r chroma.Rules) {
		replaceStrings(r, "root", true)
		replaceStrings(r, "tag", true)
	},
	"JSON": func(r chroma.Rules) {
		replaceRule(r, "simplevalue", chromaDQ, lineStringRules(`"`, true, chroma.LiteralStringDouble, nil, nil)...)
		replaceRule(r, "objectvalue", chromaDQ,
			lineStringRules(`"`, true, chroma.NameTag, chroma.Push("objectattribute"), nil)...)
		open := lineStringRules(`"`, true, chroma.LiteralStringDouble, nil, popIf(1, endsWith(",")))[1]
		r["objectattribute"] = append([]chroma.Rule{open}, r["objectattribute"]...)
	},
	"TOML": func(r chroma.Rules) {
		replaceRule(r, "root", chromaDQ, append([]chroma.Rule{
			{Pattern: `"""(?:\\[\w\W]?|(?!""")[^\\])*(?:"""(?:"{0,2})|\z)`, Type: chroma.LiteralStringDouble},
		}, lineStringRules(`"`, false, chroma.LiteralStringDouble, nil, nil)...)...)
		sq := lineStringRules(`'`, false, chroma.LiteralStringSingle, nil, nil)
		replaceRule(r, "root", chromaSQ,
			chroma.Rule{Pattern: `'''(?:(?!''')[\w\W])*(?:'''(?:'{0,2})|\z)`, Type: chroma.LiteralStringSingle},
			sq[0],
			chroma.Rule{Pattern: `'[^\n]*'`, Type: chroma.LiteralStringSingle},
			sq[1])
	},
	"Java": func(r chroma.Rules) {
		replaceRule(r, "root", `"""\n`,
			chroma.Rule{Pattern: `"""[ \t\f]*\n`, Type: chroma.LiteralString, Mutator: chroma.Push("multiline_string")})
		replaceRule(r, "multiline_string", `"`,
			chroma.Rule{Pattern: `"`, Type: chroma.LiteralString},
			chroma.Rule{Pattern: `\n`, Type: chroma.LiteralString})
		replaceRule(r, "string", `[^\\"]+`,
			chroma.Rule{Pattern: `(?=\n)`, Mutator: chroma.Pop(1)},
			chroma.Rule{Pattern: `[^\\"\n]+`, Type: chroma.LiteralString})
	},
	"Lua": func(r chroma.Rules) {
		for _, c := range []struct {
			state, q string
			t        chroma.TokenType
		}{{"sqs", "'", chroma.LiteralStringSingle}, {"dqs", `"`, chroma.LiteralStringDouble}} {
			replaceRule(r, c.state, `[^\\`+c.q+`]+`,
				chroma.Rule{Pattern: `[^\\` + c.q + `\n]+`, Type: c.t},
				chroma.Rule{Pattern: `(?=\n)`, Mutator: chroma.Pop(1)})
		}
	},
	"CSS": func(r chroma.Rules) {
		// An open string that took its line's ; ends what the ; ends.
		semi := chroma.MutatorFunc(func(s *chroma.LexerState) error {
			if !endsWith(";")(s.Groups[0]) {
				return nil
			}
			for len(s.Stack) > 1 {
				if t := s.Stack[len(s.Stack)-1]; t != "function-start" && t != "atparenthesis" {
					break
				}
				s.Stack = s.Stack[:len(s.Stack)-1]
			}
			if t := s.Stack[len(s.Stack)-1]; t == "value-start" || t == "atrule" {
				s.Stack = s.Stack[:len(s.Stack)-1]
			}
			return nil
		})
		for _, state := range []string{"atparenthesis", "basics", "value-start", "function-start"} {
			replaceRule(r, state, chromaDQ, lineStringRules(`"`, true, chroma.LiteralStringDouble, nil, semi)...)
			replaceRule(r, state, chromaSQ, lineStringRules(`'`, true, chroma.LiteralStringSingle, nil, semi)...)
		}
	},
	"markdown": func(r chroma.Rules) {
		fence := chroma.Rule{
			Pattern: "^(```(?>[ \\t]*))((?>[\\w#+.-]*))((?>[^`\\n]*)\\n)([\\w\\W]*?)(^```$)",
			Type:    chroma.UsingByGroup(2, 4, chroma.String, chroma.String, chroma.String, chroma.Text, chroma.String),
		}
		replaceRule(r, "root", "^(```\\n)([\\w\\W]*?)(^```$)", fence)
		replaceRule(r, "root", "^(```)(\\w+)(\\n)([\\w\\W]*?)(^```$)")
	},
	"XML": func(r chroma.Rules) {
		// root takes the first <!DOCTYPE and moves to body, which holds
		// chroma's root rules.
		r["body"] = r["root"]
		r["root"] = []chroma.Rule{
			{Pattern: `(?=` + xmlDoctypeHead + xmlSubsetItem + `*\]\s*>)`, Mutator: chroma.Push("body", "doctype")},
			{Pattern: `(?=<!DOCTYPE)`, Mutator: chroma.Push("body")},
			chroma.Include("body"),
		}
		r["doctype"] = []chroma.Rule{
			{Pattern: xmlDoctypeHead, Type: chroma.CommentPreproc},
			{Pattern: `<!--[\w\W]*?-->`, Type: chroma.Comment},
			{Pattern: `<\?[\w\W]*?\?>`, Type: chroma.CommentPreproc},
			{Pattern: xmlDecl, Type: chroma.CommentPreproc},
			{Pattern: `[^\]<>]+`, Type: chroma.CommentPreproc},
			{Pattern: `\]\s*>`, Type: chroma.CommentPreproc, Mutator: chroma.Pop(1)},
		}
	},
}

// Every own lexer gives a byte order mark plain text and the rest of the
// file the tokens it has without the mark. A mark further on is no start.
func TestByteOrderMark(t *testing.T) {
	for l := range ownLexers {
		name := langName(l)
		for _, src := range []string{"", "x", "# a\n", "[a]\n", "\r\n x = \"a\"\r\n"} {
			_, plain, _ := Spans(l, src)
			code, got, _ := Spans(l, byteOrderMark+src)
			want := lex{src: code}
			want.emit(chroma.Text, 0, len(byteOrderMark))
			for _, sp := range plain {
				want.emit(sp.Type, sp.Start+len(byteOrderMark), sp.End+len(byteOrderMark))
			}
			if !slices.Equal(got, want.spans) {
				t.Errorf("%s %q: spans %v, want %v", name, src, got, want.spans)
			}
			if code != byteOrderMark+ensureLF(src) {
				t.Errorf("%s %q: source %q", name, src, code)
			}
			it, err := Lexer(l).Tokenise(nil, byteOrderMark+src)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(it.Tokens(), want.tokens()) {
				t.Errorf("%s %q: Lexer gives other tokens than Spans", name, src)
			}
		}
	}
	toks := Tokens(codeLexer("a.java"), "int a;\n"+byteOrderMark)
	if last := toks[len(toks)-1]; last.Type != chroma.Error {
		t.Errorf("a mark at the end of a file has %v, want chroma's Error", last.Type)
	}
}

// Each listed departure: hueview lexes the source as the reference does,
// chroma lexes it otherwise, and the span named gets the type named.
func TestListedDepartures(t *testing.T) {
	for _, c := range []struct {
		name, src, span string
		want            chroma.TokenType
		// chromaToo marks a case chroma gets right by chance, which
		// hueview's departure must keep.
		chromaToo bool
	}{
		// A fence with more than a word after its backticks.
		{"a.md", "```rust,ignore\nfn main() {}\n```\n\nCall `main` to start. This prose is plain.\n\n```console\n$ cargo run\n```\n",
			" to start. This prose is plain.", chroma.Text, false},
		{"a.md", "``` css interactive-example\na { color: red }\n```\n", "color", chroma.Keyword, false},
		{"a.md", "```c++\nint x;\n```\n", "int", chroma.KeywordType, false},
		{"a.md", "```{.unknown}\nx\n```\n", "x\n", chroma.Text, false},
		// A DOCTYPE with an internal subset.
		{"a.xml", "<!DOCTYPE r [ <!ENTITY e \"x>\"> <!-- c --> ]>\n<r/>\n", "]>", chroma.CommentPreproc, false},
		{"a.xml", "<!DOCTYPE r [ <!-- c --> <!ENTITY e \"x\"> ]>\n<r/>\n", "<!-- c -->", chroma.Comment, false},
		// A string left open ends at its line.
		{"a.js", "let a = 'b;\nvar c = 1;\n'd'\n", "var", chroma.KeywordDeclaration, false},
		{"a.ts", "let a = \"b;\nvar c = 1;\n\"d\"\n", "var", chroma.KeywordDeclaration, false},
		{"a.java", "String a = \"b;\nint c = 1;\n\"d\";\n", "int", chroma.KeywordType, false},
		{"a.java", "String a = \"\"\"  \n  b\n  \"\"\";\n", "  b\n  ", chroma.LiteralString, true},
		{"a.lua", "local a = 'b\nreturn 1\n'd'\n", "return", chroma.KeywordReserved, false},
		{"a.toml", "a = \"b\nc = 1\nd = \"e\"\n", "c", chroma.NameOther, false},
		{"a.toml", "a = \"\"\"\nb \"c\" d\n\"\"\"\ne = 1\n", "b \"c\" d", chroma.LiteralStringDouble, false},
		{"a.toml", "a = 'C:\\' # c\nb = 'x'\n", "# c", chroma.Comment, false},
		{"a.json", "{\"a\": \"b,\n \"c\": 1,\n \"d\": \"e\"}\n", "\"c\"", chroma.NameTag, false},
		{"a.json", "{\"a,\n \"c\": 1}\n", "\"c\"", chroma.NameTag, false},
		{"a.css", "a { content: \"b;\n  color: red;\n}\n", "color", chroma.Keyword, false},
		{"a.css", "a { src: format(\"woff);\n  color: red;\n}\n", "color", chroma.Keyword, false},
		// A byte order mark at the start of a file.
		{"a.cs", "\ufeff[A]\nclass C { }\n", "\ufeff", chroma.Text, false},
		{"a.cs", "\ufeff[A]\nclass C { }\n", "[A]", chroma.NameAttribute, false},
		{"a.java", "\ufeffint a;\n", "\ufeff", chroma.Text, false},
		{"a.sh", "\ufeff#!/bin/sh\n", "#!/bin/sh\n", chroma.CommentPreproc, false},
		{"a.md", "\ufeff# A\n", "# A\n", chroma.GenericHeading, false},
		// C#'s strings and characters.
		{"a.cs", "var s = \"\"\"\n  a \"b\" c\n  \"\"\";\n", "  a \"b\" c\n", chroma.LiteralString, false},
		{"a.cs", "var s = \"\"\"\"a \"\"\" c\"\"\"\"u8;\n", "c\"\"\"\"u8", chroma.LiteralString, false},
		{"a.cs", "var s = $$\"\"\"{\"a\": {{x}}}\"\"\";\n", "{\"a\": {{x}}}", chroma.LiteralString, false},
		{"a.cs", "var s = $\"a \\\"b\\\" {x}\";\n", "b", chroma.LiteralString, false},
		{"a.cs", "var s = $\"{d[\"a\"]} b\";\n", "[\"a\"]", chroma.LiteralString, false},
		{"a.cs", "var s = @$\"a\\\";\nint b;\n", "a\\\"", chroma.LiteralString, false},
		{"a.cs", "var s = $\"a {b\";\nint c;\n", "int", chroma.KeywordType, true},
		{"a.cs", "var s = \"a\"u8;\n", "u8", chroma.LiteralString, false},
		{"a.cs", "var c = '\\u0041';\n", "u0041", chroma.LiteralStringChar, false},
		// C#'s numbers.
		{"a.cs", "x = 1_0.5m;\n", "1_0.5m", chroma.LiteralNumber, false},
		{"a.cs", "x = 10UL;\n", "10UL", chroma.LiteralNumber, false},
		{"a.cs", "x = 0xFF_FFu;\n", "0xFF_FFu", chroma.LiteralNumber, false},
		{"a.cs", "x = 0b1010_0101;\n", "0b1010_0101", chroma.LiteralNumber, false},
		{"a.cs", "x = a[1..5];\n", "..", chroma.Punctuation, false},
		{"a.cs", "x = .5;\n", ".5", chroma.LiteralNumber, false},
		// C#'s attributes, and lists that are none.
		{"a.cs", "F(\n    [a, b],\n    c);\n", "a", chroma.Name, false},
		{"a.cs", "[A(\"]\")]\nclass C { }\n", "[A(\"]\")]", chroma.NameAttribute, false},
		{"a.cs", "[A] [B]\nclass C { }\n", "[B]", chroma.NameAttribute, false},
		{"a.cs", "[assembly: A]\n", "[assembly: A]", chroma.NameAttribute, true},
		// C#'s declarations.
		{"a.cs", "using var f = F();\n", "var", chroma.KeywordType, false},
		{"a.cs", "using static System.Math;\n", "System.Math", chroma.NameNamespace, false},
		{"a.cs", "record struct P(int X);\n", "P", chroma.NameClass, false},
		{"a.cs", "  : class\n  where U : new() { }\n", "where", chroma.Keyword, false},
		// Words that are keywords in C# in some places only.
		{"a.cs", "var value = 1;\n", "value", chroma.Name, false},
		{"a.cs", "int P { set { x = value; } }\n", "value", chroma.Keyword, true},
		{"a.cs", "int P { set => x = F(a) + value; }\n", "value", chroma.Keyword, true},
		{"a.cs", "foreach (var group in x) { }\n", "group", chroma.Name, false},
		{"a.cs", "var q = from x in y group x by x.Z;\n", "group", chroma.Keyword, true},
		{"a.cs", "F(from, to);\n", "from", chroma.Name, false},
		{"a.cs", "set.Add(1);\n", "set", chroma.Name, false},
		{"a.cs", "if (record is null) { }\n", "record", chroma.Name, false},
	} {
		l := codeLexer(c.name)
		toks := Tokens(l, c.src)
		ref, err := chroma.Coalesce(refLexer(l)).Tokenise(nil, c.src)
		if err != nil {
			t.Fatal(err)
		}
		if d := diffChroma(l, c.src, ref.Tokens()); d != "" {
			t.Errorf("%s %q: differs from the reference:%s", c.name, c.src, d)
		}
		if d := diffChroma(l, c.src, chromaTokens(t, l, c.src)); d == "" && !c.chromaToo {
			t.Errorf("%s %q: chroma lexes it as hueview does now; drop the departure", c.name, c.src)
		}
		var got []chroma.TokenType
		at := 0
		for _, tok := range toks {
			from, to := at, at+len(tok.Value)
			at = to
			if k := strings.Index(c.src, c.span); k >= 0 && from < k+len(c.span) && to > k {
				got = append(got, tok.Type)
			}
		}
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s %q: %q has %v, want %v", c.name, c.src, c.span, got, c.want)
		}
	}
}
