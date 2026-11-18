package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetSystemDark(dark bool) {
	u.systemDark.Store(dark)
	u.followsAppearance.Store(true)
}

func (u *UI) SetIncreaseContrast(more bool) {
	u.moreContrast.Store(more)
	u.followsContrast.Store(true)
}

func (u *UI) appearanceSetting() string {
	if u.dialog.kind == uiview.DialogSettings && u.Settings.Appearance.Value != "" {
		return u.Settings.Appearance.Value
	}
	return u.state.Settings.Appearance
}

func (u *UI) syncAppearance() {
	if more := u.moreContrast.Load(); more != theme.MoreContrast() && u.followsContrast.Load() {
		theme.SetContrast(more)
		u.Th.Refresh()
	}
	if !u.followsAppearance.Load() {
		return
	}
	mode := theme.Resolve(u.appearanceSetting(), u.systemDark.Load())
	if mode == theme.Current() {
		return
	}
	theme.Set(mode)
	u.Th.Refresh()
}

func (u *UI) uiFontSetting() string {
	if u.dialog.kind == uiview.DialogSettings && u.Settings.UiFont.Value != "" {
		return u.Settings.UiFont.Value
	}
	return u.state.Settings.UIFont
}

func (u *UI) syncUIFont() {
	if u.fontPinned {
		return
	}
	if tf := theme.UIFamily(u.uiFontSetting()); tf != theme.CurrentUI() {
		theme.SetUI(tf)
	}
}

func (u *UI) UiFontRadios(gtx layout.Context) layout.Dimensions {
	e := &u.Settings.UiFont
	var children []layout.FlexChild
	for i, tf := range theme.UIFamilies {
		if i > 0 {
			children = append(children, kit.Hspace(18))
		}
		name := string(tf)
		children = append(children, layout.Rigid(u.Radio("settings:ui-font:"+strings.ToLower(strings.ReplaceAll(name, " ", "-")), e, name, name)))
	}
	dims := layout.Flex{}.Layout(gtx, children...)
	if theme.UIFamily(u.uiFontSetting()) != theme.CurrentUI() {
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

var appearanceOrder = []string{core.AppearanceAuto, core.AppearanceLight, core.AppearanceDark}

func (u *UI) cycleAppearance() {
	cur := settingsview.AppearanceKey(u.state.Settings.Appearance)
	next := appearanceOrder[0]
	for i, m := range appearanceOrder {
		if m == cur {
			next = appearanceOrder[(i+1)%len(appearanceOrder)]
		}
	}
	u.sink.Push(core.SetAppearance{Mode: next})
}

func (u *UI) PickAppearance(mode string) { u.pickedAppearance.Store(&mode) }

func (u *UI) takePickedAppearance() {
	if m := u.pickedAppearance.Swap(nil); m != nil {
		u.sink.Push(core.SetAppearance{Mode: *m})
	}
}

func (u *UI) AppearanceTiles(gtx layout.Context) layout.Dimensions {
	e := &u.Settings.Appearance
	tile := func(key, name string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return e.Layout(gtx, key, kit.LabelledBox("settings:appearance:"+key, func(gtx layout.Context) layout.Dimensions {
				on := e.Value == key
				semantic.SelectedOp(on).Add(gtx.Ops)
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.appearanceTile(gtx, key, on) }),
					kit.Vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						c := theme.TextDim
						if on {
							c = theme.Text
						}
						return u.Label(theme.FontUI, theme.TextSizeNote, c, name).Layout(gtx)
					}),
				)
			}))
		})
	}
	dims := layout.Flex{}.Layout(gtx,
		tile(core.AppearanceAuto, "Auto"), kit.Hspace(8),
		tile(core.AppearanceLight, "Light"), kit.Hspace(8),
		tile(core.AppearanceDark, "Dark"),
	)
	if u.followsAppearance.Load() && theme.Resolve(u.appearanceSetting(), u.systemDark.Load()) != theme.Current() {
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (u *UI) appearanceTile(gtx layout.Context, key string, on bool) layout.Dimensions {
	size := image.Pt(gtx.Dp(74), gtx.Dp(48))
	ring := gtx.Dp(4)
	outer := size.Add(image.Pt(2*ring, 2*ring))
	radius := gtx.Dp(6)
	if on {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: outer}.Inset(gtx.Dp(1)), radius+ring-gtx.Dp(1), float32(gtx.Dp(2)), theme.TextDim)
	}
	off := op.Offset(image.Pt(ring, ring)).Push(gtx.Ops)
	shape := clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops)
	switch key {
	case core.AppearanceLight:
		miniWindow(gtx, size, theme.PreviewOf(theme.Light))
	case core.AppearanceDark:
		miniWindow(gtx, size, theme.PreviewOf(theme.Dark))
	default:
		miniWindow(gtx, size, theme.PreviewOf(theme.Light))
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(float32(size.X), 0))
		p.LineTo(f32.Pt(float32(size.X), float32(size.Y)))
		p.LineTo(f32.Pt(0, float32(size.Y)))
		p.Close()
		half := clip.Outline{Path: p.End()}.Op().Push(gtx.Ops)
		miniWindow(gtx, size, theme.PreviewOf(theme.Dark))
		half.Pop()
	}
	shape.Pop()
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, radius, 1, theme.BorderLight)
	off.Pop()
	return layout.Dimensions{Size: outer}
}

func miniWindow(gtx layout.Context, size image.Point, p theme.Preview) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	bar := func(y int, c color.NRGBA) {
		kit.FillRoundRectAt(gtx, image.Rect(dp(8), y, dp(38), y+dp(5)), c, dp(3))
	}
	kit.FillRect(gtx, size, p.Bg)
	bar(dp(9), p.Accent)
	bar(dp(19), p.TextFaint)
	bar(dp(29), p.TextFaint)
}

func (u *UI) TerminalModeNow() theme.Mode {
	setting := u.state.Settings.TerminalColours
	if u.dialog.kind == uiview.DialogSettings && u.Settings.TermColours.Value != "" {
		setting = u.Settings.TermColours.Value
	}
	if setting == core.TerminalColoursDark {
		return theme.Dark
	}
	return theme.Current()
}

func (u *UI) TerminalMode() theme.Mode { return u.TerminalModeNow() }
