package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func ShipStepNumbers(card core.ApprovalCard) func(core.ApprovalItem) int {
	return func(it core.ApprovalItem) int { return card.StepNumber(it.ID) }
}
