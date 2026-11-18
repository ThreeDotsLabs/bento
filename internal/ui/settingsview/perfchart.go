package settingsview

import "gioui.org/op"

type chartPlot struct {
	Key  string
	Ops  op.Ops
	Plot op.CallOp
}
