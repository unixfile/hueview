package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/styles"
)

// openPTY opens a pseudo-terminal and returns its terminal end and its
// controlling end, which reads what the terminal end is written.
func openPTY(t *testing.T) (tty, ctl *os.File) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	// SyscallConn, not Fd, which would make m blocking and void its
	// read deadlines.
	conn, err := m.SyscallConn()
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	var n uint32
	var unlock int32
	var e syscall.Errno
	conn.Control(func(fd uintptr) {
		if _, _, e = syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); e == 0 {
			_, _, e = syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n)))
		}
	})
	if e != 0 {
		t.Skipf("no pseudo-terminal: %v", e)
	}
	s, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, m
}

func TestTerminalStdinShowsUsage(t *testing.T) {
	tty, _ := openPTY(t)
	for _, args := range [][]string{nil, {"--lang=go"}, {"-t"}} {
		var out, errOut strings.Builder
		code := run(args, tty, &out, &errOut)
		want := "E22: no source: give a FILE or pipe one in, eg huvu main.go\n" + usage
		if code != 22 || out.String() != "" || errOut.String() != want {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out.String(), errOut.String())
		}
	}
	var out, errOut strings.Builder
	if code := run([]string{"-h"}, tty, &out, &errOut); code != 0 || out.String() != usage {
		t.Errorf("-h: exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

func TestDevNullStdinIsEmptySource(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	var out, errOut strings.Builder
	if code := run([]string{"--lang=go"}, null, &out, &errOut); code != 0 || errOut.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

func TestTerminalStdoutPaintsBackground(t *testing.T) {
	tty, ctl := openPTY(t)
	var errOut strings.Builder
	if code := run([]string{"--lang=go"}, strings.NewReader("package main\n"), tty, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	buf := make([]byte, 4096)
	n, err := ctl.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if out := string(buf[:n]); !strings.Contains(out, "\033[48;5;235m") || !strings.Contains(out, clearEOL) {
		t.Errorf("no background on a terminal: %q", out)
	}
}

// answer reads what huvu writes to the terminal and answers bgQuery
// with reply once it has seen it; done gives all huvu wrote.
func answer(t *testing.T, ctl *os.File, reply string) (done func() string) {
	t.Helper()
	got := make(chan string)
	go func() {
		var all []byte
		answered := false
		buf := make([]byte, 4096)
		for {
			n, err := ctl.Read(buf)
			all = append(all, buf[:n]...)
			if !answered && strings.Contains(string(all), bgQuery) {
				answered = true
				ctl.WriteString(reply)
			}
			if err != nil {
				got <- string(all)
				return
			}
		}
	}()
	return func() string {
		ctl.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		return <-got
	}
}

func termios(t *testing.T, f *os.File) syscall.Termios {
	t.Helper()
	var tio syscall.Termios
	conn, err := f.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	conn.Control(func(fd uintptr) {
		syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&tio)))
	})
	return tio
}

func TestTerminalMode(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		mode        chroma.Mode
		ok          bool
	}{
		{"dark", "\033]11;rgb:1e1e/1e1e/1e1e\033\\\033[?62;22c", chroma.Dark, true},
		{"light", "\033]11;rgb:ffff/ffff/ffff\a\033[?62;22c", chroma.Light, true},
		{"no background answer", "\033[?62;22c", 0, false},
		{"no answer", "", 0, false},
	} {
		tty, ctl := openPTY(t)
		before := termios(t, tty)
		done := answer(t, ctl, tc.reply)
		start := time.Now()
		mode, ok := terminalMode(tty, 200*time.Millisecond)
		took := time.Since(start)
		done()
		if mode != tc.mode || ok != tc.ok {
			t.Errorf("%s: got %v, %v; want %v, %v", tc.name, mode, ok, tc.mode, tc.ok)
		}
		if tc.reply != "" && took > 100*time.Millisecond {
			t.Errorf("%s: took %v, want no wait for the deadline", tc.name, took)
		}
		if after := termios(t, tty); after != before {
			t.Errorf("%s: terminal settings not restored", tc.name)
		}
	}
}

func TestDefaultStyleFollowsTerminal(t *testing.T) {
	defer func(p string) { ttyPath = p }(ttyPath)
	light := sgr(formatters.TTY256, "bg:"+styles.Get("monokailight").Get(chroma.Background).Background.String(), true)
	dark := sgr(formatters.TTY256, "bg:"+styles.Get("monokai").Get(chroma.Background).Background.String(), true)
	for _, tc := range []struct {
		name  string
		args  []string
		reply string
		want  string
	}{
		{"light terminal", []string{"--lang=go"}, "\033]11;rgb:ffff/ffff/ffff\a\033[?62c", light},
		{"dark terminal", []string{"--lang=go"}, "\033]11;rgb:0000/0000/0000\a\033[?62c", dark},
		{"silent terminal", []string{"--lang=go"}, "", dark},
		{"--style wins", []string{"--lang=go", "--style=monokai"}, "\033]11;rgb:ffff/ffff/ffff\a\033[?62c", dark},
	} {
		tty, ctl := openPTY(t)
		ttyPath = tty.Name()
		bgWait = 50 * time.Millisecond
		done := answer(t, ctl, tc.reply)
		var errOut strings.Builder
		code := run(tc.args, strings.NewReader("package main\n"), tty, &errOut)
		out := done()
		if code != 0 || !strings.Contains(out, tc.want) {
			t.Errorf("%s: exit %d, stderr %q, stdout %q, want background %q", tc.name, code, errOut.String(), out, tc.want)
		}
		if asked := strings.Contains(out, bgQuery); asked == (len(tc.args) > 1) {
			t.Errorf("%s: asked the terminal: %v", tc.name, asked)
		}
	}
}
