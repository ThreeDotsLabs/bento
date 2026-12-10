package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func ReadingFilters(focus event.Tag, typing bool) []event.Filter {
	fs := []event.Filter{
		key.Filter{Focus: focus, Name: key.NameUpArrow},
		key.Filter{Focus: focus, Name: key.NameDownArrow},
		key.Filter{Focus: focus, Name: key.NamePageUp},
		key.Filter{Focus: focus, Name: key.NamePageDown},
		key.Filter{Focus: focus, Name: key.NameHome},
		key.Filter{Focus: focus, Name: key.NameEnd},
	}
	if keymap.Current() == keymap.Mac {
		fs = append(fs,
			key.Filter{Focus: focus, Name: key.NameUpArrow, Required: keymap.Shortcut()},
			key.Filter{Focus: focus, Name: key.NameDownArrow, Required: keymap.Shortcut()},
		)
	} else {
		fs = append(fs,
			key.Filter{Focus: focus, Name: key.NameHome, Required: keymap.Shortcut()},
			key.Filter{Focus: focus, Name: key.NameEnd, Required: keymap.Shortcut()},
		)
	}
	if !typing {
		fs = append(fs, key.Filter{Focus: focus, Name: key.NameSpace, Optional: key.ModShift})
	}
	return fs
}

type ReadingStep int

const (
	ReadingNone ReadingStep = iota
	ReadingLineUp
	ReadingLineDown
	ReadingPageUp
	ReadingPageDown
	ReadingTop
	ReadingBottom
	ReadingHalfUp
	ReadingHalfDown
)

func ReadingStepOf(e key.Event, typing bool) ReadingStep {
	if e.State != key.Press {
		return ReadingNone
	}
	switch {
	case e.Modifiers == key.ModCtrl && e.Name == "U":
		return ReadingHalfUp
	case e.Modifiers == key.ModCtrl && e.Name == "D":
		return ReadingHalfDown
	}
	e = keymap.AsMacEditing(e)
	mods := e.Modifiers
	switch {
	case mods == 0 && e.Name == key.NameUpArrow:
		return ReadingLineUp
	case mods == 0 && e.Name == key.NameDownArrow:
		return ReadingLineDown
	case mods == 0 && e.Name == key.NamePageUp:
		return ReadingPageUp
	case mods == 0 && e.Name == key.NamePageDown:
		return ReadingPageDown
	case !typing && e.Name == key.NameSpace && mods == key.ModShift:
		return ReadingPageUp
	case !typing && e.Name == key.NameSpace && mods == 0:
		return ReadingPageDown
	case mods == 0 && e.Name == key.NameHome, mods == key.ModCommand && e.Name == key.NameUpArrow:
		return ReadingTop
	case mods == 0 && e.Name == key.NameEnd, mods == key.ModCommand && e.Name == key.NameDownArrow:
		return ReadingBottom
	}
	return ReadingNone
}

func ReadingPage(view, line int) int {
	return max(view-2*line, view/2, 1)
}

func ScrollList(l *layout.List, n int, e key.Event, typing bool, line, view int) bool {
	step := ReadingStepOf(e, typing)
	switch step {
	case ReadingLineUp:
		l.Position.Offset -= line
	case ReadingLineDown:
		l.Position.Offset += line
	case ReadingPageUp:
		l.Position.Offset -= ReadingPage(view, line)
	case ReadingPageDown:
		l.Position.Offset += ReadingPage(view, line)
	case ReadingHalfUp:
		l.Position.Offset -= max(view/2, 1)
	case ReadingHalfDown:
		l.Position.Offset += max(view/2, 1)
	case ReadingTop:
		l.Position = layout.Position{}
	case ReadingBottom:
		l.ScrollTo(n)
	default:
		return false
	}
	if l.Position.First == 0 && l.Position.Offset < 0 {
		l.Position.Offset = 0
	}
	return true
}

const ReadingLineDp = 40

type ReadingList struct {
	n, view, line int
}

func (r *ReadingList) Laid(gtx layout.Context, n int) {
	r.n, r.view, r.line = n, gtx.Constraints.Max.Y, gtx.Dp(ReadingLineDp)
}

func (r *ReadingList) Key(l *layout.List, e key.Event) bool {
	return ScrollList(l, r.n, e, false, max(r.line, 1), r.view)
}

func TakesKeysOnPress(gtx layout.Context, press *byte, focus event.Tag, w layout.Widget) layout.Dimensions {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: press, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			gtx.Execute(key.FocusCmd{Tag: focus})
		}
	}
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, focus)
	event.Op(gtx.Ops, press)
	call.Add(gtx.Ops)
	return dims
}
