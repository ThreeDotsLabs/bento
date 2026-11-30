package cpu

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CPU struct {
	*kit.Kit
	Host
	heatRankedBuf []perf.HeatRank
	cpuRowsTag    int
	cpuScrollRest float32
	cpuOver       bool
	cpuOrder      []string
}

type Host interface {
	ClosePopup()
	CountUse(f func(*reportpb.Usage))
	DotSized(gtx layout.Context, s core.Status, none bool, size unit.Dp) layout.Dimensions
	Escape()
	Home() string
	Modal() string
	Perf() *perf.Sampler
	PopupList() *uiview.PopupList
	PushCmd(cmd core.Command)
	SetPopupList(l uiview.PopupList)
	ShowCPUUse(terminal string)
	State() *core.State
}
