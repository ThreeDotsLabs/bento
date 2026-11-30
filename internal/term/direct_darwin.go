package term

import (
	"os"

	"golang.org/x/sys/unix"
)

const fionread = 0x4004667f

const ttyFits = 512

func ttyTakes(fd, n int) bool {
	t, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil || t.Lflag&unix.ICANON != 0 {
		return false
	}
	queued, err := unix.IoctlGetInt(fd, fionread)
	if err != nil || queued < 0 {
		return false
	}
	return queued+n <= ttyFits
}

func pollMaster(f *os.File) (*os.File, error) { return f, nil }
