//go:build !linux

package main

import (
	"os"
	"time"

	"github.com/alecthomas/chroma/v2"
)

// terminalMode knows no terminal settings off Linux, so huvu keeps the
// dark default there.
func terminalMode(*os.File, time.Duration) (chroma.Mode, bool) { return 0, false }
