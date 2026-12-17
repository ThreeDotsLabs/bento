package ui

import (
	"fmt"
	"math"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) muteEnds(now time.Time) []menus.MenuItem {
	st := u.state.Settings
	muted := st.Muted(now)
	tomorrow := core.TomorrowMorning(now)
	mute := func(c core.MuteNotifications) func() { return func() { u.sink.Push(c) } }
	length := func(id, label string, d time.Duration) menus.MenuItem {
		until := now.Add(d)
		return menus.MenuItem{Id: id, Label: label, Hint: "until " + until.Local().Format("15:04"), Action: mute(core.MuteNotifications{Until: until})}
	}
	return []menus.MenuItem{
		length("mute-30m", "For 30 Minutes", 30*time.Minute),
		length("mute-1h", "For 1 Hour", time.Hour),
		length("mute-2h", "For 2 Hours", 2*time.Hour),
		{Id: "mute-tomorrow", Label: "Until Tomorrow", Hint: tomorrow.Format("15:04"), Ticked: muted && st.MutedUntil.Equal(tomorrow),
			Action: mute(core.MuteNotifications{Until: tomorrow})},
		{Id: "mute-no-end", Label: "Until I Turn It Back On", Ticked: st.MuteNoEnd, Action: mute(core.MuteNotifications{NoEnd: true})},
	}
}

func (u *UI) muteChoice(now time.Time) []menus.MenuItem {
	ends := u.muteEnds(now)
	if !u.state.Settings.Muted(now) {
		return ends
	}
	return append([]menus.MenuItem{u.unmuteItem(), menus.Separator()}, ends...)
}

func (u *UI) unmuteItem() menus.MenuItem {
	return menus.MenuItem{Id: "unmute", Label: "Unmute", Action: func() { u.sink.Push(core.MuteNotifications{}) }}
}

func (u *UI) bellMenu(now time.Time) []menus.MenuItem {
	head := menus.MenuItem{Id: "mute-state", Label: "Mute notifications", Disabled: true}
	if st := u.state.Settings; st.Muted(now) {
		until, left := muteState(st, now)
		head.Label = until
		if left != "" {
			head.Label += " · " + left
		}
	}
	items := append([]menus.MenuItem{head}, u.muteChoice(now)...)
	return append(items, menus.Separator(), menus.MenuItem{Id: "mute-settings", Label: "Notification Settings…", Action: func() {
		u.ClosePopup()
		u.OpenSettingsOn(uiview.PageNotifications, "quiet")
	}})
}

func (u *UI) toggleMute(now time.Time) {
	if u.state.Settings.Muted(now) {
		u.sink.Push(core.MuteNotifications{})
		return
	}
	u.sink.Push(core.MuteNotifications{Until: now.Add(time.Hour)})
}

func muteState(st core.Settings, now time.Time) (until, left string) {
	if st.MuteNoEnd {
		return "Muted until you turn it back on", ""
	}
	end := st.MutedUntil.Local()
	until = "Muted until " + end.Format("15:04")
	if !settingsview.DayStart(end).Equal(settingsview.DayStart(now)) {
		until = "Muted until tomorrow, " + end.Format("15:04")
	}
	return until, leftText(end.Sub(now))
}

func leftText(d time.Duration) string {
	mins := max(int(math.Ceil(d.Minutes())), 1)
	switch h, m := mins/60, mins%60; {
	case h == 0:
		return fmt.Sprintf("%d min left", m)
	case m == 0:
		return fmt.Sprintf("%d h left", h)
	default:
		return fmt.Sprintf("%d h %d min left", h, m)
	}
}

func (u *UI) wakeForMute(now time.Time) {
	st := u.state.Settings
	if st.MuteNoEnd || !st.Muted(now) {
		return
	}
	left := st.MutedUntil.Sub(now)
	step := left % time.Minute
	if step == 0 {
		step = time.Minute
	}
	u.WakeAt(now.Add(step))
}

func (u *UI) bellTip(gtx layout.Context, w layout.Widget) layout.Dimensions {
	title, hint := "Notifications", u.Hint(keymap.NotificationHistory)
	if n := u.settingsWaiting; n > 0 && u.SettingsOpen() {
		title += " · " + kit.Plural(n, "balloon waits", "balloons wait") + " until you close Settings"
	}
	if st := u.state.Settings; st.Muted(gtx.Now) {
		until, _ := muteState(st, gtx.Now)
		title += " · m" + until[1:]
	} else if hint != "" {
		hint += " · right-click to mute"
	} else {
		hint = "right-click to mute"
	}
	return u.TipWith(gtx, "btn:notifications", title, hint, kit.TipBelowEnd, w)
}

func (u *UI) MuteSetting(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	st := u.state.Settings
	now := gtx.Now
	if s.Unmute.Clicked(gtx) {
		u.sink.Push(core.MuteNotifications{})
	}
	text, left := "Not muted", ""
	if st.Muted(now) {
		text, left = muteState(st, now)
		text = "U" + text[len("Muted u"):]
		u.wakeForMute(now)
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Area("settings:mute", func(gtx layout.Context) layout.Dimensions {
			return u.PopUp(gtx, "settings:mute", text, "", func() []menus.MenuItem { return u.muteEnds(now) })
		})),
	}
	if st.Muted(now) {
		children = append(children,
			kit.Hspace(10),
			layout.Rigid(kit.LabelledBox("settings:mute-left", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, left).Layout)),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &s.Unmute, "settings:unmute", "Unmute", false)
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}
