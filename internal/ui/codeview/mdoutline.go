package codeview

import (
	"image"
	"strconv"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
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

func (o *mdOutline) build(v *DiffPane) {
	if !o.stale {
		return
	}
	o.stale, o.synced = false, false
	o.entries = o.entries[:0]
	for i, p := range v.Md.pairs {
		ri := p.rowOn(core.SideNew)
		if ri < 0 {
			continue
		}
		r := v.Md.rows[ri]
		if r.Kind != MdRowBlock || r.Block.Kind != markdown.Heading || r.Block.Level < 2 || r.Block.Level > 3 {
			continue
		}
		from := strconv.Itoa(r.from)
		o.entries = append(o.entries, mdOutlineEntry{text: plainOf(r.Block.Inlines), level: r.Block.Level, pair: i, from: r.from,
			id: "md-outline:" + from, currentID: "md-outline-current:" + from})
	}
	if len(o.clicks) < len(o.entries) {
		o.clicks = make([]widget.Clickable, len(o.entries))
	}
	o.list.Axis = layout.Vertical
}

func (o *mdOutline) sync(v *DiffPane) {
	if !o.synced || o.linesKey != v.Md.linesKey {
		o.synced, o.linesKey = true, v.Md.linesKey
		for i := range o.entries {
			o.entries[i].line = v.mdLineOfPair(o.entries[i].pair)
		}
	}
	o.current = -1
	first := v.Md.list.Position.First
	for i, e := range o.entries {
		if e.line < 0 || e.line > first {
			break
		}
		o.current = i
	}
}

func (v *DiffPane) outlineRail(u *CodeView, gtx layout.Context, sel string, full int) int {
	o := &v.outline
	o.shown, o.empty = false, false
	if v.doc == nil || !u.MdReading().MDOutline() {
		return 0
	}
	if v.TextOK {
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

func (v *DiffPane) layoutOutline(u *CodeView, gtx layout.Context, rail int) {
	o := &v.outline
	o.sync(v)
	for i := range o.entries {
		if o.clicks[i].Clicked(gtx) && o.entries[i].line >= 0 {
			if st := v.doc.st; v.doc.live != nil && st.liveOn() {
				v.doc.press(u, gtx)
				u.Code.jumpTo(u, st, lang.Location{WorktreeID: string(st.Wt), Path: st.Path, Line: o.entries[i].from})
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			pos := &v.Md.list.Position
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
	u.Area("md-outline", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Bottom: 6}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Outline").Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return kit.LayoutList(gtx, &o.list, len(o.entries), func(gtx layout.Context, i int) layout.Dimensions {
					return v.outlineRow(u, gtx, i)
				})
			}),
		)
	})(gtx)
}

func (v *DiffPane) outlineRow(u *CodeView, gtx layout.Context, i int) layout.Dimensions {
	o := &v.outline
	e := o.entries[i]
	c := &o.clicks[i]
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight))
	gtx.Constraints = layout.Exact(size)
	return c.Layout(gtx, kit.Labelled(e.id, func(gtx layout.Context) layout.Dimensions {
		on := i == o.current
		colour, face := theme.TextDim, theme.FontUI
		if e.level > 2 {
			colour = theme.TextDim
		}
		if c.Hovered() {
			colour = theme.Text
		}
		kit.FillRectAt(gtx, image.Rect(0, 0, 1, size.Y), theme.Border)
		if on {
			colour, face = theme.Text, theme.FontUIMedium
			bar := image.Rect(0, 0, gtx.Dp(2), size.Y)
			kit.FillRectAt(gtx, bar, theme.Accent)
			mark := clip.Rect(bar).Push(gtx.Ops)
			semantic.LabelOp(e.currentID).Add(gtx.Ops)
			mark.Pop()
		}
		left := unit.Dp(12)
		if e.level > 2 {
			left = 24
		}
		label := u.Label(face, theme.TextSize, colour, e.text)
		label.MaxLines = 1
		return layout.Inset{Left: left}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, label.Layout)
		})
	}))
}
