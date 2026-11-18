package kit

import (
	"time"

	"gioui.org/layout"
)

const HeldWait = 100 * time.Millisecond

func SemanticArea(gtx layout.Context, id string) {
	Labelled(id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
}
