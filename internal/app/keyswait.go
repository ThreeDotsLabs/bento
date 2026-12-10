package app

import (
	"sync"
	"sync/atomic"
	"time"
)

const keysStuckAfter = 2 * time.Second

type keysWatch struct {
	say   func(id, event string, waited time.Duration)
	id    *atomic.Pointer[string]
	start time.Time
	mu    sync.Mutex
	timer *time.Timer
	said  bool
}

func watchKeys(say func(id, event string, waited time.Duration), id *atomic.Pointer[string]) *keysWatch {
	w := &keysWatch{say: say, id: id, start: time.Now()}
	if say == nil {
		return w
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.timer = time.AfterFunc(keysStuckAfter, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.timer == nil {
			return
		}
		w.said = true
		w.say(w.name(), "keys waiting", time.Since(w.start))
	})
	return w
}

func (w *keysWatch) done(delivered bool) {
	if w.say == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.timer.Stop()
	w.timer = nil
	if !w.said {
		return
	}
	event := "keys went"
	if !delivered {
		event = "keys dropped"
	}
	w.say(w.name(), event, time.Since(w.start))
}

func (w *keysWatch) name() string {
	if id := w.id.Load(); id != nil {
		return *id
	}
	return ""
}

func (a *App) logKeys(remEnv, id, event string, waited time.Duration) {
	log := a.LinkLog
	if log == nil {
		return
	}
	e := LinkLogEntry{At: a.now(), RemEnv: remEnv, Terminal: id, Event: event, WaitedMs: int(waited / time.Millisecond)}
	a.background(func() { log.Record(e) })
}
