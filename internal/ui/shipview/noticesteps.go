package shipview

import "github.com/ThreeDotsLabs/bento/internal/core"

func StepStateName(s core.StepState) string {
	switch s {
	case core.StepNow:
		return "now"
	case core.StepWaitsForYou:
		return "waits"
	case core.StepDone:
		return "done"
	case core.StepFailed:
		return "failed"
	}
	return "todo"
}
