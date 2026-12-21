package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) fileWaits(spaceID core.ID) *core.FileWaits {
	return a.State.StartStops(spaceID)
}

func (a *App) stopsForFile(now time.Time, pane, spaceID core.ID) bool {
	w := a.fileWaits(spaceID)
	if w == nil {
		return false
	}
	a.stopForFile(now, pane, w)
	return true
}

func (a *App) stopForFile(now time.Time, pane core.ID, w *core.FileWaits) {
	a.unqueue(pane)
	if sp, _, p, ok := a.State.Pane(pane); ok && p.Kind == core.PaneShell {
		a.apply(now, core.SetPaneSandbox{PaneID: pane, Sandbox: core.PaneSandbox{Type: a.paneSandbox(sp, p).Type, Phase: core.PhaseBlocked, Problem: w.Error()}})
	}
	a.apply(now, core.SetPaneStart{PaneID: pane, Error: w.Error(), Waits: true})
}

func (a *App) goOnAnswered(now time.Time) {
	panes := a.State.StoppedForFileAnswered()
	for _, id := range panes {
		if _, _, p, _ := a.State.Pane(id); p.Kind != core.PaneAgent || !a.boot.deferred {
			a.apply(now, core.RestartPane{PaneID: id, Cause: core.RestartAfterAnswer})
			continue
		}
		a.apply(now, core.SetPaneStart{PaneID: id, At: now})
		a.unqueue(id)
		a.boot.queue = append(a.boot.queue, id)
		a.boot.done = time.Time{}
		a.queueStart(now, id, false)
	}
	if len(panes) > 0 {
		a.noteQueue(now)
	}
}

func fileWaitsNotice(sp core.Space, title string, w *core.FileWaits) core.AddNotice {
	return core.AddNotice{Notice: core.Notice{Kind: core.TeamNoticeKind, Title: title, Body: said.Of(w) + ": nothing starts in " + sp.Name + " until you answer.",
		SpaceID: sp.ID, SpacePath: sp.Path}}
}

type toolWaits struct{ w *core.FileWaits }

func (e toolWaits) Error() string { return e.w.ToolWords() }
func (e toolWaits) Unwrap() error { return e.w }

func (a *App) rowWaits(it core.ApprovalItem) *core.FileWaits {
	p := it.Params
	var space core.ID
	inWorktree := func(id string) {
		if sp, _, ok := a.worktreeOf(core.ID(id)); ok {
			space = sp.ID
		}
	}
	ofAgent := func(id string) {
		if ag, ok := a.State.Agent(core.ID(id)); ok {
			space = ag.SpaceID
		}
	}
	switch it.Kind {
	case core.KindCreateWorktree:
		space = core.ID(p["space"])
	case core.KindOpenTab:
		switch {
		case p[core.TabParamFork] != "":
			ofAgent(p[core.TabParamFork])
		case p[core.TabParamWhat] == core.TabRemEnvAgent:
			space = core.ID(p[remEnvAgentParamSpace])
		case p[core.TabParamWhat] == core.TabRemEnvConversation:
			inWorktree(p[remEnvConvParamWorktree])
		case p[core.TabParamWhat] == core.TabAgent,
			p[core.TabParamWhat] == core.TabShell && p[core.TabParamInSandbox] == "true":
			inWorktree(p[core.TabParamWorktree])
		}
	case core.KindRestartAgent:
		ofAgent(p["agent"])
	case core.KindRunOnMac:
		if p[core.RunParamWhat] == core.RunWhatRun {
			inWorktree(p[core.RunParamWorktree])
		}
	}
	if space == "" {
		return nil
	}
	return a.fileWaits(space)
}

func (a *App) upgradeNotice(now time.Time) {
	if !a.State.Sandboxing.RecordsSince.IsZero() {
		return
	}
	var waiting []core.Space
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		if sp.Team.Why == core.TeamWaitsNoRecord && a.State.NeverAnswered(sp.ID) {
			waiting = append(waiting, *sp)
		}
	}
	a.apply(now, core.KeepRecordsSince{At: now})
	switch len(waiting) {
	case 0:
		return
	case 1:
		sp := waiting[0]
		a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.TeamNoticeKind, Title: (&core.FileWaits{Space: sp.Name}).Error(),
			Body: oswords.Say("bento now asks before a repository's settings reach your Mac. What " + sp.Name + " used stays in use until you answer."), SpaceID: sp.ID, SpacePath: sp.Path}})
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.FilesWaitNoticeKind, Title: fmt.Sprintf("%d spaces' files need your review", len(waiting)),
		Body: oswords.Say("bento now asks before a repository's settings reach your Mac. Each space asks once, and what it used stays in use until you answer."), SpaceID: waiting[0].ID, SpacePath: waiting[0].Path}})
}

func (a *App) allowStaged(caller core.ID, rows []core.ApprovalItem, space core.ID) bool {
	allows := func(it core.ApprovalItem) bool {
		return it.Params[changeParamTeamAllow] == "true" && it.Params[core.ChangeParamSpace] == string(space)
	}
	if slices.ContainsFunc(rows, allows) {
		return true
	}
	card, ok := a.State.CardOf(caller)
	return ok && slices.ContainsFunc(card.Items, allows)
}
