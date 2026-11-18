package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func RowLabel(card core.ApprovalCard, it core.ApprovalItem) string {
	return "card:" + string(card.Caller) + ":row:" + string(it.ID)
}
