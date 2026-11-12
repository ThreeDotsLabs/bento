package ui

import (
	"image"
	"strconv"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	mdOutlineWidth unit.Dp = 220
	mdOutlineGap   unit.Dp = 48
	mdOutlineEdge  unit.Dp = 16
)

type mdOutline struct {
	shown, empty bool
	stale        bool
	entries      []mdOutlineEntry
	clicks       []widget.Clickable
	list         layout.List
	linesKey     string
	synced       bool
	current      int
}

type mdOutlineEntry struct {
	text             string
	level            int
	pair, line, from int
	id, currentID    string
}

func (o *mdOutline) build(v *diffPane) {
	if !o.stale {
		return
	}
	o.stale, o.synced = false, false
	o.entries = o.entries[:0]
	for i, p := range v.md.pairs {
		ri := p.rowOn(core.SideNew)
		if ri < 0 {
			continue
		}
		r := v.md.rows[ri]
		if r.kind != mdRowBlock || r.block.Kind != markdown.Heading || r.block.Level < 2 || r.block.Level > 3 {
			continue
		}
		from := strconv.Itoa(r.from)
		o.entries = append(o.entries, mdOutlineEntry{text: plainOf(r.block.Inlines), level: r.block.Level, pair: i, from: r.from,
			id: "md-outline:" + from, currentID: "md-outline-current:" + from})
	}
	if len(o.clicks) < len(o.entries) {
		o.clicks = make([]widget.Clickable, len(o.entries))
	}
	o.list.Axis = layout.Vertical
}

func (o *mdOutline) sync(v *diffPane) {
	if !o.synced || o.linesKey != v.md.linesKey {
		o.synced, o.linesKey = true, v.md.linesKey
		for i := range o.entries {
			o.entries[i].line = v.mdLineOfPair(o.entries[i].pair)
		}
	}
	o.current = -1
	first := v.md.list.Position.First
	for i, e := range o.entries {
		if e.line < 0 || e.line > first {
			break
		}
		o.current = i
	}
}

func (v *diffPane) outlineRail(u *UI, gtx layout.Context, sel string, full int) int {
	o := &v.outline
	o.shown, o.empty = false, false
	if v.doc == nil || !u.mdReading().MDOutline() {
		return 0
	}
	if v.textOK {
		v.buildRendered(sel)
	}
	o.build(v)
	if o.empty = len(o.entries) == 0; o.empty {
		return 0
	}
	col, x, _ := v.docColumn(u, gtx, full)
	reach := x + col.left + col.text + int(float32(col.text)*(u.mdFileStyle().Table.Max-1)/2)
	rail := reach + gtx.Dp(mdOutlineGap)
	if rail+gtx.Dp(mdOutlineWidth)+gtx.Dp(mdOutlineEdge) > full {
		return 0
	}
	o.shown = true
	return rail
}

func (v *diffPane) layoutOutline(u *UI, gtx layout.Context, rail int) {
	o := &v.outline
	o.sync(v)
	for i := range o.entries {
		if o.clicks[i].Clicked(gtx) && o.entries[i].line >= 0 {
			pos := &v.md.list.Position
			pos.First, pos.Offset, pos.BeforeEnd = o.entries[i].line, 0, true
			o.current = i
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	top := gtx.Dp(u.mdFileStyle().Top) + gtx.Dp(8)
	width := gtx.Dp(mdOutlineWidth)
	defer op.Offset(image.Pt(rail, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(width, max(gtx.Constraints.Max.Y-top-gtx.Dp(theme.Pad), 0))}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	u.area("md-outline", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Bottom: 6}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Outline").Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layoutList(gtx, &o.list, len(o.entries), func(gtx layout.Context, i int) layout.Dimensions {
					return v.outlineRow(u, gtx, i)
				})
			}),
		)
	})(gtx)
}

func (v *diffPane) outlineRow(u *UI, gtx layout.Context, i int) layout.Dimensions {
	o := &v.outline
	e := o.entries[i]
	c := &o.clicks[i]
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight))
	gtx.Constraints = layout.Exact(size)
	return c.Layout(gtx, labelled(e.id, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		on := i == o.current
		colour, face := theme.TextDim, theme.FontUI
		if e.level > 2 {
			colour = theme.TextDim
		}
		if c.Hovered() {
			colour = theme.Text
		}
		fillRectAt(gtx, image.Rect(0, 0, 1, size.Y), theme.Border)
		if on {
			colour, face = theme.Text, theme.FontUIMedium
			bar := image.Rect(0, 0, gtx.Dp(2), size.Y)
			fillRectAt(gtx, bar, theme.Accent)
			mark := clip.Rect(bar).Push(gtx.Ops)
			semantic.LabelOp(e.currentID).Add(gtx.Ops)
			mark.Pop()
		}
		left := unit.Dp(12)
		if e.level > 2 {
			left = 24
		}
		label := u.label(face, theme.TextSize, colour, e.text)
		label.MaxLines = 1
		return layout.Inset{Left: left}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, label.Layout)
		})
	}))
}
