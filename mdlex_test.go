package hueview

import (
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// A lone \r ends a line, as \n does, so front matter whose lines end in
// one goes to YAML's lexer. chroma looks for front matter before it turns
// \r into \n and finds none; tree-sitter's Markdown grammar finds it, as
// CommonMark counts \r as a line end.
func TestMarkdownLoneCRFrontMatter(t *testing.T) {
	toks := Tokens(lexers.Get("markdown"), "---\rtitle: x\r---\r# h\r")
	for _, tok := range toks {
		if tok.Value == "title" && tok.Type == chroma.NameTag {
			return
		}
	}
	t.Fatalf("front matter not lexed as YAML: %v", toks)
}
