package ui

import "time"

type outputWatcher interface {
	SetWatched(bool)
}

type paceWatcher interface {
	SetWatchEvery(time.Duration)
}

const tileRedrawEvery = 100 * time.Millisecond

type termWatch struct {
	frame uint64
	drawn map[outputWatcher]watchMark
}

type watchMark struct {
	frame uint64
	whole bool
	told  time.Duration
}

func (w *termWatch) newFrame() {
	for t, m := range w.drawn {
		if m.frame < w.frame {
			t.SetWatched(false)
			delete(w.drawn, t)
		}
	}
	w.frame++
}

func (w *termWatch) drew(t Terminal) { w.mark(t, true) }

func (w *termWatch) drewTile(t Terminal) { w.mark(t, false) }

func (w *termWatch) mark(t Terminal, whole bool) {
	ow, ok := t.(outputWatcher)
	if !ok {
		return
	}
	m, watched := w.drawn[ow]
	if !watched {
		if w.drawn == nil {
			w.drawn = make(map[outputWatcher]watchMark)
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
		pace = tileRedrawEvery
	}
	if pw, ok := t.(paceWatcher); ok && pace != m.told {
		pw.SetWatchEvery(pace)
	}
	m.told = pace
	w.drawn[ow] = m
}
