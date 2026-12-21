package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const rollingNowAction = "restart_waiting"

func (a *App) rollingActionRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	var pane core.ID
	switch {
	case strings.TrimSpace(p["agent"]) != "":
		ag, err := a.findAgent(sc, p["agent"])
		if err != nil {
			return row, err
		}
		if ag.PaneID != sc.pane {
			if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
				return row, err
			}
		}
		pane, p["agent"] = ag.PaneID, string(ag.ID)
	case strings.TrimSpace(p["shell"]) != "":
		sp, _, sh, ok := a.State.Pane(core.ID(strings.TrimSpace(p["shell"])))
		if !ok || sh.Kind != core.PaneShell || !sc.allows(sp.ID) {
			return row, fmt.Errorf("no shell tab %q of yours: list_worktrees names them", p["shell"])
		}
		pane = sh.ID
	}
	if pane != "" {
		rp, v, ok := a.State.PaneRolling(pane)
		if !ok {
			return row, errors.New("no rolling restart waits on it: it started under its place's version")
		}
		w := a.rollingWords(v)
		switch rp.Waits {
		case core.RollWaitsAnswer:
			return row, errors.New(w.Who(pane) + " waits for the user's answer: it restarts once they answer")
		case core.RollWaitsStart:
			return row, errors.New(w.Who(pane) + " is starting: it restarts once it has started")
		case core.RollWaitsUnsent:
			return row, errors.New(w.Who(pane) + " has what the user typed into it, not sent: it restarts once they send it, and a restart now would lose it")
		case core.RollWaitsReach:
			return row, errors.New(w.Who(pane) + " can't be reached now: it restarts once it can")
		case core.RollCant:
			return row, errors.New(w.Who(pane) + " can't restart: " + rp.Cant.Why + "; it keeps running, and restarts once that is past")
		case core.RollDidntStart:
			return row, errors.New(w.Who(pane) + " didn't start after its restart: the user's Try Again on its tab starts it, or restart_agents on it")
		}
		p["place"], p["pane"] = string(v.Place), string(pane)
		row.Title, row.Verb, row.Detail = "Restart "+w.Who(pane)+" now", "Restart Now", w.Tool(rp)
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Warn: rp.ForceCuts(), Text: w.Sheet(pane).Lines()})
		return row, nil
	}
	v, err := a.rollingNamed(p["remote_environment"])
	if err != nil {
		return row, err
	}
	w := a.rollingWords(v)
	restarts, cuts := 0, false
	for _, rp := range v.Waiting {
		if sp, _, _, ok := a.State.Pane(rp.PaneID); ok && !sc.allows(sp.ID) {
			return row, errors.New("the rolling restart on " + a.State.PlaceName(v.Place) + " reaches " + sp.Name + "'s tabs too, beyond your space: name your own agent or shell tab")
		}
		if rp.ForceSkips() {
			continue
		}
		restarts++
		cuts = cuts || rp.ForceCuts()
	}
	if restarts == 0 {
		return row, errors.New("each waits for the user (an answer, a message they typed and haven't sent), its start, its place to be reached, or what would stop its new start: nothing restarts now")
	}
	p["agent"], p["place"], p["pane"] = "", string(v.Place), ""
	row.Title, row.Verb = "Restart now what waits on "+a.State.PlaceName(v.Place)+" for "+w.For(), "Restart Now"
	row.Detail = w.ToolRow()
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Warn: cuts, Text: w.Sheet("").Lines()})
	return row, nil
}

func (a *App) rollingNamed(name string) (core.RollingView, error) {
	var waiting []core.RollingView
	for _, v := range a.State.Rollings() {
		if !v.Finished() {
			waiting = append(waiting, v)
		}
	}
	if len(waiting) == 0 {
		return core.RollingView{}, errors.New("no rolling restart waits: every tab runs under its place's version")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if len(waiting) > 1 {
			return core.RollingView{}, errors.New("rolling restarts wait in several places: name one in remote_environment (This Mac for this Mac)")
		}
		return waiting[0], nil
	}
	var names []string
	for _, v := range waiting {
		place := a.State.PlaceName(v.Place)
		names = append(names, place)
		if strings.EqualFold(place, name) || string(v.Place) == name {
			return v, nil
		}
	}
	return core.RollingView{}, errors.New("no rolling restart waits on " + name + ": " + strings.Join(names, ", "))
}
