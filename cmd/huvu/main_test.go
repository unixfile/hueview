package main

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/styles"
)

// The tests ask no real terminal for its background.
func init() {
	budget, ttyPath = time.Millisecond, "/nonexistent/tty"
	getenv = func(string) string { return "" }
}

func huvu(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut strings.Builder
	code = run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

var ansi = regexp.MustCompile("\033\\[[0-9;]*m")

func TestColour(t *testing.T) {
	src := "package main\n\nfunc main() {}\n"
	code, out, errOut := huvu(t, src, "--lang=go")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !ansi.MatchString(out) {
		t.Errorf("no colour in %q", out)
	}
	if got := ansi.ReplaceAllString(out, ""); got != src {
		t.Errorf("text without colour = %q, want %q", got, src)
	}
}

func TestColourLangForms(t *testing.T) {
	for _, args := range [][]string{{"--lang=bash"}, {"--lang", "sh"}, {"--lang=x.sh"}, {}} {
		code, out, errOut := huvu(t, "#!/bin/sh\necho \"$x\"\n", args...)
		if code != 0 || errOut != "" || !ansi.MatchString(out) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestColourEmpty(t *testing.T) {
	code, out, errOut := huvu(t, "", "--lang=go")
	if code != 0 || errOut != "" || ansi.ReplaceAllString(out, "") != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestTime(t *testing.T) {
	for _, tc := range []struct{ lang, name, own string }{
		{"go", "Go", "yes"},
		{"haskell", "Haskell", "no"},
	} {
		code, out, errOut := huvu(t, "x = 1\ny = 2", "-t", "--lang="+tc.lang)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: exit %d, stderr %q", tc.lang, code, errOut)
		}
		want := regexp.MustCompile(`^chroma_us_line [0-9.]+\nhueview_us_line [0-9.]+\nlang ` + tc.name + `\nlines 2\nown ` + tc.own + `\nspeedup [0-9.]+\n$`)
		if !want.MatchString(out) {
			t.Errorf("%s: stdout %q", tc.lang, out)
		}
	}
}

func TestTimeEmpty(t *testing.T) {
	code, out, errOut := huvu(t, "", "--time", "--lang=go")
	if code != 61 || out != "" || errOut != "E61: no source to time\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		stdin      string
		code       int
		msg        string
		usageAfter bool
	}{
		{[]string{"--lang=nosuchlang"}, "x", 2, "E2: no lexer for nosuchlang\n", false},
		{[]string{"--colour"}, "", 22, "E22: unknown flag: --colour\n", true},
		{[]string{"--lang"}, "", 22, "E22: --lang needs a value\n", true},
		{[]string{"-t", "a.go", "b.go"}, "", 22, "E22: --time takes one FILE\n", true},
	} {
		code, out, errOut := huvu(t, tc.stdin, tc.args...)
		want := tc.msg
		if tc.usageAfter {
			want += usage
		}
		if code != tc.code || out != "" || errOut != want {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", tc.args, code, out, errOut)
		}
	}
}

func TestHelpAndVersion(t *testing.T) {
	for _, a := range []string{"-h", "--help"} {
		if code, out, errOut := huvu(t, "", a); code != 0 || out != usage || errOut != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", a, code, out, errOut)
		}
	}
	want := regexp.MustCompile(`^url=\S+\nrev=\S+\nversion=\S+\n$`)
	for _, a := range []string{"-V", "--version"} {
		if code, out, errOut := huvu(t, "", a); code != 0 || !want.MatchString(out) || errOut != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", a, code, out, errOut)
		}
	}
}

func TestErrnoURL(t *testing.T) {
	for code, want := range map[int]string{
		2:   "errno-base.h#L6",
		22:  "errno-base.h#L26",
		61:  "errno.h#L44",
		41:  "",
		134: "",
	} {
		got := errnoURL(syscall.Errno(code))
		if want == "" && got != "" || want != "" && !strings.HasSuffix(got, "/asm-generic/"+want) {
			t.Errorf("errnoURL(%d) = %q, want …%s", code, got, want)
		}
	}
}

// TestUsageIsDocopt checks the help with docopt-ng, and that it accepts
// the command lines huvu takes. docopt cannot say that FILE comes on
// stdin, so the check drops "< FILE".
func TestUsageIsDocopt(t *testing.T) {
	uv, err := exec.LookPath("uv")
	if err != nil {
		t.Skip("uv is not installed")
	}
	path := filepath.Join(t.TempDir(), "usage")
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(usage, " < FILE", "")), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(uv, "run", "--quiet", "--script", "testdata/docopt-check.py", path)
	cmd.Stdin = strings.NewReader("\n--lang=go\n--numbers a.go\n--style=dracula --numbers --lang=go -- a.go\nmain.go\na.go b.py\n--style=monokai -- -x.go\n--time main.go\n--style=dracula --lang=go\n--style dracula\n-t\n--time --lang=go\n-h\n--help\n-V\n--version\n")
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee) && ee.ExitCode() == 22:
		t.Errorf("docopt-ng:\n%s", out)
	default:
		t.Skipf("uv could not run docopt-ng: %v\n%s", err, out)
	}
}

func TestDecorPaints(t *testing.T) {
	const bg, kw = "\033[48;5;235m", "\033[38;5;81m"
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{kw + "func" + reset + "\n", bg + kw + "func" + reset + bg + clearEOL + reset + "\n"},
		{"a\nb", bg + "a" + clearEOL + "\nb" + clearEOL + reset},
		{"a\n\nb\n", bg + "a" + clearEOL + "\n" + clearEOL + "\nb" + clearEOL + reset + "\n"},
		{kw + "package" + reset + "\tx\n", bg + kw + "package" + reset + bg + " x" + clearEOL + reset + "\n"},
		{"\tx\té\ty", bg + "        x       é       y" + clearEOL + reset},
	} {
		var b strings.Builder
		w := bufio.NewWriter(&b)
		decor{bg: bg}.write(w, tc.in)
		w.Flush()
		if b.String() != tc.want {
			t.Errorf("write(%q)\n got %q\nwant %q", tc.in, b.String(), tc.want)
		}
	}
}

func TestBgEscape(t *testing.T) {
	for _, tc := range []struct {
		f    chroma.Formatter
		want string
	}{{formatters.TTY256, "\033[48;5;235m"}, {formatters.TTY16m, "\033[48;2;39;40;34m"}} {
		if got := sgr(tc.f, "bg:#272822", true); got != tc.want {
			t.Errorf("sgr = %q, want %q", got, tc.want)
		}
	}
	if got := sgr(formatters.TTY256, "bg:#272822", false); got != "" {
		t.Errorf("sgr of an unset colour = %q", got)
	}
}

func TestColourPipedHasNoBackground(t *testing.T) {
	_, out, _ := huvu(t, "package main\n", "--lang=go")
	if strings.Contains(out, "\033[48;") || strings.Contains(out, clearEOL) {
		t.Errorf("background in piped output %q", out)
	}
}

func TestStyle(t *testing.T) {
	src := "package main\n"
	_, mono, _ := huvu(t, src, "--lang=go")
	for _, args := range [][]string{{"--lang=go", "--style=github"}, {"--style", "GitHub", "--lang=go"}} {
		code, out, errOut := huvu(t, src, args...)
		if code != 0 || errOut != "" || out == mono || ansi.ReplaceAllString(out, "") != src {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	if _, out, _ := huvu(t, src, "--lang=go", "--style=monokai"); out != mono {
		t.Errorf("--style=monokai differs from the default: %q", out)
	}
}

func TestStyleErrors(t *testing.T) {
	code, out, errOut := huvu(t, "x", "--style=nosuchstyle")
	if code != 2 || out != "" || !strings.HasPrefix(errOut, "E2: no style named nosuchstyle; chroma's styles are abap, ") || !strings.Contains(errOut, "monokai") {
		t.Errorf("unknown style: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, out, errOut = huvu(t, "x", "-t", "--style=github")
	if code != 22 || out != "" || errOut != "E22: --style colours the source, which --time does not\n"+usage {
		t.Errorf("--style with -t: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, _, errOut = huvu(t, "x", "--style")
	if code != 22 || !strings.HasPrefix(errOut, "E22: --style needs a value\n") {
		t.Errorf("bare --style: exit %d, stderr %q", code, errOut)
	}
}

// writeFiles writes each name and source pair to a new directory and
// returns its path.
func writeFiles(t *testing.T, pairs ...string) string {
	t.Helper()
	dir := t.TempDir()
	for i := 0; i < len(pairs); i += 2 {
		if err := os.WriteFile(filepath.Join(dir, pairs[i]), []byte(pairs[i+1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestFiles(t *testing.T) {
	goSrc, pySrc := "package main\n", "def f():\n    pass\n"
	dir := writeFiles(t, "a.go", goSrc, "b.py", pySrc, "-x.go", goSrc, "notes", "plain words\n")
	_, wantGo, _ := huvu(t, goSrc, "--lang=go")
	_, wantPy, _ := huvu(t, pySrc, "--lang=python")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{dir + "/a.go"}, wantGo},
		{[]string{dir + "/a.go", dir + "/b.py"}, head(dir+"/a.go") + wantGo + reset + "\n" + head(dir+"/b.py") + wantPy},
		{[]string{dir + "/notes"}, ansiOf(t, "plain words\n", "plaintext")},
		{[]string{"--lang=python", dir + "/b.py"}, wantPy},
		{[]string{"--", dir + "/-x.go"}, wantGo},
		{[]string{"--lang=go", dir + "/notes"}, ansiOf(t, "plain words\n", "go")},
	} {
		code, out, errOut := huvu(t, "ignored stdin", tc.args...)
		if code != 0 || errOut != "" || out != tc.want {
			t.Errorf("%q: exit %d, stderr %q\n got %q\nwant %q", tc.args, code, errOut, out, tc.want)
		}
	}
}

// head is the line colour writes before a file of several, in monokai's
// line number colour.
func head(name string) string {
	c := styles.Get("monokai").Get(chroma.LineNumbers).Colour
	return sgr(formatters.TTY256, c.String(), c.IsSet()) + "==> " + name + " <==" + reset + "\n"
}

func ansiOf(t *testing.T, src, lang string) string {
	t.Helper()
	_, out, _ := huvu(t, src, "--lang="+lang)
	return out
}

func TestFileErrors(t *testing.T) {
	goSrc := "package main\n"
	dir := writeFiles(t, "a.go", goSrc, "notes", "plain words\n")
	_, wantGo, _ := huvu(t, goSrc, "--lang=go")
	for _, tc := range []struct {
		args         []string
		code         int
		stdout, msgs string
	}{
		{[]string{dir + "/missing.go", dir + "/a.go"}, 2, head(dir+"/a.go") + wantGo, "E2: cannot read " + dir + "/missing.go: no such file or directory\n"},
		{[]string{dir, dir + "/a.go"}, 21, head(dir+"/a.go") + wantGo, "E21: cannot read " + dir + ": is a directory\n"},
		{[]string{"--", "-y"}, 2, "", "E2: cannot read -y: no such file or directory\n"},
	} {
		code, out, errOut := huvu(t, "", tc.args...)
		if code != tc.code || out != tc.stdout || errOut != tc.msgs {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", tc.args, code, out, errOut)
		}
	}
}

func TestTimeFile(t *testing.T) {
	dir := writeFiles(t, "a.go", "package main\n\nfunc main() {}\n")
	code, out, errOut := huvu(t, "", "--time", dir+"/a.go")
	if code != 0 || errOut != "" || !strings.Contains(out, "lang Go\nlines 3\nown yes\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestDecorNumbers(t *testing.T) {
	const n, bg = "\033[38;5;242m", "\033[48;5;235m"
	for _, tc := range []struct {
		d       decor
		in, out string
	}{
		{decor{number: n, width: 1}, "a\nb\n", n + "1" + reset + "  a\n" + n + "2" + reset + "  b\n"},
		{decor{number: n, width: 2}, "a", n + " 1" + reset + "  a"},
		{decor{number: n, width: 1}, "\tx\n", n + "1" + reset + "  " + "        x\n"},
		{decor{bg: bg, number: n, width: 1}, "a\n", bg + n + "1" + reset + bg + "  a" + clearEOL + reset + "\n"},
	} {
		var b strings.Builder
		w := bufio.NewWriter(&b)
		tc.d.write(w, tc.in)
		w.Flush()
		if b.String() != tc.out {
			t.Errorf("%+v.write(%q)\n got %q\nwant %q", tc.d, tc.in, b.String(), tc.out)
		}
	}
}

func TestNumbers(t *testing.T) {
	src := strings.Repeat("x := 1\n", 10)
	code, out, errOut := huvu(t, src, "--lang=go", "--numbers")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	lines := strings.Split(ansi.ReplaceAllString(out, ""), "\n")
	if lines[0] != " 1  x := 1" || lines[9] != "10  x := 1" || lines[10] != "" || len(lines) != 11 {
		t.Errorf("numbered lines %q", lines)
	}
	code, _, errOut = huvu(t, src, "-t", "--numbers", "--lang=go")
	if code != 22 || !strings.HasPrefix(errOut, "E22: --numbers numbers the coloured lines, which --time does not write\n") {
		t.Errorf("--numbers with -t: exit %d, stderr %q", code, errOut)
	}
}

func TestNumberColourIsChromas(t *testing.T) {
	// chroma makes a line number colour from the background for styles
	// that set none, as monokai does not.
	monokai := styles.Get("monokai")
	c := monokai.Get(chroma.LineNumbers).Colour
	_, out, _ := huvu(t, "x\n", "--lang=go", "--numbers")
	if want := sgr(formatters.TTY256, c.String(), true); !c.IsSet() || !strings.HasPrefix(out, want+"1"+reset) {
		t.Errorf("line number colour %v: output %q", c, out)
	}
}

func TestTruecolor(t *testing.T) {
	defer func(f func(string) string) { getenv = f }(getenv)
	for _, tc := range []struct{ colorterm, want string }{
		{"truecolor", "\033[38;2;"},
		{"24bit", "\033[38;2;"},
		{"", "\033[38;5;"},
		{"yes", "\033[38;5;"},
	} {
		getenv = func(k string) string {
			if k == "COLORTERM" {
				return tc.colorterm
			}
			return ""
		}
		_, out, _ := huvu(t, "package main\n", "--lang=go")
		if !strings.Contains(out, tc.want) {
			t.Errorf("COLORTERM=%q: %q, want %q", tc.colorterm, out, tc.want)
		}
	}
}

func TestShebang(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"#!/usr/bin/env python3\nx = 1\n", "Python"},
		{"#!/usr/bin/python3.11 -u\n", "Python"},
		{"#!/usr/bin/env -S node --no-warnings\n", "JavaScript"},
		{"#!/usr/bin/env FOO=1 ruby\n", "Ruby"},
		{"#!/bin/dash\n", "Bash"},
		{"#!/usr/bin/perl -w\n", "Perl"},
		{"#! /usr/bin/env lua\n", "Lua"},
		{"#!/usr/bin/env\n", ""},
		{"#!\n", ""},
		{"x = 1\n", ""},
		{"#!/usr/bin/nosuchinterpreter\n", ""},
	} {
		got := ""
		if l := shebangLexer(tc.src); l != nil {
			got = l.Config().Name
		}
		if got != tc.want {
			t.Errorf("shebangLexer(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestLexerOrder(t *testing.T) {
	py := "#!/usr/bin/env python3\n"
	for _, tc := range []struct{ lang, name, src, want string }{
		{"", "x.rb", py, "Ruby"},
		{"", "tool", py, "Python"},
		{"", "", py, "Python"},
		{"go", "x.rb", py, "Go"},
		{"", "", "#!/bin/sh\n", "Bash"},
		{"", "", "plain words\n", "fallback"},
		{"", "notes", "\x00\x01", "fallback"},
	} {
		l, err := lexerFor(tc.lang, tc.name, tc.src)
		if err != nil || l.Config().Name != tc.want {
			t.Errorf("lexerFor(%q, %q, %q) = %v, %v; want %s", tc.lang, tc.name, tc.src, l, err, tc.want)
		}
	}
}

func TestHeaderPaints(t *testing.T) {
	var b strings.Builder
	w := bufio.NewWriter(&b)
	header(w, look{header: "a.go", gap: true}, "BG", "FG")
	w.Flush()
	want := "BG" + clearEOL + reset + "\n" + "BGFG==> a.go <==" + clearEOL + reset + "\n"
	if b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}
