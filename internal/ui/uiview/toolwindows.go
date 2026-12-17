package uiview

import (
	"image/color"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type StripGlyph func(icons *kit.IconSet, gtx layout.Context, c color.NRGBA) layout.Dimensions

type ToolWindowID uint8

const (
	TwNone ToolWindowID = iota
	TwSpaces
	TwAgents
	TwCommit
	TwBranch
	TwPulls
	TwFind
	TwFiles
	TwConcierge
	TwCompose
	TwTerminal
	TwCount
)
