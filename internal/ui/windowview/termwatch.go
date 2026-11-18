package windowview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type OutputWatcher interface {
	SetWatched(bool)
}

type PaceWatcher interface {
	SetWatchEvery(time.Duration)
}

const TileRedrawEvery = 100 * time.Millisecond

type TermWatch struct {
	frame uint64
	drawn map[OutputWatcher]watchMark
}

type watchMark struct {
	frame uint64
	whole bool
	told  time.Duration
}

func (w *TermWatch) NewFrame() {
	for t, m := range w.drawn {
		if m.frame < w.frame {
			t.SetWatched(false)
			delete(w.drawn, t)
		}
	}
	w.frame++
}

func (w *TermWatch) Drew(t uiview.Terminal) { w.mark(t, true) }

func (w *TermWatch) DrewTile(t uiview.Terminal) { w.mark(t, false) }

func (w *TermWatch) mark(t uiview.Terminal, whole bool) {
	ow, ok := t.(OutputWatcher)
	if !ok {
		return
	}
	m, watched := w.drawn[ow]
	if !watched {
		if w.drawn == nil {
			w.drawn = make(map[OutputWatcher]watchMark)
		}
		ow.SetWatched(true)
		m.told = -1
	}
	if m.frame != w.frame {
		m.frame, m.whole = w.frame, whole
	} else {
		m.whole = m.whole || whole
	}
	pace := time.Duration(0)
	if !m.whole {
		pace = TileRedrawEvery
	}
	if pw, ok := t.(PaceWatcher); ok && pace != m.told {
		pw.SetWatchEvery(pace)
	}
	m.told = pace
	w.drawn[ow] = m
}
