package appsettings

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

const (
	pageGeneral       = "General"
	pageAgents        = "Agents"
	pageNotifications = "Notifications"
	pageKeymap        = "Keymap"
	pageTerminal      = "Terminal"
	pageEditor        = "Editor"
	pageDiff          = "Diff"
	pageReview        = "Review"
	pagePulls         = "Pull Requests"
	pageWorktrees     = "Worktrees"
	pageSandboxing    = "Sandboxing"
	pageGitHub        = "GitHub"
	pageConcierge     = "Concierge"
	pageSearch        = "Search"
	pageUsage         = "Usage"
)

var Rows = rows()

func RowsNow() []Row { return rows() }

func rows() []Row {
	var out []Row
	for _, page := range [][]Row{windowRows(), agentPageRows(), notificationRows(), keymapRows(), terminalRows(), editorRows(), diffRows(), reviewRows(), pullRows(), worktreeRows(), accountRows(), remEnvRows(), sandboxingRows(), conciergeRows(), githubRows(), codeHostRows(), mcpRows(), searchRows(), budgetRows(), usageRuleRows(), whileRows(), usageRows(), analyticsRows(), betaRows(), debugRows()} {
		out = append(out, page...)
	}
	for i := range out {
		out[i].Reach = reachOf(out[i].Key)
	}
	return out
}

func agentPageRows() []Row {
	rows := agentsRows()
	rows = append(rows, restartRows()...)
	rows = append(rows, agentTabRows()...)
	rows = append(rows, overviewRows()...)
	for i := range rows {
		rows[i].Was = pageGeneral
	}
	return append(rows, computerAwakeRows()...)
}

func windowRows() []Row {
	rows := []Row{
		choiceRow("appearance", pageGeneral, "Appearance", "Light or dark, or as macOS is.", AtOnce, choiceNeutral,
			choices(core.AppearanceAuto, "Auto", core.AppearanceLight, "Light", core.AppearanceDark, "Dark"),
			func(s *core.State) string { return cmp.Or(s.Settings.Appearance, core.AppearanceAuto) },
			func(_ *core.State, v string) core.Command { return core.SetAppearance{Mode: v} }),
		defaultChoiceRow("interface.font", pageGeneral, "Interface font", "", AtOnce, choiceNeutral,
			choices("Inter", "Inter", "IBM Plex Sans", "IBM Plex Sans"), "Inter",
			func(s *core.State) string { return s.Settings.UIFont },
			func(_ *core.State, v string) core.Command { return core.SetUIFont{Family: v} }),
		choiceRow("interface.zoom", pageGeneral, "Interface zoom", "", AtOnce, choiceNeutral,
			zoomChoices(),
			func(s *core.State) string { return strconv.Itoa(cmp.Or(s.Settings.InterfaceZoom, 100)) },
			func(_ *core.State, v string) core.Command {
				n, _ := strconv.Atoi(v)
				return core.SetInterfaceZoom{Percent: n}
			}),
		switchRow("interface.share_feedback", pageGeneral, "Share Feedback in the title bar", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.FeedbackIconOff },
			func(_ *core.State, b bool) core.Command { return core.SetFeedbackIcon{Off: !b} }),
		choiceRow("tabs.close_grace", pageGeneral, "Keep a closed tab's process", "Keeps the process alive so Undo restores the tab; Off kills it at once.", AtOnce, choiceNeutral,
			choices("off", "Off", "10", "10 s", "60", "1 min", "300", "5 min"),
			func(s *core.State) string {
				c := closeOf(s.Settings)
				if c.GraceOff {
					return "off"
				}
				return strconv.Itoa(c.Grace)
			},
			func(s *core.State, v string) core.Command {
				c := closeOf(s.Settings)
				c.GraceOff, c.Grace = v == "off", 0
				if !c.GraceOff {
					c.Grace, _ = strconv.Atoi(v)
				}
				return c
			}),
		switchRow("tabs.close_on_clean_exit", pageGeneral, "Close a tab when its program exits cleanly", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.CleanExitKeepsTab },
			func(s *core.State, b bool) core.Command { c := closeOf(s.Settings); c.CleanExitKeepsTab = !b; return c }),
		switchRow("tabs.shell_titles", pageGeneral, "Name shell tabs after the shell", "Keep the shell's name (zsh) instead of the running command's.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.FixedShellTitles },
			func(s *core.State, b bool) core.Command {
				return core.SetTabTitles{FixedShell: b, FixedAgent: s.Settings.FixedAgentTitles}
			}),
	}
	rows[1].AgentHelp = "Typeface for menus, tabs, and dialogs; empty for the default (Inter)."
	rows[2].AgentHelp = "Scale of the whole window, in percent."
	rows[3].AgentHelp = "The megaphone button in the title bar. Off hides the icon; Help › Share Feedback… (on a Mac) and Search still open it."
	rows[5].AgentHelp = "Programs ending without an error (/exit, Ctrl-D, exit) close their tab."
	return slices.Concat(rows[:4], sidebarRows(), rows[4:])
}

func agentTabRows() []Row {
	return []Row{
		switchRow("tabs.stop_working_agent", pageAgents, "Stop a working agent when its tab closes", "Sends Esc when closing a working agent's tab; off, it keeps running until the grace period ends.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.InterruptWorking },
			func(s *core.State, b bool) core.Command { c := closeOf(s.Settings); c.InterruptWorking = b; return c }),
		switchRow("tabs.agent_titles", pageAgents, "Name agent tabs after the agent", "Keep the agent's name (claude, codex) instead of the session title.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.FixedAgentTitles },
			func(s *core.State, b bool) core.Command {
				return core.SetTabTitles{FixedShell: s.Settings.FixedShellTitles, FixedAgent: b}
			}),
	}
}

func restartRows() []Row {
	sleep := choiceRow("agents.sleep_after", pageAgents, "Idle agents sleep after", "Stop idle background agents to save memory when many are running; typing or sending a prompt resumes them.", AtOnce, choiceNeutral,
		choices("never", "Never", "30m", "30 minutes", "1h", "1 hour", "4h", "4 hours", "24h", "1 day"),
		func(s *core.State) string { return core.SleepAfterKey(s.Settings.SleepAfterFor()) },
		func(_ *core.State, v string) core.Command {
			d, _ := core.SleepAfterOf(v)
			return core.SetSleepAfter{After: d}
		})
	sleep.AgentHelp = "Keeps the most recent agents awake (a third of the Mac's RAM in GB, at least 4), unless macOS says memory is short; Never disables sleep."
	return []Row{
		sleep,
		choiceRow("restart.working_agent", pageAgents, "A working agent", "What happens on relaunch to agents that were still working when bento quit.", NextStart, towards("resume"),
			choices("mark", "Waits, marked Interrupted", core.AfterRestartResume, "Is resumed at once", core.AfterRestartIdle, "Comes back idle"),
			func(s *core.State) string { return cmp.Or(s.Settings.AfterRestart, "mark") },
			func(s *core.State, v string) core.Command {
				if v == "mark" {
					v = core.AfterRestartMark
				}
				return core.SetRestartSettings{After: v, Prompt: s.Settings.ResumePromptText()}
			}),
		{Key: "restart.resume_prompt", Page: pageAgents, Label: "Resume prompt", Help: "Text sent to a resumed agent's session.", AgentHelp: "Empty uses the default, which notes that a restart interrupted the turn and asks to continue or repeat what was waiting.", Type: Text, Effect: NextStart, change: typed,
			get: func(s *core.State, _ string) string { return s.Settings.ResumePromptText() },
			set: func(s *core.State, _, v string) (core.Command, error) {
				return core.SetRestartSettings{After: s.Settings.AfterRestart, Prompt: cmp.Or(v, core.DefaultResumePrompt)}, nil
			}},
	}
}

func overviewRows() []Row {
	sendPause := choiceRow("overview.send_pause", pageAgents, "Card stays after a send", "", AtOnce, choiceNeutral,
		pauseChoices(),
		func(s *core.State) string { return seconds(s.Settings.SendPauseFor(false)) },
		func(s *core.State, v string) core.Command {
			return core.SetSendPauses{Send: pause(v), Working: s.Settings.SendPauseFor(true)}
		})
	sendPause.AgentHelp = "Seconds the Overview card remains visible after sending a prompt."
	workingPause := choiceRow("overview.working_pause", pageAgents, "After a send to a working agent", "Seconds the Overview card stays after sending to a working agent.", AtOnce, choiceNeutral,
		pauseChoices(),
		func(s *core.State) string { return seconds(s.Settings.SendPauseFor(true)) },
		func(s *core.State, v string) core.Command {
			return core.SetSendPauses{Send: s.Settings.SendPauseFor(false), Working: pause(v)}
		})
	workingPause.AgentHelp = "Claude queues prompts sent while it works."
	return []Row{sendPause, workingPause}
}

func closeOf(st core.Settings) core.SetCloseSettings {
	c := core.SetCloseSettings{CleanExitKeepsTab: st.CleanExitKeepsTab, GraceOff: st.CloseGraceOff, InterruptWorking: st.InterruptWorking}
	if !c.GraceOff {
		c.Grace = int(st.CloseGraceFor() / time.Second)
	}
	return c
}

func zoomChoices() []Choice {
	var out []Choice
	for z := core.MinInterfaceZoom; z <= core.MaxInterfaceZoom; z += core.InterfaceZoomStep {
		out = append(out, Choice{Value: strconv.Itoa(z), Label: strconv.Itoa(z) + "%"})
	}
	return out
}

func pauseChoices() []Choice {
	var out []Choice
	for p := time.Duration(0); p <= core.MaxSendPause; p += core.SendPauseStep {
		out = append(out, Choice{Value: seconds(p), Label: seconds(p) + " s"})
	}
	return out
}

func seconds(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', -1, 64) }

func pause(v string) time.Duration {
	n, _ := strconv.ParseFloat(v, 64)
	return time.Duration(n * float64(time.Second))
}

func notificationRows() []Row {
	notify := func(st core.Settings) core.SetNotifications {
		return core.SetNotifications{Sound: !st.SoundOff, Toast: !st.ToastOff, DonePath: st.SoundDone, InputPath: st.SoundInput, MessagePath: st.SoundMessage}
	}
	sound := func(key, label, agentHelp string, get func(core.Settings) string, set func(*core.SetNotifications, string)) Row {
		return Row{Key: key, Page: pageNotifications, Label: label, AgentHelp: agentHelp, Type: File, Effect: AtOnce, change: file,
			get: func(s *core.State, _ string) string { return get(s.Settings) },
			set: func(s *core.State, _, v string) (core.Command, error) {
				c := notify(s.Settings)
				set(&c, v)
				return c, nil
			}}
	}
	notice := switchRow("notifications.notice", pageNotifications, "Show a notice in the window", "", AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.NoticeOff },
		func(s *core.State, b bool) core.Command {
			return core.SetAnnounce{Notice: b, Pulse: !s.Settings.PulseOff}
		})
	notice.AgentHelp = "Shown top right while bento is in front when a background agent finishes or needs input."
	toast := switchRow("notifications.toast", pageNotifications, "Show a system notification", "", AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.ToastOff },
		func(s *core.State, b bool) core.Command { c := notify(s.Settings); c.Toast = b; return c })
	toast.AgentHelp = "Shown as a system notification when bento is in the background and a background agent finishes or needs input."
	return []Row{
		switchRow("notifications.sound", pageNotifications, "Play a sound", "When a background agent finishes or needs input.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.SoundOff },
			func(s *core.State, b bool) core.Command { c := notify(s.Settings); c.Sound = b; return c }),
		switchRow("notifications.dock_badge", pageNotifications, "Show the count on the Dock icon", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.DockBadgeOff },
			func(_ *core.State, b bool) core.Command { return core.SetDockBadge{On: b} }),
		notice,
		switchRow("notifications.pulse", pageNotifications, "Pulse the agent's status dot", "Pulses briefly when an agent finishes or needs input (disabled by Reduce motion).", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.PulseOff },
			func(s *core.State, b bool) core.Command {
				return core.SetAnnounce{Notice: !s.Settings.NoticeOff, Pulse: b}
			}),
		toast,
		muteRow(),
		sound("notifications.sound_needs_you", "Needs you sound", "Audio file played when an agent needs you; empty for the built-in.",
			func(st core.Settings) string { return st.SoundInput }, func(c *core.SetNotifications, v string) { c.InputPath = v }),
		sound("notifications.sound_finished", "Finished sound", "Audio file played when an agent finishes; empty for the built-in.",
			func(st core.Settings) string { return st.SoundDone }, func(c *core.SetNotifications, v string) { c.DonePath = v }),
		sound("notifications.sound_concierge", "Concierge sound", "Audio file played when the Concierge writes; empty for the built-in.",
			func(st core.Settings) string { return st.SoundMessage }, func(c *core.SetNotifications, v string) { c.MessagePath = v }),
		{Key: "notifications.sound_pull_requests", Page: pageNotifications, Label: "Pull request sound", AgentHelp: "Audio file played for pull request updates; empty for the built-in.", Type: File, Effect: AtOnce, change: file,
			get: func(s *core.State, _ string) string { return s.Settings.SoundPR },
			set: func(s *core.State, _, v string) (core.Command, error) {
				c := prNotifyOf(s.Settings)
				c.SoundPath = v
				return c, nil
			}},
	}
}

const (
	KeysAsWords   = "words"
	KeysAsSymbols = "symbols"
	KeysAsHelp    = "Shortcuts as words, such as Ctrl+4 or Shift+Cmd+T, or as the keyboard's symbols. Linux and Windows write words either way."
)

func keysAsOf(st core.Settings) string {
	if st.KeysAsSymbols {
		return KeysAsSymbols
	}
	return KeysAsWords
}

func keymapRows() []Row {
	return []Row{
		choiceRow("keymap.preset", pageKeymap, "Keymap preset", "Base keymap. Switching resets your custom shortcut changes.", AtOnce, choiceNeutral,
			choices(keymap.PresetJetBrains, "JetBrains", keymap.PresetPrefix, "Prefix"),
			func(s *core.State) string { return cmp.Or(s.Settings.KeymapPreset, keymap.DefaultPreset) },
			func(_ *core.State, v string) core.Command { return core.SetKeymapPreset{Name: v} }),
		choiceRow("keymap.keys_as", pageKeymap, "Show keys as", KeysAsHelp, AtOnce, choiceNeutral,
			choices(KeysAsWords, "Words", KeysAsSymbols, "Symbols"),
			func(s *core.State) string { return keysAsOf(s.Settings) },
			func(_ *core.State, v string) core.Command { return core.SetKeysAs{Symbols: v == KeysAsSymbols} }),
		{Key: "keymap.key_tips", Page: pageKeymap, Label: "Key tips", Help: keymap.KeyTipsLine, Type: Switch, Effect: AtOnce, change: switchNeutral,
			get: func(s *core.State, _ string) string { return strconv.FormatBool(!s.Settings.KeyTipsOff) },
			set: func(_ *core.State, _, v string) (core.Command, error) {
				b, err := parseBool(v)
				if err != nil {
					return nil, err
				}
				return core.SetKeyTips{On: b}, nil
			}},
		{Key: "keymap.held_keys", Page: pageKeymap, Label: keymap.HeldKeysLabel(), Help: keymap.HeldKeysLine(), Type: Switch, Effect: AtOnce, change: switchNeutral,
			get: func(s *core.State, _ string) string { return strconv.FormatBool(!s.Settings.HeldKeysOff) },
			set: func(_ *core.State, _, v string) (core.Command, error) {
				b, err := parseBool(v)
				if err != nil {
					return nil, err
				}
				return core.SetHeldKeys{On: b}, nil
			}},
		{Key: "keymap.shortcuts.*", Page: pageKeymap, Label: "Shortcut", AgentHelp: "Key is keymap.shortcuts.<action_id> (e.g. keymap.shortcuts.space.new). Value: chord like cmd+shift+t, empty for none, or \"default\" for the preset.", Type: Shortcut, Effect: AtOnce, change: rebinds,
			get: func(s *core.State, key string) string {
				km := keymap.Resolve(s.Settings.KeymapPreset, s.Settings.Keybindings)
				return km.Chord(keymap.Action(name("keymap.shortcuts.*", key))).Encode()
			},
			set: func(_ *core.State, key, v string) (core.Command, error) {
				action := name("keymap.shortcuts.*", key)
				if _, ok := keymap.Lookup(keymap.Action(action)); !ok {
					return nil, fmt.Errorf("no action is called %q (the Keymap page lists them)", action)
				}
				if strings.EqualFold(v, "default") {
					return core.ResetKeybinding{Action: action}, nil
				}
				c, err := keymap.Parse(v)
				if err != nil {
					return nil, err
				}
				return core.SetKeybinding{Action: action, Chord: c.Encode()}, nil
			},
			each: func(s *core.State) map[string]string {
				km := keymap.Resolve(s.Settings.KeymapPreset, s.Settings.Keybindings)
				out := make(map[string]string, len(keymap.Actions))
				for _, a := range keymap.Actions {
					out["keymap.shortcuts."+string(a.ID)] = km.Chord(a.ID).Encode()
				}
				return out
			}},
	}
}

func terminalRows() []Row {
	font := defaultChoiceRow("terminal.font", pageTerminal, "Font", "", AtOnce, choiceNeutral,
		choices("Source Code Pro", "Source Code Pro", "JetBrains Mono", "JetBrains Mono"), "Source Code Pro",
		func(s *core.State) string { return s.Settings.TerminalFont },
		func(_ *core.State, v string) core.Command { return core.SetTerminalFont{Family: v} })
	font.AgentHelp = "Terminal typeface; empty for the default (Source Code Pro)."
	weight := defaultChoiceRow("terminal.weight", pageTerminal, "Weight", "", AtOnce, choiceNeutral,
		choices("Light", "Light", "Regular", "Regular", "Medium", "Medium"), "Regular",
		func(s *core.State) string { return s.Settings.TerminalWeight },
		func(_ *core.State, v string) core.Command { return core.SetTerminalWeight{Weight: v} })
	weight.AgentHelp = "Terminal font weight preset; empty for the default (Regular)."
	typedAgents := choiceRow("terminal.typed_agents", pageTerminal, "claude, codex and opencode you type in a shell tab", "Run typed agent commands as bento agent tabs (with hooks, tools, and space account) or plainly as typed.", AtOnce, ranked(core.TypedAgentsPlain, core.TypedAgentsStart),
		choices(core.TypedAgentsStart, "Start as bento's agents", core.TypedAgentsPlain, "Start as typed"),
		func(s *core.State) string { return core.TypedAgentsValue(s.Settings) },
		func(_ *core.State, v string) core.Command {
			return core.SetTypedAgents{Plain: v == core.TypedAgentsPlain}
		})
	typedAgents.AgentHelp = "\"Start as bento's agents\" converts the shell tab into an agent tab until it exits, with session tracking and effort."
	return []Row{
		switchRow("terminal.block_agent_escape", pageTerminal, "Block Esc in agent terminals", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.BlockAgentEscape },
			func(_ *core.State, b bool) core.Command { return core.SetBlockAgentEscape{Enabled: b} }),
		font,
		{Key: "terminal.font_size", Page: pageTerminal, Label: "Size (points)", AgentHelp: "Terminal text size in points (8–32); empty for the default.", Type: Number, Min: core.MinTerminalFontSize, Max: core.MaxTerminalFontSize, Effect: AtOnce, change: numberNeutral,
			get: func(s *core.State, _ string) string { return sizeText(s.Settings.TerminalFontSize) },
			set: func(_ *core.State, _, v string) (core.Command, error) {
				n, _, err := number(v, "pt", core.MinTerminalFontSize, core.MaxTerminalFontSize)
				if err != nil {
					return nil, err
				}
				return core.SetTerminalFontSize{Size: n}, nil
			}},
		weight,
		choiceRow("terminal.thickness", pageTerminal, "Thickness", "Each step makes the strokes a tenth heavier or lighter. 0 is the default.", AtOnce, choiceNeutral,
			thicknessChoices(),
			func(s *core.State) string { return strconv.Itoa(s.Settings.TerminalThickness) },
			func(_ *core.State, v string) core.Command {
				n, _ := strconv.Atoi(v)
				return core.SetTerminalThickness{Thickness: n}
			}),
		choiceRow("terminal.colours", pageTerminal, "Colours", "Background colour reported to programs: match the window or always dark.", AtOnce, choiceNeutral,
			choices(core.TerminalColoursMatch, "Match appearance", core.TerminalColoursDark, "Always dark"),
			func(s *core.State) string { return cmp.Or(s.Settings.TerminalColours, core.TerminalColoursMatch) },
			func(_ *core.State, v string) core.Command { return core.SetTerminalColours{Mode: v} }),
		switchRow("terminal.copy_on_select", pageTerminal, "Copy what I select", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.NoCopyOnSelect },
			func(_ *core.State, b bool) core.Command { return core.SetCopyOnSelect{Off: !b} }),
		switchRow("terminal.secure_prompts", pageTerminal, "Turn on secure input at password prompts", "Blocks other apps from reading password prompts (sudo, ssh). macOS only.", AtOnce, onTighter,
			func(st core.Settings) bool { return !st.NoSecurePrompts },
			func(_ *core.State, b bool) core.Command { return core.SetSecurePrompts{Off: !b} }),
		switchRow("terminal.secure_keyboard_entry", pageTerminal, "Secure Keyboard Entry", "Block other apps from reading keystrokes while bento is focused (may break text expanders and auto-type). macOS only.", AtOnce, onTighter,
			func(st core.Settings) bool { return st.SecureKeyboardEntry },
			func(_ *core.State, b bool) core.Command { return core.SetSecureKeyboardEntry{On: b} }),
		switchRow("terminal.shell_integration", pageTerminal, "Say how a long shell command ended", "Uses bento's shell startup file to report exit codes of long commands (zsh, bash, fish).", NewShells, onLooser,
			func(st core.Settings) bool { return !st.ShellIntegrationOff },
			func(_ *core.State, b bool) core.Command { return core.SetShellIntegration{Off: !b} }),
		typedAgents,
		switchRow("terminal.offer_rerun", pageTerminal, "Offer to run again what a shell tab was running", "A reopened shell tab offers its command again; nothing runs by itself.", NextStart, switchNeutral,
			func(st core.Settings) bool { return !st.NoShellRerun },
			func(_ *core.State, b bool) core.Command { return core.SetShellRerun{Off: !b} }),
	}
}

func thicknessChoices() []Choice {
	var out []Choice
	for th := core.MinTerminalThickness; th <= core.MaxTerminalThickness; th++ {
		label := fmt.Sprintf("%+d", th)
		switch {
		case th == 0:
			label = "0"
		case th < 0:
			label = fmt.Sprintf("−%d", -th)
		}
		out = append(out, Choice{Value: strconv.Itoa(th), Label: label})
	}
	return out
}
