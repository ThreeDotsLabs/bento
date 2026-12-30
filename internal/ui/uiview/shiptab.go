package uiview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func ShipTabOpen(card core.ApprovalCard) bool {
	return card.Open() || card.State == core.CardRevising
}

func AndWords(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func ShipStepName(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindNewBranch:
		return "New Branch"
	case core.KindCommit:
		return "Commit"
	case core.KindPush:
		return "Push"
	case core.KindOpenPR:
		return UpperFirst(it.PRWords().PR())
	case core.KindMergeOn:
		return "Merge"
	case core.KindShipReply:
		return "Reply"
	}
	return it.Title
}

func ShipChoice(card core.ApprovalCard) (core.ApprovalItem, bool) {
	if !card.Open() || card.WaitsForCaller() {
		return core.ApprovalItem{}, false
	}
	for _, it := range card.Items {
		if it.Kind.Ships() && !it.Off && it.Problem != "" {
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}
