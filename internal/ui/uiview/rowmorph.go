package uiview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

const (
	morphFadeIn      = 100 * time.Millisecond
	morphFadeOut     = 150 * time.Millisecond
	morphFadeReduced = 120 * time.Millisecond
)

type morphRow struct {
	H               float64
	Target          int
	coming, Leaving bool
	since           time.Time
	item            core.ApprovalItem
	at              int
	mark            LiveRow
	drawn           uint64
}

type morphEntry struct {
	Id core.ID
	I  int
}

type RowMorph struct {
	Rows  map[core.ID]*morphRow
	order []morphEntry
	From  core.ApprovalCard
	at    time.Time
	first core.ID
	busy  bool
}

func (m *RowMorph) Active() bool {
	for _, r := range m.Rows {
		if r.coming || r.Leaving || r.mark.Lit || r.mark.Bar {
			return true
		}
	}
	return false
}

func (m *RowMorph) Reset() {
	for id := range m.Rows {
		delete(m.Rows, id)
	}
	m.order, m.From, m.first, m.busy = m.order[:0], core.ApprovalCard{}, "", false
}

type MorphHost interface {
	WakeAt(t time.Time)
	ReduceMotion() bool
	WindowFocused() bool
	AgeLit(gtx layout.Context, st *LiveRow, seeing bool, mode string) float32
}

func (m *RowMorph) Land(u MorphHost, gtx layout.Context, from, to core.ApprovalCard) {
	if m.Rows == nil {
		m.Rows = map[core.ID]*morphRow{}
	}
	now := gtx.Now
	for id, r := range m.Rows {
		if r.Leaving {
			delete(m.Rows, id)
			continue
		}
		r.mark = LiveRow{}
	}
	was := make(map[core.ID]int, len(from.Items))
	for j, it := range from.Items {
		was[it.ID] = j
	}
	for _, it := range to.Items {
		r := m.Row(it.ID)
		_, kept := was[it.ID]
		switch {
		case !kept:
			r.coming, r.since, r.mark.Lit = true, now, true
			if !u.ReduceMotion() {
				r.H = 0
			}
		case len(it.Was) > 0:
			r.mark.Lit = true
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
		r := m.Row(it.ID)
		r.Leaving, r.since, r.item, r.at = true, now, it, j
		r.coming, r.mark = false, LiveRow{}
	}
	m.From, m.at = from, now
	m.busy = true
	if StillFrames {
		for id, r := range m.Rows {
			if r.Leaving {
				delete(m.Rows, id)
				continue
			}
			r.coming, r.H = false, -1
		}
		m.busy = false
	}
	u.WakeAt(now)
}

func (m *RowMorph) Row(id core.ID) *morphRow {
	if m.Rows == nil {
		m.Rows = map[core.ID]*morphRow{}
	}
	r, ok := m.Rows[id]
	if !ok {
		r = &morphRow{H: -1}
		m.Rows[id] = r
	}
	return r
}

func (m *RowMorph) Entries(items []core.ApprovalItem) []morphEntry {
	m.order = m.order[:0]
	for i, it := range items {
		m.order = append(m.order, morphEntry{Id: it.ID, I: i})
	}
	if len(m.Rows) == 0 {
		return m.order
	}
	for j, it := range m.From.Items {
		r := m.Rows[it.ID]
		if r == nil || !r.Leaving {
			continue
		}
		at := 0
		for k := j - 1; k >= 0; k-- {
			if p := m.indexOf(m.From.Items[k].ID); p >= 0 {
				at = p + 1
				break
			}
		}
		for at < len(m.order) && m.order[at].I < 0 {
			at++
		}
		m.order = append(m.order, morphEntry{})
		copy(m.order[at+1:], m.order[at:])
		m.order[at] = morphEntry{Id: it.ID, I: -1}
	}
	return m.order
}

func (m *RowMorph) indexOf(id core.ID) int {
	for i, e := range m.order {
		if e.Id == id {
			return i
		}
	}
	return -1
}

func (m *RowMorph) LeavingItem(id core.ID) core.ApprovalItem {
	if r := m.Rows[id]; r != nil {
		return r.item
	}
	return core.ApprovalItem{}
}

func (m *RowMorph) Anchor(l *widget.List) {
	if m.first == "" || l.Position.First == 0 && l.Position.Offset == 0 {
		return
	}
	if i := m.indexOf(m.first); i >= 0 {
		l.Position.First = i
	}
}

func (m *RowMorph) NoteFirst(l *widget.List) {
	m.first = ""
	if i := l.Position.First; i >= 0 && i < len(m.order) {
		m.first = m.order[i].Id
	}
}

func (m *RowMorph) Draw(u MorphHost, gtx layout.Context, frame uint64, id core.ID, w layout.Widget) layout.Dimensions {
	r := m.Rows[id]
	if r == nil || !r.coming && !r.Leaving && !r.mark.Lit && !r.mark.Bar && r.H == float64(r.Target) {
		dims := w(gtx)
		if r != nil {
			r.Target, r.H, r.drawn = dims.Size.Y, float64(dims.Size.Y), frame
		}
		return dims
	}
	r.drawn = frame
	rec := op.Record(gtx.Ops)
	dims := w(gtx)
	call := rec.Stop()
	r.Target = dims.Size.Y
	if r.H < 0 {
		r.H = float64(r.Target)
	}
	dt := gtx.Now.Sub(m.at)
	if m.at.IsZero() || dt < 0 {
		dt = 0
	}
	dt = min(dt, 100*time.Millisecond)
	target := float64(r.Target)
	if r.Leaving {
		target = 0
	}
	alpha := float32(1)
	since := gtx.Now.Sub(r.since)
	switch {
	case !r.coming && !r.Leaving:
		r.H = target
	case u.ReduceMotion():
		if !r.Leaving {
			r.H = target
		}
		f := min(float32(since)/float32(morphFadeReduced), 1)
		switch {
		case r.coming:
			alpha = f
		case r.Leaving:
			alpha = 1 - f
			if f >= 1 {
				r.H = 0
			}
		}
	default:
		r.H = Chase(r.H, target, dt, TauCalm)
		switch {
		case r.coming:
			alpha = min(float32(since)/float32(morphFadeIn), 1)
		case r.Leaving:
			alpha = max(1-float32(since)/float32(morphFadeOut), 0)
		}
	}
	if r.coming && r.H == target && alpha >= 1 {
		r.coming = false
	}
	if r.coming || r.Leaving || r.H != target {
		m.busy = true
	}
	h := int(math.Round(r.H))
	size := image.Pt(dims.Size.X, h)
	cl := clip.Rect{Max: size}.Push(gtx.Ops)
	if alpha < 1 {
		fade := paint.PushOpacity(gtx.Ops, alpha)
		call.Add(gtx.Ops)
		fade.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	if r.mark.Lit {
		a := u.AgeLit(gtx, &r.mark, u.WindowFocused(), CardLiveMode(u.ReduceMotion()))
		if r.mark.Lit {
			PaintLit(gtx, size.X, size.Y, a)
			kit.SemanticArea(gtx, "card-lit:"+string(id))
		}
	}
	if r.mark.Bar && h > 0 {
		PaintLiveBar(gtx, size.Y)
		kit.SemanticArea(gtx, "card-bar:"+string(id))
	}
	cl.Pop()
	return layout.Dimensions{Size: size, Baseline: dims.Baseline}
}

func (m *RowMorph) Finish(u MorphHost, gtx layout.Context, frame uint64) {
	for id, r := range m.Rows {
		switch {
		case r.Leaving && (r.drawn != frame || r.H < 0.5):
			delete(m.Rows, id)
		case r.drawn != frame:
			r.coming, r.H = false, float64(r.Target)
		}
	}
	if m.busy {
		u.WakeAt(gtx.Now)
	}
	m.busy, m.at = false, gtx.Now
}

func CardLiveMode(reduceMotion bool) string {
	if reduceMotion {
		return core.LiveStatic
	}
	return core.LiveAnimated
}
