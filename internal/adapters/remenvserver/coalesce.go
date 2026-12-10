package remenvserver

import (
	"time"

	"golang.org/x/sys/unix"
)

const (
	fullRead     = 1000
	coalesceWait = 200 * time.Microsecond
	coalesceMax  = 31 << 10
)

func (t *terminal) readMore(buf []byte) int {
	conn, err := t.pty.SyscallConn()
	if err != nil {
		return 0
	}
	got := 0
	_ = conn.Read(func(fd uintptr) bool {
		for got < len(buf) {
			if !readable(int(fd), coalesceWait) {
				return true
			}
			n, err := unix.Read(int(fd), buf[got:])
			if n <= 0 || err != nil {
				return true
			}
			got += n
			if n < fullRead {
				return true
			}
		}
		return true
	})
	return got
}

func readable(fd int, wait time.Duration) bool {
	if fd < 0 || fd >= unix.FD_SETSIZE {
		return false
	}
	var set unix.FdSet
	set.Zero()
	set.Set(fd)
	tv := unix.NsecToTimeval(wait.Nanoseconds())
	n, err := unix.Select(fd+1, &set, nil, nil, &tv)
	return err == nil && n > 0
}
