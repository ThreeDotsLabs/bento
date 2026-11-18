package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func WithRasterScale(gtx layout.Context, s float32) layout.Context {
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[kit.RasterScaleKey] = s
	gtx.Values = v
	return gtx
}
