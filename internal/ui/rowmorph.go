package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	morphFadeIn      = 100 * time.Millisecond
	morphFadeOut     = 150 * time.Millisecond
	morphFadeReduced = 120 * time.Millisecond
)

type morphRow struct {
	h               float64
	target          int
	coming, leaving bool
	since           time.Time
	item            core.ApprovalItem
	at              int
	mark            liveRow
	drawn           uint64
}

type morphEntry struct {
	id core.ID
	i  int
}

type rowMorph struct {
	rows  map[core.ID]*morphRow
	order []morphEntry
	from  core.ApprovalCard
	at    time.Time
	first core.ID
	busy  bool
}

func (m *rowMorph) active() bool {
	for _, r := range m.rows {
		if r.coming || r.leaving || r.mark.lit || r.mark.bar {
			return true
		}
	}
	return false
}

func (m *rowMorph) reset() {
	for id := range m.rows {
		delete(m.rows, id)
	}
	m.order, m.from, m.first, m.busy = m.order[:0], core.ApprovalCard{}, "", false
}

func (m *rowMorph) land(u *UI, gtx layout.Context, from, to core.ApprovalCard) {
	if m.rows == nil {
		m.rows = map[core.ID]*morphRow{}
	}
	now := gtx.Now
	for id, r := range m.rows {
		if r.leaving {
			delete(m.rows, id)
			continue
		}
		r.mark = liveRow{}
	}
	was := make(map[core.ID]int, len(from.Items))
	for j, it := range from.Items {
		was[it.ID] = j
	}
	for _, it := range to.Items {
		r := m.row(it.ID)
		_, kept := was[it.ID]
		switch {
		case !kept:
			r.coming, r.since, r.mark.lit = true, now, true
			if !u.reduceMotion {
				r.h = 0
			}
		case len(it.Was) > 0:
			r.mark.lit = true
		}
	}
	stays := make(map[core.ID]bool, len(to.Items))
	for _, it := range to.Items {
		stays[it.ID] = true
	}
	for j, it := range from.Items {
		if stays[it.ID] {
			continue
		}
		r := m.row(it.ID)
		r.leaving, r.since, r.item, r.at = true, now, it, j
		r.coming, r.mark = false, liveRow{}
	}
	m.from, m.at = from, now
	m.busy = true
	if stillFrames {
		for id, r := range m.rows {
			if r.leaving {
				delete(m.rows, id)
				continue
			}
			r.coming, r.h = false, -1
		}
		m.busy = false
	}
	u.wakeAt(now)
}

func (m *rowMorph) row(id core.ID) *morphRow {
	if m.rows == nil {
		m.rows = map[core.ID]*morphRow{}
	}
	r, ok := m.rows[id]
	if !ok {
		r = &morphRow{h: -1}
		m.rows[id] = r
	}
	return r
}

func (m *rowMorph) entries(items []core.ApprovalItem) []morphEntry {
	m.order = m.order[:0]
	for i, it := range items {
		m.order = append(m.order, morphEntry{id: it.ID, i: i})
	}
	if len(m.rows) == 0 {
		return m.order
	}
	for j, it := range m.from.Items {
		r := m.rows[it.ID]
		if r == nil || !r.leaving {
			continue
		}
		at := 0
		for k := j - 1; k >= 0; k-- {
			if p := m.indexOf(m.from.Items[k].ID); p >= 0 {
				at = p + 1
				break
			}
		}
		for at < len(m.order) && m.order[at].i < 0 {
			at++
		}
		m.order = append(m.order, morphEntry{})
		copy(m.order[at+1:], m.order[at:])
		m.order[at] = morphEntry{id: it.ID, i: -1}
	}
	return m.order
}

func (m *rowMorph) indexOf(id core.ID) int {
	for i, e := range m.order {
		if e.id == id {
			return i
		}
	}
	return -1
}

func (m *rowMorph) leavingItem(id core.ID) core.ApprovalItem {
	if r := m.rows[id]; r != nil {
		return r.item
	}
	return core.ApprovalItem{}
}

func (m *rowMorph) anchor(l *widget.List) {
	if m.first == "" || l.Position.First == 0 && l.Position.Offset == 0 {
		return
	}
	if i := m.indexOf(m.first); i >= 0 {
		l.Position.First = i
	}
}

func (m *rowMorph) noteFirst(l *widget.List) {
	m.first = ""
	if i := l.Position.First; i >= 0 && i < len(m.order) {
		m.first = m.order[i].id
	}
}

func (m *rowMorph) draw(u *UI, gtx layout.Context, frame uint64, id core.ID, w layout.Widget) layout.Dimensions {
	r := m.rows[id]
	if r == nil || !r.coming && !r.leaving && !r.mark.lit && !r.mark.bar && r.h == float64(r.target) {
		dims := w(gtx)
		if r != nil {
			r.target, r.h, r.drawn = dims.Size.Y, float64(dims.Size.Y), frame
		}
		return dims
	}
	r.drawn = frame
	rec := op.Record(gtx.Ops)
	dims := w(gtx)
	call := rec.Stop()
	r.target = dims.Size.Y
	if r.h < 0 {
		r.h = float64(r.target)
	}
	dt := gtx.Now.Sub(m.at)
	if m.at.IsZero() || dt < 0 {
		dt = 0
	}
	dt = min(dt, 100*time.Millisecond)
	target := float64(r.target)
	if r.leaving {
		target = 0
	}
	alpha := float32(1)
	since := gtx.Now.Sub(r.since)
	switch {
	case !r.coming && !r.leaving:
		r.h = target
	case u.reduceMotion:
		if !r.leaving {
			r.h = target
		}
		f := min(float32(since)/float32(morphFadeReduced), 1)
		switch {
		case r.coming:
			alpha = f
		case r.leaving:
			alpha = 1 - f
			if f >= 1 {
				r.h = 0
			}
		}
	default:
		r.h = chase(r.h, target, dt, tauCalm)
		switch {
		case r.coming:
			alpha = min(float32(since)/float32(morphFadeIn), 1)
		case r.leaving:
			alpha = max(1-float32(since)/float32(morphFadeOut), 0)
		}
	}
	if r.coming && r.h == target && alpha >= 1 {
		r.coming = false
	}
	if r.coming || r.leaving || r.h != target {
		m.busy = true
	}
	h := int(math.Round(r.h))
	size := image.Pt(dims.Size.X, h)
	cl := clip.Rect{Max: size}.Push(gtx.Ops)
	if alpha < 1 {
		fade := paint.PushOpacity(gtx.Ops, alpha)
		call.Add(gtx.Ops)
		fade.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	if r.mark.lit {
		a := u.ageLit(gtx, &r.mark, u.windowFocused, cardLiveMode(u))
		if r.mark.lit {
			paintLit(gtx, size.X, size.Y, a)
			semanticArea(gtx, "card-lit:"+string(id))
		}
	}
	if r.mark.bar && h > 0 {
		paintLiveBar(gtx, size.Y)
		semanticArea(gtx, "card-bar:"+string(id))
	}
	cl.Pop()
	return layout.Dimensions{Size: size, Baseline: dims.Baseline}
}

func (m *rowMorph) finish(u *UI, gtx layout.Context, frame uint64) {
	for id, r := range m.rows {
		switch {
		case r.leaving && (r.drawn != frame || r.h < 0.5):
			delete(m.rows, id)
		case r.drawn != frame:
			r.coming, r.h = false, float64(r.target)
		}
	}
	if m.busy {
		u.wakeAt(gtx.Now)
	}
	m.busy, m.at = false, gtx.Now
}

func cardLiveMode(u *UI) string {
	if u.reduceMotion {
		return core.LiveStatic
	}
	return core.LiveAnimated
}
