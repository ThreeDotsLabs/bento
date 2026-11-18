package shipview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func mcpLimit(it core.ApprovalItem) string {
	return "What " + it.Param(core.MCPParamTool) + " does with these arguments is " + kit.CmpOr(it.Param(core.MCPParamServer), "its server") +
		"'s to say: bento knows only the description above and what is sent"
}
