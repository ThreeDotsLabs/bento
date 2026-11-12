package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	liveHold         = time.Second
	liveFade         = 2 * time.Second
	liveQuiet        = 400 * time.Millisecond
	liveWave         = 2 * time.Second
	liveRewrite      = 200
	liveRewriteShare = 0.4
)

type liveRow struct {
	lit, bar, removed bool
	start             time.Time
	quiet             bool
	seen              bool
	frame             int
}

type liveState struct {
	rows                     []liveRow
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

func (u *UI) SetWindowFocused(on bool) { u.windowFocused, u.term.windowOut = on, !on }

func (u *UI) SetReduceMotion(on bool) { u.reduceMotion = on }

func (u *UI) liveMode() string {
	switch m := u.state.Settings.LiveChanges; {
	case m != "":
		return m
	case u.reduceMotion:
		return core.LiveStatic
	}
	return core.LiveAnimated
}

func (v *diffPane) liveHoldBack(u *UI, gtx layout.Context, sel string, newHunks string, busy bool) bool {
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

func (v *diffPane) startLive(u *UI, gtx layout.Context, old []diffRow, oldFirst int, hunks string) {
	lv := &v.live
	first := lv.hunks == ""
	lv.hunks, lv.pending, lv.waiting, lv.apply = hunks, "", false, false
	lv.rows = make([]liveRow, len(v.rows)+1)
	if first || old == nil {
		return
	}
	if j := anchorRow(old, v.rows, oldFirst); j >= 0 {
		v.list.List.Position.First = j
	}
	mode := u.liveMode()
	if mode == core.LiveOff {
		return
	}
	added, removed := liveChanges(old, v.rows)
	n := 0
	for _, a := range added {
		if a {
			n++
		}
	}
	if n == 0 && !anyTrue(removed) {
		return
	}
	visible := max(v.list.List.Position.Count, 1)
	lv.rewritten = n > liveRewrite || float64(n) > liveRewriteShare*float64(visible) && n > 3
	lv.wave, lv.chipsOff = gtx.Now, false
	for i, a := range added {
		if !a {
			continue
		}
		if lv.rewritten {
			lv.rows[i].bar = true
		} else {
			lv.rows[i].lit = true
		}
	}
	for i, r := range removed {
		lv.rows[i].removed = r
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

func (v *diffPane) decorateLive(u *UI, gtx layout.Context, i, width, height int) {
	lv := &v.live
	if i >= len(lv.rows) {
		return
	}
	st := &lv.rows[i]
	if !st.lit && !st.bar && !st.removed {
		return
	}
	seeing := u.windowFocused
	if st.lit {
		alpha := u.ageLit(gtx, st, seeing, u.liveMode())
		if st.lit {
			paintLit(gtx, width, height, alpha)
			semanticArea(gtx, fmt.Sprintf("live-lit:%d", i))
		}
	}
	if st.bar {
		paintLiveBar(gtx, height)
		semanticArea(gtx, fmt.Sprintf("live-bar:%d", i))
	}
	if st.removed {
		fillRectAt(gtx, image.Rect(0, 0, width, gtx.Dp(2)), theme.Danger)
		semanticArea(gtx, fmt.Sprintf("live-removed:%d", i))
	}
	if seeing {
		st.seen, st.frame = true, v.frame
	}
}

func (u *UI) ageLit(gtx layout.Context, st *liveRow, seeing bool, mode string) float32 {
	alpha := float32(1)
	if seeing && st.start.IsZero() {
		st.start = gtx.Now.Add(liveHold)
	}
	switch {
	case st.start.IsZero():
	case mode == core.LiveStatic:
		if !gtx.Now.Before(st.start) {
			st.lit, st.bar = false, true
		} else {
			u.wakeAt(st.start)
		}
	case gtx.Now.After(st.start):
		t := float32(gtx.Now.Sub(st.start)) / float32(liveFade)
		if t >= 1 {
			st.lit, st.bar = false, true
		} else {
			alpha = 1 - t
			u.wakeAt(gtx.Now)
		}
	default:
		u.wakeAt(st.start)
	}
	if st.quiet {
		alpha *= 0.35
	}
	return alpha
}

func paintLit(gtx layout.Context, width, height int, alpha float32) {
	c := theme.Accent
	c.A = uint8(0x55 * alpha)
	fillRectAt(gtx, image.Rect(0, 0, width, height), c)
}

func paintLiveBar(gtx layout.Context, height int) {
	fillRectAt(gtx, image.Rect(0, 0, gtx.Dp(2), height), theme.Accent)
}

func (v *diffPane) ageLive() {
	lv := &v.live
	scrolled := v.list.List.Position.First != lv.lastFirst
	lv.lastFirst = v.list.List.Position.First
	for i := range lv.rows {
		st := &lv.rows[i]
		if st.seen && st.frame != v.frame {
			st.bar, st.removed = false, false
		}
		if scrolled && st.lit && st.seen {
			st.quiet = true
		}
	}
}

func (lv *liveState) unseen(i int) bool {
	st := lv.rows[i]
	return (st.lit || st.bar || st.removed) && !st.seen
}

func (v *diffPane) hasUnseen() bool {
	for i := range v.live.rows {
		if v.live.unseen(i) {
			return true
		}
	}
	return false
}

func (v *diffPane) unseenGroups() (above, below []int) {
	first := v.list.List.Position.First
	last := first + v.list.List.Position.Count - 1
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

func (v *diffPane) jumpUnseen(step int) {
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
		if st.bar || st.lit {
			st.lit, st.bar, st.start, st.quiet = true, false, time.Time{}, false
		}
	}
	v.list.List.ScrollTo(max(target-2, 0))
}

func (v *diffPane) layoutLiveChips(u *UI, gtx layout.Context, size image.Point) {
	lv := &v.live
	if lv.upChip.Clicked(gtx) {
		v.jumpUnseen(-1)
	}
	if lv.downChip.Clicked(gtx) {
		v.jumpUnseen(1)
	}
	if lv.chipsX.Clicked(gtx) {
		lv.chipsOff = true
	}
	chip := func(c *widget.Clickable, id, text string, at image.Point, alignBottom bool) {
		m := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: size}
		dims := c.Layout(cgtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fill := stateFill(theme.Accent, theme.AccentHover, theme.AccentPressed, u.held(c, id), c.Hovered())
					fillRoundRect(gtx, gtx.Constraints.Min, fill, gtx.Constraints.Min.Y/2)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 3, Bottom: 3}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextOnAccent, text).Layout)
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
		chip(&lv.upChip, "live-up", "↑ "+plural(len(above), "new change", "new changes"), image.Pt(size.X-pad, gtx.Dp(theme.PadSmall)), false)
	}
	if len(below) > 0 {
		chip(&lv.downChip, "live-down", "↓ "+plural(len(below), "new change", "new changes"), image.Pt(size.X-pad, size.Y-gtx.Dp(theme.Pad)), true)
	}
}

func (v *diffPane) liveMarks(gtx layout.Context, size image.Point) {
	n := len(v.rows)
	if n == 0 {
		return
	}
	w := gtx.Dp(3)
	for i, st := range v.live.rows {
		if i >= n || !(st.lit || st.bar || st.removed) {
			continue
		}
		c := theme.Accent
		if st.removed && !st.lit && !st.bar {
			c = theme.Danger
		}
		y := i * size.Y / n
		fillRectAt(gtx, image.Rect(size.X-w, y, size.X, y+max(gtx.Dp(2), size.Y/n)), c)
	}
}

func (lv *liveState) reset() {
	lv.rows, lv.hunks, lv.pending, lv.waiting, lv.apply, lv.rewritten, lv.chipsOff = nil, "", "", false, false, false, false
}

func (v *diffPane) remapLive(old []diffRow) {
	lv := &v.live
	if len(lv.rows) == 0 {
		return
	}
	byKey := map[string]liveRow{}
	for i, k := range occurrences(old) {
		if i < len(lv.rows) {
			byKey[k] = lv.rows[i]
		}
	}
	rows := make([]liveRow, len(v.rows)+1)
	for i, k := range occurrences(v.rows) {
		rows[i] = byKey[k]
	}
	lv.rows = rows
}

func (v *diffPane) hasBars() bool {
	for _, st := range v.live.rows {
		if st.bar || st.lit {
			return true
		}
	}
	return false
}

func (u *UI) unseenDot(id string) layout.Widget {
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(6)
		fillRoundRect(gtx, image.Pt(px, px), theme.Accent, px/2)
		return layout.Dimensions{Size: image.Pt(px, px)}
	})
}
