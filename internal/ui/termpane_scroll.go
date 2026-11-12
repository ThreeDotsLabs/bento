package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type termScroll struct {
	bar                 widget.Scrollbar
	lines, offset, rows int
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

func (s *termScroll) viewport() (start, end float32) {
	total := s.lines + s.rows
	if s.lines <= 0 || s.rows <= 0 {
		return 0, 1
	}
	top := float32(s.lines-s.offset) + s.frac
	return top / float32(total), (top + float32(s.rows)) / float32(total)
}

func scrollTrack(size image.Point, inset int) image.Rectangle {
	return image.Rect(size.X-inset, 0, size.X, size.Y)
}

func (v *termPane) scrollInput(gtx layout.Context, st *termTag, t Terminal, size image.Point, inset int) {
	s := &st.scroll
	if s.bottom.Clicked(gtx) {
		v.scrollAction(st, t, keymap.TerminalToBottom)
	}
	start, end := s.viewport()
	if !(start > 0 || end < 1) {
		return
	}
	if d := scrollbarDelta(gtx, &s.bar, layout.Vertical, scrollTrack(size, inset), start, end); d != 0 {
		v.scrollBy(st, t, d*float32((s.lines+s.rows)*v.cellH))
	}
}

func (v *termPane) scrollBy(st *termTag, t Terminal, dy float32) {
	s := &st.scroll
	if v.cellH <= 0 || dy == 0 {
		return
	}
	h := float64(v.cellH)
	top := float64(s.lines-s.offset)*h + float64(st.sub)
	next := min(max(top+float64(dy), 0), float64(s.lines)*h)
	if next == top {
		return
	}
	line := int(next / h)
	st.sub = float32(next - float64(line)*h)
	if offset := s.lines - line; offset != s.offset {
		t.Scroll(s.offset - offset)
		s.offset = offset
	}
	st.hoverLooked = false
}

func (st *termTag) subPx() int { return int(st.sub + 0.5) }

func (v *termPane) scrollAction(st *termTag, t Terminal, a keymap.Action) {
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

func (v *termPane) scrollActive(a keymap.Action) {
	tab, ok := v.u.state.ActiveTab()
	if !ok {
		return
	}
	pane := tab.Active()
	if t := v.u.shells(pane.ID); t != nil {
		v.scrollAction(v.state(pane.ID), t, a)
	}
}

func (v *termPane) scrollMenu(st *termTag, t Terminal) menuItem {
	u := v.u
	item := func(id, label string, a keymap.Action) menuItem {
		return menuItem{id: id, label: label, hint: u.hint(a), action: func() { v.scrollAction(st, t, a) }}
	}
	return menuItem{id: "term-scroll", label: "Scroll", disabled: st.scroll.lines == 0, sub: []menuItem{
		item("term-scroll-page-up", "Page Up", keymap.TerminalPageUp),
		item("term-scroll-page-down", "Page Down", keymap.TerminalPageDown),
		item("term-scroll-top", "To Top", keymap.TerminalToTop),
		item("term-scroll-bottom", "To Bottom", keymap.TerminalToBottom),
	}}
}

func (v *termPane) drawScroll(u *UI, gtx layout.Context, st *termTag, pane core.Pane, snap term.Snapshot, size image.Point, inset int) {
	s := &st.scroll
	s.lines, s.offset, s.rows = snap.ScrollbackLines, snap.ScrollOffset, snap.Rows
	s.frac = st.sub / float32(max(v.cellH, 1))
	s.track, s.chip = image.Rectangle{}, image.Rectangle{}
	if start, end := s.viewport(); start > 0 || end < 1 {
		s.track = scrollTrack(size, inset)
		layoutScrollbar(gtx, &s.bar, layout.Vertical, s.track, start, end)
	}
	if s.offset > 0 {
		s.chip = v.bottomChip(u, gtx, s, pane, size, inset)
	}
}

func (v *termPane) bottomChip(u *UI, gtx layout.Context, s *termScroll, pane core.Pane, size image.Point, inset int) image.Rectangle {
	if s.id == "" {
		s.id = "term-bottom:" + string(pane.ID)
	}
	if hint := u.hint(keymap.TerminalToBottom); s.text == "" || s.textOffset != s.offset || s.textHint != hint {
		s.textOffset, s.textHint = s.offset, hint
		s.text = spacedThousands(s.offset) + " lines"
		if s.offset == 1 {
			s.text = "1 line"
		}
		if hint != "" {
			s.text += " · " + hint
		}
	}
	height := gtx.Dp(24)
	radius := height / 2
	pad := gtx.Dp(theme.Pad)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-inset-2*pad, 0), size.Y)}
	macro := op.Record(gtx.Ops)
	dims := u.surface(gtx, radius, func(gtx layout.Context) layout.Dimensions {
		return s.bottom.Layout(gtx, labelled(s.id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					if held, over := u.held(&s.bottom, s.id), s.bottom.Hovered(); held || over {
						r := image.Rectangle{Max: gtx.Constraints.Min}.Inset(1)
						fillRoundRectAt(gtx, r, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), radius-1)
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = height
					return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, "↓ Bottom").Layout),
							hspace(6),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s.text).Layout),
						)
					})
				},
			)
		}))
	})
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
