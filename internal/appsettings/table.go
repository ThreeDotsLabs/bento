package appsettings

import (
	"cmp"
	"fmt"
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
	pageSearch        = "Search"
	pageUsage         = "Usage"
)

var Rows = rows()

func RowsNow() []Row { return rows() }

func rows() []Row {
	var out []Row
	for _, page := range [][]Row{windowRows(), agentPageRows(), notificationRows(), keymapRows(), terminalRows(), editorRows(), diffRows(), reviewRows(), pullRows(), worktreeRows(), accountRows(), remEnvRows(), sandboxingRows(), githubRows(), searchRows(), budgetRows(), usageRuleRows(), whileRows(), usageRows(), analyticsRows(), betaRows(), debugRows()} {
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
	return rows
}

func windowRows() []Row {
	return []Row{
		choiceRow("appearance", pageGeneral, "Appearance", "Light or dark, or as macOS is.", AtOnce, choiceNeutral,
			choices(core.AppearanceAuto, "Auto", core.AppearanceLight, "Light", core.AppearanceDark, "Dark"),
			func(s *core.State) string { return cmp.Or(s.Settings.Appearance, core.AppearanceAuto) },
			func(_ *core.State, v string) core.Command { return core.SetAppearance{Mode: v} }),
		defaultChoiceRow("interface.font", pageGeneral, "Interface font", "Typeface of the window's own text (menus, tabs, dialogs); empty for the default.", AtOnce, choiceNeutral,
			choices("Inter", "Inter", "IBM Plex Sans", "IBM Plex Sans"), "Inter",
			func(s *core.State) string { return s.Settings.UIFont },
			func(_ *core.State, v string) core.Command { return core.SetUIFont{Family: v} }),
		choiceRow("interface.zoom", pageGeneral, "Interface zoom", "Size of the whole window, in percent.", AtOnce, choiceNeutral,
			zoomChoices(),
			func(s *core.State) string { return strconv.Itoa(cmp.Or(s.Settings.InterfaceZoom, 100)) },
			func(_ *core.State, v string) core.Command {
				n, _ := strconv.Atoi(v)
				return core.SetInterfaceZoom{Percent: n}
			}),
		switchRow("interface.share_feedback", pageGeneral, "Share Feedback in the title bar", "The megaphone beside the bell, which opens Share Feedback; off, Help › Share Feedback… (on a Mac) and Search still open it.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.FeedbackIconOff },
			func(_ *core.State, b bool) core.Command { return core.SetFeedbackIcon{Off: !b} }),
		choiceRow("tabs.close_grace", pageGeneral, "Keep a closed tab's process", "How long a closed tab's process is kept, so Undo brings the tab back as it was; Off kills it at once.", AtOnce, choiceNeutral,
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
		switchRow("tabs.close_on_clean_exit", pageGeneral, "Close a tab when its program exits cleanly", "A program that ends without an error (/exit, Ctrl-D, exit) closes its tab.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.CleanExitKeepsTab },
			func(s *core.State, b bool) core.Command { c := closeOf(s.Settings); c.CleanExitKeepsTab = !b; return c }),
		switchRow("tabs.shell_titles", pageGeneral, "Name shell tabs after the shell", "A shell tab keeps its shell's name (zsh), not the running command's.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.FixedShellTitles },
			func(s *core.State, b bool) core.Command {
				return core.SetTabTitles{FixedShell: b, FixedAgent: s.Settings.FixedAgentTitles}
			}),
	}
}

func agentTabRows() []Row {
	return []Row{
		switchRow("tabs.stop_working_agent", pageAgents, "Stop a working agent when its tab closes", "Closing an agent's tab while it works sends it Esc; off, it works on until its process is let go.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.InterruptWorking },
			func(s *core.State, b bool) core.Command { c := closeOf(s.Settings); c.InterruptWorking = b; return c }),
		switchRow("tabs.agent_titles", pageAgents, "Name agent tabs after the agent", "An agent's tab keeps the agent's name (claude, codex), not its session's.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.FixedAgentTitles },
			func(s *core.State, b bool) core.Command {
				return core.SetTabTitles{FixedShell: s.Settings.FixedShellTitles, FixedAgent: b}
			}),
	}
}

func restartRows() []Row {
	return []Row{
		choiceRow("agents.sleep_after", pageAgents, "Idle agents sleep after", "How long an agent idles off screen before its process ends to free the Mac's memory, only while more agents run than the Mac keeps awake (a third of its memory in GB, at least 4) or macOS says memory is short, the longest idle first: its tab keeps its last screen, and a key typed into it or a prompt sent to it wakes it, its conversation resumed. A launch leaves such agents asleep. Never: every agent runs, and every one starts at a launch.", AtOnce, choiceNeutral,
			choices("never", "Never", "30m", "30 minutes", "1h", "1 hour", "4h", "4 hours", "24h", "1 day"),
			func(s *core.State) string { return core.SleepAfterKey(s.Settings.SleepAfterFor()) },
			func(_ *core.State, v string) core.Command {
				d, _ := core.SleepAfterOf(v)
				return core.SetSleepAfter{After: d}
			}),
		choiceRow("restart.working_agent", pageAgents, "A working agent", "What an agent that was working when bento quit, its turn cut off, does at the next start: marked, resumed at once with the resume prompt typed unasked, or idle.", NextStart, towards("resume"),
			choices("mark", "Waits, marked Interrupted", core.AfterRestartResume, "Is resumed at once", core.AfterRestartIdle, "Comes back idle"),
			func(s *core.State) string { return cmp.Or(s.Settings.AfterRestart, "mark") },
			func(s *core.State, v string) core.Command {
				if v == "mark" {
					v = core.AfterRestartMark
				}
				return core.SetRestartSettings{After: v, Prompt: s.Settings.ResumePromptText()}
			}),
		{Key: "restart.resume_prompt", Page: pageAgents, Label: "Resume prompt", Help: "What a resumed agent is sent, typed into its session as you would type it; empty for the default, which says a restart cut the turn off and asks again what waited on you.", Type: Text, Effect: NextStart, change: typed,
			get: func(s *core.State, _ string) string { return s.Settings.ResumePromptText() },
			set: func(s *core.State, _, v string) (core.Command, error) {
				return core.SetRestartSettings{After: s.Settings.AfterRestart, Prompt: cmp.Or(v, core.DefaultResumePrompt)}, nil
			}},
	}
}

func overviewRows() []Row {
	return []Row{
		choiceRow("overview.send_pause", pageAgents, "Card stays after a send", "How long the Overview's card stays after a send, in seconds.", AtOnce, choiceNeutral,
			pauseChoices(),
			func(s *core.State) string { return seconds(s.Settings.SendPauseFor(false)) },
			func(s *core.State, v string) core.Command {
				return core.SetSendPauses{Send: pause(v), Working: s.Settings.SendPauseFor(true)}
			}),
		choiceRow("overview.working_pause", pageAgents, "…while the agent works", "How long the Overview's card stays after a send to a working agent, in seconds; Claude queues what you send while it works.", AtOnce, choiceNeutral,
			pauseChoices(),
			func(s *core.State) string { return seconds(s.Settings.SendPauseFor(true)) },
			func(s *core.State, v string) core.Command {
				return core.SetSendPauses{Send: s.Settings.SendPauseFor(false), Working: pause(v)}
			}),
	}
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
	sound := func(key, label, help string, get func(core.Settings) string, set func(*core.SetNotifications, string)) Row {
		return Row{Key: key, Page: pageNotifications, Label: label, Help: help, Type: File, Effect: AtOnce, change: file,
			get: func(s *core.State, _ string) string { return get(s.Settings) },
			set: func(s *core.State, _, v string) (core.Command, error) {
				c := notify(s.Settings)
				set(&c, v)
				return c, nil
			}}
	}
	return []Row{
		switchRow("notifications.sound", pageNotifications, "Play a sound", "Play a sound when a background agent finishes or needs input.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.SoundOff },
			func(s *core.State, b bool) core.Command { c := notify(s.Settings); c.Sound = b; return c }),
		switchRow("notifications.dock_badge", pageNotifications, "Show the count on the Dock icon", "The Dock icon counts what waits for you.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.DockBadgeOff },
			func(_ *core.State, b bool) core.Command { return core.SetDockBadge{On: b} }),
		switchRow("notifications.notice", pageNotifications, "Show a notice in the window", "Show a notice top right when a background agent finishes or needs input while the app is in front.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.NoticeOff },
			func(s *core.State, b bool) core.Command {
				return core.SetAnnounce{Notice: b, Pulse: !s.Settings.PulseOff}
			}),
		switchRow("notifications.pulse", pageNotifications, "Pulse the agent's status dot", "Pulse the agent's status dot for a few seconds when it finishes or needs input; held still with Reduce motion.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.PulseOff },
			func(s *core.State, b bool) core.Command {
				return core.SetAnnounce{Notice: !s.Settings.NoticeOff, Pulse: b}
			}),
		switchRow("notifications.toast", pageNotifications, "Show a system notification", "Show a system notification when a background agent finishes or needs input and the window is in the background.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.ToastOff },
			func(s *core.State, b bool) core.Command { c := notify(s.Settings); c.Toast = b; return c }),
		muteRow(),
		sound("notifications.sound_needs_you", "Needs you sound", "The file played when an agent needs you; empty for the built-in.",
			func(st core.Settings) string { return st.SoundInput }, func(c *core.SetNotifications, v string) { c.InputPath = v }),
		sound("notifications.sound_finished", "Finished sound", "The file played when an agent finishes; empty for the built-in.",
			func(st core.Settings) string { return st.SoundDone }, func(c *core.SetNotifications, v string) { c.DonePath = v }),
		sound("notifications.sound_concierge", "Concierge sound", "The file played when the Concierge writes; empty for the built-in.",
			func(st core.Settings) string { return st.SoundMessage }, func(c *core.SetNotifications, v string) { c.MessagePath = v }),
		{Key: "notifications.sound_pull_requests", Page: pageNotifications, Label: "Pull request sound", Help: "The file played for news about your pull requests; empty for the built-in.", Type: File, Effect: AtOnce, change: file,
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
		choiceRow("keymap.preset", pageKeymap, "Keymap preset", "The base keymap. Switching drops the user's own shortcut changes.", AtOnce, choiceNeutral,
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
		{Key: "keymap.shortcuts.*", Page: pageKeymap, Label: "Shortcut", Help: "An action's shortcut, by the action's id (keymap.shortcuts.space.new): a chord such as cmd+shift+t, empty for none, default for the preset's.", Type: Shortcut, Effect: AtOnce, change: rebinds,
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
	return []Row{
		switchRow("terminal.block_agent_escape", pageTerminal, "Block Esc in agent terminals", "Esc in an agent's terminal doesn't reach the agent.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.BlockAgentEscape },
			func(_ *core.State, b bool) core.Command { return core.SetBlockAgentEscape{Enabled: b} }),
		defaultChoiceRow("terminal.font", pageTerminal, "Font", "Typeface of the terminals; empty for the default.", AtOnce, choiceNeutral,
			choices("JetBrains Mono", "JetBrains Mono", "Source Code Pro", "Source Code Pro"), "JetBrains Mono",
			func(s *core.State) string { return s.Settings.TerminalFont },
			func(_ *core.State, v string) core.Command { return core.SetTerminalFont{Family: v} }),
		{Key: "terminal.font_size", Page: pageTerminal, Label: "Size (points)", Help: "Text size of every terminal in points (8–32); empty for the default.", Type: Number, Min: core.MinTerminalFontSize, Max: core.MaxTerminalFontSize, Effect: AtOnce, change: numberNeutral,
			get: func(s *core.State, _ string) string { return sizeText(s.Settings.TerminalFontSize) },
			set: func(_ *core.State, _, v string) (core.Command, error) {
				n, _, err := number(v, "pt", core.MinTerminalFontSize, core.MaxTerminalFontSize)
				if err != nil {
					return nil, err
				}
				return core.SetTerminalFontSize{Size: n}, nil
			}},
		defaultChoiceRow("terminal.weight", pageTerminal, "Weight", "Weight preset of terminal text; empty for the default.", AtOnce, choiceNeutral,
			choices("Light", "Light", "Regular", "Regular", "Medium", "Medium"), "Regular",
			func(s *core.State) string { return s.Settings.TerminalWeight },
			func(_ *core.State, v string) core.Command { return core.SetTerminalWeight{Weight: v} }),
		choiceRow("terminal.thickness", pageTerminal, "Thickness", "Ink of terminal, editor and diff text in steps of a tenth; 0 draws what Ghostty draws.", AtOnce, choiceNeutral,
			thicknessChoices(),
			func(s *core.State) string { return strconv.Itoa(s.Settings.TerminalThickness) },
			func(_ *core.State, v string) core.Command {
				n, _ := strconv.Atoi(v)
				return core.SetTerminalThickness{Thickness: n}
			}),
		choiceRow("terminal.colours", pageTerminal, "Colours", "The background programs that ask the terminal get: the window's appearance, or always dark.", AtOnce, choiceNeutral,
			choices(core.TerminalColoursMatch, "Match appearance", core.TerminalColoursDark, "Always dark"),
			func(s *core.State) string { return cmp.Or(s.Settings.TerminalColours, core.TerminalColoursMatch) },
			func(_ *core.State, v string) core.Command { return core.SetTerminalColours{Mode: v} }),
		switchRow("terminal.copy_on_select", pageTerminal, "Copy what I select", "Text selected with the mouse goes to the clipboard.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.NoCopyOnSelect },
			func(_ *core.State, b bool) core.Command { return core.SetCopyOnSelect{Off: !b} }),
		switchRow("terminal.secure_prompts", pageTerminal, "Turn on secure input at password prompts", "While a terminal with your keys asks for a password (sudo, ssh), other apps on this Mac can't read what you type. macOS only.", AtOnce, onTighter,
			func(st core.Settings) bool { return !st.NoSecurePrompts },
			func(_ *core.State, b bool) core.Command { return core.SetSecurePrompts{Off: !b} }),
		switchRow("terminal.secure_keyboard_entry", pageTerminal, "Secure Keyboard Entry", "While bento is in front, other apps on this Mac can't read anything you type in it, as bento › Secure Keyboard Entry. Some apps that read keys (text expanders, password managers' typing) can't work with bento then. macOS only.", AtOnce, onTighter,
			func(st core.Settings) bool { return st.SecureKeyboardEntry },
			func(_ *core.State, b bool) core.Command { return core.SetSecureKeyboardEntry{On: b} }),
		switchRow("terminal.shell_integration", pageTerminal, "Say how a long shell command ended", "zsh, bash and fish start with bento's startup file, which reports each command's end and exit code: a long one that ends says how.", NewShells, onLooser,
			func(st core.Settings) bool { return !st.ShellIntegrationOff },
			func(_ *core.State, b bool) core.Command { return core.SetShellIntegration{Off: !b} }),
		choiceRow("terminal.typed_agents", pageTerminal, "claude, codex and opencode you type in a shell tab", "Start as bento's agents: with an agent tab's hooks, bento's tools, session, effort and the space's account, and the tab becomes an agent tab until it ends. Start as typed: exactly what you typed.", AtOnce, ranked(core.TypedAgentsPlain, core.TypedAgentsStart),
			choices(core.TypedAgentsStart, "Start as bento's agents", core.TypedAgentsPlain, "Start as typed"),
			func(s *core.State) string { return core.TypedAgentsValue(s.Settings) },
			func(_ *core.State, v string) core.Command {
				return core.SetTypedAgents{Plain: v == core.TypedAgentsPlain}
			}),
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
			label = "Ghostty"
		case th < 0:
			label = fmt.Sprintf("−%d", -th)
		}
		out = append(out, Choice{Value: strconv.Itoa(th), Label: label})
	}
	return out
}
