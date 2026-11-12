package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type part struct {
	ops    op.Ops
	failed bool
	card   crashCard
}

func (u *UI) contain(gtx layout.Context, name string, w layout.Widget) layout.Dimensions {
	dims, ok := u.part(gtx, name, w)
	if ok {
		return dims
	}
	if gtx.Constraints.Min == gtx.Constraints.Max {
		return u.layoutCrashCard(gtx, name, &u.parts[name].card)
	}
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight))
	gtx.Constraints.Max = gtx.Constraints.Min
	msg := "bento couldn't draw " + name + ". The rest of the window works."
	if path := u.rec.Path(); path != "" {
		msg += " The details are in " + path + "."
	}
	return u.area("broken:"+name, func(gtx layout.Context) layout.Dimensions {
		u.emptyHint(gtx, msg)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})(gtx)
}

func (u *UI) containOver(gtx layout.Context, name string, draw func(layout.Context), drop func()) {
	_, ok := u.part(gtx, name, func(gtx layout.Context) layout.Dimensions {
		draw(gtx)
		return layout.Dimensions{}
	})
	if !ok && drop != nil {
		drop()
	}
}

func (u *UI) part(gtx layout.Context, name string, w layout.Widget) (layout.Dimensions, bool) {
	p := u.parts[name]
	if p == nil {
		if u.parts == nil {
			u.parts = map[string]*part{}
		}
		p = &part{}
		u.parts[name] = p
	}
	if u.loud {
		p.ops.Reset()
		pgtx := gtx
		pgtx.Ops = &p.ops
		m := op.Record(&p.ops)
		dims := w(pgtx)
		m.Stop().Add(gtx.Ops)
		return dims, true
	}
	dims, call, rep, ok := p.draw(gtx, u.rec, "drawing "+name, w)
	if !ok && !p.failed {
		first := rep
		dims, call, rep, ok = p.draw(gtx, u.rec, "drawing "+name+" again", w)
		if ok && first.Times == 1 {
			u.sink.Push(u.recoveredNotice(name, first))
		}
	}
	if !ok {
		p.card.failed(rep, p.failed)
		p.failed = true
		p.ops.Reset()
		return layout.Dimensions{}, false
	}
	p.failed = false
	call.Add(gtx.Ops)
	return dims, true
}

func (p *part) draw(gtx layout.Context, rec *crash.Recorder, where string, w layout.Widget) (dims layout.Dimensions, call op.CallOp, rep crash.Report, ok bool) {
	p.ops.Reset()
	gtx.Ops = &p.ops
	rep, ok = rec.Catch(where, func() {
		m := op.Record(&p.ops)
		dims = w(gtx)
		call = m.Stop()
	})
	return dims, call, rep, ok
}
