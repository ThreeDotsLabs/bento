package codeview

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func (v *DiffPane) readingView(u *CodeView, gtx layout.Context) {
	v.readH = gtx.Constraints.Max.Y
	v.typedOn = v.editable(u)
}

func (v *DiffPane) ReadingTyping() bool { return v.typedOn && !v.Md.Shown }

func (v *DiffPane) ReadKey(e key.Event) bool {
	if v.Md.Shown && v.doc == nil {
		return kit.ScrollList(&v.Md.list.List, len(v.Md.lines), e, false, max(v.CellH, 1), v.readH)
	}
	return kit.ScrollList(&v.List.List, len(v.Rows), e, v.ReadingTyping(), max(v.CellH, 1), v.readH)
}

type keyFilters struct {
	tag    event.Tag
	typing bool
	plat   keymap.Platform
	fs     []event.Filter
}

func (c *keyFilters) with(tag event.Tag, typing bool, own ...event.Filter) []event.Filter {
	if c.fs != nil && c.tag == tag && c.typing == typing && c.plat == keymap.Current() {
		return c.fs
	}
	c.tag, c.typing, c.plat = tag, typing, keymap.Current()
	c.fs = append(append([]event.Filter{}, own...), kit.ReadingFilters(tag, typing)...)
	return c.fs
}
