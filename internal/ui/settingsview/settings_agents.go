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
		fmt.Sprintf("An agent idle off screen this long has its process ended, its sandbox's container with it, but the %d most recently active stay awake (a third of this Mac's memory in GB), unless macOS says memory is short. Its tab keeps its last screen; a key typed into it or a prompt sent to it wakes it, its conversation resumed. One that works, asks, or left something running never sleeps, and takes none of the %[1]d places. A launch leaves such agents asleep. Never: every agent runs, and all of them start at a launch.", keepAwake()))

	b.Group("restart", "After Bento restarts", nil)
	after := []popItem{
		{id: "mark", words: "Waits, marked Interrupted"},
		{id: "resume", words: "Is resumed at once", caution: true},
		{id: "idle", words: "Comes back idle"},
	}
	b.Row(u.macRow("restart.working_agent", LookRow{ID: "settings:after-restart", Label: "A working agent", Control: u.enumPopUp("settings:after-restart", &s.afterRestart, after)}),
		"An agent that was working when Bento quit. Quitting Bento ends the process of every agent that runs inside Bento; the ones that go on in the background work on, and this doesn't touch them. Each session is resumed at the next start and waits at its prompt, but a turn that was running is gone. Is marked Interrupted and waits for Resume, is resumed at once (types the prompt below without asking), or comes back idle, with no mark.")
	prompt := LookRow{ID: "settings:resume-prompt", Label: "Resume prompt", Control: u.resumePromptField, Problem: s.bad["settings:resume-prompt"]}
	if s.afterRestart.Value != "resume" {
		prompt.Grey = "Used when a working agent is resumed at once."
	}
	b.Row(u.macRow("restart.resume_prompt", prompt), "Typed into the session as you would type it.")
	if rolling, ok := u.RollingRowWords(""); ok {
		b.Row(LookRow{ID: "settings:mac-rolling", Label: "Version", Control: func(gtx layout.Context) layout.Dimensions {
			if s.macRollingNow.Clicked(gtx) {
				u.AskForceRolling("", "")
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("settings:mac-rolling-words", u.Label(theme.FontUI, theme.TextSize, theme.Text, rolling).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.rowButton(gtx, &s.macRollingNow, "btn:mac-rolling-now", "Restart Now…")
					})
				}),
			)
		}}, "What went on in the background through Bento's update restarts, each when it is idle, to get what the update gives a start.")
	}

	if waits := u.HelperWaitsWords(); waits != "" {
		b.Row(LookRow{ID: "settings:helper-waits", Label: "Daemon update", Control: u.Area("settings:helper-waits-words", u.Label(theme.FontUI, theme.TextSize, theme.Batch, waits).Layout)},
			"Bento's daemon of an older Bento can't hand what it keeps to this one: replacing it restarts every agent and shell tab it keeps, so When Idle waits until none of them works.")
	}

	u.daemonRows(b)

	b.Group("agent-tabs", "Agent tabs", nil)
	stop := LookRow{ID: "settings:close-interrupt", Label: "Stop a working agent when its tab closes", Control: u.boolSwitch("settings:close-interrupt", &s.closeInterrupt)}
	if !s.closeInterrupt.Value {
		stop.Line = "Off: it works on until the process is let go."
	}
	b.Row(u.macRow("tabs.stop_working_agent", stop), "It is sent Esc.")
	b.Row(u.macRow("tabs.agent_titles", LookRow{ID: "settings:fixed-agent-titles", Label: "Name agent tabs after the agent", Control: u.boolSwitch("settings:fixed-agent-titles", &s.fixedAgent)}),
		"claude, codex: not the session.")

	b.Group("overview", "Overview", nil)
	b.Row(u.macRow("overview.send_pause", LookRow{ID: "settings:send-pause", Label: "Card stays after a send", Control: u.pausePopUp("settings:send-pause", &s.sendPause)}),
		"After a send in the Overview the card stays a moment, fading, so you can type more: a key or a click in it keeps it. 0 s: it leaves at once.")
	b.Row(u.macRow("overview.working_pause", LookRow{ID: "settings:working-pause", Label: "…while the agent works", Control: u.pausePopUp("settings:working-pause", &s.workingPause), Line: "Claude queues what you send while it works."}),
		"How long the card stays after a send to a working agent.")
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
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return u.lookEditor(gtx, "settings:resume-prompt", &u.Settings.resumePrompt, core.DefaultResumePrompt, true)
}

func (u *SettingsView) daemonRows(b *PageRows) {
	r := u.DaemonRow()
	b.Group("background", "In the background", nil)
	row := LookRow{ID: "settings:daemon", Label: "Bento's daemon", Says: r.Value}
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
				return layout.Inset{Top: 2}.Layout(gtx, u.Area("settings:daemon-meta", u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, r.Meta).Layout))
			}),
		)
	}
	b.Row(row, r.Detail+" "+r.Meta)
}
