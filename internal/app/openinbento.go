package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) openInBento(now time.Time, ev core.OpenInBentoRequested) {
	full := expandPath(a.Files, ev.Path)
	if wt, rel, ok := a.worktreeOfFile(a.patientLook(), full); ok && rel != "" {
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
