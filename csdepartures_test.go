package hueview

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// The reference for C#: chroma's rules with those for strings, characters,
// numbers and declarations rewritten, then a pass over the tokens for what
// depends on the tokens around: attributes, and words that are keywords in
// some places only. It has the rules of cslex.go in another form, so that
// the comparisons check one against the other.

// csRef is chroma's C# lexer with its rules rewritten and the pass after.
type csRef struct{ chroma.Lexer }

func (l csRef) SetRegistry(r *chroma.LexerRegistry) chroma.Lexer {
	return csRef{l.Lexer.SetRegistry(r)}
}

func (l csRef) Tokenise(o *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	it, err := l.Lexer.Tokenise(o, text)
	if err != nil {
		return nil, err
	}
	return chroma.Literator(csRetype(it.Tokens())...), nil
}

// csRaw holds the dollars and quotes of the raw strings a lexer is in.
type csRaw struct{ dollars, quotes int }

// csRefRules rewrites chroma's C# rules. An interpolated string is a stack
// of states, all of one type: its text, a hole's code, a bracket in that
// code and the hole's format.
func csRefRules(r chroma.Rules) {
	str := chroma.LiteralString
	raws := func(s *chroma.LexerState) []csRaw { v, _ := s.Get("raw").([]csRaw); return v }
	reset := chroma.MutatorFunc(func(s *chroma.LexerState) error {
		s.Stack = s.Stack[:1]
		s.Set("raw", []csRaw(nil))
		return nil
	})
	pushRaw := func(state string) chroma.Mutator {
		return chroma.MutatorFunc(func(s *chroma.LexerState) error {
			d := strings.Count(s.Groups[0], "$")
			s.Set("raw", append(slices.Clone(raws(s)), csRaw{d, strings.Count(s.Groups[0], `"`)}))
			s.Stack = append(s.Stack, state)
			return nil
		})
	}
	closeRaw := chroma.MutatorFunc(func(s *chroma.LexerState) error {
		if v := raws(s); len(s.Groups[0]) >= v[len(v)-1].quotes {
			s.Set("raw", v[:len(v)-1])
			s.Stack = s.Stack[:len(s.Stack)-1]
		}
		return nil
	})
	braces := func(opens func(*chroma.LexerState, int) bool, hole string) chroma.Rule {
		return chroma.Rule{Pattern: `\{+`, Type: str, Mutator: chroma.MutatorFunc(func(s *chroma.LexerState) error {
			if opens(s, len(s.Groups[0])) {
				s.Stack = append(s.Stack, hole)
			}
			return nil
		})}
	}
	odd := func(_ *chroma.LexerState, n int) bool { return n%2 == 1 }
	enough := func(s *chroma.LexerState, n int) bool { v := raws(s); return n >= v[len(v)-1].dollars }
	rule := func(p string, m chroma.Mutator) chroma.Rule { return chroma.Rule{Pattern: p, Type: str, Mutator: m} }
	ahead := func(p string) chroma.Rule { return chroma.Rule{Pattern: `(?=` + p + `)`, Mutator: chroma.Pop(1)} }
	any := rule(`[\w\W]`, nil)
	pop := chroma.Pop(1)

	rawString := `(?>("{3,}))(?:(?=[^\S\n]*\n)[\w\W]*?|(?![^\S\n]*\n)[^\n]*?)\1"*(?:[uU]8)?`
	rawOpen := `"{3,}(?:(?=[^\S\n]*\n)[\w\W]*|[^\n]*(?:\n|\z))`
	interpolated := []chroma.Rule{
		rule(`(?:\$@|@\$)"`, chroma.Push("csverbatim")),
		rule(`\$+"{3,}(?=[^\S\n]*\n)`, pushRaw("csrawlines")),
		rule(`\$+"{3,}`, pushRaw("csrawline")),
		rule(`\$"`, chroma.Push("csline")),
	}
	r["csline"] = []chroma.Rule{rule(`\\[^\n]`, nil), rule(`"`, pop), rule(`\n`, reset), braces(odd, "cslinehole"), any}
	r["csverbatim"] = []chroma.Rule{rule(`""`, nil), rule(`"`, pop), braces(odd, "csverbatimhole"), any}
	r["csrawline"] = []chroma.Rule{rule(`"+`, closeRaw), rule(`\n`, reset), braces(enough, "csrawlinehole"), any}
	r["csrawlines"] = []chroma.Rule{rule(`"+`, closeRaw), braces(enough, "csrawlineshole"), any}
	format := map[string][]chroma.Rule{
		"csline":     {rule(`\\[^\n]`, nil), rule(`\}`, pop), ahead(`["\n]`), any},
		"csverbatim": {rule(`""`, nil), rule(`\}`, pop), ahead(`"`), any},
		"csrawline":  {rule(`\}`, pop), ahead(`["\n]`), any},
		"csrawlines": {rule(`\}`, pop), ahead(`"`), any},
	}
	code := slices.Concat([]chroma.Rule{
		rule(`//[^\n]*`, nil),
		rule(`/\*[\w\W]*?(?:\*/|\z)`, nil),
		rule(`@"(?:""|[^"])*"(?:[uU]8)?`, nil),
	}, interpolated, []chroma.Rule{
		rule(rawString, nil),
		rule(rawOpen, reset),
		rule(`"(?:\\[^\n]|[^"\\\n])*"(?:[uU]8)?`, nil),
		rule(`"(?:\\[^\n]|[^"\\\n])*\\?(?:\n|\z)`, reset),
		rule(`'(?:\\[^\n]|[^'\\\n])*'`, nil),
		rule(`'(?:\\[^\n]|[^'\\\n])*\\?(?:\n|\z)`, reset),
		rule(`[(\[{]`, chroma.Push("csbracket")),
	})
	r["csbracket"] = slices.Concat(code, []chroma.Rule{rule(`[)\]}]`, pop), any})
	for text, f := range format {
		r[text+"format"] = f
		r[text+"hole"] = slices.Concat(code, []chroma.Rule{
			rule(`\}`, pop),
			rule(`:`, chroma.Mutators(chroma.Pop(1), chroma.Push(text+"format"))),
			any,
		})
	}

	replaceRule(r, "root", `^\s*\[.*?\]`)
	replaceRule(r, "root", `\n`, chroma.Rule{Pattern: `\n`, Type: chroma.Text},
		chroma.Rule{Pattern: `\.\.`, Type: chroma.Punctuation},
		chroma.Rule{Pattern: `0[xX]_*[0-9a-fA-F][0-9a-fA-F_]*(?:[uU][lL]?|[lL][uU]?)?` +
			`|0[bB]_*[01][01_]*(?:[uU][lL]?|[lL][uU]?)?` +
			`|(?:\d[\d_]*)?\.\d[\d_]*(?:[eE][+-]?\d[\d_]*)?[fFdDmM]?` +
			`|\d[\d_]*[eE][+-]?\d[\d_]*[fFdDmM]?` +
			`|\d[\d_]*(?:[fFdDmM]|[uU][lL]?|[lL][uU]?)?`, Type: chroma.LiteralNumber})
	replaceRule(r, "root", `0[xX][0-9a-fA-F]+[Ll]?|\d[_\d]*(\.\d*)?([eE][+-]?\d+)?[flFLdD]?`)
	replaceRule(r, "root", `@"(""|[^"])*"`, rule(`@"(?:""|[^"])*"(?:[uU]8)?`, nil))
	replaceRule(r, "root", `\$@?"(""|[^"])*"`, interpolated...)
	replaceRule(r, "root", `"(\\\\|\\"|[^"\n])*["\n]`, rule(rawString, nil), rule(rawOpen, nil),
		rule(`"(?:\\[^\n]|[^"\\\n])*"(?:[uU]8)?`, nil), rule(`"(?:\\[^\n]|[^"\\\n])*\\?\n`, nil))
	replaceRule(r, "root", `'\\.'|'[^\\]'`, chroma.Rule{
		Pattern: `'\\(?:x[0-9a-fA-F]{1,4}|u[0-9a-fA-F]{4}|U[0-9a-fA-F]{8})'|'\\.'|'[^\\]'`, Type: chroma.LiteralStringChar})
	for i, k := range r["root"] {
		if strings.HasPrefix(k.Pattern, "(as|await|") {
			r["root"][i].Pattern = strings.NewReplacer("alias|", "", "thenby|", "").Replace(k.Pattern)
		}
	}
	keyword := func(p string, m chroma.Mutator) chroma.Rule {
		return chroma.Rule{Pattern: p, Type: chroma.ByGroups(chroma.Keyword, chroma.Text), Mutator: m}
	}
	replaceRule(r, "root", `(class|struct|record|interface)(\s+)`,
		keyword(`(class|struct)(\s+)(?=where\b)`, nil),
		keyword(`(record)(\s+)(?=(?:class|struct)\b)`, nil),
		keyword(`(class|struct|interface)(\s+)`, chroma.Push("class")),
		keyword(`(record)(\s+)(?=@?[_a-zA-Z])(?!(?:in|is|as|switch|with|when|and|or)\b)`, chroma.Push("class")))
	replaceRule(r, "root", `(namespace|using)(\s+)`,
		keyword(`(using)(\s+)(?=var\b)`, nil),
		chroma.Rule{Pattern: `(using)(\s+)(static)(\s+)`,
			Type:    chroma.ByGroups(chroma.Keyword, chroma.Text, chroma.KeywordDeclaration, chroma.Text),
			Mutator: chroma.Push("namespace")},
		keyword(`(namespace|using)(\s+)`, chroma.Push("namespace")))
}

const (
	csBlank = `(?:\s|\\\n|//[^\n]*|/\*(?s:.*?)\*/|#[ \t]*(?:if|endif|else|elif|define|undef|line|error|warning|region|endregion|pragma|nullable)\b[^\n]*)*`
	csNoOp  = `(?:in|is|as|switch|with|when|and|or)`
)

var (
	csBlankRE  = regexp.MustCompile(`^` + csBlank)
	csWordRE   = regexp.MustCompile(`^@?[_a-zA-Z][\p{L}\p{Nd}\p{Mn}\p{Pc}\x{200c}\x{200d}]*`)
	csNoOpRE   = regexp.MustCompile(`^` + csNoOp + `$`)
	csLitRE    = regexp.MustCompile(`^(?:["'$@]|\.?\p{Nd})`)
	csMaybeRE  = regexp.MustCompile(`^(?:[(\[~+*&.-]|!(?:[^=]|$))`)
	csTargetRE = regexp.MustCompile(`^[_a-zA-Z][\p{L}\p{Nd}\p{Mn}\p{Pc}\x{200c}\x{200d}]*[\s\v\p{Z}\x{85}]*:(?:[^:]|$)`)
)

// csAfter returns the code from the first token of s on.
func csAfter(s string) string {
	for {
		n := len(csBlankRE.FindString(s))
		if n == 0 {
			// regexp's \s is ASCII's.
			if r, m := utf8.DecodeRuneInString(s); m > 0 && isSpace(r) {
				n = m
			}
		}
		if n == 0 {
			return s
		}
		s = s[n:]
	}
}

func csWord(s string) bool {
	w := csWordRE.FindString(s)
	return w != "" && !csNoOpRE.MatchString(w)
}

// csRetype gives the tokens that depend on others their type.
func csRetype(toks []chroma.Token) []chroma.Token {
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(t.Value)
	}
	src := b.String()
	types := tokenTypes(toks, len(src))
	type last struct {
		t        chroma.TokenType
		text     string
		from, to int
	}
	prev := last{t: chroma.None}
	before := func(suffixes ...string) bool {
		return slices.ContainsFunc(suffixes, func(x string) bool { return strings.HasSuffix(src[:prev.to], x) })
	}
	expression := func() bool {
		switch {
		case prev.t == chroma.Punctuation:
			return before(")", "]", "}", "?", "!") || before(">") && !before("=>", "->")
		case prev.t == chroma.Keyword:
			return slices.Contains(strings.Fields("this value default class struct ascending descending"), prev.text)
		}
		return prev.t.InCategory(chroma.Name) && prev.t != chroma.NameAttribute || prev.t.InCategory(chroma.Literal) ||
			prev.t == chroma.KeywordConstant || prev.t == chroma.KeywordType
	}
	type bracket struct{ at, start int }
	var open []bracket
	depth, line, at := 0, 0, 0
	// The depths of a setter's body and of the semicolon that ends it.
	body, semicolon := -1, -1
	query, ordering := false, false
	keyword := func(w, rest string) bool {
		if prev.t == chroma.Punctuation && prev.text != ".." && before(".", "->", "::") {
			return false
		}
		word := csWord(rest)
		starts := word || csLitRE.MatchString(rest)
		is := func(p string) bool { return strings.HasPrefix(rest, p) }
		switch w {
		case "get", "set", "init", "add", "remove":
			ok := is("{") || is(";") || is("=>")
			switch prev.t {
			case chroma.None, chroma.NameAttribute:
			case chroma.Punctuation:
				ok = ok && before("{", ";", "}", "]")
			default:
				ok = ok && slices.Contains(strings.Fields("public private protected internal readonly"), prev.text)
			}
			if ok && w != "get" && !is(";") {
				if body, semicolon = depth, depth; is("{") {
					body, semicolon = depth+1, -1
				}
			}
			return ok
		case "value":
			return body >= 0 && !(is(":") && !is("::") && prev.t == chroma.Punctuation && before("(", ",", "{", "["))
		case "yield":
			a := csWordRE.FindString(rest)
			return a == "return" || a == "break"
		case "await":
			return starts || is("(")
		case "async":
			return word || is("(")
		case "partial":
			return word || is("(") && (prev.t == chroma.Keyword || prev.t == chroma.KeywordDeclaration)
		case "from":
			query = query || word
			return word
		case "let", "join", "into":
			return expression() && word
		case "ascending", "descending":
			return expression() && ordering && (word || is(","))
		}
		ok := expression() && (starts || query && csMaybeRE.MatchString(rest))
		ordering = ordering || ok && w == "orderby"
		return ok
	}
	contextual := strings.Fields("get set init add remove value yield await async partial from let join into where " +
		"select group on equals by orderby ascending descending")
	for _, t := range toks {
		from, to := at, at+len(t.Value)
		at = to
		if t.Type == chroma.CommentPreproc {
			line = to + strings.IndexByte(src[to:]+"\n", '\n')
			continue
		}
		if t.Type == chroma.Text || t.Type.InCategory(chroma.Comment) || from < line || from == to {
			continue
		}
		if (t.Type == chroma.Keyword || t.Type == chroma.KeywordDeclaration) && slices.Contains(contextual, t.Value) &&
			!keyword(t.Value, csAfter(src[to:])) {
			t.Type = chroma.Name
			for i := from; i < to; i++ {
				types[i] = chroma.Name
			}
		}
		was := prev
		can := was.t == chroma.None || was.t == chroma.NameAttribute || was.t == chroma.Keyword && was.text == "return" ||
			was.t == chroma.LiteralString && before("\n") ||
			was.t == chroma.Punctuation && (!expression() || before("}"))
		prev = last{t.Type, t.Value, from, to}
		if t.Type != chroma.Punctuation {
			continue
		}
		switch t.Value {
		case "(", "{":
			depth++
		case "[":
			depth++
			blank := src[len(strings.TrimRightFunc(src[:from], isSpace)):from]
			start := -1
			if k := strings.IndexByte(blank, '\n'); can && len(blank) == from {
				start = 0
			} else if can && k >= 0 {
				start = from - len(blank) + k + 1
			} else if can && was.t == chroma.NameAttribute {
				start = from
			}
			open = append(open, bracket{from, start})
		case ";":
			open, query, ordering = nil, false, false
			if depth <= semicolon {
				body, semicolon = -1, -1
			}
		case ")", "}", "]":
			depth = max(depth-1, 0)
			if depth < body {
				body, semicolon = -1, -1
			}
			if t.Value != "]" || len(open) == 0 {
				continue
			}
			o := open[len(open)-1]
			open = open[:len(open)-1]
			inner, after := csAfter(src[o.at+1:]), csAfter(src[to:])
			if o.start < 0 || !csWordRE.MatchString(inner) ||
				!csTargetRE.MatchString(inner) && after != "" && !csWord(after) && strings.IndexByte("[(~", after[0]) < 0 {
				continue
			}
			for i := o.start; i < to; i++ {
				types[i] = chroma.NameAttribute
			}
			prev = last{chroma.NameAttribute, src[o.start:to], o.start, to}
		}
	}
	var out []chroma.Token
	for i := 0; i < len(src); {
		k := i
		for k < len(src) && types[k] == types[i] {
			k++
		}
		out = append(out, chroma.Token{Type: types[i], Value: src[i:k]})
		i = k
	}
	return out
}

// The C# lexer looks ahead at words, brackets, strings and comments, and
// still reads 1 MB of any of them in linear time.
func TestCSharpLexesInLinearTime(t *testing.T) {
	for _, unit := range []string{
		"[a\n", "[a]\n", "\n[", "get/*", "/*", "get //\n", "#if get\n", "from\n#if\n", "$", "$\"{", "$\"{/*", "$$\"\"\"{{",
		"\"", "\"\"\"\n", "@\"", "@\"a\"", "'", "{", "}", "set{", "x select(", "record ", "0_",
	} {
		src := strings.Repeat(unit, maxCode/len(unit))
		start := time.Now()
		csTokens(src)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("1 MB of %q took %v", unit, d)
		} else {
			t.Logf("%q %v", unit, d)
		}
	}
	src := strings.Repeat("[a\n", maxCode/8) + strings.Repeat("]\n", maxCode/8)
	start := time.Now()
	csTokens(src)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("1 MB of nested brackets took %v", d)
	}
}
