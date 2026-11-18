package windowview

import "github.com/ThreeDotsLabs/bento/internal/core"

func ComingOf(n *core.Notice, sp *core.Space) bool {
	if n.Kind != core.CreateKind || n.SpaceID != sp.ID || n.Progress == nil || !n.Progress.Running {
		return false
	}
	for i := range sp.Worktrees {
		if sp.Worktrees[i].Branch == n.Branch {
			return false
		}
	}
	return true
}
