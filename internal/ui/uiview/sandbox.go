package uiview

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func SbAmber() kit.Colour { return theme.StatusColor(core.Working) }

func SbGreen() kit.Colour { return theme.StatusColor(core.Done) }

type SandboxIcons struct {
	Types   map[core.SandboxType]*widget.Icon
	Options map[sandbox.Option]*widget.Icon
	Check   *widget.Icon
	Cross   *widget.Icon
	Partly  *widget.Icon
	Shield  *widget.Icon
}

func SbIcon(ic *widget.Icon, c color.NRGBA, size unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return kit.DrawIcon(gtx, ic, c)
	}
}

func PresetLabel(n string) string {
	switch n {
	case sandbox.PresetBalanced:
		return "Balanced"
	case sandbox.PresetCustom:
		return "Custom…"
	}
	return n
}
