package windowview

import (
	"image"
	"image/color"
	"math"
	"sync"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovPillH       unit.Dp = 28
	ovPillPad     unit.Dp = 4
	ovInnerH              = ovPillH - 2*ovPillPad
	ovStepW       unit.Dp = 24
	ovInnerRoom   unit.Dp = 8
	ovSizeWordGap unit.Dp = 8
	ovCapGap      unit.Dp = 8
)

func ovPillFill(over, held, open bool) color.NRGBA {
	switch {
	case open:
		return theme.Selected
	case held || over:
		return kit.ToolFill(false, held)
	}
	return kit.BarCapsuleFill()
}

func ovPill(gtx layout.Context, left, right int, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	return kit.CapsuleAt(gtx, ovPillH, 0, left, right, fill, content)
}

func ovPillShape(_ layout.Context, size image.Point) (image.Rectangle, int) {
	return image.Rectangle{Max: size}, size.Y / 2
}

func ovGapBefore(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	if dims.Size.X == 0 {
		return layout.Dimensions{}
	}
	gap := gtx.Dp(kit.BarGap)
	t := op.Offset(image.Pt(gap, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	dims.Size.X += gap
	return dims
}

func (u *WindowView) barPopUp(gtx layout.Context, c *widget.Clickable, m *menus.Menu, id, words string) layout.Dimensions {
	m.AboutShape = ovPillShape
	return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(ovPillH)
			l := u.Label(theme.FontUI, theme.TextSize, theme.Text, words)
			ink, chev := kit.InkOf(gtx, l), chevronInk()
			left, right := kit.InkPads(gtx.Dp(kit.CapsuleInkRoom), ink.Left, (1-chev.MaxX)*float32(gtx.Dp(theme.IconChevron)))
			fill := ovPillFill(c.Hovered(), u.Held(c, id), m.IsOpen())
			return ovPill(gtx, left, right, fill, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.OnXMiddle(gtx, l, h) }),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.LabelBox(gtx, PopupChevron, func(gtx layout.Context) layout.Dimensions {
							return ovIcon(gtx, u.Icons().Dropdown, chev, theme.IconChevron, theme.TextDim)
						})
					}),
				)
			})
		}))
	})
}

func (v *OverviewView) sizeButton(u *WindowView, gtx layout.Context, c *widget.Clickable, id string, on bool, content layout.Widget) layout.Dimensions {
	return u.Ringed(gtx, c, kit.RingButton, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(on).Add(gtx.Ops)
			m := op.Record(gtx.Ops)
			dims := content(gtx)
			call := m.Stop()
			kit.CapsuleButtonFace(gtx, dims.Size, on, c.Hovered(), u.Held(c, id))
			call.Add(gtx.Ops)
			return dims
		}))
	})
}

func ovInkCentred(gtx layout.Context, l material.LabelStyle, w, h int, words layout.Widget) layout.Dimensions {
	ink := kit.InkOf(gtx, l)
	x := int(math.Round(float64(float32(w)/2 - (ink.Left+ink.End)/2)))
	t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	dims := kit.OnXMiddleOf(gtx, l, h, words)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(w, h), Baseline: dims.Baseline}
}

func ovInkMiddled(gtx layout.Context, l material.LabelStyle, w, h int, words layout.Widget) layout.Dimensions {
	ink := kit.InkOf(gtx, l)
	dy := int(math.Round(float64((ink.Above - ink.Below - ink.XHeight) / 2)))
	t := op.Offset(image.Pt(0, dy)).Push(gtx.Ops)
	dims := ovInkCentred(gtx, l, w, h, words)
	t.Pop()
	dims.Baseline -= dy
	return dims
}

func ovInkWide(gtx layout.Context, l material.LabelStyle, room int) int {
	ink := kit.InkOf(gtx, l)
	return 2*room + int(math.Round(float64(ink.End-ink.Left)))
}

func (v *OverviewView) closeButton(u *WindowView, gtx layout.Context, key bool) layout.Dimensions {
	const id = "overview:close"
	return u.ButtonTip(gtx, id, "Close the Overview", &v.closeBtn, keymap.ToggleOverview, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		c := &v.closeBtn.Clickable
		return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
				h := gtx.Dp(ovPillH)
				l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "Close")
				ink := kit.InkOf(gtx, l)
				left, right := kit.InkPads(gtx.Dp(kit.CapsuleInkRoom), ink.Left, ink.Width-ink.End)
				var keycap op.CallOp
				var capSize image.Point
				gap := gtx.Dp(ovCapGap) - int(math.Round(float64(ink.Width-ink.End)))
				withKey := key && !u.OverviewInside()
				if withKey {
					cgtx := gtx
					cgtx.Constraints.Min = image.Point{}
					m := op.Record(gtx.Ops)
					capSize = u.Keycap(cgtx, "Esc").Size
					keycap = m.Stop()
					bare := right
					right = (h - capSize.Y) / 2
					v.closeKeyPx = gap + capSize.X + right - bare
				}
				fill := ovPillFill(c.Hovered(), u.Held(c, id), false)
				return ovPill(gtx, left, right, fill, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.OnXMiddle(gtx, l, h) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !withKey {
								return layout.Dimensions{}
							}
							t := op.Offset(image.Pt(gap, (h-capSize.Y)/2)).Push(gtx.Ops)
							keycap.Add(gtx.Ops)
							t.Pop()
							return layout.Dimensions{Size: image.Pt(gap+capSize.X, h)}
						}),
					)
				})
			}))
		})
	})
}

func (v *OverviewView) recentButton(u *WindowView, gtx layout.Context) layout.Dimensions {
	return u.ButtonTip(gtx, "overview:recent", "Recent", &v.clockBtn, keymap.OverviewRecent, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		gtx = kit.InCapsule(gtx, gtx.Dp(ovPillH)/2, 0)
		return u.IconButton(gtx, &v.clockBtn.Clickable, "overview:recent", u.Icons().History, u.OverviewRecentOpen(), ovPillH)
	})
}

var (
	chevronInk = sync.OnceValue(func() kit.InkRect { return kit.NewInkIcon(icons.NavigationExpandMore).Ink })
	bellInk    = sync.OnceValue(func() kit.InkRect { return kit.NewInkIcon(icons.SocialNotificationsNone).Ink })
)

func ovIcon(gtx layout.Context, ic *widget.Icon, ink kit.InkRect, side unit.Dp, c color.NRGBA) layout.Dimensions {
	s := gtx.Dp(side)
	dy := -int(math.Round(float64(((ink.MinY+ink.MaxY)/2 - 0.5) * float32(s))))
	t := op.Offset(image.Pt(0, dy)).Push(gtx.Ops)
	kit.SmallIconColour(gtx, ic, side, c)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(s, s)}
}

func promptInkLeft(gtx layout.Context, side unit.Dp) float32 {
	s := float32(gtx.Dp(side)) / 12
	w := float32(max(gtx.Dp(1), 1)) * 1.3
	return 2*s - w/2
}
