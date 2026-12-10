//go:build darwin || linux

package ptymode

import (
	"os"

	"golang.org/x/sys/unix"
)

func SecretPrompt(lflag uint64) bool {
	return lflag&uint64(unix.ICANON) != 0 && lflag&uint64(unix.ECHO) == 0
}

func PasswordPrompt(pty *os.File) (on, known bool) {
	if pty == nil {
		return false, false
	}
	conn, err := pty.SyscallConn()
	if err != nil {
		return false, false
	}
	var t *unix.Termios
	var ioctlErr error
	if err := conn.Control(func(fd uintptr) { t, ioctlErr = unix.IoctlGetTermios(int(fd), getTermios) }); err != nil || ioctlErr != nil {
		return false, false
	}
	return SecretPrompt(uint64(t.Lflag)), true
}
