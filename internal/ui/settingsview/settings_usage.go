package settingsview

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type usageSettings struct {
	show, compact           widget.Bool
	warn, alert             widget.Editor
	thresholds, pace, reset widget.Bool
	shares                  widget.Bool
	sound                   widget.Editor
	Budgets                 usageBudgetForm
}

func (s *usageSettings) seed(p core.UsagePrefs) {
	s.show.Value, s.compact.Value = p.Show, p.Compact
	s.thresholds.Value, s.pace.Value, s.reset.Value = p.Thresholds, p.Pace, p.Reset
	s.shares.Value = p.Shares
	for ed, text := range map[*widget.Editor]string{&s.warn: strconv.Itoa(p.Warn), &s.alert: strconv.Itoa(p.Alert), &s.sound: p.SoundPath} {
		ed.SingleLine = true
		ed.SetText(text)
	}
	s.warn.Filter, s.alert.Filter = "0123456789", "0123456789"
}

func (s *usageSettings) command() (core.SetUsagePrefs, bool) {
	warn, err1 := strconv.Atoi(strings.TrimSpace(s.warn.Text()))
	alert, err2 := strconv.Atoi(strings.TrimSpace(s.alert.Text()))
	if err1 != nil || err2 != nil || warn < 1 || warn >= alert || alert > 100 {
		return core.SetUsagePrefs{}, false
	}
	return core.SetUsagePrefs{
		Show: s.show.Value, Compact: s.compact.Value,
		Warn: warn, Alert: alert,
		Thresholds: s.thresholds.Value, Pace: s.pace.Value, Reset: s.reset.Value,
		Shares:    s.shares.Value,
		SoundPath: strings.TrimSpace(s.sound.Text()),
	}, true
}

func prefsCommand(p core.UsagePrefs) core.SetUsagePrefs {
	return core.SetUsagePrefs{Show: p.Show, Compact: p.Compact, Warn: p.Warn, Alert: p.Alert, Thresholds: p.Thresholds, Pace: p.Pace, Reset: p.Reset, Shares: p.Shares, SoundPath: p.SoundPath}
}

func (u *SettingsView) usagePage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageUsage)
	u.usageRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) usageRows(b *PageRows) {
	s := &u.Settings.Usage
	u.UsageBudgetRows(b)
	u.budgetWhileRows(b)

	b.Group("limits", "Claude usage limits", nil)
	const limits = "The plan's rate-limit windows, read the way Claude Code's /usage does. Reading them needs your Claude login from the Keychain; macOS asks once, for \"security\"."
	b.Row(u.macRow("usage.show", LookRow{ID: "settings:usage-show", Label: "Show usage in the status bar", Control: u.boolSwitch("settings:usage-show", &s.show)}), limits)
	bar := []popItem{{id: "all", words: "All windows"}, {id: "session", words: "Session and the tightest weekly"}}
	barOn := 0
	if s.compact.Value {
		barOn = 1
	}
	b.Row(u.macRow("usage.compact", LookRow{ID: "settings:usage-bar", Label: "Status bar shows", Named: "Status bar shows: all windows, or session and the tightest weekly",
		Control: u.choicePopUp("settings:usage-bar", bar, barOn, func(i int) { s.compact.Value = i == 1 })}), "All windows, or the session and the tightest weekly window.")

	b.Group("thresholds", "Thresholds", nil)
	field := func(id string, ed *widget.Editor) layout.Widget {
		return u.unitAfter(u.sharedEditor(id, "settings:usage-warn", ed, 52), "% of a window")
	}
	b.Row(u.macRow("usage.warn", LookRow{ID: "settings:usage-warn", Label: "Warn at", Control: field("settings:usage-warn", &s.warn), Line: "The status bar turns amber.", Problem: u.Settings.bad["settings:usage-warn"]}),
		"Colour the status bar and send the alerts below. Percent of a window used; warn below alert.")
	b.Row(u.macRow("usage.alert", LookRow{ID: "settings:usage-alert", Label: "Alert at", Control: field("settings:usage-alert", &s.alert), Line: "The status bar turns red."}), "")

	b.Group("alerts", "Alerts", nil)
	const alerts = "Each fires once per window, and again after the window resets. Sound and system notification follow Settings › Notifications."
	sw := func(key, id string, v *widget.Bool, label string) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Control: u.boolSwitch(id, v)}), alerts)
	}
	sw("usage.alerts", "settings:usage-thresholds", &s.thresholds, "When a threshold is crossed, and when a limit is reached")
	sw("usage.pace", "settings:usage-pace", &s.pace, "When a window will likely be full before it resets")
	sw("usage.reset", "settings:usage-reset", &s.reset, "When a window resets after a warning")
	b.Row(u.macRow("usage.sound", LookRow{ID: "settings:sound-usage", Label: "Usage sound", Control: u.sizedEditor("settings:sound-usage", &s.sound, "built-in", 300, true)}),
		"Empty for the built-in sound.")

	b.Group("agents", "Agents", nil)
	b.Row(u.macRow("usage.shares", LookRow{ID: "settings:usage-shares", Label: "Show each agent's share of the week", Control: u.boolSwitch("settings:usage-shares", &s.shares),
		Line: "Estimated, in the Agents and Spaces tool windows."}), "")
}
