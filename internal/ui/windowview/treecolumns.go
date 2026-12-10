package windowview

import (
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	spaceTileGap     = uiview.SpaceTileGap
	treeDotLeft      = uiview.TreeDotLeft
	treeTileLeft     = uiview.TreeTileLeft
	treeNameLeft     = uiview.TreeNameLeft
	treeChildDotLeft = uiview.TreeChildDotLeft
	treeChildNameGap = uiview.TreeChildNameGap
)

func treeShift(r uiview.TreeRow) unit.Dp { return uiview.TreeShift(r.Depth, r.InGroup) }
