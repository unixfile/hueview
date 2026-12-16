package main

import (
	"testing"

	"github.com/alecthomas/chroma/v2"
)

func TestParseBackground(t *testing.T) {
	for _, tc := range []struct {
		reply string
		mode  chroma.Mode
		ok    bool
	}{
		{"\033]11;rgb:2727/2828/2222\033\\\033[?62;22c", chroma.Dark, true},
		{"\033]11;rgb:ffff/ffff/ffff\a\033[?1;2c", chroma.Light, true},
		{"\033]11;rgb:fa/fa/fa\a", chroma.Light, true},
		{"\033]11;rgb:0/0/0\a", chroma.Dark, true},
		{"\033]11;rgba:fafa/fafa/fafa/ffff\a", chroma.Light, true},
		{"\033[?62;22c", 0, false},
		{"", 0, false},
	} {
		mode, ok := parseBackground([]byte(tc.reply))
		if mode != tc.mode || ok != tc.ok {
			t.Errorf("parseBackground(%q) = %v, %v; want %v, %v", tc.reply, mode, ok, tc.mode, tc.ok)
		}
	}
}
