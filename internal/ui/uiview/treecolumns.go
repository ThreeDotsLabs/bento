package uiview

import (
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	SpaceTileGap unit.Dp = 6

	TreeDotLeft      = theme.Pad
	TreeTileLeft     = TreeDotLeft + theme.Dot + theme.PadSmall
	TreeNameLeft     = TreeTileLeft + kit.SpaceTileSide + SpaceTileGap
	TreeChildDotLeft = TreeTileLeft + kit.SpaceTileSide/2 - theme.Dot/2
	TreeChildNameGap = TreeNameLeft - TreeChildDotLeft - theme.Dot
)

func TreeShift(depth int8, inGroup bool) unit.Dp {
	shift := unit.Dp(depth) * theme.Indent
	if inGroup {
		shift += theme.Indent
	}
	return shift
}
