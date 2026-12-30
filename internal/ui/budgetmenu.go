package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

func (u *UI) BudgetMenuItem(ag core.Agent) menus.MenuItem {
	item := menus.MenuItem{Id: "agent-budget", Label: "Budget"}
	if ok, why := u.state.CanBudget(ag.ID); !ok {
		item.Disabled, item.Hint = true, why
		return item
	}
	item.Sub = u.BudgetRows(core.BudgetOwner{Kind: core.BudgetOfAgent, ID: ag.ID})
	item.Hint = "none"
	if b, _, ok := u.state.BudgetOf(ag.ID); ok {
		item.Hint = b.Words()
	}
	return item
}

func (u *UI) placeBudgetItem(id string, owner core.BudgetOwner) menus.MenuItem {
	return menus.MenuItem{Id: id, Label: "Budget for Each Agent", Sub: u.BudgetRows(owner)}
}

func budgetRowLabel(percent int, period core.BudgetPeriod) string {
	if period == core.BudgetInTotal {
		return fmt.Sprintf("%d%% in Total", percent)
	}
	return fmt.Sprintf("%d%% of Each Week", percent)
}

func (u *UI) budgetAbove(agentID core.ID) (core.Budget, string, bool) {
	return u.state.BudgetAbove(core.BudgetOwner{Kind: core.BudgetOfAgent, ID: agentID})
}

func (u *UI) BudgetPlaceName(owner core.BudgetOwner) string {
	switch owner.Kind {
	case core.BudgetOfWorktree:
		if wt, ok := u.state.Worktree(owner.ID); ok {
			return wt.DisplayName()
		}
	case core.BudgetOfSpace:
		if sp, ok := u.state.Space(owner.ID); ok {
			return sp.Name
		}
	case core.BudgetOfAgent:
		return u.state.AgentTitle(owner.ID)
	case core.BudgetOfEverything:
		return "every agent"
	}
	return ""
}

func (u *UI) BudgetRows(owner core.BudgetOwner) []menus.MenuItem {
	own, has := u.state.BudgetFor(owner)
	agent := owner.Kind == core.BudgetOfAgent
	holds := func(percent int, period core.BudgetPeriod) string {
		n := u.state.BudgetHoldsNow(owner, percent, period, u.now)
		switch {
		case n == 0:
			return ""
		case agent:
			return "holds it now"
		}
		return fmt.Sprintf("holds %d now", n)
	}
	id := "budget-" + string(owner.Kind)
	remove := func() { u.sink.Push(core.RemoveBudget{Owner: owner}) }
	first := menus.MenuItem{Id: id + ":none", Label: "No Budget", Radio: true, Ticked: !has, Action: remove}
	if agent {
		if above, name, ok := u.budgetAbove(owner.ID); ok {
			if above.Owner.Kind == core.BudgetOfEverything {
				name = "Everywhere"
			}
			first.Label = "As " + name + ": " + budgetRowLabel(above.Percent, above.Period)
			first.Hint, first.HintActs = holds(above.Percent, above.Period), true
		}
		if first.Hint == "" {
			first.HintRuns = u.budgetRuns(u.budgetLimitsBeyond())
		}
	}
	rows := []menus.MenuItem{first}
	percents := core.BudgetRows
	if !agent {
		percents = percents[:len(percents)-1]
	}
	custom := has && !own.Unlimited
	for _, p := range percents {
		if has && own.Percent == p && own.Period == core.BudgetEachWeek {
			custom = false
		}
		rows = append(rows, menus.MenuItem{Id: fmt.Sprintf("%s:%d", id, p), Label: budgetRowLabel(p, core.BudgetEachWeek), Radio: true,
			Ticked: has && own.Percent == p && own.Period == core.BudgetEachWeek, Hint: holds(p, core.BudgetEachWeek), HintActs: true,
			Action: func() { u.sink.Push(core.SetBudget{Owner: owner, Percent: p, Period: core.BudgetEachWeek}) }})
	}
	if custom {
		rows = append(rows, menus.MenuItem{Id: id + ":own", Label: budgetRowLabel(own.Percent, own.Period), Radio: true, Ticked: true,
			Hint: holds(own.Percent, own.Period), HintActs: true, Action: func() {}})
	}
	if agent {
		rows = append(rows, menus.MenuItem{Id: "budget-agent:unlimited", Label: "Unlimited", Caution: true, Radio: true,
			Ticked: has && own.Unlimited, Line: u.unlimitedLine(u.agentAccountName(owner.ID)),
			Action: func() { u.sink.Push(core.SetBudget{Owner: owner, Unlimited: true}) }})
	}
	rows = append(rows, menus.Separator(),
		menus.MenuItem{Id: id + ":custom", Label: "Custom…", Action: func() { u.OpenBudgetSheet(owner) }},
		menus.Separator())
	label, line := u.budgetUsedLine(owner)
	return append(rows, menus.MenuItem{Id: id + ":used", Label: label, Line: line, Disabled: true, Info: true})
}

func (u *UI) budgetUsedLine(owner core.BudgetOwner) (label, line string) {
	s := u.state
	if owner.Kind == core.BudgetOfAgent {
		label = "No reading of its week yet"
		var parts []string
		if p, lim, account, ok := s.AgentPart(owner.ID, u.now); ok {
			label = fmt.Sprintf("Has used %s of %s", core.UsedPercent(p), s.WeekWordsOn(account, lim))
			parts = append(parts, "On "+s.AccountName(account)+usage.AgentPartMark(s, owner.ID)+".")
		}
		if own, ok := s.BudgetFor(owner); ok && own.Period == core.BudgetInTotal {
			parts = append(parts, "In total it has used "+core.UsedPercent(s.AgentUsedInTotal(owner.ID))+usage.AgentPartMark(s, owner.ID)+".")
		}
		switch above, name, ok := u.budgetAbove(owner.ID); {
		case ok && above.Owner.Kind == core.BudgetOfEverything:
			parts = append(parts, fmt.Sprintf("Every agent has %s; a budget here is this agent's own.", above.Words()))
		case ok:
			parts = append(parts, fmt.Sprintf("%s gives each of its agents %s; a budget here is this agent's own.", name, above.Words()))
		default:
			parts = append(parts, "Nothing above it has a budget; one here is this agent's own.")
		}
		if s.Unlimited(owner.ID) {
			parts = append(parts, "Unlimited: none of bento's limits hold it.")
		} else {
			parts = append(parts, "At its budget it is held and asks you.")
		}
		return label, strings.Join(parts, " ")
	}
	label = "For each agent, now and later"
	var parts []string
	if owner.Kind == core.BudgetOfEverything {
		parts = append(parts, "Everywhere, on the account it runs on.")
	} else {
		parts = append(parts, "In "+u.BudgetPlaceName(owner)+", on the account it runs on.")
	}
	n, most, mostMark := 0, 0.0, ""
	var keep []string
	nearer := map[core.BudgetOwnerKind]bool{core.BudgetOfAgent: true}
	switch owner.Kind {
	case core.BudgetOfSpace:
		nearer[core.BudgetOfWorktree] = true
	case core.BudgetOfEverything:
		nearer[core.BudgetOfWorktree], nearer[core.BudgetOfSpace] = true, true
	}
	for i := range s.Agents {
		ag := &s.Agents[i]
		if !budgetOwns(owner, ag) {
			continue
		}
		n++
		if p, _, _, ok := s.AgentPart(ag.ID, u.now); ok && p > most {
			most, mostMark = p, usage.AgentPartMark(s, ag.ID)
		}
		if b, _, ok := s.BudgetOf(ag.ID); ok && nearer[b.Owner.Kind] {
			own := fmt.Sprintf("%d%%", b.Percent)
			if b.Unlimited {
				own = "unlimited"
			}
			keep = append(keep, fmt.Sprintf("%s keeps its own, %s.", u.AgentTitle(ag), own))
		}
	}
	switch n {
	case 0:
		parts = append(parts, "No agents there now.")
	case 1:
		parts = append(parts, fmt.Sprintf("1 agent this week; it has used %s%s.", core.UsedPercent(most), mostMark))
	default:
		parts = append(parts, fmt.Sprintf("%d agents this week; the largest has used %s%s.", n, core.UsedPercent(most), mostMark))
	}
	if len(keep) > 2 {
		keep = []string{fmt.Sprintf("%d agents keep their own.", len(keep))}
	}
	parts = append(parts, keep...)
	return label, strings.Join(parts, " ")
}

func (u *UI) agentAccountName(agentID core.ID) string {
	ag, ok := u.state.Agent(agentID)
	if !ok {
		return ""
	}
	if acc, ok := u.state.PaneAccount(ag.PaneID); ok {
		return acc.Name
	}
	return ""
}

func budgetOwns(owner core.BudgetOwner, ag *core.Agent) bool {
	switch owner.Kind {
	case core.BudgetOfAgent:
		return ag.ID == owner.ID
	case core.BudgetOfWorktree:
		return ag.WorktreeID == owner.ID
	case core.BudgetOfSpace:
		return ag.SpaceID == owner.ID
	}
	return true
}
