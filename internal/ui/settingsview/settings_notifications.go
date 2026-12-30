package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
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
	b.Row(u.macRow("notifications.toast", toast), "Shown only when bento is in the background. "+logged)
	b.Entry("settings:notify-ask", core.TurnOnNotificationsLabel)
	b.Entry("settings:notify-test", "Send a Test")
	b.Entry("settings:notify-os", "Open Notification Settings")

	b.Group("quiet", "Quiet", nil)
	b.Row(LookRow{ID: "settings:mute", Label: "Mute", Control: u.MuteSetting},
		"Silences sounds, banners, and system notifications; unread items stay in the bell menu.")

	const files = "A sound file's path, or empty for the built-in sound. Any sound file macOS plays, up to 30 seconds (wav, mp3, aiff)."
	b.GroupWithLead("sounds", "Sounds", oswords.Say(files), nil)
	sound := func(key, id, label string, ed *widget.Editor) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Control: u.sizedEditor(id, ed, "Built-in", 300, kit.FieldCodeAsked), Problem: s.bad[id]}),
			files)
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
	if s.notifyAsk.Clicked(gtx) {
		u.Sink().Push(core.TurnOnNotifications{})
	}
	st, why := u.notifyStands()
	if s.notifyTest.Clicked(gtx) {
		u.Sink().Push(core.TestNotifications{})
		sent := "Sent a test notification: it shows in a moment, if macOS lets it."
		switch st {
		case NotifyPending:
			sent = "macOS shows no test yet. Turn On Notifications first."
		case NotifyDenied:
			sent = "macOS shows no test: notifications are turned off for bento in System Settings."
		case NotifyNoBundle:
			sent = ""
		}
		if sent != "" {
			s.notifySent = rowResult{text: sent, at: u.Now()}
		}
	}
	_, toSettings := notifyHintText(st, why)
	var ask, os layout.Widget
	if st == NotifyPending {
		ask = u.smallButton(&s.notifyAsk, "settings:notify-ask", core.TurnOnNotificationsLabel)
	}
	if toSettings {
		os = u.smallButton(&s.notifyOS, "settings:notify-os", "Open Notification Settings")
	}
	return controls(
		u.boolSwitch("settings:toast", &s.toast),
		ask,
		u.smallButton(&s.notifyTest, "settings:notify-test", "Send a Test"),
		os,
	)(gtx)
}

func (u *SettingsView) notifyLine() string {
	text, _ := notifyHintText(u.notifyStands())
	return text
}

func notifyHintText(st NotifyState, why string) (text string, toSettings bool) {
	switch st {
	case NotifyAllowed:
		return "Allowed in System Settings.", false
	case NotifyDenied:
		return "Turned off for bento in System Settings.", true
	case NotifyPending:
		return "Not allowed yet. macOS asks when you press Turn On Notifications.", true
	case NotifyRefused:
		return "macOS won't show Bento's notifications" + notify.Because(why) + ". Allow Bento in System Settings.", true
	case NotifyNoBundle:
		return "A build run outside Bento.app can't show system notifications.", false
	}
	return "None arriving? Look for bento in your desktop's notification settings.", true
}

func (u *SettingsView) notifyStands() (NotifyState, string) {
	if u.NotifyState() == nil {
		return NotifyFallback, ""
	}
	return u.NotifyState()()
}
