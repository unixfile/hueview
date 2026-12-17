package hueview

import (
	"strings"
	"testing"
	"time"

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

// A fence without a closing line looks for one once, not once per fence.
// Each looked to the end of the source, so 1 MB of unclosed fences took 3
// minutes; fixed, 0.1 s. The bound leaves room for a slow machine and the
// race detector.
func TestMarkdownLexesUnclosedFencesInLinearTime(t *testing.T) {
	src := strings.Repeat("```a\n`\n", maxCode/7)
	start := time.Now()
	mdTokens(src)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("1 MB of unclosed fences took %v", d)
	}
}
