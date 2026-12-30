package ui

import (
	"cmp"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type tabsView struct {
	inHead       bool
	prevQuiet    bool
	newTab       widget.Clickable
	newMenu      menus.Menu
	newMenuWas   bool
	scrollX      int
	hscroll      int
	shown        core.ID
	shownIdx     int
	shownAvail   int
	drag         tabDrag
	slide        tabSlide
	hidden       []core.ID
	hiddenWorst  core.Status
	hiddenAgents bool
	more         widget.Clickable
	moreMenu     menus.Menu
}

const (
	tabMaxWidth   unit.Dp = 240
	tabMoreWidth  unit.Dp = 52
	tabMoreHeight unit.Dp = 28
	tabCrossRoom  unit.Dp = 28
	tabFadeWidth  unit.Dp = 32
	tabFadeSolid  unit.Dp = 8
)

func (v *tabsView) layout(u *UI, a *tabArea) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.HeadHeight))
		gtx.Constraints = layout.Exact(size)
		kit.FillRect(gtx, size, theme.Surface)
		h, ok := a.home(u)
		if !ok {
			return layout.Dimensions{Size: size}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				plus := op.Record(gtx.Ops)
				plusDims := v.plus(u, gtx)
				plusCall := plus.Stop()
				runW := 0
				if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok && h.wt != nil && u.runShown(sp, *h.wt) {
					rgtx := gtx
					rgtx.Constraints.Min = image.Point{}
					run := op.Record(gtx.Ops)
					runDims := layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
						return u.runButton(gtx, sp, *h.wt)
					})
					runCall := run.Stop()
					runW = runDims.Size.X
					t := op.Offset(image.Pt(gtx.Constraints.Max.X-runW, (gtx.Constraints.Max.Y-runDims.Size.Y)/2)).Push(gtx.Ops)
					runCall.Add(gtx.Ops)
					t.Pop()
				}
				sgtx := gtx
				sgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X-plusDims.Size.X-runW, gtx.Constraints.Max.Y)}
				lead := tabLead(gtx)
				sgtx.Constraints.Max.X -= lead
				stripRec := op.Record(gtx.Ops)
				strip := v.strip(u, sgtx, h)
				stripCall := stripRec.Stop()
				if strip.Size.X > 0 {
					track := tabTrack(gtx, strip.Size).Add(image.Pt(lead, 0))
					kit.FillRoundRectAt(gtx, track, kit.StripTrackFill(), tabRadius(track.Dy()))
				}
				lt := op.Offset(image.Pt(lead, 0)).Push(gtx.Ops)
				stripCall.Add(gtx.Ops)
				lt.Pop()
				strip.Size.X += lead
				x := strip.Size.X
				if len(v.hidden) > 0 {
					t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
					x += v.moreButton(u, gtx, h).Size.X
					t.Pop()
				}
				t := op.Offset(image.Pt(x, (gtx.Constraints.Max.Y-plusDims.Size.Y)/2)).Push(gtx.Ops)
				plusCall.Add(gtx.Ops)
				t.Pop()
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}),
		)
	}
}

func tabSegment(gtx layout.Context, w, h int, fill color.NRGBA) {
	segH := tabFaceHeight(gtx, h)
	side := gtx.Dp(3)
	top := tabFaceTop(h, segH)
	kit.FillRoundRectAt(gtx, image.Rect(side, top, w-side, top+segH), fill, tabRadius(segH))
}

func tabShape(gtx layout.Context, size image.Point) (image.Rectangle, int) {
	segH := tabFaceHeight(gtx, size.Y)
	side, top := gtx.Dp(3), tabFaceTop(size.Y, segH)
	return image.Rect(side, top, size.X-side, top+segH), tabRadius(segH)
}

func tabFaceHeight(gtx layout.Context, h int) int {
	return h - gtx.Dp(12)
}

func tabTrackHeight(h unit.Dp) unit.Dp {
	return h - 8
}

func tabTrack(gtx layout.Context, size image.Point) image.Rectangle {
	trackH := gtx.Dp(tabTrackHeight(gtx.Metric.PxToDp(size.Y)))
	top := (size.Y - trackH) / 2
	return image.Rect(gtx.Dp(1), top, size.X-gtx.Dp(1), top+trackH)
}

func tabFaceTop(h, segH int) int {
	return (h - segH) / 2
}

func (v *tabsView) trackFill() color.NRGBA {
	if v.inHead {
		return kit.TrackFill()
	}
	return kit.StripTrackFill()
}

func tabLead(gtx layout.Context) int {
	return gtx.Dp(theme.TabLead)
}

func tabRadius(h int) int {
	return h / 2
}

func tabFlat(gtx layout.Context, w, h int, fill color.NRGBA) {
	segH := tabFaceHeight(gtx, h)
	side := gtx.Dp(3)
	top := tabFaceTop(h, segH)
	r := image.Rect(side, top, w-side, top+segH)
	kit.RimFace(gtx, r, tabRadius(segH), fill)
}

func (u *UI) tabAgentKind(p core.Pane) core.AgentKind {
	if p.AgentID == "" {
		return ""
	}
	return cmp.Or(u.state.PaneAgentKind(p.ID), core.AgentClaude)
}

const programTileSide unit.Dp = 18

func (u *UI) tabTileOf(tab core.Tab, titled core.Pane, now time.Time) uiview.TabTile {
	t := uiview.TabTile{Agent: u.tabAgentKind(titled)}
	if titled.AgentID == "" {
		t.Agent = core.ShellAgent(titled.Running.Argv)
		t.Tool = core.ShellTool(titled.Running.Argv)
		t.Endless = titled.Running.Endless()
		t.Busy = tab.ShellMark(now) == core.ShellMarkBusy
	}
	return t
}

func (u *UI) programTile(gtx layout.Context, label string, t uiview.TabTile, ground color.NRGBA, dot layout.Widget) layout.Dimensions {
	side := gtx.Dp(programTileSide)
	r := image.Rect(0, 0, side, side)
	tool, isTool := toolMarks[t.Tool]
	marked := func(kind, name string, m agentMark) {
		mark := func(gtx layout.Context) layout.Dimensions { return agentTile(gtx, m, side) }
		if label != "" {
			mark = kit.LabelledBox(kind+label+":"+name, mark)
		}
		mark(gtx)
	}
	switch {
	case t.Agent != "":
		marked("tab-agent-icon:", string(t.Agent), agentMarkOf(t.Agent, u.state.AgentTypeName(t.Agent)))
	case isTool:
		marked("tab-tool-icon:", t.Tool, tool)
	default:
		kit.FillRoundRectAt(gtx, r, color.NRGBA{R: 0x3b, G: 0x40, B: 0x48, A: 0xff}, gtx.Dp(5))
		s := float32(side) / 18
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(4.5*s, 5.5*s))
		p.LineTo(f32.Pt(7.5*s, 8.5*s))
		p.LineTo(f32.Pt(4.5*s, 11.5*s))
		p.MoveTo(f32.Pt(9*s, 12*s))
		p.LineTo(f32.Pt(12.5*s, 12*s))
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0xd8, G: 0xdd, B: 0xe5, A: 0xff}, clip.Stroke{Path: p.End(), Width: 1.4 * s}.Op())
	}
	switch {
	case t.Busy:
		dot = u.DotWidget(core.Working, false)
		if label != "" {
			dot = kit.LabelledBox("tab-busy:"+label, dot)
		}
	case t.Endless:
		return layout.Dimensions{Size: image.Pt(side, side)}
	}
	d := gtx.Dp(theme.Dot)
	at := image.Pt(side-d, side-d)
	kit.FillEllipse(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(d, d))}.Inset(-gtx.Dp(2)), ground)
	corner := op.Offset(at).Push(gtx.Ops)
	dot(gtx)
	corner.Pop()
	return layout.Dimensions{Size: image.Pt(side, side)}
}

func (v *tabsView) moreButton(u *UI, gtx layout.Context, h areaHome) layout.Dimensions {
	room := image.Pt(gtx.Dp(tabMoreWidth), gtx.Constraints.Max.Y)
	gap := gtx.Dp(theme.PadSmall)
	size := image.Pt(room.X-gap, gtx.Dp(tabMoreHeight))
	defer op.Offset(image.Pt(gap, (room.Y-size.Y)/2)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	m := &v.moreMenu
	m.Area.Activation = pointer.ButtonPrimary
	m.Area.AbsolutePosition = true
	m.Width = tabMaxWidth + 40
	m.Numbered = true
	n := len(v.hidden)
	button := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		return v.more.Layout(gtx, kit.Labelled("btn:tabs-more", func(gtx layout.Context) layout.Dimensions {
			open := m.Area.Active()
			held := !open && u.Held(&v.more, "btn:tabs-more")
			if open || held || v.more.Hovered() {
				bg := theme.SurfaceRaised
				switch {
				case open:
					bg = theme.Selected
				case held:
					bg = theme.Pressed
				}
				kit.FillRoundRect(gtx, size, bg, gtx.Dp(theme.Radius))
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.hiddenAgents {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx,
							kit.LabelledBox("tabs-more-dot:"+v.hiddenWorst.String(), u.DotWidget(v.hiddenWorst, false)))
					}),
					layout.Rigid(kit.LabelledBox("tabs-more-count:"+strconv.Itoa(n),
						u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, strconv.Itoa(n)).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Dropdown, theme.IconChevron, theme.TextDim)
					}),
				)
			})
		}))
	}
	trigger := func(gtx layout.Context) layout.Dimensions {
		if m.Area.Active() {
			return button(gtx)
		}
		title := "1 hidden tab"
		if n != 1 {
			title = strconv.Itoa(n) + " hidden tabs"
		}
		return u.TipWith(gtx, "btn:tabs-more", title, "", kit.TipBelowEnd, button)
	}
	m.LayoutLazy(&u.Menus, gtx, trigger, func() []menus.MenuItem {
		items := make([]menus.MenuItem, 0, len(v.hidden))
		wt := h.worktree()
		for _, tab := range h.strip.Tabs {
			if !slices.Contains(v.hidden, tab.ID) {
				continue
			}
			item := menus.MenuItem{Id: "hidden-tab:" + string(tab.ID), Label: u.shownTabTitle(wt, tab), Action: func() {
				v.shown = ""
				u.SelectTab(tab.ID)
			}}
			if f := u.tabFile(wt, tab); f != "" {
				item.Icon = f
			} else {
				item.Dot, item.Status, item.DotNone = true, u.state.TabStatus(tab.ID), windowview.TabKind(tab) != core.PaneAgent
			}
			items = append(items, item)
		}
		return menus.NumberRows(items)
	})
	return layout.Dimensions{Size: room}
}

func (u *UI) tabFile(wt core.Worktree, tab core.Tab) string {
	if tab.Kind() == core.PaneEditor {
		return tab.Active().Path
	}
	return u.diffTabFile(wt, tab)
}

func (u *UI) countTabClick(idx int, active bool) {
	if !active && idx < len(keymap.SelectTabActions) {
		u.CountByHand(keymap.SelectTabActions[idx])
	}
}

func (v *tabsView) plus(u *UI, gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := &v.newMenu
		m.Area.Activation = pointer.ButtonPrimary
		m.Area.AbsolutePosition = true
		m.First = true
		m.Numbered = true
		button := func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.newTab, "btn:new-tab", u.icons.Add, m.Area.Active() || u.popup.Kind == uiview.PopupNewTab, 28)
		}
		trigger := func(gtx layout.Context) layout.Dimensions {
			if m.Area.Active() {
				return button(gtx)
			}
			return u.ActionTip(gtx, "btn:new-tab", "", keymap.NewTab, kit.TipBelow, button)
		}
		defer func() {
			if open := m.Area.Active(); open != v.newMenuWas {
				v.newMenuWas = open
				if open {
					u.CountByHand(keymap.NewTab)
				}
			}
		}()
		return m.LayoutLazy(&u.Menus, gtx, trigger, func() []menus.MenuItem {
			items := u.newTabMenu()
			m.Width = 0
			if len(items) > 3 {
				m.Width = 420
			}
			return items
		})
	})
}

func (v *tabsView) strip(u *UI, gtx layout.Context, home areaHome) layout.Dimensions {
	avail, h := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	v.prevQuiet = false
	st := home.strip
	type placed struct {
		call op.CallOp
		x, w int
	}
	tabs := make([]placed, len(st.Tabs))
	total, activeIdx := 0, -1
	for i, tab := range st.Tabs {
		tgtx := gtx
		tgtx.Constraints = layout.Constraints{Max: image.Pt(min(avail, gtx.Dp(tabMaxWidth)), h)}
		m := op.Record(gtx.Ops)
		dims := v.tab(u, home, tab, i, tab.ID == st.ActiveTabID)(tgtx)
		tabs[i] = placed{call: m.Stop(), x: total, w: dims.Size.X}
		if tab.ID == st.ActiveTabID {
			activeIdx = i
		}
		total += dims.Size.X
	}
	if total > avail {
		avail = max(avail-gtx.Dp(tabMoreWidth), 0)
	}
	limit := max(0, total-avail)
	xs, ws := make([]int, len(tabs)), make([]int, len(tabs))
	for i, p := range tabs {
		xs[i], ws[i] = p.x, p.w
	}
	dragged := func() (from, dx int) {
		for i, tab := range st.Tabs {
			if tab.ID == v.drag.id {
				return i, int(v.drag.x-v.drag.pressX) + v.scrollX - v.drag.pressScroll
			}
		}
		return -1, 0
	}
	v.drag.update(u, gtx, v.scrollX,
		func(x int) (core.Tab, bool) {
			for i, p := range tabs {
				if x >= p.x && x < p.x+p.w {
					return st.Tabs[i], true
				}
			}
			return core.Tab{}, false
		},
		func() (int, int) {
			from, dx := dragged()
			if from < 0 {
				return -1, -1
			}
			_, target, _, _ := tabSlots(xs, ws, from, dx)
			return from, target
		})
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.hscroll, Kinds: pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -v.scrollX, Max: limit - v.scrollX},
			ScrollY: pointer.ScrollRange{Min: -v.scrollX, Max: limit - v.scrollX}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			d := e.Scroll.X
			if d == 0 {
				d = e.Scroll.Y
			}
			v.scrollX += int(d)
		}
	}
	if activeIdx >= 0 && (st.ActiveTabID != v.shown || activeIdx != v.shownIdx || v.inHead && avail != v.shownAvail) {
		v.shown, v.shownIdx, v.shownAvail = st.ActiveTabID, activeIdx, avail
		fade := gtx.Dp(tabFadeWidth)
		v.scrollX = revealScroll(v.scrollX, tabs[activeIdx].x-fade, tabs[activeIdx].x+tabs[activeIdx].w+fade, avail)
	}
	v.scrollX = v.drag.autoScroll(gtx, v.scrollX, limit, avail)
	v.scrollX = min(max(v.scrollX, 0), limit)
	v.noteHidden(u, st.Tabs, xs, ws, avail, limit > 0)
	from, held := -1, -1
	if v.drag.moving || v.drag.landing {
		var dx int
		from, dx = dragged()
		if from >= 0 {
			_, _, gapX, placed := tabSlots(xs, ws, from, dx)
			if v.drag.landing {
				placed[from] = gapX
			} else {
				held = from
			}
			for i := range tabs {
				tabs[i].x = placed[i]
			}
		}
	}
	if v.drag.landing {
		v.drag.reset()
	}
	ids := make([]core.ID, len(tabs))
	placedXs := make([]int, len(tabs))
	for i, tab := range st.Tabs {
		ids[i], placedXs[i] = tab.ID, tabs[i].x
	}
	v.slide.step(gtx, ids, xs, placedXs, held, held >= 0)
	for i := range tabs {
		tabs[i].x = placedXs[i]
	}
	size := image.Pt(min(total, avail), h)
	cutL, cutR := v.scrollX > 0, v.scrollX < limit
	track := tabTrack(gtx, size)
	stack := stripClip(gtx.Ops, size, track, cutL, cutR).Push(gtx.Ops)
	event.Op(gtx.Ops, &v.hscroll)
	event.Op(gtx.Ops, &v.drag.tag)
	semantic.LabelOp("tabs").Add(gtx.Ops)
	cut := clip.Rect{Max: size}
	if cutL {
		cut.Min.X = track.Min.X + gtx.Dp(tabFadeSolid)
	}
	if cutR {
		cut.Max.X = track.Max.X - gtx.Dp(tabFadeSolid)
	}
	tabsClip := cut.Push(gtx.Ops)
	off := op.Offset(image.Pt(-v.scrollX, 0)).Push(gtx.Ops)
	order := make([]int, 0, len(tabs))
	for i := range tabs {
		if i != from {
			order = append(order, i)
		}
	}
	if from >= 0 {
		order = append(order, from)
	}
	for _, i := range order {
		t := op.Offset(image.Pt(tabs[i].x, 0)).Push(gtx.Ops)
		tabs[i].call.Add(gtx.Ops)
		t.Pop()
	}
	off.Pop()
	tabsClip.Pop()
	stripFades(gtx, track, v.trackFill(), cutL, cutR)
	stack.Pop()
	return layout.Dimensions{Size: size}
}

func stripClip(ops *op.Ops, size image.Point, track image.Rectangle, cutL, cutR bool) clip.Op {
	if !cutL && !cutR {
		return clip.Rect{Max: size}.Op()
	}
	r := float32(track.Dy()) / 2
	top, bottom, h := float32(track.Min.Y), float32(track.Max.Y), float32(size.Y)
	left, right := float32(0), float32(size.X)
	var p clip.Path
	p.Begin(ops)
	if cutL {
		left = float32(track.Min.X) + r
	}
	p.MoveTo(f32.Pt(left, 0))
	if cutR {
		right = float32(track.Max.X) - r
		p.LineTo(f32.Pt(right, 0))
		p.LineTo(f32.Pt(right, top))
		p.ArcTo(f32.Pt(right, top+r), f32.Pt(right, top+r), math.Pi)
	} else {
		p.LineTo(f32.Pt(right, 0))
	}
	p.LineTo(f32.Pt(right, h))
	p.LineTo(f32.Pt(left, h))
	if cutL {
		p.LineTo(f32.Pt(left, bottom))
		p.ArcTo(f32.Pt(left, top+r), f32.Pt(left, top+r), math.Pi)
	}
	p.Close()
	return clip.Outline{Path: p.End()}.Op()
}

func stripFades(gtx layout.Context, track image.Rectangle, fill color.NRGBA, cutL, cutR bool) {
	w, solid := gtx.Dp(tabFadeWidth), gtx.Dp(tabFadeSolid)
	clear := fill
	clear.A = 0
	fade := func(r image.Rectangle, from, to float32) {
		defer clip.Rect(r).Push(gtx.Ops).Pop()
		paint.LinearGradientOp{Stop1: f32.Pt(from, 0), Color1: fill, Stop2: f32.Pt(to, 0), Color2: clear}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
	if cutL {
		x := track.Min.X + solid
		kit.FillRectAt(gtx, image.Rect(0, track.Min.Y, x, track.Max.Y), fill)
		fade(image.Rect(x, track.Min.Y, track.Min.X+w, track.Max.Y), float32(x), float32(track.Min.X+w))
	}
	if cutR {
		x := track.Max.X - solid
		kit.FillRectAt(gtx, image.Rect(x, track.Min.Y, track.Max.X+gtx.Dp(1), track.Max.Y), fill)
		fade(image.Rect(track.Max.X-w, track.Min.Y, x, track.Max.Y), float32(x), float32(track.Max.X-w))
	}
}

func (v *tabsView) noteHidden(u *UI, tabs []core.Tab, xs, ws []int, avail int, overflow bool) {
	v.hidden, v.hiddenWorst, v.hiddenAgents = v.hidden[:0], core.Idle, false
	if !overflow {
		return
	}
	for i, tab := range tabs {
		if xs[i] >= v.scrollX && xs[i]+ws[i] <= v.scrollX+avail {
			continue
		}
		v.hidden = append(v.hidden, tab.ID)
		if len(tab.Panes) > 0 && windowview.TabKind(tab) == core.PaneAgent {
			v.hiddenAgents = true
			v.hiddenWorst = core.Worst(v.hiddenWorst, u.state.TabStatus(tab.ID))
		}
	}
}

func revealScroll(scroll, x0, x1, avail int) int {
	if x1-scroll > avail {
		scroll = x1 - avail
	}
	if x0 < scroll {
		scroll = x0
	}
	return scroll
}

func (u *UI) tabSandboxMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	if len(tab.Panes) == 0 {
		return layout.Dimensions{}
	}
	p := tab.Active()
	sp, _, _, ok := u.state.Pane(p.ID)
	if !ok || !sandbox.PickedByPane(sp, p) {
		return layout.Dimensions{}
	}
	t, id := *p.SandboxPick, string(tab.ID)
	tip := uiview.TabSandboxTip(t, sp.Sandbox.Type, sp.Name)
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, "tooltip:tab-sandbox:"+id, tip, kit.LabelledBox("tab-sandbox:"+id,
			uiview.SbIcon(u.sbIcons.Types[t], uiview.SbAmber(), 12)))
	})
}

func (u *UI) tabRemEnvMark(gtx layout.Context, wt core.Worktree, tab core.Tab) layout.Dimensions {
	if wt.RemEnv == "" || len(tab.Panes) == 0 {
		return layout.Dimensions{}
	}
	h, ok := u.state.RemEnv(wt.RemEnv)
	if !ok {
		return layout.Dimensions{}
	}
	var words string
	switch p := tab.Panes[0]; p.Kind {
	case core.PaneShell:
		words = core.RemEnvShellWords(h, p.InSandbox)
	case core.PaneAgent:
		words = core.RemEnvAgentWords(h)
	default:
		return layout.Dimensions{}
	}
	ink, label := kit.Colour(theme.TextDim), "tab-on-remenv:"+string(tab.ID)
	f, notReached := u.state.PaneNotReached(tab.Panes[0])
	notReached = notReached && f.Shown()
	switch busy := u.RemEnvOverloaded(h); {
	case notReached:
		ink, label = theme.Danger, label+":not-reached"
	case busy != "":
		words, ink, label = words+"\n"+busy, theme.Caution, label+":busy"
	}
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, "tooltip:tab-on-remenv:"+string(tab.ID), words, kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
			if notReached {
				return kit.StruckIconColour(gtx, u.icons.Server, theme.IconInline, ink)
			}
			return kit.SmallIconColour(gtx, u.icons.Server, theme.IconInline, ink)
		}))
	})
}

func (v *tabsView) tab(u *UI, h areaHome, tab core.Tab, idx int, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		st := u.Row(tab.ID)
		st.Menu.AboutShape = tabShape
		return st.Menu.LayoutLazy(&u.Menus, gtx, v.tabBody(u, st, h, tab, idx, active), func() []menus.MenuItem {
			if h.wt == nil {
				return u.terminalTabMenu(tab, idx)
			}
			return u.tabMenu(h.worktree(), tab, idx)
		})
	}
}

func (v *tabsView) tabBody(u *UI, st *windowview.RowState, h areaHome, tab core.Tab, idx int, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		closed, closeNow := false, false
		for {
			c, ok := st.Extra.Update(gtx)
			if !ok {
				break
			}
			closed = true
			if c.Modifiers.Contain(key.ModAlt) {
				closeNow = true
			}
		}
		clicked := st.Click.Clicked(gtx)
		_, pressed := u.PressedNow(gtx, &st.Click)
		switch {
		case closed && closeNow:
			u.CountByHand(keymap.CloseTabNow)
			u.CloseTabNow(tab)
		case closed:
			u.CountByHand(keymap.CloseTab)
			u.CloseTab(tab)
		case pressed && !st.Extra.Hovered() && !u.rename.active(uiview.RenameTab, tab.ID):
			u.countTabClick(idx, active)
			u.SelectTab(tab.ID)
		case clicked && !uiview.EndedPress(gtx, &st.Click):
			u.countTabClick(idx, active)
			u.SelectTab(tab.ID)
		case middleClicked(gtx, st):
			u.CountByHand(keymap.CloseTab)
			u.CloseTab(tab)
		}
		cut := false
		dims := u.HoverArea(gtx, &st.Tip, func(gtx layout.Context) layout.Dimensions {
			return v.tabBox(u, gtx, st, h, tab, active, &cut)
		})
		if u.KeysHeld && idx < len(keymap.SelectTabActions) && u.tabsHaveKeys(h.area) {
			u.HeldKey(gtx, "tab:"+string(tab.ID), keymap.SelectTabActions[idx], image.Pt(dims.Size.X-gtx.Dp(tabCrossRoom), dims.Size.Y), kit.KeyOnFoot)
		}
		split := len(tab.Panes) > 1
		stayed := u.tabStayedLines(tab)
		if (cut || split || len(stayed) > 0) && st.Tip.Showing(gtx.Now) && u.Modal() == "" && !st.Menu.Area.Active() && !v.drag.moving {
			u.TooltipBox(gtx, "tooltip:tab:"+string(tab.ID), dims.Size, kit.TipBelow, 420, func(gtx layout.Context) layout.Dimensions {
				title := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, u.shownTabTitle(h.worktree(), tab))
				title.MaxLines = 0
				l := layout.Widget(title.Layout)
				if len(stayed) > 0 {
					l = func(gtx layout.Context) layout.Dimensions {
						rows := []layout.FlexChild{layout.Rigid(title.Layout)}
						for _, s := range stayed {
							w := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s)
							w.MaxLines = 0
							rows = append(rows, layout.Rigid(w.Layout))
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					}
				}
				chord := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if idx >= len(keymap.SelectTabActions) {
						return layout.Dimensions{}
					}
					h := u.Hint(keymap.SelectTabActions[idx])
					if h == "" {
						return layout.Dimensions{}
					}
					return kit.LabelledBox("tab-chord:"+string(tab.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, h).Layout)(gtx)
				})
				if !split {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(l), chord)
				}
				panes := strconv.Itoa(len(tab.Panes)) + " panes"
				note := ""
				if tab.Zoomed {
					note = "one zoomed over the others"
					if h := u.Hint(keymap.ZoomPane); h != "" {
						note += " · " + h + " shows them all"
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(l),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, panes).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if note == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout)
							}),
						)
					}),
					chord,
				)
			})
		}
		return dims
	}
}

func (u *UI) tabPanesMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	n := len(tab.Panes)
	if n < 2 {
		return layout.Dimensions{}
	}
	id := "tab-panes:" + string(tab.ID) + ":" + strconv.Itoa(n)
	if tab.Zoomed {
		id += ":zoomed"
	}
	return layout.Inset{Left: theme.Pad}.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Dp(12), gtx.Dp(10)
				ink := theme.TextDim
				if tab.Zoomed {
					ink = theme.Accent
				}
				u.Strokes.Rrect(gtx, image.Rect(0, 0, w, h), gtx.Dp(1), 1, ink)
				if tab.Zoomed {
					in := gtx.Dp(3)
					kit.FillRectAt(gtx, image.Rect(in, in, w-in, h-in), ink)
				} else {
					kit.FillRectAt(gtx, image.Rect(w/2, 1, w/2+1, h-1), ink)
					kit.FillRectAt(gtx, image.Rect(w/2, h/2, w-1, h/2+1), ink)
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strconv.Itoa(n)).Layout),
		)
	}))
}

func (v *tabsView) tabBox(u *UI, gtx layout.Context, st *windowview.RowState, home areaHome, tab core.Tab, active bool, cut *bool) layout.Dimensions {
	focused := gtx.Source.Focused(&st.Click)
	dims := u.RingedRow(gtx, &st.Click, focused, func(gtx layout.Context) layout.Dimensions {
		return v.tabFace(u, gtx, st, home, tab, active, cut)
	})
	if focused {
		segH := tabFaceHeight(gtx, dims.Size.Y)
		side := gtx.Dp(3)
		top := tabFaceTop(dims.Size.Y, segH)
		u.RingInside(gtx, &st.Click, image.Rect(side, top, dims.Size.X-side, top+segH), tabRadius(segH))
	}
	return dims
}

func (v *tabsView) tabFace(u *UI, gtx layout.Context, st *windowview.RowState, home areaHome, tab core.Tab, active bool, cut *bool) layout.Dimensions {
	wt := home.worktree()
	status := u.state.TabStatus(tab.ID)
	titled, _ := tab.TitlePane()
	hasAgent := titled.AgentID != ""
	showClose := active || st.Click.Hovered() || st.Extra.Hovered() || gtx.Source.Focused(&st.Extra)
	preview := (tab.Kind() == core.PaneEditor || tab.Kind() == core.PaneLogs) && !tab.Active().Pinned
	dirty := u.EditorTabDirty(tab)
	return st.Click.Layout(gtx, kit.Labelled("tab:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(theme.HeadHeight)
		if v.inHead {
			h = gtx.Dp(theme.TabHeight)
		}
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		m := op.Record(gtx.Ops)
		labelFont, labelColour := tabTitleFace(active, preview)
		if active {
			labelColour = kit.TabTitleInk(u.hasKeyboard(home.area))
		}
		dims := layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			padL := unit.Dp(10)
			padR := gtx.Metric.PxToDp(tabCloseEndRoom(gtx, h))
			return layout.Inset{Left: padL, Right: padR}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.inHead {
							return layout.Dimensions{}
						}
						return u.tabRemEnvMark(gtx, wt, tab)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabStayedMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if u.remEnvSettingUp(tab) {
							return kit.LabelledBox("tab-busy:"+string(tab.ID), u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall))(gtx)
						}
						if g, ok := u.tabGlyphFor(wt, tab); ok {
							return glyphWidget("tab-icon:"+string(tab.ID), g, gtx.Dp(theme.IconInline))(gtx)
						}
						faint := !hasAgent || u.state.RowFaint(u.state.AgentPtr(titled.ID))
						ground := v.trackFill()
						if active {
							ground = kit.RaisedFill()
							if u.hasKeyboard(home.area) {
								ground = kit.KeyTabFill()
							}
						}
						dot := kit.LabelledBox("tab-dot:"+string(tab.ID), u.PulsedDotWidget(status, faint, u.tabPulse(tab.ID, status)))
						return u.programTile(gtx, string(tab.ID), u.tabTileOf(tab, titled, gtx.Now), ground, dot)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						f := u.diffTabFile(wt, tab)
						if f == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.FileIcon("tab:"+string(tab.ID), f, theme.IconInline))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if len(tab.Panes) > 0 && tab.Active().Unseen {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.UnseenDot("tab-unseen:"+string(tab.ID)))
						}
						if u.diffTabFile(wt, tab) == "" || !u.diff.HasUnseen() {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.UnseenDot("tab-unseen:"+string(tab.ID)))
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						if u.rename.active(uiview.RenameTab, tab.ID) {
							return u.rename.editor(u, gtx, "rename:"+string(tab.ID))
						}
						words := u.Label(labelFont, theme.TextSize, labelColour, u.shownTabTitle(wt, tab))
						return kit.OnXMiddleOf(gtx, words, gtx.Constraints.Max.Y, func(gtx layout.Context) layout.Dimensions {
							dims, short := labelCut(gtx, words)
							*cut = short
							return dims
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabShellMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.TabAgentMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabPanesMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.TabStartNote(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabSilentEngineNote(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.TabMayBeDoneNote(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabRollingMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabSandboxMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if v.inHead {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.tabRemEnvMark(gtx, wt, tab) })
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						dims := u.Ringed(gtx, &st.Extra, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
							return v.tabCloseFace(u, gtx, st, tab, dirty, showClose)
						})
						if u.KeysHeld && active && u.tabsHaveKeys(home.area) {
							u.HeldKey(gtx, "tab-close:"+string(tab.ID), keymap.CloseTab, dims.Size, kit.KeyOnCorner)
						}
						return dims
					}),
				)
			})
		})
		content := m.Stop()
		dims.Size.Y = h
		quiet := !active && !st.Click.Hovered()
		if quiet && v.prevQuiet {
			lh := gtx.Dp(12)
			kit.FillRectAt(gtx, image.Rect(0, (h-lh)/2, max(gtx.Dp(1)/2, 1), (h+lh)/2), theme.Mix(v.trackFill(), theme.Text, 0.16))
		}
		v.prevQuiet = quiet
		switch {
		case active:
			fill := kit.RaisedFill()
			if u.hasKeyboard(home.area) {
				fill = kit.KeyTabFill()
			}
			tabFlat(gtx, dims.Size.X, h, fill)
		case st.Click.Hovered():
			tabSegment(gtx, dims.Size.X, h, theme.Mix(v.trackFill(), theme.Text, 0.05))
		}
		st.MiddleSize = dims.Size
		defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.Middle)
		content.Add(gtx.Ops)
		return dims
	}))
}

func tabTitleFace(active, preview bool) (font.Font, color.NRGBA) {
	face, ink := theme.FontUIMedium, theme.TextDim
	if active {
		ink = theme.Text
	}
	if preview {
		face.Style = font.Italic
	}
	return face, ink
}

func labelCut(gtx layout.Context, l material.LabelStyle) (layout.Dimensions, bool) {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: l.Color}.Add(gtx.Ops)
	colour := m.Stop()
	tl := widget.Label{Alignment: l.Alignment, MaxLines: l.MaxLines, Truncator: l.Truncator, WrapPolicy: l.WrapPolicy, LineHeight: l.LineHeight, LineHeightScale: l.LineHeightScale}
	dims, info := tl.LayoutDetailed(gtx, l.Shaper, l.Font, l.TextSize, l.Text, colour)
	return dims, info.Truncated > 0
}

func middleClicked(gtx layout.Context, st *windowview.RowState) bool {
	clicked := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &st.Middle, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			st.MiddleDown = e.Buttons.Contain(pointer.ButtonTertiary)
		case pointer.Release:
			if st.MiddleDown && !e.Buttons.Contain(pointer.ButtonTertiary) {
				st.MiddleDown = false
				clicked = e.Position.X >= 0 && e.Position.Y >= 0 && e.Position.X < float32(st.MiddleSize.X) && e.Position.Y < float32(st.MiddleSize.Y)
			}
		case pointer.Cancel:
			st.MiddleDown = false
		}
	}
	return clicked
}

type paneView struct {
	focus       widget.Clickable
	newAgent    widget.Clickable
	newShell    widget.Clickable
	newWorktree widget.Clickable
	emptyOf     core.ID
	emptyAt     time.Time
	dividers    map[string]*paneDivider
	rects       map[core.ID]image.Rectangle
	rectsTab    core.ID
	area        image.Point
	marked      core.ID
	markedFaint bool
	asked       core.ID
	press       int
}

func (v *paneView) pressTakesKeys(u *UI, gtx layout.Context, area uiview.FocusArea) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.press, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press && !u.OverviewInside() {
			u.focusArea = area
		}
	}
	event.Op(gtx.Ops, &v.press)
}

func (v *paneView) layout(u *UI, a *tabArea) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		kit.Fill(gtx, theme.Bg)
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		h, hasHome := a.home(u)
		area := uiview.AreaPane
		if hasHome {
			area = h.area
		}
		v.pressTakesKeys(u, gtx, area)
		v.marked, v.markedFaint = "", false
		var tab core.Tab
		ok := false
		if hasHome {
			tab, ok = h.activeTab()
		}
		if !ok || len(tab.Panes) == 0 {
			if a.window {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			if u.feedbackBare() {
				return u.layoutFeedback(gtx)
			}
			return v.layoutEmpty(u, gtx)
		}
		pane := tab.Active()
		if pane.Kind == core.PaneDiff || pane.Kind == core.PanePR || pane.Kind == core.PaneUsage || pane.Kind == core.PaneWhatsNew || pane.Kind == core.PanePerf || pane.Kind == core.PaneCommit {
			a.autoFocusReading(u, gtx, h, tab)
		}
		if pane.Kind == core.PaneEditor {
			a.autoFocusEditor(u, gtx, h, tab, pane)
			return u.Code.Layout(&u.CodeView, gtx, h.worktree(), pane)
		}
		if pane.Kind == core.PaneDiff {
			wt := h.worktree()
			return u.diff.Layout(&u.CodeView, gtx, wt, u.DiffTabSrc(wt))
		}
		if pane.Kind == core.PanePR {
			return u.PrTab.Layout(&u.ShipView, gtx, h.worktree(), pane.PR)
		}
		if pane.Kind == core.PaneGitHub {
			return u.ShipView.GitHub.Layout(&u.ShipView, gtx, h.worktree(), pane)
		}
		if pane.Kind == core.PaneRemEnv {
			return u.layoutRemEnvTab(gtx, pane)
		}
		if pane.Kind == core.PaneCommit {
			return u.layoutCommitTab(gtx, h.worktree(), pane)
		}
		if pane.Kind == core.PaneSandboxes {
			return u.SandboxesPage(gtx, pane)
		}
		if pane.Kind == core.PanePerf {
			u.perfTab.InTab = true
			return u.LayoutPerf(kit.OnPane(gtx), &u.perfTab)
		}
		if pane.Kind == core.PaneUsage {
			return u.layoutUsageTab(gtx)
		}
		if pane.Kind == core.PaneWhatsNew {
			return u.layoutWhatsNewTab(gtx)
		}
		if pane.Kind == core.PaneFeedback {
			if (a.noteShownTab(tab.ID) || a.refocus) && u.Modal() == "" && u.focusArea == h.area {
				a.refocus, u.fb.focus = false, true
			}
			return u.layoutFeedback(gtx)
		}
		if pane.Kind == core.PanePushed {
			return u.LayoutPushed(gtx, h.worktree(), tab, pane.Pushed)
		}
		if pane.Kind == core.PaneShip {
			if v, _, _, ok := u.ShipTabView(); ok && v != core.ShipViewTerminal {
				a.autoFocusReading(u, gtx, h, tab)
			} else {
				a.noteShownTab(tab.ID)
			}
			dims := u.LayoutShipTab(gtx, h.worktree(), tab)
			u.shipCardDrawn(a, dims.Size)
			return dims
		}
		a.autoFocus(u, gtx, h, tab, pane)
		return v.layoutPanes(u, a, h, gtx, tab)
	}
}

func (v *paneView) layoutEmpty(u *UI, gtx layout.Context) layout.Dimensions {
	if dims, ok := u.layoutCreateList(gtx); ok {
		return dims
	}
	wt, hasWorktree := u.state.ActiveWorktree()
	if !hasWorktree && u.startShows() {
		return u.layoutStartScreen(gtx)
	}
	if hasWorktree && v.newAgent.Clicked(gtx) {
		u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent})
	}
	if hasWorktree && v.newShell.Clicked(gtx) {
		u.newShellTab(wt, u.activeTabIn(wt))
	}
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	if hasWorktree && v.emptyOf != wt.ID {
		v.emptyOf, v.emptyAt = wt.ID, gtx.Now
	}
	for sp.FirstSheet != "" && gtx.Now.Sub(v.emptyAt) < startReturnGuard {
		if _, ok := gtx.Event(key.Filter{Focus: &v.newWorktree, Name: key.NameReturn}); !ok {
			break
		}
	}
	if hasWorktree && v.newWorktree.Clicked(gtx) {
		if sp.NoGit {
			u.openNewWorktree(sp.ID)
		} else {
			u.newWorktreeKey(sp, true)
		}
	}
	if hasWorktree && u.focusArea == uiview.AreaPane && u.Modal() == "" {
		u.KeyboardComes(gtx, "empty", string(wt.ID), &v.newWorktree)
		u.TabFollows(&v.newShell, bubbleRegion)
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "No agent session open").Layout),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !hasWorktree {
					return u.Dim("Open a worktree in the sidebar.").Layout(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if sp.NoGit {
							return u.Button(gtx, &v.newWorktree, "btn:new-task-empty", core.NewTaskLabel, true)
						}
						kind := kit.ButtonPrimary
						return u.ButtonWith(gtx, &v.newWorktree, "btn:new-worktree-empty", kind, kit.ButtonRegular,
							chordContent(u, emptyNewWorktree, u.Hint(keymap.NewWorktree), kind))
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.newAgent, "btn:new-agent-tab-empty", u.NewAgentTabLabel(sp), false)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.newShell, "btn:new-shell-tab-empty", "New Shell Tab", false)
					}),
				)
			}),
		)
	})
}

const emptyNewWorktree = "New Worktree…"

func (a *tabArea) autoFocus(u *UI, gtx layout.Context, h areaHome, tab core.Tab, pane core.Pane) {
	if u.Modal() != "" {
		return
	}
	paneChanged := a.shownPane != pane.ID
	a.shownPane = pane.ID
	if !a.noteShownTab(tab.ID) && !paneChanged && !a.refocus {
		return
	}
	a.refocus = false
	if u.focusArea != h.area {
		return
	}
	st := u.Term.State(pane.ID)
	if st.Find.Open {
		st.Find.FocusQuery = true
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &st.Tag})
}

func (a *tabArea) autoFocusEditor(u *UI, gtx layout.Context, h areaHome, tab core.Tab, pane core.Pane) {
	if u.Modal() != "" {
		return
	}
	if !a.noteShownTab(tab.ID) && !a.refocus {
		return
	}
	a.refocus = false
	if u.focusArea != h.area {
		return
	}
	st := u.Code.State(pane.ID).Shown()
	if h.wt != nil && !u.keep.takeLeaveReveal() {
		u.RevealFile(h.wt.ID, pane.Path)
	}
	if st.Find.Open {
		st.Find.FocusQuery = true
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &st.Tag})
}

func (a *tabArea) autoFocusReading(u *UI, gtx layout.Context, h areaHome, tab core.Tab) {
	if !a.noteShownTab(tab.ID) && !a.refocus {
		return
	}
	if u.Modal() != "" {
		return
	}
	a.refocus = false
	if u.focusArea != h.area {
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	if v, ok := u.diffHere(); ok && h.area == uiview.AreaPane {
		v.Arrive()
	}
}

func (a *tabArea) noteShownTab(id core.ID) bool {
	if a.focusedTab == id {
		return false
	}
	if a.focusedTab != "" {
		a.previousTab = a.focusedTab
	}
	a.focusedTab = id
	return true
}

func (u *UI) newShellTab(wt core.Worktree, from core.Tab) {
	u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: tabDir(wt, from)})
}

func (u *UI) ShellHereItem(wt core.Worktree, dir string) menus.MenuItem {
	return menus.MenuItem{Id: "dir-new-shell-tab", Label: "New Shell Tab Here", Action: func() {
		u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: filepath.Join(wt.Path, dir)})
		u.focusArea = uiview.AreaPane
	}}
}

func fileManagerName() string {
	if oswords.FileManager() == "Finder" {
		return "Finder"
	}
	return "File Manager"
}

func (u *UI) FinderItem(wt core.Worktree, dir string) menus.MenuItem {
	it := menus.MenuItem{Id: "dir-open-finder", Label: "Open in " + fileManagerName(), Action: func() {
		u.sink.Push(core.OpenLink{Target: filepath.Join(wt.Path, dir), Kind: core.LinkURL})
	}}
	if why := u.state.OnRemEnvWhy(wt.Path); why != "" {
		it.Disabled, it.Line, it.Action = true, why, nil
	}
	return it
}

func (u *UI) activeTabIn(wt core.Worktree) core.Tab {
	if wt.ID != u.state.ActiveWorktreeID {
		return core.Tab{}
	}
	for _, t := range wt.Tabs {
		if t.ID == wt.ActiveTabID {
			return t
		}
	}
	return core.Tab{}
}

func tabDir(wt core.Worktree, tab core.Tab) string {
	if len(tab.Panes) == 0 {
		return ""
	}
	p := tab.Active()
	switch {
	case p.Kind == core.PaneShell:
		return p.Cwd
	case p.AgentID != "" && p.AgentDir != "" && p.AgentDir != ".":
		return filepath.Join(wt.Path, p.AgentDir)
	}
	return ""
}

func fileDir(tab core.Tab) string {
	if len(tab.Panes) == 0 {
		return ""
	}
	p := tab.Active()
	if p.Kind != core.PaneEditor || p.Scratch || p.Path == "" {
		return ""
	}
	if dir := filepath.Dir(p.Path); dir != "." {
		return dir
	}
	return ""
}

func (u *UI) SelectTab(id core.ID) {
	if h, _, ok := u.state.TabHomeOf(id); ok && h.IsWindow() {
		u.goToTerminalTab(id)
		return
	}
	u.focusArea = uiview.AreaPane
	u.sink.Push(core.SelectTab{ID: id})
}

func tabCloseEndRoom(gtx layout.Context, h int) int {
	segH := tabFaceHeight(gtx, h)
	return gtx.Dp(3) + tabRadius(segH) - gtx.Dp(tabCloseBox)/2
}

const tabCloseBox unit.Dp = 16

func (v *tabsView) tabCloseFace(u *UI, gtx layout.Context, st *windowview.RowState, tab core.Tab, dirty, showClose bool) layout.Dimensions {
	return st.Extra.Layout(gtx, kit.Labelled("tab-close:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(tabCloseBox)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		if dirty && !st.Extra.Hovered() {
			return layout.Center.Layout(gtx, kit.LabelledBox("tab-dirty:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
				d := gtx.Dp(7)
				kit.FillRoundRectAt(gtx, image.Rect(0, 0, d, d), theme.StatusColor(core.Working), d/2)
				return layout.Dimensions{Size: image.Pt(d, d)}
			}))
		}
		if !showClose {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
		colour := theme.TextDim
		if st.Extra.Hovered() {
			colour = theme.Text
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.icons.Close, theme.IconChevron, colour)
		})
	}))
}

func init() {
	asksheet.HeadIcon = func(gtx layout.Context, a *asksheet.Ask, side int) bool {
		who := strings.ToLower(a.Title)
		if a.Concierge || !a.Own && strings.HasPrefix(who, "the concierge ") {
			kit.FillRoundRectAt(gtx, image.Rect(0, 0, side, side), color.NRGBA{R: 0x14, G: 0x16, B: 0x1a, A: 0xff}, side*24/100)
			in := side * 20 / 100
			t := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
			kit.ConciergeMark(gtx, side-2*in, color.NRGBA{R: 0xf2, G: 0xf4, B: 0xf7, A: 0xff})
			t.Pop()
			return true
		}
		if tool, ok := toolMarks[a.Who]; ok {
			agentTile(gtx, tool, side)
			return true
		}
		if kind := core.AgentKind(a.Who); a.Who != "" && kind.BuiltIn() {
			agentTile(gtx, agentMarkOf(kind, ""), side)
			return true
		}
		if kind, ok := askerKind(a.Title); ok && !a.Own {
			agentTile(gtx, agentMarkOf(kind, ""), side)
			return true
		}
		return drawBentoIcon(gtx, side)
	}
}
