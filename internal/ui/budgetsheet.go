package ui

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

type budgetSheet struct {
	owner  core.BudgetOwner
	good   int
	period core.BudgetPeriod
	bad    bool
	stands string

	segs       [2]widget.Clickable
	above      widget.Clickable
	done       widget.Clickable
	cancel     widget.Clickable
	frame      asksheet.Sheet
	periodBtns []*widget.Clickable
}

const (
	budgetSheetWidth unit.Dp = 520
	budgetSheetTop   unit.Dp = 160
)

func (u *UI) OpenBudgetSheet(owner core.BudgetOwner) {
	sh := &budgetSheet{owner: owner, good: 10, period: core.BudgetEachWeek}
	if b, ok := u.state.BudgetFor(owner); ok {
		sh.good, sh.period, sh.stands = b.Percent, b.Period, b.LongWords()
	}
	sh.periodBtns = []*widget.Clickable{&sh.segs[0], &sh.segs[1]}
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupBudget}, budget: sh})
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
	u.popup.Query.Filter = "0123456789"
	u.popup.Query.SetText(strconv.Itoa(sh.good))
	u.popup.Query.SetCaret(len(u.popup.Query.Text()), 0)
}

func (u *UI) budgetSheetTitle(owner core.BudgetOwner) string {
	switch owner.Kind {
	case core.BudgetOfAgent:
		return "Budget for " + u.state.AgentTitle(owner.ID)
	case core.BudgetOfEverything:
		return "Budget for each agent, everywhere"
	}
	return "Budget for each agent in " + u.BudgetPlaceName(owner)
}

func (u *UI) budgetSheetSays(sh *budgetSheet) string {
	s := u.state
	var b strings.Builder
	if sh.period == core.BudgetInTotal {
		fmt.Fprintf(&b, "%d%% of a weekly limit, total (doesn't reset).", sh.good)
	} else {
		fmt.Fprintf(&b, "%d%% of each weekly limit (resets with the account's week).", sh.good)
	}
	holds := s.BudgetHoldsNow(sh.owner, sh.good, sh.period, u.now)
	if sh.owner.Kind != core.BudgetOfAgent {
		b.WriteString(" Includes all agents and subagents.")
		if holds > 0 {
			fmt.Fprintf(&b, " It holds %d now.", holds)
		}
		return b.String()
	}
	b.WriteString(" Counts this agent and the subagents it starts.")
	if p, lim, account, ok := s.AgentPart(sh.owner.ID, u.now); ok {
		fmt.Fprintf(&b, " It has used %s of %s so far%s", core.UsedPercent(p), s.WeekWordsOn(account, lim), usage.AgentPartMark(s, sh.owner.ID))
		if sh.period == core.BudgetInTotal {
			b.WriteString(", and " + core.UsedPercent(s.AgentUsedInTotal(sh.owner.ID)) + " since it started")
		}
		if holds > 0 {
			b.WriteString(": holds it now")
		}
		b.WriteString(".")
	}
	return b.String()
}

func (u *UI) budgetSheetAbove(owner core.BudgetOwner) string {
	if owner.Kind == core.BudgetOfAgent {
		if above, name, ok := u.budgetAbove(owner.ID); ok {
			whose := "Use " + name + "'s "
			if above.Owner.Kind == core.BudgetOfEverything {
				whose = "Use Every Agent's "
			}
			if above.Period == core.BudgetInTotal {
				return fmt.Sprintf("%s%d%% in Total", whose, above.Percent)
			}
			return fmt.Sprintf("%s%d%%", whose, above.Percent)
		}
	}
	return "Remove the Budget"
}

func (sh *budgetSheet) set() (core.Command, bool) {
	if sh.bad {
		return nil, false
	}
	return core.SetBudget{Owner: sh.owner, Percent: sh.good, Period: sh.period}, true
}

func (sh *budgetSheet) why() string {
	if sh.stands == "" {
		return "Type a number from 1 to 100."
	}
	return "Type a number from 1 to 100 (currently " + sh.stands + ")."
}

func (sh *budgetSheet) readBudgetField(text string) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 1 || n > 100 {
		sh.bad = true
		return
	}
	sh.good, sh.bad = n, false
}

func (u *UI) layoutBudgetSheet(gtx layout.Context) {
	p := &u.popup
	sh := p.budget
	if sh == nil {
		u.ClosePopup()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.Query, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.Escape()
			return
		}
	}
	done := sh.done.Clicked(gtx)
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			done = true
		}
	}
	sh.readBudgetField(p.Query.Text())
	for i, period := range []core.BudgetPeriod{core.BudgetEachWeek, core.BudgetInTotal} {
		if sh.segs[i].Clicked(gtx) {
			sh.period = period
		}
	}
	if sh.above.Clicked(gtx) {
		u.sink.Push(core.RemoveBudget{Owner: sh.owner})
		u.ClosePopup()
		return
	}
	can, why := true, ""
	if sh.owner.Kind == core.BudgetOfAgent {
		can, why = u.state.CanBudget(sh.owner.ID)
	}
	if cmd, ok := sh.set(); done && can && ok {
		u.sink.Push(cmd)
		u.ClosePopup()
		return
	}
	if sh.cancel.Clicked(gtx) {
		u.Escape()
		return
	}
	reached := "At its budget the agent pauses and asks before its next request."
	if sh.owner.Kind != core.BudgetOfAgent {
		reached = "At its budget an agent pauses and asks before its next request."
	}
	a := asksheet.Ask{ID: "budget-sheet", Title: u.budgetSheetTitle(sh.owner), Fact: reached,
		Body:    func(gtx layout.Context) layout.Dimensions { return u.budgetSheetBody(gtx, sh, can, why) },
		Answers: func(gtx layout.Context) layout.Dimensions { return u.budgetSheetFoot(gtx, sh, can, why) }}
	macro := op.Record(gtx.Ops)
	asksheet.Scrim(&u.Kit, gtx, "popup:budget")
	u.TabScoped(gtx, "popup:budget", func(gtx layout.Context) layout.Dimensions {
		return u.layoutBox(gtx, asksheet.Box{ID: "popup:budget", Width: budgetSheetWidth, Top: gtx.Dp(budgetSheetTop), Tag: &p.Tag}, &sh.frame, &a)
	})
	kit.Defer(gtx, macro.Stop())
}

func (u *UI) budgetSheetBody(gtx layout.Context, sh *budgetSheet, can bool, why string) layout.Dimensions {
	p := &u.popup
	on := 0
	if sh.period == core.BudgetInTotal {
		on = 1
	}
	border := theme.Accent
	if sh.bad {
		border = theme.Danger
	}
	word := func(text string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, text).Layout)
	}
	id, says, ink := "budget-sheet:counts", u.budgetSheetSays(sh), theme.TextDim
	switch {
	case sh.bad:
		id, says, ink = "budget-sheet:why", sh.why(), theme.Danger
	case !can:
		id, says, ink = "budget-sheet:cant", uiview.UpperFirst(why)+".", theme.Danger
	}
	return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(asksheet.RowPadX()).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						word("At most"), kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(56), gtx.Dp(56)
							return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return u.Area("field:budget-percent", u.Editor(&p.Query, "").Layout)(gtx)
							})
						}),
						kit.Hspace(8), word("% of"), kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Segmented(gtx, "budget-period", sh.periodBtns, []string{"each week", "in total"}, []string{"each-week", "total"}, on)
						}),
					)
				}),
				kit.Vspace(8),
				layout.Rigid(u.Area(id, u.NoteColour(says, ink))),
			)
		})
	})
}

func (u *UI) budgetSheetFoot(gtx layout.Context, sh *budgetSheet, can bool, why string) layout.Dimensions {
	set := asksheet.Button{Click: &sh.done, ID: "budget-sheet:done", Label: "Set Budget", Chord: keymap.Spell("↩"), Kind: kit.ButtonPrimary}
	switch {
	case !can:
		set.Off = uiview.UpperFirst(why) + "."
	case sh.bad:
		set.Off = sh.why()
	}
	return asksheet.FootRow(gtx, u.boxAnswer(asksheet.Button{Click: &sh.above, ID: "budget-sheet:above", Label: u.budgetSheetAbove(sh.owner)}), u.FootRoom("budget"),
		u.boxAnswer(asksheet.Button{Click: &sh.cancel, ID: "budget-sheet:cancel", Label: "Cancel", Chord: keymap.Spell("Esc")}), u.boxAnswer(set))
}
