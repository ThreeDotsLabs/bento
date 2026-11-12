package ui

import (
	"strconv"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type usageSettings struct {
	show, compact           widget.Bool
	warn, alert             widget.Editor
	thresholds, pace, reset widget.Bool
	shares                  widget.Bool
	sound                   widget.Editor
	barMenu                 menu
	barBtn                  widget.Clickable
}

var usageBarChoices = []struct {
	compact bool
	label   string
}{
	{false, "all windows"},
	{true, "session and the tightest weekly"},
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

func (u *UI) usagePage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.usage
	s.barMenu.area.Activation = pointer.ButtonPrimary
	s.barMenu.area.AbsolutePosition = true
	s.barBtn.Clicked(gtx)
	b := u.newRows(pageUsage)
	u.usageRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) usageRows(b *pageRows) {
	s := &u.settings.usage
	number := func(id string, ed *widget.Editor) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(48), gtx.Dp(48)
			return u.inputBox(gtx, u.fieldBorder(gtx, "settings:usage-warn", ed), theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := u.editor(ed, "")
				es.Font = theme.FontMono
				es.TextSize = theme.TextSize
				es.Color = theme.Text
				es.SelectionColor = theme.TextSelection
				return u.area(id, es.Layout)(gtx)
			})
		}
	}

	b.section("limits", "Claude usage limits")
	b.note("The plan's rate-limit windows, read the way Claude Code's /usage does. Reading them needs your Claude login from the Keychain; macOS asks once, for \"security\".")
	b.widget(12, u.checkbox("settings:usage-show", &s.show, "Show usage in the status bar"))
	b.entry("settings:usage-show", "Show usage in the status bar")
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		var items []menuItem
		for _, c := range usageBarChoices {
			items = append(items, menuItem{id: "usage-bar:" + strings.Fields(c.label)[0], label: c.label, action: func() { s.compact.Value = c.compact }})
		}
		current := usageBarChoices[0].label
		if s.compact.Value {
			current = usageBarChoices[1].label
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "Status bar shows").Layout),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(260), gtx.Dp(260)
				return s.barMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return s.barBtn.Layout(gtx, labelled("settings:usage-bar", func(gtx layout.Context) layout.Dimensions {
						return u.inputBox(gtx, theme.BorderLight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, current).Layout),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, u.icons.dropdown, theme.IconChevron) }),
							)
						})
					}))
				}, items)
			}),
		)
	})
	b.entry("settings:usage-bar", "Status bar shows: all windows, or session and the tightest weekly")

	b.section("thresholds", "Thresholds")
	b.note("Colour the status bar and send the alerts below. Percent of a window used; warn below alert.")
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "Warn at").Layout),
			hspace(8), layout.Rigid(number("settings:usage-warn", &s.warn)), hspace(6),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, "%").Layout),
			hspace(20),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "Alert at").Layout),
			hspace(8), layout.Rigid(number("settings:usage-alert", &s.alert)), hspace(6),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, "%").Layout),
			hspace(16),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "amber · red").Layout),
		)
	})
	b.entry("settings:usage-warn", "Warn at")
	b.entry("settings:usage-alert", "Alert at")
	b.problem("settings:usage-warn")

	b.section("alerts", "Alerts")
	b.note("Each fires once per window, and again after the window resets. Sound and system notification follow Settings › Notifications.")
	b.check("settings:usage-thresholds", &s.thresholds, "When a threshold is crossed, and when a limit is reached")
	b.check("settings:usage-pace", &s.pace, "When a window will run out before it resets, at the current pace")
	b.check("settings:usage-reset", &s.reset, "When a window resets after a warning")
	b.widget(12, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Constraints.Max.X, gtx.Dp(420))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return u.field("settings:sound-usage", "Usage sound", &s.sound, "built-in", false)(gtx)
	})
	b.entry("settings:sound-usage", "Usage sound")

	b.section("agents", "Agents")
	b.check("settings:usage-shares", &s.shares, "Show each agent's estimated share of the week in the Agents and Spaces tool windows")
}
