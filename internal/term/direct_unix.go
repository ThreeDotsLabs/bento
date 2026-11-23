//go:build darwin || linux

package term

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

type ptyNow struct {
	raw syscall.RawConn
	p   []byte
	n   int
	err error
	fn  func(fd uintptr) bool
}

func newPtyNow(f *os.File) *ptyNow {
	if f == nil {
		return nil
	}
	raw, err := f.SyscallConn()
	if err != nil {
		return nil
	}
	w := &ptyNow{raw: raw}
	w.fn = w.try
	return w
}

func (w *ptyNow) write(p []byte) (int, error) {
	w.p, w.n, w.err = p, 0, nil
	if err := w.raw.Write(w.fn); err != nil {
		w.p = nil
		return 0, err
	}
	w.p = nil
	return w.n, w.err
}

func (w *ptyNow) try(fd uintptr) bool {
	flags, err := unix.FcntlInt(fd, unix.F_GETFL, 0)
	if err != nil {
		return true
	}
	if flags&unix.O_NONBLOCK == 0 {
		if !ttyTakes(int(fd), len(w.p)) {
			return true
		}
		w.n, w.err = writeAll(int(fd), w.p)
		return true
	}
	for len(w.p) > 0 {
		n, err := syscall.Write(int(fd), w.p)
		if n > 0 {
			w.n += n
			w.p = w.p[n:]
		}
		switch {
		case err == syscall.EINTR:
			continue
		case err == syscall.EAGAIN:
			return true
		case err != nil:
			w.err = err
			return true
		case n <= 0:
			return true
		}
	}
	return true
}

func writeAll(fd int, p []byte) (int, error) {
	done := 0
	for done < len(p) {
		n, err := syscall.Write(fd, p[done:])
		if n > 0 {
			done += n
		}
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return done, err
		}
		if n <= 0 {
			break
		}
	}
	return done, nil
}
