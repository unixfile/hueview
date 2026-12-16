// Command huvu colours source code from stdin in the terminal with
// hueview's lexers, or times them against chroma's.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/unixfile/hueview"
)

// usage is docopt; TestUsageIsDocopt checks it with docopt-ng.
const usage = `Usage:
  huvu [--lang=LANG] < FILE
  huvu (-t | --time) [--lang=LANG] < FILE
  huvu -h | --help
  huvu -V | --version

Options:
  --lang=LANG    the language: a name, alias or file name chroma knows, eg
                 go, python or main.go; without it, chroma guesses from the
                 source
  -t, --time     lex the source with hueview and with chroma and print as
                 keyval the time each takes a line
  -h, --help     print this help
  -V, --version  print where and from which commit huvu was built
`

// budget is the time each lexer gets in --time; it lexes the source
// again until the budget is spent, at most maxRuns times, and keeps the
// fastest run.
var budget = time.Second

const maxRuns = 1000

type fault struct {
	code syscall.Errno
	msg  string
}

func (f *fault) Error() string { return f.msg }

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var lang string
	var timing, help, version bool
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			if i+1 < len(args) {
				return usageError(stderr, "unexpected argument: "+args[i+1]+"; huvu reads the source on stdin")
			}
		case a == "-t" || a == "--time":
			timing = true
		case a == "-h" || a == "--help":
			help = true
		case a == "-V" || a == "--version":
			version = true
		case strings.HasPrefix(a, "--lang="):
			lang = strings.TrimPrefix(a, "--lang=")
		case a == "--lang":
			if i+1 == len(args) {
				return usageError(stderr, "--lang needs a value")
			}
			i++
			lang = args[i]
		case strings.HasPrefix(a, "-") && a != "-":
			return usageError(stderr, "unknown flag: "+a)
		default:
			return usageError(stderr, "unexpected argument: "+a+"; huvu reads the source on stdin, eg huvu --lang="+a+" < "+a)
		}
	}
	switch {
	case help:
		fmt.Fprint(stdout, usage)
		return 0
	case version:
		fmt.Fprint(stdout, versionText())
		return 0
	}
	if isTerminal(stdin) {
		return usageError(stderr, "no source on stdin; huvu reads it from a pipe or a file, eg huvu --lang=main.go < main.go")
	}
	src, err := io.ReadAll(stdin)
	if err != nil {
		return fail(stderr, errnoOf(err), "cannot read stdin: "+err.Error())
	}
	l, err := lexerFor(lang, string(src))
	if err == nil {
		if timing {
			err = timeLexers(stdout, l, string(src))
		} else {
			err = colour(stdout, l, string(src))
		}
	}
	var f *fault
	switch {
	case err == nil:
		return 0
	case errors.As(err, &f):
		return fail(stderr, f.code, f.msg)
	default:
		return fail(stderr, errnoOf(err), err.Error())
	}
}

// lexerFor is chroma's lexer for lang, or the one chroma's analysers
// pick for src when lang is "".
func lexerFor(lang, src string) (chroma.Lexer, error) {
	if lang != "" {
		if l := lexers.Get(lang); l != nil {
			return l, nil
		}
		return nil, &fault{syscall.ENOENT, "no lexer for " + lang}
	}
	if l := lexers.Analyse(src); l != nil {
		return l, nil
	}
	return nil, &fault{syscall.EINVAL, "cannot tell the language of the source; give --lang"}
}

// colour writes src in 256 colours, in chroma's monokai style.
func colour(w io.Writer, l chroma.Lexer, src string) error {
	it, err := hueview.Lexer(l).Tokenise(nil, src)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(w)
	if err := formatters.TTY256.Format(bw, styles.Get("monokai"), it); err != nil {
		return err
	}
	return bw.Flush()
}

// timeLexers prints the fastest time a line of hueview and of chroma.
func timeLexers(w io.Writer, l chroma.Lexer, src string) error {
	lines := strings.Count(src, "\n")
	if src != "" && !strings.HasSuffix(src, "\n") {
		lines++
	}
	if lines == 0 {
		return &fault{syscall.ENODATA, "no source on stdin to time"}
	}
	own := hueview.Lexer(l) != l
	chromaLex := func(s string) {
		if it, err := chroma.Coalesce(l).Tokenise(nil, s); err == nil {
			it.Tokens()
		}
	}
	hv := fastest(func(s string) { hueview.Tokens(l, s) }, src)
	ch := fastest(chromaLex, src)
	perLine := func(d time.Duration) string {
		return fmt.Sprintf("%.2f", float64(d.Nanoseconds())/1000/float64(lines))
	}
	yes := map[bool]string{true: "yes", false: "no"}
	_, err := fmt.Fprintf(w, "chroma_us_line %s\nhueview_us_line %s\nlang %s\nlines %d\nown %s\nspeedup %.1f\n",
		perLine(ch), perLine(hv), l.Config().Name, lines, yes[own], float64(ch)/float64(max(hv, 1)))
	return err
}

// fastest runs lex on "x\n" once, so chroma compiles its rules outside
// the timing, then on src until budget is spent or maxRuns is reached,
// and returns the fastest run on src.
func fastest(lex func(string), src string) time.Duration {
	lex("x\n")
	var best time.Duration
	start := time.Now()
	for n := 0; n < maxRuns && (n == 0 || time.Since(start) < budget); n++ {
		t := time.Now()
		lex(src)
		if d := time.Since(t); n == 0 || d < best {
			best = d
		}
	}
	return best
}

// versionText is the url, rev and version lines of the build.
func versionText() string {
	url, rev, version := "unknown", "unknown", "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Path != "" {
			url = "https://" + info.Main.Path
		}
		if info.Main.Version != "" {
			version = info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				rev = s.Value
			}
		}
	}
	return "url=" + url + "\nrev=" + rev + "\nversion=" + version + "\n"
}

// isTerminal reports whether r is a character device other than
// /dev/null, eg a terminal, which huvu would wait on for input never
// meant for it.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(fi, null)
}

func usageError(stderr io.Writer, msg string) int {
	fail(stderr, syscall.EINVAL, msg)
	fmt.Fprint(stderr, usage)
	return int(syscall.EINVAL)
}

func errnoOf(err error) syscall.Errno {
	if e, ok := errors.AsType[syscall.Errno](err); ok {
		return e
	}
	return syscall.EIO
}

// fail prints E{code}: msg, the tag linked to the code's definition when
// stderr is a terminal, and returns the exit code.
func fail(stderr io.Writer, code syscall.Errno, msg string) int {
	tag := fmt.Sprintf("E%d", code)
	if f, ok := stderr.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			if url := errnoURL(code); url != "" {
				tag = "\033]8;;" + url + "\033\\" + tag + "\033]8;;\033\\"
			}
		}
	}
	fmt.Fprintf(stderr, "%s: %s\n", tag, msg)
	return int(code)
}

// errnoURL returns the line of the code's #define in the kernel's
// asm-generic headers at tag v6.1, or "" for a code not defined there.
func errnoURL(code syscall.Errno) string {
	c, f, l := int(code), "errno.h", 0
	switch {
	case c >= 1 && c <= 34:
		f, l = "errno-base.h", c+4
	case c >= 35 && c <= 37:
		l = c - 28
	case c == 38:
		l = 18
	case c >= 39 && c <= 57 && c != 41:
		l = c - 19
	case c >= 59 && c <= 122:
		l = c - 17
	case c >= 123 && c <= 129:
		l = c - 16
	case c == 130 || c == 131:
		l = c - 14
	case c == 132:
		l = 119
	case c == 133:
		l = 121
	default:
		return ""
	}
	return fmt.Sprintf("https://github.com/torvalds/linux/blob/v6.1/include/uapi/asm-generic/%s#L%d", f, l)
}
