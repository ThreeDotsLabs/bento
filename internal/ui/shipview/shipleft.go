package shipview

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/shipleft"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type shipReads struct{ u *ShipView }

func (r shipReads) Dirty(wt core.ID) (core.Dirty, bool) { return r.u.DirtyRead(wt) }

func (r shipReads) Freshness(wt core.ID) (core.Freshness, bool) { return r.u.FreshnessOf(wt) }

func (r shipReads) Host(wt core.ID) forge.HostView { return uiview.HostOf(r.u.Pulls(), wt) }

func (r shipReads) HostState(wt core.ID) forge.HostState {
	if r.u.Pulls() == nil {
		return forge.HostState{}
	}
	return r.u.Pulls().HostState(wt)
}

func (r shipReads) KnownPullRequests(wt core.ID) (forge.PRList, bool) {
	if r.u.Pulls() == nil {
		return forge.PRList{}, false
	}
	return r.u.Pulls().KnownPullRequests(wt)
}

func (u *ShipView) shipFacts(wt core.ID, ag core.Agent) shipleft.Facts {
	return shipleft.Of(u.State(), shipReads{u}, wt, ag)
}

func (u *ShipView) ShipGoes(wt core.ID) (pr string, remote bool) {
	return shipleft.Goes(u.State(), shipReads{u}, wt)
}

func (u *ShipView) ShipLeftFor(wt core.ID, ag core.Agent) shipleft.Left {
	return u.shipFacts(wt, ag).Left()
}

type ByHand struct {
	shipleft.Left
	Label string
	PR    bool
	Why   string
}

func (u *ShipView) ShipByHand(wt core.Worktree) ByHand {
	by := ByHand{Label: "Ship…"}
	f, known := shipleft.In(u.State(), shipReads{u}, wt.ID)
	by.Left = f.Left()
	if _, open := u.State().ShipCardOf(wt.ID); open || !known {
		return by
	}
	switch {
	case by.Commit || by.Push:
	case by.Left.PR != "" && u.Pulls() != nil:
		by.PR, by.Label = true, "Create "+u.WordsOf(wt.ID).PRTitle+"…"
	case !u.moreMayBe(wt.ID, f):
		by.Why = f.NothingWords(wt.WorkPlace())
	}
	return by
}

func (u *ShipView) DrawnByHand(at string, wt core.Worktree) ByHand {
	by := u.ShipByHand(wt)
	u.LookAgain(at, wt.ID, by.Why != "")
	return by
}

func (u *ShipView) moreMayBe(wt core.ID, f shipleft.Facts) bool {
	if fr, _ := u.FreshnessOf(wt); f.Remote && !fr.UnpushedKnown() {
		return true
	}
	return slices.ContainsFunc(u.State().Agents, func(ag core.Agent) bool { return ag.WorktreeID == wt && ag.InTurn() })
}

const aFrame = 50 * time.Millisecond

func (u *ShipView) CommitsWithNoPR(wt core.ID, ag core.Agent) (n int, unread bool) {
	at, ok := u.WorktreeByID(wt)
	if !ok || at.PR.NoSuggest || u.Pulls() == nil {
		return 0, false
	}
	f := u.shipFacts(wt, ag)
	if !f.OnOrigin || f.PR == "" || f.PRsOff != "" {
		return 0, false
	}
	fr, _ := u.FreshnessOf(wt)
	if at.PR.Had == at.Branch && fr.PR == nil {
		return 0, false
	}
	list, known := u.Pulls().KnownPullRequests(wt)
	switch {
	case known && !list.ListedAt.IsZero() && !list.ListedAt.Before(fr.PushedSeen.Add(-aFrame)):
		return fr.PushedAhead, false
	case known && list.Err == "", list.Loading && list.Err == "":
		return 0, false
	}
	return fr.PushedAhead, true
}

func (u *ShipView) NothingToAsk(wt core.ID, ag core.Agent) string {
	f := u.shipFacts(wt, ag)
	switch l := f.Left(); {
	case !l.Nothing():
		return ""
	case l.Less != "":
		return l.Less
	}
	place := ""
	if at, ok := u.WorktreeByID(wt); ok {
		place = at.WorkPlace()
	}
	return f.NothingWords(place)
}

func (u *ShipView) ShipRequestOf(wt core.Worktree, ag core.Agent) shipleft.Request {
	return shipleft.RequestFor(u.ShipLeftFor(wt.ID, ag), wt.WorkPlace(), ag.Name, u.WordsOf(wt.ID))
}

func (u *ShipView) cantAsk(wt core.ID, ag core.Agent) string {
	return kit.CmpOr(u.CantAskToShip(ag), u.NothingToAsk(wt, ag))
}
