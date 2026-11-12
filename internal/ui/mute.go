package ui

import (
	"fmt"
	"math"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) muteEnds(now time.Time) []menuItem {
	st := u.state.Settings
	muted := st.Muted(now)
	tomorrow := tomorrowMorning(now)
	mute := func(c core.MuteNotifications) func() { return func() { u.sink.Push(c) } }
	length := func(id, label string, d time.Duration) menuItem {
		until := now.Add(d)
		return menuItem{id: id, label: label, hint: "until " + until.Local().Format("15:04"), action: mute(core.MuteNotifications{Until: until})}
	}
	return []menuItem{
		length("mute-30m", "For 30 Minutes", 30*time.Minute),
		length("mute-1h", "For 1 Hour", time.Hour),
		length("mute-2h", "For 2 Hours", 2*time.Hour),
		{id: "mute-tomorrow", label: "Until Tomorrow", hint: tomorrow.Format("15:04"), ticked: muted && st.MutedUntil.Equal(tomorrow),
			action: mute(core.MuteNotifications{Until: tomorrow})},
		{id: "mute-no-end", label: "Until I Turn It Back On", ticked: st.MuteNoEnd, action: mute(core.MuteNotifications{NoEnd: true})},
	}
}

func (u *UI) muteChoice(now time.Time) []menuItem {
	ends := u.muteEnds(now)
	if !u.state.Settings.Muted(now) {
		return ends
	}
	return append([]menuItem{u.unmuteItem(), separator()}, ends...)
}

func (u *UI) unmuteItem() menuItem {
	return menuItem{id: "unmute", label: "Unmute", action: func() { u.sink.Push(core.MuteNotifications{}) }}
}

func (u *UI) bellMenu(now time.Time) []menuItem {
	head := menuItem{id: "mute-state", label: "Mute notifications", disabled: true}
	if st := u.state.Settings; st.Muted(now) {
		until, left := muteState(st, now)
		head.label = until
		if left != "" {
			head.label += " · " + left
		}
	}
	items := append([]menuItem{head}, u.muteChoice(now)...)
	return append(items, separator(), menuItem{id: "mute-settings", label: "Notification Settings…", action: func() {
		u.closePopup()
		u.openSettingsOn(pageNotifications, "quiet")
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
	if !dayStart(end).Equal(dayStart(now)) {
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
	u.wakeAt(now.Add(step))
}

func (u *UI) bellTip(gtx layout.Context, w layout.Widget) layout.Dimensions {
	title, hint := "Notifications", u.hint(keymap.NotificationHistory)
	if st := u.state.Settings; st.Muted(gtx.Now) {
		until, _ := muteState(st, gtx.Now)
		title += " · m" + until[1:]
	} else if hint != "" {
		hint += " · right-click to mute"
	} else {
		hint = "right-click to mute"
	}
	return u.tipWith(gtx, "btn:notifications", title, hint, tipBelowEnd, w)
}

func (u *UI) muteSetting(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	st := u.state.Settings
	now := gtx.Now
	if s.unmute.Clicked(gtx) {
		u.sink.Push(core.MuteNotifications{})
	}
	s.muteMenu.area.Activation = pointer.ButtonPrimary
	s.muteMenu.area.AbsolutePosition = true
	s.mute.Clicked(gtx)
	text, left := "Not muted", ""
	if st.Muted(now) {
		text, left = muteState(st, now)
		text = "U" + text[len("Muted u"):]
		u.wakeForMute(now)
	}
	children := []layout.FlexChild{
		layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "Mute").Layout),
		hspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.muteMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.nowButton(gtx, &s.mute, "settings:mute", text+"  ▾")
			}, func() []menuItem { return u.muteEnds(now) })
		}),
	}
	if st.Muted(now) {
		children = append(children,
			hspace(10),
			layout.Rigid(labelledBox("settings:mute-left", u.label(theme.FontUI, theme.TextSizeNote, theme.Batch, left).Layout)),
			hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.nowButton(gtx, &s.unmute, "settings:unmute", "Unmute")
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}
