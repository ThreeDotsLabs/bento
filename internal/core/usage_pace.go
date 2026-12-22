package core

import (
	"fmt"
	"math"
	"time"
)

const (
	paceWork       = 30 * time.Minute
	paceLeast      = 10 * time.Minute
	paceKeep       = 2 * time.Hour
	paceWarnWithin = 3 * time.Hour
	paceWarnEvery  = time.Hour
	SendWarnFor    = 10 * time.Second
)

type PaceSlot struct {
	Slot   int64   `json:"slot"`
	Weight float64 `json:"weight"`
}

func (ag *Agent) notePace(weight float64, at time.Time) {
	if weight <= 0 || at.IsZero() {
		return
	}
	slot, oldest := slotOf(at), slotOf(at.Add(-paceKeep))
	kept := ag.Pace[:0]
	for _, sl := range ag.Pace {
		if sl.Slot >= oldest {
			kept = append(kept, sl)
		}
	}
	ag.Pace = kept
	if n := len(ag.Pace); n > 0 && ag.Pace[n-1].Slot == slot {
		ag.Pace[n-1].Weight += weight
		return
	}
	ag.Pace = append(ag.Pace, PaceSlot{Slot: slot, Weight: weight})
}

func (ag *Agent) paceWeight(now time.Time) (float64, bool) {
	oldest := slotOf(now.Add(-paceKeep))
	want := int(paceWork / usageSlot)
	var weight float64
	n := 0
	for i := len(ag.Pace) - 1; i >= 0 && n < want; i-- {
		sl := ag.Pace[i]
		if sl.Slot < oldest || sl.Slot > slotOf(now) {
			continue
		}
		weight += sl.Weight
		n++
	}
	if time.Duration(n)*usageSlot < paceLeast {
		return 0, false
	}
	return weight / (time.Duration(n) * usageSlot).Hours(), true
}

type BudgetReach struct {
	Budget         Budget
	Used, MayUse   float64
	Account        ID
	Limit          UsageLimit
	Pace           float64
	In             time.Duration
	HasPace, Close bool
}

func (s *State) ReachOf(agentID ID, now time.Time) (BudgetReach, bool) {
	ag := s.agent(agentID)
	if ag == nil {
		return BudgetReach{}, false
	}
	if can, _ := s.CanBudget(ag.ID); !can || s.Unlimited(ag.ID) {
		return BudgetReach{}, false
	}
	b, ok := s.budgetInForce(ag)
	if !ok || b.Unlimited {
		return BudgetReach{}, false
	}
	used, lim, account, ok := s.budgetUsed(ag, b, now)
	if !ok {
		return BudgetReach{}, false
	}
	if _, blind := s.UsageCantMeasure(account, now); blind {
		return BudgetReach{}, false
	}
	r := BudgetReach{Budget: b, Used: used, MayUse: float64(b.Percent + s.allowed(ag.ID, b, now)), Account: account, Limit: lim}
	if rate, ok := s.UsageRate(account, lim.Key()); ok {
		if w, ok := ag.paceWeight(now); ok && w > 0 {
			r.Pace, r.HasPace = w/rate, true
			left := max(0, r.MayUse-r.Used)
			r.In = time.Duration(left / r.Pace * float64(time.Hour))
		}
	}
	r.Close = r.Used >= r.MayUse*4/5 || r.HasPace && r.In <= paceWarnWithin
	return r, true
}

func (r BudgetReach) reachWords(now time.Time) string {
	if !r.HasPace {
		return ""
	}
	step := 15 * time.Minute
	if r.In >= 2*time.Hour {
		step = 30 * time.Minute
	}
	in := max(step, time.Duration(math.Round(float64(r.In)/float64(step)))*step)
	at := now.Add(r.In).Round(5 * time.Minute)
	return "in about " + aboutWords(in) + ", around " + usageClock(at, now)
}

func aboutWords(d time.Duration) string {
	h, m := int(d.Hours()), int(d.Minutes())%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

func (a *applier) warnAfterSend(ag *Agent) {
	r, ok := a.s.ReachOf(ag.ID, a.now)
	if !ok || !r.Close || ag.Hold.Holds() {
		return
	}
	said := ag.said()
	if !said.SentAt.IsZero() && a.now.Sub(said.SentAt) < paceWarnEvery && said.SentMayUse == r.MayUse && said.SentBudget == r.Budget.Percent {
		return
	}
	said.SentAt, said.SentMayUse, said.SentBudget = a.now, r.MayUse, r.Budget.Percent
	acc, _ := a.s.PaneAccount(ag.PaneID)
	name := a.s.agentTitle(ag)
	n := Notice{Kind: UsageWarnNotice, AccountID: acc.ID, PaneIDs: []ID{ag.PaneID}, Until: a.now.Add(SendWarnFor),
		Title: fmt.Sprintf("%s has used %s of its %s %s", name, wholePercent(r.Used), wholePercent(r.MayUse), a.s.periodWordsOn(r.Account, r.Budget.Period, r.Limit.Key()))}
	if when := r.reachWords(a.now); when != "" {
		n.Body = fmt.Sprintf("At its pace it reaches it %s, if it keeps working. Then its request waits %d minutes for you and its turn ends.", when, int(HoldWaitFor/time.Minute))
	} else {
		n.Body = fmt.Sprintf("At %s bento holds it before its next request: it waits %d minutes for you, then its turn ends.", wholePercent(r.MayUse), int(HoldWaitFor/time.Minute))
	}
	n.Actions = closeActions(ag, r.Budget)
	a.tell(UsageToldNearBudget, acc.ID, []ID{ag.ID}, n)
}

func closeActions(ag *Agent, b Budget) []NoticeAction {
	var out []NoticeAction
	own := BudgetOwner{Kind: BudgetOfAgent, ID: ag.ID}
	if next, ok := nextRaise(b.Percent); ok {
		out = append(out,
			NoticeAction{Label: raiseLabel(Budget{Percent: next, Period: b.Period}), Cmd: SetBudget{Owner: own, Percent: next, Period: b.Period}},
			NoticeAction{Label: "Set Its Budget…", Cmd: OpenBudgetSheet{AgentID: ag.ID}, Variant: true})
	} else {
		out = append(out, NoticeAction{Label: "Set Its Budget…", Cmd: OpenBudgetSheet{AgentID: ag.ID}})
	}
	if b.Owner.Kind == BudgetOfAgent {
		out = append(out, NoticeAction{Label: "Remove Its Budget", Cmd: RemoveBudget{Owner: own}, Plain: true})
	}
	return append(out, NoticeAction{Label: "Not Now", Cmd: NotNow{}, Quiet: true})
}
