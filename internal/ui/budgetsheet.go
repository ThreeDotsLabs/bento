package ui

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
	periodBtns []*widget.Clickable
}

const budgetSheetWidth = 480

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
		fmt.Fprintf(&b, "%d%% of one week's limit, counted over its whole life; it never starts again.", sh.good)
	} else {
		fmt.Fprintf(&b, "%d%% of each week of the account it runs on; it starts again when the week resets.", sh.good)
	}
	holds := s.BudgetHoldsNow(sh.owner, sh.good, sh.period, u.now)
	if sh.owner.Kind != core.BudgetOfAgent {
		b.WriteString(" Counts each agent there, now and later, and the subagents it starts.")
		if holds > 0 {
			fmt.Fprintf(&b, " It holds %d now.", holds)
		}
		return b.String()
	}
	b.WriteString(" Counts this agent and the subagents it starts.")
	if p, lim, _, ok := s.AgentPart(sh.owner.ID, u.now); ok {
		fmt.Fprintf(&b, " It has used %s of %s so far%s", core.UsedPercent(p), core.WeekWords(lim), usage.AgentPartMark(s, sh.owner.ID))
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
			if above.Owner.Kind == core.BudgetOfEverything {
				name = "Everywhere"
			}
			if above.Period == core.BudgetInTotal {
				return fmt.Sprintf("As %s: %d%% in Total", name, above.Percent)
			}
			return fmt.Sprintf("As %s: %d%%", name, above.Percent)
		}
	}
	return "No Budget"
}

func (sh *budgetSheet) set() (core.Command, bool) {
	if sh.bad {
		return nil, false
	}
	return core.SetBudget{Owner: sh.owner, Percent: sh.good, Period: sh.period}, true
}

func (sh *budgetSheet) why() string {
	if sh.stands == "" {
		return "A budget is between 1 and 100% of a week. Nothing is set until this reads."
	}
	return "A budget is between 1 and 100% of a week. It stays at " + sh.stands + " until this reads."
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
	on := 0
	if sh.period == core.BudgetInTotal {
		on = 1
	}
	u.Overlay(gtx, layout.N, 160, budgetSheetWidth, "popup:budget", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		say := func(id, text string, ink kit.Colour) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8}.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
					l.MaxLines = 0
					return l.Layout(gtx)
				}))
			})
		}
		children := []layout.FlexChild{
			layout.Rigid(u.Area("budget-sheet:title", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, u.budgetSheetTitle(sh.owner)).Layout)),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				border := theme.Accent
				if sh.bad {
					border = theme.Danger
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "At most").Layout),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(56), gtx.Dp(56)
						return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							es := u.Editor(&p.Query, "")
							es.Font = theme.FontMono
							return u.Area("field:budget-percent", es.Layout)(gtx)
						})
					}),
					kit.Hspace(6),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "% of").Layout),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Segmented(gtx, "budget-period", sh.periodBtns, []string{"each week", "in total"}, []string{"each-week", "total"}, on)
					}),
				)
			}),
		}
		if sh.bad {
			children = append(children, say("budget-sheet:why", sh.why(), theme.Danger))
		} else {
			children = append(children, say("budget-sheet:counts", u.budgetSheetSays(sh), theme.TextDim))
		}
		if !can {
			children = append(children, say("budget-sheet:cant", uiview.UpperFirst(why)+".", theme.Danger))
		}
		reached := "Reached: the agent is held before its next request and asks you. Nothing is lost; you allow more, raise it or remove it."
		if sh.owner.Kind != core.BudgetOfAgent {
			reached = "Reached: an agent is held before its next request and asks you. Nothing is lost; you allow more, raise it or remove it."
		}
		children = append(children,
			say("budget-sheet:reached", reached, theme.TextDim),
			kit.Vspace(14),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.FootRoom("budget")),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &sh.above, "budget-sheet:above", u.budgetSheetAbove(sh.owner), false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &sh.done, "budget-sheet:done", "Done", true)
					}),
				)
			}),
		)
		return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}
