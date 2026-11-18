package uiview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type FactsFold struct {
	Details, CheckAgain widget.Clickable
	Open                bool
}

func StartAgentName(card core.ApprovalCard, row core.ApprovalItem) string {
	if use, ok := card.UseRow(); ok {
		if o, ok := use.PickedOption(); ok && o.Agent != "" {
			return o.Agent
		}
	}
	return kit.CmpOr(row.Param(core.ParamAgentName), string(core.AgentClaude))
}
