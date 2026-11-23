package settingsview

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) generalPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageGeneral)
	u.generalRows(b)
	return u.LayoutRows(gtx, b)
}

var zoomSteps = func() []int {
	var out []int
	for z := core.MinInterfaceZoom; z <= core.MaxInterfaceZoom; z += core.InterfaceZoomStep {
		out = append(out, z)
	}
	return out
}()

var pauseSteps = func() []time.Duration {
	var out []time.Duration
	for p := time.Duration(0); p <= core.MaxSendPause; p += core.SendPauseStep {
		out = append(out, p)
	}
	return out
}()

func (u *SettingsView) generalRows(b *PageRows) {
	s := &u.Settings
	b.Group("look", "Look", nil)
	b.Row(u.macRow("appearance", LookRow{ID: "settings:appearance", Label: "Appearance", Control: u.AppearanceTiles}),
		"Auto, Light or Dark. Auto follows macOS (System Settings › Appearance) and switches while bento runs.")
	var faces, ids []string
	for _, tf := range theme.UIFamilies {
		faces = append(faces, string(tf))
		ids = append(ids, strings.ToLower(strings.ReplaceAll(string(tf), " ", "-")))
	}
	font := func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, f := range faces {
			if s.UiFont.Value == f {
				on = i
			}
		}
		return u.LookTrack(gtx, "settings:ui-font", ids, faces, on, func(i int) { s.UiFont.Value = faces[i] })
	}
	b.Row(u.macRow("interface.font", LookRow{ID: "settings:ui-font", Label: "Interface font", Control: font}),
		strings.Join(faces, " or ")+". The typeface of menus, tabs and dialogs. Both are bundled, nothing needs installing; terminals and code keep theirs (Settings › Terminal).")
	b.Row(u.macRow("interface.zoom", LookRow{ID: "settings:zoom", Label: "Interface zoom", Control: u.zoomPopUp, Line: zoomLine(u.Hint(keymap.ZoomInterfaceIn), u.Hint(keymap.ZoomInterfaceOut), u.Hint(keymap.ZoomInterfaceReset))}),
		"Size of the whole window, in percent. Every text, row and icon of the window at once.")

	b.Group("tabs", "Tabs", nil)
	b.Row(u.macRow("tabs.close_grace", LookRow{ID: "settings:close-grace", Label: "Keep a closed tab's process",
		Control: u.enumTrack("settings:close-grace", &s.closeGrace, []string{"off", "10", "60", "300"}, []string{"Off", "10 s", "1 min", "5 min"}),
		Line:    "Undo brings a closed tab back while its process is kept."}),
		"Off kills it at once; ⌘E can still resume an agent's session.")
	b.Row(u.macRow("tabs.close_on_clean_exit", LookRow{ID: "settings:clean-exit-close", Label: "Close a tab when its program exits cleanly", Control: u.boolSwitch("settings:clean-exit-close", &s.cleanExitClose)}),
		"/exit, Ctrl-D, exit.")
	stop := LookRow{ID: "settings:close-interrupt", Label: "Stop a working agent when its tab closes", Control: u.boolSwitch("settings:close-interrupt", &s.closeInterrupt)}
	if !s.closeInterrupt.Value {
		stop.Line = "Off: it works on until the process is let go."
	}
	b.Row(u.macRow("tabs.stop_working_agent", stop), "It is sent Esc.")
	b.Row(u.macRow("tabs.shell_titles", LookRow{ID: "settings:fixed-shell-titles", Label: "Name shell tabs after the shell", Control: u.boolSwitch("settings:fixed-shell-titles", &s.fixedShell)}),
		"zsh, not the running command.")
	b.Row(u.macRow("tabs.agent_titles", LookRow{ID: "settings:fixed-agent-titles", Label: "Name agent tabs after the agent", Control: u.boolSwitch("settings:fixed-agent-titles", &s.fixedAgent)}),
		"claude, codex: not the session.")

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
		fmt.Sprintf("While more than %d agents run (a third of this Mac's memory in GB) or macOS says memory is short, an agent idle off screen this long has its process ended, its sandbox's container with it, the longest idle first. Its tab keeps its last screen; a key typed into it or a prompt sent to it wakes it, its conversation resumed. One that works, asks, or left something running never sleeps. A launch leaves such agents asleep. Never: every agent runs, and all of them start at a launch.", keepAwake()))

	b.Group("restart", "After bento restarts", nil)
	after := []popItem{
		{id: "mark", words: "Waits, marked Interrupted"},
		{id: "resume", words: "Is resumed at once", caution: true},
		{id: "idle", words: "Comes back idle"},
	}
	b.Row(u.macRow("restart.working_agent", LookRow{ID: "settings:after-restart", Label: "A working agent", Control: u.enumPopUp("settings:after-restart", &s.afterRestart, after)}),
		"An agent that was working when bento quit. Quitting bento ends every agent's process. Each session is resumed at the next start and waits at its prompt, but a turn that was running is gone. Is marked Interrupted and waits for Resume, is resumed at once (types the prompt below without asking), or comes back idle, with no mark.")
	prompt := LookRow{ID: "settings:resume-prompt", Label: "Resume prompt", Control: u.resumePromptField, Problem: s.bad["settings:resume-prompt"]}
	if s.afterRestart.Value != "resume" {
		prompt.Grey = "Used when a working agent is resumed at once."
	}
	b.Row(u.macRow("restart.resume_prompt", prompt), "Typed into the session as you would type it.")

	b.Group("overview", "Overview", nil)
	b.Row(u.macRow("overview.send_pause", LookRow{ID: "settings:send-pause", Label: "Card stays after a send", Control: u.pausePopUp("settings:send-pause", &s.sendPause)}),
		"After a send in the Overview the card stays a moment, fading, so you can type more: a key or a click in it keeps it. 0 s: it leaves at once.")
	b.Row(u.macRow("overview.working_pause", LookRow{ID: "settings:working-pause", Label: "…while the agent works", Control: u.pausePopUp("settings:working-pause", &s.workingPause), Line: "Claude queues what you send while it works."}),
		"How long the card stays after a send to a working agent.")
}

func (u *SettingsView) zoomPopUp(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	items := make([]popItem, len(zoomSteps))
	on := -1
	for i, z := range zoomSteps {
		items[i] = popItem{id: strconv.Itoa(z), words: strconv.Itoa(z) + "%"}
		if z == s.zoom {
			on = i
		}
	}
	return u.choicePopUp("settings:zoom", items, on, func(i int) { s.zoom = zoomSteps[i] })(gtx)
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

func zoomLine(in, out, reset string) string {
	if in == "" || out == "" {
		return ""
	}
	s := in + " and " + out + " step it from anywhere"
	if reset != "" {
		s += "; " + reset + " goes back to 100%"
	}
	return s + "."
}

func (u *SettingsView) resumePromptField(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return u.lookEditor(gtx, "settings:resume-prompt", &u.Settings.resumePrompt, core.DefaultResumePrompt, true)
}
