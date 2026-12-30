package settingsview

import (
	"image"
	"sort"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type stagedChange struct {
	pages []uiview.SettingsPage
	cmd   core.Command
}

func (u *SettingsView) stagedChanges() []stagedChange {
	s := &u.Settings
	st := u.State().Settings
	var out []stagedChange
	add := func(p uiview.SettingsPage, cmds ...core.Command) {
		for _, c := range cmds {
			out = append(out, stagedChange{pages: []uiview.SettingsPage{p}, cmd: c})
		}
	}
	if cmd, ok := s.sb.command(u.State().Sandboxing); ok {
		add(uiview.PageSandboxing, cmd)
	}
	add(uiview.PageKeymap, u.keymapChanges()...)
	want := core.SetNotifications{Sound: s.sound.Value, Toast: s.toast.Value, DonePath: strings.TrimSpace(s.doneSound.Text()), InputPath: strings.TrimSpace(s.inputSound.Text()), MessagePath: strings.TrimSpace(s.messageSound.Text())}
	have := core.SetNotifications{Sound: !st.SoundOff, Toast: !st.ToastOff, DonePath: st.SoundDone, InputPath: st.SoundInput, MessagePath: st.SoundMessage}
	if want != have {
		add(uiview.PageNotifications, want)
	}
	if s.notice.Value == st.NoticeOff || s.pulse.Value == st.PulseOff {
		add(uiview.PageNotifications, core.SetAnnounce{Notice: s.notice.Value, Pulse: s.pulse.Value})
	}
	if s.dockBadge.Value == st.DockBadgeOff {
		add(uiview.PageNotifications, core.SetDockBadge{On: s.dockBadge.Value})
	}
	if s.analytics.Value == st.AnalyticsOff {
		add(uiview.PageAnalytics, core.SetAnalytics{On: s.analytics.Value})
	}
	if s.askNotToTrack.Value != st.AskNotToTrack {
		add(uiview.PageAnalytics, core.SetAskNotToTrack{On: s.askNotToTrack.Value})
	}
	if want, have := s.prNotify(), PrNotifyOf(st); want != have {
		var pages []uiview.SettingsPage
		if want.SoundPath != have.SoundPath {
			pages = append(pages, uiview.PageNotifications)
		}
		if have.SoundPath = want.SoundPath; want != have {
			pages = append(pages, uiview.PagePulls)
		}
		out = append(out, stagedChange{pages: pages, cmd: want})
	}
	if s.channels.Value != st.Channels {
		add(uiview.PageReview, core.SetChannels{On: s.channels.Value})
	}
	if s.betaChanged(st) {
		add(uiview.PageBeta, s.betaCommand())
	}
	if want, have := s.closeCommand(), closeCommandOf(st); want != have {
		var pages []uiview.SettingsPage
		if want.InterruptWorking != have.InterruptWorking {
			pages = append(pages, uiview.PageAgents)
		}
		if have.InterruptWorking = want.InterruptWorking; want != have {
			pages = append(pages, uiview.PageGeneral)
		}
		out = append(out, stagedChange{pages: pages, cmd: want})
	}
	if c := (core.SetPushSettings{NoCheck: !s.pushCheck.Value, NoReuse: !s.pushReuse.Value, ShowOutput: s.pushOutput.Value}); c != (core.SetPushSettings{NoCheck: st.PushNoCheck, NoReuse: st.PushNoReuse, ShowOutput: st.PushShowOutput}) {
		add(uiview.PageWorktrees, c)
	}
	if s.lastPlace.Value == st.LastPlaceOff {
		add(uiview.PageWorktrees, core.SetLastPlace{On: s.lastPlace.Value})
	}
	if s.removeBackground.Value == st.RemoveForeground {
		add(uiview.PageWorktrees, core.SetRemoveSettings{Foreground: !s.removeBackground.Value})
	}
	if c := s.restartCommand(); c != (core.SetRestartSettings{After: st.AfterRestart, Prompt: st.ResumePromptText()}) {
		add(uiview.PageAgents, c)
	}
	if d, ok := core.SleepAfterOf(s.sleepAfter.Value); ok && d != st.SleepAfterFor() {
		add(uiview.PageAgents, core.SetSleepAfter{After: d})
	}
	if c, ok := s.awake.command(st.ComputerAwake); ok {
		add(uiview.PageAgents, c)
	}
	if s.feedbackIcon.Value == st.FeedbackIconOff {
		add(uiview.PageGeneral, core.SetFeedbackIcon{Off: !s.feedbackIcon.Value})
	}
	for _, t := range s.sidebar {
		if t.on != st.InSidebar(t.key) {
			add(uiview.PageGeneral, core.SetSidebarWindow{Window: t.key, Off: !t.on})
		}
	}
	if s.fixedShell.Value != st.FixedShellTitles || s.fixedAgent.Value != st.FixedAgentTitles {
		var pages []uiview.SettingsPage
		if s.fixedAgent.Value != st.FixedAgentTitles {
			pages = append(pages, uiview.PageAgents)
		}
		if s.fixedShell.Value != st.FixedShellTitles {
			pages = append(pages, uiview.PageGeneral)
		}
		out = append(out, stagedChange{pages: pages, cmd: core.SetTabTitles{FixedShell: s.fixedShell.Value, FixedAgent: s.fixedAgent.Value}})
	}
	if prefs, ok := s.Usage.command(); ok && prefs != prefsCommand(st.UsagePrefs()) {
		add(uiview.PageUsage, prefs)
	}
	add(uiview.PageUsage, s.Usage.Budgets.Commands(st)...)
	add(uiview.PageTerminal, s.terminalCommands(st)...)
	if c := (core.SetLocalCommands{Off: !s.localCommands.Value, NoLog: !s.commandLog.Value}); c != (core.SetLocalCommands{Off: st.NoLocalCommands, NoLog: st.NoCommandLog}) {
		add(uiview.PageSearch, c)
	}
	if c, ok := s.diffSizeCommand(st); ok {
		add(uiview.PageDiff, c)
	}
	add(uiview.PageReview, s.review.commands(st.Review)...)
	add(uiview.PageReview, s.views.treeCommands(st)...)
	add(uiview.PageAgents, s.views.agentCommands(u.State().Sidebar)...)
	if want, have := s.fresh.staged(st.Freshness), st.Freshness; want != have {
		var pages []uiview.SettingsPage
		if freshPulls(have, want) != have {
			pages = append(pages, uiview.PagePulls)
		}
		if freshPulls(want, have) != have {
			pages = append(pages, uiview.PageWorktrees)
		}
		out = append(out, stagedChange{pages: pages, cmd: core.SetFreshnessSettings{Settings: want}})
	}
	add(uiview.PageMCP, s.mcp.commands(u.State())...)
	add(uiview.PagePermissions, s.perms.commands(u.State())...)
	add(uiview.PageGitHub, s.github.commands(u.State())...)
	if want := s.concierge.staged(); !sameConcierge(want, st.Concierge) {
		add(uiview.PageConcierge, core.SetConciergeSettings{Settings: want, From: core.ChoiceFromSettings})
	}
	if off := !s.concierge.suggestions.Value; off != st.Suggestions.Off {
		add(uiview.PageConcierge, core.SetSuggestionsOff{Off: off})
	}
	if v := s.Appearance.Value; v != AppearanceKey(st.Appearance) {
		add(uiview.PageGeneral, core.SetAppearance{Mode: v})
	}
	family := s.UiFont.Value
	if family == string(theme.UI) {
		family = ""
	}
	if family != st.UIFont {
		add(uiview.PageGeneral, core.SetUIFont{Family: family})
	}
	if s.zoom != u.InterfaceZoom() {
		add(uiview.PageGeneral, core.SetInterfaceZoom{Percent: s.zoom})
	}
	if s.sendPause != st.SendPauseFor(false) || s.workingPause != st.SendPauseFor(true) {
		add(uiview.PageAgents, core.SetSendPauses{Send: s.sendPause, Working: s.workingPause})
	}
	if v := s.TermColours.Value; v != terminalColoursKey(st.TerminalColours) {
		add(uiview.PageTerminal, core.SetTerminalColours{Mode: v})
	}
	if mode := s.liveMode.Value; mode != "" && mode != u.LiveMode() {
		add(uiview.PageDiff, core.SetLiveChanges{Mode: mode})
	}
	if s.diffWrap.Value != st.DiffWrap {
		add(uiview.PageDiff, core.SetDiffWrap{On: s.diffWrap.Value})
	}
	if want := s.Editor.Staged(st.Editor); !uiview.SameEditorSettings(want, st.Editor) {
		add(uiview.PageEditor, core.SetEditorSettings{Editor: want})
	}
	return out
}

func freshPulls(to, from core.FreshnessSettings) core.FreshnessSettings {
	to.PRSuggest = from.PRSuggest
	return to
}

func (u *SettingsView) keymapChanges() []core.Command {
	s := &u.Settings
	var out []core.Command
	if on := s.views.keyTips.Value; on == u.State().Settings.KeyTipsOff {
		out = append(out, core.SetKeyTips{On: on})
	}
	if on := s.views.heldKeys.Value; on == u.State().Settings.HeldKeysOff {
		out = append(out, core.SetHeldKeys{On: on})
	}
	if sym := s.views.keysSymbols; sym != u.State().Settings.KeysAsSymbols {
		out = append(out, core.SetKeysAs{Symbols: sym})
	}
	same := s.preset == u.Km().Preset
	if !same {
		out = append(out, core.SetKeymapPreset{Name: s.preset})
	}
	actions := make([]string, 0, len(s.pending))
	for a := range s.pending {
		actions = append(actions, string(a))
	}
	sort.Strings(actions)
	for _, a := range actions {
		have, has := "", false
		if same {
			have, has = u.State().Settings.Keybindings[a]
		}
		switch c := s.pending[keymap.Action(a)]; {
		case c == nil && has:
			out = append(out, core.ResetKeybinding{Action: a})
		case c != nil && (!has || have != *c):
			out = append(out, core.SetKeybinding{Action: a, Chord: *c})
		}
	}
	return out
}

func (u *SettingsView) changedPages() map[uiview.SettingsPage]bool {
	out := map[uiview.SettingsPage]bool{}
	for _, c := range u.stagedChanges() {
		for _, p := range c.pages {
			out[p] = true
		}
	}
	return out
}

func (u *SettingsView) leaveSettings(then func()) {
	u.Settings.Win.Leaving = true
	u.CloseDialog()
	if then != nil {
		then()
	}
}

func (u *SettingsView) changedMark(gtx layout.Context, id string) layout.Dimensions {
	return kit.LabelledBox("settings-changed:"+id, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(6)
		kit.FillEllipse(gtx, image.Rectangle{Max: image.Pt(d, d)}, theme.Accent)
		return layout.Dimensions{Size: image.Pt(d, d)}
	})(gtx)
}

func changedCount(n int) string {
	if n == 0 {
		return ""
	}
	return kit.Plural(n, "page", "pages") + " changed"
}
