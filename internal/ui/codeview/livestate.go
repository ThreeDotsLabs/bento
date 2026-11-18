package codeview

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	LiveHold         = time.Second
	LiveFade         = 2 * time.Second
	liveQuiet        = 400 * time.Millisecond
	liveWave         = 2 * time.Second
	liveRewrite      = 200
	liveRewriteShare = 0.4
)

type liveState struct {
	rows                     []uiview.LiveRow
	hunks                    string
	wave                     time.Time
	pending                  string
	pendingSince             time.Time
	waiting, apply           bool
	rewritten                bool
	chipsOff                 bool
	lastFirst                int
	applyBtn                 widget.Clickable
	upChip, downChip, chipsX widget.Clickable
}

func (v *DiffPane) liveHoldBack(u *CodeView, gtx layout.Context, sel string, newHunks string, busy bool) bool {
	lv := &v.live
	if lv.hunks == "" || newHunks == lv.hunks {
		lv.pending, lv.waiting = "", false
		return false
	}
	if lv.applyBtn.Clicked(gtx) {
		lv.apply = true
	}
	if busy && !lv.apply {
		lv.waiting = true
		return true
	}
	if lv.pending != newHunks {
		lv.pending, lv.pendingSince = newHunks, gtx.Now
	}
	at := lv.pendingSince.Add(liveQuiet)
	if w := lv.wave.Add(liveWave); w.After(at) {
		at = w
	}
	if !lv.apply && gtx.Now.Before(at) {
		gtx.Execute(op.InvalidateCmd{At: at})
		return true
	}
	return false
}

func (v *DiffPane) startLive(u *CodeView, gtx layout.Context, old []DiffRow, oldFirst int, hunks string) {
	lv := &v.live
	first := lv.hunks == ""
	lv.hunks, lv.pending, lv.waiting, lv.apply = hunks, "", false, false
	lv.rows = make([]uiview.LiveRow, len(v.Rows)+1)
	if first || old == nil {
		return
	}
	if j := AnchorRow(old, v.Rows, oldFirst); j >= 0 {
		v.List.List.Position.First = j
	}
	mode := u.LiveMode()
	if mode == core.LiveOff {
		return
	}
	added, removed := LiveChanges(old, v.Rows)
	n := 0
	for _, a := range added {
		if a {
			n++
		}
	}
	if n == 0 && !anyTrue(removed) {
		return
	}
	visible := max(v.List.List.Position.Count, 1)
	lv.rewritten = n > liveRewrite || float64(n) > liveRewriteShare*float64(visible) && n > 3
	lv.wave, lv.chipsOff = gtx.Now, false
	for i, a := range added {
		if !a {
			continue
		}
		if lv.rewritten {
			lv.rows[i].Bar = true
		} else {
			lv.rows[i].Lit = true
		}
	}
	for i, r := range removed {
		lv.rows[i].Removed = r
	}
}

func anyTrue(bs []bool) bool {
	for _, b := range bs {
		if b {
			return true
		}
	}
	return false
}

func (v *DiffPane) decorateLive(u *CodeView, gtx layout.Context, i, width, height int) {
	lv := &v.live
	if i >= len(lv.rows) {
		return
	}
	st := &lv.rows[i]
	if !st.Lit && !st.Bar && !st.Removed {
		return
	}
	seeing := u.WindowFocused()
	if st.Lit {
		alpha := u.AgeLit(gtx, st, seeing, u.LiveMode())
		if st.Lit {
			uiview.PaintLit(gtx, width, height, alpha)
			kit.SemanticArea(gtx, fmt.Sprintf("live-lit:%d", i))
		}
	}
	if st.Bar {
		uiview.PaintLiveBar(gtx, height)
		kit.SemanticArea(gtx, fmt.Sprintf("live-bar:%d", i))
	}
	if st.Removed {
		kit.FillRectAt(gtx, image.Rect(0, 0, width, gtx.Dp(2)), theme.Danger)
		kit.SemanticArea(gtx, fmt.Sprintf("live-removed:%d", i))
	}
	if seeing {
		st.Seen, st.Frame = true, v.Frame
	}
}

func (v *DiffPane) ageLive() {
	lv := &v.live
	scrolled := v.List.List.Position.First != lv.lastFirst
	lv.lastFirst = v.List.List.Position.First
	for i := range lv.rows {
		st := &lv.rows[i]
		if st.Seen && st.Frame != v.Frame {
			st.Bar, st.Removed = false, false
		}
		if scrolled && st.Lit && st.Seen {
			st.Quiet = true
		}
	}
}

func (lv *liveState) unseen(i int) bool {
	st := lv.rows[i]
	return (st.Lit || st.Bar || st.Removed) && !st.Seen
}

func (v *DiffPane) HasUnseen() bool {
	for i := range v.live.rows {
		if v.live.unseen(i) {
			return true
		}
	}
	return false
}

func (v *DiffPane) unseenGroups() (above, below []int) {
	first := v.List.List.Position.First
	last := first + v.List.List.Position.Count - 1
	lv := &v.live
	prev := false
	for i := range lv.rows {
		u := lv.unseen(i)
		if u && !prev {
			switch {
			case i < first:
				above = append(above, i)
			case i > last:
				below = append(below, i)
			}
		}
		prev = u
	}
	return above, below
}

func (v *DiffPane) JumpUnseen(step int) {
	above, below := v.unseenGroups()
	target := -1
	switch {
	case step > 0 && len(below) > 0:
		target = below[0]
	case step < 0 && len(above) > 0:
		target = above[len(above)-1]
	}
	if target < 0 {
		return
	}
	for i := target; i < len(v.live.rows) && v.live.unseen(i); i++ {
		st := &v.live.rows[i]
		if st.Bar || st.Lit {
			st.Lit, st.Bar, st.Start, st.Quiet = true, false, time.Time{}, false
		}
	}
	v.List.List.ScrollTo(max(target-2, 0))
}

func (v *DiffPane) layoutLiveChips(u *CodeView, gtx layout.Context, size image.Point) {
	lv := &v.live
	if lv.upChip.Clicked(gtx) {
		v.JumpUnseen(-1)
	}
	if lv.downChip.Clicked(gtx) {
		v.JumpUnseen(1)
	}
	if lv.chipsX.Clicked(gtx) {
		lv.chipsOff = true
	}
	chip := func(c *widget.Clickable, id, text string, at image.Point, alignBottom bool) {
		m := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: size}
		dims := c.Layout(cgtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fill := kit.StateFill(theme.Accent, theme.AccentHover, theme.AccentPressed, u.Held(c, id), c.Hovered())
					kit.FillRoundRect(gtx, gtx.Constraints.Min, fill, gtx.Constraints.Min.Y/2)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 3, Bottom: 3}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextOnAccent, text).Layout)
				},
			)
		}))
		call := m.Stop()
		pos := image.Pt(at.X-dims.Size.X, at.Y)
		if alignBottom {
			pos.Y -= dims.Size.Y
		}
		st := op.Offset(pos).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	}
	pad := gtx.Dp(theme.Pad) + gtx.Dp(6)
	if lv.waiting {
		chip(&lv.applyBtn, "diff:apply-update", "Updated · Apply", image.Pt(size.X-pad, gtx.Dp(theme.PadSmall)), false)
		return
	}
	if lv.chipsOff {
		return
	}
	above, below := v.unseenGroups()
	if len(above) > 0 {
		chip(&lv.upChip, "live-up", "↑ "+kit.Plural(len(above), "new change", "new changes"), image.Pt(size.X-pad, gtx.Dp(theme.PadSmall)), false)
	}
	if len(below) > 0 {
		chip(&lv.downChip, "live-down", "↓ "+kit.Plural(len(below), "new change", "new changes"), image.Pt(size.X-pad, size.Y-gtx.Dp(theme.Pad)), true)
	}
}

func (v *DiffPane) liveMarks(gtx layout.Context, size image.Point) {
	n := len(v.Rows)
	if n == 0 {
		return
	}
	w := gtx.Dp(3)
	for i, st := range v.live.rows {
		if i >= n || !(st.Lit || st.Bar || st.Removed) {
			continue
		}
		c := theme.Accent
		if st.Removed && !st.Lit && !st.Bar {
			c = theme.Danger
		}
		y := i * size.Y / n
		kit.FillRectAt(gtx, image.Rect(size.X-w, y, size.X, y+max(gtx.Dp(2), size.Y/n)), c)
	}
}

func (lv *liveState) reset() {
	lv.rows, lv.hunks, lv.pending, lv.waiting, lv.apply, lv.rewritten, lv.chipsOff = nil, "", "", false, false, false, false
}

func (v *DiffPane) remapLive(old []DiffRow) {
	lv := &v.live
	if len(lv.rows) == 0 {
		return
	}
	byKey := map[string]uiview.LiveRow{}
	for i, k := range occurrences(old) {
		if i < len(lv.rows) {
			byKey[k] = lv.rows[i]
		}
	}
	rows := make([]uiview.LiveRow, len(v.Rows)+1)
	for i, k := range occurrences(v.Rows) {
		rows[i] = byKey[k]
	}
	lv.rows = rows
}

func (v *DiffPane) hasBars() bool {
	for _, st := range v.live.rows {
		if st.Bar || st.Lit {
			return true
		}
	}
	return false
}
