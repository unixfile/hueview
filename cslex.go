package hueview

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

// csSpans lexes C# as chroma's C# lexer does. Its rules live in chroma's
// lexers/embedded/c#.xml, with dot_all and ensure_nl; this follows them
// state by state, quirks included, eg a string left open takes its line's
// newline and three single quotes make a character. It departs where the C#
// compiler's parser shows chroma wrong: on strings, numbers, attributes and
// the words that are keywords in some places only; doc/speed.md lists how.
func csSpans(code string) lex {
	c := &csLexer{lex: newLex(code), s: code + "\n", prev: chroma.None, noClose: len(code) + 1}
	s := c.s
	stack := []csState{csRoot}
	for i := 0; i < len(code); {
		top := stack[len(stack)-1]
		n, ok := 0, false
		switch top {
		case csRoot:
			n, ok = c.rootStep(i, &stack)
		case csClass:
			stack = stack[:len(stack)-1]
			if e := csName(s, i); e > i {
				c.tok(chroma.NameClass, i, e)
				n = e - i
			}
			ok = true
		case csNamespace:
			if s[i] == '(' {
				stack = stack[:len(stack)-1]
				n, ok = 0, true
				break
			}
			e := i
			for {
				if f := csName(s, e); f > e {
					e = f
				} else if e < len(s) && s[e] == '.' {
					e++
				} else {
					break
				}
			}
			if e > i {
				c.tok(chroma.NameNamespace, i, e)
				stack = stack[:len(stack)-1]
				n, ok = e-i, true
			}
		}
		if !ok {
			if s[i] == '\n' && top != csRoot {
				stack = stack[:1]
				continue
			}
			_, n = runeAt(s, i)
			c.tok(chroma.Error, i, i+n)
		}
		i += n
	}
	c.clip(len(code))
	return c.lex
}

// csLexer is a lex with what the departures need to know of the code so
// far. Blanks, comments and directive lines count as no part of it.
type csLexer struct {
	lex
	s string
	// The last token: its type, or None before the first, and its place.
	prev             chroma.TokenType
	prevFrom, prevTo int
	// dirEnd is the end of the last directive's line.
	dirEnd int
	// noClose is the first place known to have no */ after it.
	noClose int
	// depth counts the open brackets.
	depth int
	// setter is the accessor with a value, eg set, that the code is in.
	setter csSetter
	// query holds from a from to the next semicolon, ordering from an
	// orderby.
	query, ordering bool
	brackets        []csBracket
}

// csSetter is an accessor's body, at a depth of brackets. One after => ends
// with its semicolon, a block with its brace.
type csSetter struct {
	in, arrow bool
	depth     int
}

// csBracket is an open [. One that may open an attribute has the start its
// token would have, others -1.
type csBracket struct{ at, start int }

// tok emits a token that is neither blank nor comment.
func (c *csLexer) tok(t chroma.TokenType, from, to int) {
	c.emit(t, from, to)
	if from >= c.dirEnd {
		c.prev, c.prevFrom, c.prevTo = t, from, to
	}
}

// commentEnd returns the end of the comment that starts at i with /*, or -1.
func (c *csLexer) commentEnd(i int) int {
	if i >= c.noClose {
		return -1
	}
	k := strings.Index(c.s[i+2:], "*/")
	if k < 0 {
		c.noClose = i
		return -1
	}
	return i + k + 4
}

// next returns the start of the first token at or after i, past blanks,
// comments and directive lines.
func (c *csLexer) next(i int) int {
	s := c.s
	for i < len(s) {
		switch rest := s[i:]; {
		case strings.HasPrefix(rest, "//"):
			i = lineEnd(s, i)
		case strings.HasPrefix(rest, "/*"):
			e := c.commentEnd(i)
			if e < 0 {
				return i
			}
			i = e
		case strings.HasPrefix(rest, "\\\n"):
			i += 2
		case rest[0] == '#' && csDirective(s, i) > i:
			i = lineEnd(s, i)
		default:
			e := spaceEnd(s, i)
			if e == i {
				return i
			}
			i = e
		}
	}
	return i
}

type csState uint8

const (
	csRoot csState = iota
	csClass
	csNamespace
)

var (
	csKeywords = setOf("as", "await", "base", "break", "by", "case", "catch", "checked", "continue", "default",
		"delegate", "do", "else", "event", "finally", "fixed", "for", "foreach", "goto", "if", "in", "init", "is",
		"let", "lock", "new", "on", "out", "params", "readonly", "ref", "return", "sizeof", "stackalloc",
		"switch", "this", "throw", "try", "typeof", "unchecked", "virtual", "void", "while", "get", "set",
		"yield", "add", "remove", "value", "ascending", "descending", "from", "group", "into", "orderby",
		"select", "where", "join", "equals")
	// Keywords in some places and names in others.
	csContextual = setOf("get", "set", "init", "add", "remove", "value", "yield", "await", "async", "partial",
		"from", "let", "join", "into", "where", "select", "group", "on", "equals", "by", "orderby", "ascending",
		"descending")
	// Words that follow an expression or a name, but start neither.
	csOperators = setOf("in", "is", "as", "switch", "with", "when", "and", "or")
	// Keywords that end an expression or a type constraint.
	csEnders       = setOf("this", "value", "default", "class", "struct", "ascending", "descending")
	csDeclarations = setOf("abstract", "async", "const", "enum", "explicit", "extern", "implicit", "internal",
		"operator", "override", "partial", "private", "protected", "public", "static", "sealed", "unsafe",
		"volatile")
	csTypes = setOf("bool", "byte", "char", "decimal", "double", "dynamic", "float", "int", "long", "object",
		"sbyte", "short", "string", "uint", "ulong", "ushort", "var")
	csDirectives = setOf("if", "endif", "else", "elif", "define", "undef", "line", "error", "warning", "region",
		"endregion", "pragma", "nullable")
)

// csName returns the end of @?[_a-zA-Z]\w* at i, or i.
func csName(s string, i int) int {
	k := i
	if k < len(s) && s[k] == '@' {
		k++
	}
	if e := identEnd(s, k); e > k {
		return e
	}
	return i
}

// csDirective matches #[ \t]*(if|endif|...)\b at i, or returns i.
func csDirective(s string, i int) int {
	k := i + 1
	for k < len(s) && (s[k] == ' ' || s[k] == '\t') {
		k++
	}
	if e := isWordEnd(s, k); csDirectives.has(s[k:e]) {
		return e
	}
	return i
}

func (c *csLexer) rootStep(i int, stack *[]csState) (int, bool) {
	s := c.s
	push := func(st csState) { *stack = append(*stack, st) }
	ch := s[i]
	if e := spaceEnd(s, i); e > i {
		c.emit(chroma.Text, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "\\\n") {
		c.emit(chroma.Text, i, i+2)
		return 2, true
	}
	if strings.HasPrefix(s[i:], "//") {
		e := i + 2
		for e < len(s) && s[e] != '\n' && s[e] != '\r' {
			e++
		}
		t := chroma.CommentSingle
		if strings.HasPrefix(s[i:], "///") {
			t = chroma.CommentSpecial
		}
		c.emit(t, i, e)
		return e - i, true
	}
	if strings.HasPrefix(s[i:], "/*") {
		if e := c.commentEnd(i); e >= 0 {
			c.emit(chroma.CommentMultiline, i, e)
			return e - i, true
		}
	}
	if strings.HasPrefix(s[i:], "..") {
		c.tok(chroma.Punctuation, i, i+2)
		return 2, true
	}
	if e := csNumber(s, i); e >= 0 {
		c.tok(chroma.LiteralNumber, i, e)
		return e - i, true
	}
	if strings.IndexByte("~!%^&*()+=|[]:;,.<>/?-{}", ch) >= 0 {
		c.punct(i)
		return 1, true
	}
	if e, _ := csString(s, i); e > i {
		c.tok(chroma.LiteralString, i, e)
		return e - i, true
	}
	if ch == '\'' {
		if e := csChar(s, i); e > i {
			c.tok(chroma.LiteralStringChar, i, e)
			return e - i, true
		}
	}
	if ch == '#' {
		if e := csDirective(s, i); e > i {
			c.emit(chroma.CommentPreproc, i, e)
			c.dirEnd = lineEnd(s, e)
			return e - i, true
		}
	}
	we := isWordEnd(s, i)
	w := s[i:we]
	if w == "extern" && !wordBefore(s, i) {
		if k := spaceEnd(s, we); k > we && strings.HasPrefix(s[k:], "alias") && !wordAt(s, k+5) {
			c.tok(chroma.Keyword, i, we)
			c.emit(chroma.Text, we, k)
			c.tok(chroma.Keyword, k, k+5)
			return k + 5 - i, true
		}
	}
	if i >= c.dirEnd && csContextual.has(w) && !c.isKeyword(w, we) {
		c.tok(chroma.Name, i, we)
		return we - i, true
	}
	if csKeywords.has(w) {
		c.tok(chroma.Keyword, i, we)
		return we - i, true
	}
	if strings.HasPrefix(s[i:], "global::") {
		c.tok(chroma.Keyword, i, i+6)
		c.tok(chroma.Punctuation, i+6, i+7)
		c.tok(chroma.Punctuation, i+7, i+8)
		return 8, true
	}
	switch {
	case csDeclarations.has(w):
		c.tok(chroma.KeywordDeclaration, i, we)
		return we - i, true
	case csTypes.has(w):
		e := we
		if e < len(s) && s[e] == '?' {
			e++
		}
		c.tok(chroma.KeywordType, i, e)
		return e - i, true
	case w == "true" || w == "false" || w == "null":
		c.tok(chroma.KeywordConstant, i, we)
		return we - i, true
	}
	switch w {
	case "class", "struct", "record", "interface", "namespace", "using":
		k := spaceEnd(s, we)
		if k == we {
			break
		}
		after := s[k:isWordEnd(s, k)]
		state := csClass
		switch w {
		case "class", "struct":
			if after == "where" {
				state = csRoot
			}
		case "record":
			if after == "class" || after == "struct" {
				state = csRoot
			} else if csName(s, k) == k || csOperators.has(after) {
				c.tok(chroma.Name, i, we)
				return we - i, true
			}
		case "using":
			state = csNamespace
			if after == "var" {
				state = csRoot
			}
		case "namespace":
			state = csNamespace
		}
		c.tok(chroma.Keyword, i, we)
		c.emit(chroma.Text, we, k)
		if w == "using" && after == "static" {
			if e := spaceEnd(s, k+len(after)); e > k+len(after) {
				c.tok(chroma.KeywordDeclaration, k, k+len(after))
				c.emit(chroma.Text, k+len(after), e)
				k = e
			}
		}
		if state != csRoot {
			push(state)
		}
		return k - i, true
	}
	if e := csName(s, i); e > i {
		c.tok(chroma.Name, i, e)
		return e - i, true
	}
	return 0, false
}

// punct emits the punctuation at i and keeps count of the brackets.
func (c *csLexer) punct(i int) {
	if i < c.dirEnd {
		c.emit(chroma.Punctuation, i, i+1)
		return
	}
	start := -1
	if c.s[i] == '[' {
		start = c.attributeStart(i)
	}
	c.tok(chroma.Punctuation, i, i+1)
	switch c.s[i] {
	case '(', '{':
		c.depth++
		return
	case '[':
		c.depth++
		c.brackets = append(c.brackets, csBracket{i, start})
		return
	case ')', '}', ']':
		c.depth = max(c.depth-1, 0)
		if c.depth < c.setter.depth {
			c.setter = csSetter{}
		}
	case ';':
		if c.setter.arrow && c.depth <= c.setter.depth {
			c.setter = csSetter{}
		}
		// No attribute holds one, so a [ still open is broken.
		c.brackets = c.brackets[:0]
		c.query, c.ordering = false, false
	default:
		return
	}
	if n := len(c.brackets) - 1; c.s[i] == ']' && n >= 0 {
		b := c.brackets[n]
		c.brackets = c.brackets[:n]
		if b.start >= 0 && c.isAttribute(b.at, i+1) {
			c.cut(b.start)
			c.tok(chroma.NameAttribute, b.start, i+1)
		}
	}
}

// cut drops the spans from at on.
func (c *csLexer) cut(at int) {
	n := len(c.spans)
	for n > 0 && c.spans[n-1].Start >= at {
		n--
	}
	c.spans = c.spans[:n]
	if n > 0 {
		c.spans[n-1].End = min(c.spans[n-1].End, at)
	}
}

// attributeStart returns where an attribute whose [ is at i starts, as
// chroma has it: at the first line that holds only blanks before the [, or
// at the [ after another attribute. It returns -1 where no attribute can
// stand, eg behind a name, where the [ opens an index.
func (c *csLexer) attributeStart(i int) int {
	switch c.prev {
	case chroma.None, chroma.NameAttribute:
	case chroma.Punctuation:
		if c.endsExpression() && c.s[c.prevFrom] != '}' {
			return -1
		}
	case chroma.Keyword:
		if c.s[c.prevFrom:c.prevTo] != "return" {
			return -1
		}
	case chroma.LiteralString:
		// Only an open string ends in a newline, and code starts anew there.
		if c.s[c.prevTo-1] != '\n' {
			return -1
		}
	default:
		return -1
	}
	w := i
	for w > 0 {
		r, n := utf8.DecodeLastRuneInString(c.s[:w])
		if !isSpace(r) {
			break
		}
		w -= n
	}
	if w == 0 {
		return 0
	}
	if k := strings.IndexByte(c.s[w:i], '\n'); k >= 0 {
		return w + k + 1
	}
	if c.prev == chroma.NameAttribute {
		return i
	}
	return -1
}

// isAttribute reports whether the brackets from at to end are an attribute
// and no list: a name comes first, and what follows could not follow an
// expression, or the name is a target, eg assembly:.
func (c *csLexer) isAttribute(at, end int) bool {
	s := c.s
	k := c.next(at + 1)
	e := csName(s, k)
	if e == k {
		return false
	}
	if e = spaceEnd(s, e); s[k] != '@' && e < len(s) && s[e] == ':' && !strings.HasPrefix(s[e:], "::") {
		return true
	}
	n := c.next(end)
	return n >= len(s) || s[n] == '[' || s[n] == '(' || s[n] == '~' || csStartsWord(s, n)
}

// csStartsWord reports whether a word that can start an expression or a
// declaration is at i.
func csStartsWord(s string, i int) bool {
	return csName(s, i) > i && !csOperators.has(s[i:isWordEnd(s, i)])
}

// endsExpression reports whether the last token can end an expression, a
// type or a constraint.
func (c *csLexer) endsExpression() bool {
	t := c.prev
	switch {
	case t == chroma.Punctuation:
		switch c.s[c.prevFrom] {
		case ')', ']', '}', '?', '!':
			return true
		case '>':
			return c.prevFrom == 0 || c.s[c.prevFrom-1] != '=' && c.s[c.prevFrom-1] != '-'
		}
		return false
	case t == chroma.Keyword:
		return csEnders.has(c.s[c.prevFrom:c.prevTo])
	}
	return t == chroma.Name || t == chroma.NameClass || t == chroma.NameNamespace || t == chroma.KeywordConstant ||
		t == chroma.KeywordType || t.InCategory(chroma.Literal)
}

// isMember reports whether the last token is a ., -> or ::, so the next word
// names a member.
func (c *csLexer) isMember() bool {
	if c.prev != chroma.Punctuation || c.prevTo-c.prevFrom != 1 {
		return false
	}
	before := byte(0)
	if c.prevFrom > 0 {
		before = c.s[c.prevFrom-1]
	}
	switch c.s[c.prevFrom] {
	case '.':
		return true
	case '>':
		return before == '-'
	case ':':
		return before == ':'
	}
	return false
}

// isKeyword reports whether w, a word of csContextual that ends at e, is a
// keyword there, and notes the accessor or query it starts.
func (c *csLexer) isKeyword(w string, e int) bool {
	if c.isMember() {
		return false
	}
	s := c.s
	n := c.next(e)
	rest := s[n:]
	ch := byte(0)
	if rest != "" {
		ch = rest[0]
	}
	word := csStartsWord(s, n)
	switch w {
	case "get", "set", "init", "add", "remove":
		if ch != '{' && ch != ';' && !strings.HasPrefix(rest, "=>") || !c.beforeAccessor() {
			return false
		}
		if w != "get" && ch != ';' {
			c.setter = csSetter{true, true, c.depth}
			if ch == '{' {
				c.setter = csSetter{true, false, c.depth + 1}
			}
		}
		return true
	case "value":
		if !c.setter.in {
			return false
		}
		// value: names an argument or a property, but not after a ?.
		named := ch == ':' && !strings.HasPrefix(rest, "::")
		return !named || c.prev != chroma.Punctuation || strings.IndexByte("(,{[", s[c.prevFrom]) < 0
	case "yield":
		after := s[n:isWordEnd(s, n)]
		return after == "return" || after == "break"
	case "await":
		return word || csStartsLiteral(s, n) || ch == '('
	case "async":
		return word || ch == '('
	case "partial":
		return word || ch == '(' && (c.prev == chroma.KeywordDeclaration || c.prev == chroma.Keyword)
	case "from":
		c.query = c.query || word
		return word
	}
	if !c.endsExpression() {
		return false
	}
	switch w {
	case "let", "join", "into":
		return word
	case "ascending", "descending":
		return c.ordering && (word || ch == ',')
	}
	if !word && !csStartsLiteral(s, n) {
		// These could also follow a name, so only a query tells.
		if !c.query || ch == 0 || strings.IndexByte("([!~+-*&.", ch) < 0 || strings.HasPrefix(rest, "!=") {
			return false
		}
	}
	c.ordering = c.ordering || w == "orderby"
	return true
}

// csStartsLiteral reports whether a string, character or number is at i.
func csStartsLiteral(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	return strings.IndexByte("\"'$@", s[i]) >= 0 || csNumber(s, i) > i
}

// beforeAccessor reports whether the last token can stand before an
// accessor, eg get.
func (c *csLexer) beforeAccessor() bool {
	switch c.prev {
	case chroma.None, chroma.NameAttribute:
		return true
	case chroma.Punctuation:
		return strings.IndexByte("{;}]", c.s[c.prevFrom]) >= 0
	case chroma.Keyword, chroma.KeywordDeclaration:
		switch c.s[c.prevFrom:c.prevTo] {
		case "public", "private", "protected", "internal", "readonly":
			return true
		}
	}
	return false
}

// csChar matches a character at i, '\\.'|'[^\\]' or one escaped by its
// number, eg '\u0041', or returns i.
func csChar(s string, i int) int {
	_, n := runeAt(s, i+1)
	e := i + 1 + n
	if n == 1 && s[i+1] == '\\' {
		_, m := runeAt(s, e)
		digits := map[byte]int{'x': 4, 'u': 4, 'U': 8}
		if want := digits[s[min(e, len(s)-1)]]; want > 0 {
			k := e + 1
			for k < len(s) && k < e+1+want && isHexRune(rune(s[k])) {
				k++
			}
			if d := k - e - 1; (d == want || d > 0 && s[e] == 'x') && k < len(s) && s[k] == '\'' {
				return k + 1
			}
		}
		e += m
	}
	if n > 0 && e < len(s) && s[e] == '\'' {
		return e + 1
	}
	return i
}

// csNumber matches a number at i as C# has it, or returns -1: digits with
// underscores, in hexadecimal and binary too, a point only before a digit,
// and every suffix.
func csNumber(s string, i int) int {
	c := s[i]
	if c == '.' {
		if e := digitsEnd(s, i+1); e == i+1 {
			return -1
		}
	} else if c < '0' || c > '9' && c < utf8.RuneSelf {
		return -1
	}
	if c == '0' && i+1 < len(s) {
		in := isHexRune
		switch s[i+1] {
		case 'b', 'B':
			in = func(r rune) bool { return r == '0' || r == '1' }
			fallthrough
		case 'x', 'X':
			k := i + 2
			for k < len(s) && s[k] == '_' {
				k++
			}
			if wordEnd(s, k, in) > k {
				return csIntSuffix(s, wordEnd(s, k, func(r rune) bool { return r == '_' || in(r) }))
			}
		}
	}
	digits := func(i int) int {
		if e := digitsEnd(s, i); e > i {
			return wordEnd(s, e, func(r rune) bool { return r == '_' || isUniDigit(r) })
		}
		return i
	}
	e, whole := i, true
	if c != '.' {
		if e = digits(i); e == i {
			return -1
		}
	}
	if e < len(s) && s[e] == '.' {
		if f := digits(e + 1); f > e+1 {
			e, whole = f, false
		}
	}
	if e < len(s) && (s[e] == 'e' || s[e] == 'E') {
		k := e + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if d := digits(k); d > k {
			e, whole = d, false
		}
	}
	if e < len(s) && strings.IndexByte("fFdDmM", s[e]) >= 0 {
		return e + 1
	}
	if whole {
		return csIntSuffix(s, e)
	}
	return e
}

// csIntSuffix matches ([uU][lL]?|[lL][uU]?)? at i.
func csIntSuffix(s string, i int) int {
	kind := func(k int) byte {
		if k < len(s) {
			switch s[k] {
			case 'u', 'U':
				return 'u'
			case 'l', 'L':
				return 'l'
			}
		}
		return 0
	}
	a := kind(i)
	if a == 0 {
		return i
	}
	if b := kind(i + 1); b != 0 && b != a {
		return i + 2
	}
	return i + 1
}
