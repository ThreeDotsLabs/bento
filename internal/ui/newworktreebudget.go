package ui

import (
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func taskBudgetPicks() []string {
	picks := []string{""}
	for _, p := range core.BudgetRows {
		picks = append(picks, strconv.Itoa(p))
	}
	return append(picks, core.BudgetParamUnlimited)
}

func (u *UI) taskBudgetWhy(f *taskField) string {
	_, why := u.state.CanBudgetNew(f.space, f.kind)
	return why
}

func (u *UI) taskBudget(f *taskField) string {
	if u.taskBudgetWhy(f) != "" {
		return ""
	}
	return f.budget
}

func (u *UI) taskBudgetLabel(f *taskField) string {
	switch f.budget {
	case "":
		if l := u.budgetLimitsOf(f.space); l.hasAbove {
			fig, _ := budgetFigure(l.above)
			return "Default (" + fig + ")"
		}
		return "Default"
	case core.BudgetParamUnlimited:
		return "Unlimited"
	}
	return f.budget + "%"
}

func (u *UI) taskSpaceAccount(f *taskField) string {
	if acc, _, ok := u.state.SpaceAccount(f.space, f.kind); ok {
		return acc.Name
	}
	if acc, ok := u.state.DefaultAccount(f.kind); ok {
		return acc.Name
	}
	return ""
}

func (u *UI) taskBudgetItems(f *taskField) []menus.MenuItem {
	pick := func(v string) func() {
		return func() {
			f.budget = v
			f.focus, f.focusNow = taskFocusBudget, true
		}
	}
	items := []menus.MenuItem{{Id: "task-budget:default", Label: "Default", HintRuns: u.budgetRuns(u.budgetLimitsOf(f.space)),
		Radio: true, TickSlot: true, Ticked: f.budget == "", Action: pick("")}}
	for _, p := range core.BudgetRows {
		v := strconv.Itoa(p)
		items = append(items, menus.MenuItem{Id: "task-budget:" + v, Label: budgetRowLabel(p, core.BudgetEachWeek),
			Radio: true, TickSlot: true, Ticked: f.budget == v, Action: pick(v)})
	}
	return append(items, menus.Separator(),
		menus.MenuItem{Id: "task-budget:" + core.BudgetParamUnlimited, Label: "Unlimited", Caution: true, Line: u.unlimitedLine(u.taskSpaceAccount(f)),
			Radio: true, TickSlot: true, Ticked: f.budget == core.BudgetParamUnlimited, Action: pick(core.BudgetParamUnlimited)})
}

func (u *UI) taskBudgetPick(gtx layout.Context, f *taskField) layout.Dimensions {
	if u.taskBudgetWhy(f) != "" {
		return u.taskChipView(gtx, &f.budgetChip, "task-budget:off", true, false, "Budget:", "Default")
	}
	id := "task-budget:" + kit.CmpOr(f.budget, "default")
	return f.budgetChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.taskChipView(gtx, &f.budgetChip, id, false, f.budget == core.BudgetParamUnlimited, "Budget:", u.taskBudgetLabel(f))
	}, func() []menus.MenuItem { return u.taskBudgetItems(f) })
}

func (u *UI) taskBudgetWhyLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		why := u.taskBudgetWhy(f)
		if why == "" || f.cont != nil {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 4}.Layout(gtx, kit.LabelledBox("task-budget-why",
			u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Budget: "+strings.TrimSuffix(why, ".")+".").Layout))
	}
}

func (f *taskField) stepBudget(delta int) {
	if next, ok := stepIn(taskBudgetPicks(), f.budget, delta); ok {
		f.budget = next
	}
}

func (u *UI) taskAccount(f *taskField) (core.Account, bool) {
	if acc, _, ok := u.state.SpaceAccount(f.space, f.kind); ok {
		return acc, true
	}
	return u.state.DefaultAccount(f.kind)
}

func (u *UI) taskSignInProblem(f *taskField) (core.Account, string) {
	if f.cont != nil {
		return core.Account{}, ""
	}
	acc, ok := u.taskAccount(f)
	if !ok {
		return core.Account{}, ""
	}
	return acc, u.SignInProblem(acc.ID)
}

func (u *UI) taskAccountLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		acc, why := u.taskSignInProblem(f)
		if why == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(kit.LabelledBox("task-account", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Account · "+acc.Name).Layout)),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, "● "+uiview.UpperFirst(why))
					l.MaxLines = 2
					return kit.LabelledBox("task-account-why", l.Layout)(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ButtonWith(gtx, &f.signIn, "btn:task-sign-in", kit.ButtonPrimary, kit.ButtonRegular, chordContent(u, "Sign In…", "", kit.ButtonPrimary))
				}),
			)
		})
	}
}
