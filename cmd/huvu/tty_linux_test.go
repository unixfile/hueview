package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"unsafe"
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
	var n uint32
	var unlock int32
	for _, c := range []struct {
		req uintptr
		arg unsafe.Pointer
	}{{syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)}, {syscall.TIOCGPTN, unsafe.Pointer(&n)}} {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, m.Fd(), c.req, uintptr(c.arg)); e != 0 {
			t.Skipf("no pseudo-terminal: %v", e)
		}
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
		want := "E22: no source on stdin; huvu reads it from a pipe or a file, eg huvu --lang=main.go < main.go\n" + usage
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
