package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/unixfile/hueview"
)

// look is how colour lays out the source beyond the style's colours.
type look struct {
	truecolor bool   // 24-bit colours rather than 256
	paint     bool   // the style's background under every line
	numbers   bool   // line numbers in the margin
	header    string // the file name to write before the source, or ""
	gap       bool   // a blank line before the header
}

// formatter is chroma's terminal formatter for 24-bit or 256 colours.
func (o look) formatter() chroma.Formatter {
	if o.truecolor {
		return formatters.TTY16m
	}
	return formatters.TTY256
}

// colour writes src in style, as o lays it out.
func colour(w io.Writer, l chroma.Lexer, style *chroma.Style, src string, o look) error {
	it, err := hueview.Lexer(l).Tokenise(nil, src)
	if err != nil {
		return err
	}
	f := o.formatter()
	bw := bufio.NewWriter(w)
	var bg string
	if b := style.Get(chroma.Background).Background; o.paint {
		bg = sgr(f, "bg:"+b.String(), b.IsSet())
	}
	numberColour := style.Get(chroma.LineNumbers).Colour
	if o.header != "" {
		header(bw, o, bg, sgr(f, numberColour.String(), numberColour.IsSet()))
	}
	if !o.paint && !o.numbers {
		if err := f.Format(bw, style, it); err != nil {
			return err
		}
		return bw.Flush()
	}
	var out strings.Builder
	if err := f.Format(&out, style, it); err != nil {
		return err
	}
	d := decor{bg: bg}
	if o.numbers {
		d.width = len(strconv.Itoa(lineCount(src)))
		d.number = sgr(f, numberColour.String(), numberColour.IsSet())
	}
	d.write(bw, out.String())
	return bw.Flush()
}

// header writes the line ==> name <== in the colour fg, as head(1)
// heads each of several files, after a blank line when o.gap is set; on
// the background bg, when set, to the right edge.
func header(w *bufio.Writer, o look, bg, fg string) {
	end := reset + "\n"
	if bg != "" {
		end = clearEOL + end
	}
	if o.gap {
		w.WriteString(bg + end)
	}
	w.WriteString(bg + fg + "==> " + o.header + " <==" + end)
}

// lineCount counts the lines of src, the last one with or without its
// newline.
func lineCount(src string) int {
	n := strings.Count(src, "\n")
	if src != "" && !strings.HasSuffix(src, "\n") {
		n++
	}
	return n
}

// sgr is the escape f writes for a style entry, eg "bg:#272822", so huvu
// maps colours as chroma maps the source's; it is "" unless set.
func sgr(f chroma.Formatter, entry string, set bool) string {
	if !set {
		return ""
	}
	s, err := chroma.NewStyle("huvu", chroma.StyleEntries{chroma.Text: entry})
	if err != nil {
		return ""
	}
	var b strings.Builder
	if f.Format(&b, s, chroma.Literator(chroma.Token{Type: chroma.Text, Value: "x"})) != nil {
		return ""
	}
	esc, _, _ := strings.Cut(b.String(), "x")
	return esc
}

const (
	reset = "\033[0m"
	// clearEOL fills the rest of the line with the background set.
	clearEOL = "\033[K"
)

// decor adds to chroma's terminal output what chroma's formatters lack:
// a background under every line and line numbers.
type decor struct {
	bg     string // the background's escape; "" leaves the terminal's
	number string // the line numbers' escape
	width  int    // the line numbers' width; 0 writes none
}

// write writes chroma's terminal output s with the background bg set
// again after each reset, since chroma resets after every token, and
// each line cleared to the right edge in it, and with each line's number
// before it. Tabs become spaces to the next stop of eight columns,
// counted from the code's first column: a tab moves the cursor without
// painting the cells it passes, and a margin would shift its stops. A
// trailing newline follows the final reset, so the background stays off
// the line below.
func (d decor) write(w *bufio.Writer, s string) {
	if s == "" {
		return
	}
	body, nl := strings.CutSuffix(s, "\n")
	w.WriteString(d.bg)
	line, col := 1, 0
	d.margin(w, line)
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
				w.WriteString(d.bg)
			}
			i = j
		case c == '\t':
			n := 8 - col%8
			w.WriteString("        "[:n])
			col += n
		case c == '\n':
			if d.bg != "" {
				w.WriteString(clearEOL)
			}
			w.WriteByte('\n')
			line, col = line+1, 0
			d.margin(w, line)
		default:
			w.WriteByte(c)
			if c&0xc0 != 0x80 {
				col++
			}
		}
	}
	if d.bg != "" {
		w.WriteString(clearEOL + reset)
	}
	if nl {
		w.WriteByte('\n')
	}
}

// margin writes line's number, right-aligned, and two spaces.
func (d decor) margin(w *bufio.Writer, line int) {
	if d.width == 0 {
		return
	}
	fmt.Fprintf(w, "%s%*d%s%s  ", d.number, d.width, line, reset, d.bg)
}
