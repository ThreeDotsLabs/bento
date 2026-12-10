package windowview

import (
	"image"
	"strconv"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type termScroll struct {
	bar                 widget.Scrollbar
	Lines, Offset, rows int
	frac                float32
	bottom              widget.Clickable
	id, text            string
	textOffset          int
	textHint            string
	track, chip, find   image.Rectangle
}

func (s *termScroll) holds(p f32.Point) bool {
	pt := image.Pt(int(p.X), int(p.Y))
	return pt.In(s.track) || pt.In(s.chip) || pt.In(s.find)
}

func (s *termScroll) Viewport() (start, end float32) {
	total := s.Lines + s.rows
	if s.Lines <= 0 || s.rows <= 0 {
		return 0, 1
	}
	top := float32(s.Lines-s.Offset) + s.frac
	return top / float32(total), (top + float32(s.rows)) / float32(total)
}

func scrollTrack(size image.Point, inset int) image.Rectangle {
	return image.Rect(size.X-inset, 0, size.X, size.Y)
}

func (v *TermPane) scrollInput(gtx layout.Context, st *TermTag, t uiview.Terminal, size image.Point, inset int) {
	s := &st.Scroll
	if s.bottom.Clicked(gtx) {
		v.scrollAction(st, t, keymap.TerminalToBottom)
	}
	start, end := s.Viewport()
	if !(start > 0 || end < 1) {
		return
	}
	if d := uiview.ScrollbarDelta(gtx, &s.bar, layout.Vertical, scrollTrack(size, inset), start, end); d != 0 {
		v.scrollBy(st, t, d*float32((s.Lines+s.rows)*v.CellH))
	}
}

func (v *TermPane) scrollBy(st *TermTag, t uiview.Terminal, dy float32) {
	s := &st.Scroll
	if v.CellH <= 0 || dy == 0 {
		return
	}
	h := float64(v.CellH)
	top := float64(s.Lines-s.Offset)*h + float64(st.sub)
	next := min(max(top+float64(dy), 0), float64(s.Lines)*h)
	if next == top {
		return
	}
	line := int(next / h)
	st.sub = float32(next - float64(line)*h)
	if offset := s.Lines - line; offset != s.Offset {
		t.Scroll(s.Offset - offset)
		s.Offset = offset
	}
	st.hoverLooked = false
}

func (st *TermTag) SubPx() int { return int(st.sub + 0.5) }

func (v *TermPane) scrollAction(st *TermTag, t uiview.Terminal, a keymap.Action) {
	st.sub = 0
	switch a {
	case keymap.TerminalPageUp:
		t.Scroll(-max(st.rows, 1))
	case keymap.TerminalPageDown:
		t.Scroll(max(st.rows, 1))
	case keymap.TerminalToTop:
		t.ScrollToRow(0)
	case keymap.TerminalToBottom:
		t.ScrollToBottom()
	}
	st.hoverLooked = false
}

func (v *TermPane) ScrollActive(u *WindowView, a keymap.Action) {
	tab, ok := u.State().ActiveTab()
	if !ok {
		return
	}
	pane := tab.Active()
	if t := u.Shells()(pane.ID); t != nil {
		v.scrollAction(v.State(pane.ID), t, a)
	}
}

func (v *TermPane) RunActive(u *WindowView, gtx layout.Context, a keymap.Action) bool {
	tab, ok := u.State().ActiveTab()
	if !ok {
		return false
	}
	pane := tab.Active()
	t := u.Shells()(pane.ID)
	if t == nil {
		return false
	}
	v.runAction(u, gtx, v.State(pane.ID), t, a)
	return true
}

func (v *TermPane) scrollMenu(u *WindowView, st *TermTag, t uiview.Terminal) menus.MenuItem {
	item := func(id, label string, a keymap.Action) menus.MenuItem {
		return menus.MenuItem{Id: id, Label: label, Hint: u.Hint(a), Of: a, Action: func() { v.scrollAction(st, t, a) }}
	}
	return menus.MenuItem{Id: "term-scroll", Label: "Scroll", Disabled: st.Scroll.Lines == 0, Sub: []menus.MenuItem{
		item("term-scroll-page-up", "Page Up", keymap.TerminalPageUp),
		item("term-scroll-page-down", "Page Down", keymap.TerminalPageDown),
		item("term-scroll-top", "To Top", keymap.TerminalToTop),
		item("term-scroll-bottom", "To Bottom", keymap.TerminalToBottom),
	}}
}

func (v *TermPane) drawScroll(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, snap term.Snapshot, size image.Point, inset int) {
	s := &st.Scroll
	s.Lines, s.Offset, s.rows = snap.ScrollbackLines, snap.ScrollOffset, snap.Rows
	s.frac = st.sub / float32(max(v.CellH, 1))
	s.track, s.chip = image.Rectangle{}, image.Rectangle{}
	if start, end := s.Viewport(); start > 0 || end < 1 {
		s.track = scrollTrack(size, inset)
		uiview.LayoutScrollbar(gtx, &s.bar, layout.Vertical, s.track, start, end)
	}
	if s.Offset > 0 {
		s.chip = v.bottomChip(u, gtx, s, pane, size, inset)
	}
}

func (v *TermPane) bottomChip(u *WindowView, gtx layout.Context, s *termScroll, pane core.Pane, size image.Point, inset int) image.Rectangle {
	if s.id == "" {
		s.id = "term-bottom:" + string(pane.ID)
	}
	if hint := u.Hint(keymap.TerminalToBottom); s.text == "" || s.textOffset != s.Offset || s.textHint != hint {
		s.textOffset, s.textHint = s.Offset, hint
		s.text = spacedThousands(s.Offset) + " lines"
		if s.Offset == 1 {
			s.text = "1 line"
		}
		if hint != "" {
			s.text += " · " + hint
		}
	}
	height := gtx.Dp(24)
	pad := gtx.Dp(theme.Pad)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-inset-2*pad, 0), size.Y)}
	macro := op.Record(gtx.Ops)
	dims := s.bottom.Layout(gtx, kit.Labelled(s.id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				kit.FillRoundRect(gtx, size, theme.Popup, kit.ControlCorner(gtx, size.Y))
				kit.ChipFace(gtx, size, false, s.bottom.Hovered(), u.Held(&s.bottom, s.id))
				return layout.Dimensions{Size: size}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = height
				return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, "↓ Bottom").Layout),
							kit.Hspace(6),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s.text).Layout),
						)
					})
				})
			},
		)
	}))
	call := macro.Stop()
	at := image.Pt(size.X-inset-pad-dims.Size.X, size.Y-pad-dims.Size.Y)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return image.Rectangle{Min: at, Max: at.Add(dims.Size)}
}

func spacedThousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}
