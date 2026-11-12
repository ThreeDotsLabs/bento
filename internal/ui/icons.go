package ui

import (
	"image"
	"image/color"
	"math"
	"sync"

	gf32 "gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/iconvg"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"golang.org/x/image/math/f32"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type iconSet struct {
	add, settings, spaces, agents, group, sort, branch, close                      *widget.Icon
	overview                                                                       *widget.Icon
	expanded, collapsed, dropdown                                                  *widget.Icon
	eyeOff                                                                         *widget.Icon
	commit, refresh, undo, eye, expandAll, collapseAll, file, folder               *widget.Icon
	wrap                                                                           *widget.Icon
	sideBySide, unified, up, down, history, checked, unchecked, mixed              *widget.Icon
	edit                                                                           *widget.Icon
	beside                                                                         *widget.Icon
	pr, account, checkOK, checkFail, checkPending, openExternal, back, comment     *widget.Icon
	todo                                                                           *widget.Icon
	radioOn                                                                        *widget.Icon
	info, send, copies, lock, link, image, trash, space, vendored, moved, snapshot *widget.Icon
	generated                                                                      *widget.Icon
	more                                                                           *widget.Icon
	hide                                                                           *widget.Icon
	pin                                                                            *widget.Icon
	bell, bellPaused                                                               *widget.Icon
	search                                                                         *widget.Icon
	filter                                                                         *widget.Icon
	locate                                                                         *widget.Icon
	compare, tick                                                                  *widget.Icon
	navBack, navForward                                                            *widget.Icon
	speed, trend                                                                   *widget.Icon
	mdSource, mdRendered                                                           *widget.Icon
	outline, lineWidth                                                             *widget.Icon
	stack, play, stop, pause, restart, logs                                        *widget.Icon
	bolt, onMac                                                                    *widget.Icon
}

func newIconSet() iconSet {
	return iconSet{
		add:        mustIcon(icons.ContentAdd),
		overview:   mustIcon(icons.ActionViewModule),
		pin:        mustIcon(icons.MapsPlace),
		speed:      mustIcon(speedometerIcon()),
		trend:      mustIcon(icons.ActionTrendingUp),
		mdSource:   mustIcon(icons.ActionCode),
		mdRendered: mustIcon(icons.ActionChromeReaderMode),
		outline:    mustIcon(icons.ActionTOC),
		lineWidth:  mustIcon(icons.ActionSettingsEthernet),
		search:     mustIcon(icons.ActionSearch),
		filter:     mustIcon(icons.ContentFilterList),
		locate:     mustIcon(icons.DeviceGPSFixed),
		settings:   mustIcon(icons.ActionSettings),
		spaces:     mustIcon(icons.ActionViewList),
		agents:     mustIcon(icons.SocialPerson),
		group:      mustIcon(icons.ActionViewAgenda),
		sort:       mustIcon(icons.ContentSort),
		branch:     mustIcon(icons.CommunicationCallSplit),
		close:      mustIcon(icons.NavigationClose),
		expanded:   mustIcon(icons.NavigationExpandMore),
		collapsed:  mustIcon(icons.NavigationChevronRight),
		dropdown:   mustIcon(icons.NavigationExpandMore),

		commit:      mustIcon(icons.ActionSwapHoriz),
		refresh:     mustIcon(icons.NavigationRefresh),
		undo:        mustIcon(icons.ContentUndo),
		eye:         mustIcon(icons.ActionVisibility),
		expandAll:   mustIcon(icons.NavigationUnfoldMore),
		wrap:        mustIcon(icons.EditorWrapText),
		collapseAll: mustIcon(icons.NavigationUnfoldLess),
		file:        mustIcon(icons.EditorInsertDriveFile),
		folder:      mustIcon(icons.FileFolder),
		sideBySide:  mustIcon(icons.ActionViewColumn),
		unified:     mustIcon(icons.ActionViewStream),
		up:          mustIcon(icons.NavigationArrowUpward),
		down:        mustIcon(icons.NavigationArrowDownward),
		history:     mustIcon(icons.ActionHistory),
		checked:     mustIcon(icons.ToggleCheckBox),
		unchecked:   mustIcon(icons.ToggleCheckBoxOutlineBlank),
		mixed:       mustIcon(icons.ToggleIndeterminateCheckBox),
		edit:        mustIcon(icons.EditorModeEdit),
		beside:      mustIcon(icons.ActionPictureInPicture),

		pr:           mustIcon(icons.CommunicationCallMerge),
		account:      mustIcon(icons.ActionAccountCircle),
		checkOK:      mustIcon(icons.ActionCheckCircle),
		checkFail:    mustIcon(icons.AlertError),
		checkPending: mustIcon(icons.ActionSchedule),
		todo:         mustIcon(icons.ToggleRadioButtonUnchecked),
		radioOn:      mustIcon(icons.ToggleRadioButtonChecked),
		openExternal: mustIcon(icons.ActionOpenInNew),
		back:         mustIcon(icons.NavigationArrowBack),
		navBack:      mustIcon(icons.NavigationChevronLeft),
		navForward:   mustIcon(icons.NavigationChevronRight),
		comment:      mustIcon(icons.CommunicationComment),

		info:      mustIcon(icons.ActionInfoOutline),
		send:      mustIcon(icons.ContentSend),
		copies:    mustIcon(icons.ContentContentCopy),
		lock:      mustIcon(icons.ActionLock),
		link:      mustIcon(icons.ContentLink),
		image:     mustIcon(icons.ImageImage),
		trash:     mustIcon(icons.ActionDelete),
		space:     mustIcon(icons.EditorSpaceBar),
		vendored:  mustIcon(icons.ActionExtension),
		moved:     mustIcon(icons.NavigationArrowForward),
		snapshot:  mustIcon(icons.ImageCameraAlt),
		generated: mustIcon(icons.ImageFlare),
		eyeOff:    mustIcon(icons.ActionVisibilityOff),

		compare: mustIcon(icons.ActionCompareArrows),
		tick:    mustIcon(icons.NavigationCheck),
		more:    mustIcon(icons.NavigationMoreHoriz),
		hide:    mustIcon(icons.ContentRemove),

		bell:       mustIcon(icons.SocialNotificationsNone),
		bellPaused: mustIcon(icons.SocialNotificationsPaused),

		stack:   mustIcon(icons.MapsLayers),
		play:    mustIcon(icons.AVPlayArrow),
		stop:    mustIcon(icons.AVStop),
		pause:   mustIcon(icons.AVPause),
		restart: mustIcon(icons.AVReplay),
		logs:    mustIcon(icons.ActionSubject),

		bolt:  mustIcon(icons.ImageFlashOn),
		onMac: mustIcon(icons.HardwareMemory),
	}
}

func (s iconSet) perf() *widget.Icon  { return s.speed }
func (s iconSet) usage() *widget.Icon { return s.trend }

func speedometerIcon() []byte {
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

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

var iconVariants = struct {
	sync.Mutex
	m map[iconVariant]*widget.Icon
}{m: map[iconVariant]*widget.Icon{}}

type iconVariant struct {
	icon   *widget.Icon
	px     int
	colour color.NRGBA
}

const iconVariantsMax = 1024

func drawIcon(gtx layout.Context, ic *widget.Icon, c color.NRGBA) layout.Dimensions {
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
		variantOf(ic, big, c).Layout(bgtx, c)
		return layout.Dimensions{Size: image.Pt(px, px)}
	}
	return variantOf(ic, px, c).Layout(gtx, c)
}

const RasterScaleKey = "bento.rasterScale"

func WithRasterScale(gtx layout.Context, s float32) layout.Context {
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[RasterScaleKey] = s
	gtx.Values = v
	return gtx
}

func RasterScaleOf(gtx layout.Context) float32 {
	if s, ok := gtx.Values[RasterScaleKey].(float32); ok && s > 0 {
		return s
	}
	return 1
}

func variantOf(ic *widget.Icon, px int, c color.NRGBA) *widget.Icon {
	k := iconVariant{icon: ic, px: px, colour: c}
	iconVariants.Lock()
	v, ok := iconVariants.m[k]
	if !ok {
		if len(iconVariants.m) >= iconVariantsMax {
			clear(iconVariants.m)
		}
		cp := *ic
		v = &cp
		iconVariants.m[k] = v
	}
	iconVariants.Unlock()
	return v
}

func (u *UI) iconButton(gtx layout.Context, c *widget.Clickable, id string, ic *widget.Icon, active bool, size unit.Dp) layout.Dimensions {
	return u.glyphButton(gtx, c, id, func(gtx layout.Context, c color.NRGBA) layout.Dimensions {
		return drawIcon(gtx, ic, c)
	}, active, size)
}

func (u *UI) glyphButton(gtx layout.Context, c *widget.Clickable, id string, draw func(layout.Context, color.NRGBA) layout.Dimensions, active bool, size unit.Dp) layout.Dimensions {
	return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		held := !active && u.held(c, id)
		if active || held || c.Hovered() {
			fillRoundRect(gtx, gtx.Constraints.Max, toolFill(active, held), buttonRadius(gtx))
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

func smallIcon(gtx layout.Context, ic *widget.Icon, size unit.Dp) layout.Dimensions {
	return smallIconColour(gtx, ic, size, theme.TextDim)
}

func smallIconColour(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	px := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(px, px))
	return drawIcon(gtx, ic, c)
}
