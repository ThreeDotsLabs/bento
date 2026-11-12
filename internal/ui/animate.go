package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func tick(gtx layout.Context, period time.Duration, n int) int {
	if n <= 0 {
		return 0
	}
	elapsed := gtx.Now.UnixNano() / int64(period)
	next := time.Unix(0, (elapsed+1)*int64(period))
	gtx.Execute(op.InvalidateCmd{At: next})
	return int(elapsed % int64(n))
}

func blink(gtx layout.Context, since time.Time) bool {
	const period = 530 * time.Millisecond
	n := max(gtx.Now.Sub(since), 0) / period
	gtx.Execute(op.InvalidateCmd{At: since.Add((n + 1) * period)})
	return n%2 == 0
}
