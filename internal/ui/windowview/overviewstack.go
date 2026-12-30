package windowview

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	ovStackW     unit.Dp = 440
	ovStackWide  unit.Dp = 560
	ovStackH     unit.Dp = 66
	ovStackFoot  unit.Dp = 16
	ovStackPulse         = 1200 * time.Millisecond
)

type ovStack struct {
	click        widget.Clickable
	done, resume kit.ActionClick
	rect         image.Rectangle
}

func (st *ovStack) shows(u *WindowView, v *OverviewView) bool {
	return !u.OverviewInside() && len(v.deckNow) > 0
}

func (st *ovStack) pickUp(u *WindowView, v *OverviewView) {
	if !st.shows(u, v) {
		return
	}
	v.Undo.push(u, "Pick Up the Cards", core.RestoreDeck{Deck: u.State().Overview.Deck})
	front := u.State().Overview.Deck.Front
	if _, ok := deckCard(v.deckNow, front); !ok {
		front = ""
		if pile := u.State().Pile(v.deckNow); len(pile) > 0 {
			front = pile[0].PaneID
		}
	}
	v.Deck.moved(u, v, front, ovByHand)
	u.Sink().Push(core.DeckPickUp{})
}

func (st *ovStack) layout(u *WindowView, gtx layout.Context, v *OverviewView) {
	if !st.shows(u, v) {
		st.rect = image.Rectangle{}
		return
	}
	if st.click.Clicked(gtx) {
		st.pickUp(u, v)
	}
	if st.done.Clicked(gtx) {
		u.ShareClick(keymap.OverviewDoneAll)
		v.doneWithAllFinished(u)
	}
	if st.resume.Clicked(gtx) {
		u.ShareClick(keymap.OverviewResumeAll)
		v.resumeAll(u)
	}
	var count core.DeckCounts
	count.Count(v.deckNow)
	asks, results, cut, failed := count.Asks, count.Finished, count.Interrupted, count.Failed
	resumable := 0
	for _, c := range v.deckNow {
		if ag, ok := u.State().Agent(c.AgentID); ok && c.Turn.Why == core.ResultCut && uiview.ResumesNow(u.State(), ag) {
			resumable++
		}
	}
	btn := ""
	switch {
	case resumable > 0:
		btn = fmt.Sprintf("Resume All · %d", resumable)
	case cut > 0:
	case results > 0:
		btn = fmt.Sprintf("Done With All Finished · %d", results)
	}
	size := gtx.Constraints.Max
	n := asks + results + cut + failed
	title, sub, fail := stackWords(asks, results, cut, failed, len(v.putBackNow))
	b := &v.Board
	w := gtx.Dp(16+9+12+12) + max(b.Width(u, gtx, true, theme.TextSizeTitle, title)+b.Width(u, gtx, false, theme.TextSizeTitle, sub+fail), gtx.Dp(200))
	w += b.Width(u, gtx, true, theme.TextSizeNote, keymap.KeyWord(key.NameReturn)) + b.Width(u, gtx, false, theme.TextSizeNote, "Pick up") + gtx.Dp(30)
	if btn != "" {
		w += b.Width(u, gtx, true, theme.TextSize, btn) + gtx.Dp(40)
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
		kit.FillRoundRectAt(gtx, under, theme.Mix(theme.SurfaceRaised, theme.Bg, float32(i)*0.25), rad-1)
		u.Strokes.Rrect(gtx, under, rad-1, 1, theme.BorderLight)
		off := op.Offset(under.Min).Push(gtx.Ops)
		kit.LabelledBox(fmt.Sprintf("overview-stack:under-%d", i), menus.Nothing)(gtx)
		off.Pop()
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	u.Surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: r.Size()} })
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: r.Size()}, theme.SurfaceRaised, rad)
	ring, width := theme.BorderLight, float32(1)
	if v.Board.onStack(u) {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: r.Size()}.Inset(-gtx.Dp(3)), rad+gtx.Dp(3), float32(gtx.Dp(4)), theme.Mix(OvGround(), theme.Accent, 0.28))
		ring, width = theme.Accent, 2
		kit.LabelledBox("overview-stack:selected", menus.Nothing)(gtx)
	}
	if pulse, _ := v.Arrival.Pulsing(gtx.Now, ovStackPulse); pulse {
		ring, width = theme.StatusColor(core.Blocked), 2
		kit.LabelledBox("overview-stack:pulse", menus.Nothing)(gtx)
	}
	u.Strokes.Rrect(gtx, image.Rectangle{Max: r.Size()}, rad, width, ring)
	dot := core.Done
	if asks > 0 || asks+results+cut == 0 {
		dot = core.Blocked
	}
	top := st.topWords(u, v)
	st.click.Layout(gtx, kit.Labelled("overview:stack", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: r.Size()}
	}))
	layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return ovMid(gtx, func(gtx layout.Context) layout.Dimensions {
			return st.row(u, gtx, dot, title, sub, fail, top, btn, resumable)
		})
	})
}

func (st *ovStack) row(u *WindowView, gtx layout.Context, dot core.Status, title, sub, fail, top, btn string, cut int) layout.Dimensions {
	{
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.DotWidget(dot, false)),
			kit.Hspace(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Area("overview-stack:"+title+sub+fail, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.TextDim, sub).Layout),
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.PRClosed, fail).Layout),
						)
					}),
					kit.Vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, top)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case cut > 0:
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.ButtonTip(gtx, "overview:resume-all", "Resume All", &st.resume, keymap.OverviewResumeAll, kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &st.resume.Clickable, "overview:resume-all", btn, false)
						})
					})
				case btn != "":
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.ButtonTip(gtx, "overview:done-all", "Done With All Finished", &st.done, keymap.OverviewDoneAll, kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &st.done.Clickable, "overview:done-all", btn, false)
						})
					})
				}
				return layout.Dimensions{}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, keymap.KeyWord(key.NameReturn)) }),
					kit.Hspace(6),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Pick up").Layout),
				)
			}),
		)
	}
}

func stackWords(asks, results, cut, failed, back int) (title, sub, fail string) {
	if failed > 0 {
		fail = fmt.Sprintf("%d failed", failed)
	}
	if asks+results+cut == 0 {
		return "", "", fail
	}
	var parts []string
	if asks > 0 {
		parts = append(parts, waitForYou(asks))
	}
	if results > 0 {
		parts = append(parts, fmt.Sprintf("%d finished", results))
	}
	if cut > 0 {
		parts = append(parts, fmt.Sprintf("%d interrupted", cut))
	}
	if back > 0 {
		parts = append(parts, fmt.Sprintf("%d put back", back))
	}
	title = parts[0]
	if len(parts) > 1 {
		sub = " · " + strings.Join(parts[1:], " · ")
	}
	if fail != "" {
		fail = " · " + fail
	}
	return title, sub, fail
}

func waitForYou(n int) string {
	if n == 1 {
		return "1 waits for you"
	}
	return fmt.Sprintf("%d wait for you", n)
}

func (st *ovStack) topWords(u *WindowView, v *OverviewView) string {
	front := u.State().Overview.Deck.Front
	if _, ok := deckCard(v.deckNow, front); !ok {
		front = ""
		if pile := u.State().Pile(v.deckNow); len(pile) > 0 {
			front = pile[0].PaneID
		}
	}
	s, ok := v.ShownOf(front)
	if !ok {
		return ""
	}
	word, _ := tileWord(u, s, u.Now())
	return s.Title + " · " + word
}
