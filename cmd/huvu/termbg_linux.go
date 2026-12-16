package main

import (
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/alecthomas/chroma/v2"
)

// terminalMode sends bgQuery to tty with echo and line buffering off,
// reads until the device attributes answer or until wait has passed,
// and restores the terminal's settings.
func terminalMode(tty *os.File, wait time.Duration) (chroma.Mode, bool) {
	conn, err := tty.SyscallConn()
	if err != nil {
		return 0, false
	}
	ioctl := func(fd uintptr, req uintptr, t *syscall.Termios) syscall.Errno {
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(t)))
		return e
	}
	var old syscall.Termios
	var e syscall.Errno
	if err := conn.Control(func(fd uintptr) {
		if e = ioctl(fd, syscall.TCGETS, &old); e != 0 {
			return
		}
		raw := old
		raw.Lflag &^= syscall.ICANON | syscall.ECHO
		raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
		e = ioctl(fd, syscall.TCSETS, &raw)
	}); err != nil || e != 0 {
		return 0, false
	}
	defer conn.Control(func(fd uintptr) { ioctl(fd, syscall.TCSETS, &old) })
	if _, err := tty.WriteString(bgQuery); err != nil {
		return 0, false
	}
	if tty.SetReadDeadline(time.Now().Add(wait)) != nil {
		return 0, false
	}
	var reply []byte
	buf := make([]byte, 256)
	for !da1Reply.Match(reply) {
		n, err := tty.Read(buf)
		reply = append(reply, buf[:n]...)
		if err != nil {
			break
		}
	}
	return parseBackground(reply)
}
