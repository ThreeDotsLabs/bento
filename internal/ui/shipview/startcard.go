package shipview

import (
	"encoding/json"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func UseOptions(it core.ApprovalItem) []core.UseOption {
	var out []core.UseOption
	_ = json.Unmarshal([]byte(it.Param(core.UseParamOptions)), &out)
	return out
}

func ReadLine(it core.ApprovalItem) string {
	read := strings.TrimSpace(it.Param(core.ParamRead))
	if read == "" {
		return ""
	}
	who := kit.CmpOr(it.Param(core.ParamAgentName), string(core.AgentClaude))
	if b := it.Param("branch"); b != "" {
		who += " in " + b
	}
	return who + " reads " + read + " on GitHub for this work: code, issues and pull requests, until the worktree is removed. Comments, pushes and merges ask on a card."
}
