package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovStackW     unit.Dp = 440
	ovStackWide  unit.Dp = 560
	ovStackH     unit.Dp = 66
	ovStackFoot  unit.Dp = 16
	ovStackPulse         = 1200 * time.Millisecond
)

type ovStack struct {
	click, done, resume widget.Clickable
	rect                image.Rectangle
}

func (st *ovStack) shows(u *UI, v *overviewView) bool {
	return !u.overviewInside() && len(v.deckNow) > 0
}

func (st *ovStack) pickUp(u *UI, v *overviewView) {
	if !st.shows(u, v) {
		return
	}
	v.undo.push(u, "Pick Up the Cards", core.RestoreDeck{Deck: u.state.Overview.Deck})
	front := u.state.Overview.Deck.Front
	if _, ok := deckCard(v.deckNow, front); !ok {
		front = ""
		if pile := u.state.Pile(v.deckNow); len(pile) > 0 {
			front = pile[0].PaneID
		}
	}
	v.deck.moved(u, v, front, ovByHand)
	v.motion.comeFrom(v.stackRect(), ovStepFor, 0)
	u.sink.Push(core.DeckPickUp{})
}

func (st *ovStack) layout(u *UI, gtx layout.Context, v *overviewView) {
	if !st.shows(u, v) {
		st.rect = image.Rectangle{}
		return
	}
	if st.click.Clicked(gtx) {
		st.pickUp(u, v)
	}
	if st.done.Clicked(gtx) {
		v.doneWithAllFinished(u)
	}
	if st.resume.Clicked(gtx) {
		u.sink.Push(core.ResumeInterrupted{})
	}
	asks, results, cut, failed := 0, 0, 0, 0
	for _, c := range v.deckNow {
		switch {
		case c.Asks():
			asks++
		case c.Turn.Why == core.ResultCut:
			cut++
		case c.Shell():
			failed++
		default:
			results++
		}
	}
	btn := ""
	switch {
	case cut > 0:
		btn = fmt.Sprintf("Resume All · %d", cut)
	case results > 0:
		btn = fmt.Sprintf("Done With All Finished · %d", results)
	}
	size := gtx.Constraints.Max
	n := asks + results + cut + failed
	title, sub, fail := stackWords(asks, results, cut, failed)
	b := &v.board
	w := gtx.Dp(16+9+12+12) + max(b.width(u, gtx, true, theme.TextSizeTitle, title)+b.width(u, gtx, false, theme.TextSizeTitle, sub+fail), gtx.Dp(200))
	w += b.width(u, gtx, true, theme.TextSizeNote, "return") + b.width(u, gtx, false, theme.TextSizeNote, "Pick up") + gtx.Dp(30)
	if btn != "" {
		w += b.width(u, gtx, true, theme.TextSize, btn) + gtx.Dp(40)
	}
	min0 := gtx.Dp(ovStackW)
	if btn != "" {
		min0 = gtx.Dp(ovStackWide)
	}
	w = min(max(w, min0), size.X-2*gtx.Dp(ovBoardSide))
	h := gtx.Dp(ovStackH)
	r := image.Rect((size.X-w)/2, size.Y-gtx.Dp(ovStackFoot)-h, (size.X+w)/2, size.Y-gtx.Dp(ovStackFoot))
	st.rect = r
	rad := gtx.Dp(13)
	for i := min(n-1, 2); i >= 1; i-- {
		in, up := gtx.Dp(10)*i, gtx.Dp(7)*i
		under := image.Rect(r.Min.X+in, r.Min.Y-up, r.Max.X-in, r.Min.Y-up+gtx.Dp(60))
		fillRoundRectAt(gtx, under, theme.Mix(theme.SurfaceRaised, theme.Bg, float32(i)*0.25), rad-1)
		u.strokes.rrect(gtx, under, rad-1, 1, theme.BorderLight)
		off := op.Offset(under.Min).Push(gtx.Ops)
		labelledBox(fmt.Sprintf("overview-stack:under-%d", i), nothing)(gtx)
		off.Pop()
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	u.surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: r.Size()} })
	fillRoundRectAt(gtx, image.Rectangle{Max: r.Size()}, theme.SurfaceRaised, rad)
	ring, width := theme.BorderLight, float32(1)
	if v.board.onStack(u) {
		u.strokes.rrect(gtx, image.Rectangle{Max: r.Size()}.Inset(-gtx.Dp(3)), rad+gtx.Dp(3), float32(gtx.Dp(4)), theme.Mix(theme.Bg, theme.Accent, 0.28))
		ring, width = theme.Accent, 2
		labelledBox("overview-stack:selected", nothing)(gtx)
	}
	if pulse, p := v.arrival.pulsing(gtx.Now, ovStackPulse); pulse {
		ring, width = theme.Mix(theme.SurfaceRaised, theme.StatusColor(core.Blocked), 1-p), 2
		labelledBox("overview-stack:pulse", nothing)(gtx)
	}
	u.strokes.rrect(gtx, image.Rectangle{Max: r.Size()}, rad, width, ring)
	dot := core.Done
	if asks > 0 || asks+results+cut == 0 {
		dot = core.Blocked
	}
	top := st.topWords(u, v)
	st.click.Layout(gtx, labelled("overview:stack", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: r.Size()}
	}))
	layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return ovMid(gtx, func(gtx layout.Context) layout.Dimensions {
			return st.row(u, gtx, dot, title, sub, fail, top, btn, cut)
		})
	})
}

func (st *ovStack) row(u *UI, gtx layout.Context, dot core.Status, title, sub, fail, top, btn string, cut int) layout.Dimensions {
	{
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.dotWidget(dot, false)),
			hspace(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.area("overview-stack:"+title+sub+fail, u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeTitle, theme.TextDim, sub).Layout),
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeTitle, theme.PRClosed, fail).Layout),
						)
					}),
					vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, top)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case cut > 0:
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "overview:resume-all", "Resume All", keymap.OverviewResumeAll, tipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &st.resume, "overview:resume-all", btn, false)
						})
					})
				case btn != "":
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "overview:done-all", "Done With All Finished", keymap.OverviewDoneAll, tipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &st.done, "overview:done-all", btn, false)
						})
					})
				}
				return layout.Dimensions{}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, "return") }),
					hspace(6),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Pick up").Layout),
				)
			}),
		)
	}
}

func stackWords(asks, results, cut, failed int) (title, sub, fail string) {
	n := asks + results + cut
	if failed > 0 {
		fail = fmt.Sprintf("%d failed", failed)
	}
	if n == 0 {
		return "", "", fail
	}
	title = fmt.Sprintf("%d wait for you", n)
	if n == 1 {
		title = "1 waits for you"
	}
	var parts []string
	if asks > 0 {
		parts = append(parts, fmt.Sprintf("%d ask", asks))
	}
	if results > 0 {
		parts = append(parts, fmt.Sprintf("%d finished", results))
	}
	if cut > 0 {
		parts = append(parts, fmt.Sprintf("%d interrupted", cut))
	}
	if len(parts) > 0 {
		sub = " · " + strings.Join(parts, " · ")
	}
	if fail != "" {
		fail = " · " + fail
	}
	return title, sub, fail
}

func (st *ovStack) topWords(u *UI, v *overviewView) string {
	front := u.state.Overview.Deck.Front
	if _, ok := deckCard(v.deckNow, front); !ok {
		front = ""
		if pile := u.state.Pile(v.deckNow); len(pile) > 0 {
			front = pile[0].PaneID
		}
	}
	s, ok := v.shownOf(front)
	if !ok {
		return ""
	}
	word, _ := tileWord(u, s, u.now)
	return s.title + " · " + word
}
