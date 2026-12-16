package main

import (
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// lexerFor is chroma's lexer for lang; without lang, the one chroma
// matches to the file name, then the one a #! line names, then the one
// chroma's analysers pick for src.
func lexerFor(lang, name, src string) (chroma.Lexer, error) {
	if lang != "" {
		if l := lexers.Get(lang); l != nil {
			return l, nil
		}
		return nil, &fault{syscall.ENOENT, "no lexer for " + lang}
	}
	if name != "" {
		if l := lexers.Match(filepath.Base(name)); l != nil {
			return l, nil
		}
	}
	if l := shebangLexer(src); l != nil {
		return l, nil
	}
	if l := lexers.Analyse(src); l != nil {
		return l, nil
	}
	what := "the source"
	if name != "" {
		what = name
	}
	return nil, &fault{syscall.EINVAL, "cannot tell the language of " + what + "; give --lang"}
}

// interpreters names chroma's lexer for interpreters chroma does not
// know by name.
var interpreters = map[string]string{
	"node":   "javascript",
	"nodejs": "javascript",
	"bun":    "javascript",
	"deno":   "typescript",
	"dash":   "bash",
	"ash":    "bash",
	"ksh":    "bash",
	"mksh":   "bash",
}

// shebangLexer is the lexer for the interpreter src's #! line names, eg
// python for #!/usr/bin/env python3, or nil.
func shebangLexer(src string) chroma.Lexer {
	line, ok := strings.CutPrefix(src, "#!")
	if !ok {
		return nil
	}
	line, _, _ = strings.Cut(line, "\n")
	words := strings.Fields(line)
	if len(words) == 0 {
		return nil
	}
	prog := path.Base(words[0])
	if prog == "env" {
		// env's own options and VAR=value come before the program.
		prog = ""
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") && !strings.Contains(w, "=") {
				prog = path.Base(w)
				break
			}
		}
	}
	prog = strings.TrimRight(prog, "0123456789.")
	if prog == "" {
		return nil
	}
	if alias := interpreters[prog]; alias != "" {
		prog = alias
	}
	return lexers.Get(prog)
}
