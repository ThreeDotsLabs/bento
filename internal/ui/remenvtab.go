package ui

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type RemEnvSource interface {
	RemEnvCarried(arch string) remenv.Carried
	RemEnvConnecting() (remenv.Connecting, bool)
	ConnectRemEnv(name string, t remenv.Target)
	CancelRemEnvConnect()
	ForgetRemEnvConnect()
	RemEnvAsks() (remenv.Question, bool)
	BringHostToMacAndRemove(id core.ID, withWorktrees bool)
	RemEnvCopy(pane core.ID) (remenv.WaitingCopy, bool)
	HoldRemEnvCopy(pane core.ID)
	DropRemEnvCopy(pane core.ID)
	VerifyRemEnvIsolation(id, space core.ID)
	RemEnvIsolationRun(id core.ID) (isolation.Run, bool)
	StopRemEnvIsolation(id core.ID)
	RemEnvTerminalsBytes(id core.ID) map[string]int64
	ConversationSize(pane core.ID) int64
	RemEnvCopiesCapped(id core.ID) map[string]string
	MoveEstimate(pane core.ID) remenv.MoveEstimate
	MoveFacts(pane, to core.ID) core.MoveFacts
	FreeUpRemEnvSpace(id core.ID)
	RemEnvIsolationOf(id core.ID) (remenv.Isolation, bool)
	AnswerRemEnvQuestion(seq int, answer string)
	CancelRemEnvQuestion(seq int)
	SSHConfigHosts() ([]remenv.ConfigHost, bool)
	RefreshSSHConfig()
	SetUpRemEnv(id core.ID, ch remenv.Choice)
	CheckRemEnvFolder(id core.ID, dir string)
	RemEnvFolderCheck(id core.ID, dir string) (remenv.FolderCheck, bool)
	ChangeRemEnvFolder(id core.ID, dir string, done func(error))
	RemEnvFolderChange(id core.ID) (remenv.FolderChange, bool)
	ForgetRemEnvFolderChange(id core.ID)
	NotNowRemEnv(id core.ID)
	StopRemEnvSetup(id core.ID)
	RemEnvCheckAgain(id core.ID)
	RemEnvTabShown(id core.ID)
	RemEnvUseDocker(id core.ID, answer remenv.DockerAnswer)
	RunRemEnvAsRoot(id core.ID)
	RemEnvGoOnAnyway(id core.ID)
	SkipRemEnvSignIn(id core.ID)
	RunRemEnvLines(id core.ID, lines remenv.RootLines)
	RemEnvLinesBlock(id core.ID) remenv.LinesBlock
	RemEnvSetupLive(id core.ID) (remenv.SetupLive, bool)
	RelookRemEnv(id core.ID)
	RemEnvLive(id core.ID) (remenv.Live, bool)
	MacDisk() (free, total int64, ok bool)
	RefreshRemEnv(id core.ID)
	RefreshRemEnvPage(id core.ID)
	RemoveRemEnvServer(id core.ID)
	RemEnvCopiesGoTo(id core.ID) string
	RemEnvServerAsk() (core.ServerRemoveAsk, bool)
	RemEnvServerAskOn(id core.ID) (core.ServerRemoveAsk, bool)
	AnswerRemEnvServerAsk(id core.ID, remove bool)
	RemEnvConversations(id core.ID) (core.RemEnvConversations, bool)
	RefreshRemEnvConversations(id core.ID)
	OpenRemEnvConversation(id core.ID, session string, background bool) error
	WantRemEnvConversationPrompts(id core.ID, sessions []string)
	ForgetRemEnvConversationPrompts(id core.ID)
	RemoveRemEnvDocker(id core.ID)
	RemoveRemEnvWith(id core.ID, withWorktrees bool)
	RemEnvTerminalInstead(remEnv string)
	UpdateRemEnvServer(id core.ID)
	TakeBackRemEnvSignInOf(id core.ID, device string)
	CloseRemEnvFailure(id core.ID, job, subject string)
	LetRemEnvMacBack(id core.ID, device string)
	HandOverRemEnvKey(id, account core.ID)
	TakeBackRemEnvKey(id, account core.ID)
}

func (u *UI) SetRemEnvSource(s RemEnvSource) { u.remEnvSrc = s }

type remEnvTabState struct {
	serverMore, dockerMore, goes                  bool
	foldServer, foldDocker, foldGoes              widget.Clickable
	rootCopy                                      widget.Clickable
	planWhyOpen                                   bool
	foldPlanWhy                                   widget.Clickable
	sentMore                                      bool
	foldSent                                      widget.Clickable
	folderOpen, folderSet                         bool
	folderEdited                                  time.Time
	folderAsked                                   string
	folder                                        widget.Editor
	otherFolder, folderUse, folderCancel          widget.Clickable
	folderRecheck                                 widget.Clickable
	useMachine, useAccount                        widget.Clickable
	removeUnused                                  widget.Clickable
	answers                                       [2]widget.Clickable
	setUp, notNow, stop, checkAgain, goOn, anyway widget.Clickable
	planSignIn, skipSignIn                        widget.Clickable
	run, copy, copyLinger, close, showRan, relook widget.Clickable
	copied, lingerCopied, fixCopied               time.Time
	runRoot                                       widget.Clickable
	update                                        widget.Clickable
	verify                                        uiview.IsolationButton
	verifyAgain                                   widget.Clickable
	iso                                           uiview.IsolationRunState
	fixRun, fixCopy, fixCheck, fixLater           widget.Clickable
	fixPut                                        bool
	olderLooked                                   bool
	restartRan                                    bool
	termShown                                     bool
	showTerm                                      widget.Clickable
	runH                                          int
	pressAt                                       int
	lastContentH                                  int
	lastFootH                                     int
	footSticky                                    bool
	pageView                                      int

	ran          bool
	ranOut       uiview.OutputState
	list         widget.List
	agentRows    map[string]*widget.Clickable
	newSpace     widget.Clickable
	keys         remEnvKeyState
	plans        remEnvPlanButtons
	lines        remEnvLinesState
	clicks       map[string]*widget.Clickable
	ownPortsOpen bool
	rowMenus     map[string]*menus.Menu
}

func (s *remEnvTabState) rowMenu(id string) *menus.Menu {
	if s.rowMenus == nil {
		s.rowMenus = map[string]*menus.Menu{}
	}
	m := s.rowMenus[id]
	if m == nil {
		m = &menus.Menu{}
		m.Area.Activation = pointer.ButtonPrimary
		m.Area.AbsolutePosition = true
		m.Leftward = true
		s.rowMenus[id] = m
	}
	return m
}

func (s *remEnvTabState) click(id string) *widget.Clickable {
	if s.clicks == nil {
		s.clicks = map[string]*widget.Clickable{}
	}
	c := s.clicks[id]
	if c == nil {
		c = &widget.Clickable{}
		s.clicks[id] = c
	}
	return c
}

func (u *UI) remEnvTab(id core.ID) *remEnvTabState {
	if u.remEnvSet.finding && u.remEnvTabs[id] == nil {
		return &remEnvTabState{}
	}
	if u.remEnvTabs == nil {
		u.remEnvTabs = map[core.ID]*remEnvTabState{}
	}
	s := u.remEnvTabs[id]
	if s == nil {
		s = &remEnvTabState{}
		s.list.Axis = layout.Vertical
		u.remEnvTabs[id] = s
	}
	return s
}

const remEnvColumn unit.Dp = 680

func (u *UI) layoutRemEnvTab(gtx layout.Context, pane core.Pane) layout.Dimensions {
	h, ok := u.state.RemEnv(pane.ShowsRemEnv)
	if !ok {
		return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "This remote environment was removed from bento.").Layout(gtx)
	}
	s := u.remEnvTab(h.ID)
	notePagePresses(gtx, s)
	u.remEnvTabEvents(gtx, h, s)
	return kit.Labelled("remenv-tab:"+string(h.ID), func(gtx layout.Context) layout.Dimensions {
		kit.Fill(gtx, theme.Bg)
		gtx = kit.OnPane(gtx)
		paneH := gtx.Constraints.Max.Y
		sticky := s.footSticky
		var bodyH, footH int
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				s.pageView = gtx.Constraints.Max.Y
				return u.OverlayList(gtx, &s.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return remEnvPagePresses(gtx, s, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: kit.TabTop, Bottom: kit.TabFoot}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return tabColumn(gtx, remEnvColumn, func(gtx layout.Context) layout.Dimensions {
								body := func(gtx layout.Context) layout.Dimensions {
									var d layout.Dimensions
									if planShown(h) {
										d = u.remEnvPlan(gtx, h, s)
									} else {
										d = u.remEnvRun(gtx, h, s)
									}
									bodyH = d.Size.Y + gtx.Dp(kit.TabTop+kit.TabFoot)
									return d
								}
								if sticky {
									return body(gtx)
								}
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(body),
									kit.Vspace(16),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										d := u.remEnvInlineFoot(gtx, h, s)
										footH = d.Size.Y + gtx.Dp(16)
										return d
									}),
								)
							})
						})
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !sticky {
					return layout.Dimensions{}
				}
				d := u.remEnvTabFoot(gtx, h, s)
				footH = d.Size.Y
				return d
			}),
		)
		if bodyH > 0 {
			s.lastContentH = bodyH
		}
		if footH > 0 {
			s.lastFootH = footH
		}
		needFoot := s.lastFootH
		if needFoot == 0 {
			needFoot = gtx.Dp(72)
		}
		wantSticky := s.lastContentH > 0 && s.lastContentH+needFoot > paneH
		if wantSticky != s.footSticky {
			s.footSticky = wantSticky
			gtx.Execute(op.InvalidateCmd{})
		}
		return dims
	})(gtx)
}

func (u *UI) activeRemEnv() (core.RemEnv, bool) {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.Kind() != core.PaneRemEnv || len(tab.Panes) == 0 {
		return core.RemEnv{}, false
	}
	return u.state.RemEnv(tab.Panes[0].ShowsRemEnv)
}

func (u *UI) remEnvSettingUp(tab core.Tab) bool {
	if tab.Kind() != core.PaneRemEnv || len(tab.Panes) == 0 {
		return false
	}
	h, ok := u.state.RemEnv(tab.Panes[0].ShowsRemEnv)
	return ok && h.Setup.State == core.SetupRunning
}

func planShown(h core.RemEnv) bool {
	return h.Setup.State == core.SetupLooked || h.Setup.State == core.SetupNotNow
}

func doneBefore(h core.RemEnv, id string) (core.RemEnvStep, bool) {
	for _, st := range h.Setup.Steps {
		if st.ID == id && st.State == core.StepDone {
			return st, true
		}
	}
	return core.RemEnvStep{}, false
}

func hostNames(h core.RemEnv) []string {
	out := []string{h.Account()}
	for _, g := range h.Facts.Groups {
		out = append(out, g.Members...)
	}
	return out
}

func tabColumn(gtx layout.Context, width unit.Dp, w layout.Widget) layout.Dimensions {
	return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return w(gtx)
	})
}

func (u *UI) remEnvPlanOf(h core.RemEnv) remenv.Plan {
	var c remenv.Carried
	if u.remEnvSrc != nil {
		c = u.remEnvSrc.RemEnvCarried(h.Facts.Arch)
	}
	return remenv.PlanUsing(h.Name, h.Facts, c, h.Choice, u.now, u.state.RemEnvSetupUse(c.Revision))
}

func (u *UI) remEnvTabEvents(gtx layout.Context, h core.RemEnv, s *remEnvTabState) {
	if s.foldServer.Clicked(gtx) {
		s.serverMore = !s.serverMore
	}
	if s.foldDocker.Clicked(gtx) {
		s.dockerMore = !s.dockerMore
	}
	if s.foldPlanWhy.Clicked(gtx) {
		s.planWhyOpen = !s.planWhyOpen
	}
	if s.foldSent.Clicked(gtx) {
		s.sentMore = !s.sentMore
	}
	if s.otherFolder.Clicked(gtx) {
		s.folderOpen = true
		s.folder.SingleLine, s.folder.Submit = true, true
		dir := h.Choice.DirOf()
		s.folder.SetText(dir)
		s.folder.SetCaret(len(dir), len(dir))
		gtx.Execute(key.FocusCmd{Tag: &s.folder})
	}
	if planShown(h) && !s.folderSet {
		s.folderSet, s.folderOpen = true, false
		s.folder.SingleLine, s.folder.Submit = true, true
		s.folder.SetText(h.Choice.DirOf())
	}
	if !planShown(h) {
		s.folderSet = false
	}
	if s.folderCancel.Clicked(gtx) {
		s.folderOpen = false
	}
	submitted := false
	for {
		ev, ok := s.folder.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			submitted = true
		case widget.ChangeEvent:
			s.folderEdited = u.now
		}
	}
	if planShown(h) || s.folderOpen {
		u.lookAtTypedFolder(gtx, h, &s.folder, s.folderEdited, &s.folderAsked, submitted)
	}
	if dir := strings.TrimSpace(s.folder.Text()); planShown(h) && s.folderSet && remenv.SandboxDirProblem(dir) == "" && dir != h.Choice.DirOf() {
		ch := h.Choice
		ch.SandboxDir = dir
		u.sink.Push(core.SetRemEnvChoice{ID: h.ID, Choice: ch})
	}
	if s.foldGoes.Clicked(gtx) {
		s.goes = !s.goes
	}
	plan := u.remEnvPlanOf(h)
	for i := range s.answers {
		if s.answers[i].Clicked(gtx) && i < len(plan.Docker.Answers) && plan.Docker.Answers[i].Grey == "" {
			ch := h.Choice
			ch.Docker = plan.Docker.Answers[i].ID
			u.sink.Push(core.SetRemEnvChoice{ID: h.ID, Choice: ch})
		}
	}
	if (s.folderUse.Clicked(gtx) || submitted) && s.folderOpen {
		dir := strings.TrimSpace(s.folder.Text())
		if u.folderStand(h, dir).Problem == "" {
			s.folderOpen = false
			ch := h.Choice
			ch.SandboxDir = dir
			if planShown(h) {
				u.sink.Push(core.SetRemEnvChoice{ID: h.ID, Choice: ch})
			} else if u.remEnvSrc != nil {
				u.remEnvSrc.SetUpRemEnv(h.ID, ch)
			}
		}
	}
	src := u.remEnvSrc
	if src == nil {
		return
	}
	if h.Facts.OlderLook() && !s.olderLooked && h.Setup.State != core.SetupRunning && h.Setup.State != core.SetupWaits {
		s.olderLooked = true
		src.RelookRemEnv(h.ID)
	}
	ch := h.Choice
	if s.removeUnused.Clicked(gtx) {
		u.askRemEnv(remEnvAsk{Title: "Remove Docker from " + h.Name + "?",
			Message: "Docker in the account " + h.Account() + " goes, with its images; sandboxes there end. Nothing outside the account changes.",
			Action:  "Remove Docker", Do: func() { src.RemoveRemEnvDocker(h.ID) }})
	}
	if s.useMachine.Clicked(gtx) {
		ch.Docker = remenv.AnswerMachine
		src.SetUpRemEnv(h.ID, ch)
	}
	if s.useAccount.Clicked(gtx) && accountWay(plan, h) != "" {
		ch.Docker = remenv.AnswerAccount
		src.SetUpRemEnv(h.ID, ch)
	}
	if s.setUp.Clicked(gtx) && u.planWaits(h, plan, s) == "" {
		ch.SandboxDir = strings.TrimSpace(s.folder.Text())
		src.SetUpRemEnv(h.ID, ch)
	}
	if s.goOn.Clicked(gtx) {
		src.SetUpRemEnv(h.ID, ch)
	}
	if s.update.Clicked(gtx) {
		u.AskUpdateRemEnv(h.ID)
	}
	if s.notNow.Clicked(gtx) {
		src.NotNowRemEnv(h.ID)
	}
	if s.stop.Clicked(gtx) {
		src.StopRemEnvSetup(h.ID)
	}
	if s.checkAgain.Clicked(gtx) {
		src.RemEnvCheckAgain(h.ID)
	}
	if s.anyway.Clicked(gtx) {
		src.RemEnvGoOnAnyway(h.ID)
	}
	if s.skipSignIn.Clicked(gtx) {
		src.SkipRemEnvSignIn(h.ID)
	}
	if s.planSignIn.Clicked(gtx) {
		if acc, ok := u.state.DefaultAccount(core.AgentClaude); ok && acc.SignsInItself() {
			u.sink.Push(core.SignInPlan{Account: acc.ID, Place: core.SignInOnRemEnv(h.ID), Asker: core.AskedInSettings})
		}
	}
	if s.relook.Clicked(gtx) {
		src.RelookRemEnv(h.ID)
	}
	if s.showRan.Clicked(gtx) {
		s.ran = !s.ran
	}
	if u.remEnvSrc != nil {
		verify, stop := s.verify.Pressed(gtx, u.remEnvVerifying(h.ID))
		if verify {
			u.remEnvSrc.VerifyRemEnvIsolation(h.ID, "")
		}
		if stop {
			u.remEnvSrc.StopRemEnvIsolation(h.ID)
		}
		if s.verifyAgain.Clicked(gtx) && h.Unverified != nil && !u.remEnvVerifying(h.ID) {
			u.remEnvSrc.VerifyRemEnvIsolation(h.ID, h.Unverified.Space)
		}
	}
	if s.showTerm.Clicked(gtx) {
		s.termShown = true
	}
	if l, _, ok := u.cpuFixOf(h); ok {
		block := u.linesBlock(h)
		marks, _ := block.Marks(l, nil)
		left := l.Left(marks)
		if s.fixRun.Clicked(gtx) && !l.ForAdmin && u.remEnvSrc != nil {
			u.pressRun(gtx, h, s, &s.fixRun, block, left)
		}
		if s.fixLater.Clicked(gtx) {
			s.fixPut = true
		}
		if s.fixCopy.Clicked(gtx) {
			u.pendingCopy, s.fixCopied = left.Script(), gtx.Now
			u.WakeAt(gtx.Now)
		}
	}
	if s.fixCheck.Clicked(gtx) && u.remEnvSrc != nil {
		u.remEnvSrc.RelookRemEnv(h.ID)
	}
	if s.close.Clicked(gtx) {
		if tab, ok := u.state.ActiveTab(); ok {
			u.sink.Push(core.CloseTab{ID: tab.ID, Now: true})
		}
	}
	if l := waitingLines(h, plan, u.liveOf(h)); l != nil {
		look := u.liveOf(h).Waiting.Marks
		block := u.linesBlock(h)
		marks, _ := block.Marks(*l, look)
		left := l.Left(marks)
		if s.run.Clicked(gtx) && !l.ForAdmin {
			u.pressRun(gtx, h, s, &s.run, block, left)
		}
		if s.copy.Clicked(gtx) {
			u.pendingCopy, s.copied = left.Script(), gtx.Now
			u.WakeAt(gtx.Now)
		}
		left = l.Left(look)
		if s.runRoot.Clicked(gtx) && l.ForAdmin && u.liveOf(h).Waiting.RootKey && !u.liveOf(h).Waiting.RootRunning && len(left.Lines) > 0 {
			root := h.Target.AsRoot().Dest
			id := h.ID
			left.ForAdmin = true
			u.askRemEnv(remEnvAsk{
				Title:   "bento wants to log in as " + root + " to run " + left.Count(),
				Message: "Uses this Mac's SSH key once. It runs only these lines and leaves no root access.",
				Rows:    []remEnvAskRow{{Head: "Runs", Text: left.Script()}},
				Action:  "Allow Once", Safe: true, Cancel: "Don't Allow",
				Do: func() { src.RunRemEnvAsRoot(id) },
			})
		}
	}
	if s.copyLinger.Clicked(gtx) {
		if l, ok := remenv.LingerLine(h.Facts); ok {
			u.pendingCopy, s.lingerCopied = l.Lines[0].Command, gtx.Now
			u.WakeAt(gtx.Now)
		}
	}
}

func (u *UI) remEnvWell(rows ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if len(rows) == 0 {
			return layout.Dimensions{}
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.GroupFace(gtx, gtx.Constraints.Min)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx = kit.OnSurface(gtx)
				var children []layout.FlexChild
				for i, row := range rows {
					if i > 0 {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 16, Right: 16}.Layout(gtx, kit.Hline(kit.PaneRowHair()))
						}))
					}
					row := row
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 16, Right: 16, Top: 11, Bottom: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return row(gtx)
						})
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			},
		)
	}
}

func remEnvInset() color.NRGBA {
	if kit.LookDark() {
		return theme.Mix(theme.Surface, theme.Text, 0.055)
	}
	return theme.Popup
}

func (u *UI) remEnvInsetGroup(rows ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if len(rows) == 0 {
			return layout.Dimensions{}
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := min(gtx.Dp(theme.RadiusTip), gtx.Constraints.Min.Y/2)
				kit.FillRoundRect(gtx, gtx.Constraints.Min, remEnvInset(), r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(theme.RadiusTip)
				var children []layout.FlexChild
				for i, row := range rows {
					if i > 0 {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12, Right: 12}.Layout(gtx, kit.Hline(theme.Mix(remEnvInset(), theme.Text, 0.10)))
						}))
					}
					children = append(children, layout.Rigid(row))
				}
				m := op.Record(gtx.Ops)
				dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				call := m.Stop()
				defer clip.UniformRRect(image.Rectangle{Max: dims.Size}, min(r, dims.Size.Y/2)).Push(gtx.Ops).Pop()
				call.Add(gtx.Ops)
				return dims
			},
		)
	}
}

func (u *UI) remEnvPlan(gtx layout.Context, h core.RemEnv, s *remEnvTabState) layout.Dimensions {
	p := u.remEnvPlanOf(h)
	title, looked := "Set up "+h.Name, "Nothing has changed there yet."
	if p.Server.Failed {
		title = h.Name + " can't run bento's server"
	}
	for _, st := range h.Setup.Steps {
		if st.State == core.StepDone {
			looked = "Completed steps stay done; setup resumes at the next step."
			break
		}
	}
	lead := looked
	if p.Machine != "" {
		lead = strings.ReplaceAll(p.Machine, " · ", ", ") + ". " + looked
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Area("remenv:title", u.Area("remenv:machine", u.Area("remenv:only-looked", func(gtx layout.Context) layout.Dimensions {
			return u.TabHeadView(gtx, kit.TabHead{ID: "remenv", Title: title, Lead: lead})
		})))),
	}
	if h.Setup.State == core.SetupNotNow {
		children = append(children, kit.Vspace(4), layout.Rigid(u.para("remenv:not-yet", "Added. "+uiview.UpperFirst(h.NotYet())+".", uiview.SbAmber())))
	}
	if len(p.Unread) > 0 {
		children = append(children, kit.Vspace(12), layout.Rigid(u.remEnvUnread(p, s)))
	}
	if len(p.Already) > 0 {
		children = append(children,
			kit.Vspace(10),
			layout.Rigid(u.Area("remenv:already", u.alreadyThere(p.Already))),
		)
	}
	steps := []layout.Widget{
		u.planServer(h, p, s),
		u.planDocker(h, p, s),
		u.planSandbox(h, p, false),
		u.planSignIn(h, p, s),
		u.planImage(h),
	}
	if p.Server.Failed {
		off := func(n int, name string) layout.Widget {
			return u.numbered(n, true, u.stepTitle(fmt.Sprintf("remenv-step:off:%d", n), name, "", "", false, true))
		}
		steps = []layout.Widget{steps[0], off(2, remenv.DockerStepName), off(3, remenv.FolderTitle), off(4, p.SignIn.Title), off(5, remenv.ImageStepName)}
	}
	children = append(children,
		kit.Vspace(kit.TabHeadGap),
		layout.Rigid(u.Area("remenv:will-do", u.remEnvWell(steps...))),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) planImage(h core.RemEnv) layout.Widget {
	if st, ok := doneBefore(h, core.RemEnvStepImage); ok {
		return u.doneRow("remenv-step:image", st.Name, st.Detail)
	}
	return u.numbered(5, false, u.stepTitle("remenv-step:image", remenv.ImageStepName, "built there; agents start in it. A minute or two.", "", false, false))
}

func (u *UI) remEnvUnread(p remenv.Plan, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.NoticeView(gtx, kit.Notice{ID: "remenv:unread", Kind: kit.NoticeWaits, Title: "bento couldn't read all of it", Text: unreadWords(p.Unread), Actions: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &s.relook, "btn:remenv-look-again", "Try Again", false)
		}})
	}
}

func unreadWords(unread []string) string {
	var sentences, things []string
	for _, w := range unread {
		if strings.HasPrefix(w, "bento ") {
			sentences = append(sentences, strings.TrimSuffix(w, ".")+".")
			continue
		}
		things = append(things, w)
	}
	if len(things) > 0 {
		sentences = append(sentences, "bento couldn't read: "+strings.Join(things, "; ")+".")
	}
	return strings.Join(append(sentences, "It changed nothing."), " ")
}

func (u *UI) groupHead(id, text string) layout.Widget {
	return u.Area(id, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, text).Layout)
}

func (u *UI) para(id, text string, ink kit.Colour) layout.Widget {
	return u.Area(id, u.wrapText(theme.FontUI, theme.TextSize, ink, text))
}

func (u *UI) failedPara(id, text string) layout.Widget {
	words := u.para(id, text, settingsview.SbRed())
	return func(gtx layout.Context) layout.Dimensions { return u.StepBefore(gtx, id, kit.StepFailed, words) }
}

func (u *UI) dimPara(id, text string) layout.Widget {
	return u.Area(id, u.wrapText(theme.FontUI, theme.TextSizeNote, theme.TextDim, text))
}

func (u *UI) wrapText(f font.Font, size unit.Sp, ink kit.Colour, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(f, size, ink, text)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return l.Layout(gtx)
	}
}

func (u *UI) alreadyThere(facts []string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		items := make([]layout.Widget, 0, len(facts))
		for _, f := range facts {
			items = append(items, u.Area("remenv:there:"+f, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(uiview.SbIcon(u.SbIcons().Check, theme.TextDim, 12)),
					kit.Hspace(5),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, f).Layout),
				)
			}))
		}
		return uiview.FlowRowMiddle(gtx, 14, 4, items...)
	}
}

func (u *UI) numbered(n int, faint bool, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.stepRing(gtx, n, faint)
				})
			}),
			layout.Flexed(1, body),
		)
	}
}

func (u *UI) stepRing(gtx layout.Context, n int, faint bool) layout.Dimensions {
	d := gtx.Dp(20)
	ink := theme.TextDim
	if faint {
		ink = theme.TextFaint
	}
	u.Strokes.Ellipse(gtx, image.Pt(d, d), float32(gtx.Dp(1.2)), ink)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(d, d))
	layout.Center.Layout(g, u.Label(theme.FontUI, theme.TextSizeSmall, ink, fmt.Sprint(n)).Layout)
	return layout.Dimensions{Size: image.Pt(d, d)}
}

func (u *UI) stepTitle(id, title, meta, sudo string, amber bool, faint bool) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		ink := theme.Text
		if faint {
			ink = theme.TextDim
		}
		parts := []layout.Widget{
			u.wrapText(theme.FontUIBold, theme.TextSize, ink, title),
		}
		if amber {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return u.Caution(gtx, id+":caution", 14)
			})
		}
		if meta != "" {
			parts = append(parts, u.wrapText(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.ReplaceAll(meta, " · ", ", ")))
		}
		if sudo != "" {
			parts = append(parts, u.Label(theme.FontUI, theme.TextSizeNote, sudoInk(sudo), sudo).Layout)
		}
		return uiview.FlowRowMiddle(gtx, 8, 2, parts...)
	})
}

func sudoInk(word string) kit.Colour {
	if word == remenv.NoSudo {
		return theme.TextDim
	}
	return uiview.SbAmber()
}

func (u *UI) disclosure(gtx layout.Context, c *widget.Clickable, id, text string, open bool) layout.Dimensions {
	return u.QuietControl(gtx, c, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.foldMark(gtx, open) }),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout),
		)
	})
}

func lowerSudo(word string) string { return strings.ToLower(word[:1]) + word[1:] }

func (u *UI) foldMark(gtx layout.Context, open bool) layout.Dimensions {
	name := "caret-right"
	if open {
		name = "caret-down"
	}
	return kit.SmallIconColour(gtx, kit.NamedIcon(name), theme.IconChevron, theme.TextDim)
}

type detailRow struct {
	name  string
	lines []layout.Widget
}

func (u *UI) detailRows(id string, rows []detailRow) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := min(gtx.Dp(theme.RadiusTip), gtx.Constraints.Min.Y/2)
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					var children []layout.FlexChild
					for i, r := range rows {
						if i > 0 {
							children = append(children, layout.Rigid(kit.Hline(theme.Mix(theme.SurfaceRaised, theme.Text, 0.10))))
						}
						r := r
						children = append(children, layout.Rigid(u.Area(id+":"+r.name, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(100), gtx.Dp(100)
										return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.name).Layout(gtx)
									}),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										var lines []layout.FlexChild
										for j, l := range r.lines {
											if j > 0 {
												lines = append(lines, kit.Vspace(4))
											}
											lines = append(lines, layout.Rigid(l))
										}
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
									}),
								)
							})
						})))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			},
		)
	}
}

func gap(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(0, gtx.Dp(6))}
}

func (u *UI) addsTable(rows [][3]string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		measure := func(f font.Font, size unit.Sp, t string) int {
			m := op.Record(gtx.Ops)
			g := gtx
			g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
			w := u.Label(f, size, theme.Text, t).Layout(g).Size.X
			m.Stop()
			return w
		}
		gapA, gapB := gtx.Dp(16), gtx.Dp(12)
		widths := func(pathSize unit.Sp) (int, int, int) {
			var a, b, c int
			for _, r := range rows {
				a = max(a, measure(theme.FontMono, pathSize, r[0]))
				b = max(b, measure(theme.FontUI, theme.TextSize, r[1]))
				c = max(c, measure(theme.FontUI, theme.TextSize, r[2]))
			}
			return a, b, c
		}
		pathSize := theme.TextSizeMono
		a, b, c := widths(pathSize)
		if a+gapA+b+gapB+c > gtx.Constraints.Max.X {
			pathSize = theme.TextSizeSmall
			a, b, c = widths(pathSize)
		}
		cell := func(w int, f font.Font, size unit.Sp, ink kit.Colour, t string, end bool) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				l := u.Label(f, size, ink, t)
				if end {
					l.Alignment = text.End
				}
				return l.Layout(gtx)
			})
		}
		var children []layout.FlexChild
		for i, r := range rows {
			if i > 0 {
				children = append(children, kit.Vspace(5), layout.Rigid(kit.Hline(theme.BorderLight)), kit.Vspace(5))
			}
			r := r
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				rest := max(gtx.Constraints.Max.X-a-gapA-b-gapB, c)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					cell(a, theme.FontMono, pathSize, theme.Text, r[0], false),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(gapA, 0)} }),
					cell(b, theme.FontUI, theme.TextSize, theme.TextDim, r[1], false),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(gapB, 0)} }),
					cell(rest, theme.FontUI, theme.TextSize, theme.Text, r[2], true),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) serverDetail(h core.RemEnv, c remenv.Carried) []detailRow {
	plat := "linux/" + h.Facts.Arch
	signed := "Unsigned development build; checksum verified on " + h.Name + " after copying."
	if c.Signed {
		signed = "Signed release, verified on this Mac before upload and by checksum on " + h.Name + "."
	}
	return []detailRow{
		{"Sends", []layout.Widget{
			u.flow(say(fmt.Sprintf("bento's server for %s, revision %d, from this Mac over ssh", plat, c.Revision))),
			u.flow(noted(say(remenv.MB(c.Size) + " · " + h.Name + " needs no internet for it"))...),
			u.flow(noted(say(signed))...),
		}},
		{"Puts", []layout.Widget{
			u.flow(sayPath(remenv.Tilde(remenv.ProgramPath(c.Revision)))),
			u.flow(noted(say("a folder for each revision; never on PATH"))...),
			gap,
			u.flow(sayPath(remenv.Tilde(remenv.StateDir) + "/")),
			u.flow(noted(say("its journal, logs and its socket file"))...),
		}},
		{"Starts", []layout.Widget{
			u.flow(say("a service of this account, set to keep running after you log out")),
			u.flow(sayPath(remenv.Tilde(remenv.UnitDir + "/" + remenv.ServiceUnit))),
			u.flow(sayPath(remenv.Tilde(remenv.UnitDir + "/" + remenv.SocketUnit))),
		}},
		{"Listens", []layout.Widget{u.flow(say("on a socket file only this account can open. No network port."))}},
		{"Leaves alone", []layout.Widget{u.flow(say("System folders, other accounts, your shell's files, PATH"))}},
		{"Undo", []layout.Widget{u.flow(sayBold("Remove bento's Server…"), say(", on "+h.Name+"'s page, deletes exactly these. It ends the agents running there and says how many first."))}},
	}
}

var shownPrograms = []string{"docker", "dockerd", "containerd", "runc", "rootlesskit"}

func (u *UI) dockerDetail(f remenv.Facts) []detailRow {
	pin, ok := remenv.DockerPins[f.Arch]
	if !ok {
		return []detailRow{{"Downloads", []layout.Widget{u.flow(say("bento pins no Docker for " + f.Arch))}}}
	}
	var progs []string
	for _, a := range pin.Archives {
		progs = append(progs, a.Programs...)
	}
	named := 0
	for _, p := range shownPrograms {
		if slices.Contains(progs, p) {
			named++
		}
	}
	unpacks := strings.Join(shownPrograms, ", ")
	if more := len(progs) - named; more > 0 {
		unpacks += fmt.Sprintf(" and %d more", more)
	}
	return []detailRow{
		{"1. Downloads", []layout.Widget{
			u.flow(say("Docker "+pin.Version+", two archives from "), sayPath("download.docker.com")),
			u.flow(noted(say(remenv.MB(pin.Download()) + " · bento's server fetches them itself and checks them against the sums bento carries, before unpacking"))...),
		}},
		{"2. Unpacks", []layout.Widget{u.flow(say("into "), sayPath("~/bin"), say(": "+unpacks))}},
		{"3. Starts", []layout.Widget{u.flow(say("one service of this account")), u.flow(sayPath(remenv.Tilde(remenv.DockerUnit)))}},
		{"Adds", []layout.Widget{u.addsTable([][3]string{
			{"~/bin", fmt.Sprintf("%d programs", len(progs)), remenv.MB(pin.Unpacked())},
			{remenv.Tilde(remenv.DockerUnit), "the service", "1 file"},
			{remenv.Tilde(remenv.DockerData), "images", "grows"},
		})}},
		{"Leaves alone", []layout.Widget{u.flow(say("System folders, other accounts, your shell's files, "), sayPath("~/.docker"))}},
		{"Undo", []layout.Widget{u.flow(sayBold("Remove Docker…"), say(", on the remote environment's page, deletes exactly these three"))}},
	}
}

func (u *UI) planServer(h core.RemEnv, p remenv.Plan, s *remEnvTabState) layout.Widget {
	sv := p.Server
	if st, ok := doneBefore(h, core.RemEnvStepServer); ok {
		return u.doneRow("remenv-step:server", st.Name, st.Detail)
	}
	return func(gtx layout.Context) layout.Dimensions {
		var c remenv.Carried
		if u.remEnvSrc != nil {
			c = u.remEnvSrc.RemEnvCarried(h.Facts.Arch)
		}
		var mark layout.Widget
		switch {
		case sv.Ticked:
			mark = uiview.SbIcon(u.SbIcons().Check, uiview.SbGreen(), 16)
		case sv.Failed:
			mark = uiview.SbIcon(u.SbIcons().Cross, settingsview.SbRed(), 16)
		}
		body := func(gtx layout.Context) layout.Dimensions {
			sudo := ""
			if sv.NoSudo && !sv.Ticked && sv.Case != remenv.ServerOlder {
				sudo = remenv.NoSudo
			}
			title := u.stepTitle("remenv-step:server", sv.Title, sv.Meta, sudo, false, false)
			if sv.Failed {
				title = u.Area("remenv-step:server", u.Label(theme.FontUIBold, theme.TextSize, settingsview.SbRed(), sv.Title).Layout)
			}
			if sv.Ticked {
				title = u.Area("remenv-step:server", u.Label(theme.FontUI, theme.TextSize, theme.Text, sv.Title).Layout)
			}
			children := []layout.FlexChild{layout.Rigid(title)}
			if sv.Note != "" {
				ink := theme.TextDim
				switch {
				case sv.Failed:
					ink = theme.Text
				case sv.Case == remenv.ServerNoLinger:
					ink = uiview.SbAmber()
				}
				note := noted(say(sv.Note))
				note[0].Color = ink
				if sv.Case == remenv.ServerOlder && sv.NoSudo {
					note = append(note, noted(say(", "+lowerSudo(remenv.NoSudo)))...)
				}
				children = append(children, kit.Vspace(4), layout.Rigid(u.Area("remenv-step:server:note", u.flow(note...))))
			}
			if sv.Body != "" && sv.Case != remenv.ServerNoLinger {
				children = append(children, kit.Vspace(6), layout.Rigid(u.para("remenv-step:server:body", sv.Body, theme.Text)))
			}
			if sv.Case == remenv.ServerNoLinger {
				children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.lingerBody(gtx, h, s) }))
			}
			if sv.Case == remenv.ServerInstall || sv.Case == remenv.ServerOlder {
				children = append(children, kit.Vspace(5), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.disclosure(gtx, &s.foldServer, "remenv:server-what", "What gets installed", s.serverMore)
				}))
				if s.serverMore {
					children = append(children, kit.Vspace(8), layout.Rigid(u.detailRows("remenv:server-detail", u.serverDetail(h, c))))
				}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
		if mark != nil {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 12, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(20)
						return mark(gtx)
					})
				}),
				layout.Flexed(1, body),
			)
		}
		return u.numbered(1, false, body)(gtx)
	}
}

func (u *UI) doneRow(id, name, note string) layout.Widget {
	return u.Area(id+":done", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 12, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(20)
					return uiview.SbIcon(u.SbIcons().Check, uiview.SbGreen(), 16)(gtx)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, name).Layout)}
				if note != "" {
					children = append(children, kit.Vspace(4), layout.Rigid(u.flow(noted(say(note))...)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
		)
	})
}

func (u *UI) planDocker(h core.RemEnv, p remenv.Plan, s *remEnvTabState) layout.Widget {
	d := p.Docker
	if st, ok := doneBefore(h, core.RemEnvStepDocker); ok {
		return u.doneRow("remenv-step:docker", st.Name, st.Detail)
	}
	names := hostNames(h)
	return u.numbered(2, false, func(gtx layout.Context) layout.Dimensions {
		status := d.Status
		children := []layout.FlexChild{
			layout.Rigid(u.stepTitle("remenv-step:docker", "Docker", status, "", false, false)),
		}
		if d.Problem != "" {
			children = append(children, kit.Vspace(4), layout.Rigid(u.dimPara("remenv:docker-problem", d.Problem)))
		}
		if d.Unused != "" {
			children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Area("remenv:docker-unused", u.Label(theme.FontUI, theme.TextSizeNote, uiview.SbAmber(), d.Unused).Layout)),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if h.Revision == 0 {
							return u.DisabledButton(gtx, "btn:remenv-remove-unused", "Remove", "bento's server on "+h.Name+" removes it: it isn't there")
						}
						return u.Button(gtx, &u.remEnvTab(h.ID).removeUnused, "btn:remenv-remove-unused", "Remove", false)
					}),
				)
			}))
		}
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			picked := -1
			for i, a := range d.Answers {
				if a.ID == d.Picked {
					picked = i
				}
			}
			u.ChoicesIn(gtx, s.answers[:min(len(d.Answers), len(s.answers))], picked, kit.ArrowChooses)
			rows := make([]layout.Widget, 0, len(d.Answers))
			for i, a := range d.Answers {
				rows = append(rows, u.answerCard(&s.answers[i], a, a.ID == d.Picked, names))
			}
			return u.remEnvInsetGroup(rows...)(gtx)
		}))
		var discs []layout.Widget
		if l := d.Lines; l != nil {
			l := l
			discs = append(discs, func(gtx layout.Context) layout.Dimensions {
				return u.disclosure(gtx, &s.foldPlanWhy, "remenv:why-lines", "Preview "+l.Count()+" (run at step 2)", s.planWhyOpen)
			})
		}
		if accountInstalls(d) {
			discs = append(discs, func(gtx layout.Context) layout.Dimensions {
				return u.disclosure(gtx, &s.foldDocker, "remenv:docker-what", "What gets installed", s.dockerMore)
			})
		}
		if len(discs) > 0 {
			children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.FlowRowMiddle(gtx, 16, 4, discs...)
			}))
		}
		if l := d.Lines; l != nil && s.planWhyOpen {
			children = append(children,
				kit.Vspace(6), layout.Rigid(u.dimPara("remenv:host-read", remenv.HostRead(h.Facts, d.Picked))),
				kit.Vspace(6), layout.Rigid(u.para("remenv:why-lines-text", l.Why, theme.Text)),
				kit.Vspace(6), layout.Rigid(u.para("remenv:lines-head", l.PlanHead(h.Name), theme.Text)),
				kit.Vspace(6), layout.Rigid(u.rootLinesTable("remenv:lines", *l, nil)),
			)
		}
		if accountInstalls(d) && s.dockerMore {
			children = append(children, kit.Vspace(8), layout.Rigid(u.detailRows("remenv:docker-detail", u.dockerDetail(h.Facts))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func accountInstalls(d remenv.DockerStep) bool {
	for _, a := range d.Answers {
		if a.ID == remenv.AnswerAccount {
			return a.Grey == "" && strings.HasPrefix(a.Title, "Install")
		}
	}
	return false
}

func (u *UI) answerCard(c *widget.Clickable, a remenv.Answer, picked bool, names []string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		id := "remenv-answer:" + string(a.ID)
		if picked {
			id += ":picked"
		}
		content := func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					if a.Grey == "" && c.Hovered() {
						kit.FillRect(gtx, gtx.Constraints.Min, theme.Mix(remEnvInset(), theme.Text, 0.05))
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 10, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.RadioDot(gtx, picked) })
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								ink := theme.Text
								if a.Grey != "" {
									ink = theme.TextFaint
								}
								headParts := []layout.Widget{
									u.wrapText(theme.FontUIMedium, theme.TextSize, ink, a.Title),
								}
								if a.Amber {
									headParts = append(headParts, func(gtx layout.Context) layout.Dimensions { return u.Caution(gtx, id+":caution", 14) })
								}
								sudoText := a.Sudo
								if a.Detail != "" {
									sudoText += ", " + strings.ReplaceAll(a.Detail, " · ", ", ")
								}
								headParts = append(headParts, u.wrapText(theme.FontUI, theme.TextSizeNote, sudoInk(a.Sudo), sudoText))
								body := a.Body
								if a.Grey != "" {
									body = a.Grey
								}
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return uiview.FlowRowMiddle(gtx, 8, 2, headParts...)
									}),
									kit.Vspace(3),
									layout.Rigid(u.Area(id+":body", u.flow(brightNames(body, names)...))),
								)
							}),
						)
					})
				},
			)
		}
		if a.Grey != "" {
			return u.Area(id, content)(gtx)
		}
		return u.QuietControl(gtx, c, id, content)
	}
}

func (u *UI) rootLinesTable(id string, l remenv.RootLines, marks []remenv.LineMark) layout.Widget {
	return u.rootLinesTableAt(id, l, marks, -1)
}

func (u *UI) rootLinesTableAt(id string, l remenv.RootLines, marks []remenv.LineMark, runs int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				for i, line := range l.Lines {
					if i > 0 {
						rows = append(rows, kit.Vspace(8), layout.Rigid(kit.Hline(theme.BorderLight)), kit.Vspace(8))
					}
					n := fmt.Sprintf("Line %d", i+1)
					var mark *remenv.LineMark
					if i < len(marks) {
						mark = &marks[i]
					}
					rows = append(rows, layout.Rigid(u.Area(id+":"+fmt.Sprint(i+1), func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if mark == nil {
									return layout.Dimensions{}
								}
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(22), gtx.Dp(22)
								if i == runs {
									return u.Area(id+":"+fmt.Sprint(i+1)+":runs", u.spinnerSmall(theme.Accent))(gtx)
								}
								return u.Area(id+":"+fmt.Sprint(i+1)+":mark", u.lineMark(*mark))(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(64), gtx.Dp(64)
								return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, n).Layout(gtx)
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								why := line.Title
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										title, note := say(why), say(noteAfter(line.Note))
										title.Size, note.Size, note.Color = theme.TextSizeNote, theme.TextSizeNote, theme.TextDim
										return kit.LabelledBox(why, kit.LabelledBox(line.Note, u.flow(title, note)))(gtx)
									}),
									kit.Vspace(4),
									layout.Rigid(u.wrapText(theme.FontMono, theme.TextSizeMono, theme.Text, line.Command)),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if mark == nil || mark.Found == "" {
											return layout.Dimensions{}
										}
										return layout.Inset{Top: 4}.Layout(gtx, u.Area(id+":"+fmt.Sprint(i+1)+":found", u.wrapText(theme.FontUI, theme.TextSizeNote, markInk(*mark), mark.Found)))
									}),
								)
							}),
						)
					})))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
	}
}

func noteAfter(note string) string {
	if note == "" {
		return ""
	}
	return " · " + note
}

func (u *UI) planSandbox(h core.RemEnv, p remenv.Plan, faint bool) layout.Widget {
	if st, ok := doneBefore(h, core.RemEnvStepSandbox); ok {
		return u.doneRow("remenv-step:sandbox", st.Name, st.Detail)
	}
	return u.numbered(3, faint, u.Area("remenv-step:sandbox", func(gtx layout.Context) layout.Dimensions {
		ink := theme.Text
		if faint {
			ink = theme.TextDim
		}
		title := u.Label(theme.FontUIBold, theme.TextSize, ink, remenv.FolderTitle).Layout
		if faint || u.remEnvSrc == nil {
			dir := sayPath(p.Sandbox.Dir)
			dir.Size, dir.Color, dir.Font = theme.TextSizeMono, ink, theme.FontMono
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(title), kit.Hspace(6), layout.Rigid(u.flow(dir)))
		}
		s := u.remEnvTab(h.ID)
		return u.folderField(h, &s.folder, &s.folderRecheck, title, remenv.FolderTry)(gtx)
	}))
}

func (u *UI) folderStand(h core.RemEnv, dir string) remenv.FolderStand {
	var c remenv.FolderCheck
	if u.remEnvSrc != nil {
		c, _ = u.remEnvSrc.RemEnvFolderCheck(h.ID, dir)
	}
	return remenv.StandOf(dir, h.Facts.Account, h.Name, h.Facts.HomeFree, c)
}

func (u *UI) lookAtTypedFolder(gtx layout.Context, h core.RemEnv, ed *widget.Editor, edited time.Time, asked *string, now bool) {
	dir := strings.TrimSpace(ed.Text())
	if u.remEnvSrc == nil || (dir == *asked && !now) || remenv.SandboxDirProblem(dir) != "" {
		return
	}
	if due := edited.Add(remenv.FolderCheckAfter); !now && u.now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return
	}
	*asked = dir
	u.remEnvSrc.CheckRemEnvFolder(h.ID, dir)
}

func (u *UI) planWaits(h core.RemEnv, p remenv.Plan, s *remEnvTabState) string {
	if p.Waits != "" || !s.folderSet {
		return p.Waits
	}
	return u.folderStand(h, strings.TrimSpace(s.folder.Text())).Waits
}

func (u *UI) folderExample(dir string) (clone string, line words) {
	sp, ok := u.state.Space(u.state.ActiveSpaceID)
	if !ok || sp.Path == "" {
		return "", nil
	}
	clone, wt := remenv.FolderExample(dir, filepath.Base(sp.Path), "fix-login")
	return clone, noted(say(sp.Name+" goes to "), sayPath(clone), say(", a worktree for fix-login to "), sayPath(wt))
}

func (u *UI) folderField(h core.RemEnv, ed *widget.Editor, recheck *widget.Clickable, head layout.Widget, foot string, buttons ...layout.FlexChild) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		u.TextField(ed, uiview.AreaPane)
		dir := strings.TrimSpace(ed.Text())
		if recheck.Clicked(gtx) && u.remEnvSrc != nil {
			u.remEnvSrc.CheckRemEnvFolder(h.ID, dir)
		}
		stand := u.folderStand(h, dir)
		beside := func(gtx layout.Context) layout.Dimensions {
			switch {
			case stand.Checking != "":
				return u.Area("remenv:folder-checking", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, stand.Checking).Layout)(gtx)
			case stand.Free != "" && stand.Low:
				return u.Area("remenv:folder-free:low", u.Label(theme.FontUI, theme.TextSizeNote, uiview.SbAmber(), stand.Free).Layout)(gtx)
			case stand.Free != "":
				return u.Area("remenv:folder-free", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, stand.Free).Layout)(gtx)
			}
			return layout.Dimensions{}
		}
		var children []layout.FlexChild
		label := "A folder on " + h.Name + " for clones and their worktrees"
		if head != nil {
			label = ""
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(head), kit.Hspace(10), layout.Rigid(beside))
			}), kit.Vspace(6))
		}
		row := []layout.FlexChild{layout.Flexed(1, u.Field("remenv:folder", label, ed, remenv.DefaultSandboxDir, false))}
		row = append(row, buttons...)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx, row...)
		}))
		switch {
		case stand.Problem != "":
			children = append(children, kit.Vspace(4), layout.Rigid(u.Area("remenv:folder-why", u.wrapText(theme.FontUI, theme.TextSizeNote, theme.Danger, stand.Problem))))
			if u.remEnvSrc != nil {
				children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.SmallButton(gtx, recheck, "remenv:folder-check-again", "Check Again", false)
				}))
			}
		default:
			if clone, ex := u.folderExample(dir); ex != nil {
				children = append(children, kit.Vspace(4), layout.Rigid(u.Area("remenv:folder-example:"+clone, u.flow(ex...))))
			}
			if stand.Note != "" {
				children = append(children, kit.Vspace(2), layout.Rigid(u.dimPara("remenv:folder-note", stand.Note)))
			}
		}
		if head == nil && stand.Problem == "" {
			children = append(children, kit.Vspace(2), layout.Rigid(beside))
		}
		if foot != "" {
			children = append(children, kit.Vspace(2), layout.Rigid(u.dimPara("remenv:folder-try", foot)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) folderTryField(h core.RemEnv, s *remEnvTabState, use string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		stand := u.folderStand(h, strings.TrimSpace(s.folder.Text()))
		return u.folderField(h, &s.folder, &s.folderRecheck, nil, "",
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why := cmp.Or(stand.Problem, stand.Checking); why != "" {
					return u.DisabledButton(gtx, "btn:remenv-folder-use", use, why)
				}
				return u.Button(gtx, &s.folderUse, "btn:remenv-folder-use", use, true)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.folderCancel, "btn:remenv-folder-cancel", "Cancel", false)
			}))(gtx)
	}
}

func (u *UI) planSignIn(h core.RemEnv, p remenv.Plan, s *remEnvTabState) layout.Widget {
	si := p.SignIn
	return u.numbered(4, false, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(u.stepTitle("remenv-step:signin", si.Title, "", "", false, false)),
			kit.Vspace(4),
			layout.Rigid(u.para("remenv:signin-para", si.Paragraph, theme.Text)),
			kit.Vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.disclosure(gtx, &s.foldGoes, "remenv:what-goes", "What config files go there", s.goes)
			}),
		}
		if s.goes {
			goes := []detailRow{{"Also goes", seedLines(u)}}
			for _, r := range u.stepGrantRows(h) {
				if r.More != "" {
					more := r.More
					if r.Own != "" {
						more += " Without it, " + r.Without
					}
					goes = append(goes, detailRow{r.Label, []layout.Widget{u.para("remenv:goes-more:"+r.ID, more, theme.Text)}})
				}
			}
			children = append(children, kit.Vspace(6), layout.Rigid(u.detailRows("remenv:goes", goes)))
		}
		if keyRows := u.stepKeyWellRows(gtx, h, &s.keys); len(keyRows) > 0 {
			children = append(children, kit.Vspace(8), layout.Rigid(u.remEnvInsetGroup(keyRows...)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) remEnvInlineFoot(gtx layout.Context, h core.RemEnv, s *remEnvTabState) layout.Dimensions {
	if planShown(h) {
		return u.remEnvPlanFootBody(gtx, h, s)
	}
	return u.remEnvRunFootBody(gtx, h, s)
}

func (u *UI) remEnvTabFoot(gtx layout.Context, h core.RemEnv, s *remEnvTabState) layout.Dimensions {
	fullW := gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					sz := image.Pt(fullW, gtx.Constraints.Min.Y)
					kit.FillRect(gtx, sz, theme.Surface)
					return layout.Dimensions{Size: sz}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 11, Bottom: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						d := tabColumn(gtx, remEnvColumn, func(gtx layout.Context) layout.Dimensions {
							return u.remEnvInlineFoot(gtx, h, s)
						})
						d.Size.X = fullW
						return d
					})
				},
			)
		}),
	)
}

func (u *UI) remEnvPlanFootBody(gtx layout.Context, h core.RemEnv, s *remEnvTabState) layout.Dimensions {
	p := u.remEnvPlanOf(h)
	p.Waits = u.planWaits(h, p, s)
	asks := slices.Clone(p.Asked)
	for _, acc := range u.remEnvChatGPTTicked(h) {
		asks = append(asks, "Sign in to "+acc.Name+" in browser")
	}
	var rows []layout.FlexChild
	switch {
	case p.Waits != "":
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return uiview.FlowRowMiddle(gtx, 6, 2,
				u.Area("remenv:foot-head", u.Label(theme.FontUIBold, theme.TextSizeNote, uiview.SbAmber(), "Blocked:").Layout),
				u.Area("remenv:foot-line", u.wrapText(theme.FontUI, theme.TextSizeNote, theme.Text, p.Waits)),
			)
		}), kit.Vspace(8))
	case len(asks) > 0:
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			items := make([]layout.Widget, 0, len(asks)+1)
			items = append(items, u.Area("remenv:foot-head", u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "You'll be asked:").Layout))
			circled := []string{"①", "②", "③", "④", "⑤"}
			for i, a := range asks {
				prefix := ""
				if len(asks) > 1 && i < len(circled) {
					prefix = circled[i] + " "
				}
				items = append(items, u.wrapText(theme.FontUI, theme.TextSizeNote, theme.TextDim, prefix+a))
			}
			return u.Area("remenv:foot-line", func(gtx layout.Context) layout.Dimensions {
				return uiview.FlowRowMiddle(gtx, 10, 3, items...)
			})(gtx)
		}), kit.Vspace(8))
	}
	ctaLabel := remenv.StartSetupLabel
	for _, st := range h.Setup.Steps {
		if st.State == core.StepDone {
			ctaLabel = remenv.ContinueSetupLabel
			break
		}
	}
	btns := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			if p.Waits != "" {
				return u.DisabledButton(gtx, "btn:remenv-set-up", ctaLabel, p.Waits)
			}
			return u.Button(gtx, &s.setUp, "btn:remenv-set-up", ctaLabel, true)
		},
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.FlowRowMiddle(gtx, 8, 6, btns...)
			}),
		)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) remEnvRunFootBody(gtx layout.Context, h core.RemEnv, s *remEnvTabState) layout.Dimensions {
	btn := func(c *widget.Clickable, id, label string, primary bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, c, id, label, primary) }
	}
	var status string
	var btns []layout.Widget
	switch h.Setup.State {
	case core.SetupRunning:
		cur, total := runningStepIndex(h.Setup), len(h.Setup.Steps)
		if cur > 0 && total > 0 {
			status = fmt.Sprintf("Step %d of %d", cur, total)
		}
		btns = append(btns, btn(&s.stop, "btn:remenv-stop", "Stop", false))
	case core.SetupWaits:
		if l := waitingLines(h, u.remEnvPlanOf(h), u.liveOf(h)); waitingStep(h.Setup) < 2 || l == nil || !l.ForAdmin {
			btns = append(btns, btn(&s.notNow, "btn:remenv-not-now", "Back to Plan", false))
		}
	case core.SetupFailed:
		const goOn = "Try Again"
		plan := u.remEnvPlanOf(h)
		account, said := "", ""
		if failedStep(h.Setup) == core.RemEnvStepSandbox {
			account = accountWay(plan, h)
			for _, st := range h.Setup.Steps {
				if st.State == core.StepFailed {
					said = failedTrySaid(plan, h, st)
				}
			}
		}
		lead := account != "" && said != ""
		btns = append(btns, func(gtx layout.Context) layout.Dimensions {
			return u.FeedbackAbout(gtx, "remenv:"+string(h.ID), remEnvSetupFailure(h))
		})
		if failedOlder(h.Setup) != "" {
			btns = append(btns, btn(&s.update, "btn:remenv-setup-update", core.UpdateRemEnvLabel(h.Name), true))
		}
		if failedStep(h.Setup) == core.RemEnvStepSandbox {
			btns = append(btns, btn(&s.otherFolder, "btn:remenv-other-folder", "Try Another Folder…", false))
			if l := machineWay(plan, h); l != "" {
				btns = append(btns, btn(&s.useMachine, "btn:remenv-use-machine", l, false))
			}
			if account != "" && !lead {
				btns = append(btns, btn(&s.useAccount, "btn:remenv-use-account", account, false))
			}
		}
		btns = append(btns, btn(&s.notNow, "btn:remenv-not-now", "Back to Plan", false))
		if lead {
			btns = append(btns, btn(&s.goOn, "btn:remenv-go-on", goOn, false))
			btns = append(btns, btn(&s.useAccount, "btn:remenv-use-account", account, true))
		} else {
			btns = append(btns, btn(&s.goOn, "btn:remenv-go-on", goOn, failedOlder(h.Setup) == ""))
		}
	case core.SetupDone:
		title, _ := u.remEnvVerdict(h)
		again := title != h.Name+" is ready"
		btns = append(btns, btn(&s.close, "btn:remenv-close", "Close", false), func(gtx layout.Context) layout.Dimensions {
			return s.verify.Layout(&u.Kit, gtx, "btn:remenv-verify", "Verify Sandbox Isolation…", again, u.remEnvVerifying(h.ID))
		})
	}
	if status == "" {
		return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.FlowRowMiddle(gtx, 8, 6, btns...)
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, u.wrapText(theme.FontUI, theme.TextSizeNote, theme.TextDim, status)),
		kit.Hspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return uiview.FlowRowMiddle(gtx, 8, 6, btns...)
		}),
	)
}

func runningStepIndex(s core.RemEnvSetup) int {
	for i, st := range s.Steps {
		if st.State == core.StepNow {
			return i + 1
		}
	}
	return 0
}

func (u *UI) remEnvRun(gtx layout.Context, h core.RemEnv, s *remEnvTabState) layout.Dimensions {
	p := u.remEnvPlanOf(h)
	var live remenv.SetupLive
	if u.remEnvSrc != nil {
		live, _ = u.remEnvSrc.RemEnvSetupLive(h.ID)
	}
	children := []layout.FlexChild{layout.Rigid(u.remEnvRunHead(gtx, h))}
	if words := u.state.RemEnvUnverifiedWords(h); words != "" && h.Setup.State == core.SetupDone {
		children = append(children, kit.Vspace(3), layout.Rigid(u.remEnvUnverifiedLine(words, s)))
	}
	if h.Setup.State == core.SetupDone && u.remEnvSrc != nil {
		if run, ok := u.remEnvSrc.RemEnvIsolationRun(h.ID); ok {
			children = append(children, kit.Vspace(kit.TabHeadGap), layout.Rigid(u.remEnvIsolationRun(h, run, &s.iso, "remenv-verify", true)))
		}
	}
	stepWidgets := make([]layout.Widget, 0, len(h.Setup.Steps))
	for i, st := range h.Setup.Steps {
		stepWidgets = append(stepWidgets, u.remEnvRunStep(h, p, s, i+1, st, live))
	}
	if len(stepWidgets) > 0 {
		children = append(children, kit.Vspace(14), layout.Rigid(u.remEnvWell(stepWidgets...)))
	}
	children = append(children, layout.Rigid(u.remEnvRunExtras(h, s)))
	if h.Setup.State == core.SetupDone {
		children = append(children, kit.Vspace(10))
		children = append(children, u.remEnvOthersAgents(gtx, h, s)...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) remEnvVerdict(h core.RemEnv) (title, line string) {
	took := "Set up in " + stepTook(h.Setup.Ended.Sub(h.Setup.Began))
	if d := u.readyLine(h); d != "" {
		took += ", with " + d
	}
	took += "."
	var run isolation.Run
	if u.remEnvSrc != nil {
		run, _ = u.remEnvSrc.RemEnvIsolationRun(h.ID)
	}
	_, bad := run.ViewAt(u.now).Counted()
	switch {
	case bad > 0:
		return h.Name + " isn't safe yet", took
	case run.State == isolation.Failed, h.Unverified != nil:
		return h.Name + " is set up, not verified", took
	}
	return h.Name + " is ready", took
}

func (u *UI) remEnvRunHead(gtx layout.Context, h core.RemEnv) layout.Widget {
	st := h.Setup
	title, line := "Setting up "+h.Name, h.Account()+". You can close this tab; the setup goes on."
	ink := kit.Colour(theme.TextDim)
	runs := false
	clock := settingsview.ClockText(u.now.Sub(st.Began))
	stepName := func(state core.StepState) string {
		for _, x := range st.Steps {
			if x.State == state {
				return x.Name
			}
		}
		return ""
	}
	switch st.State {
	case core.SetupWaits:
		title, ink = h.Name+" waits for you", uiview.SbAmber()
		line = fmt.Sprintf("Step %d of %d: %s.", waitingStep(st), len(st.Steps), stepName(core.StepWaits))
	case core.SetupFailed:
		title, ink = h.Name+" isn't set up yet", settingsview.SbRed()
		line = stepName(core.StepFailed) + " failed. What was done stays."
		clock = settingsview.ClockText(st.Ended.Sub(st.Began))
	case core.SetupDone:
		title, line = u.remEnvVerdict(h)
		clock = ""
	default:
		runs = true
		u.WakeAt(gtx.Now.Add(time.Second))
	}
	return u.Area("remenv-run:head", u.Area("remenv-run:title", u.Area("remenv-run:line", func(gtx layout.Context) layout.Dimensions {
		head := kit.TabHead{ID: "remenv", Title: title, Lead: line, LeadInk: ink}
		if clock != "" {
			head.Actions = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !runs {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 8}.Layout(gtx, u.Spinner(theme.Accent))
					}),
					layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSize, theme.TextDim, clock).Layout),
				)
			}
		}
		return u.TabHeadView(gtx, head)
	})))
}

func (u *UI) remEnvUnverifiedLine(words string, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.Area("remenv-run:unverified", func(gtx layout.Context) layout.Dimensions {
			return uiview.FlowRow(gtx, 6, 2,
				func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, words)
					l.MaxLines = 0
					return l.Layout(gtx)
				},
				func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &s.verifyAgain, "btn:remenv-verify-again", "Verify Sandbox Isolation…", theme.TextSize)
				})
		})(gtx)
	}
}

func (u *UI) readyLine(h core.RemEnv) string {
	var parts []string
	switch h.Docker {
	case remenv.AnswerAccount:
		v := h.Facts.Docker.Account.Version
		if v == "" {
			v = remenv.DockerVersion
		}
		parts = append(parts, "Docker "+shortVersion(v)+" in this account")
	case remenv.AnswerMachine:
		parts = append(parts, "the machine's Docker "+shortVersion(h.Facts.Docker.Machine.Server))
	}
	return strings.Join(parts, ", ")
}

func shortVersion(v string) string {
	p := strings.Split(v, ".")
	if len(p) > 2 {
		p = p[:2]
	}
	return strings.Join(p, ".")
}

func waitingStep(s core.RemEnvSetup) int {
	for i, st := range s.Steps {
		if st.State == core.StepWaits {
			return i + 1
		}
	}
	return 0
}

func waitingLines(h core.RemEnv, p remenv.Plan, live remenv.SetupLive) *remenv.RootLines {
	if waitingStep(h.Setup) == 3 {
		if l, ok := remenv.RestartLines(h.Facts); ok {
			return &l
		}
		return nil
	}
	if live.Waiting.Lines != nil {
		return live.Waiting.Lines
	}
	return p.Docker.Lines
}

func (u *UI) remEnvRunStep(h core.RemEnv, p remenv.Plan, s *remEnvTabState, n int, st core.RemEnvStep, live remenv.SetupLive) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		state := string(st.State)
		if state == "" {
			state = "todo"
		}
		var mark layout.Widget
		sent := false
		nameInk, font := theme.Text, theme.FontUI
		detail, detailInk := st.Detail, theme.TextDim
		clock := ""
		frac := float32(-1)
		switch st.State {
		case core.StepDone:
			mark = uiview.SbIcon(u.SbIcons().Check, uiview.SbGreen(), 14)
			clock = stepTook(st.Took)
			if st.ID != core.RemEnvStepServer && st.ID != core.RemEnvStepSandbox && st.ID != core.RemEnvStepImage {
				detail = ""
			}
			if st.ID == core.RemEnvStepServer && sentStep(st) {
				sent = true
			}
		case core.StepNow:
			mark, font = u.Spinner(theme.Accent), theme.FontUIBold
			clock = runningClock(st, gtx.Now)
			detail, frac = liveDetail(h, st, live, u.remEnvChatGPTTicked(h))
		case core.StepWaits:
			mark, font, detailInk = kit.WaitsDot, theme.FontUIBold, uiview.SbAmber()
			if n, of, ok := u.runningLines(h, live); ok {
				detail = fmt.Sprintf("running line %d of %d", n, of)
			}
		case core.StepFailed:
			mark, nameInk, font = uiview.SbIcon(u.SbIcons().Cross, settingsview.SbRed(), 14), settingsview.SbRed(), theme.FontUIBold
			clock = stepTook(st.Took)
		default:
			mark = func(gtx layout.Context) layout.Dimensions { return u.stepRing(gtx, n, false) }
			nameInk = theme.TextDim
			if st.ID == core.RemEnvStepSignIn && !p.SignIn.SignIn && p.SignIn.Title != remenv.KeysName(h.Name) {
				detail = "your browser opens when it is its turn"
			}
		}
		rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Pt(gtx.Dp(20), gtx.Dp(20))
						return layout.Center.Layout(gtx, mark)
					})
				}),
				layout.Rigid(u.named(st.Name, font, theme.TextSize, nameInk)),
				kit.Hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					if sent {
						return u.QuietControl(gtx, &s.foldSent, "remenv:sent-what", func(gtx layout.Context) layout.Dimensions {
							arrow := "›"
							if s.sentMore {
								arrow = "⌄"
							}
							ws := noted(say(detail + "  " + arrow))
							ws[0].Color = theme.TextDim
							return u.flow(ws...)(gtx)
						})
					}
					ws := noted(say(detail))
					ws[0].Color = detailInk
					return u.flow(ws...)(gtx)
				}),
				kit.Hspace(10),
				layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, clock).Layout),
			)
		})}
		if sent && s.sentMore {
			rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 32}.Layout(gtx, u.detailRows("remenv:sent", u.sentDetail(h)))
			}))
		}
		if frac >= 0 {
			rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 32}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return remEnvBar(gtx, frac, 250) })
			}))
		}
		if st.State == core.StepWaits {
			rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 32}.Layout(gtx, u.waitingBody(h, p, s, st))
			}))
		}
		if st.ID == core.RemEnvStepSandbox && st.State == core.StepNow && len(live.Probe) > 0 {
			rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 32}.Layout(gtx, u.probeSteps(live.Probe))
			}))
		}
		if st.State == core.StepFailed && st.ServerOlder != "" {
			older := st.ServerOlder
			rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 32}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, older)
					l.MaxLines = 0
					return u.Area("remenv-setup-older:"+string(h.ID), l.Layout)(gtx)
				})
			}))
		}
		if said := failedTrySaid(p, h, st); said != "" {
			rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 32}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, said)
					l.MaxLines = 0
					return u.Area("remenv-setup-said:"+string(h.ID), l.Layout)(gtx)
				})
			}))
		}
		if st.State == core.StepFailed && st.Output != "" {
			show, hide := "Show What Ran", "Hide What Ran"
			if st.ID == core.RemEnvStepImage {
				show, hide = "Show the Whole Log", "Hide the Log"
			}
			if s.ran {
				show = hide
			}
			rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 32}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.disclosure(gtx, &s.showRan, "remenv:show-ran", show, s.ran)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !s.ran {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.OutputBox(gtx, "remenv:ran", uiview.Output{Text: st.Output, Failed: true, Ended: true,
									Open: &core.OpenOutputTab{Name: st.Name + " on " + h.Name, Text: st.Output}}, &s.ranOut)
							})
						}),
					)
				})
			}))
		}
		return kit.LabelledBox("remenv-run-step:"+st.ID+":"+state, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})(gtx)
	}
}

func (u *UI) probeSteps(steps []remenv.ProbeStep) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		for i, ps := range steps {
			if ps.Text == "" {
				continue
			}
			mark := uiview.SbIcon(u.SbIcons().Check, uiview.SbGreen(), 12)
			if ps.Failed != "" {
				mark = uiview.SbIcon(u.SbIcons().Cross, settingsview.SbRed(), 12)
			}
			children = append(children, layout.Rigid(u.Area(fmt.Sprintf("remenv-probe:%d", i), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(mark),
					kit.Hspace(8),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, ps.Text).Layout),
				)
			})), kit.Vspace(3))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func runningClock(st core.RemEnvStep, now time.Time) string {
	d := now.Sub(st.Began)
	clock := settingsview.ClockText(d)
	if st.Typical > 0 && d >= core.WaitShownAfter {
		if w := core.WaitWhen(core.StepWait{Since: st.Began, Typical: st.Typical, Forecast: st.Forecast}, now); w != "" {
			clock += " · " + w
		}
	}
	return clock
}

func stepTook(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1f s", max(d, 0).Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Round(time.Second)/time.Second))
	}
	return settingsview.ClockText(d)
}

func sentStep(st core.RemEnvStep) bool {
	return st.Detail == remenv.SentNote(true) || st.Detail == remenv.SentNote(false)
}

func (u *UI) sentDetail(h core.RemEnv) []detailRow {
	var c remenv.Carried
	if u.remEnvSrc != nil {
		c = u.remEnvSrc.RemEnvCarried(h.Facts.Arch)
	}
	release := fmt.Sprintf("bento's server, revision %d", h.Revision)
	if c.Version != "" && c.Revision == h.Revision {
		release = fmt.Sprintf("bento's server %s, revision %d", c.Version, h.Revision)
	}
	rows := []detailRow{{"Release", []layout.Widget{u.flow(say(release))}}}
	if c.Revision != h.Revision {
		return rows
	}
	if c.Signed {
		rows = append(rows,
			detailRow{"Built by", []layout.Widget{u.flow(sayPath("github.com/ThreeDotsLabs/bento"), say(", its release script"))}},
			detailRow{"Signed", []layout.Widget{u.flow(sayGreen("Yes"), say(" · checked on this Mac with bento's release key before it left"))}})
	} else {
		rows = append(rows,
			detailRow{"Built by", []layout.Widget{u.flow(say("a development build of bento, not a release"))}},
			detailRow{"Signed", []layout.Widget{u.flow(say("No · a development build carries no signature"))}})
	}
	if sum := c.SHA256; len(sum) > 8 {
		rows = append(rows, detailRow{"SHA-256", []layout.Widget{u.flow(sayPath(sum[:4]+"…"+sum[len(sum)-4:]), say(" · the same on "+h.Name+" after the copy"))}})
	}
	return rows
}

func liveDetail(h core.RemEnv, st core.RemEnvStep, live remenv.SetupLive, chatgpt []core.Account) (string, float32) {
	switch st.ID {
	case core.RemEnvStepServer:
		if live.Sent.Checking {
			return "checking it on " + h.Name, -1
		}
		if live.Sent.Total > 0 {
			return fmt.Sprintf("sending %s of %s", strings.TrimSuffix(remenv.MB(live.Sent.Sent), " MB"), remenv.MB(live.Sent.Total)), float32(live.Sent.Sent) / float32(live.Sent.Total)
		}
	case core.RemEnvStepDocker:
		if p := live.Progress; p.Total > 0 {
			return fmt.Sprintf("%s · %s of %s", p.Text, strings.TrimSuffix(remenv.MB(p.Done), " MB"), remenv.MB(p.Total)), float32(p.Done) / float32(p.Total)
		} else if p.Text != "" {
			return p.Text, -1
		}
	case core.RemEnvStepImage:
		if p := live.Progress; p.Total > 0 {
			return fmt.Sprintf("step %d of %d", p.Done, p.Total), -1
		} else if p.Text != "" {
			return p.Text, -1
		}
	case core.RemEnvStepSignIn:
		if st.Detail != "" {
			return st.Detail, -1
		}
		switch len(chatgpt) {
		case 0:
		case 1:
			return "your browser opens on this Mac for " + chatgpt[0].Name, -1
		default:
			return fmt.Sprintf("your browser opens on this Mac for each of %d ChatGPT sign-ins", len(chatgpt)), -1
		}
	}
	return st.Detail, -1
}

func (u *UI) remEnvChatGPTTicked(h core.RemEnv) []core.Account {
	var out []core.Account
	for _, acc := range u.state.RemEnvKeyAccounts() {
		if acc.Agent == core.AgentCodex && acc.Kind == core.AccountPlan && slices.Contains(h.Choice.Keys, string(acc.ID)) {
			out = append(out, acc)
		}
	}
	return out
}

func browserOpens(claude bool, chatgpt int) string {
	n := chatgpt
	if claude {
		n++
	}
	switch n {
	case 0:
		return "no browser opens"
	case 1:
		return "your browser opens once"
	case 2:
		return "your browser opens twice"
	}
	return fmt.Sprintf("your browser opens %d times", n)
}

func remEnvBar(gtx layout.Context, frac float32, width unit.Dp) layout.Dimensions {
	w, h := gtx.Dp(width), gtx.Dp(4)
	kit.MeterFace(gtx, image.Pt(w, h), frac, theme.Accent)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (u *UI) waitingBody(h core.RemEnv, p remenv.Plan, s *remEnvTabState, st core.RemEnvStep) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if st.ID == core.RemEnvStepServer {
			return u.lingerBody(gtx, h, s)
		}
		if st.ID == core.RemEnvStepSignIn && p.SignIn.SignIn {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.para("remenv:plan-sign-in", p.SignIn.Paragraph, theme.Text)),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &s.planSignIn, "btn:remenv-plan-sign-in", "Sign In…", true)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &s.skipSignIn, "btn:remenv-skip-sign-in", "Skip", false)
						}),
					)
				}),
			)
		}
		live := u.liveOf(h)
		l := waitingLines(h, p, live)
		if l == nil {
			return u.Button(gtx, &s.checkAgain, "btn:remenv-check-again", "Check Again", false)
		}
		docker := st.ID == core.RemEnvStepDocker
		var marks []remenv.LineMark
		var children []layout.FlexChild
		if docker {
			children = append(children, layout.Rigid(u.dimPara("remenv:host-read", remenv.HostRead(h.Facts, p.Docker.Picked))), kit.Vspace(8))
			marks = live.Waiting.Marks
			if u.remEnvSrc != nil {
				u.remEnvSrc.RemEnvTabShown(h.ID)
			}
		}
		if st.ID == core.RemEnvStepSandbox {
			children = []layout.FlexChild{layout.Rigid(u.para("remenv:restart-why", remenv.RestartWhy(h.Name, h.Facts.Account), theme.Text)), kit.Vspace(8)}
		}
		if l.ForAdmin {
			children = append(children,
				layout.Rigid(u.adminLinesBox(h, *l, marks, live.Waiting, docker, s)),
				layout.Rigid(u.rootRan(h, live.Waiting, s)),
			)
		} else {
			children = append(children, layout.Rigid(u.sudoLinesBox(h, *l, marks, s)))
		}
		if docker {
			children = append(children, kit.Vspace(8), layout.Rigid(u.checkedLine(live.Waiting)))
		}
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := "Check Again"
			if live.Waiting.Looking {
				label = "Checking…"
			}
			row := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.checkAgain, "btn:remenv-check-again", label, false)
			})}
			if l.ForAdmin {
				row = append(row, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &s.notNow, "btn:remenv-not-now", "Back to Plan", false)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
		}))
		if docker {
			children = append(children, kit.Vspace(14), layout.Rigid(u.waysOut(h, p, *l, live.Waiting, &s.lines)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) restartEnded(gtx layout.Context, h core.RemEnv, b remenv.LinesBlock, s *remEnvTabState) layout.Dimensions {
	restarted := slices.ContainsFunc(b.Lines, func(l remenv.BlockLine) bool { return l.Restarts && l.State == remenv.BlockRan })
	if !s.restartRan && !restarted {
		return layout.Dimensions{}
	}
	t := u.shells(core.RemEnvTermID(h.ID))
	if t == nil {
		return layout.Dimensions{}
	}
	if ended, _ := t.Exited(); !ended {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 8}.Layout(gtx,
		u.dimPara("remenv:terminal-ended", "This terminal ended with "+h.Facts.Account+"'s programs when bento's server restarted."))
}

func (u *UI) remEnvTerminalView(gtx layout.Context, h core.RemEnv) layout.Dimensions {
	id := core.RemEnvTermID(h.ID)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(linesTermHeight)))
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	t := u.shells(id)
	if t == nil {
		return u.Area("remenv:terminal", func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "The terminal on "+h.Name+" starts when it is shown.").Layout)
		})(gtx)
	}
	return u.Area("remenv:terminal", func(gtx layout.Context) layout.Dimensions {
		return u.Term.Layout(&u.WindowView, gtx, core.Pane{ID: id, Kind: core.PaneShell}, t)
	})(gtx)
}

func (u *UI) lingerBody(gtx layout.Context, h core.RemEnv, s *remEnvTabState) layout.Dimensions {
	l, ok := remenv.LingerLine(h.Facts)
	children := []layout.FlexChild{
		layout.Rigid(u.para("remenv:linger-why", "bento's server and its agents would end with your last connection, and this account may not change that.", theme.Text)),
		kit.Vspace(8),
	}
	if ok {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Box(gtx, theme.BorderLight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.dimPara("remenv:linger-head", "For an admin of "+h.Name+" · "+l.Lines[0].Title)),
								kit.Vspace(6),
								layout.Rigid(u.Area("remenv:linger-line", u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, l.Lines[0].Command).Layout)),
							)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &s.copyLinger, "btn:remenv-copy-linger", u.copiedWords(s.lingerCopied, gtx.Now), true)
						}),
					)
				})
			})
		}), kit.Vspace(8))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &s.checkAgain, "btn:remenv-check-again", "Check Again", false)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &s.anyway, "btn:remenv-go-on-anyway", "Go On Anyway", false)
				}),
			)
		}),
		kit.Vspace(6),
		layout.Rigid(u.dimPara("remenv:linger-cost", remenv.LingerAnywayCost)),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) remEnvRunExtras(h core.RemEnv, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		if h.Setup.State == core.SetupFailed && s.folderOpen {
			children = append(children, kit.Vspace(12), layout.Rigid(u.folderTryField(h, s, "Try It")))
		}
		if l, _, ok := u.cpuFixOf(h); ok && h.Setup.State == core.SetupDone && !s.fixPut {
			children = append(children, kit.Vspace(14), layout.Rigid(u.cpuFixBox(h, l, s)))
		}
		if len(children) == 0 {
			return layout.Dimensions{}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func failedOlder(st core.RemEnvSetup) string {
	for _, s := range st.Steps {
		if s.State == core.StepFailed {
			return s.ServerOlder
		}
	}
	return ""
}

func failedStep(st core.RemEnvSetup) string {
	for _, s := range st.Steps {
		if s.State == core.StepFailed {
			return s.ID
		}
	}
	return ""
}

func machineWay(p remenv.Plan, h core.RemEnv) string {
	if h.Docker == remenv.AnswerMachine || p.Docker.Picked == remenv.AnswerMachine {
		return ""
	}
	for _, a := range p.Docker.Answers {
		if a.ID == remenv.AnswerMachine && a.Grey == "" {
			if strings.HasPrefix(a.Title, "Use") {
				return "Use the Machine's Docker"
			}
			return "Install the Machine's Docker…"
		}
	}
	return ""
}

func triedDocker(p remenv.Plan, h core.RemEnv) remenv.DockerAnswer {
	return cmp.Or(h.Docker, p.Docker.Picked)
}

func accountWay(p remenv.Plan, h core.RemEnv) string {
	if triedDocker(p, h) != remenv.AnswerMachine {
		return ""
	}
	for _, a := range p.Docker.Answers {
		if a.ID == remenv.AnswerAccount && a.Grey == "" {
			if strings.HasPrefix(a.Title, "Use") {
				return "Use Docker in This Account"
			}
			return "Install Docker in This Account"
		}
	}
	return ""
}

func failedTrySaid(p remenv.Plan, h core.RemEnv, st core.RemEnvStep) string {
	if st.State != core.StepFailed || st.ID != core.RemEnvStepSandbox {
		return ""
	}
	return remenv.ProbeSaid(st.Output, triedDocker(p, h), h.Name)
}

func shownLines(l remenv.RootLines) string {
	lines := make([]string, len(l.Lines))
	for i, x := range l.Lines {
		lines[i] = x.Command
	}
	return strings.Join(lines, "\n")
}

func (u *UI) RemEnvCopy(pane core.ID) (remenv.WaitingCopy, bool) {
	if u.remEnvSrc == nil {
		return remenv.WaitingCopy{}, false
	}
	return u.remEnvSrc.RemEnvCopy(pane)
}

func (u *UI) HoldRemEnvCopy(pane core.ID) {
	if u.remEnvSrc != nil {
		u.remEnvSrc.HoldRemEnvCopy(pane)
	}
}

func (u *UI) DropRemEnvCopy(pane core.ID) {
	if u.remEnvSrc != nil {
		u.remEnvSrc.DropRemEnvCopy(pane)
	}
}

func (u *UI) remEnvVerifying(id core.ID) bool {
	if u.remEnvSrc == nil {
		return false
	}
	run, ok := u.remEnvSrc.RemEnvIsolationRun(id)
	return ok && run.State == isolation.Running
}

func (u *UI) remEnvIsolationRun(h core.RemEnv, run isolation.Run, st *uiview.IsolationRunState, id string, card bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := uiview.IsolationRunProps{ID: id, Run: run, ReduceMotion: u.reduceMotion, Card: card,
			Copy:         func(report string) { uiview.CopyText(gtx, report) },
			Update:       func() { u.remEnvSrc.UpdateRemEnvServer(h.ID) },
			Output:       u.OutputBox,
			UpdateServer: func() { u.askUpdateRemEnv(h) },
		}
		if sp, ok := u.state.SpaceByName(run.Space); ok && run.Space != "" {
			p.Settings = func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox) }
		}
		ran := func(gtx layout.Context) layout.Dimensions { return uiview.IsolationRun(&u.Kit, gtx, st, p) }
		if run.Err == "" {
			return ran(gtx)
		}
		w := u.LocalNetwork(id+":"+string(h.ID), h.Target, run.Err, nil)
		if w == nil {
			return ran(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(ran), kit.Vspace(8), layout.Rigid(w))
	}
}

func (u *UI) cpuFixOf(h core.RemEnv) (remenv.RootLines, core.Space, bool) {
	if remenv.CPULimitHolds(h.Facts, h.Docker) {
		return remenv.RootLines{}, core.Space{}, false
	}
	for _, sp := range u.state.Spaces {
		if sp.Sandbox.Limits.CPUs == 0 && sp.Sandbox.Limits.CPUsPct == 0 {
			continue
		}
		for _, wt := range sp.Worktrees {
			if wt.RemEnv == h.ID {
				l, ok := remenv.DelegateLines(h.Facts)
				return l, sp, ok
			}
		}
	}
	return remenv.RootLines{}, core.Space{}, false
}

func (u *UI) cpuFixBox(h core.RemEnv, l remenv.RootLines, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		who := h.Account()
		sub := "They set a permanent CPU limit for " + who + "'s own programs. You have sudo there, so you can run them yourself."
		if l.ForAdmin {
			sub = "They set a permanent CPU limit for " + who + "'s own programs. " + remenv.AdminWhyStart(h.Facts) + ": they are for an admin of " + h.Name + "."
		}
		button := func(c *widget.Clickable, id, label string, primary bool) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, c, id, label, primary) })
		}
		p := linesBoxProps{id: "remenv:cpu-lines", lines: l}
		if l.ForAdmin {
			p.say = "Send them to whoever runs " + h.Name + ". When they have run, press Check Again."
			p.buttons = []layout.FlexChild{
				button(&s.fixCopy, "btn:remenv-cpu-copy", u.copiedWords(s.fixCopied, gtx.Now), true), kit.Hspace(8),
				button(&s.fixCheck, "btn:remenv-cpu-check", "Check Again", false), kit.Hspace(8),
				button(&s.fixLater, "btn:remenv-cpu-not-now", "Not Now", false),
			}
		} else {
			p.block = u.linesBlock(h)
			marks, _ := p.block.Marks(l, nil)
			shown := terminalShown(s, p.block)
			p.say = linesSentence(h, len(l.Left(marks).Lines), p.block.Running, shown)
			p.terminal, p.showTerm = true, !shown
			p.buttons = []layout.FlexChild{
				u.linesRunButton(s, &s.fixRun, "btn:remenv-cpu-run", l, p.block, nil), kit.Hspace(8),
				button(&s.fixCopy, "btn:remenv-cpu-copy", u.copiedWords(s.fixCopied, gtx.Now), false), kit.Hspace(8),
				button(&s.fixLater, "btn:remenv-cpu-not-now", "Not Now", false),
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("remenv:cpu-fix-title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Holding a CPU limit needs "+l.Count()+" run as root").Layout)),
			kit.Vspace(6),
			layout.Rigid(u.para("remenv:cpu-fix-why", sub, theme.Text)),
			kit.Vspace(10),
			layout.Rigid(u.rootLinesBox(h, p, s)),
		)
	}
}

func seedWords(cfg sandbox.MacConfig, known bool) [][]codeview.ProseSpan {
	files := []codeview.ProseSpan{sayPath("~/.claude"), say("'s ")}
	n := 0
	for _, name := range remenv.ClaudeSeedNames {
		if seedNamedWhenThere[name] && (!known || !slices.Contains(cfg.ClaudeParts, name)) {
			continue
		}
		if n > 0 {
			files = append(files, say(", "))
		}
		files = append(files, sayPath(name))
		n++
	}
	if known {
		files = append(files, scriptWords("its status line's", cfg.StatusLine.Scripts)...)
		files = append(files, scriptWords("its file suggestions'", cfg.StatusLine.SuggestionScripts)...)
	}
	settings := []codeview.ProseSpan{say("its "), sayPath("settings.json"), say(", without ")}
	for i, n := range remenv.ClaudeSettingsLeftOut {
		switch {
		case i == len(remenv.ClaudeSettingsLeftOut)-1:
			settings = append(settings, say(" or "))
		case i > 0:
			settings = append(settings, say(", "))
		}
		settings = append(settings, say(n))
	}
	return [][]codeview.ProseSpan{
		files,
		settings,
		{sayPath("~/.claude.json"), say(", Claude Code's own settings file: " + remenv.ClaudeJSONWords)},
		{say("each to an agent's own folder there, ~/.claude's parts made this Mac's again at each start; nothing else")},
	}
}

var seedNamedWhenThere = map[string]bool{"keybindings.json": true, "rules": true}

func scriptWords(whose string, scripts []statusline.Script) []codeview.ProseSpan {
	goes := statusline.Pick(scripts, remenv.ClaudeSeedNames, nil).Mount
	if len(goes) == 0 {
		return nil
	}
	out := []codeview.ProseSpan{say(", and " + whose + " script, ")}
	if len(goes) > 1 {
		out[0] = say(", and " + whose + " scripts, ")
	}
	for i, s := range goes {
		switch {
		case i > 0 && i == len(goes)-1:
			out = append(out, say(" and "))
		case i > 0:
			out = append(out, say(", "))
		}
		out = append(out, sayPath(s.Rel))
	}
	return out
}

func seedLines(u *UI) []layout.Widget {
	var cfg sandbox.MacConfig
	known := false
	if u.sandbox != nil {
		cfg, known = u.sandbox.MacConfig()
	}
	var out []layout.Widget
	for _, l := range seedWords(cfg, known) {
		out = append(out, u.flow(l...))
	}
	return out
}

func (u *UI) remEnvOthersAgents(gtx layout.Context, h core.RemEnv, s *remEnvTabState) []layout.FlexChild {
	if u.remEnvSrc == nil {
		return nil
	}
	live, ok := u.remEnvSrc.RemEnvLive(h.ID)
	if !ok {
		return nil
	}
	type agentRow struct {
		ag   remenv.RemEnvAgent
		sp   core.Space
		has  bool
		repo string
	}
	var order []string
	blocks := map[string][]agentRow{}
	for _, ag := range live.Agents {
		if ag.Device == "" || ag.Device == h.Device || ag.DeviceName == "" {
			continue
		}
		if s.agentRows == nil {
			s.agentRows = map[string]*widget.Clickable{}
		}
		c := s.agentRows[ag.TerminalID]
		if c == nil {
			c = &widget.Clickable{}
			s.agentRows[ag.TerminalID] = c
		}
		spaceID := core.ID(live.AgentSpaces[ag.TerminalID])
		sp, has := u.state.Space(spaceID)
		if c.Clicked(gtx) && has {
			u.sink.Push(core.OpenRemEnvAgent{RemEnvID: h.ID, SpaceID: sp.ID, TerminalID: ag.TerminalID, WorktreeDir: ag.WorktreeDir, Branch: ag.Branch, From: ag.DeviceName, Agent: ag.Agent})
		}
		if _, seen := blocks[ag.Device]; !seen {
			order = append(order, ag.Device)
		}
		blocks[ag.Device] = append(blocks[ag.Device], agentRow{ag: ag, sp: sp, has: has, repo: remenv.SameRepository(ag.Origin)})
	}
	if s.newSpace.Clicked(gtx) {
		u.OpenNewSpaceSheet()
	}
	var out []layout.FlexChild
	for _, dev := range order {
		rows := blocks[dev]
		slices.SortStableFunc(rows, func(a, b agentRow) int {
			if a.has != b.has {
				if a.has {
					return -1
				}
				return 1
			}
			if a.has {
				return strings.Compare(a.repo, b.repo)
			}
			return 0
		})
		out = append(out, kit.Vspace(14), layout.Rigid(u.Area("remenv-agents-from:"+dev, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Started from "+rows[0].ag.DeviceName).Layout)), kit.Vspace(4))
		for i, r := range rows {
			if r.has && r.repo != "" && (i == 0 || !rows[i-1].has || rows[i-1].repo != r.repo) {
				n := 0
				for _, o := range rows[i:] {
					if o.has && o.repo == r.repo {
						n++
					}
				}
				say := RemEnvAgentsSay(h.Name, r.repo, n)
				out = append(out, layout.Rigid(u.Area("remenv-agents-say:"+dev+":"+r.repo, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, say).Layout)), kit.Vspace(2))
			}
			out = append(out, layout.Rigid(u.remEnvAgentRow(h, r.ag, r.sp, r.has, s.agentRows[r.ag.TerminalID], &s.newSpace)))
		}
	}
	return out
}

func RemEnvAgentsSay(remEnv, repo string, n int) string {
	if n > 1 {
		return remEnv + " says these are clones of " + repo
	}
	return remEnv + " says it is a clone of " + repo
}

func RemEnvAgentRowLine(remEnv string, ag remenv.RemEnvAgent) string {
	if ag.Agent == string(core.AgentOpencode) {
		return "on an account's key " + ag.DeviceName + " handed over"
	}
	if ag.SignIn == remenv.KeySignIn {
		return "on a Claude plan signed in on " + remEnv
	}
	return "on " + remenv.MacOwn(ag.DeviceName, remEnvSignInWords(ag.SignIn))
}

func (u *UI) remEnvAgentRow(h core.RemEnv, ag remenv.RemEnvAgent, sp core.Space, has bool, c, newSpace *widget.Clickable) layout.Widget {
	address := remenv.SameRepository(ag.Origin)
	where := cmp.Or(address, "its repository")
	if has {
		where = sp.Name
	}
	if ag.Branch != "" {
		where += " / " + ag.Branch
	}
	state := "not working"
	switch ag.Status {
	case remenv.AgentWorking:
		state = "working"
	case remenv.AgentAsking:
		state = "to allow"
	}
	if ag.StateAway {
		state = "its state comes from " + cmp.Or(ag.StateFrom, "the Mac that started it") + ", which isn't connected"
	}
	line := RemEnvAgentRowLine(h.Name, ag)
	ink, dim, lineInk := theme.Text, theme.TextDim, theme.TextDim
	if !has {
		line = remenv.CantOpenWords(h.Name, ag.Origin)
		ink, dim, lineInk = theme.TextFaint, theme.TextFaint, theme.Text
	}
	status := core.Idle
	if ag.Works() {
		status = core.Working
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								sz := gtx.Dp(8)
								defer clip.Ellipse{Max: image.Pt(sz, sz)}.Push(gtx.Ops).Pop()
								paint.Fill(gtx.Ops, theme.StatusColor(status))
								return layout.Dimensions{Size: image.Pt(sz, sz)}
							})
						}),
						layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, ink, ag.Agent).Layout),
						kit.Hspace(8),
						layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, dim, where).Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, dim, state).Layout),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Area("remenv-agent-line:"+ag.TerminalID, u.Label(theme.FontUI, theme.TextSizeSmall, lineInk, line).Layout)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if has || newSpace == nil {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, newSpace, "btn:remenv-agent-new-space:"+ag.TerminalID, "New Space…")
								})
							}))
					})
				}),
			)
		})
	}
	if !has {
		return kit.Labelled("remenv-agent:"+ag.TerminalID+":off", row)
	}
	return func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled("btn:remenv-agent:"+ag.TerminalID, row))
	}
}

func remEnvSignInWords(signIn string) string {
	switch signIn {
	case remenv.KeyChatGPT:
		return "ChatGPT sign-in for this remote environment"
	case remenv.KeyAPIKey:
		return "API key"
	case remenv.KeyGateway:
		return "gateway's key"
	}
	return "Claude sign-in"
}

func remEnvSetupFailure(h core.RemEnv) core.FeedbackFailure {
	fl := core.FeedbackFailure{Kind: core.FailureRemEnv, Sentence: "A remote environment's setup failed"}
	for _, st := range h.Setup.Steps {
		if st.State == core.StepFailed {
			fl.Sentence = "A remote environment's setup failed at " + st.Name
			fl.Said, fl.Output = st.Detail, st.Output
		}
	}
	return fl
}
