package main

import (
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

type leaveGate struct {
	needs    atomic.Bool
	allowed  atomic.Bool
	held     atomic.Bool
	restart  atomic.Bool
	answered atomic.Int32
}

func (g *leaveGate) answer(afterMoves bool) {
	if afterMoves {
		g.answered.Store(1)
		return
	}
	g.answered.Store(2)
}

func (g *leaveGate) takeAnswer() (afterMoves, ok bool) {
	switch g.answered.Swap(0) {
	case 1:
		return true, true
	case 2:
		return false, true
	}
	return false, false
}

func (g *leaveGate) mayClose(restarting *atomic.Bool) bool {
	if g.allowed.Load() || !g.needs.Load() {
		return true
	}
	g.restart.Store(restarting.Swap(false))
	g.held.Store(true)
	return false
}

func (g *leaveGate) take() (restart, held bool) {
	if !g.held.Swap(false) {
		return false, false
	}
	return g.restart.Load(), true
}

func (g *leaveGate) allow(restart bool, restarting *atomic.Bool) {
	g.allowed.Store(true)
	if restart {
		restarting.Store(true)
	}
}

type fileWriter interface {
	WriteFileNow(wt core.ID, path, text string) error
}

func writeUnsaved(w fileWriter, files []ui.UnsavedFile) []string {
	var failed []string
	for _, f := range files {
		if err := w.WriteFileNow(f.Worktree, f.Path, f.Text); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", f.Path, err))
		}
	}
	return failed
}

type dispatcher interface {
	Dispatch(now time.Time, cmd core.Command) error
}

func keepSheetAtQuit(d dispatcher, sheet core.KeepSheetAtQuit, now time.Time) {
	if err := d.Dispatch(now, sheet); err != nil {
		log.Printf("not kept on quit: the New Worktree sheet: %v", err)
	}
}
