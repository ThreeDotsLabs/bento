package ui

import (
	"image"
	"slices"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const (
	bubbleTail     unit.Dp = 8
	bubbleTailHalf unit.Dp = 7
	bubbleTailTop  unit.Dp = 24
	bubbleSlide    unit.Dp = 8
	bubbleMinMain          = 2 * windowview.NoticeWideWidth
)

func (u *UI) conciergeRailButton() (at image.Rectangle, right, ok bool) {
	for i := range u.sides {
		s := &u.sides[i]
		if s.stripAt.Empty() {
			continue
		}
		for _, group := range s.icons {
			for _, ic := range group {
				if ic.id == uiview.TwConcierge {
					return ic.r.Add(s.stripAt.Min), s.right, true
				}
			}
		}
	}
	return image.Rectangle{}, false, false
}

func (u *UI) bubbleAnchor(gtx layout.Context, n core.Notice) (at image.Rectangle, right, ok bool) {
	if n.Kind != core.SuggestionKind || gtx.Constraints.Max.X-u.rightOfMain-u.mainX < gtx.Dp(bubbleMinMain) {
		return image.Rectangle{}, false, false
	}
	return u.conciergeRailButton()
}

func (u *UI) bubbleGivesWay(b *shipview.NoticeButtons) bool {
	if _, up := u.shipCardInFront(); up {
		return true
	}
	own := b.Sheet.DotsMenu()
	return u.Modal() != "" || slices.ContainsFunc(u.openMenus, func(m *menus.Menu) bool { return m != own && m.Area.Active() })
}

func (u *UI) suggestionYields() bool {
	if !u.OverviewOpen() {
		return u.paneWaits
	}
	ag, ok := u.state.AgentForPane(u.state.InFront())
	return ok && u.state.AsksOnItsScreen(&ag)
}

func (u *UI) suggestionAway(n core.Notice) bool {
	return n.Suggestion == core.SuggestOverviewDeck && !u.state.OverviewBoardOpen()
}

func bubblePlace(anchor image.Rectangle, right bool, size image.Point, top, bottom, tail, tailTop, clear int) (at image.Point, tailY int) {
	x := anchor.Max.X + tail
	if right {
		x = anchor.Min.X - tail - size.X
	}
	centre := (anchor.Min.Y + anchor.Max.Y) / 2
	y := max(min(centre-tailTop, bottom-size.Y), top)
	return image.Pt(x, y), min(max(centre-y, clear), size.Y-clear)
}

const bubbleRegion = "concierge-bubble"

func (u *UI) conciergeBubble(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons, anchor image.Rectangle, right bool, top, bottom int) {
	w := noticeLookWidth(gtx, n, u.noticeWidth(gtx, n, b))
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(bottom-top, 0))}
	m := op.Record(gtx.Ops)
	dims := u.TabRegion(cgtx, bubbleRegion, func(gtx layout.Context) layout.Dimensions {
		return u.overBalloon(gtx, b, func(gtx layout.Context) layout.Dimensions { return u.noticeLookDraw(gtx, n) })
	})
	call := m.Stop()

	tail, half := gtx.Dp(bubbleTail), gtx.Dp(bubbleTailHalf)
	at, tailY := bubblePlace(anchor, right, dims.Size, top, bottom, tail, gtx.Dp(bubbleTailTop), gtx.Dp(theme.RadiusWindow)+half)
	p, _ := u.Progress(gtx, &b.Arr)
	if !u.reduceMotion {
		away := int((1 - p) * float32(gtx.Dp(bubbleSlide)))
		if right {
			away = -away
		}
		at.X += away
	}
	u.TipsOff = append(u.TipsOff, image.Rectangle{Max: dims.Size}.Add(at))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	fade := paint.PushOpacity(gtx.Ops, p)
	call.Add(gtx.Ops)
	side := 0
	if right {
		side = dims.Size.X
	}
	drawBubbleTail(gtx, side, tailY, tail, half, right)
	fade.Pop()

	stop := u.balloonKeys.cur
	stop.rank = balloonRankCorner
	u.balloonStop(stop)
	u.balloonRing(gtx, u.balloonKeys.look, stop.btns, stop.id, dims.Size)
	u.balloonKeys.cur, u.balloonKeys.look = balloonStop{}, balloonLook{}
}

func drawBubbleTail(gtx layout.Context, x, y, reach, half int, right bool) {
	line := float32(max(gtx.Dp(1), 1))
	foot, tip := float32(x)+line, float32(x-reach)
	if right {
		foot, tip = float32(x)-line, float32(x+reach)
	}
	point := func(px float32, dy int) f32.Point { return f32.Pt(px, float32(y+dy)) }
	outline := func(closed bool) clip.PathSpec {
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(point(foot, -half))
		path.LineTo(point(tip, 0))
		path.LineTo(point(foot, half))
		if closed {
			path.Close()
		}
		return path.End()
	}
	paint.FillShape(gtx.Ops, theme.Popup, clip.Outline{Path: outline(true)}.Op())
	paint.FillShape(gtx.Ops, kit.SurfaceEdge(), clip.Stroke{Path: outline(false), Width: line}.Op())
	labelRect(gtx, image.Rect(min(int(foot), int(tip)), y-half, max(int(foot), int(tip)), y+half), "suggestion:tail")
}

func (u *UI) suggestionWords(n core.Notice, b *shipview.NoticeButtons, label string) layout.Widget {
	lines := strings.Split(uiview.SuggestionWords(n.Body, u.Hint(keymap.NewWorktree)), "\n")
	return u.Area(label, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(lines))
		for i, line := range lines {
			ink := theme.TextDim
			switch {
			case i == 0 && n.Lead:
				ink = theme.Text
			case n.Lead:
				children = append(children, kit.Vspace(settingsview.ParagraphAir))
			case i > 0:
				children = append(children, kit.Vspace(4))
			}
			last := i == len(lines)-1
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !last || n.Open == nil || n.Caption != "" {
					l := u.Label(theme.FontUI, theme.TextSize, ink, line)
					l.MaxLines = 0
					return l.Layout(gtx)
				}
				return u.wordsThenLink(gtx, n, b, line, theme.TextSize)
			}))
		}
		if n.Suggestion == core.SuggestOverviewDeck {
			children = append(children, kit.Vspace(10), layout.Rigid(u.drawOverviewPicture))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) suggestionCaption(n core.Notice, b *shipview.NoticeButtons, label string) layout.Widget {
	return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		if n.Open == nil {
			return u.NoteColour(n.Caption, theme.TextDim)(gtx)
		}
		return u.wordsThenLink(gtx, n, b, n.Caption, theme.TextSizeNote)
	})
}

func (u *UI) wordsThenLink(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons, line string, size unit.Sp) layout.Dimensions {
	words := strings.Fields(oswords.Say(line))
	flow := make([]layout.Widget, 0, len(words)+1)
	for _, w := range words {
		flow = append(flow, u.Label(theme.FontUI, size, theme.TextDim, w).Layout)
	}
	flow = append(flow, func(gtx layout.Context) layout.Dimensions {
		dims := u.LinkSized(gtx, &b.Open, "suggestion:docs", n.OpenLabel, size)
		if u.balloonKeys.look.ring("docs") {
			gap := gtx.Dp(kit.RingTextGap)
			u.Ring(gtx, &u.balloonKeys.tag, image.Rect(-gap, 0, dims.Size.X+gap, dims.Size.Y), kit.ButtonRadius(gtx))
			kit.LabelledBox("suggestion:docs:lit", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: dims.Size} })(gtx)
		}
		return dims
	})
	space := unit.Dp(4)
	if size < theme.TextSize {
		space = 3
	}
	return uiview.FlowRow(gtx, space, 0, flow...)
}

func (u *UI) suggestionActed(n core.Notice, a core.NoticeAction) {
	if _, off := a.Cmd.(core.SetKeyTips); n.Suggestion == "" || a.InDots || off {
		return
	}
	u.sink.Push(core.SuggestionActed{ID: n.Suggestion})
}

func (u *UI) noticeWidth(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) int {
	w := gtx.Dp(windowview.NoticeWidth)
	if n.Progress != nil && b.OutputShown(n) || len(n.Actions) > 1 {
		w = gtx.Dp(windowview.NoticeWideWidth)
	}
	if showsSteps(n) {
		w = max(w, gtx.Dp(noticeStepsWidth))
	}
	if len(n.Actions) > 2 || n.ActionsFirst && len(n.Actions) > 1 || besideAndPrimary(n) {
		w = gtx.Dp(windowview.NoticeWidestWidth)
	}
	return w
}

func (u *UI) suggestionEscCloses(id string) bool {
	for _, n := range u.state.Notices {
		if (n.Kind == core.KeysIntroKind || n.Kind == core.SuggestionKind) && id == noticeStopID(n.ID) {
			return true
		}
	}
	return false
}

func (u *UI) suggestionDot() bool {
	return u.state.Settings.Suggestions.Dot && len(settingsview.ListedSuggestions(u.state)) > 0
}

func (u *UI) conciergeBadge(gtx layout.Context) layout.Widget {
	if w := u.ConciergeWaiting(gtx); w != nil {
		return w
	}
	if !u.suggestionDot() {
		return nil
	}
	return kit.LabelledBox("concierge:suggestion-dot", func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(7)
		kit.FillRoundRect(gtx, image.Pt(d, d), theme.Accent, d/2)
		return layout.Dimensions{Size: image.Pt(d, d)}
	})
}

func (u *UI) conciergeBadgeTip() string {
	if tip := u.ConciergeWaitingTip(); tip != "" || !u.suggestionDot() {
		return tip
	}
	return "Concierge: the suggestion you closed is in its pane"
}
