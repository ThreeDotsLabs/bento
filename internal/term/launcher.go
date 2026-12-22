package term

import (
	"bytes"
	"sync"
)

const LauncherOSC = "7502"

var launcherIntro = []byte("\x1b]" + LauncherOSC + ";")

const launcherNotesMax = 32

const launcherHeldMax = 256 << 10

type launcherNotes struct {
	mu     sync.Mutex
	scan   markScanner
	bodies []string
	done   bool
	holds  bool
	asked  bool
	held   []byte
}

func (l *launcherNotes) feed(chunk []byte) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return chunk
	}
	if l.scan.intro == nil {
		l.scan.intro = launcherIntro
	}
	asIs := !l.holds
	if asIs && len(l.scan.partial) == 0 && bytes.IndexByte(chunk, 0x1b) < 0 {
		return chunk
	}
	var draw []byte
	l.scan.each(chunk, func(b []byte) {
		switch {
		case asIs:
		case l.holds && l.asked:
			l.hold(b)
		default:
			draw = append(draw, b...)
		}
	}, func(body []byte) {
		if len(l.bodies) < launcherNotesMax {
			l.bodies = append(l.bodies, string(body))
		}
		switch kind, _, _ := bytes.Cut(body, []byte(";")); string(kind) {
		case "asking":
			l.asked = true
		case "exec":
			l.done, l.holds, l.held = true, false, nil
		case "failed":
			draw = append(draw, l.held...)
			l.holds, l.held = false, nil
		}
	})
	if asIs {
		return chunk
	}
	if !l.holds {
		draw = append(draw, l.scan.partial...)
	}
	return draw
}

func (l *launcherNotes) hold(b []byte) {
	l.held = append(l.held, b...)
	over := len(l.held) - launcherHeldMax
	if over <= 0 {
		return
	}
	cut := over + launcherHeldMax/2
	if i := bytes.IndexByte(l.held[cut:], '\n'); i >= 0 {
		cut += i + 1
	}
	l.held = append([]byte(nil), l.held[cut:]...)
}

func (l *launcherNotes) programDrew() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done || len(l.bodies) > 0 {
		return nil
	}
	l.done = true
	return l.letGo()
}

func (l *launcherNotes) release() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.letGo()
}

func (l *launcherNotes) letGo() []byte {
	if !l.holds {
		return nil
	}
	out := append(l.held, l.scan.partial...)
	l.holds, l.held = false, nil
	return out
}

func (l *launcherNotes) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.bodies...)
}

func (s *Session) LauncherNotes() []string { return s.launcher.all() }
