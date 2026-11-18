package shipview

import "github.com/ThreeDotsLabs/bento/internal/core"

func StartsFromLink(it core.ApprovalItem) bool {
	return it.Kind == core.KindCreateWorktree && !core.NoAgent(it) && (it.Param("issue") != "" || it.Param("pull_request") != "" || it.Param(core.ParamLink) != "")
}
