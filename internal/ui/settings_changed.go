package ui

import (
	"image"
	"sort"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type stagedChange struct {
	pages []settingsPage
	cmd   core.Command
}

func (u *UI) stagedChanges() []stagedChange {
	s := &u.settings
	st := u.state.Settings
	var out []stagedChange
	add := func(p settingsPage, cmds ...core.Command) {
		for _, c := range cmds {
			out = append(out, stagedChange{pages: []settingsPage{p}, cmd: c})
		}
	}
	if cmd, ok := s.sb.command(u.state.Sandboxing); ok {
		add(pageSandboxing, cmd)
	}
	add(pageKeymap, u.keymapChanges()...)
	want := core.SetNotifications{Sound: s.sound.Value, Toast: s.toast.Value, DonePath: strings.TrimSpace(s.doneSound.Text()), InputPath: strings.TrimSpace(s.inputSound.Text()), MessagePath: strings.TrimSpace(s.messageSound.Text())}
	have := core.SetNotifications{Sound: !st.SoundOff, Toast: !st.ToastOff, DonePath: st.SoundDone, InputPath: st.SoundInput, MessagePath: st.SoundMessage}
	if want != have {
		add(pageNotifications, want)
	}
	if s.notice.Value == st.NoticeOff || s.pulse.Value == st.PulseOff {
		add(pageNotifications, core.SetAnnounce{Notice: s.notice.Value, Pulse: s.pulse.Value})
	}
	if s.dockBadge.Value == st.DockBadgeOff {
		add(pageNotifications, core.SetDockBadge{On: s.dockBadge.Value})
	}
	if want, have := s.prNotify(), prNotifyOf(st); want != have {
		var pages []settingsPage
		if want.SoundPath != have.SoundPath {
			pages = append(pages, pageNotifications)
		}
		if have.SoundPath = want.SoundPath; want != have {
			pages = append(pages, pagePulls)
		}
		out = append(out, stagedChange{pages: pages, cmd: want})
	}
	if s.channels.Value != st.Channels {
		add(pageReview, core.SetChannels{On: s.channels.Value})
	}
	if s.betaChanged(st) {
		add(pageBeta, s.betaCommand())
	}
	if c := s.closeCommand(); c != closeCommandOf(st) {
		add(pageGeneral, c)
	}
	if c := (core.SetPushSettings{NoCheck: !s.pushCheck.Value, NoReuse: !s.pushReuse.Value, ShowOutput: s.pushOutput.Value}); c != (core.SetPushSettings{NoCheck: st.PushNoCheck, NoReuse: st.PushNoReuse, ShowOutput: st.PushShowOutput}) {
		add(pageWorktrees, c)
	}
	if s.removeBackground.Value == st.RemoveForeground {
		add(pageWorktrees, core.SetRemoveSettings{Foreground: !s.removeBackground.Value})
	}
	if c := s.restartCommand(); c != (core.SetRestartSettings{After: st.AfterRestart, Prompt: st.ResumePromptText()}) {
		add(pageGeneral, c)
	}
	if s.fixedShell.Value != st.FixedShellTitles || s.fixedAgent.Value != st.FixedAgentTitles {
		add(pageGeneral, core.SetTabTitles{FixedShell: s.fixedShell.Value, FixedAgent: s.fixedAgent.Value})
	}
	if prefs, ok := s.usage.command(); ok && prefs != prefsCommand(st.UsagePrefs()) {
		add(pageUsage, prefs)
	}
	add(pageTerminal, s.terminalCommands(st)...)
	if c := (core.SetLocalCommands{Off: !s.localCommands.Value, NoLog: !s.commandLog.Value}); c != (core.SetLocalCommands{Off: st.NoLocalCommands, NoLog: st.NoCommandLog}) {
		add(pageSearch, c)
	}
	if c, ok := s.diffSizeCommand(st); ok {
		add(pageDiff, c)
	}
	add(pageReview, s.review.commands(st.Review)...)
	if want, have := s.fresh.staged(st.Freshness), st.Freshness; want != have {
		var pages []settingsPage
		if freshPulls(have, want) != have {
			pages = append(pages, pagePulls)
		}
		if freshPulls(want, have) != have {
			pages = append(pages, pageWorktrees)
		}
		out = append(out, stagedChange{pages: pages, cmd: core.SetFreshnessSettings{Settings: want}})
	}
	add(pageMCP, s.mcp.commands(u.state)...)
	add(pagePermissions, s.perms.commands(u.state)...)
	add(pageGitHub, s.github.commands(u.state)...)
	if want := s.concierge.staged(); !sameConcierge(want, st.Concierge) {
		add(pageConcierge, core.SetConciergeSettings{Settings: want})
	}
	if v := s.appearance.Value; v != appearanceKey(st.Appearance) {
		add(pageGeneral, core.SetAppearance{Mode: v})
	}
	family := s.uiFont.Value
	if family == string(theme.UI) {
		family = ""
	}
	if family != st.UIFont {
		add(pageGeneral, core.SetUIFont{Family: family})
	}
	if s.zoom != u.interfaceZoom() {
		add(pageGeneral, core.SetInterfaceZoom{Percent: s.zoom})
	}
	if s.sendPause != st.SendPauseFor(false) || s.workingPause != st.SendPauseFor(true) {
		add(pageGeneral, core.SetSendPauses{Send: s.sendPause, Working: s.workingPause})
	}
	if v := s.termColours.Value; v != terminalColoursKey(st.TerminalColours) {
		add(pageTerminal, core.SetTerminalColours{Mode: v})
	}
	if mode := s.liveMode.Value; mode != "" && mode != u.liveMode() {
		add(pageDiff, core.SetLiveChanges{Mode: mode})
	}
	if s.diffWrap.Value != st.DiffWrap {
		add(pageDiff, core.SetDiffWrap{On: s.diffWrap.Value})
	}
	if want := s.editor.staged(st.Editor); !sameEditorSettings(want, st.Editor) {
		add(pageEditor, core.SetEditorSettings{Editor: want})
	}
	return out
}

func freshPulls(to, from core.FreshnessSettings) core.FreshnessSettings {
	to.PRSlim, to.PRSuggest = from.PRSlim, from.PRSuggest
	return to
}

func (u *UI) keymapChanges() []core.Command {
	s := &u.settings
	var out []core.Command
	same := s.preset == u.km().Preset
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
			have, has = u.state.Settings.Keybindings[a]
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

func (u *UI) changedPages() map[settingsPage]bool {
	out := map[settingsPage]bool{}
	for _, c := range u.stagedChanges() {
		for _, p := range c.pages {
			out[p] = true
		}
	}
	return out
}

func (u *UI) leaveSettings(then func()) {
	u.settings.win.leaving = true
	u.closeDialog()
	if then != nil {
		then()
	}
}

func (u *UI) changedMark(gtx layout.Context, id string) layout.Dimensions {
	return labelledBox("settings-changed:"+id, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(6)
		fillEllipse(gtx, image.Rectangle{Max: image.Pt(d, d)}, theme.Accent)
		return layout.Dimensions{Size: image.Pt(d, d)}
	})(gtx)
}

func changedCount(n int) string {
	if n == 0 {
		return ""
	}
	return plural(n, "page", "pages") + " changed"
}
