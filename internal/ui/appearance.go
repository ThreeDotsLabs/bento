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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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
	if u.dialog.kind == dialogSettings && u.settings.appearance.Value != "" {
		return u.settings.appearance.Value
	}
	return u.state.Settings.Appearance
}

func (u *UI) syncAppearance() {
	if more := u.moreContrast.Load(); more != theme.MoreContrast() && u.followsContrast.Load() {
		theme.SetContrast(more)
		u.th.Refresh()
	}
	if !u.followsAppearance.Load() {
		return
	}
	mode := theme.Resolve(u.appearanceSetting(), u.systemDark.Load())
	if mode == theme.Current() {
		return
	}
	theme.Set(mode)
	u.th.Refresh()
}

func (u *UI) uiFontSetting() string {
	if u.dialog.kind == dialogSettings && u.settings.uiFont.Value != "" {
		return u.settings.uiFont.Value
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

func (u *UI) uiFontRadios(gtx layout.Context) layout.Dimensions {
	e := &u.settings.uiFont
	var children []layout.FlexChild
	for i, tf := range theme.UIFamilies {
		if i > 0 {
			children = append(children, hspace(18))
		}
		name := string(tf)
		children = append(children, layout.Rigid(u.radio("settings:ui-font:"+strings.ToLower(strings.ReplaceAll(name, " ", "-")), e, name, name)))
	}
	dims := layout.Flex{}.Layout(gtx, children...)
	if theme.UIFamily(u.uiFontSetting()) != theme.CurrentUI() {
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func appearanceKey(saved string) string {
	if saved == "" {
		return core.AppearanceAuto
	}
	return saved
}

func terminalColoursKey(saved string) string {
	if saved == "" {
		return core.TerminalColoursMatch
	}
	return saved
}

var appearanceOrder = []string{core.AppearanceAuto, core.AppearanceLight, core.AppearanceDark}

func (u *UI) cycleAppearance() {
	cur := appearanceKey(u.state.Settings.Appearance)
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

func (u *UI) appearanceTiles(gtx layout.Context) layout.Dimensions {
	e := &u.settings.appearance
	tile := func(key, name string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return e.Layout(gtx, key, labelledBox("settings:appearance:"+key, func(gtx layout.Context) layout.Dimensions {
				on := e.Value == key
				semantic.SelectedOp(on).Add(gtx.Ops)
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.appearanceTile(gtx, key, on) }),
					vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						f, c := theme.FontUI, theme.TextDim
						if on {
							f, c = theme.FontUIBold, theme.Text
						}
						return u.label(f, theme.TextSize, c, name).Layout(gtx)
					}),
				)
			}))
		})
	}
	dims := layout.Flex{}.Layout(gtx,
		tile(core.AppearanceAuto, "Auto"), hspace(18),
		tile(core.AppearanceLight, "Light"), hspace(18),
		tile(core.AppearanceDark, "Dark"),
	)
	if u.followsAppearance.Load() && theme.Resolve(u.appearanceSetting(), u.systemDark.Load()) != theme.Current() {
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (u *UI) appearanceTile(gtx layout.Context, key string, on bool) layout.Dimensions {
	size := image.Pt(gtx.Dp(120), gtx.Dp(76))
	ring := gtx.Dp(4)
	outer := size.Add(image.Pt(2*ring, 2*ring))
	radius := gtx.Dp(6)
	if on {
		u.strokes.rrect(gtx, image.Rectangle{Max: outer}.Inset(gtx.Dp(1)), radius+ring-gtx.Dp(1), float32(gtx.Dp(2)), theme.Accent)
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
	u.strokes.rrect(gtx, image.Rectangle{Max: size}, radius, 1, theme.BorderLight)
	off.Pop()
	return layout.Dimensions{Size: outer}
}

func miniWindow(gtx layout.Context, size image.Point, p theme.Preview) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	bar := func(x, y, w int, c color.NRGBA) {
		r := image.Rect(x, y, x+w, y+dp(4))
		fillRoundRectAt(gtx, r, c, dp(2))
	}
	fillRect(gtx, size, p.Bg)
	fillRectAt(gtx, image.Rect(0, 0, size.X, dp(12)), p.Surface)
	fillRectAt(gtx, image.Rect(0, dp(12), size.X, dp(13)), p.Border)
	fillRectAt(gtx, image.Rect(0, dp(13), dp(34), size.Y), p.Surface)
	fillRectAt(gtx, image.Rect(dp(34), dp(13), dp(35), size.Y), p.Border)
	bar(dp(5), dp(19), dp(24), p.Selected)
	bar(dp(5), dp(27), dp(24), p.Border)
	bar(dp(5), dp(35), dp(24), p.Border)
	bar(dp(42), dp(20), size.X-dp(50), p.TextDim)
	bar(dp(42), dp(28), dp(40), p.Accent)
	bar(dp(42), dp(36), size.X-dp(62), p.TextFaint)
}

func (u *UI) terminalMode() theme.Mode {
	setting := u.state.Settings.TerminalColours
	if u.dialog.kind == dialogSettings && u.settings.termColours.Value != "" {
		setting = u.settings.termColours.Value
	}
	if setting == core.TerminalColoursDark {
		return theme.Dark
	}
	return theme.Current()
}

func (u *UI) TerminalMode() theme.Mode { return u.terminalMode() }
