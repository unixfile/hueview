package main

import (
	"path/filepath"
	"syscall"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// lexerFor is chroma's lexer for lang; without lang, the one chroma
// matches to the file name, then the one its analysers pick for src.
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
	if l := lexers.Analyse(src); l != nil {
		return l, nil
	}
	what := "the source"
	if name != "" {
		what = name
	}
	return nil, &fault{syscall.EINVAL, "cannot tell the language of " + what + "; give --lang"}
}
