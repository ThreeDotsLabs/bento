package settingsview

import (
	"fmt"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type BudgetRow struct {
	Owner      core.BudgetOwner
	Label, Sub string
	Value      string
	Side       string
	Held       bool
	Unlimited  bool
}

type BudgetGroup struct {
	Places []BudgetRow
	Agents []BudgetRow
	Held   int
	Foot   string
}

const (
	budgetsLead      = "A budget is how much of its account's week one agent may use. At it, bento holds the agent and asks you. The nearest budget wins: the agent's own, then its worktree's, its space's, and the one for every agent."
	budgetsFoldLabel = "Agents with a budget of their own"
	budgetsFootNone  = "To set one for a space, a worktree or an agent, open its menu and choose Budget."
	budgetsFootMany  = "Use in a remote environment is what that environment reports."
)

func BudgetGroupOf(s *core.State, now time.Time) BudgetGroup {
	g := BudgetGroup{Places: []BudgetRow{everythingRow(s)}}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if b, ok := s.BudgetFor(core.BudgetOwner{Kind: core.BudgetOfSpace, ID: sp.ID}); ok {
			g.Places = append(g.Places, placeRow(s, b, "Each agent in "+sp.Name))
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			if b, ok := s.BudgetFor(core.BudgetOwner{Kind: core.BudgetOfWorktree, ID: wt.ID}); ok {
				g.Places = append(g.Places, placeRow(s, b, "Each agent in "+sp.Name+" › "+wt.DisplayName()))
			}
		}
	}
	for _, id := range windowview.AgentOrder(s) {
		row, held, ok := agentRow(s, id, now)
		if !ok {
			continue
		}
		g.Agents = append(g.Agents, row)
		if held {
			g.Held++
		}
	}
	g.Foot = budgetsFoot(s, g)
	return g
}

func (g BudgetGroup) FoldCount() string { return agentsWords(len(g.Agents)) }

func (g BudgetGroup) FoldHeld() string {
	switch g.Held {
	case 0:
		return ""
	case 1:
		return "1 held at its budget"
	}
	return fmt.Sprintf("%d held at their budgets", g.Held)
}

func agentsWords(n int) string {
	if n == 1 {
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}

func everythingRow(s *core.State) BudgetRow {
	row := BudgetRow{Owner: core.BudgetOwner{Kind: core.BudgetOfEverything}, Label: "Each agent, everywhere", Value: "No budget"}
	if b, ok := s.BudgetFor(row.Owner); ok {
		row.Value = b.LongWords()
	}
	return row
}

func placeRow(s *core.State, b core.Budget, label string) BudgetRow {
	row := BudgetRow{Owner: b.Owner, Label: label, Value: b.LongWords()}
	n := 0
	for i := range s.Agents {
		ag := &s.Agents[i]
		if ok, _ := s.CanBudget(ag.ID); !ok {
			continue
		}
		if inForce, _, ok := s.BudgetOf(ag.ID); ok && inForce.Owner == b.Owner {
			n++
		}
	}
	if n > 0 {
		row.Side = agentsWords(n)
	}
	return row
}

func agentRow(s *core.State, id core.ID, now time.Time) (row BudgetRow, held, ok bool) {
	owner := core.BudgetOwner{Kind: core.BudgetOfAgent, ID: id}
	b, has := s.BudgetFor(owner)
	ag, live := s.Agent(id)
	if !has || !live {
		return BudgetRow{}, false, false
	}
	if can, _ := s.CanBudget(id); !can {
		return BudgetRow{}, false, false
	}
	row = BudgetRow{Owner: owner, Label: s.AgentTitle(id), Sub: agentPlace(s, ag), Value: b.LongWords(), Unlimited: b.Unlimited}
	if since, ok := heldAtBudgetSince(ag); ok {
		row.Side, row.Held = "held at its budget since "+core.UsageClock(since, now), true
		return row, true, true
	}
	row.Side = agentUsedWords(s, id, b, now)
	return row, false, true
}

func agentPlace(s *core.State, ag core.Agent) string {
	sp, _ := s.Space(ag.SpaceID)
	wt, _ := s.Worktree(ag.WorktreeID)
	place := sp.Name + " › " + wt.DisplayName()
	if env, ok := s.RemEnv(wt.RemEnv); ok {
		place += " · on " + env.Name
	}
	return place
}

func heldAtBudgetSince(ag core.Agent) (time.Time, bool) {
	if !ag.Hold.Holds() {
		return time.Time{}, false
	}
	for _, r := range ag.Hold.Reasons {
		if r.Kind == core.HoldBudget {
			return r.Since, true
		}
	}
	return time.Time{}, false
}

func agentUsedWords(s *core.State, id core.ID, b core.Budget, now time.Time) string {
	if b.Period == core.BudgetInTotal {
		return usedWords(s.AgentUsedInTotal(id), "in total") + s.AgentPartMark(id)
	}
	p, lim, account, ok := s.AgentPart(id, now)
	if !ok {
		return ""
	}
	return usedWords(p, s.PeriodWordsOn(account, b.Period, lim)) + s.AgentPartMark(id)
}

func usedWords(p float64, when string) string {
	if pc := core.UsedPercent(p); pc != "0%" {
		return pc + " used " + when
	}
	return "nothing used " + when
}

func budgetsFoot(s *core.State, g BudgetGroup) string {
	var names []string
	for _, row := range slices.Concat(g.Places, g.Agents) {
		for _, n := range budgetRemEnvNames(s, row.Owner) {
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	switch {
	case len(names) == 1:
		return "Use on " + names[0] + " is what " + names[0] + " reports."
	case len(names) > 1:
		return budgetsFootMany
	case len(g.Places) == 1 && len(g.Agents) == 0:
		return budgetsFootNone
	}
	return ""
}
