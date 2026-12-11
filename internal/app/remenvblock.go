package app

import (
	"bytes"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type remEnvBlocks struct {
	mu    sync.Mutex
	by    map[core.ID]*remEnvBlock
	terms map[string]core.ID
}

type remEnvBlock struct {
	block            remenv.LinesBlock
	reader           remenv.BlockReader
	term             *term.Session
	termID           string
	front, frontSeen bool
	unsent           []byte
}

func (bs *remEnvBlocks) of(id core.ID) *remEnvBlock {
	if bs.by == nil {
		bs.by = map[core.ID]*remEnvBlock{}
	}
	x := bs.by[id]
	if x == nil {
		x = &remEnvBlock{}
		bs.by[id] = x
	}
	return x
}

func (a *App) watchRemEnvBlock(id core.ID, s *term.Session) {
	bs := &a.remEnvsState().blocks
	bs.mu.Lock()
	x := bs.of(id)
	x.term, x.reader, x.front, x.frontSeen, x.unsent = s, remenv.BlockReader{}, false, false, nil
	bs.mu.Unlock()
	s.Watch(&remEnvBlockWatch{a: a, id: id, s: s})
}

type remEnvBlockWatch struct {
	a  *App
	id core.ID
	s  *term.Session
}

func (w *remEnvBlockWatch) Feed(p []byte) {
	bs := &w.a.remEnvsState().blocks
	now := w.a.now()
	bs.mu.Lock()
	x := bs.by[w.id]
	if x == nil || x.term != w.s {
		bs.mu.Unlock()
		return
	}
	was := x.block.Running
	for _, line := range x.reader.Lines(p) {
		x.block.Read(line, now)
		if x.block.Running && x.front {
			x.frontSeen = true
		}
	}
	ended := was && !x.block.Running
	bs.mu.Unlock()
	if ended {
		w.a.remEnvBlockEnded(w.id)
	}
}

func (a *App) keepRemEnvBlockTerm(id core.ID, termID string) {
	bs := &a.remEnvsState().blocks
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.terms == nil {
		bs.terms = map[string]core.ID{}
	}
	bs.terms[termID] = id
	bs.of(id).termID = termID
}

func (bs *remEnvBlocks) front(termID string, on bool) (id core.ID, ended bool) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	id, ok := bs.terms[termID]
	if !ok {
		return "", false
	}
	x := bs.of(id)
	x.front = on
	switch {
	case on && x.block.Running:
		x.frontSeen = true
	case !on && x.block.Running && x.frontSeen:
		x.block.Ended(false)
		return id, true
	}
	return id, false
}

func (a *App) beginRemEnvBlock(id core.ID, typed remenv.RootLines) {
	bs := &a.remEnvsState().blocks
	bs.mu.Lock()
	defer bs.mu.Unlock()
	x := bs.of(id)
	x.block.Begin(typed, a.now())
	x.frontSeen = false
	x.unsent = []byte(typed.RunCommand())
}

func (a *App) remEnvBlockKeys(id core.ID, keys []byte, delivered bool) {
	bs := &a.remEnvsState().blocks
	bs.mu.Lock()
	x := bs.by[id]
	if x == nil {
		bs.mu.Unlock()
		return
	}
	n := blockKeys(x.unsent, keys)
	if n == 0 {
		bs.mu.Unlock()
		return
	}
	if delivered {
		x.unsent = x.unsent[n:]
		bs.mu.Unlock()
		return
	}
	x.unsent = nil
	stopped := x.block.Running
	x.block.Ended(true)
	bs.mu.Unlock()
	if stopped {
		a.remEnvBlockEnded(id)
	}
}

func blockKeys(unsent, keys []byte) int {
	switch {
	case len(unsent) == 0 || len(keys) == 0:
		return 0
	case bytes.HasPrefix(unsent, keys):
		return len(keys)
	case bytes.HasPrefix(keys, unsent):
		return len(unsent)
	}
	return 0
}

func (a *App) remEnvBlockRunning(id core.ID) bool {
	return a.RemEnvLinesBlock(id).Running
}

func (a *App) RemEnvLinesBlock(id core.ID) remenv.LinesBlock {
	ht := a.remEnvsState()
	t := ht.terms[id]
	ended := false
	if t != nil {
		ended, _ = t.Exited()
	}
	bs := &ht.blocks
	bs.mu.Lock()
	x := bs.by[id]
	var out remenv.LinesBlock
	var termID string
	stopped := false
	if x != nil {
		if x.block.Running && (t == nil || t != x.term || ended) {
			x.block.Ended(true)
			stopped = true
		}
		out, termID = x.block, x.termID
		out.Lines = append([]remenv.BlockLine(nil), x.block.Lines...)
	}
	bs.mu.Unlock()
	if r := ht.setups[id]; stopped && r != nil {
		r.poke(wakeMsg{})
	}
	out.Terminal = t != nil
	if termID != "" && out.Running {
		out.Password, _ = ht.passwordOf(termID)
	}
	return out
}

func (a *App) remEnvBlockEnded(id core.ID) {
	a.postIfRoom(func() {
		if r := a.remEnvsState().setups[id]; r != nil {
			r.poke(wakeMsg{})
		}
	})
}

func (bs *remEnvBlocks) drop(id core.ID) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	delete(bs.by, id)
	for t, h := range bs.terms {
		if h == id {
			delete(bs.terms, t)
		}
	}
}
