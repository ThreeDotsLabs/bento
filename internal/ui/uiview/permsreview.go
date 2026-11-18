package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type WaitingUse struct {
	Use      core.MCPServerUse
	Worktree core.ID
	Where    string
}
