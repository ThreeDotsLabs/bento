package kit

import (
	"gioui.org/layout"
	"gioui.org/op"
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

func Defer(gtx layout.Context, c op.CallOp) {
	if on, _ := gtx.Values[PictureKey].(bool); on {
		c.Add(gtx.Ops)
		return
	}
	op.Defer(gtx.Ops, c)
}
