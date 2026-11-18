package shipview

import "github.com/ThreeDotsLabs/bento/internal/core"

func startsAgent(it core.ApprovalItem) bool {
	return it.Kind == core.KindCreateWorktree && !core.NoAgent(it)
}
