package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) openInBento(now time.Time, ev core.OpenInBentoRequested) {
	full := expandPath(a.Files, ev.Path)
	a.afterReads(func(l *pathLook) { a.openInBentoBy(l, now, ev, full) })
}

func (a *App) openInBentoBy(l *pathLook, now time.Time, ev core.OpenInBentoRequested, full string) {
	wt, rel, ok := a.worktreeOfFile(l, full)
	if l.reading() {
		return
	}
	if ok && rel != "" {
		a.apply(now, core.OpenFile{WorktreeID: wt.ID, Path: rel, Line: ev.Line, Pin: true})
		return
	}
	if wt, ok := a.State.ActiveWorktree(); ok {
		a.apply(now, core.OpenFile{WorktreeID: wt.ID, Path: full, Line: ev.Line, Scratch: true, Pin: true})
		return
	}
	if a.OpenFile != nil {
		_ = a.OpenFile(full)
	}
}
