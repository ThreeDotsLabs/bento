package soundout

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Output struct {
	Known bool
	None  bool
	Name  string
	Muted bool
}

type Watcher struct {
	last   atomic.Pointer[Output]
	looked atomic.Int64
	poke   chan struct{}
	once   sync.Once
	stop   chan struct{}
	wake   func()
}

const Idle = 2 * time.Second

const Every = 300 * time.Millisecond

func Watch(wake func()) *Watcher {
	w := &Watcher{stop: make(chan struct{}), poke: make(chan struct{}, 1), wake: wake}
	crash.Go("reading the sound output", w.run)
	return w
}

func (w *Watcher) Now() Output {
	if w == nil {
		return Output{}
	}
	w.looked.Store(time.Now().UnixNano())
	select {
	case w.poke <- struct{}{}:
	default:
	}
	if o := w.last.Load(); o != nil {
		return *o
	}
	return Output{}
}

func (w *Watcher) Stop() {
	if w == nil {
		return
	}
	w.once.Do(func() { close(w.stop) })
}

func (w *Watcher) run() {
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		o := read()
		if prev := w.last.Load(); prev == nil || *prev != o {
			w.last.Store(&o)
			if w.wake != nil {
				w.wake()
			}
		}
		select {
		case <-w.stop:
			return
		case <-t.C:
		}
		if time.Since(time.Unix(0, w.looked.Load())) > Idle {
			select {
			case <-w.stop:
				return
			case <-w.poke:
			}
		}
	}
}
