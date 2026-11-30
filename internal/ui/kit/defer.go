package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

const PictureKey = "bento.picture"

func InPicture(gtx layout.Context) layout.Context {
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[PictureKey] = true
	gtx.Values = v
	return gtx
}

var OverlayPress = new(int)

func Defer(gtx layout.Context, c op.CallOp) {
	if on, _ := gtx.Values[PictureKey].(bool); on {
		c.Add(gtx.Ops)
		return
	}
	m := op.Record(gtx.Ops)
	c.Add(gtx.Ops)
	far := 1 << 20
	clipped := clip.Rect{Min: image.Pt(-far, -far), Max: image.Pt(far, far)}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, OverlayPress)
	pass.Pop()
	clipped.Pop()
	op.Defer(gtx.Ops, m.Stop())
}
