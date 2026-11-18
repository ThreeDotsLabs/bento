package menus

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func LabelledBoxAt(gtx layout.Context, r image.Rectangle, id string) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	kit.LabelledBox(id, Nothing)(gtx)
}
