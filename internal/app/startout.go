package app

import (
	"cmp"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) startCancelled(now time.Time, ev core.StartCancelled) {
	a.cancelStart(now, ev.PaneID)
	if !ev.Restart {
		a.startLeftWaits(ev.RemEnv)
		return
	}
	if _, _, p, ok := a.State.Pane(ev.PaneID); ok && p.Kind == core.PaneAgent {
		a.startAgent(now, ev.PaneID, false)
	}
}

func (a *App) startOut(pane core.ID) bool {
	_, _, p, ok := a.State.Pane(pane)
	return ok && (p.StartRuns() || p.StartStopped())
}

func (a *App) killStart(now time.Time, ag core.Agent) rowResult {
	sp, wt, p, _ := a.State.Pane(ag.PaneID)
	foot := a.State.CancelledFootWords(ag.PaneID)
	out := map[string]string{"cancelled": "start"}
	if r := p.StartedFrom; r != nil {
		out["prompt"] = r.Prompt
		var paths []string
		for _, im := range core.ImagesIn(r.Prompt, r.Images) {
			paths = append(paths, im.Path)
		}
		if len(paths) > 0 {
			out["images"] = strings.Join(paths, ",")
		}
		out["branch"] = wt.Branch
	}
	if err := a.Dispatch(now, core.CancelStart{PaneID: ag.PaneID, By: "kill_agents"}); err != nil {
		return rowResult{Err: err}
	}
	note := foot + ": its tab closed"
	switch {
	case p.StartedFrom == nil:
		note += "; its worktree stays, other work is in it"
	case len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == wt.ID:
		note += "; it ran in " + sp.Name + "'s own folder, which stays"
	case a.State.WorktreePlace(wt).StartIsItsServers() && strings.Contains(foot, "when it answers"):
		note += "; its worktree is removed once " + a.State.PlaceName(wt.RemEnv) + " answers"
	default:
		note += "; its worktree is removed"
	}
	return rowResult{Note: note, Out: out}
}

func (a *App) moveStartRow(ag core.Agent, place core.ID) rowResult {
	_, wt, _, _ := a.State.Pane(ag.PaneID)
	from := a.State.PlaceName(wt.RemEnv)
	if err := a.Dispatch(a.now(), core.MoveStart{PaneID: ag.PaneID, RemEnv: place, By: "move_agent"}); err != nil {
		return rowResult{Err: err}
	}
	return rowResult{Note: "its start stopped on " + from + " and starts again on " + a.State.PlaceName(place) + " with the same prompt: its tab says how it goes"}
}

func (a *App) moveStartRowAsked(row core.ApprovalItem, ag core.Agent, remEnv core.ID, p map[string]string) (core.ApprovalItem, error) {
	if why := a.State.MoveStartRefused(ag.PaneID, remEnv, nil, a.now()); why != "" {
		return row, errors.New(why)
	}
	_, own, _, _ := a.State.Pane(ag.PaneID)
	name, to := cmp.Or(ag.Name, string(core.AgentClaude)), a.State.PlaceName(remEnv)
	p["agent"], p["place"] = string(ag.ID), string(remEnv)
	row.Title = "Move " + name + "'s start to " + to
	row.Detail = "at once · its start on " + a.State.PlaceName(own.RemEnv) + " stops and its worktree goes; the same prompt starts on " + to
	return row, nil
}

func (a *App) startLeftWaits(remEnv core.ID) {
	h, ok := a.State.RemEnv(remEnv)
	if !ok {
		return
	}
	for _, wt := range a.State.StartLeftOn(remEnv) {
		if !wt.Removing && wt.StartLeft.Failed == "" {
			a.reachCloseLater(h, "")
			return
		}
	}
}
