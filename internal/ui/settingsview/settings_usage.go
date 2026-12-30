package settingsview

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type usageSettings struct {
	show, compact           widget.Bool
	warn, alert             widget.Editor
	thresholds, pace, reset widget.Bool
	shares                  widget.Bool
	sound                   widget.Editor
	tab                     widget.Clickable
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

	b.Group("limits", "In the status bar", nil)
	const limits = "The plan's rate-limit windows, as its agents report them while they work."
	b.Row(u.macRow("usage.show", LookRow{ID: "settings:usage-show", Label: "Show usage in the status bar", Control: u.boolSwitch("settings:usage-show", &s.show)}), limits)
	bar := []popItem{{id: "all", words: "All windows"}, {id: "session", words: "Session and the tightest weekly"}}
	barOn := 0
	if s.compact.Value {
		barOn = 1
	}
	b.Row(u.macRow("usage.compact", LookRow{ID: "settings:usage-bar", Label: "Status bar shows", Named: "Status bar shows: all windows, or session and the tightest weekly",
		Control: u.choicePopUp("settings:usage-bar", bar, barOn, func(i int) { s.compact.Value = i == 1 })}), "")

	b.Group("alerts", "Warn me", nil)
	b.Place("thresholds")
	field := func(id string, ed *widget.Editor) layout.Widget {
		return u.sharedEditor(id, "settings:usage-warn", ed, 52)
	}
	words := func(w string) layout.Widget { return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, w).Layout }
	mark := func(key string) layout.Widget { return u.macRow(key, LookRow{}).Word }
	b.Row(LookRow{ID: "settings:usage-warn", Label: "When a limit reaches", Named: "Warn at", Problem: u.Settings.bad["settings:usage-warn"],
		Line: "The status bar turns amber at the first, red at the second.",
		Control: controls(field("settings:usage-warn", &s.warn), words("%, then"), field("settings:usage-alert", &s.alert), words("%"),
			mark("usage.warn"), mark("usage.alert"))},
		"Colour the status bar and send the alerts below. Percent of a window used; warn below alert.")
	b.Found("settings:usage-alert", "Alert at", "The status bar turns red. Percent of a window used.")
	const alerts = "Each fires once per window, and again after the window resets. Sound and system notification follow Settings › Notifications."
	sw := func(key, id string, v *widget.Bool, label, line string) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Line: line, Control: u.boolSwitch(id, v)}), alerts)
	}
	sw("usage.alerts", "settings:usage-thresholds", &s.thresholds, "Alert when a limit fills up", "At both percentages above, and when it is full.")
	sw("usage.pace", "settings:usage-pace", &s.pace, "Alert when it will run out early", "When your agents' pace would use it up before it resets.")
	sw("usage.reset", "settings:usage-reset", &s.reset, "Alert when it resets", "Only after a warning.")
	b.Row(u.macRow("usage.sound", LookRow{ID: "settings:sound-usage", Label: "Usage sound", Line: "A sound file's path. Empty for the built-in sound.", Control: u.sizedEditor("settings:sound-usage", &s.sound, "Built-in", 300, kit.FieldCodeAsked)}),
		"Empty for the built-in sound.")

	b.Group("agents", "In the lists", nil)
	b.Row(u.macRow("usage.shares", LookRow{ID: "settings:usage-shares", Label: "Show each agent's share of the week", Control: u.boolSwitch("settings:usage-shares", &s.shares),
		Line: "Estimated, in the Agents and Spaces tool windows."}), "")
}

func (u *SettingsView) usageTabButton(gtx layout.Context) layout.Dimensions {
	c := &u.Settings.Usage.tab
	if c.Clicked(gtx) {
		u.CloseDialog()
		u.Sink().Push(core.OpenUsageTab{})
	}
	return u.SmallButton(gtx, c, "btn:settings-usage-tab", "Open the Usage Tab", false)
}
