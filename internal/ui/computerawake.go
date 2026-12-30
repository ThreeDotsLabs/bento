package ui

import (
	"cmp"
	"image"
	"image/color"
	"strconv"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type awakeView struct {
	menu   menus.Menu
	button widget.Clickable
}

const awakeAgentsShown = 5

func awakeFace(l core.ComputerAwakeLook) (icon string, ink color.NRGBA) {
	switch l {
	case core.ComputerAwakeLookHeld:
		return "cup-steaming", theme.Accent
	case core.ComputerAwakeLookIdle:
		return "cup-full", theme.TextDim
	}
	return "cup-empty", theme.TextFaint
}

var awakeLookIDs = map[core.ComputerAwakeLook]string{
	core.ComputerAwakeLookOff: "off", core.ComputerAwakeLookIdle: "idle", core.ComputerAwakeLookHeld: "held",
}

const awakeIconSize = theme.IconToolbar

const awakeLine unit.Dp = 14

const awakeRoomAfter unit.Dp = 14

func (u *UI) awakeStatus(gtx layout.Context, v *awakeView) layout.Dimensions {
	v.menu.Area.Activation = pointer.ButtonPrimary
	v.menu.Area.AbsolutePosition = true
	look := u.state.ComputerAwakeLook()
	icon := func(gtx layout.Context) layout.Dimensions {
		name, ink := awakeFace(look)
		return u.QuietButton(gtx, &v.button, "status:awake", kit.LabelledBox("status:awake:"+awakeLookIDs[look], func(gtx layout.Context) layout.Dimensions {
			over := gtx.Dp(awakeIconSize-awakeLine) / 2
			defer op.Offset(image.Pt(0, -over)).Push(gtx.Ops).Pop()
			dims := kit.SmallIconColour(gtx, outlineIcon(name), awakeIconSize, ink)
			dims.Size.Y -= 2 * over
			return dims
		}))
	}
	room, _ := kit.QuietRoom(gtx)
	defer op.Offset(image.Pt(-room, 0)).Push(gtx.Ops).Pop()
	dims := v.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		if v.menu.Area.Active() || u.Modal() != "" {
			return icon(gtx)
		}
		return u.Tipped(gtx, "awake", u.state.ComputerAwakeTip(gtx.Now), icon)
	}, u.awakeItems)
	dims.Size.X += gtx.Dp(awakeRoomAfter) - 2*room
	return dims
}

func (u *UI) openAwakeSettings() {
	u.OpenSettingsOnRow(uiview.PageAgents, "computer-awake", "settings:keep-awake")
}

func (u *UI) awakeItems() []menus.MenuItem {
	set := u.state.Settings.ComputerAwake
	head, amber := u.state.ComputerAwakeHead(u.now)
	line := cmp.Or(u.state.ComputerAwakeBySelf(), u.state.ComputerAwakeStops(u.now))
	items := []menus.MenuItem{{Id: "awake-now", Label: head, Disabled: true, Says: true, SaysAmber: amber, Line: line}}
	agents := u.state.ComputerAwake.Rule.Agents
	if !set.On {
		agents = nil
	}
	for _, g := range agents[:min(len(agents), awakeAgentsShown)] {
		it := menus.MenuItem{Id: "awake-agent:" + string(g.PaneID), Label: g.Name, Hint: g.Words(u.now), Dot: true, Status: g.Status,
			Action: func() { u.GoToPane(g.PaneID) }}
		if g.PaneID == core.CallerConcierge {
			it.Action = u.ShowConcierge
		}
		items = append(items, it)
	}
	if more := len(agents) - awakeAgentsShown; more > 0 {
		items = append(items, menus.MenuItem{Id: "awake-more", Label: "and " + strconv.Itoa(more) + " more", Disabled: true, Says: true})
	}
	return append(items, menus.Separator(),
		menus.MenuItem{Id: "awake-on", Label: core.ComputerAwakeTitle, Hint: u.Hint(keymap.KeepComputerAwake), Of: keymap.KeepComputerAwake, Ticked: set.On,
			Action: func() { on := !set.On; u.sink.Push(core.SetComputerAwake{On: &on}) }},
		menus.MenuItem{Id: "awake-display", Label: core.ComputerDisplayTitle, Ticked: set.Display, Disabled: !set.On,
			Why:    "Only while " + core.ComputerAwakeLabel + " is on.",
			Action: func() { on := !set.Display; u.sink.Push(core.SetComputerAwake{Display: &on}) }},
		menus.Separator(),
		menus.MenuItem{Id: "awake-settings", Label: "Settings…", Action: u.openAwakeSettings},
	)
}
