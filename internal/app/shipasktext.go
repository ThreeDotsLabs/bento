package app

import (
	"cmp"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/shipleft"
)

const shipListWait = 2 * time.Second

type shipAskReads struct {
	turnEnds map[core.ID]time.Time
	waits    map[core.ID]shipAskWait
}

type shipAskWait struct {
	agent   core.ID
	since   time.Time
	started bool
	over    bool
	ticked  time.Time
}

func (w shipAskWait) wakes() (time.Time, bool) {
	if w.over {
		return time.Time{}, false
	}
	if !w.started && w.ticked.IsZero() {
		return w.since, true
	}
	for _, limit := range []time.Duration{shipListWait, shipReadWait} {
		if at := w.since.Add(limit); at.After(w.ticked) {
			return at, true
		}
	}
	return time.Time{}, false
}

func (a *App) askGoes(agentID, item core.ID) bool {
	ag, ok := a.State.Agent(agentID)
	if !ok || ag.Exited {
		return false
	}
	channel := a.hooks != nil && a.hooks.ChannelConnected(ag.PaneID)
	return slices.ContainsFunc(a.State.OutboxNext(&ag, channel), func(it core.OutboxItem) bool { return it.ID == item })
}

func (a *App) shipAskText(now time.Time, ag core.Agent, item core.OutboxItem) (text string, ready bool) {
	wt, ok := a.State.Worktree(ag.WorktreeID)
	if !ok {
		return item.Text, true
	}
	if _, open := a.State.ShipCardOf(wt.ID); open {
		return "", true
	}
	turnEnd := a.shipAsks.turnEnds[ag.ID]
	read := a.gitReadSince(wt.ID, turnEnd)
	if !item.Forced && !a.shipAskWaited(now, ag, item.ID, wt.ID, turnEnd, read) {
		a.apply(now, core.ShipAskReads{AgentID: ag.ID, ItemID: item.ID, On: true})
		return "", false
	}
	a.apply(now, core.ShipAskReads{AgentID: ag.ID, ItemID: item.ID, Goes: true})
	var reads shipleft.Reads = a
	if !a.filesReadSince(wt.ID, turnEnd) && a.commitsReadSince(wt.ID, turnEnd) {
		reads = lateFiles{a}
	}
	facts := shipleft.Of(a.State, reads, wt.ID, ag)
	text = shipleft.RequestFor(facts.Left(), wt.WorkPlace(), ag.Name, a.Host(wt.ID).Words).Text
	if text == "" {
		a.apply(now, core.AddNotice{Notice: core.Notice{WorktreeID: wt.ID, Title: upperFirst(cmp.Or(facts.Left().Less, facts.NothingWords(wt.WorkPlace()))), Info: true}})
	}
	return text, true
}

func (a *App) shipAskWaited(now time.Time, ag core.Agent, item, wt core.ID, turnEnd time.Time, read bool) bool {
	list := a.shipListSince(wt, turnEnd)
	w, waits := a.shipAsks.waits[item]
	switch {
	case waits && !w.since.Before(turnEnd):
		if !w.started {
			w.started = true
			if !read {
				a.LookAgain(wt)
			}
			if sp, _, ok := a.worktreeOf(wt); ok && !list {
				a.refreshPulls(sp.ID)
			}
		}
	case read && list:
		return true
	default:
		w = shipAskWait{agent: ag.ID, since: now}
	}
	waited := now.Sub(w.since)
	w.over = w.over || read && (list || waited >= shipListWait) || waited >= shipReadWait
	if a.shipAsks.waits == nil {
		a.shipAsks.waits = map[core.ID]shipAskWait{}
	}
	a.shipAsks.waits[item] = w
	return w.over
}

func (a *App) tickShipAsks(now time.Time) {
	for item, w := range a.shipAsks.waits {
		ag, ok := a.State.Agent(w.agent)
		if !ok || !hasItem(ag, item) {
			delete(a.shipAsks.waits, item)
			continue
		}
		if w.over {
			continue
		}
		if !a.askGoes(w.agent, item) {
			delete(a.shipAsks.waits, item)
			a.apply(now, core.ShipAskReads{AgentID: w.agent, ItemID: item})
			continue
		}
		w.ticked = now
		a.shipAsks.waits[item] = w
		a.deliverOutbox(now, w.agent)
	}
}

func hasItem(ag core.Agent, item core.ID) bool {
	for _, it := range ag.Outbox {
		if it.ID == item {
			return true
		}
	}
	return false
}
