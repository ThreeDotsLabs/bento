package settingsview

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/semantic"
	"gioui.org/op"
	"gioui.org/op/clip"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SettingsState struct {
	format                      formatSaveState
	IconPick                    *IconPicker
	Page                        uiview.SettingsPage
	countedPage                 uiview.SettingsPage
	pageCounted                 bool
	askConcierge, setUpNewSpace widget.Clickable
	mcp                         mcpSettings
	github                      githubSettings
	gitlab                      gitlabSettings
	perms                       permsSettings
	preset                      string
	pending                     map[keymap.Action]*string
	search                      widget.Editor
	list                        widget.List
	Focused                     bool

	presetMenu  menus.Menu
	presetBtn   widget.Clickable
	presetWas   *presetUndo
	presetBack  widget.Clickable
	resetAll    widget.Clickable
	keysList    widget.Clickable
	rows        map[keymap.Action]*settingsRow
	pageBtns    []widget.Clickable
	removedOpen widget.Clickable
	ok, apply   widget.Clickable
	cancel      widget.Clickable
	changed     map[uiview.SettingsPage]bool
	lists       map[uiview.SettingsPage]*widget.List
	jump        settingsJump
	landed      landing
	Find        settingsFind
	history     historyPage
	bad         map[string]string
	badPages    []uiview.SettingsPage

	sound, toast                                                                                            widget.Bool
	Unmute                                                                                                  widget.Clickable
	notice, pulse                                                                                           widget.Bool
	dockBadge                                                                                               widget.Bool
	analytics                                                                                               widget.Bool
	askNotToTrack                                                                                           widget.Bool
	analyticsView                                                                                           analyticsView
	BetaOn                                                                                                  []widget.Bool
	notifyOS, notifyTest, notifyAsk                                                                         widget.Clickable
	notifySent                                                                                              rowResult
	prOn, prComments, prBots, prReviews, prChecks, prWeak, prPass, prAfter, prAfterPass, prAfterPush, prAsk widget.Bool
	prSound                                                                                                 widget.Editor
	prLogin                                                                                                 widget.Clickable
	channels                                                                                                widget.Bool
	closeGrace                                                                                              widget.Enum
	cleanExitClose                                                                                          widget.Bool
	closeInterrupt                                                                                          widget.Bool
	macRollingNow                                                                                           widget.Clickable
	helperUpdateNow                                                                                         widget.Clickable
	pushCheck, pushReuse, pushOutput                                                                        widget.Bool
	removeBackground                                                                                        widget.Bool
	lastPlace                                                                                               widget.Bool
	afterRestart                                                                                            widget.Enum
	resumePrompt                                                                                            widget.Editor
	sleepAfter                                                                                              widget.Enum
	fixedShell, fixedAgent                                                                                  widget.Bool
	feedbackIcon                                                                                            widget.Bool
	sidebar                                                                                                 []*sidebarTick
	doneSound, inputSound, messageSound                                                                     widget.Editor
	blockAgentEscape                                                                                        widget.Bool
	shellRerun                                                                                              widget.Bool
	shellIntegration                                                                                        widget.Bool
	typedAgents                                                                                             widget.Enum
	copyOnSelect                                                                                            widget.Bool
	securePrompts                                                                                           widget.Bool
	secureKeyboardEntry                                                                                     widget.Bool
	awake                                                                                                   awakeSwitches
	localCommands, commandLog                                                                               widget.Bool
	termFont                                                                                                widget.Enum
	termWeight                                                                                              widget.Enum
	termThickness                                                                                           widget.Enum
	termSize                                                                                                widget.Editor
	diffSize                                                                                                widget.Editor
	liveMode                                                                                                widget.Enum
	Appearance                                                                                              kit.RadioGroup
	TermColours                                                                                             widget.Enum
	UiFont                                                                                                  widget.Enum
	zoom                                                                                                    int
	diffWrap                                                                                                widget.Bool
	sendPause, workingPause                                                                                 time.Duration
	Editor                                                                                                  uiview.EditorSettingsForm
	Usage                                                                                                   usageSettings
	review                                                                                                  reviewSettings
	concierge                                                                                               conciergeSettings
	fresh                                                                                                   freshSettings
	views                                                                                                   viewSwitches
	sb                                                                                                      sandboxSettings
	acc                                                                                                     accountsPage
	spaces                                                                                                  spacesSettings
	capture                                                                                                 CaptureState
	Capturing                                                                                               bool
	captureOK                                                                                               widget.Clickable
	captureRm                                                                                               widget.Clickable
	captureNo                                                                                               widget.Clickable
	reassign                                                                                                widget.Clickable
	leave                                                                                                   widget.Clickable
	captTag                                                                                                 int
	captureAt                                                                                               time.Time
	flame                                                                                                   *flameChart
	DebugTab                                                                                                int
	debugTabs                                                                                               []widget.Clickable
	perf                                                                                                    PerfView
	Win                                                                                                     settingsWin
}

type settingsRow struct {
	cell  widget.Clickable
	reset widget.Clickable
}

func (u *SettingsView) SeedSettingsForm(state *core.State) {
	u.Settings.search.SingleLine = true
	u.Settings.Find.Ed.SingleLine = true
	u.Settings.format.open, u.Settings.format.order = false, nil
	u.Settings.list.Axis = layout.Vertical
	u.Settings.pageBtns = make([]widget.Clickable, len(uiview.SettingsPages))
	st := state.Settings
	u.Settings.sound.Value, u.Settings.toast.Value = !st.SoundOff, !st.ToastOff
	u.Settings.notice.Value, u.Settings.pulse.Value = !st.NoticeOff, !st.PulseOff
	u.Settings.dockBadge.Value = !st.DockBadgeOff
	u.Settings.analytics.Value = !st.AnalyticsOff
	u.Settings.askNotToTrack.Value = st.AskNotToTrack
	u.Settings.loadBeta(st)
	u.Settings.loadPRNotify(st)
	u.Settings.channels.Value = st.Channels
	u.Settings.closeGrace.Value = closeGraceKey(st)
	u.Settings.cleanExitClose.Value = !st.CleanExitKeepsTab
	u.Settings.closeInterrupt.Value = st.InterruptWorking
	u.Settings.pushCheck.Value, u.Settings.pushReuse.Value, u.Settings.pushOutput.Value = !st.PushNoCheck, !st.PushNoReuse, st.PushShowOutput
	u.Settings.removeBackground.Value = !st.RemoveForeground
	u.Settings.lastPlace.Value = !st.LastPlaceOff
	u.Settings.afterRestart.Value = afterRestartKey(st.AfterRestart)
	u.Settings.sleepAfter.Value = core.SleepAfterKey(st.SleepAfterFor())
	u.Settings.resumePrompt.SetText(st.ResumePromptText())
	u.Settings.fixedShell.Value, u.Settings.fixedAgent.Value = st.FixedShellTitles, st.FixedAgentTitles
	u.Settings.feedbackIcon.Value = !st.FeedbackIconOff
	u.Settings.seedSidebar(st)
	for ed, text := range map[*widget.Editor]string{&u.Settings.doneSound: st.SoundDone, &u.Settings.inputSound: st.SoundInput, &u.Settings.messageSound: st.SoundMessage, &u.Settings.prSound: st.SoundPR} {
		ed.SingleLine = true
		ed.SetText(text)
	}
	u.Settings.blockAgentEscape.Value = st.BlockAgentEscape
	u.Settings.shellRerun.Value = !st.NoShellRerun
	u.Settings.shellIntegration.Value = !st.ShellIntegrationOff
	u.Settings.typedAgents.Value = core.TypedAgentsValue(st)
	u.Settings.copyOnSelect.Value = !st.NoCopyOnSelect
	u.Settings.securePrompts.Value = !st.NoSecurePrompts
	u.Settings.secureKeyboardEntry.Value = st.SecureKeyboardEntry
	u.Settings.awake.load(st.ComputerAwake)
	u.Settings.localCommands.Value, u.Settings.commandLog.Value = !st.NoLocalCommands, !st.NoCommandLog
	u.Settings.termFont.Value = string(theme.MonoFamily(st.TerminalFont))
	switch u.Settings.liveMode.Value = st.LiveChanges; {
	case st.LiveChanges != "":
	case u.ReduceMotion():
		u.Settings.liveMode.Value = core.LiveStatic
	default:
		u.Settings.liveMode.Value = core.LiveAnimated
	}
	u.Settings.Appearance.Value = AppearanceKey(st.Appearance)
	u.Settings.UiFont.Value = string(theme.UIFamily(st.UIFont))
	u.Settings.zoom = 100
	if st.InterfaceZoom != 0 {
		u.Settings.zoom = st.InterfaceZoom
	}
	u.Settings.sendPause, u.Settings.workingPause = st.SendPauseFor(false), st.SendPauseFor(true)
	u.Settings.TermColours.Value = terminalColoursKey(st.TerminalColours)
	u.Settings.diffWrap.Value = st.DiffWrap
	u.Settings.Editor.Load(st.Editor)
	u.Settings.termWeight.Value = theme.DefaultMonoWeight
	for _, w := range theme.MonoWeights {
		if w.Name == st.TerminalWeight {
			u.Settings.termWeight.Value = w.Name
		}
	}
	u.Settings.termThickness.Value = strconv.Itoa(st.TerminalThickness)
	u.Settings.termSize.SingleLine, u.Settings.termSize.Filter = true, "0123456789."
	u.Settings.termSize.SetText("")
	if st.TerminalFontSize > 0 {
		u.Settings.termSize.SetText(strconv.FormatFloat(st.TerminalFontSize, 'f', -1, 64))
	}
	u.Settings.diffSize.SingleLine, u.Settings.diffSize.Filter = true, "0123456789."
	u.Settings.diffSize.SetText("")
	if st.DiffFontSize > 0 {
		u.Settings.diffSize.SetText(strconv.FormatFloat(st.DiffFontSize, 'f', -1, 64))
	}
	u.Settings.Usage.seed(st.UsagePrefs())
	u.Settings.Usage.Budgets.seed(st)
	u.Settings.review.seed(st.Review)
	u.Settings.concierge.seed(st.Concierge)
	u.Settings.concierge.suggestions.Value = !st.Suggestions.Off
	u.Settings.fresh.seed(st.Freshness)
	u.Settings.views.seed(state)
	u.Settings.sb.seed(state.Sandboxing)
}

var debugTabNames = []string{"Startup", "Performance"}

func (u *SettingsView) debugPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	if len(s.debugTabs) == 0 {
		s.debugTabs = make([]widget.Clickable, len(debugTabNames))
	}
	for i := range s.debugTabs {
		if s.debugTabs[i].Clicked(gtx) {
			s.DebugTab = i
		}
	}
	btns := make([]*widget.Clickable, len(s.debugTabs))
	ids := make([]string, len(s.debugTabs))
	for i := range s.debugTabs {
		btns[i], ids[i] = &s.debugTabs[i], strings.ToLower(debugTabNames[i])
	}
	tabs := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.SegmentedSmall(gtx, "settings:debug-tab", btns, debugTabNames, ids, s.DebugTab)
	})
	if s.DebugTab == 1 {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			tabs,
			kit.Vspace(14),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.LayoutPerf(gtx, &s.perf)
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, tabs, kit.Vspace(14), layout.Rigid(u.startupTab))
}

func (u *SettingsView) startupTab(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	summary := "bento has no record of this start."
	if s.flame != nil {
		tl := s.flame.tl
		summary = fmt.Sprintf("Ready in %s, in %d steps", telemetry.FormatDuration(tl.Duration()), len(tl.Spans))
		for _, sp := range tl.Spans {
			if sp.Name == "Window" {
				summary += ". The window showed after " + telemetry.FormatDuration(sp.End)
			}
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Area("debug:summary", u.NoteColour(strings.TrimSuffix(summary, ".")+".", theme.TextDim))),
		kit.Vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.flame == nil {
				return layout.Dimensions{}
			}
			return s.flame.Layout(u, gtx)
		}),
	)
}

func (s *SettingsState) diffSizeCommand(st core.Settings) (core.Command, bool) {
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

func (s *SettingsState) terminalCommands(st core.Settings) []core.Command {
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
	if plain := s.typedAgents.Value == core.TypedAgentsPlain; s.typedAgents.Value != "" && plain != st.TypedAgentsPlain {
		out = append(out, core.SetTypedAgents{Plain: plain})
	}
	if s.copyOnSelect.Value == st.NoCopyOnSelect {
		out = append(out, core.SetCopyOnSelect{Off: !s.copyOnSelect.Value})
	}
	if s.securePrompts.Value == st.NoSecurePrompts {
		out = append(out, core.SetSecurePrompts{Off: !s.securePrompts.Value})
	}
	if s.secureKeyboardEntry.Value != st.SecureKeyboardEntry {
		out = append(out, core.SetSecureKeyboardEntry{On: s.secureKeyboardEntry.Value})
	}
	family := s.termFont.Value
	if family == string(theme.DefaultMono) {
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

func (u *SettingsView) stagedKeymap() keymap.Keymap {
	s := &u.Settings
	overrides := map[string]string{}
	if s.preset == u.Km().Preset {
		for a, c := range u.State().Settings.Keybindings {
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

func (u *SettingsView) settingsRow(a keymap.Action) *settingsRow {
	r, ok := u.Settings.rows[a]
	if !ok {
		r = &settingsRow{}
		u.Settings.rows[a] = r
	}
	return r
}

func (u *SettingsView) LayoutSettingsDialog(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	if !s.Focused {
		s.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &s.Find.Ed})
	}
	u.SyncProposal(gtx)
	u.settingsWindowInput(gtx)
	u.landOnNewSpace()
	if !u.SettingsOpen() {
		return layout.Dimensions{}
	}
	proposal, inProposal := u.ShownProposal()
	if inProposal {
		u.NoteProposalDrawn(proposal, gtx.Now)
		u.ProposalKeys(gtx, proposal)
		u.ProposalInput(gtx, proposal)
		if !u.SettingsOpen() {
			return layout.Dimensions{}
		}
	}
	waiting, waits := u.WaitingProposal()
	u.findInput(gtx)
	for i := range uiview.SettingsPages {
		c := &s.pageBtns[i]
		clicked := c.Clicked(gtx)
		if _, pressed := u.PressedNow(gtx, c); pressed || clicked && !uiview.EndedPress(gtx, c) {
			u.GoToAppPage(uiview.SettingsPages[i].Page)
			if uiview.SettingsPages[i].Page == uiview.PageRemEnvs {
				u.RemEnvsToList()
			}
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
	s.changed = map[uiview.SettingsPage]bool{}
	for _, info := range keymap.Actions {
		r := u.settingsRow(info.ID)
		if r.cell.Clicked(gtx) {
			s.Capturing = true
			s.capture = CaptureState{Action: info.ID, Prefix: u.stagedKeymap().PrefixChord()}
			gtx.Execute(key.FocusCmd{Tag: &s.captTag})
		}
		if r.reset.Clicked(gtx) {
			s.pending[info.ID] = nil
		}
	}
	u.frameInput(gtx)
	size := s.Win.grip.windowSize(gtx)
	s.Win.grip.drawn = size
	var band op.CallOp
	bandShown := !inProposal && !waits && !u.ShownDialog().IsDraft()
	if bandShown {
		m := op.Record(gtx.Ops)
		bg := gtx
		bg.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, size.Y)}
		bd := layout.Flex{Axis: layout.Vertical}.Layout(bg,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.conciergeLine(gtx, &s.askConcierge)
			}),
			layout.Rigid(kit.Hline(settingsLine())))
		band = m.Stop()
		size.Y = min(size.Y+bd.Size.Y, gtx.Constraints.Max.Y-gtx.Dp(40))
		s.Win.bandH = bd.Size.Y
	} else {
		s.Win.bandH = 0
	}
	gtx.Constraints = layout.Exact(size)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.settingsTitleBar),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !bandShown {
				return kit.Hline(settingsLine())(gtx)
			}
			band.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, s.Win.bandH)}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(252), gtx.Dp(252)
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
					return u.settingsNav(gtx)
				}),
				layout.Rigid(uiview.Vline(settingsSplit())),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if inProposal {
								return u.proposalSheet(gtx, proposal)
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.proposalAnswered),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !waits || u.ShownDialog().IsDraft() {
										return layout.Dimensions{}
									}
									return u.proposalWaits(gtx, waiting)
								}),
							)
						}),
						layout.Flexed(1, u.settingsPageBody),
					)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if inProposal {
				d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Hline(settingsLine())),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.ProposalFoot(gtx, proposal) }),
				)
				s.Win.FootH = d.Size.Y
				return d
			}
			m := op.Record(gtx.Ops)
			d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Hline(settingsLine())),
				layout.Rigid(u.RestartOfferBar),
				layout.Rigid(u.settingsFoot),
			)
			band := m.Stop()
			s.Win.FootH = d.Size.Y
			area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
			semantic.LabelOp("settings:foot-band").Add(gtx.Ops)
			area.Pop()
			band.Add(gtx.Ops)
			return d
		}),
	)
	if !inProposal {
		u.RestartSheetAt(gtx, size, s.Win.FootH)
	}
	if d := u.ShownDialog(); d.Kind() == uiview.DialogSpaceSettings {
		if c := d.Sandbox().Confirm; c != nil && c.shownOn(d.SpaceTab()) {
			top := gtx.Dp(theme.TitleBarHeight) + 1
			st := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
			g := gtx
			g.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-top, 0)))
			u.sandboxConfirmView(g, d.Sandbox())
			st.Pop()
		}
	}
	u.mcpSwitchOverlay(gtx, size)
	u.titleBarArea(gtx, image.Pt(size.X, gtx.Dp(theme.TitleBarHeight)))
	u.settingsGripArea(gtx, &s.Win.grip, size)
	u.settleSettings(gtx)
	return dims
}

func (u *SettingsView) appPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	switch s.Page {
	case uiview.PageKeymap:
		return u.keymapPage(gtx, u.stagedKeymap())
	case uiview.PageGeneral:
		return u.generalPage(gtx)
	case uiview.PageAgents:
		return u.agentsPage(gtx)
	case uiview.PageTerminal:
		return u.terminalPage(gtx)
	case uiview.PageDiff:
		return u.diffPage(gtx)
	case uiview.PageEditor:
		return u.editorPage(gtx)
	case uiview.PageUsage:
		return u.usagePage(gtx)
	case uiview.PageReview:
		return u.reviewPage(gtx)
	case uiview.PageConcierge:
		return u.conciergePage(gtx)
	case uiview.PageWorktrees:
		return u.worktreesPage(gtx)
	case uiview.PageBeta:
		return u.BetaPage(gtx)
	case uiview.PageRemEnvs:
		return u.RemEnvsPage(gtx)
	case uiview.PageRemovedWorktrees:
		return u.RemovedWorktreesPage(gtx)
	case uiview.PageDebug:
		return inPage(gtx, func(gtx layout.Context) layout.Dimensions { return u.debugPage(gtx) })
	case uiview.PageSandboxing:
		return u.sandboxingPage(gtx)
	case uiview.PageAccounts:
		return inPage(gtx, func(gtx layout.Context) layout.Dimensions { return u.accountsPage(gtx) })
	case uiview.PageSpaces:
		return u.spacesPage(gtx)
	case uiview.PageMCP:
		return u.mcpPage(gtx)
	case uiview.PageGitHub:
		return u.githubPage(gtx)
	case uiview.PageGitLab:
		return u.gitlabPage(gtx)
	case uiview.PagePermissions:
		return u.permissionsPage(gtx)
	case uiview.PageSearch:
		return u.searchPage(gtx)
	case uiview.PageNotifications:
		return u.notificationsPage(gtx)
	case uiview.PageAnalytics:
		return u.analyticsPage(gtx)
	case uiview.PagePulls:
		return u.pullsPage(gtx)
	case uiview.PageHistory:
		b := u.NewRows(uiview.PageHistory)
		u.historyRows(b)
		return u.Area("settings-history", func(gtx layout.Context) layout.Dimensions { return u.LayoutRows(gtx, b) })(gtx)
	}
	return layout.Dimensions{}
}

func UnitDp(v int) unit.Dp { return unit.Dp(v) }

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

func (s *SettingsState) restartCommand() core.SetRestartSettings {
	c := core.SetRestartSettings{After: s.afterRestart.Value, Prompt: strings.TrimSpace(s.resumePrompt.Text())}
	if c.After == "mark" {
		c.After = core.AfterRestartMark
	}
	if c.Prompt == "" {
		c.Prompt = core.DefaultResumePrompt
	}
	return c
}

func (s *SettingsState) closeCommand() core.SetCloseSettings {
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

func (u *SettingsView) proposalSheet(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	a := u.ProposalAsk(card)
	var word func(gtx layout.Context, ch core.SettingChange, yours bool) layout.Dimensions
	if d := u.ShownDialog(); d.Kind() == uiview.DialogSpaceSettings && !rebuiltPage(d.SpaceTab()) {
		word = func(gtx layout.Context, ch core.SettingChange, yours bool) layout.Dimensions {
			return u.proposalWordMenu(gtx, ch, yours, yours)
		}
	}
	if a.Well = u.ProposalNowAfter(card, word); a.Well != nil {
		a.Caution = false
	}
	a.Dots = append(a.Dots, asksheet.Item{ID: proposalDotKeys, Label: "Choose with the Keyboard", Hint: keymap.Spell("⇧⌘↩")})
	u.proposalKeys(gtx, &a)
	a.Lit = u.Settings.Win.propKeys
	return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims, press := u.AskSheet(gtx, &a)
				if press.Kind == asksheet.PressDots && press.ID == proposalDotKeys {
					u.Settings.Win.propKeys = "yes"
				}
				u.fireProposalKey(&a)
				u.ProposalPressed(gtx, card, press)
				return dims
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.ProposalNote(gtx, card) }),
		)
	})
}

const proposalDotKeys = "proposal-keys"

func (u *SettingsView) proposalKeys(gtx layout.Context, a *asksheet.Ask) {
	w := &u.Settings.Win
	find := &u.Settings.Find.Ed
	filters := []event.Filter{
		key.Filter{Name: key.NameReturn, Required: keymap.Shortcut() | key.ModShift},
		key.Filter{Focus: find, Name: key.NameReturn, Required: keymap.Shortcut() | key.ModShift},
	}
	if w.propKeys != "" {
		for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameReturn} {
			filters = append(filters, key.Filter{Name: n}, key.Filter{Focus: find, Name: n})
		}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == key.NameReturn && e.Modifiers.Contain(keymap.Shortcut()|key.ModShift):
			w.propKeys = "yes"
		case e.Name == key.NameLeftArrow:
			w.propKeys = "no"
		case e.Name == key.NameRightArrow:
			w.propKeys = "yes"
		case e.Name == key.NameReturn:
			w.propFire, w.propKeys = w.propKeys, ""
		}
	}
	if w.propKeys == "yes" && a.Yes.Off != "" {
		w.propKeys = "no"
	}
	if w.propKeys != "" && gtx.Focused(find) {
		gtx.Execute(key.FocusCmd{})
	}
}

func (u *SettingsView) fireProposalKey(a *asksheet.Ask) {
	w := &u.Settings.Win
	switch {
	case w.propFire == "no" && a.No.Click != nil:
		a.No.Click.Click()
	case w.propFire == "yes" && a.Yes.Click != nil && a.Yes.Off == "":
		a.Yes.Click.Click()
	}
	w.propFire = ""
}

func (u *SettingsView) proposalWaits(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	r := u.ProposalWaitsLine(card)
	return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(asksheet.MaxWidth))
		var press asksheet.ResultPress
		dims := asksheet.ResultFrame(u.Kit, gtx, u.Area(r.ID, func(gtx layout.Context) layout.Dimensions {
			d, p := u.Sheets.ResultOf(r.ID).Layout(u.MenusOf(), gtx, &r)
			press = p
			return d
		}))
		u.ProposalWaitsPressed(card, press)
		return dims
	})
}

func (u *SettingsView) proposalAnswered(gtx layout.Context) layout.Dimensions {
	r, panes, ok := u.ProposalAnswered(gtx.Now)
	if !ok {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(asksheet.MaxWidth))
		var press asksheet.ResultPress
		dims := asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			d, p := u.Sheets.ResultOf(r.ID).Layout(u.MenusOf(), gtx, &r)
			press = p
			return d
		})
		switch {
		case press.Undo:
			u.UndoAnsweredProposal(gtx.Now)
		case press.Next == "restart" && len(panes) > 0:
			u.Restart(panes, core.PendingRestart{})
		}
		return dims
	})
}

func (u *SettingsView) PageOffered(p uiview.SettingsPage) bool {
	return true
}

func settingsLine() kit.Colour {
	return theme.Mix(theme.Popup, theme.Text, 0.07)
}

func settingsSplit() kit.Colour {
	return theme.Surface
}
