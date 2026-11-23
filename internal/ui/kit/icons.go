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

func DrawIcon(gtx layout.Context, ic *widget.Icon, c color.NRGBA) layout.Dimensions {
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
	return c.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		held := !active && u.Held(c, id)
		if active || held || c.Hovered() {
			FillRoundRect(gtx, gtx.Constraints.Max, ToolFill(active, held), ButtonRadius(gtx))
		}
		colour := theme.TextDim
		if active {
			colour = theme.Text
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			s := gtx.Dp(theme.IconToolbar)
			if size >= 32 {
				s = gtx.Dp(theme.IconStrip)
			}
			gtx.Constraints = layout.Exact(image.Pt(s, s))
			return draw(gtx, colour)
		})
	}))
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
	Search                                                                         *widget.Icon
	Filter                                                                         *widget.Icon
	Locate                                                                         *widget.Icon
	Compare, Tick                                                                  *widget.Icon
	NavBack, NavForward                                                            *widget.Icon
	Speed, Trend                                                                   *widget.Icon
	MdSource, MdRendered                                                           *widget.Icon
	Outline, LineWidth                                                             *widget.Icon
	Stack, Play, Stop, Pause, Restart, Logs                                        *widget.Icon
	Bolt, OnMac                                                                    *widget.Icon
	Held                                                                           *widget.Icon
	SoundOn, SoundOff, Headphones                                                  *widget.Icon
}

func NewIconSet() IconSet {
	return IconSet{
		Add:        MustIcon(icons.ContentAdd),
		Overview:   MustIcon(icons.ActionViewModule),
		Pin:        MustIcon(icons.MapsPlace),
		Speed:      MustIcon(SpeedometerIcon()),
		Trend:      MustIcon(icons.ActionTrendingUp),
		MdSource:   MustIcon(icons.ActionCode),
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
		CheckFail:    MustIcon(icons.AlertError),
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
		Tick:    MustIcon(icons.NavigationCheck),
		More:    MustIcon(icons.NavigationMoreHoriz),
		Hide:    MustIcon(icons.ContentRemove),
		Minus:   MustIcon(icons.ContentRemove),

		Bell:       MustIcon(icons.SocialNotificationsNone),
		BellPaused: MustIcon(icons.SocialNotificationsPaused),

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

func MustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

func SmallIconColour(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	px := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(px, px))
	return DrawIcon(gtx, ic, c)
}
