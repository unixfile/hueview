package hueview

import (
	"bytes"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// The tests' helpers, copied from dirview, whose pages the checks were
// written for.

// envPrefix starts the tests' environment variables, eg HUEVIEW_LEXCHECK.
const envPrefix = "HUEVIEW_"

// maxCode is the largest file the checks lex: 1 MB, dirview's limit for a
// code page.
const maxCode = 1 << 20

// codeLexer picks chroma's lexer by file name, which covers Makefile and
// Dockerfile as well as extensions, and falls back to plain text.
func codeLexer(name string) chroma.Lexer {
	if l := lexers.Match(path.Base(name)); l != nil {
		return l
	}
	return lexers.Fallback
}

// isText reports whether b is UTF-8 without a NUL byte.
func isText(b []byte) bool {
	return utf8.Valid(b) && bytes.IndexByte(b, 0) < 0
}

// langName is the lexer's class on the code element: its first alias, eg
// go or makefile. Plain text has none.
func langName(l chroma.Lexer) string {
	c := l.Config()
	if l == lexers.Fallback || c == nil {
		return ""
	}
	name := c.Name
	if len(c.Aliases) > 0 {
		name = c.Aliases[0]
	}
	name = strings.ToLower(name)
	if strings.ContainsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '_' || r == '-')
	}) {
		return ""
	}
	return name
}
