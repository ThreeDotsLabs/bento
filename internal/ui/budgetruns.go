package ui

import (
	"strconv"
	"strings"

	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

const (
	runsGapLead  unit.Dp = 8
	runsGapScope unit.Dp = 7
	runsGapGroup unit.Dp = 18
	runsGapItem  unit.Dp = 9
	runsGapUntil unit.Dp = 3
)

type budgetLimits struct {
	above    core.Budget
	hasAbove bool
	rules    []core.UsageRule
	while    core.WhileStatus
	hasWhile bool
}

func (u *UI) budgetLimitsOf(spaceID core.ID) budgetLimits {
	l := u.budgetLimitsBeyond()
	for _, owner := range []core.BudgetOwner{{Kind: core.BudgetOfSpace, ID: spaceID}, {Kind: core.BudgetOfEverything}} {
		if b, ok := u.state.BudgetFor(owner); ok {
			l.above, l.hasAbove = b, true
			break
		}
	}
	return l
}

func (u *UI) budgetLimitsBeyond() budgetLimits {
	var l budgetLimits
	for _, id := range core.UsageRuleIDs {
		if r := u.state.Settings.UsageRule(id); r.Action == core.UsageRuleHold {
			l.rules = append(l.rules, r)
		}
	}
	l.while, l.hasWhile = u.state.WhileStatus(u.now)
	return l
}

func (l budgetLimits) runs(now func() string) []menus.HintRun {
	var out []menus.HintRun
	figure := func(gap unit.Dp, fig, per string) {
		out = append(out, menus.HintRun{Text: fig, Strong: true, Gap: gap})
		if per != "" {
			out = append(out, menus.HintRun{Text: per})
		}
	}
	var global []func(gap unit.Dp)
	if l.hasAbove {
		fig, per := budgetFigure(l.above)
		switch l.above.Owner.Kind {
		case core.BudgetOfEverything:
			global = append(global, func(gap unit.Dp) { figure(gap, fig, per) })
		default:
			scope := "Space"
			if l.above.Owner.Kind == core.BudgetOfWorktree {
				scope = "Worktree"
			}
			out = append(out, menus.HintRun{Text: scope})
			figure(runsGapScope, fig, per)
		}
	}
	for _, r := range l.rules {
		global = append(global, func(gap unit.Dp) { figure(gap, strconv.Itoa(r.Percent)+"%", "/"+strconv.Itoa(r.Hours)+"h") })
	}
	if l.hasWhile {
		global = append(global, func(gap unit.Dp) {
			figure(gap, strconv.Itoa(l.while.Percent)+"%", "")
			out = append(out, menus.HintRun{Text: " until " + now(), Gap: runsGapUntil})
		})
	}
	if len(global) > 0 {
		gap := unit.Dp(0)
		if len(out) > 0 {
			gap = runsGapGroup
		}
		out = append(out, menus.HintRun{Text: "Global", Gap: gap})
		for i, item := range global {
			if i == 0 {
				item(runsGapScope)
				continue
			}
			item(runsGapItem)
		}
	}
	if len(out) == 0 {
		out = append(out, menus.HintRun{Text: "No limit"})
	}
	out[0].Gap += runsGapLead
	return out
}

func budgetFigure(b core.Budget) (fig, unit string) {
	fig = strconv.Itoa(b.Percent) + "%"
	if b.Period == core.BudgetInTotal {
		return fig, " in total"
	}
	return fig, "/wk"
}

func (u *UI) budgetRuns(l budgetLimits) []menus.HintRun {
	return l.runs(func() string { return core.UsageClock(l.while.Until, u.now) })
}

func (u *UI) unlimitedLine(account string) string {
	lifts := "No space or Global limit."
	if u.aRuleTells() {
		lifts = "No space or Global limit, no notices."
	}
	if account == "" || strings.Contains(account, "'s") {
		return lifts
	}
	return lifts + " Only " + account + "'s own week ends it."
}

func (u *UI) aRuleTells() bool {
	for _, id := range core.UsageRuleIDs {
		if u.state.Settings.UsageRule(id).Action == core.UsageRuleTell {
			return true
		}
	}
	return false
}
