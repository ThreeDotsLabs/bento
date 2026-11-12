package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) notificationsPage(gtx layout.Context) layout.Dimensions {
	b := u.newRows(pageNotifications)
	u.notificationsRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) notificationsRows(b *pageRows) {
	s := &u.settings
	b.section("agents", "When an agent needs you")
	b.note("How bento tells you about an agent you are not looking at: it needs your input, or it finished. News about your pull requests arrives the same way; which news is on the Pull Requests page.")
	b.check("settings:sound", &s.sound, "Play a sound")
	b.check("settings:dock-badge", &s.dockBadge, "Show the count on the Dock icon")
	b.check("settings:notice", &s.notice, "Show a notice in the window")
	b.check("settings:pulse", &s.pulse, "Pulse the agent's status dot (held still with Reduce motion)")
	b.check("settings:toast", &s.toast, "Show a system notification when the window is in the background")
	b.widget(4, u.notifyHint)
	b.widget(6, u.notifyButtons)
	b.entry("settings:notify-test", "Send a Test")
	b.entry("settings:notify-os", "Open Notification Settings")
	b.widget(6, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: underLabel}.Layout(gtx, u.nowNote)
	})
	if u.notificationLog != "" {
		b.hint("Every decision is logged in " + u.notificationLog)
	}

	b.section("quiet", "Quiet")
	b.note("A mute holds back the sound, the notice and the system notification. What came meanwhile waits behind the bell.")
	b.widget(10, u.muteSetting)
	b.entry("settings:mute", "Mute")

	b.section("sounds", "Sounds")
	b.note("Leave empty for the built-in sounds. Any file afplay can play (wav, mp3, aiff).")
	b.field("settings:sound-input", "Needs you sound", &s.inputSound, "built-in")
	b.field("settings:sound-done", "Finished sound", &s.doneSound, "built-in")
	b.field("settings:sound-message", "Concierge sound", &s.messageSound, "built-in")
	b.field("settings:sound-pr", "Pull request sound", &s.prSound, "built-in")
	b.widget(12, layout.Spacer{}.Layout)
}

func notifyHintText(st NotifyState) (text string, toSettings bool) {
	switch st {
	case NotifyAllowed:
		return "Allowed in System Settings.", false
	case NotifyDenied:
		return "Turned off for bento in System Settings.", true
	case NotifyPending:
		return "Not allowed yet: answer macOS's question, or allow bento in System Settings.", true
	}
	return "macOS shows these as Script Editor. None arriving? Allow Script Editor in Notifications.", true
}

func (u *UI) notifyStands() NotifyState {
	if u.notifyState == nil {
		return NotifyFallback
	}
	return u.notifyState()
}

func (u *UI) notifyHint(gtx layout.Context) layout.Dimensions {
	state := u.notifyStands()
	text, _ := notifyHintText(state)
	colour := theme.TextDim
	if state == NotifyDenied {
		colour = theme.StatusColor(core.Working)
	}
	return layout.Inset{Left: underLabel}.Layout(gtx, u.noteColour(text, colour))
}

func (u *UI) notifyButtons(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	if s.notifyOS.Clicked(gtx) {
		u.sink.Push(core.OpenNotificationSettings{})
	}
	if s.notifyTest.Clicked(gtx) {
		u.sink.Push(core.TestNotifications{})
	}
	_, toSettings := notifyHintText(u.notifyStands())
	test := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.nowButton(gtx, &s.notifyTest, "settings:notify-test", "Send a Test")
	})
	return layout.Inset{Left: underLabel}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if !toSettings {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, test)
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.nowButton(gtx, &s.notifyOS, "settings:notify-os", "Open Notification Settings")
			}),
			hspace(8),
			test,
		)
	})
}
