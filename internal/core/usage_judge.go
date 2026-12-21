package core

import (
	"errors"
	"slices"
	"time"
)

type judgeRun struct {
	now         time.Time
	lift        func(*Agent, HoldReason) bool
	hold        func(*Agent) bool
	told        []paceCrossed
	reset       map[ID][]HoldReason
	was         map[ID]HoldPhase
	ended       *BudgetWhile
	endedByHand bool
	whileHeld   []whileHeld
}

type agentJudge struct {
	ag         *Agent
	now        time.Time
	account    ID
	can, blind bool
	reasons    []HoldReason
}

func (j *agentJudge) reason(kind HoldKind) (HoldReason, bool) {
	for _, r := range j.reasons {
		if r.Kind == kind {
			return r, true
		}
	}
	return HoldReason{}, false
}

func (j *agentJudge) drop(kind HoldKind) {
	j.reasons = slices.DeleteFunc(j.reasons, func(r HoldReason) bool { return r.Kind == kind })
}

func (j *agentJudge) put(r HoldReason) {
	for i := range j.reasons {
		if sameReason(j.reasons[i], r) {
			j.reasons[i] = r
			return
		}
	}
	j.reasons = append(j.reasons, r)
}

func (a *applier) judgeUsage(now time.Time) {
	if now.IsZero() {
		now = a.now
	}
	a.judge(&judgeRun{now: now})
}

func (a *applier) judge(run *judgeRun) {
	a.s.pruneLately(run.now)
	a.pruneBudgets()
	a.pruneAllowances(run.now)
	a.holdsBroke(run.now)
	run.was = a.s.holdPhases()
	a.whileEnds(run)
	a.weeksReset(run)
	for i := range a.s.Agents {
		a.judgeAgent(&a.s.Agents[i], run)
	}
	a.sayReset(run)
	a.sayPace(run)
	a.warnNearWhile(run)
	a.sayWhileEnded(run)
}

func (a *applier) judgeAgent(ag *Agent, run *judgeRun) {
	j := &agentJudge{ag: ag, now: run.now}
	by := FreedByAnswer
	if ag.Hold != nil {
		for _, r := range ag.Hold.Reasons {
			switch {
			case slices.Contains(run.reset[ag.ID], r):
				by = FreedByReset
			case run.lift != nil && run.lift(ag, r):
			default:
				j.reasons = append(j.reasons, r)
			}
		}
	}
	acc, hasAcc := a.s.PaneAccount(ag.PaneID)
	canHold := hasAcc && a.s.canHoldOn(ag, acc)
	j.can, _ = a.s.canBudgetOn(ag, acc, hasAcc)
	if hasAcc {
		j.account = acc.ID
		_, j.blind = a.s.UsageCantMeasure(acc.ID, run.now)
	}
	if !canHold {
		j.reasons = nil
	}
	if canHold && run.hold != nil && run.hold(ag) {
		if _, held := j.reason(HoldByHand); !held {
			j.put(HoldReason{Kind: HoldByHand, Since: run.now})
		}
	}
	a.judgeBudget(j)
	a.judgePace(j, run)
	if a.judgeWhile(j, run) {
		by = FreedByWhileEnd
	}
	a.settleHold(ag, j.reasons, by, run.now)
}

func (a *applier) weeksReset(run *judgeRun) {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.Hold == nil {
			continue
		}
		for _, r := range ag.Hold.Reasons {
			if r.Week.IsZero() || !a.s.weekEnded(r, run.now) {
				continue
			}
			if run.reset == nil {
				run.reset = map[ID][]HoldReason{}
			}
			run.reset[ag.ID] = append(run.reset[ag.ID], r)
			switch r.Kind {
			case HoldBudget:
				ag.Hold.Line = "Go on. Your budget of " + Budget{Percent: r.Percent, Period: r.Period}.Words() + " starts again."
			case HoldPace:
				ag.Hold.Line = "Go on. bento held you " + r.how() + "; the week reset."
				a.s.UsageLately = slices.DeleteFunc(a.s.UsageLately, func(l UsageLately) bool {
					return l.AgentID == ag.ID && l.AccountID == r.AccountID && l.Limit == r.Limit
				})
			}
		}
	}
}

func (s *State) weekEnded(r HoldReason, now time.Time) bool {
	if !now.Before(r.Week) {
		return true
	}
	l, ok := limitOf(s.AccountMeter(r.AccountID).Limits, r.Limit)
	return ok && windowMove(r.Week, l.ResetsAt, now) == windowNext
}

func (a *applier) applyUsageBudgets(cmd Command) error {
	for _, apply := range []func(Command) error{
		a.applyBudgets,
		a.applyUsageRules,
		a.applyBudgetWhile,
		a.applyHolds,
		a.applyHoldToast,
		a.applyUsageClock,
	} {
		if err := apply(cmd); !errors.Is(err, ErrUnknownCommand) {
			return err
		}
	}
	return ErrUnknownCommand
}
