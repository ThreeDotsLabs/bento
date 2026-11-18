package uiview

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func Blink(gtx layout.Context, since time.Time) bool {
	const period = 530 * time.Millisecond
	n := max(gtx.Now.Sub(since), 0) / period
	gtx.Execute(op.InvalidateCmd{At: since.Add((n + 1) * period)})
	return n%2 == 0
}
