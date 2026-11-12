package app

import (
	"encoding/json"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) blockedInSandbox(now time.Time, ev agent.Event) {
	if _, ok := a.sbx.containers[ev.PaneID]; !ok {
		return
	}
	_, _, p, ok := a.State.Pane(ev.PaneID)
	if !ok {
		return
	}
	var got []core.BlockedAttempt
	if err := json.Unmarshal([]byte(ev.Prompt), &got); err != nil || len(got) > 256 {
		return
	}
	ps := p.Sandbox
	more := tries(got) - tries(ps.Blocked)
	ps.Blocked = got
	a.apply(now, core.SetPaneSandbox{PaneID: ev.PaneID, Sandbox: ps})
	if more > 0 && len(got) > 0 {
		a.apply(now, core.NoteBlock{PaneID: ev.PaneID, Kind: core.BlockAddress, Detail: got[0].Addr, Count: more, Where: ps.Type.Name(), At: now})
	}
}

func tries(b []core.BlockedAttempt) int {
	n := 0
	for _, x := range b {
		n += x.Count
	}
	return n
}
