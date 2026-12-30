package settingsview

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type usageBudgetForm struct {
	Rules [2]usageRuleForm
	Fold  widget.Clickable
}

type usageRuleForm struct {
	Percent widget.Editor
	hours   int
	Action  core.UsageRuleAction
}

var ruleActionWords = []struct {
	action core.UsageRuleAction
	label  string
}{
	{core.UsageRuleTell, "Tell Me"},
	{core.UsageRuleHold, "Hold It"},
	{core.UsageRuleOff, "Off"},
}

func (f *usageBudgetForm) seed(st core.Settings) {
	for i, id := range core.UsageRuleIDs {
		r := st.UsageRule(id)
		rf := &f.Rules[i]
		rf.Percent.SingleLine, rf.Percent.Filter = true, "0123456789"
		rf.Percent.SetText(strconv.Itoa(r.Percent))
		rf.hours, rf.Action = r.Hours, r.Action
	}
}

func (rf *usageRuleForm) rule() (core.UsageRule, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(rf.Percent.Text()))
	if err != nil || n < 1 || n > 100 {
		return core.UsageRule{}, false
	}
	return core.UsageRule{Percent: n, Hours: rf.hours, Action: rf.Action}, true
}

func (f *usageBudgetForm) Commands(st core.Settings) []core.Command {
	var out []core.Command
	for i, id := range core.UsageRuleIDs {
		r, ok := f.Rules[i].rule()
		if ok && r != st.UsageRule(id) {
			out = append(out, core.SetUsageRule{Rule: id, Percent: r.Percent, Hours: r.Hours, Action: r.Action})
		}
	}
	return out
}

func ruleFieldID(id core.UsageRuleID) string { return "settings:usage-rule-" + string(id) + "-percent" }

func (f *usageBudgetForm) Problems() []FieldProblem {
	var out []FieldProblem
	for i, id := range core.UsageRuleIDs {
		if _, ok := f.Rules[i].rule(); !ok {
			out = append(out, FieldProblem{Page: uiview.PageUsage, ID: ruleFieldID(id), Why: "A rule on pace is between 1 and 100% of a week."})
		}
	}
	return out
}

func hoursWords(h int) string {
	if h == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", h)
}

func (u *SettingsView) UsageBudgetRows(b *PageRows) {
	f := &u.Settings.Usage.Budgets
	g := BudgetGroupOf(u.State(), u.Now())

	b.GroupWithLead("budgets", "Budgets", budgetsLead, nil)
	for i, row := range g.Places {
		help := strings.TrimSpace(row.Value + " " + row.Sub)
		if i == 0 {
			help = "What one agent may use of a week on the account it runs on. A budget set on an agent, a worktree or a space, in their menus, comes before this one."
		}
		b.Row(u.budgetLookRow(row), help)
	}
	if len(g.Agents) > 0 {
		open := u.State().Settings.OwnBudgetsShown
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			if f.Fold.Clicked(gtx) {
				u.Sink().Push(core.SetOwnBudgetsShown{Shown: !open})
			}
			return u.FoldRowView(gtx, &f.Fold, open, LookRow{ID: budgetsFoldID, Label: budgetsFoldLabel,
				Control: u.Area(budgetsFoldID+":count", u.PlainValue(g.FoldCount(), false)),
				Word:    budgetSide(u, budgetsFoldID, g.FoldHeld(), true)})
		})
		for _, row := range g.Agents {
			r := u.budgetLookRow(row)
			hint := strings.TrimSpace(row.Value + " " + row.Sub)
			if open {
				b.Row(r, hint)
				continue
			}
			b.found(r.ID, r.Label, hint)
			b.Entries[len(b.Entries)-1].InFold(func() { u.Sink().Push(core.SetOwnBudgetsShown{Shown: true}) })
		}
	}
	if g.Foot != "" {
		b.Foot("settings:usage-budgets-foot", g.Foot)
	}

	b.GroupWithLead("rules", "Rules on pace", "For an agent that burns the week fast. One with a budget of its own is held at that instead.", nil)
	for i, id := range core.UsageRuleIDs {
		rf := &f.Rules[i]
		group := []string{"First rule on pace", "Second rule on pace"}[i]
		line := map[core.UsageRuleAction]string{
			core.UsageRuleTell: "You get a notice, and the agent goes on.",
			core.UsageRuleHold: "The agent stops before its next request and asks you. bento warns once before, at four fifths.",
		}[rf.Action]
		b.Row(LookRow{ID: ruleFieldID(id), Label: []string{"First rule", "Second rule"}[i], Named: group, Line: line, Problem: u.Settings.bad[ruleFieldID(id)],
			Control: func(gtx layout.Context) layout.Dimensions { return u.ruleControls(gtx, id, rf) }},
			"When one agent uses this much of a week within so many hours, bento tells you, holds it, or does nothing. On from the start. Reaches every agent from its next request. bento's own default; yours to change or switch Off. An agent with a budget of its own is held at that, not by these rules.")
		b.Entry(ruleFieldID(id), "Uses (% of a week)")
		b.Entry("settings:usage-rule-"+string(id)+"-hours", "Within (hours)")
		b.Entry("settings:usage-rule-"+string(id)+"-action", "Then")
	}
	u.budgetWhileRows(b)
}

const budgetsFoldID = "settings:usage-budgets-fold"

func budgetRowID(owner core.BudgetOwner) string {
	if owner.Kind == core.BudgetOfEverything {
		return "settings:usage-budget-all"
	}
	return "settings:usage-budget:" + string(owner.Kind) + ":" + string(owner.ID)
}

func (u *SettingsView) budgetLookRow(row BudgetRow) LookRow {
	id := budgetRowID(row.Owner)
	r := LookRow{ID: id, Label: row.Label, Sub: row.Sub, SubWraps: true, Caution: row.Unlimited,
		Control: func(gtx layout.Context) layout.Dimensions {
			return u.PopUp(gtx, id, row.Value, "", func() []menus.MenuItem { return u.BudgetRows(row.Owner) })
		},
		Word: budgetSide(u, id, row.Side, row.Held)}
	if row.Sub != "" {
		r.Tip = row.Label + " · " + row.Sub
	}
	return r
}

func budgetSide(u *SettingsView, id, side string, held bool) layout.Widget {
	if side == "" {
		return nil
	}
	ink := theme.TextDim
	if held {
		ink = theme.StatusColor(core.Working)
	}
	return u.Area(id+":side", u.NoteColour(side, ink))
}

func (u *SettingsView) ruleControls(gtx layout.Context, id core.UsageRuleID, rf *usageRuleForm) layout.Dimensions {
	hours := make([]popItem, core.UsageRuleMaxHours)
	for h := 1; h <= core.UsageRuleMaxHours; h++ {
		hours[h-1] = popItem{id: strconv.Itoa(h), words: hoursWords(h)}
	}
	actions := make([]popItem, len(ruleActionWords))
	actionOn := -1
	for i, a := range ruleActionWords {
		actions[i] = popItem{id: string(a.action), words: a.label}
		if a.action == rf.Action {
			actionOn = i
		}
	}
	words := func(s string) layout.Widget { return u.Label(theme.FontUI, theme.TextSize, theme.Text, s).Layout }
	return controls(
		words("When one agent uses"),
		u.sizedEditor(ruleFieldID(id), &rf.Percent, "", 48, kit.FieldNumber),
		words("% of a week within"),
		u.choicePopUp("settings:usage-rule-"+string(id)+"-hours", hours, rf.hours-1, func(i int) { rf.hours = i + 1 }),
		u.choicePopUp("settings:usage-rule-"+string(id)+"-action", actions, actionOn, func(i int) { rf.Action = ruleActionWords[i].action }),
	)(gtx)
}

func budgetRemEnvNames(s *core.State, owner core.BudgetOwner) []string {
	var names []string
	add := func(id core.ID) {
		if h, ok := s.RemEnv(id); ok && !slices.Contains(names, h.Name) {
			names = append(names, h.Name)
		}
	}
	for _, sp := range s.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv == "" {
				continue
			}
			switch owner.Kind {
			case core.BudgetOfEverything:
				add(wt.RemEnv)
			case core.BudgetOfSpace:
				if sp.ID == owner.ID {
					add(wt.RemEnv)
				}
			case core.BudgetOfWorktree:
				if wt.ID == owner.ID {
					add(wt.RemEnv)
				}
			case core.BudgetOfAgent:
				if ag, ok := s.Agent(owner.ID); ok && ag.WorktreeID == wt.ID {
					add(wt.RemEnv)
				}
			}
		}
	}
	if owner.Kind == core.BudgetOfEverything {
		for _, h := range s.Settings.RemEnvs {
			if h.Setup.State == core.SetupDone && !slices.Contains(names, h.Name) {
				names = append(names, h.Name)
			}
		}
	}
	return names
}
