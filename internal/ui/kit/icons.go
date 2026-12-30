package kit

import (
	"image"
	"image/color"
	"math"
	"sync"

	"golang.org/x/exp/shiny/iconvg"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"golang.org/x/image/math/f32"

	gf32 "gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var IconVariants = struct {
	sync.Mutex
	m map[IconVariant]*widget.Icon
}{m: map[IconVariant]*widget.Icon{}}

type IconVariant struct {
	Icon   *widget.Icon
	Px     int
	Colour color.NRGBA
}

const IconVariantsMax = 1024

var IconReplacement func(ic *widget.Icon) []byte

var replaced sync.Map

func Drawn(ic *widget.Icon) *widget.Icon {
	if IconReplacement == nil {
		return ic
	}
	if d, ok := replaced.Load(ic); ok {
		return d.(*widget.Icon)
	}
	d := ic
	if data := IconReplacement(ic); data != nil {
		r, err := widget.NewIcon(data)
		if err != nil {
			panic(err)
		}
		d = r
	}
	replaced.Store(ic, d)
	return d
}

func DrawIcon(gtx layout.Context, ic *widget.Icon, c color.NRGBA) layout.Dimensions {
	ic = Drawn(ic)
	px := gtx.Constraints.Min.X
	if px == 0 {
		px = gtx.Dp(24)
	}
	px = gtx.Constraints.Constrain(image.Pt(px, px)).X
	if s := RasterScaleOf(gtx); s > 1 && px > 0 {
		big := int(math.Ceil(float64(float32(px) * s)))
		defer op.Affine(gf32.Affine2D{}.Scale(gf32.Point{}, gf32.Pt(float32(px)/float32(big), float32(px)/float32(big)))).Push(gtx.Ops).Pop()
		bgtx := gtx
		bgtx.Constraints = layout.Exact(image.Pt(big, big))
		VariantOf(ic, big, c).Layout(bgtx, c)
		return layout.Dimensions{Size: image.Pt(px, px)}
	}
	return VariantOf(ic, px, c).Layout(gtx, c)
}

const RasterScaleKey = "bento.rasterScale"

func RasterScaleOf(gtx layout.Context) float32 {
	if s, ok := gtx.Values[RasterScaleKey].(float32); ok && s > 0 {
		return s
	}
	return 1
}

func VariantOf(ic *widget.Icon, px int, c color.NRGBA) *widget.Icon {
	k := IconVariant{Icon: ic, Px: px, Colour: c}
	IconVariants.Lock()
	v, ok := IconVariants.m[k]
	if !ok {
		if len(IconVariants.m) >= IconVariantsMax {
			clear(IconVariants.m)
		}
		cp := *ic
		v = &cp
		IconVariants.m[k] = v
	}
	IconVariants.Unlock()
	return v
}

func (u *Kit) IconButton(gtx layout.Context, c *widget.Clickable, id string, ic *widget.Icon, active bool, size unit.Dp) layout.Dimensions {
	return u.GlyphButton(gtx, c, id, func(gtx layout.Context, c color.NRGBA) layout.Dimensions {
		return DrawIcon(gtx, ic, c)
	}, active, size)
}

func (u *Kit) GlyphButton(gtx layout.Context, c *widget.Clickable, id string, draw func(layout.Context, color.NRGBA) layout.Dimensions, active bool, size unit.Dp) layout.Dimensions {
	return u.Ringed(gtx, c, ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return u.glyphFace(gtx, c, id, draw, active, size, false)
	})
}

func (u *Kit) WordIconButton(gtx layout.Context, c *widget.Clickable, id string, ic *widget.Icon, word string, active bool, size unit.Dp) layout.Dimensions {
	return u.Ringed(gtx, c, ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
			held := !active && u.Held(c, id)
			colour := theme.TextDim
			if active {
				colour = theme.Accent
			}
			gtx.Constraints.Min = image.Point{}
			face := func(gtx layout.Context) layout.Dimensions {
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 6, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							s := gtx.Dp(theme.IconToolbar)
							gtx.Constraints = layout.Exact(image.Pt(s, s))
							return DrawIcon(gtx, ic, colour)
						}),
						Hspace(5),
						layout.Rigid(LabelledBox(id+":word", u.Label(theme.FontUIMedium, theme.TextSizeSmall, colour, word).Layout)),
					)
				})
				call := m.Stop()
				h := max(gtx.Dp(size), dims.Size.Y)
				off := op.Offset(image.Pt(0, (h-dims.Size.Y)/2)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				off.Pop()
				return layout.Dimensions{Size: image.Pt(dims.Size.X, h)}
			}
			return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				switch {
				case active:
					FillRoundRect(gtx, size, OnFill(), ButtonRadius(gtx))
				case held || c.Hovered():
					FillRoundRect(gtx, size, ToolFill(false, held), ButtonRadius(gtx))
				}
				return layout.Dimensions{Size: size}
			}, face)
		}))
	})
}

func (u *Kit) RailButton(gtx layout.Context, c *widget.Clickable, id string, draw func(layout.Context, color.NRGBA) layout.Dimensions, lit bool) layout.Dimensions {
	return u.Ringed(gtx, c, ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return u.glyphFace(gtx, c, id, draw, lit, theme.RailButton, true)
	})
}

func railLitFill() color.NRGBA {
	return theme.Mix(theme.Surface, theme.Accent, 0.16)
}

func (u *Kit) glyphFace(gtx layout.Context, c *widget.Clickable, id string, draw func(layout.Context, color.NRGBA) layout.Dimensions, active bool, size unit.Dp, rail bool) layout.Dimensions {
	return c.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		held := !active && u.Held(c, id)
		ground, glyph := unit.Dp(28), unit.Dp(18)
		if rail {
			glyph, ground = theme.IconStrip, theme.RailGround
		}
		switch {
		case active:
			in := max((px-gtx.Dp(ground))/2, 0)
			fill := OnFill()
			if rail {
				fill = railLitFill()
			}
			FillRoundRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Max}.Inset(in), fill, onCorner(gtx, ground, rail))
		case held || c.Hovered():
			FillRoundRect(gtx, gtx.Constraints.Max, ToolFill(false, held), ButtonRadius(gtx))
		}
		colour := theme.TextDim
		if active {
			colour = theme.Accent
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			s := gtx.Dp(theme.IconToolbar)
			if size >= 32 {
				s = gtx.Dp(glyph)
			}
			gtx.Constraints = layout.Exact(image.Pt(s, s))
			return draw(gtx, colour)
		})
	}))
}

func onCorner(gtx layout.Context, ground unit.Dp, rail bool) int {
	if _, nested := gtx.Values[nestedCornerKey]; nested && !rail {
		return ButtonCorner(gtx, gtx.Dp(ground))
	}
	return gtx.Dp(ground * 7 / 30)
}

type IconSet struct {
	Add, Settings, Spaces, Agents, Group, Sort, Branch, Close                      *widget.Icon
	Overview                                                                       *widget.Icon
	Expanded, Collapsed, Dropdown                                                  *widget.Icon
	EyeOff                                                                         *widget.Icon
	Commit, Refresh, Undo, Eye, ExpandAll, CollapseAll, File, Folder               *widget.Icon
	Wrap                                                                           *widget.Icon
	SideBySide, Unified, Up, Down, History, Checked, Unchecked, Mixed              *widget.Icon
	Edit                                                                           *widget.Icon
	Beside                                                                         *widget.Icon
	Pr, Account, CheckOK, CheckFail, CheckPending, OpenExternal, Back, Comment     *widget.Icon
	Todo                                                                           *widget.Icon
	RadioOn                                                                        *widget.Icon
	Info, Send, Copies, Lock, Link, Image, Trash, Space, Vendored, Moved, Snapshot *widget.Icon
	Generated                                                                      *widget.Icon
	More                                                                           *widget.Icon
	Hide                                                                           *widget.Icon
	Minus                                                                          *widget.Icon
	Pin                                                                            *widget.Icon
	Bell, BellPaused                                                               *widget.Icon
	Keyboard                                                                       *widget.Icon
	Search                                                                         *widget.Icon
	Filter                                                                         *widget.Icon
	Locate                                                                         *widget.Icon
	Compare, Tick                                                                  *widget.Icon
	Merge                                                                          *widget.Icon
	Uncommitted                                                                    *widget.Icon
	NavBack, NavForward                                                            *widget.Icon
	Speed, Trend                                                                   *widget.Icon
	MdSource, MdLive, MdRendered                                                   *widget.Icon
	Outline, LineWidth                                                             *widget.Icon
	Stack, Play, Stop, Pause, Restart, Logs                                        *widget.Icon
	Bolt, OnMac                                                                    *widget.Icon
	Held                                                                           *widget.Icon
	SoundOn, SoundOff, Headphones                                                  *widget.Icon
	Server                                                                         *widget.Icon
	ThisMac                                                                        *widget.Icon
	Page, Database, Plug                                                           *widget.Icon
	Open                                                                           *widget.Icon
	Feedback                                                                       *widget.Icon
}

func NewIconSet() IconSet {
	return IconSet{
		Add:        MustIcon(icons.ContentAdd),
		Overview:   MustIcon(icons.ActionViewModule),
		Pin:        MustIcon(icons.MapsPlace),
		Speed:      MustIcon(SpeedometerIcon()),
		Trend:      MustIcon(icons.ActionTrendingUp),
		Server:     MustIcon(icons.ActionDNS),
		ThisMac:    MustIcon(icons.HardwareLaptopMac),
		Page:       MustIcon(icons.ActionLanguage),
		Database:   MustIcon(DatabaseIcon()),
		Plug:       MustIcon(icons.NotificationPower),
		Open:       MustIcon(icons.ActionLockOpen),
		MdSource:   MustIcon(icons.ActionCode),
		MdLive:     MustIcon(icons.EditorBorderColor),
		MdRendered: MustIcon(icons.ActionChromeReaderMode),
		Outline:    MustIcon(icons.ActionTOC),
		LineWidth:  MustIcon(icons.ActionSettingsEthernet),
		Search:     MustIcon(icons.ActionSearch),
		Filter:     MustIcon(icons.ContentFilterList),
		Locate:     MustIcon(icons.DeviceGPSFixed),
		Settings:   MustIcon(icons.ActionSettings),
		Spaces:     MustIcon(icons.ActionViewList),
		Agents:     MustIcon(icons.SocialPerson),
		Group:      MustIcon(icons.ActionViewAgenda),
		Sort:       MustIcon(icons.ContentSort),
		Branch:     MustIcon(icons.CommunicationCallSplit),
		Close:      MustIcon(icons.NavigationClose),
		Expanded:   MustIcon(icons.NavigationExpandMore),
		Collapsed:  MustIcon(icons.NavigationChevronRight),
		Dropdown:   MustIcon(icons.NavigationExpandMore),

		Commit:      MustIcon(icons.ActionSwapHoriz),
		Refresh:     MustIcon(icons.NavigationRefresh),
		Undo:        MustIcon(icons.ContentUndo),
		Eye:         MustIcon(icons.ActionVisibility),
		ExpandAll:   MustIcon(icons.NavigationUnfoldMore),
		Wrap:        MustIcon(icons.EditorWrapText),
		CollapseAll: MustIcon(icons.NavigationUnfoldLess),
		File:        MustIcon(icons.EditorInsertDriveFile),
		Folder:      MustIcon(icons.FileFolder),
		SideBySide:  MustIcon(icons.ActionViewColumn),
		Unified:     MustIcon(icons.ActionViewStream),
		Up:          MustIcon(icons.NavigationArrowUpward),
		Down:        MustIcon(icons.NavigationArrowDownward),
		History:     MustIcon(icons.ActionHistory),
		Checked:     MustIcon(icons.ToggleCheckBox),
		Unchecked:   MustIcon(icons.ToggleCheckBoxOutlineBlank),
		Mixed:       MustIcon(icons.ToggleIndeterminateCheckBox),
		Edit:        MustIcon(icons.EditorModeEdit),
		Beside:      MustIcon(icons.ActionPictureInPicture),

		Pr:           MustIcon(icons.CommunicationCallMerge),
		Account:      MustIcon(icons.ActionAccountCircle),
		CheckOK:      MustIcon(icons.ActionCheckCircle),
		CheckFail:    MustIcon(icons.NavigationCancel),
		CheckPending: MustIcon(icons.ActionSchedule),
		Todo:         MustIcon(icons.ToggleRadioButtonUnchecked),
		RadioOn:      MustIcon(icons.ToggleRadioButtonChecked),
		OpenExternal: MustIcon(icons.ActionOpenInNew),
		Back:         MustIcon(icons.NavigationArrowBack),
		NavBack:      MustIcon(icons.NavigationChevronLeft),
		NavForward:   MustIcon(icons.NavigationChevronRight),
		Comment:      MustIcon(icons.CommunicationComment),

		Info:      MustIcon(icons.ActionInfoOutline),
		Send:      MustIcon(icons.ContentSend),
		Copies:    MustIcon(icons.ContentContentCopy),
		Lock:      MustIcon(icons.ActionLock),
		Link:      MustIcon(icons.ContentLink),
		Image:     MustIcon(icons.ImageImage),
		Trash:     MustIcon(icons.ActionDelete),
		Space:     MustIcon(icons.EditorSpaceBar),
		Vendored:  MustIcon(icons.ActionExtension),
		Moved:     MustIcon(icons.NavigationArrowForward),
		Snapshot:  MustIcon(icons.ImageCameraAlt),
		Generated: MustIcon(icons.ImageFlare),
		EyeOff:    MustIcon(icons.ActionVisibilityOff),

		Compare: MustIcon(icons.ActionCompareArrows),
		Merge:   MustIcon(icons.CommunicationCallMerge),
		Tick:    MustIcon(icons.NavigationCheck),
		More:    MustIcon(icons.NavigationMoreHoriz),
		Hide:    MustIcon(icons.ContentRemove),
		Minus:   MustIcon(icons.ContentRemove),

		Bell:       MustIcon(icons.SocialNotificationsNone),
		BellPaused: MustIcon(icons.SocialNotificationsPaused),
		Keyboard:   MustIcon(icons.HardwareKeyboard),

		Stack:   MustIcon(icons.MapsLayers),
		Play:    MustIcon(icons.AVPlayArrow),
		Stop:    MustIcon(icons.AVStop),
		Pause:   MustIcon(icons.AVPause),
		Restart: MustIcon(icons.AVReplay),
		Logs:    MustIcon(icons.ActionSubject),

		Bolt:  MustIcon(icons.ImageFlashOn),
		OnMac: MustIcon(icons.HardwareMemory),
		Held:  MustIcon(icons.AVPauseCircleOutline),

		SoundOn:    MustIcon(icons.AVVolumeUp),
		SoundOff:   MustIcon(icons.AVVolumeOff),
		Headphones: MustIcon(icons.HardwareHeadset),

		Feedback:    MustIcon(FeedbackIcon()),
		Uncommitted: MustIcon(UncommittedIcon()),
	}
}

func (s IconSet) Perf() *widget.Icon { return s.Speed }

func (s IconSet) Usage() *widget.Icon { return s.Trend }

func SpeedometerIcon() []byte {
	var e iconvg.Encoder
	e.Reset(iconvg.Metadata{ViewBox: iconvg.Rectangle{Max: f32.Vec2{24, 24}}, Palette: iconvg.DefaultPalette})
	e.StartPath(0, 20.38, 8.57)
	e.AbsLineTo(19.15, 10.42)
	e.AbsArcTo(8, 8, 0, false, true, 18.93, 18)
	e.AbsHLineTo(5.07)
	e.AbsArcTo(8, 8, 0, false, true, 15.58, 6.85)
	e.AbsLineTo(17.43, 5.62)
	e.AbsArcTo(10, 10, 0, false, false, 3.35, 19)
	e.AbsArcTo(2, 2, 0, false, false, 5.07, 20)
	e.AbsHLineTo(18.92)
	e.AbsArcTo(2, 2, 0, false, false, 20.66, 19)
	e.AbsArcTo(10, 10, 0, false, false, 20.39, 8.56)
	e.ClosePathEndPath()
	e.StartPath(0, 10.59, 15.41)
	e.AbsArcTo(2, 2, 0, false, false, 13.42, 15.41)
	e.AbsLineTo(19.08, 6.92)
	e.AbsLineTo(10.59, 12.58)
	e.AbsArcTo(2, 2, 0, false, false, 10.59, 15.41)
	e.ClosePathEndPath()
	b, err := e.Bytes()
	if err != nil {
		panic(err)
	}
	return b
}

func ShieldOffIcon() []byte { return shieldOff }

var shieldOff = shieldOffIcon()

func shieldOffIcon() []byte {
	var e iconvg.Encoder
	e.Reset(iconvg.Metadata{ViewBox: iconvg.Rectangle{Max: f32.Vec2{24, 24}}, Palette: iconvg.DefaultPalette})
	e.StartPath(0, 12, 4.14)
	e.RelLineTo(6, 2.25)
	e.RelVLineTo(4.7)
	e.RelCubeTo(0, 1.19, -0.23, 2.36, -0.63, 3.46)
	e.RelLineTo(1.51, 1.51)
	e.RelCubeTo(0.7, -1.55, 1.12, -3.25, 1.12, -4.97)
	e.AbsVLineTo(5)
	e.RelLineTo(-8, -3)
	e.RelLineTo(-5.37, 2.01)
	e.RelLineTo(1.55, 1.55)
	e.AbsLineTo(12, 4.14)
	e.ClosePathAbsMoveTo(2.81, 2.81)
	e.AbsLineTo(1.39, 4.22)
	e.AbsLineTo(4, 6.83)
	e.RelVLineTo(4.26)
	e.RelCubeTo(0, 5.05, 3.41, 9.76, 8, 10.91)
	e.RelCubeTo(1.72, -0.43, 3.28, -1.36, 4.55, -2.62)
	e.RelLineTo(3.23, 3.23)
	e.RelLineTo(1.41, -1.41)
	e.AbsLineTo(2.81, 2.81)
	e.ClosePathAbsMoveTo(12, 19.92)
	e.RelCubeTo(-3.45, -1.13, -6, -4.48, -6, -8.83)
	e.AbsVLineTo(8.83)
	e.RelLineTo(9.14, 9.14)
	e.RelCubeTo(-0.9, 0.88, -1.97, 1.57, -3.14, 1.95)
	e.ClosePathEndPath()
	b, err := e.Bytes()
	if err != nil {
		panic(err)
	}
	return b
}

func FeedbackIcon() []byte {
	var e iconvg.Encoder
	e.Reset(iconvg.Metadata{ViewBox: iconvg.Rectangle{Max: f32.Vec2{24, 24}}, Palette: iconvg.DefaultPalette})
	poly := func(pts ...[2]float32) {
		e.StartPath(0, pts[0][0], pts[0][1])
		for _, p := range pts[1:] {
			e.AbsLineTo(p[0], p[1])
		}
		e.ClosePathEndPath()
	}
	poly([2]float32{2.5, 4}, [2]float32{21.5, 4}, [2]float32{21.5, 18.5}, [2]float32{14.5, 18.5}, [2]float32{12, 22}, [2]float32{9.5, 18.5}, [2]float32{2.5, 18.5})
	poly([2]float32{4, 5.5}, [2]float32{4, 17}, [2]float32{10.3, 17}, [2]float32{12, 19.4}, [2]float32{13.7, 17}, [2]float32{20, 17}, [2]float32{20, 5.5})
	poly([2]float32{11.25, 7.5}, [2]float32{12.75, 7.5}, [2]float32{12.75, 12.5}, [2]float32{11.25, 12.5})
	poly([2]float32{11, 14}, [2]float32{13, 14}, [2]float32{13, 16}, [2]float32{11, 16})
	b, err := e.Bytes()
	if err != nil {
		panic(err)
	}
	return b
}

func UncommittedIcon() []byte {
	var e iconvg.Encoder
	e.Reset(iconvg.Metadata{ViewBox: iconvg.Rectangle{Max: f32.Vec2{24, 24}}, Palette: iconvg.DefaultPalette})
	for _, x := range []float32{1.5, 18} {
		e.StartPath(0, x, 11.2)
		e.AbsLineTo(x+4.5, 11.2)
		e.AbsLineTo(x+4.5, 12.8)
		e.AbsLineTo(x, 12.8)
		e.ClosePathEndPath()
	}
	const out, in, half = 5.4, 3.7, 27 * math.Pi / 180
	at := func(r, a float64) (x, y float32) { return float32(12 + r*math.Cos(a)), float32(12 + r*math.Sin(a)) }
	for i := range 4 {
		a := float64(i) * math.Pi / 2
		x, y := at(out, a-half)
		e.StartPath(0, x, y)
		x, y = at(out, a+half)
		e.AbsArcTo(out, out, 0, false, true, x, y)
		x, y = at(in, a+half)
		e.AbsLineTo(x, y)
		x, y = at(in, a-half)
		e.AbsArcTo(in, in, 0, false, false, x, y)
		e.ClosePathEndPath()
	}
	b, err := e.Bytes()
	if err != nil {
		panic(err)
	}
	return b
}

func DatabaseIcon() []byte {
	var e iconvg.Encoder
	e.Reset(iconvg.Metadata{ViewBox: iconvg.Rectangle{Max: f32.Vec2{24, 24}}, Palette: iconvg.DefaultPalette})
	e.StartPath(0, 4, 6.5)
	e.AbsArcTo(8, 3, 0, false, true, 20, 6.5)
	e.AbsArcTo(8, 3, 0, false, true, 4, 6.5)
	e.ClosePathEndPath()
	for _, y := range []float32{9.2, 14.2} {
		e.StartPath(0, 4, y)
		e.AbsArcTo(8, 3, 0, false, false, 20, y)
		e.AbsVLineTo(y + 3.3)
		e.AbsArcTo(8, 3, 0, false, true, 4, y+3.3)
		e.ClosePathEndPath()
	}
	b, err := e.Bytes()
	if err != nil {
		panic(err)
	}
	return b
}

func MustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	if len(data) > 0 {
		iconSources.Store(ic, &data[0])
	}
	return ic
}

var iconSources sync.Map

func IconSource(ic *widget.Icon) *byte {
	if b, ok := iconSources.Load(ic); ok {
		return b.(*byte)
	}
	return nil
}

func SmallIconColour(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	px := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(px, px))
	return DrawIcon(gtx, ic, c)
}

func StruckIconColour(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	dims := SmallIconColour(gtx, ic, size, c)
	Strike(gtx, dims.Size.X, c)
	return dims
}

func Strike(gtx layout.Context, px int, c color.NRGBA) {
	s := float32(px)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(gf32.Pt(s*0.1, s*0.9))
	p.LineTo(gf32.Pt(s*0.9, s*0.1))
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: max(float32(gtx.Dp(1))*1.2, 1)}.Op())
}
