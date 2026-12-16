package main

import (
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"
)

// ttyPath is the terminal huvu asks for its background; tests point it
// elsewhere.
var ttyPath = "/dev/tty"

// bgWait bounds the wait for the terminal's answer. Terminals answer
// the device attributes query that follows the background query at
// once, so huvu waits this long only on one that answers neither.
var bgWait = 300 * time.Millisecond

// bgQuery asks for the background colour, OSC 11, then for the device
// attributes, DA1, which every terminal answers, so the second answer
// marks the end of the first.
const bgQuery = "\033]11;?\033\\\033[c"

var (
	da1Reply = regexp.MustCompile(`\033\[\?[0-9;]*c`)
	bgReply  = regexp.MustCompile(`\033\]11;rgba?:([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})`)
)

// defaultStyle is monokai, or its light counterpart when the terminal
// says its background is light.
func defaultStyle() *chroma.Style {
	if tty, err := os.OpenFile(ttyPath, os.O_RDWR, 0); err == nil {
		defer tty.Close()
		if mode, ok := terminalMode(tty, bgWait); ok {
			return styles.GetForMode("monokai", mode)
		}
	}
	return styles.Get("monokai")
}

// parseBackground reads the mode from a terminal's answer to bgQuery,
// light or dark by the rule chroma applies to a style's background.
func parseBackground(reply []byte) (chroma.Mode, bool) {
	m := bgReply.FindSubmatch(reply)
	if m == nil {
		return 0, false
	}
	var rgb [3]uint8
	for i, hex := range m[1:] {
		v, _ := strconv.ParseUint(string(hex), 16, 16)
		top := uint64(1)<<(4*len(hex)) - 1
		rgb[i] = uint8(v * 255 / top)
	}
	if chroma.NewColour(rgb[0], rgb[1], rgb[2]).Brightness() < 0.5 {
		return chroma.Dark, true
	}
	return chroma.Light, true
}
