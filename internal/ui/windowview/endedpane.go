package windowview

import (
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	endedCardMost  unit.Dp = 560
	emptyPaneAfter         = time.Second
)

type endedCard struct {
	id            string
	title, text   string
	failed, waits bool
	said          string
	buttons       []layout.Widget
}

func (u *WindowView) endedCardView(gtx layout.Context, c endedCard) layout.Dimensions {
	size := gtx.Constraints.Max
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx = kit.OnPane(gtx)
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(endedCardMost))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						switch {
						case c.waits:
							return u.Loader(theme.Accent, uiview.LoaderSmall)(gtx)
						case c.failed:
							return kit.SmallIconColour(gtx, u.Icons().CheckFail, 18, theme.Danger)
						}
						return kit.SmallIconColour(gtx, u.Icons().Held, 18, theme.TextDim)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ink := theme.Text
						if c.failed {
							ink = theme.Danger
						}
						l := u.Label(theme.FontUIBold, theme.TextSizeTitle, ink, c.title)
						l.MaxLines = 0
						return u.Area(c.id, l.Layout)(gtx)
					})}
					if c.text != "" {
						rows = append(rows, kit.Vspace(3), layout.Rigid(u.Area(c.id+":text", u.NoteColour(c.text, theme.TextDim))))
					}
					if c.said != "" {
						rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Tipped(gtx, "tooltip:"+c.id, c.said, u.SaidTerm(c.id+":said", c.said, startErrorLines))
						}))
					}
					if len(c.buttons) > 0 {
						rows = append(rows, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return uiview.FlowRowMiddle(gtx, 8, 8, c.buttons...)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				}),
			)
		})
	})
	return layout.Dimensions{Size: size}
}

func (v *TermPane) emptyPane(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) layout.Dimensions {
	if st.emptySince.IsZero() {
		st.emptySince = gtx.Now
	}
	if left := st.emptySince.Add(emptyPaneAfter); gtx.Now.Before(left) {
		u.WakeAt(left)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	v.exitInput(u, gtx, st, pane)
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &st.Tag, Name: key.NameReturn})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.Sink().Push(core.RestartPane{PaneID: pane.ID})
		}
	}
	id := string(pane.ID)
	c := endedCard{id: "empty-pane:" + id, title: "Nothing runs in this tab"}
	again := "Restart"
	switch pane.Kind {
	case core.PaneAgent:
		name := reachProgram(pane)
		if ag, ok := u.State().AgentForPane(pane.ID); ok && ag.Name != "" {
			name = ag.Name
		}
		c.title, c.text = name+" isn't running", "It hasn't had a turn here yet."
		if pane.Saved {
			c.text, again = "Its conversation is kept.", "Resume"
		}
	case core.PaneShell:
		c.title = "The shell isn't running"
	}
	c.buttons = []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &st.restart, "btn:restart:"+id, again+keymap.Spell("  ↩"), true)
		},
		func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &st.closeTab, "btn:close-pane:"+id, "Close", false)
		},
	}
	return u.endedCardView(gtx, c)
}

func (v *TermPane) startErrorCard(u *WindowView, gtx layout.Context, pane core.Pane, b startErrorBarOf) layout.Dimensions {
	title, text := firstSentence(b.words)
	return u.endedCardView(gtx, endedCard{id: "start-error:" + string(pane.ID), title: title, text: text, said: b.said,
		failed: b.failed, waits: b.waits, buttons: b.buttons})
}

func firstSentence(words string) (first, rest string) {
	first, rest, _ = strings.Cut(strings.TrimSpace(words), ". ")
	return strings.TrimSuffix(first, "."), strings.TrimSpace(rest)
}

func (u *WindowView) resumeAskUp(pane core.ID) bool {
	for _, home := range []uiview.PromptHome{uiview.PromptPane, uiview.PromptOverview} {
		w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
		if w != nil && !w.Folded && w.shown == "interrupted" && w.Frame+1 >= u.FrameN() && !w.drawn.Empty() {
			return true
		}
	}
	return false
}
