package main

import (
	"fmt"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

type leaveGate struct {
	needs   atomic.Bool
	allowed atomic.Bool
	held    atomic.Bool
	restart atomic.Bool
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
