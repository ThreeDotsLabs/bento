package uiview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const PromptOneEach unit.Dp = 360

const PromptIndent unit.Dp = 23

func (p *PromptDraw) MuchShown() (much core.ReadMuch, ok bool) {
	if p.A.Ref.Kind != core.AskRead || len(p.Group) > 0 {
		return "", false
	}
	ms := p.Muchs()
	switch {
	case p.W.MuchPointed >= 0 && p.W.MuchPointed < len(ms):
		return ms[p.W.MuchPointed], true
	case p.Keys && p.St.OnMuch:
		return p.Much, true
	}
	return "", false
}

type FlowItem struct {
	W    layout.Widget
	End  bool
	drop bool
}

func Flow(gtx layout.Context, gap, rowGap int, oneEach bool, items []FlowItem) layout.Dimensions {
	maxW := gtx.Constraints.Max.X
	type placed struct {
		call op.CallOp
		size image.Point
		it   FlowItem
	}
	var left, end []placed
	for _, it := range items {
		m := op.Record(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Constraints{Max: image.Pt(maxW, gtx.Constraints.Max.Y)}
		dims := it.W(cg)
		p := placed{call: m.Stop(), size: dims.Size, it: it}
		if it.End {
			end = append(end, p)
		} else {
			left = append(left, p)
		}
	}
	var rows [][]placed
	var cur []placed
	x := 0
	for _, p := range left {
		if len(cur) > 0 && (oneEach || x+gap+p.size.X > maxW) {
			rows, cur, x = append(rows, cur), nil, 0
		}
		if len(cur) > 0 {
			x += gap
		}
		cur, x = append(cur, p), x+p.size.X
	}
	endW := func(ps []placed) int {
		w := 0
		for i, p := range ps {
			if i > 0 {
				w += gap
			}
			w += p.size.X
		}
		return w
	}
	if !oneEach && len(cur) > 0 && x+gap+endW(end) > maxW {
		kept := end[:0:0]
		for _, p := range end {
			if !p.it.drop {
				kept = append(kept, p)
			}
		}
		end = kept
	}
	switch {
	case len(end) == 0:
	case oneEach:
		rows = append(rows, cur)
		cur = nil
		for _, p := range end {
			rows = append(rows, []placed{p})
		}
	case len(cur) > 0 && x+gap+endW(end) <= maxW:
		cur = append(cur, end...)
	default:
		if len(cur) > 0 {
			rows = append(rows, cur)
		}
		cur = end
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	y, w := 0, 0
	for ri, row := range rows {
		if ri > 0 {
			y += rowGap
		}
		h := 0
		for _, p := range row {
			h = max(h, p.size.Y)
		}
		at := 0
		var tail []placed
		for i, p := range row {
			if p.it.End {
				tail = row[i:]
				row = row[:i]
				break
			}
		}
		for i, p := range row {
			if i > 0 {
				at += gap
			}
			st := op.Offset(image.Pt(at, y+(h-p.size.Y)/2)).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			st.Pop()
			at += p.size.X
		}
		w = max(w, at)
		if len(tail) > 0 {
			at = max(maxW-endW(tail), at)
			for i, p := range tail {
				if i > 0 {
					at += gap
				}
				st := op.Offset(image.Pt(at, y+(h-p.size.Y)/2)).Push(gtx.Ops)
				p.call.Add(gtx.Ops)
				st.Pop()
				at += p.size.X
			}
			w = max(w, at)
		}
		y += h
	}
	return layout.Dimensions{Size: image.Pt(max(w, gtx.Constraints.Min.X), y)}
}
