package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func AgentState(s core.Status) string {
	if s == core.Blocked {
		return "needs you"
	}
	return s.String()
}
