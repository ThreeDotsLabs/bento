package term

import (
	"bytes"
	"sync"
)

const LauncherOSC = "7502"

var launcherIntro = []byte("\x1b]" + LauncherOSC + ";")

const launcherNotesMax = 32

type launcherNotes struct {
	mu     sync.Mutex
	scan   markScanner
	bodies []string
	done   bool
}

func (l *launcherNotes) feed(chunk []byte, drew bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return
	}
	if l.scan.intro == nil {
		l.scan.intro = launcherIntro
	}
	if len(l.scan.partial) > 0 || bytes.IndexByte(chunk, 0x1b) >= 0 {
		l.scan.each(chunk, func([]byte) {}, func(body []byte) {
			if len(l.bodies) < launcherNotesMax {
				l.bodies = append(l.bodies, string(body))
			}
			if bytes.HasPrefix(body, []byte("exec;")) {
				l.done = true
			}
		})
	}
	if drew && len(l.bodies) == 0 {
		l.done = true
	}
}

func (l *launcherNotes) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.bodies...)
}

func (s *Session) LauncherNotes() []string { return s.launcher.all() }
