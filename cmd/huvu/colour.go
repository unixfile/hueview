package main

import (
	"bufio"
	"io"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/unixfile/hueview"
)

// colour writes src in 256 colours, in style. With paint it also lays
// the style's background under every line, to the terminal's right edge.
func colour(w io.Writer, l chroma.Lexer, style *chroma.Style, src string, paint bool) error {
	it, err := hueview.Lexer(l).Tokenise(nil, src)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(w)
	if !paint {
		if err := formatters.TTY256.Format(bw, style, it); err != nil {
			return err
		}
		return bw.Flush()
	}
	var out strings.Builder
	if err := formatters.TTY256.Format(&out, style, it); err != nil {
		return err
	}
	writePainted(bw, out.String(), bgEscape(style))
	return bw.Flush()
}

const (
	reset = "\033[0m"
	// clearEOL fills the rest of the line with the background set.
	clearEOL = "\033[K"
)

// bgEscape is the escape that sets style's background, mapped to 256
// colours as chroma maps the foregrounds, or "" when style has none.
func bgEscape(style *chroma.Style) string {
	bg := style.Get(chroma.Background).Background
	if !bg.IsSet() {
		return ""
	}
	s, err := chroma.NewStyle("bg", chroma.StyleEntries{chroma.Text: "bg:" + bg.String()})
	if err != nil {
		return ""
	}
	var b strings.Builder
	if formatters.TTY256.Format(&b, s, chroma.Literator(chroma.Token{Type: chroma.Text, Value: "x"})) != nil {
		return ""
	}
	esc, _, _ := strings.Cut(b.String(), "x")
	return esc
}

// writePainted writes chroma's terminal output s with the background bg
// set again after each reset, since chroma resets after every token, and
// each line cleared to the right edge in it. Tabs become spaces to the
// next stop of eight columns, because a tab moves the cursor without
// painting the cells it passes. A trailing newline follows the final
// reset, so the background stays off the line below.
func writePainted(w *bufio.Writer, s, bg string) {
	if s == "" || bg == "" {
		w.WriteString(s)
		return
	}
	body, nl := strings.CutSuffix(s, "\n")
	w.WriteString(bg)
	col := 0
	for i := 0; i < len(body); i++ {
		switch c := body[i]; {
		case c == '\033' && i+1 < len(body) && body[i+1] == '[':
			j := i + 2
			for j < len(body) && body[j] >= 0x20 && body[j] <= 0x3f {
				j++
			}
			seq := body[i:min(j+1, len(body))]
			w.WriteString(seq)
			if seq == reset {
				w.WriteString(bg)
			}
			i = j
		case c == '\t':
			n := 8 - col%8
			w.WriteString("        "[:n])
			col += n
		case c == '\n':
			w.WriteString(clearEOL + "\n")
			col = 0
		default:
			w.WriteByte(c)
			if c&0xc0 != 0x80 {
				col++
			}
		}
	}
	w.WriteString(clearEOL + reset)
	if nl {
		w.WriteByte('\n')
	}
}
