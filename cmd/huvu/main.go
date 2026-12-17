// Command huvu colours source code from stdin in the terminal with
// hueview's lexers, or times them against chroma's.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/unixfile/hueview"
)

// usage is docopt; TestUsageIsDocopt checks it with docopt-ng.
const usage = `Usage:
  huvu [--lang=LANG] [--style=NAME] [--numbers] [--] [FILE...]
  huvu (-t | --time) [--lang=LANG] [--] [FILE]
  huvu -h | --help
  huvu -V | --version

Without FILE, huvu reads the source on stdin. With more than one FILE,
a line ==> FILE <== comes before each. Colours are 24-bit when
COLORTERM is truecolor or 24bit, else 256.

Options:
  --lang=LANG    the language: a name, alias or file name chroma knows, eg
                 go, python or main.go; without it, the file's name picks
                 it, then a #! line, then chroma's guess from the source,
                 else plain text
  --style=NAME   the colour scheme, one of chroma's styles, eg github-dark,
                 dracula or solarized-light; without it, monokai, or
                 monokailight on a terminal whose background is light
  --numbers      number the lines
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

// getenv reads the environment; tests replace it.
var getenv = os.Getenv

type fault struct {
	code syscall.Errno
	msg  string
}

func (f *fault) Error() string { return f.msg }

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	lang, styleName := "", "monokai"
	var timing, help, version, styled, numbers bool
	var files []string
	values := map[string]*string{"--lang": &lang, "--style": &styleName}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, eq := strings.Cut(a, "=")
		if p := values[name]; p != nil {
			if !eq {
				if i+1 == len(args) {
					return usageError(stderr, name+" needs a value")
				}
				i++
				value = args[i]
			}
			*p = value
			styled = styled || name == "--style"
			continue
		}
		switch {
		case a == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case a == "--numbers":
			numbers = true
		case a == "-t" || a == "--time":
			timing = true
		case a == "-h" || a == "--help":
			help = true
		case a == "-V" || a == "--version":
			version = true
		case strings.HasPrefix(a, "-") && a != "-":
			return usageError(stderr, "unknown flag: "+a)
		default:
			files = append(files, a)
		}
	}
	switch {
	case help:
		fmt.Fprint(stdout, usage)
		return 0
	case version:
		fmt.Fprint(stdout, versionText())
		return 0
	case timing && styled:
		return usageError(stderr, "--style colours the source, which --time does not")
	case timing && numbers:
		return usageError(stderr, "--numbers numbers the coloured lines, which --time does not write")
	case timing && len(files) > 1:
		return usageError(stderr, "--time takes one FILE")
	}
	style := styles.Registry[strings.ToLower(styleName)]
	if style == nil {
		return fail(stderr, syscall.ENOENT, "no style named "+styleName+"; chroma's styles are "+strings.Join(styles.Names(), ", "))
	}
	// huvu would wait on a terminal for input never meant for it.
	if len(files) == 0 && isTerminal(stdin) {
		return usageError(stderr, "no source: give a FILE or pipe one in, eg huvu main.go")
	}
	colourterm := getenv("COLORTERM")
	o := look{
		truecolor: colourterm == "truecolor" || colourterm == "24bit",
		paint:     !timing && isTerminal(stdout),
		numbers:   numbers,
	}
	if o.paint && !styled {
		style = defaultStyle()
	}
	sources := files
	if len(files) == 0 {
		sources = []string{""}
	}
	code := 0
	wrote := false
	for _, name := range sources {
		if len(files) > 1 {
			o.header, o.gap = name, wrote
		}
		c := one(stdin, stdout, stderr, name, lang, style, timing, o)
		wrote = wrote || c == 0
		if code == 0 {
			code = c
		}
	}
	return code
}

// one colours or times the file name, or stdin when name is "", and
// returns its exit code.
func one(stdin io.Reader, stdout, stderr io.Writer, name, lang string, style *chroma.Style, timing bool, o look) int {
	var src []byte
	var err error
	if name == "" {
		src, err = io.ReadAll(stdin)
	} else {
		src, err = os.ReadFile(name)
	}
	if err != nil {
		what := "stdin"
		if name != "" {
			what = name
		}
		msg := err.Error()
		if pe, ok := errors.AsType[*fs.PathError](err); ok {
			msg = pe.Err.Error()
		}
		return fail(stderr, errnoOf(err), "cannot read "+what+": "+msg)
	}
	l, err := lexerFor(lang, name, string(src))
	if err == nil {
		if timing {
			err = timeLexers(stdout, l, string(src))
		} else {
			err = colour(stdout, l, style, string(src), o)
		}
	}
	if f, ok := errors.AsType[*fault](err); ok {
		return fail(stderr, f.code, f.msg)
	}
	if err != nil {
		return fail(stderr, errnoOf(err), err.Error())
	}
	return 0
}

// timeLexers prints the fastest time a line of hueview and of chroma.
func timeLexers(w io.Writer, l chroma.Lexer, src string) error {
	lines := lineCount(src)
	if lines == 0 {
		return &fault{syscall.ENODATA, "no source to time"}
	}
	_, _, own := hueview.Spans(l, "")
	// hueview.Lexer of a language hueview has no lexer for is chroma's,
	// behind a guard against a rule that loops forever.
	cl := l
	if !own {
		cl = hueview.Lexer(l)
	}
	chromaLex := func(s string) {
		if it, err := chroma.Coalesce(cl).Tokenise(nil, s); err == nil {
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

// isTerminal reports whether stdin or stdout is a character device other
// than /dev/null, eg a terminal.
func isTerminal(stdio any) bool {
	f, ok := stdio.(*os.File)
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
