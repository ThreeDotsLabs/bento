package settingsview

import (
	"fmt"
	"strconv"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) agentsPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageAgents)
	u.agentsRows(b)
	return u.LayoutRows(gtx, b)
}

var pauseSteps = func() []time.Duration {
	var out []time.Duration
	for p := time.Duration(0); p <= core.MaxSendPause; p += core.SendPauseStep {
		out = append(out, p)
	}
	return out
}()

func (u *SettingsView) agentsRows(b *PageRows) {
	s := &u.Settings
	u.agentsPanelRows(b)

	b.Group("sleep", "Idle agents", nil)
	sleep := []popItem{
		{id: "never", words: "Never"},
		{id: "30m", words: "30 minutes"},
		{id: "1h", words: "1 hour"},
		{id: "4h", words: "4 hours"},
		{id: "24h", words: "1 day"},
	}
	b.Row(u.macRow("agents.sleep_after", LookRow{ID: "settings:sleep-after", Label: "Idle agents sleep after", Control: u.enumPopUp("settings:sleep-after", &s.sleepAfter, sleep)}),
		fmt.Sprintf("Stops idle background agents (and their containers) after this delay, keeping the %d most recent awake unless memory is low. Typing in a sleeping tab resumes it.", keepAwake()))

	b.Group("restart", "When bento quits", nil)
	after := []popItem{
		{id: "mark", words: "Waits, marked Interrupted"},
		{id: "resume", words: "Is resumed at once", caution: true},
		{id: "idle", words: "Comes back idle"},
	}
	b.Row(u.macRow("restart.working_agent", LookRow{ID: "settings:after-restart", Label: "A working agent", Control: u.enumPopUp("settings:after-restart", &s.afterRestart, after)}),
		"Applies to agents running inside bento when bento quits (background agents keep running untouched). Sessions resume at the prompt on restart, though an interrupted turn is lost.")
	prompt := LookRow{ID: "settings:resume-prompt", Label: "Resume prompt", Control: u.resumePromptField, Problem: s.bad["settings:resume-prompt"]}
	if s.afterRestart.Value != "resume" {
		prompt.Grey = "Used when a working agent is resumed at once."
	}
	b.Row(u.macRow("restart.resume_prompt", prompt), "Prompt sent automatically when resuming an interrupted agent.")
	if rolling, ok := u.RollingRowWords(""); ok {
		b.Row(LookRow{ID: "settings:mac-rolling", Label: "Version", Control: func(gtx layout.Context) layout.Dimensions {
			if s.macRollingNow.Clicked(gtx) {
				u.AskForceRolling("", "")
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("settings:mac-rolling-words", u.Label(theme.FontUI, theme.TextSize, theme.Text, rolling).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if off := u.RollingNowOff(""); off != "" {
							return u.DisabledRowButton(gtx, "btn:mac-rolling-now", "Restart Now…", off)
						}
						return u.rowButton(gtx, &s.macRollingNow, "btn:mac-rolling-now", "Restart Now…")
					})
				}),
			)
		}}, "Background tabs kept across an update restart once idle to pick up the new version.")
	}

	if waits := u.HelperWaitsWords(); waits != "" {
		b.Row(LookRow{ID: "settings:helper-waits", Label: "Daemon update", Control: func(gtx layout.Context) layout.Dimensions {
			if s.helperUpdateNow.Clicked(gtx) {
				u.AskUpdateHelperNow()
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("settings:helper-waits-words", u.Label(theme.FontUI, theme.TextSize, theme.Batch, waits).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.rowButton(gtx, &s.helperUpdateNow, "btn:helper-update-now", "Update Now…")
					})
				}),
			)
		}},
			"An older bento daemon can't hand off its tabs to this version: replacing it restarts kept agent and shell tabs, so When Idle waits until all agents are idle.")
	}

	u.daemonRows(b)
	u.awakeRows(b)

	b.Group("agent-tabs", "In a tab", nil)
	stop := LookRow{ID: "settings:close-interrupt", Label: "Stop a working agent when its tab closes", Control: u.boolSwitch("settings:close-interrupt", &s.closeInterrupt)}
	if !s.closeInterrupt.Value {
		stop.Line = "When off, the agent continues in the background."
	}
	b.Row(u.macRow("tabs.stop_working_agent", stop), "Sends Esc to interrupt the agent.")
	b.Row(u.macRow("tabs.agent_titles", LookRow{ID: "settings:fixed-agent-titles", Label: "Name agent tabs after the agent", Control: u.boolSwitch("settings:fixed-agent-titles", &s.fixedAgent)}),
		"Shows the agent name (e.g., claude, codex) instead of the session title.")

	b.Group("overview", "After a send from the Overview", nil)
	b.Row(u.macRow("overview.send_pause", LookRow{ID: "settings:send-pause", Label: "Card stays after a send", Control: u.pausePopUp("settings:send-pause", &s.sendPause)}),
		"Keeps the Overview card open briefly after sending, so you can add more. Typing or clicking keeps it open; 0 closes it immediately.")
	b.Row(u.macRow("overview.working_pause", LookRow{ID: "settings:working-pause", Label: "After a send to a working agent", Control: u.pausePopUp("settings:working-pause", &s.workingPause), Line: "claude queues what you send while it works."}),
		"")
}

func (u *SettingsView) pausePopUp(id string, staged *time.Duration) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		items := make([]popItem, len(pauseSteps))
		on := -1
		for i, p := range pauseSteps {
			items[i] = popItem{id: strconv.Itoa(int(p / time.Millisecond)), words: strconv.FormatFloat(p.Seconds(), 'f', -1, 64) + " s"}
			if p == *staged {
				on = i
			}
		}
		return u.choicePopUp(id, items, on, func(i int) { *staged = pauseSteps[i] })(gtx)
	}
}

func (u *SettingsView) resumePromptField(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return u.textAreaField("settings:resume-prompt", "", &u.Settings.resumePrompt, core.DefaultResumePrompt)(gtx)
}

func (u *SettingsView) daemonRows(b *PageRows) {
	r := u.DaemonRow()
	b.Place("background")
	row := LookRow{ID: "settings:daemon", Label: "bento's daemon", Says: r.Value}
	if r.Amber {
		amber := theme.Caution
		row.SaysInk = &amber
	}
	row.LineW = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.Detail == "" {
					return layout.Dimensions{}
				}
				return u.Area("setting-line:settings:daemon", u.NoteColour(r.Detail, theme.TextDim))(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.Meta == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 2}.Layout(gtx, u.Area("settings:daemon-meta", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Meta).Layout))
			}),
		)
	}
	b.Row(row, r.Detail+" "+r.Meta)
}
