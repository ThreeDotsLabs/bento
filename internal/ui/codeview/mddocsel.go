package codeview

import (
	"image"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

type mdDocPart struct {
	origin image.Point
	layout *ProseLayout
	apart  bool
}

type mdDocSel struct {
	parts, prev []mdDocPart
	On          bool
	dragging    bool
	a, b        mdTextPos
	clicks      int
	lastPress   time.Time
	lastPart    int
	seen        int
	own         proseSink
	wantFocus   bool
	hadKeys     bool
}

func (s *mdDocSel) span() (from, to mdTextPos) {
	if s.b.before(s.a) {
		return s.b, s.a
	}
	return s.a, s.b
}

func (s *mdDocSel) clear() {
	s.On, s.dragging = false, false
}

func (m *MdViews) docSel(id string) *mdDocSel {
	if m.sels == nil {
		m.sels = map[string]*mdDocSel{}
	}
	s, ok := m.sels[id]
	if !ok {
		s = &mdDocSel{}
		m.sels[id] = s
	}
	s.seen = m.frame
	return s
}

func (s *mdDocSel) partText(i int) string {
	if i < 0 || i >= len(s.prev) {
		return ""
	}
	return s.prev[i].layout.Text()
}

func (s *mdDocSel) posAt(p image.Point) (mdTextPos, bool) {
	parts := s.prev
	if len(parts) == 0 {
		return mdTextPos{}, false
	}
	best := -1
	for k, g := range parts {
		if p.Y < g.origin.Y || p.Y >= g.origin.Y+g.layout.Size.Y {
			continue
		}
		if best < 0 || g.origin.X <= p.X {
			best = k
		}
	}
	if best < 0 {
		best = 0
		for k, g := range parts {
			if p.Y >= g.origin.Y && (k == 0 || g.origin.X <= p.X || g.origin.Y > parts[best].origin.Y) {
				best = k
			}
		}
	}
	if best == len(parts)-1 && p.Y >= parts[best].origin.Y+parts[best].layout.Size.Y {
		return mdTextPos{part: best, off: parts[best].layout.Runes}, true
	}
	return mdTextPos{part: best, off: parts[best].layout.PosAt(p.Sub(parts[best].origin))}, true
}

func (s *mdDocSel) press(p image.Point, shift bool, now time.Time) {
	pos, ok := s.posAt(p)
	if !ok {
		return
	}
	if shift && s.On {
		s.b, s.dragging = pos, true
		return
	}
	if now.Sub(s.lastPress) < 400*time.Millisecond && s.lastPart == pos.part {
		s.clicks++
	} else {
		s.clicks = 1
	}
	s.lastPress, s.lastPart = now, pos.part
	switch s.clicks {
	case 1:
		s.On, s.dragging, s.a, s.b = false, true, pos, pos
	case 2:
		from, to := WordAround(s.partText(pos.part), pos.off)
		s.On, s.dragging = from < to, false
		s.a, s.b = mdTextPos{part: pos.part, off: from}, mdTextPos{part: pos.part, off: to}
	default:
		n := utf8.RuneCountInString(s.partText(pos.part))
		s.On, s.dragging = n > 0, false
		s.a, s.b = mdTextPos{part: pos.part}, mdTextPos{part: pos.part, off: n}
	}
}

func (s *mdDocSel) drag(p image.Point) {
	if !s.dragging {
		return
	}
	if pos, ok := s.posAt(p); ok {
		s.b = pos
		s.On = s.a != s.b
	}
}

func (s *mdDocSel) selected(k int) (from, to int, ok bool) {
	if !s.On {
		return 0, 0, false
	}
	a, b := s.span()
	if k < a.part || k > b.part {
		return 0, 0, false
	}
	from, to = 0, math.MaxInt
	if k == a.part {
		from = a.off
	}
	if k == b.part {
		to = b.off
	}
	return from, to, from < to
}

func (s *mdDocSel) selectAll() {
	if len(s.prev) == 0 {
		return
	}
	last := len(s.prev) - 1
	s.On, s.dragging = true, false
	s.a, s.b = mdTextPos{}, mdTextPos{part: last, off: s.prev[last].layout.Runes}
}

func (s *mdDocSel) text() string {
	if !s.On {
		return ""
	}
	a, b := s.span()
	var out strings.Builder
	prev := -1
	for k := a.part; k <= b.part && k < len(s.prev); k++ {
		r := []rune(s.prev[k].layout.Text())
		from, to := 0, len(r)
		if k == a.part {
			from = min(a.off, to)
		}
		if k == b.part {
			to = min(b.off, to)
		}
		if prev >= 0 {
			out.WriteString(s.between(prev, k))
		}
		if t := string(r[from:max(from, to)]); t != " " {
			out.WriteString(t)
		}
		prev = k
	}
	return out.String()
}

func (s *mdDocSel) between(i, j int) string {
	switch {
	case s.prev[j].origin.Y == s.prev[i].origin.Y:
		return "\t"
	case s.prev[j].apart:
		return "\n\n"
	}
	return "\n"
}

func (s *mdDocSel) sink() *proseSink {
	s.parts = s.parts[:0]
	if s.own.register == nil {
		s.own.register = func(key mdPartKey, g mdPartGeom) {
			s.parts = append(s.parts, mdDocPart{origin: g.origin, layout: g.layout, apart: g.apart})
		}
		s.own.selected = func(key mdPartKey) (int, int, bool) { return s.selected(key.part) }
	}
	s.own = proseSink{all: true, register: s.own.register, selected: s.own.selected}
	return &s.own
}

func (u *CodeView) selectable(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	m := u.MdRef()
	s := m.docSel(id)
	took := false
	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Move | pointer.Leave},
		)
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				m.hovered = s
			case pointer.Leave:
				if m.hovered == s {
					m.hovered = nil
				}
			case pointer.Press:
				if e.Buttons != pointer.ButtonPrimary {
					continue
				}
				m.clearSelectionsBut(s)
				s.press(pt(e.Position), e.Modifiers.Contain(key.ModShift), gtx.Now)
				took = true
			case pointer.Drag:
				s.drag(pt(e.Position))
				took = true
			case pointer.Release, pointer.Cancel:
				s.dragging = false
			}
		}
	}
	for s.On {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: s},
			key.Filter{Focus: s, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			if !e.Focus && s.hadKeys {
				s.clear()
			}
			s.hadKeys = e.Focus
		case key.Event:
			if e.State == key.Press {
				s.clear()
			}
		}
	}
	focused := gtx.Source.Focused(s)
	if (took || s.wantFocus) && s.On && !focused {
		gtx.Execute(key.FocusCmd{Tag: s})
		focused = true
	}
	s.wantFocus = false
	switch {
	case s.On && focused:
		u.TextField(s, u.FocusArea())
	case s.On:
		s.clear()
	case focused:
		gtx.Execute(key.FocusCmd{})
	}

	saved := m.sink
	m.sink = s.sink()
	rec := op.Record(gtx.Ops)
	dims := w(gtx)
	call := rec.Stop()
	m.sink = saved
	s.prev, s.parts = s.parts, s.prev

	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	area.Pop()
	call.Add(gtx.Ops)
	return dims
}

func (m *MdViews) clearSelectionsBut(s *mdDocSel) {
	for _, o := range m.sels {
		if o != s {
			o.clear()
		}
	}
}

func (m *MdViews) Selection(id string) string {
	if s, ok := m.sels[id]; ok {
		return strings.TrimSpace(s.text())
	}
	return ""
}

func (m *MdViews) focusedSel(gtx layout.Context) *mdDocSel {
	for _, s := range m.sels {
		if s.On && gtx.Source.Focused(s) {
			return s
		}
	}
	return nil
}

func (m *MdViews) SelectedText(gtx layout.Context) string {
	if s := m.focusedSel(gtx); s != nil {
		return s.text()
	}
	return ""
}

func (m *MdViews) SelectAll(gtx layout.Context) bool {
	for _, s := range m.sels {
		if gtx.Source.Focused(s) {
			s.selectAll()
			return true
		}
	}
	return false
}

func (m *MdViews) SelectAllHovered() bool {
	s := m.hovered
	if s == nil || len(s.prev) == 0 {
		return false
	}
	m.clearSelectionsBut(s)
	s.selectAll()
	s.wantFocus = true
	return true
}

func (m *MdViews) AnyHovered() bool { return m.hovered != nil && len(m.hovered.prev) > 0 }

func (m *MdViews) HasKeyboard(gtx layout.Context) bool {
	return m.focusedSel(gtx) != nil
}

func (m *MdViews) FollowedLink() bool { return m.followed == m.frame && m.frame != 0 }
