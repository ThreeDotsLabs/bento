package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) notificationsPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageNotifications)
	u.notificationsRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) notificationsRows(b *PageRows) {
	s := &u.Settings
	b.Group("agents", "When an agent needs you", nil)
	sw := func(key, id string, v *widget.Bool, label, help string) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Control: u.boolSwitch(id, v)}), help)
	}
	const how = "How bento tells you about an agent you are not looking at: it needs your input, or it finished. News about your pull requests arrives the same way; which news is on the Pull Requests page."
	sw("notifications.sound", "settings:sound", &s.sound, "Play a sound", how)
	sw("notifications.dock_badge", "settings:dock-badge", &s.dockBadge, "Show the count on the Dock icon", "")
	sw("notifications.notice", "settings:notice", &s.notice, "Show a notice in the window", "")
	sw("notifications.pulse", "settings:pulse", &s.pulse, "Pulse the agent's status dot", "Held still with Reduce motion.")
	toast := LookRow{ID: "settings:toast", Label: "Show a system notification", Control: u.toastControls, Line: kitOr(u.resultText(s.notifySent), u.notifyLine())}
	logged := ""
	if u.NotificationLog() != "" {
		logged = "Every decision is logged in " + u.NotificationLog() + "."
	}
	b.Row(u.macRow("notifications.toast", toast), "When the window is in the background. Send a Test, Open Notification Settings. "+logged)
	b.Entry("settings:notify-test", "Send a Test")
	b.Entry("settings:notify-os", "Open Notification Settings")

	b.Group("quiet", "Quiet", nil)
	b.Row(LookRow{ID: "settings:mute", Label: "Mute", Control: u.MuteSetting},
		"A mute holds back the sound, the notice and the system notification. What came meanwhile waits behind the bell.")

	b.Group("sounds", "Sounds", nil)
	sound := func(key, id, label string, ed *widget.Editor) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Control: u.sizedEditor(id, ed, "built-in", 300, true), Problem: s.bad[id]}),
			"Empty for the built-in sound. Any file afplay can play (wav, mp3, aiff).")
	}
	sound("notifications.sound_needs_you", "settings:sound-input", "Needs you sound", &s.inputSound)
	sound("notifications.sound_finished", "settings:sound-done", "Finished sound", &s.doneSound)
	sound("notifications.sound_concierge", "settings:sound-message", "Concierge sound", &s.messageSound)
	sound("notifications.sound_pull_requests", "settings:sound-pr", "Pull request sound", &s.prSound)
}

func (u *SettingsView) toastControls(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	if s.notifyOS.Clicked(gtx) {
		u.Sink().Push(core.OpenNotificationSettings{})
	}
	if s.notifyTest.Clicked(gtx) {
		u.Sink().Push(core.TestNotifications{})
		s.notifySent = rowResult{text: "Sent a test notification: it shows in a moment, if macOS lets it.", at: u.Now()}
	}
	_, toSettings := notifyHintText(u.notifyStands())
	var os layout.Widget
	if toSettings {
		os = u.smallButton(&s.notifyOS, "settings:notify-os", "Open Notification Settings")
	}
	return controls(
		u.boolSwitch("settings:toast", &s.toast),
		u.smallButton(&s.notifyTest, "settings:notify-test", "Send a Test"),
		os,
	)(gtx)
}

func (u *SettingsView) notifyLine() string {
	text, _ := notifyHintText(u.notifyStands())
	return text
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

func (u *SettingsView) notifyStands() NotifyState {
	if u.NotifyState() == nil {
		return NotifyFallback
	}
	return u.NotifyState()()
}
