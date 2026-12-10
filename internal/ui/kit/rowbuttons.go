package kit

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

type rowButtons struct {
	now, drawn         []event.Tag
	nowName, drawnName []string
	frame              uint64
	filters            []event.Filter
	filtersOf          []event.Tag
	on                 bool
}

func (b *rowButtons) keyFilters() []event.Filter {
	if slices.Equal(b.filtersOf, b.drawn) {
		return b.filters
	}
	b.filtersOf = append(b.filtersOf[:0], b.drawn...)
	b.filters = b.filters[:0]
	for _, t := range b.drawn {
		b.filters = append(b.filters,
			key.Filter{Focus: t, Name: key.NameLeftArrow},
			key.Filter{Focus: t, Name: key.NameRightArrow},
			key.Filter{Focus: t, Name: key.NameUpArrow},
			key.Filter{Focus: t, Name: key.NameDownArrow},
			key.Filter{Focus: t, Name: key.NameEscape},
			key.Filter{Focus: t, Name: key.NameTab, Optional: key.ModShift},
		)
	}
	return b.filters
}

func (b *rowButtons) roll(frame uint64) {
	switch {
	case b.frame == frame:
		return
	case b.frame+1 == frame:
		b.drawn, b.now = b.now, b.drawn[:0]
		b.drawnName, b.nowName = b.nowName, b.drawnName[:0]
	default:
		b.drawn, b.now = b.drawn[:0], b.now[:0]
		b.drawnName, b.nowName = b.drawnName[:0], b.nowName[:0]
	}
	b.frame = frame
}

func (u *Kit) rowButtonsOf(list string) *rowButtons {
	b := u.rowBtns[list]
	if b == nil {
		if u.rowBtns == nil {
			u.rowBtns = map[string]*rowButtons{}
		}
		b = &rowButtons{}
		u.rowBtns[list] = b
	}
	b.roll(u.Strokes.Frame)
	return b
}

func (u *Kit) ListRowButton(list string, tag event.Tag, name string, cursor bool) {
	u.NoTabStop(tag)
	if !cursor {
		return
	}
	b := u.rowButtonsOf(list)
	b.now = append(b.now, tag)
	b.nowName = append(b.nowName, name)
}

func (u *Kit) RowFold(tag event.Tag) { u.NoTabStop(tag) }

func (u *Kit) RingedFold(gtx layout.Context, c *widget.Clickable, w layout.Widget) layout.Dimensions {
	dims := c.Layout(gtx, w)
	u.RingAround(gtx, c, dims.Size, ButtonRadius(gtx))
	return dims
}

func (u *Kit) RowButtonNames(list string) []string {
	return u.rowButtonsOf(list).drawnName
}

func (u *Kit) RowButtonAt(gtx layout.Context, list string) int {
	for i, t := range u.rowButtonsOf(list).drawn {
		if gtx.Source.Focused(t) {
			return i
		}
	}
	return -1
}

func (u *Kit) EnterRowButtons(list string) bool {
	b := u.rowButtonsOf(list)
	if len(b.drawn) == 0 {
		return false
	}
	u.focusLater = b.drawn[0]
	return true
}

type RowKey int

const (
	RowKeyNone RowKey = iota
	RowKeyBack
	RowKeyUp
	RowKeyDown
	RowKeyTab
	RowKeyBackTab
)

func (u *Kit) RowButtonKey(gtx layout.Context, list string) (k RowKey, on bool) {
	b := u.rowButtonsOf(list)
	b.on = false
	if len(b.drawn) == 0 {
		return RowKeyNone, false
	}
	at := -1
	for i, t := range b.drawn {
		if gtx.Source.Focused(t) {
			at = i
		}
	}
	b.on = at >= 0
	filters := b.keyFilters()
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return RowKeyNone, at >= 0
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || at < 0 {
			continue
		}
		switch e.Name {
		case key.NameRightArrow:
			if at+1 < len(b.drawn) {
				at++
				gtx.Execute(key.FocusCmd{Tag: b.drawn[at]})
			}
		case key.NameLeftArrow:
			if at == 0 {
				return RowKeyBack, true
			}
			at--
			gtx.Execute(key.FocusCmd{Tag: b.drawn[at]})
		case key.NameEscape:
			return RowKeyBack, true
		case key.NameUpArrow:
			return RowKeyUp, true
		case key.NameDownArrow:
			return RowKeyDown, true
		case key.NameTab:
			if e.Modifiers.Contain(key.ModShift) {
				return RowKeyBackTab, true
			}
			return RowKeyTab, true
		}
	}
}

func (u *Kit) LeaveRowButtons(gtx layout.Context, back bool) bool {
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	stops, _, ok := u.TabStops(u.DrawnScopes, u.tabOrder)
	if !ok || len(stops) == 0 {
		return false
	}
	u.focusLater = stops[0]
	if back {
		u.focusLater = stops[len(stops)-1]
	}
	return true
}

func (u *Kit) FocusAtFramesEnd(tag event.Tag) { u.focusLater = tag }

func (u *Kit) RowButtonOn(list string) bool {
	b := u.rowBtns[list]
	return b != nil && b.frame+1 >= u.Strokes.Frame && b.on
}
