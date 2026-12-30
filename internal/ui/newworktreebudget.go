package ui

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func taskBudgetPicks() []string {
	picks := []string{""}
	for _, p := range core.BudgetRows {
		picks = append(picks, strconv.Itoa(p))
	}
	return append(picks, core.BudgetParamUnlimited)
}

func (u *UI) taskBudgetWhy(f *taskField) string {
	h, _ := u.taskPickedRemEnv(f)
	_, why := u.state.CanBudgetNew(f.space, f.kind, h.ID)
	return why
}

func (u *UI) taskBudget(f *taskField) string {
	if u.taskBudgetWhy(f) != "" {
		return ""
	}
	return f.budget
}

func (u *UI) taskSpaceAccount(f *taskField) string {
	if acc, ok := u.taskAccount(f); ok {
		return u.taskAccountName(f, acc)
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
	usual := f.budget
	f.budget = ""
	words, _ := u.taskBudgetWords(f)
	f.budget = usual
	def := menus.MenuItem{Id: "task-budget:default", Label: words, HintRuns: u.budgetRuns(u.budgetLimitsOf(f.space)),
		Radio: true, TickSlot: true, Ticked: f.budget == "", Action: pick("")}
	if f.budget != "" {
		def.Hint, def.HintRuns = "usual", nil
	}
	items := []menus.MenuItem{def}
	for _, p := range core.BudgetRows {
		v := strconv.Itoa(p)
		items = append(items, menus.MenuItem{Id: "task-budget:" + v, Label: budgetRowLabel(p, core.BudgetEachWeek),
			Radio: true, TickSlot: true, Ticked: f.budget == v, Action: pick(v)})
	}
	return append(items, menus.Separator(),
		menus.MenuItem{Id: "task-budget:" + core.BudgetParamUnlimited, Label: "Unlimited", Caution: true, Line: u.unlimitedLine(u.taskSpaceAccount(f)),
			Radio: true, TickSlot: true, Ticked: f.budget == core.BudgetParamUnlimited, Action: pick(core.BudgetParamUnlimited)})
}

func (u *UI) taskBudgetWhyLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		why := u.taskBudgetWhy(f)
		if why == "" || f.cont != nil {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, kit.LabelledBox("task-budget-why",
			u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Budget: "+budgetWhyEnd(why)).Layout))
	}
}

func budgetWhyEnd(why string) string {
	if strings.HasSuffix(why, "…") {
		return why
	}
	return strings.TrimSuffix(why, ".") + "."
}

func (f *taskField) stepBudget(delta int) {
	if next, ok := stepIn(taskBudgetPicks(), f.budget, delta); ok {
		f.budget = next
	}
}

func (u *UI) taskSignInPlace(f *taskField) core.SignInPlace {
	if h, ok := u.taskPickedRemEnv(f); ok {
		return core.SignInOnRemEnv(h.ID)
	}
	if u.taskSandboxShown(f) != core.SandboxNone {
		return core.SignInSandboxes
	}
	return core.SignInThisMac
}

func (u *UI) taskSignInNeed(f *taskField) (core.Account, settingsview.SignInNeed, bool) {
	acc, ok := u.taskAccount(f)
	if !ok || f.cont != nil || u.taskNeedsAgent(f) {
		return core.Account{}, settingsview.SignInNeed{}, false
	}
	need, ok := u.SignInNeedAt(acc, u.taskSignInPlace(f), core.SignInFromUnsaid)
	return acc, need, ok
}

func (u *UI) taskSignInFirst(f *taskField) core.Command {
	_, need, ok := u.taskSignInNeed(f)
	if !ok || !need.Missing || u.taskProblem(f) != SignInRefusedWhy {
		return nil
	}
	return need.SignIn
}

type signInSlot struct {
	account core.ID
	place   core.SignInPlace
	held    bool
}

func (u *UI) taskSignInSlot(f *taskField, acc core.Account, shown bool) bool {
	place := u.taskSignInPlace(f)
	if f.signInSlot.account != acc.ID || f.signInSlot.place != place {
		unread := place == core.SignInThisMac && !u.SignInLooked(acc.ID)
		f.signInSlot = signInSlot{account: acc.ID, place: place, held: f.first.owedBy != "" && unread}
	}
	f.signInSlot.held = f.signInSlot.held || shown
	return f.signInSlot.held
}

func (u *UI) taskAccountLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		acc, need, ok := u.taskSignInNeed(f)
		if f.cont != nil || !u.taskSignInSlot(f, acc, ok) {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(signInRowTall)
			if !ok {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Min.Y)}
			}
			return u.taskSignInRow(gtx, f, acc, need)
		})
	}
}

const signInRowTall = 28

func (u *UI) taskSignInRow(gtx layout.Context, f *taskField, acc core.Account, need settingsview.SignInNeed) layout.Dimensions {
	words, ink := need.Words, theme.TextDim
	var row []layout.FlexChild
	if need.Missing {
		if acc.Name == core.TerminalAccountName {
			words = strings.TrimSuffix(oswords.Say(words), oswords.Say(" on this Mac"))
		}
		ink = theme.Danger
		row = append(row, layout.Rigid(kit.LabelledBox("task-account", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Account · "+acc.Name).Layout)), kit.Hspace(theme.Pad),
			layout.Rigid(u.OnLine(theme.TextSizeSmall, theme.DotSmall, func(gtx layout.Context) layout.Dimensions {
				return u.DotSized(gtx, core.Blocked, false, theme.DotSmall)
			})), kit.Hspace(theme.PadSmall+1))
	}
	row = append(row, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, words)
		l.MaxLines = 2
		return kit.LabelledBox("task-account-why", l.Layout)(gtx)
	}))
	if need.SignIn != nil {
		row = append(row, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			kind, chord := kit.ButtonPlain, ""
			if need.Missing {
				kind = kit.ButtonPrimary
			}
			if u.taskSignInFirst(f) != nil {
				chord = keymap.Spell("↩")
			}
			return u.ButtonWith(gtx, &f.signIn, "btn:task-sign-in", kind, kit.ButtonRegular, chordContent(u, "Sign In…", chord, kind))
		}))
	}
	tall := gtx.Constraints.Min.Y
	gtx.Constraints.Min.Y = 0
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	dims.Size.Y = max(dims.Size.Y, tall)
	return dims
}
