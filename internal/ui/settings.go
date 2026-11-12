package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type settingsPage int

const (
	pageGeneral settingsPage = iota
	pageKeymap
	pageTerminal
	pageDiff
	pageReview
	pageWorktrees
	pageConcierge
	pageUsage
	pageDebug
	pageSandboxing
	pageSpaces
	pageEditor
	pageSearch
	pageNotifications
	pagePulls
	pageAccounts
	pageBeta
	pageMCP
	pageGitHub
	pagePermissions
	pageHistory
)

var settingsPages = []struct {
	page     settingsPage
	id, name string
}{
	{pageGeneral, "general", "General"},
	{pageNotifications, "notifications", "Notifications"},
	{pageKeymap, "keymap", "Keymap"},
	{pageTerminal, "terminal", "Terminal"},
	{pageEditor, "editor", "Editor"},
	{pageDiff, "diff", "Diff"},
	{pageReview, "review", "Review"},
	{pagePulls, "pull-requests", "Pull Requests"},
	{pageWorktrees, "worktrees", "Worktrees"},
	{pageSpaces, "spaces", "Spaces"},
	{pageAccounts, "accounts", "Accounts"},
	{pageSandboxing, "sandboxing", "Sandboxing"},
	{pagePermissions, "permissions", "Permissions"},
	{pageHistory, "history", "History"},
	{pageMCP, "mcp", "MCP Sign-ins"},
	{pageGitHub, "github", "GitHub"},
	{pageSearch, "search", "Search"},
	{pageConcierge, "concierge", "Concierge"},
	{pageUsage, "usage", "Usage"},
	{pageBeta, "beta", "Beta"},
	{pageDebug, "debug", "Debug"},
}

func pageFeature(p settingsPage) (core.BetaFeature, bool) {
	switch p {
	case pageConcierge:
		return core.BetaConcierge, true
	case pageMCP:
		return core.BetaMCP, true
	case pageHistory:
		return core.BetaConfigure, true
	}
	return "", false
}

func pageName(p settingsPage) string {
	for _, sp := range settingsPages {
		if sp.page == p {
			return sp.name
		}
	}
	return ""
}

type settingsState struct {
	page    settingsPage
	mcp     mcpSettings
	github  githubSettings
	perms   permsSettings
	preset  string
	pending map[keymap.Action]*string
	search  widget.Editor
	list    widget.List
	focused bool

	presetMenu menu
	presetBtn  widget.Clickable
	presetWas  *presetUndo
	presetBack widget.Clickable
	resetAll   widget.Clickable
	rows       map[keymap.Action]*settingsRow
	pageBtns   []widget.Clickable
	ok, apply  widget.Clickable
	cancel     widget.Clickable
	changed    map[settingsPage]bool
	lists      map[settingsPage]*widget.List
	jump       settingsJump
	landed     landing
	find       settingsFind
	history    historyPage
	bad        map[string]string
	badPages   []settingsPage

	sound, toast                                                                                            widget.Bool
	mute, unmute                                                                                            widget.Clickable
	muteMenu                                                                                                menu
	notice, pulse                                                                                           widget.Bool
	dockBadge                                                                                               widget.Bool
	betaOn                                                                                                  []widget.Bool
	notifyOS, notifyTest                                                                                    widget.Clickable
	prOn, prComments, prBots, prReviews, prChecks, prWeak, prPass, prAfter, prAfterPass, prAfterPush, prAsk widget.Bool
	prSound                                                                                                 widget.Editor
	prLogin                                                                                                 widget.Clickable
	channels                                                                                                widget.Bool
	closeGrace                                                                                              widget.Enum
	cleanExitClose                                                                                          widget.Bool
	closeInterrupt                                                                                          widget.Bool
	pushCheck, pushReuse, pushOutput                                                                        widget.Bool
	removeBackground                                                                                        widget.Bool
	afterRestart                                                                                            widget.Enum
	resumePrompt                                                                                            widget.Editor
	fixedShell, fixedAgent                                                                                  widget.Bool
	doneSound, inputSound, messageSound                                                                     widget.Editor
	blockAgentEscape                                                                                        widget.Bool
	shellRerun                                                                                              widget.Bool
	shellIntegration                                                                                        widget.Bool
	copyOnSelect                                                                                            widget.Bool
	localCommands, commandLog                                                                               widget.Bool
	termFont                                                                                                widget.Enum
	termWeight                                                                                              widget.Enum
	termThickness                                                                                           widget.Enum
	termSize                                                                                                widget.Editor
	diffSize                                                                                                widget.Editor
	liveMode                                                                                                widget.Enum
	appearance, termColours                                                                                 widget.Enum
	uiFont                                                                                                  widget.Enum
	zoom                                                                                                    int
	zoomBtns                                                                                                []widget.Clickable
	diffWrap                                                                                                widget.Bool
	sendPause, workingPause                                                                                 time.Duration
	sendPauseBtns, workingPauseBtns                                                                         []widget.Clickable
	editor                                                                                                  editorSettingsForm
	usage                                                                                                   usageSettings
	review                                                                                                  reviewSettings
	concierge                                                                                               conciergeSettings
	fresh                                                                                                   freshSettings
	sb                                                                                                      sandboxSettings
	acc                                                                                                     accountsPage
	sbList                                                                                                  widget.List
	spaces                                                                                                  spacesSettings
	capture                                                                                                 captureState
	capturing                                                                                               bool
	captureOK                                                                                               widget.Clickable
	captureRm                                                                                               widget.Clickable
	captureNo                                                                                               widget.Clickable
	reassign                                                                                                widget.Clickable
	leave                                                                                                   widget.Clickable
	captTag                                                                                                 int
	captureAt                                                                                               time.Time
	flame                                                                                                   *flameChart
	debugTab                                                                                                int
	debugTabs                                                                                               []widget.Clickable
	perf                                                                                                    perfView
	win                                                                                                     settingsWin
}

type settingsRow struct {
	cell  widget.Clickable
	reset widget.Clickable
}

func (u *UI) seedSettingsForm(state *core.State) {
	u.settings.search.SingleLine = true
	u.settings.find.ed.SingleLine = true
	u.settings.list.Axis = layout.Vertical
	u.settings.pageBtns = make([]widget.Clickable, len(settingsPages))
	st := state.Settings
	u.settings.sound.Value, u.settings.toast.Value = !st.SoundOff, !st.ToastOff
	u.settings.notice.Value, u.settings.pulse.Value = !st.NoticeOff, !st.PulseOff
	u.settings.dockBadge.Value = !st.DockBadgeOff
	u.settings.loadBeta(st)
	u.settings.loadPRNotify(st)
	u.settings.channels.Value = st.Channels
	u.settings.closeGrace.Value = closeGraceKey(st)
	u.settings.cleanExitClose.Value = !st.CleanExitKeepsTab
	u.settings.closeInterrupt.Value = st.InterruptWorking
	u.settings.pushCheck.Value, u.settings.pushReuse.Value, u.settings.pushOutput.Value = !st.PushNoCheck, !st.PushNoReuse, st.PushShowOutput
	u.settings.removeBackground.Value = !st.RemoveForeground
	u.settings.afterRestart.Value = afterRestartKey(st.AfterRestart)
	u.settings.resumePrompt.SingleLine = true
	u.settings.resumePrompt.SetText(st.ResumePromptText())
	u.settings.fixedShell.Value, u.settings.fixedAgent.Value = st.FixedShellTitles, st.FixedAgentTitles
	for ed, text := range map[*widget.Editor]string{&u.settings.doneSound: st.SoundDone, &u.settings.inputSound: st.SoundInput, &u.settings.messageSound: st.SoundMessage, &u.settings.prSound: st.SoundPR} {
		ed.SingleLine = true
		ed.SetText(text)
	}
	u.settings.blockAgentEscape.Value = st.BlockAgentEscape
	u.settings.shellRerun.Value = !st.NoShellRerun
	u.settings.shellIntegration.Value = !st.ShellIntegrationOff
	u.settings.copyOnSelect.Value = !st.NoCopyOnSelect
	u.settings.localCommands.Value, u.settings.commandLog.Value = !st.NoLocalCommands, !st.NoCommandLog
	u.settings.termFont.Value = string(theme.MonoFamily(st.TerminalFont))
	switch u.settings.liveMode.Value = st.LiveChanges; {
	case st.LiveChanges != "":
	case u.reduceMotion:
		u.settings.liveMode.Value = core.LiveStatic
	default:
		u.settings.liveMode.Value = core.LiveAnimated
	}
	u.settings.appearance.Value = appearanceKey(st.Appearance)
	u.settings.uiFont.Value = string(theme.UIFamily(st.UIFont))
	u.settings.zoom = 100
	if st.InterfaceZoom != 0 {
		u.settings.zoom = st.InterfaceZoom
	}
	u.settings.zoomBtns = make([]widget.Clickable, len(zoomSteps))
	u.settings.sendPause, u.settings.workingPause = st.SendPauseFor(false), st.SendPauseFor(true)
	u.settings.sendPauseBtns = make([]widget.Clickable, len(pauseSteps))
	u.settings.workingPauseBtns = make([]widget.Clickable, len(pauseSteps))
	u.settings.termColours.Value = terminalColoursKey(st.TerminalColours)
	u.settings.diffWrap.Value = st.DiffWrap
	u.settings.editor.load(st.Editor)
	u.settings.termWeight.Value = theme.DefaultMonoWeight
	for _, w := range theme.MonoWeights {
		if w.Name == st.TerminalWeight {
			u.settings.termWeight.Value = w.Name
		}
	}
	u.settings.termThickness.Value = strconv.Itoa(st.TerminalThickness)
	u.settings.termSize.SingleLine, u.settings.termSize.Filter = true, "0123456789."
	if st.TerminalFontSize > 0 {
		u.settings.termSize.SetText(strconv.FormatFloat(st.TerminalFontSize, 'f', -1, 64))
	}
	u.settings.diffSize.SingleLine, u.settings.diffSize.Filter = true, "0123456789."
	if st.DiffFontSize > 0 {
		u.settings.diffSize.SetText(strconv.FormatFloat(st.DiffFontSize, 'f', -1, 64))
	}
	u.settings.usage.seed(st.UsagePrefs())
	u.settings.review.seed(st.Review)
	u.settings.concierge.seed(st.Concierge)
	u.settings.fresh.seed(st.Freshness)
	u.settings.sb.seed(state.Sandboxing)
}

var debugTabNames = []string{"Startup", "Performance"}

func (u *UI) debugPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	if len(s.debugTabs) == 0 {
		s.debugTabs = make([]widget.Clickable, len(debugTabNames))
	}
	for i := range s.debugTabs {
		if s.debugTabs[i].Clicked(gtx) {
			s.debugTab = i
		}
	}
	btns := make([]*widget.Clickable, len(s.debugTabs))
	ids := make([]string, len(s.debugTabs))
	for i := range s.debugTabs {
		btns[i], ids[i] = &s.debugTabs[i], strings.ToLower(debugTabNames[i])
	}
	tabs := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segmentedSmall(gtx, "settings:debug-tab", btns, debugTabNames, ids, s.debugTab)
			}),
			hspace(14),
			layout.Flexed(1, u.area("settings:debug-note", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "What a button on this page does, it does at once.").Layout)),
		)
	})
	if s.debugTab == 1 {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			tabs,
			vspace(14),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.layoutPerf(gtx, &s.perf)
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, tabs, vspace(14), layout.Rigid(u.startupTab))
}

func (u *UI) startupTab(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	summary := "No startup trace: this view was created without one."
	if s.flame != nil {
		tl := s.flame.tl
		summary = fmt.Sprintf("Ready in %s · %d spans", telemetry.FormatDuration(tl.Duration()), len(tl.Spans))
		for _, sp := range tl.Spans {
			if sp.Name == "Window" {
				summary += " · window shown after " + telemetry.FormatDuration(sp.End)
			}
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Startup").Layout),
		vspace(4),
		layout.Rigid(u.area("debug:summary", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary).Layout)),
		vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.flame == nil {
				return layout.Dimensions{}
			}
			return s.flame.layout(u, gtx)
		}),
	)
}

func (s *settingsState) diffSizeCommand(st core.Settings) (core.Command, bool) {
	text := strings.TrimSpace(s.diffSize.Text())
	size, err := strconv.ParseFloat(text, 64)
	if text == "" {
		size, err = 0, nil
	}
	if err != nil || size == st.DiffFontSize {
		return nil, false
	}
	return core.SetDiffFontSize{Size: size}, true
}

func (s *settingsState) terminalCommands(st core.Settings) []core.Command {
	var out []core.Command
	if s.blockAgentEscape.Value != st.BlockAgentEscape {
		out = append(out, core.SetBlockAgentEscape{Enabled: s.blockAgentEscape.Value})
	}
	if s.shellRerun.Value == st.NoShellRerun {
		out = append(out, core.SetShellRerun{Off: !s.shellRerun.Value})
	}
	if s.shellIntegration.Value == st.ShellIntegrationOff {
		out = append(out, core.SetShellIntegration{Off: !s.shellIntegration.Value})
	}
	if s.copyOnSelect.Value == st.NoCopyOnSelect {
		out = append(out, core.SetCopyOnSelect{Off: !s.copyOnSelect.Value})
	}
	family := s.termFont.Value
	if family == string(theme.Mono) {
		family = ""
	}
	if family != st.TerminalFont {
		out = append(out, core.SetTerminalFont{Family: family})
	}
	weight := s.termWeight.Value
	if weight == theme.DefaultMonoWeight {
		weight = ""
	}
	if weight != st.TerminalWeight {
		out = append(out, core.SetTerminalWeight{Weight: weight})
	}
	if thickness := s.thickness(); thickness != st.TerminalThickness {
		out = append(out, core.SetTerminalThickness{Thickness: thickness})
	}
	text := strings.TrimSpace(s.termSize.Text())
	size, err := strconv.ParseFloat(text, 64)
	if text == "" {
		size, err = 0, nil
	}
	if err == nil && size != st.TerminalFontSize {
		out = append(out, core.SetTerminalFontSize{Size: size})
	}
	return out
}

func (u *UI) stagedKeymap() keymap.Keymap {
	s := &u.settings
	overrides := map[string]string{}
	if s.preset == u.km().Preset {
		for a, c := range u.state.Settings.Keybindings {
			overrides[a] = c
		}
	}
	for a, c := range s.pending {
		if c == nil {
			delete(overrides, string(a))
		} else {
			overrides[string(a)] = *c
		}
	}
	return keymap.Resolve(s.preset, overrides)
}

func (u *UI) settingsRow(a keymap.Action) *settingsRow {
	r, ok := u.settings.rows[a]
	if !ok {
		r = &settingsRow{}
		u.settings.rows[a] = r
	}
	return r
}

func (u *UI) layoutSettingsDialog(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	if !s.focused {
		s.focused = true
		gtx.Execute(key.FocusCmd{Tag: &s.find.ed})
	}
	u.syncProposal(gtx)
	u.settingsWindowInput(gtx)
	if !u.settingsOpen() {
		return layout.Dimensions{}
	}
	proposal, inProposal := u.shownProposal()
	if inProposal {
		u.noteProposalDrawn(proposal, gtx.Now)
		u.proposalKeys(gtx, proposal)
		u.proposalInput(gtx, proposal)
		if !u.settingsOpen() {
			return layout.Dimensions{}
		}
	}
	waiting, waits := u.waitingProposal()
	u.findInput(gtx)
	for i := range settingsPages {
		c := &s.pageBtns[i]
		clicked := c.Clicked(gtx)
		if _, pressed := u.pressedNow(gtx, c); pressed || clicked && !endedPress(gtx, c) {
			u.goToAppPage(settingsPages[i].page)
		}
	}
	s.noteProblems(u.settingsProblems())
	if s.resetAll.Clicked(gtx) {
		km := u.stagedKeymap()
		for _, info := range keymap.Actions {
			if !km.IsDefault(info.ID) {
				s.pending[info.ID] = nil
			}
		}
	}
	s.changed = map[settingsPage]bool{}
	for _, info := range keymap.Actions {
		r := u.settingsRow(info.ID)
		if r.cell.Clicked(gtx) {
			s.capturing = true
			s.capture = captureState{action: info.ID, prefix: u.stagedKeymap().PrefixChord()}
			gtx.Execute(key.FocusCmd{Tag: &s.captTag})
		}
		if r.reset.Clicked(gtx) {
			s.pending[info.ID] = nil
		}
	}
	s.win.grip.update(gtx)
	size := s.win.grip.windowSize(gtx)
	gtx.Constraints = layout.Exact(size)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.settingsTitleBar),
		layout.Rigid(hline(theme.BorderLight)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case inProposal:
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.proposalBand(gtx, proposal) }),
					layout.Rigid(hline(theme.BorderLight)))
			case waits && !u.dialog.isDraft():
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.proposalWaitsBar(gtx, waiting) }),
					layout.Rigid(hline(theme.BorderLight)))
			}
			return layout.Dimensions{}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(252), gtx.Dp(252)
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					fillRect(gtx, gtx.Constraints.Min, theme.Surface)
					return u.settingsNav(gtx)
				}),
				layout.Rigid(vline(theme.BorderLight)),
				layout.Flexed(1, u.settingsPageBody),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if inProposal {
				d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(hline(theme.BorderLight)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.proposalFoot(gtx, proposal) }),
				)
				s.win.footH = d.Size.Y
				return d
			}
			d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(hline(theme.BorderLight)),
				layout.Rigid(u.restartOfferBar),
				layout.Rigid(u.settingsFoot),
			)
			s.win.footH = d.Size.Y
			return d
		}),
	)
	u.settingsGripArea(gtx, &s.win.grip, size)
	u.settleSettings(gtx)
	return dims
}

func (u *UI) appPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	switch s.page {
	case pageKeymap:
		return u.keymapPage(gtx, u.stagedKeymap())
	case pageGeneral:
		return u.generalPage(gtx)
	case pageTerminal:
		return u.terminalPage(gtx)
	case pageDiff:
		return u.diffPage(gtx)
	case pageEditor:
		return u.editorPage(gtx)
	case pageUsage:
		return u.usagePage(gtx)
	case pageReview:
		return u.reviewPage(gtx)
	case pageConcierge:
		return u.conciergePage(gtx)
	case pageWorktrees:
		return u.worktreesPage(gtx)
	case pageBeta:
		return u.betaPage(gtx)
	case pageDebug:
		return u.debugPage(gtx)
	case pageSandboxing:
		return u.sandboxingPage(gtx)
	case pageAccounts:
		return u.accountsPage(gtx)
	case pageSpaces:
		return u.spacesPage(gtx)
	case pageMCP:
		return u.mcpPage(gtx)
	case pageGitHub:
		return u.githubPage(gtx)
	case pagePermissions:
		return u.permissionsPage(gtx)
	case pageSearch:
		return u.searchPage(gtx)
	case pageNotifications:
		return u.notificationsPage(gtx)
	case pagePulls:
		return u.pullsPage(gtx)
	case pageHistory:
		b := u.newRows(pageHistory)
		u.historyRows(b)
		return u.area("settings-history", func(gtx layout.Context) layout.Dimensions { return u.layoutRows(gtx, b) })(gtx)
	}
	return layout.Dimensions{}
}

func unitDp(v int) unit.Dp { return unit.Dp(v) }

func closeGraceKey(st core.Settings) string {
	switch {
	case st.CloseGraceOff:
		return "off"
	case st.CloseGrace > 0:
		return strconv.Itoa(st.CloseGrace)
	}
	return strconv.Itoa(int(core.DefaultCloseGrace / time.Second))
}

func afterRestartKey(after string) string {
	if after == core.AfterRestartMark {
		return "mark"
	}
	return after
}

func (s *settingsState) restartCommand() core.SetRestartSettings {
	c := core.SetRestartSettings{After: s.afterRestart.Value, Prompt: strings.TrimSpace(s.resumePrompt.Text())}
	if c.After == "mark" {
		c.After = core.AfterRestartMark
	}
	if c.Prompt == "" {
		c.Prompt = core.DefaultResumePrompt
	}
	return c
}

func (s *settingsState) closeCommand() core.SetCloseSettings {
	c := core.SetCloseSettings{CleanExitKeepsTab: !s.cleanExitClose.Value, InterruptWorking: s.closeInterrupt.Value}
	if s.closeGrace.Value == "off" {
		c.GraceOff = true
	} else {
		c.Grace, _ = strconv.Atoi(s.closeGrace.Value)
	}
	return c
}

func closeCommandOf(st core.Settings) core.SetCloseSettings {
	c := core.SetCloseSettings{CleanExitKeepsTab: st.CleanExitKeepsTab, GraceOff: st.CloseGraceOff, InterruptWorking: st.InterruptWorking}
	if !c.GraceOff {
		c.Grace = int(st.CloseGraceFor() / time.Second)
	}
	return c
}
