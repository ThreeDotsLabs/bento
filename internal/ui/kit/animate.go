package kit

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func Tick(gtx layout.Context, period time.Duration, n int) int {
	if n <= 0 {
		return 0
	}
	elapsed := gtx.Now.UnixNano() / int64(period)
	next := time.Unix(0, (elapsed+1)*int64(period))
	gtx.Execute(op.InvalidateCmd{At: next})
	return int(elapsed % int64(n))
}
