package app

import (
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

var stoppedAtStep = map[string]func(*reportpb.Usage){
	stepVM:                  func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Vm++ },
	"The VM's folders":      func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Vm++ },
	stepGit:                 func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Worktree++ },
	stepApprovals:           func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Approvals++ },
	"Image recipe":          func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Image++ },
	stepImage:               func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Image++ },
	"Helper":                func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Image++ },
	"Image user":            func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Image++ },
	"Packages":              func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Packages++ },
	stepTools:               func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Tools++ },
	"Tools: first use":      func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Tools++ },
	stepServices:            func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Services++ },
	stepClaude:              func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.AgentProgram++ },
	stepCodex:               func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.AgentProgram++ },
	"Claude config":         func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.AgentProgram++ },
	stepVolumes:             func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Volumes++ },
	"Volumes from your Mac": func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Volumes++ },
	stepContainer:           func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Container++ },
	"Secrets and boot":      func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Container++ },
	"Docker socket group":   func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.Container++ },
	stepProfile:             func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.MacSandboxRules++ },
}

var stoppedCause = map[core.StopCause]func(*reportpb.Usage){
	core.CauseSetting: func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Cause.SpaceSetting++ },
	core.CauseMac:     func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Cause.ThisMac++ },
	core.CauseNetwork: func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Cause.Network++ },
	core.CauseOther:   func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Cause.NotToldApart++ },
}

func (a *App) countStopped(s *sandboxStart, stop *core.StartStop, err error) {
	at, ok := stoppedAtStep[s.at]
	if !ok {
		at = func(u *reportpb.Usage) { u.Sandboxes.StartStopped.AtStep.AnotherStep++ }
	}
	a.Analytics.CountBy(s.actor, at)
	cause := core.CauseOther
	var down engineDown
	switch {
	case stop != nil:
		cause = stop.Cause
	case errors.As(err, &down), s.at == "Engine", noSpace(err.Error()):
		cause = core.CauseMac
	case sandbox.LooksOffline(err.Error()):
		cause = core.CauseNetwork
	}
	a.Analytics.CountBy(s.actor, stoppedCause[cause])
	t := &a.sbx.stopped
	t.mu.Lock()
	if t.at == nil {
		t.at = map[core.ID]time.Time{}
	}
	if _, waiting := t.at[s.paneID]; !waiting {
		t.at[s.paneID] = a.clock()
	}
	t.mu.Unlock()
}

func (a *App) ranAfterStop(pane core.ID) {
	t := &a.sbx.stopped
	t.mu.Lock()
	at, stopped := t.at[pane]
	delete(t.at, pane)
	t.mu.Unlock()
	if stopped {
		a.Analytics.Took(a.clock().Sub(at), func(t *reportpb.Timings) *reportpb.Spread { return t.SandboxStoppedUntilRunning })
	}
}

func (a *App) closedWhileStopped(panes []core.ID) {
	t := &a.sbx.stopped
	for _, id := range panes {
		t.mu.Lock()
		_, stopped := t.at[id]
		delete(t.at, id)
		t.mu.Unlock()
		if stopped {
			a.count(func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Then.TabClosed++ })
		}
	}
}
