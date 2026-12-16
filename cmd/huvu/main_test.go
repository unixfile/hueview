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

	"github.com/alecthomas/chroma/v2/styles"
)

// The tests ask no real terminal for its background.
func init() { budget, ttyPath = time.Millisecond, "/nonexistent/tty" }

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
	if code != 61 || out != "" || errOut != "E61: no source on stdin to time\n" {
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
		{nil, "plain words", 22, "E22: cannot tell the language of the source; give --lang\n", false},
		{[]string{"--colour"}, "", 22, "E22: unknown flag: --colour\n", true},
		{[]string{"--lang"}, "", 22, "E22: --lang needs a value\n", true},
		{[]string{"main.go"}, "", 22, "E22: unexpected argument: main.go; huvu reads the source on stdin, eg huvu --lang=main.go < main.go\n", true},
		{[]string{"--", "-x"}, "", 22, "E22: unexpected argument: -x; huvu reads the source on stdin\n", true},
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
	cmd.Stdin = strings.NewReader("\n--lang=go\n--style=dracula --lang=go\n--style dracula\n-t\n--time --lang=go\n-h\n--help\n-V\n--version\n")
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

func TestWritePainted(t *testing.T) {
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
		writePainted(w, tc.in, bg)
		w.Flush()
		if b.String() != tc.want {
			t.Errorf("writePainted(%q)\n got %q\nwant %q", tc.in, b.String(), tc.want)
		}
	}
}

func TestBgEscape(t *testing.T) {
	if got := bgEscape(styles.Get("monokai")); got != "\033[48;5;235m" {
		t.Errorf("monokai: %q", got)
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
