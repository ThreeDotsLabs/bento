package docker

import (
	"io"
	"sync/atomic"
	"time"
)

const bridgeSlow = time.Second

type stallWatch struct {
	slow   time.Duration
	note   func(format string, args ...any)
	keysAt atomic.Int64
}

func (w *stallWatch) copyKeys(dst io.Writer, src io.Reader) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
			w.keysAt.CompareAndSwap(0, time.Now().UnixNano())
		}
		if err != nil {
			return
		}
	}
}

func (w *stallWatch) copyOutput(dst io.Writer, src io.Reader) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			read := time.Now()
			if at := w.keysAt.Swap(0); at != 0 {
				if wait := read.Sub(time.Unix(0, at)); wait > w.slow {
					w.say("the container answered keys after %s", wait.Round(time.Millisecond))
				}
			}
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
			if took := time.Since(read); took > w.slow {
				w.say("the terminal took %s to take %d bytes of the container's output", took.Round(time.Millisecond), n)
			}
		}
		if err != nil {
			return
		}
	}
}

func (w *stallWatch) say(format string, args ...any) {
	if w.note != nil {
		w.note(format, args...)
	}
}
