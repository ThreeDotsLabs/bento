package windowview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func blockUrgency(pane core.Pane, k core.BlockKind) int8 {
	if _, ok := pane.BlockOf(k); !ok {
		return 0
	}
	return uiview.SlotBlocks
}
