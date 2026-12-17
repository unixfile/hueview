package hueview

import (
	"go/scanner"
	"go/token"
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// goSpans lexes Go with the standard library's scanner, about 150 times
// faster than chroma's regular expressions. It types tokens as chroma's Go
// lexer does, so the colours stay the same. Unlike the other lexers it
// keeps neighbours of one type apart, as chroma's Go lexer does.
func goSpans(code string) lex {
	src := []byte(code)
	var s scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(src))
	s.Init(file, src, nil, scanner.ScanComments)

	type lexeme struct {
		start, end int
		tok        token.Token
		lit        string
	}
	// scan returns the next lexeme. A name's type depends on the lexeme
	// after it, so the loop below looks one ahead.
	scan := func() (lexeme, bool) {
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				return lexeme{}, false
			}
			// The scanner inserts a semicolon at a line's end; it has no text.
			if tok == token.SEMICOLON && lit != ";" {
				continue
			}
			start := file.Offset(pos)
			text := lit
			if text == "" {
				text = tok.String()
			}
			// Comments and raw strings come without carriage returns, so
			// their end is found in the source, not from the literal's
			// length.
			end := min(start+len(text), len(src))
			if tok == token.COMMENT || tok == token.STRING && strings.HasPrefix(lit, "`") {
				end = rawEnd(code, start, tok)
			}
			return lexeme{start, end, tok, code[start:end]}, true
		}
	}

	// Go source runs about one token to three bytes, spaces included.
	out := make([]Span, 0, len(code)/3+16)
	last := 0
	if strings.HasPrefix(code, "\ufeff") {
		// The scanner skips a byte order mark; chroma has no rule for it.
		last = len("\ufeff")
		out = append(out, Span{chroma.Error, 0, last})
	}
	for l, ok := scan(); ok; {
		next, more := scan()
		if l.start >= last {
			if l.start > last {
				out = append(out, Span{chroma.TextWhitespace, last, l.start})
			}
			paren := more && next.tok == token.LPAREN
			tight := paren && next.start == l.end
			if l.tok == token.STRING && len(l.lit) > 1 && l.lit[0] == '`' && l.lit[len(l.lit)-1] == '`' && strings.Contains(l.lit, "{{") {
				x := lex{src: code, spans: out}
				goRaw(&x, l.start, l.end)
				out = x.spans
			} else {
				out = append(out, Span{goType(l.tok, l.lit, paren, tight), l.start, l.end})
			}
			last = l.end
		}
		l, ok = next, more
	}
	if last < len(code) {
		out = append(out, Span{chroma.TextWhitespace, last, len(code)})
	}
	return lex{src: code, spans: out}
}

// rawEnd finds the end of a comment or raw string that starts at start.
// It slices code rather than converting the source's bytes, which would
// copy the rest of the file for each comment.
func rawEnd(code string, start int, tok token.Token) int {
	rest := code[start:]
	var close string
	var from int
	switch {
	case tok == token.STRING:
		close, from = "`", 1
	case strings.HasPrefix(rest, "/*"):
		close, from = "*/", 2
	default:
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			return start + i
		}
		return len(code)
	}
	if i := strings.Index(rest[from:], close); i >= 0 {
		return start + from + i + len(close)
	}
	return len(code)
}

var goBuiltinFuncs = setOf("uint", "uint8", "uint16", "uint32", "uint64", "int", "int8", "int16", "int32", "int64",
	"float", "float32", "float64", "complex64", "complex128", "byte", "rune", "string", "bool", "error", "uintptr",
	"print", "println", "panic", "recover", "close", "complex", "real", "imag", "len", "cap", "append", "copy",
	"delete", "new", "make", "clear", "min", "max")

var goBuiltinTypes = setOf("uint", "uint8", "uint16", "uint32", "uint64", "int", "int8", "int16", "int32", "int64",
	"float", "float32", "float64", "complex64", "complex128", "byte", "rune", "string", "bool", "error", "uintptr", "any")

// goFixed holds the type of each keyword and operator, and 0 for other
// tokens. Chroma has no rule for ^=, so its two characters are punctuation,
// as most single ones are.
var goFixed = func() (t [token.TILDE + 1]chroma.TokenType) {
	for i := range t {
		tok := token.Token(i)
		s := tok.String()
		switch {
		case tok == token.IMPORT, tok == token.PACKAGE:
			t[i] = chroma.KeywordNamespace
		case tok == token.VAR, tok == token.FUNC, tok == token.STRUCT, tok == token.MAP, tok == token.CHAN,
			tok == token.TYPE, tok == token.INTERFACE, tok == token.CONST:
			t[i] = chroma.KeywordDeclaration
		case tok.IsKeyword():
			t[i] = chroma.Keyword
		case s == "^=", tok.IsOperator() && len(s) == 1 && !strings.Contains("+-*/%&", s):
			t[i] = chroma.Punctuation
		case tok.IsOperator():
			t[i] = chroma.Operator
		}
	}
	return t
}()

// goType follows chroma's Go rules: a name before ( is a function, or a
// builtin when the ( follows at once.
func goType(tok token.Token, lit string, paren, tight bool) chroma.TokenType {
	if t := goFixed[tok]; t != 0 {
		return t
	}
	switch {
	case tok == token.COMMENT:
		if strings.HasPrefix(lit, "/*") {
			return chroma.CommentMultiline
		}
		if r, _ := runeAt(lit, 2); len(lit) > 2 && !isSpace(r) {
			return chroma.CommentPreproc
		}
		return chroma.CommentSingle
	case tok == token.IDENT:
		switch {
		case lit == "true" || lit == "false" || lit == "iota" || lit == "nil":
			return chroma.KeywordConstant
		case tight && goBuiltinFuncs.has(lit):
			return chroma.NameBuiltin
		case goBuiltinTypes.has(lit):
			return chroma.KeywordType
		case paren:
			return chroma.NameFunction
		}
		return chroma.NameOther
	case tok == token.CHAR:
		return chroma.LiteralStringChar
	case tok == token.STRING:
		return chroma.LiteralString
	case tok == token.FLOAT:
		return chroma.LiteralNumberFloat
	case tok == token.IMAG:
		return chroma.LiteralNumber
	case tok == token.INT:
		lower := strings.ToLower(lit)
		switch {
		case strings.HasPrefix(lower, "0x"):
			return chroma.LiteralNumberHex
		case strings.HasPrefix(lower, "0b"):
			return chroma.LiteralNumberBin
		case strings.HasPrefix(lower, "0o"), len(lit) > 1 && lit[0] == '0' && !strings.ContainsAny(lit, "89"):
			return chroma.LiteralNumberOct
		}
		return chroma.LiteralNumberInteger
	}
	if r, _ := runeAt(lit, 0); isSpace(r) {
		// Chroma takes spaces Go has no place for, eg a no-break space.
		return chroma.TextWhitespace
	}
	return chroma.Error
}
