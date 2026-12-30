package core

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	MinSidebarWidth     = 160
	MaxSidebarWidth     = 600
	DefaultSidebarWidth = 260
)

const (
	MinShipStepsWidth     = 240
	MaxShipStepsWidth     = 900
	DefaultShipStepsWidth = 360
)

const (
	MinAskWidth         = 480
	MaxAskWidth         = 2400
	DefaultAskWidth     = 600
	DefaultAskDiffWidth = 960
)

type NotFoundError struct {
	Kind string
	ID   ID
}

func (e NotFoundError) Error() string {
	return fmt.Sprintf("%s %q not found", e.Kind, e.ID)
}

type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

var ErrUnknownCommand = errors.New("unknown command")

func NewState() *State {
	return &State{
		Sidebar: Sidebar{
			Width:         DefaultSidebarWidth,
			AgentsGrouped: true,
			AgentsSort:    SortByRecent,
		},
		Settings: Settings{AgentsAskSaid: true, NewSpaceAgentMigrated: true},
	}
}

func Apply(s *State, cmd Command) ([]Event, error) {
	return ApplyAt(s, cmd, Now())
}

func ApplyAt(s *State, cmd Command, now time.Time) ([]Event, error) {
	a := &applier{s: s, now: now.Round(0)}
	if err := s.refuseGitless(cmd); err != nil {
		return nil, err
	}
	still, stillAgent := boardAgentOf(cmd)
	stillAgent = stillAgent && !boardAlwaysSettles && !s.boardOwed
	var before boardKey
	var inputs uint64
	if stillAgent {
		before, inputs = a.agentBoardKey(still), s.boardInputs()
	}
	if err := a.apply(cmd); err != nil {
		return nil, err
	}
	if a.same {
		return nil, nil
	}
	a.settleKept()
	a.settleGone()
	a.settleMoveStops()
	a.settleStayed()
	a.settleLoneTicks()
	a.settleShipAsks()
	a.settleNewBranches()
	a.boardStill = stillAgent && before.found && a.agentBoardKey(still) == before && s.boardInputs() == inputs
	a.settleOverview()
	settled := s.boardInputs()
	a.settleCreateFront()
	a.followSeen()
	a.settleEngines()
	a.settleReach()
	a.prunePings()
	a.settleShellGrants()
	a.settleHistory()
	a.settleRolling(cmd)
	a.settleReminders()
	a.noteUsageTab()
	a.settleSuggestions()
	if s.boardInputs() != settled {
		s.boardOwed = true
	}
	return a.events, nil
}

type applier struct {
	s          *State
	events     []Event
	now        time.Time
	navMoving  bool
	navLanding bool
	browseSel  bool
	grouped    *readsAnswered
	exit       *exited
	board      *boardIndex
	same       bool
	boardStill bool
}

func (a *applier) emit(e Event) { a.events = append(a.events, e) }

func (a *applier) apply(cmd Command) error {
	switch c := cmd.(type) {
	case NewSpace:
		return a.newSpace(c)
	case CreateSpace:
		return a.createSpace(c)
	case AddDropped:
		a.emit(AddDroppedAsked{c})
		return nil
	case CancelSpaceClone:
		a.emit(SpaceCloneCancelled(c))
		return nil
	case SetSpaceGit:
		return a.setSpaceGit(c)
	case RenameSpace:
		return a.renameSpace(c)
	case RenameWorktree:
		return a.renameWorktree(c)
	case CloseSpace:
		return a.closeSpace(c)
	case MoveSpace:
		return a.moveSpace(c)
	case MoveWorktree:
		return a.moveWorktree(c)
	case PlaceWorktrees:
		return a.placeWorktrees(c)
	case OrderWorktrees:
		return a.orderWorktrees(c)
	case ToggleSpaceCollapsed:
		sp := a.s.space(c.ID)
		if sp == nil {
			return NotFoundError{"space", c.ID}
		}
		sp.Collapsed = !sp.Collapsed
		a.emit(SettingsChanged{})
		return nil
	case SetSpacesCollapsed:
		for i := range a.s.Spaces {
			a.s.Spaces[i].Collapsed = c.Collapsed
		}
		a.emit(SettingsChanged{})
		return nil
	case SelectSpace:
		a.browseSel = c.Browse
		err := a.selectSpace(c)
		a.browseSel = false
		return err
	case NewWorktree:
		return a.newWorktree(c)
	case FirstSheetDone:
		return a.firstSheetDone(c)
	case KeepSpaceAgent:
		return a.keepSpaceAgent(c)
	case SetTurnWork:
		return a.setTurnWork(c)
	case TurnFilesLeft:
		return a.turnFilesLeft(c)
	case TurnCommitsLeft:
		return a.turnCommitsLeft(c)
	case CloseTurnBar:
		return a.closeTurnBar(c)
	case ForgetFirstTab:
		delete(a.s.FirstTabs, firstTabKey(c.SpaceID, c.Branch))
		return nil
	case SetTaskDraft:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if strings.TrimSpace(c.Text) != strings.TrimSpace(sp.TaskDraft) {
			sp.TaskDraftAt = a.now
		}
		sp.TaskDraft, sp.TaskDraftImages = c.Text, ImagesIn(c.Text, c.Images)
		return nil
	case SetTaskModel:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if err := CheckModel(c.Model); err != nil {
			return ValidationError{err.Error()}
		}
		models := maps.Clone(sp.TaskModels)
		if c.Model == "" {
			delete(models, c.Kind)
		} else {
			if models == nil {
				models = map[AgentKind]string{}
			}
			models[c.Kind] = c.Model
		}
		if len(models) == 0 {
			models = nil
		}
		sp.TaskModels = models
		return nil
	case OpenFirstTab:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.Removing {
			return ValidationError{"the worktree is being removed"}
		}
		if wt.Gone {
			return ValidationError{goneWhy}
		}
		a.openFirstTab(sp.ID, wt, cmp.Or(c.Branch, wt.Branch), c.Background)
		return nil

	case ImportWorktrees:
		return a.importWorktrees(c)
	case RefreshWorktrees:
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		a.emit(WorktreesRefreshRequested{SpaceID: c.SpaceID})
		return nil
	case SetWorktreeBranch:
		return a.setWorktreeBranch(c)
	case RenameUnnamed:
		_, wt := a.s.worktree(c.ID)
		if wt == nil || !wt.Unnamed {
			return nil
		}
		wt.Unnamed = false
		if b := strings.TrimSpace(c.Branch); b != "" {
			if !wt.NamedByHand {
				wt.Name = b
			}
			wt.Branch = b
		}
		a.emit(SettingsChanged{})
		return nil
	case OpenWorktree:
		sp, wt := a.s.worktree(c.ID)
		if wt == nil {
			return NotFoundError{"worktree", c.ID}
		}
		if wt.Removing {
			return ValidationError{"the worktree is being removed"}
		}
		a.selectPlace(sp.ID, wt.ID, wt.ActiveTabID, c.Browse)
		return nil
	case SaveSpaceWorktree:
		if strings.TrimSpace(c.Path) == "" {
			return ValidationError{"the space has no repository to write to"}
		}
		a.emit(SpaceWorktreeSaveRequested{Path: c.Path, WorktreePath: strings.TrimSpace(c.WorktreePath), Project: c.Project})
		return nil
	case RemoveSpaceSetting:
		sp, ok := a.s.Space(c.SpaceID)
		switch {
		case !ok:
			return ValidationError{"the space isn't there"}
		case sp.Path == "":
			return ValidationError{"the space has no folder to write to"}
		case strings.TrimSpace(c.Key) == "":
			return ValidationError{"which setting to remove"}
		}
		a.emit(SpaceSettingRemoveRequested{SpaceID: sp.ID, Path: sp.Path, Key: c.Key, Team: c.Team})
		return nil
	case WriteSpaceSetting:
		sp, ok := a.s.Space(c.SpaceID)
		switch {
		case !ok:
			return ValidationError{"the space isn't there"}
		case sp.Path == "":
			return ValidationError{"the space has no folder to write to"}
		case strings.TrimSpace(c.Key) == "", strings.TrimSpace(c.Text) == "":
			return ValidationError{"which setting to write, and its value"}
		}
		a.emit(SpaceSettingRemoveRequested{SpaceID: sp.ID, Path: sp.Path, Key: c.Key, Team: c.Team, Text: c.Text})
		return nil
	case SaveSpaceConfig:
		if strings.TrimSpace(c.Path) == "" {
			return ValidationError{"space config needs a repository path"}
		}
		if c.Effort != nil {
			if err := CheckEffort(*c.Effort); err != nil {
				return ValidationError{err.Error()}
			}
		}
		a.emit(SpaceConfigSaveRequested{Path: c.Path, Command: strings.TrimSpace(c.Command), Dir: strings.TrimSpace(c.Dir), Effort: c.Effort, Shared: c.Shared})
		return nil
	case ClearLegacyAgentCommand:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		sp.LegacyAgentCommand = ""
		a.emit(SettingsChanged{})
		return nil
	case OpenPerformance:
		sp, wt := a.s.worktree(a.s.ActiveWorktreeID)
		if wt == nil {
			return ValidationError{"no worktree is open"}
		}
		if t := perfTabOf(wt); t != nil {
			a.setSelection(sp.ID, wt.ID, t.ID)
			return nil
		}
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: PerfTabTitle}, PanePerf, "", "")
		return nil

	case OpenSandboxes:
		return a.openSandboxes(c)

	case NewTab:
		if c.Home == TerminalHome {
			return a.newTerminalTab(c)
		}
		if c.Home != "" {
			return NotFoundError{"home", c.Home}
		}
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.Removing {
			return ValidationError{"the worktree is being removed"}
		}
		if wt.Gone {
			return ValidationError{goneWhy}
		}
		kind := c.Kind
		if kind == "" {
			kind = PaneAgent
		}
		if kind != PaneAgent && kind != PaneShell && kind != PaneTask && kind != PaneDiff {
			return ValidationError{fmt.Sprintf("unknown pane kind %q", kind)}
		}
		if kind == PaneTask && strings.TrimSpace(c.Command) == "" {
			return ValidationError{"a task tab needs a command"}
		}
		if c.InSandbox {
			if kind != PaneShell {
				return ValidationError{"only a shell opens in the sandbox"}
			}
			if sp, _ := a.s.worktree(wt.ID); wt.RemEnv == "" && (sp == nil || !sp.Sandbox.On()) {
				return ValidationError{"this space runs without a sandbox"}
			}
		}
		if c.Sandbox != nil {
			if kind != PaneAgent {
				return ValidationError{"only an agent tab picks a sandbox"}
			}
			if !validSandboxType(*c.Sandbox) {
				return ValidationError{fmt.Sprintf("unknown sandbox type %q", *c.Sandbox)}
			}
			if h, ok := a.s.RemEnv(wt.RemEnv); ok && *c.Sandbox != SandboxDocker {
				return ValidationError{RemEnvSandboxWhy(h)}
			}
		}
		agentPick := strings.TrimSpace(c.Agent)
		if agentPick != "" {
			if kind != PaneAgent {
				return ValidationError{"only an agent tab picks an agent"}
			}
			if strings.ContainsAny(agentPick, " \t/") {
				return ValidationError{fmt.Sprintf("%q is not the word of an agent's program", agentPick)}
			}
		}
		prompt := strings.TrimSpace(c.Prompt)
		if prompt != "" && kind != PaneAgent {
			return ValidationError{"only an agent tab takes a prompt"}
		}
		if err := CheckEffort(c.Effort); err != nil {
			return ValidationError{err.Error()}
		}
		if c.Effort != "" && kind != PaneAgent {
			return ValidationError{"only an agent tab takes an effort"}
		}
		if err := CheckModel(c.Model); err != nil {
			return ValidationError{err.Error()}
		}
		if c.Model != "" && kind != PaneAgent {
			return ValidationError{"only an agent tab takes a model"}
		}
		if err := checkStartBudget(NewWorktree{Budget: c.Budget, Unlimited: c.Unlimited, Tab: kind}); err != nil {
			return err
		}
		if c.FromOutbox != "" {
			if kind != PaneAgent {
				return ValidationError{"only an agent tab takes another agent's outbox"}
			}
			if from := a.s.agent(c.FromOutbox); from == nil || from.WorktreeID != wt.ID {
				return NotFoundError{"agent", c.FromOutbox}
			}
		}
		before := len(a.s.Agents)
		a.openTab(a.s.homeOf(wt), c.Title, kind, c.Command, c.Background)
		if prompt != "" && len(a.s.Agents) > before {
			ag := &a.s.Agents[len(a.s.Agents)-1]
			ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: prompt, Images: ImagesIn(prompt, c.Images), Created: a.now})
			a.emit(OutboxChanged{ag.ID})
		}
		if c.FromOutbox != "" && len(a.s.Agents) > before {
			a.moveOutbox(c.FromOutbox, a.s.Agents[len(a.s.Agents)-1].ID)
		}
		if kind == PaneShell {
			a.setNewPaneCwd(a.s.homeOf(wt), c.Dir)
		}
		if c.InSandbox {
			tab := &wt.Tabs[len(wt.Tabs)-1]
			tab.only().InSandbox = true
		}
		if c.Sandbox != nil {
			pick := *c.Sandbox
			wt.Tabs[len(wt.Tabs)-1].only().SandboxPick = &pick
		}
		if agentPick != "" {
			tab := &wt.Tabs[len(wt.Tabs)-1]
			tab.only().AgentPick = agentPick
			if c.Title == "" {
				tab.Title = a.s.AgentWordKind(agentPick).Name()
			}
		}
		if c.Effort != "" {
			wt.Tabs[len(wt.Tabs)-1].only().Effort = c.Effort
		}
		if c.Model != "" {
			wt.Tabs[len(wt.Tabs)-1].only().Model = c.Model
		}
		if (c.Budget > 0 || c.Unlimited) && len(a.s.Agents) > before {
			a.startBudget(&a.s.Agents[len(a.s.Agents)-1], c.Budget, c.Unlimited)
		}
		return nil
	case CloseTab:
		if !c.KeepWorktree && a.closeEmptyStart(c.ID) {
			return nil
		}
		return a.closeTabs(c.ID, func(t Tab) bool { return t.ID == c.ID }, c.Now)
	case CloseOtherTabs:
		return a.closeTabs(c.ID, func(t Tab) bool { return t.ID != c.ID }, c.Now)
	case CloseAllTabs:
		if c.Home == TerminalHome {
			return a.closeTabsOf(a.s.terminalHome(), func(Tab) bool { return true }, c.Now)
		}
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		return a.closeTabsOf(a.s.homeOf(wt), func(Tab) bool { return true }, c.Now)
	case CloseTabsIn:
		return a.closeTabsIn(c)
	case ExpireParked:
		return a.expireParked(c)
	case SetCloseSettings:
		return a.setCloseSettings(c)
	case SetSendPauses:
		return a.setSendPauses(c)
	case UndoClose:
		return a.undoClose(c)
	case RenameTab:
		_, t := a.s.tabHome(c.ID)
		if t == nil {
			return NotFoundError{"tab", c.ID}
		}
		title := strings.TrimSpace(c.Title)
		if title == "" {
			return ValidationError{"tab title must not be empty"}
		}
		t.Title = title
		t.Renamed = true
		if len(t.Panes) == 1 && t.Panes[0].Kind == PaneAgent {
			t.Panes[0].Name, t.Panes[0].Renamed = title, true
		}
		a.emit(Renamed{c.ID})
		return nil
	case MoveTab:
		h, t := a.s.tabHome(c.ID)
		if t == nil {
			return NotFoundError{"tab", c.ID}
		}
		if moveTab(h.Strip.Tabs, c.ID, c.Delta) {
			a.emit(Reordered{c.ID})
		}
		return nil
	case ReopenTab:
		return a.reopenTab(c)
	case ShowTerminalTab:
		return a.showTerminalTab(c)
	case SelectTab:
		h, t := a.s.tabHome(c.ID)
		if t == nil {
			return NotFoundError{"tab", c.ID}
		}
		a.selectTabIn(h, t.ID)
		return nil
	case FocusAgent:
		ag := a.s.agent(c.ID)
		if ag == nil {
			return NotFoundError{"agent", c.ID}
		}
		a.selectPlace(ag.SpaceID, ag.WorktreeID, ag.TabID, c.Browse)
		if _, _, t := a.s.tab(ag.TabID); t != nil && len(t.Panes) > 1 && a.focusPane(t, ag.PaneID) {
			a.emit(LayoutChanged{t.ID})
			a.retitle(t)
		}
		return nil
	case KillAgent:
		ag := a.s.agent(c.ID)
		if ag == nil {
			return NotFoundError{"agent", c.ID}
		}
		if _, _, t := a.s.tabOfPane(ag.PaneID); t == nil {
			return a.closeTabs(ag.TabID, func(t Tab) bool { return t.ID == ag.TabID }, c.Now)
		}
		return a.closePane(ClosePane{PaneID: ag.PaneID, Now: c.Now})
	case KillAgents:
		return a.killAgents(c)
	case SplitPane:
		return a.splitPane(c)
	case FocusPane:
		return a.focusPaneCmd(c)
	case ResizeSplit:
		return a.resizeSplit(c)
	case ClosePane:
		return a.closePane(c)
	case ToggleZoom:
		return a.toggleZoom(c)
	case StartTaskAgain:
		return a.startTaskAgain(c)
	case RestartPane:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if why := a.s.MoveRefusesRestart(c.PaneID, a.now); why != "" {
			if _, kind := a.s.entryRefused(c.PaneID, a.now, ""); !c.Stopped || kind != refusesMayStillRun {
				return a.s.refusedWith(c.PaneID, a.now, "", why)
			}
		}
		if c.Stopped {
			if !p.StartErrorStopped && (p.StopLeft == nil || !p.StopLeft.Silent || p.StopLeft.TakenUp) {
				return nil
			}
			p.StartError, p.StartErrorStopped = "", false
			if left := p.StopLeft; left != nil && left.Silent {
				left.TakenUp = true
				a.stoppedRunsAgain(p)
				a.emit(PaneChanged{p.ID})
				a.startWakes(c.PaneID)
				a.emit(PaneRestartRequested{PaneID: c.PaneID, From: c.restartFrom()})
				return nil
			}
		}
		if p.EngineWait != "" && p.Kind == PaneAgent {
			if f, ok := a.s.Engine(p.EngineWait); ok && (f.Down() || f.Phase == EnginePhaseBack) {
				return nil
			}
		}
		if ag := a.s.agentByPane(c.PaneID); ag != nil {
			if ag.Exited {
				a.taskTyped(ag, "")
			}
			a.stopsForRestart(ag)
		}
		p.stopLeftGone()
		a.stoppedRunsAgain(p)
		a.startWakes(c.PaneID)
		p.Creation = nil
		if p.StartErrorWaits {
			p.StartError, p.StartErrorWaits = "", false
		}
		a.emit(PaneRestartRequested{PaneID: c.PaneID, Retry: c.Retry, Cause: c.Cause, From: c.restartFrom()})
		return nil
	case AttachAgent:
		return a.attachAgent(c)
	case DetachAgent:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.Kind == PaneAgent || p.AgentID == "" {
			return nil
		}
		_, wt, _, _ := a.s.Pane(c.PaneID)
		removed := a.removeAgents(func(ag Agent) bool { return ag.PaneID == c.PaneID })
		p.AgentID, p.SessionID = "", ""
		a.dropShow(c.PaneID)
		p.ShowRevoked = false
		a.emit(AgentDetached{PaneID: c.PaneID, AgentIDs: removed})
		a.carriedTurnEnded(wt.ID)
		return nil
	case PromotePane:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.Kind == PaneAgent {
			return nil
		}
		if p.AgentID == "" {
			return fmt.Errorf("pane %q has no agent to promote", c.PaneID)
		}
		if p.SessionID == "" {
			return fmt.Errorf("pane %q has no session to resume", c.PaneID)
		}
		p.Kind = PaneAgent
		if ag := a.s.agentByPane(c.PaneID); ag != nil && ag.Status != Interrupted {
			a.stopsForRestart(ag)
		}
		a.emit(PaneRestartRequested{PaneID: c.PaneID})
		return nil
	case SetPaneSession:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.SessionID != c.SessionID {
			if ag := a.s.agentByPane(c.PaneID); ag != nil {
				ag.Model, ag.ContextUsed, ag.Cost, ag.CostKnown, ag.APIDuration = "", -1, 0, false, 0
			}
			p.Saved = false
		}
		if c.Cleared {
			p.Saved, p.Fork = false, nil
			if ag := a.s.agentByPane(c.PaneID); ag != nil {
				if _, t := a.s.paneHome(c.PaneID); t != nil {
					p.Title = ag.Name
					a.retitle(t)
				}
			}
		}
		if c.Saved && !p.Saved {
			p.Saved, p.Fork = true, nil
		}
		p.SessionID = c.SessionID
		a.emit(PaneChanged{c.PaneID})
		return nil
	case SetPaneStart:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if c.Dir != "" {
			p.AgentDir = c.Dir
		}
		p.StartError, p.StartErrorFile, p.StartErrorConversation, p.StartErrorTools = c.Error, c.File, c.Conversation, c.Tools
		p.StartErrorWaits = c.Waits && c.Error != ""
		p.StartErrorRow, p.StartNetFault = "", nil
		if c.Error != "" {
			p.StartErrorRow, p.StartNetFault = c.Row, c.NetFault
		}
		if p.StartErrorWaits {
			if at, ok := a.s.idxPane(c.PaneID); ok {
				a.s.Spaces[at.sp].FileAside = ""
			}
		}
		p.StartErrorAttach = c.Attach && c.Error != ""
		p.StartErrorStopped = c.StoppedForMove && c.Error != ""
		p.StartErrorOutput = ""
		p.StartErrorBegan, p.StartErrorEnded = time.Time{}, time.Time{}
		p.StartCause, p.StartTries = "", 0
		if c.Error != "" {
			p.StartErrorOutput = c.Output
			p.StartCause, p.StartTries = c.Cause, c.Tries
			switch {
			case !c.Began.IsZero() && !p.StartErrorAttach:
				p.StartErrorBegan, p.StartErrorEnded = c.Began, a.now
			case p.Starting.Active() && !p.StartErrorAttach:
				p.StartErrorBegan, p.StartErrorEnded = p.Starting.Began, a.now
			}
		}
		if c.Conversation && c.Error != "" {
			a.restartFoundNoConversation(c.PaneID)
		}
		if ag := a.s.agentByPane(c.PaneID); ag != nil && p.DidntStart() {
			a.endResume(ag)
		}
		p.ManagedMCP = c.ManagedMCP
		p.NoEffort = c.NoEffort
		if p.AgentID != "" {
			if ag := a.s.agent(p.AgentID); ag != nil {
				a.agentStarts(ag, c)
			}
		}
		a.emit(PaneChanged{c.PaneID})
		return nil
	case SetPaneCwd:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.Cwd != c.Dir {
			p.Cwd = c.Dir
			a.emit(PaneChanged{c.PaneID})
		}
		return nil
	case AddNotice:
		if c.Notice.Suggestion != "" && !a.suggestionShows(c.Notice.Suggestion) {
			return nil
		}
		n := keepNoticeOutput(placeNotice(c.Notice))
		if i := slices.IndexFunc(a.s.Notices, func(old Notice) bool { return sameNotice(old, n) || replacesNotice(old, n) }); i >= 0 {
			n.ID = a.s.Notices[i].ID
			a.s.Notices[i] = n
			a.emit(NoticesChanged{})
			return nil
		}
		n.ID = a.s.newID("notice")
		if a.s.DemoPlaying && !n.Until.IsZero() {
			n.Held, n.Left = true, max(n.Until.Sub(a.now), 0)
		}
		a.s.Notices = append(a.s.Notices, n)
		a.emit(NoticesChanged{})
		return nil
	case HoverNotice:
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == c.ID })
		if i < 0 {
			return nil
		}
		n := &a.s.Notices[i]
		if n.Until.IsZero() || n.Held == c.Hover {
			return nil
		}
		n.Held = c.Hover
		if c.Hover {
			if !n.Away {
				n.Left = max(n.Until.Sub(c.At), 0)
			}
		} else if a.s.WindowAway {
			n.Held, n.Away = true, true
		} else {
			n.Until, n.Left = c.At.Add(max(n.Left, NoticeLinger)), 0
			a.moveCloseDeadline(*n)
		}
		a.emit(NoticesChanged{})
		return nil
	case DismissNotice:
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == c.ID })
		if i < 0 {
			return NotFoundError{"notice", c.ID}
		}
		if a.s.Notices[i].Kind == ScriptAskKind {
			a.s.Notices[i].Hidden = true
			a.emit(NoticesChanged{})
			return nil
		}
		if n := a.s.Notices[i]; n.Kind == ServerAskCutKind {
			if h := a.s.remEnv(n.RemEnvID); h != nil && h.ServerRemoval != nil && !h.ServerRemoval.Said {
				h.ServerRemoval.Said = true
				a.emit(SettingsChanged{})
			}
		}
		a.s.Notices = slices.Delete(a.s.Notices, i, i+1)
		a.emit(NoticesChanged{})
		return nil
	case OpenInSystemEditor:
		if strings.TrimSpace(c.Path) == "" {
			return ValidationError{"nothing to open"}
		}
		a.emit(OpenInSystemEditorRequested{Path: c.Path})
		return nil
	case OpenInBento:
		if strings.TrimSpace(c.Path) == "" {
			return ValidationError{"nothing to open"}
		}
		a.emit(OpenInBentoRequested{Path: c.Path, Line: c.Line})
		return nil
	case OpenLink:
		if strings.TrimSpace(c.Target) == "" {
			return ValidationError{"nothing to open"}
		}
		a.emit(OpenLinkRequested{PaneID: c.PaneID, Target: c.Target, Kind: c.Kind, System: c.System})
		return nil
	case RenamePane:
		return a.renamePane(c)
	case SetAgentsGrouped:
		a.s.Sidebar.AgentsGrouped = c.Grouped
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsFolded:
		a.s.Sidebar.AgentsFolded = foldedSpaces(c.Spaces)
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsSaid:
		a.s.Sidebar.AgentsHideSaid = c.Hide
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsHideIdle:
		a.s.Sidebar.AgentsHideIdle = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsHideWorking:
		a.s.Sidebar.AgentsHideWorking = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsHideAsleep:
		a.s.Sidebar.AgentsHideAsleep = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsHideIdleDay:
		a.s.Sidebar.AgentsHideIdleDay = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsSort:
		if c.Sort != SortBySpace && c.Sort != SortByRecent {
			return ValidationError{fmt.Sprintf("unknown agent sort %q", c.Sort)}
		}
		a.s.Sidebar.AgentsSort = c.Sort
		a.emit(SettingsChanged{})
		return nil
	case SetOpenToolWindows:
		a.s.OpenToolWindows = append([]string{}, c.Windows...)
		if a.s.agentsWindowOpen() {
			a.dropInterruptedNotice()
			a.dropHelperSilentNotice()
			a.enginesWindowShown(true)
			a.reachWindowShown(true)
		} else if hs := a.s.HelperSilent; hs != nil && !hs.Ending {
			a.helperSilentNotice()
		}
		if !a.s.agentsWindowOpen() {
			a.enginesWindowShown(false)
			a.reachWindowShown(false)
		}
		a.emit(SettingsChanged{})
		return nil
	case SetSidebarWidth:
		a.s.Sidebar.Width = ClampSidebarWidth(false, c.Width)
		a.emit(SettingsChanged{})
		return nil
	case SetSpacesHeight:
		a.s.Sidebar.SpacesHeight = max(c.Height, 0)
		a.emit(SettingsChanged{})
		return nil
	case SetServerDeclined:
		i := slices.Index(a.s.ServersDeclined, c.Group)
		switch {
		case c.Declined && i < 0:
			a.s.ServersDeclined = append(a.s.ServersDeclined, c.Group)
		case !c.Declined && i >= 0:
			a.s.ServersDeclined = slices.Delete(a.s.ServersDeclined, i, i+1)
		default:
			return nil
		}
		a.emit(SettingsChanged{})
		return nil
	case SetShipStepsWidth:
		if c.Width != 0 {
			c.Width = min(max(c.Width, MinShipStepsWidth), MaxShipStepsWidth)
		}
		a.s.ShipStepsWidth = c.Width
		a.emit(SettingsChanged{})
		return nil
	case SetAskWidth:
		if c.Width != 0 {
			c.Width = min(max(c.Width, MinAskWidth), MaxAskWidth)
		}
		if c.Diff {
			a.s.AskDiffWidth = c.Width
		} else {
			a.s.AskWidth = c.Width
		}
		a.emit(SettingsChanged{})
		return nil
	case SetRightSidebarWidth:
		a.s.RightSidebar.Width = ClampSidebarWidth(true, c.Width)
		a.emit(SettingsChanged{})
		return nil
	case SetRightTopHeight:
		a.s.RightSidebar.TopHeight = max(c.Height, 0)
		a.emit(SettingsChanged{})
		return nil
	case SetBottomRowHeight:
		if c.Share < 0 || c.Share > MaxBottomRowShare {
			return ValidationError{fmt.Sprintf("the bottom row's height is a share from 0 to %d, not %d", MaxBottomRowShare, c.Share)}
		}
		a.s.BottomRow.Height = c.Share
		a.emit(SettingsChanged{})
		return nil
	case SetBottomRowSplit:
		if c.Share < 0 || c.Share > MaxBottomRowShare {
			return ValidationError{fmt.Sprintf("the bottom row's split is a share from 0 to %d, not %d", MaxBottomRowShare, c.Share)}
		}
		a.s.BottomRow.Split = c.Share
		a.emit(SettingsChanged{})
		return nil
	case SetToolWindowLayout:
		return a.setToolWindowLayout(c)
	case SetFileTrees:
		return a.setFileTrees(c)
	case KeepSheetAtQuit:
		return a.keepSheetAtQuit(c)
	case SetKeymapPreset:
		a.s.Settings.KeymapPreset = c.Name
		a.s.Settings.Keybindings = nil
		a.emit(SettingsChanged{})
		return nil
	case SetKeybinding:
		if strings.TrimSpace(c.Action) == "" {
			return ValidationError{"keybinding needs an action"}
		}
		if a.s.Settings.Keybindings == nil {
			a.s.Settings.Keybindings = map[string]string{}
		}
		a.s.Settings.Keybindings[c.Action] = strings.TrimSpace(c.Chord)
		a.emit(SettingsChanged{})
		return nil
	case ResetKeybinding:
		if _, ok := a.s.Settings.Keybindings[c.Action]; !ok {
			return nil
		}
		delete(a.s.Settings.Keybindings, c.Action)
		if len(a.s.Settings.Keybindings) == 0 {
			a.s.Settings.Keybindings = nil
		}
		a.emit(SettingsChanged{})
		return nil
	case SetInterfaceZoom:
		z := c.Percent
		if z != 0 {
			z = min(max(z, MinInterfaceZoom), MaxInterfaceZoom)
		}
		if z == 100 {
			z = 0
		}
		a.s.Settings.InterfaceZoom = z
		a.emit(SettingsChanged{})
		return nil
	case SetTerminalFontSize:
		size := c.Size
		if size != 0 {
			size = min(max(size, MinTerminalFontSize), MaxTerminalFontSize)
		}
		a.s.Settings.TerminalFontSize = size
		a.emit(SettingsChanged{})
		return nil
	case SetDiffFontSize:
		size := c.Size
		if size != 0 {
			size = min(max(size, MinTerminalFontSize), MaxTerminalFontSize)
		}
		a.s.Settings.DiffFontSize = size
		a.emit(SettingsChanged{})
		return nil
	case SetDiffWrap:
		a.s.Settings.DiffWrap = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetDiffUnified:
		a.s.Settings.DiffUnified = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetDiffRendered:
		a.s.Settings.DiffRendered = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetTerminalFont:
		a.s.Settings.TerminalFont = strings.TrimSpace(c.Family)
		a.emit(SettingsChanged{})
		return nil
	case SetTerminalWeight:
		a.s.Settings.TerminalWeight = strings.TrimSpace(c.Weight)
		a.emit(SettingsChanged{})
		return nil
	case SetTerminalThickness:
		a.s.Settings.TerminalThickness = min(max(c.Thickness, MinTerminalThickness), MaxTerminalThickness)
		a.emit(SettingsChanged{})
		return nil
	case RememberFind:
		q := c.Query
		if strings.TrimSpace(q) == "" {
			return nil
		}
		h := []string{q}
		for _, old := range a.s.Settings.FindHistory {
			if old != q && len(h) < FindHistoryLimit {
				h = append(h, old)
			}
		}
		a.s.Settings.FindHistory = h
		a.emit(SettingsChanged{})
		return nil
	case SetFindOptions:
		st := &a.s.Settings
		st.FindCase, st.FindWords, st.FindRegex = c.Case, c.Words, c.Regex
		a.emit(SettingsChanged{})
		return nil
	case SetLiveChanges:
		switch c.Mode {
		case "", LiveAnimated, LiveStatic, LiveOff:
		default:
			return ValidationError{"unknown live changes mode " + c.Mode}
		}
		a.s.Settings.LiveChanges = c.Mode
		a.emit(SettingsChanged{})
		return nil
	case SetAppearance:
		switch c.Mode {
		case "", AppearanceAuto, AppearanceLight, AppearanceDark:
		default:
			return ValidationError{"unknown appearance " + c.Mode}
		}
		a.s.Settings.Appearance = c.Mode
		a.emit(SettingsChanged{})
		return nil
	case SetUIFont:
		a.s.Settings.UIFont = strings.TrimSpace(c.Family)
		a.emit(SettingsChanged{})
		return nil
	case SetBlockAgentEscape:
		a.s.Settings.BlockAgentEscape = c.Enabled
		a.emit(SettingsChanged{})
		return nil
	case SetCopyOnSelect:
		if a.s.Settings.NoCopyOnSelect != c.Off {
			a.s.Settings.NoCopyOnSelect = c.Off
			a.emit(SettingsChanged{})
		}
		return nil
	case SetTerminalColours:
		switch c.Mode {
		case "", TerminalColoursMatch, TerminalColoursDark:
		default:
			return ValidationError{"unknown terminal colours " + c.Mode}
		}
		a.s.Settings.TerminalColours = c.Mode
		a.emit(SettingsChanged{})
		return nil
	case HideClaudeThemeHint:
		a.s.Settings.ClaudeThemeHintOff = true
		a.emit(SettingsChanged{})
		return nil
	case PasteTipSeen:
		a.s.Settings.PasteTipSeen = true
		a.emit(SettingsChanged{})
		return nil
	case UpdateHeldSaid:
		if a.s.Settings.UpdateHeldSaid == c.Version {
			return nil
		}
		a.s.Settings.UpdateHeldSaid = c.Version
		a.emit(SettingsChanged{})
		return nil
	case KeysIntroSeen:
		if a.s.Settings.KeysIntroSeen {
			return nil
		}
		a.s.Settings.KeysIntroSeen = true
		a.emit(SettingsChanged{})
		return nil
	case RunKeyAction:
		return nil
	case SetKeyTips:
		return a.setKeyTips(c)
	case SetKeysAs:
		return a.setKeysAs(c)
	case SetHeldKeys:
		a.s.Settings.HeldKeysOff = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetAnalytics:
		a.s.Settings.AnalyticsOff = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetAskNotToTrack:
		a.s.Settings.AskNotToTrack = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetOpencodeSignInBoxed:
		a.s.Settings.OpencodeSignInBoxed = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetNotifications:
		st := &a.s.Settings
		st.SoundOff, st.ToastOff = !c.Sound, !c.Toast
		st.SoundDone, st.SoundInput, st.SoundMessage = strings.TrimSpace(c.DonePath), strings.TrimSpace(c.InputPath), strings.TrimSpace(c.MessagePath)
		a.emit(SettingsChanged{})
		return nil
	case SetUsagePrefs:
		return a.setUsagePrefs(c)
	case RefreshUsage:
		a.emit(UsageRefreshRequested{})
		a.lookAtLimits()
		return nil
	case LookAtLimits:
		a.lookAtLimits()
		return nil
	case PlanLimitsAnswered:
		return a.planLimitsAnswered(c)
	case ResetKeybindings:
		if a.s.Settings.Keybindings == nil {
			return nil
		}
		a.s.Settings.Keybindings = nil
		a.emit(SettingsChanged{})
		return nil
	case SetWindowFocused:
		switch {
		case c.Focused && a.s.WindowAway && a.now.Sub(a.s.AwaySince) >= MissedWait:
			a.emit(WindowBack{Away: a.s.AwaySince, At: a.now})
		case !c.Focused && !a.s.WindowAway:
			a.s.AwaySince = a.now
		}
		a.s.WindowAway = !c.Focused
		a.holdNoticesAway(!c.Focused)
		return nil
	case CheckSeen:
		return nil
	case AgentSetStatus:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.CutReply && ag.Status == Interrupted && (c.Status == Done || c.Status == Idle) {
			return nil
		}
		if c.Status == Done || c.Status == Idle {
			ag.TurnEndFailed, ag.TurnEndRefused = c.Failed, c.Refused != nil
		} else if c.Status == Working || c.Status == Blocked {
			ag.TurnEndFailed, ag.TurnEndRefused = false, false
		}
		switch {
		case c.Refused != nil:
			ag.CutReply = false
			a.turnRefused(ag, *c.Refused)
		case c.Status == Done:
			ag.turnTook()
			a.refusedEnds(ag)
		case c.Status == Idle:
			ag.turnTook()
			if ag.InTurn() && !ag.Exited {
				a.refusedEnds(ag)
			}
		}
		if ag.CutReply && ag.Status != Interrupted && (c.Status == Done || c.Status == Idle) {
			if c.Failed {
				a.cutTurnEnded(ag)
				return nil
			}
			ag.CutReply = false
		}
		if p := a.s.pane(ag.PaneID); p != nil && p.StopLeft != nil && p.StopLeft.TakenUp {
			p.StopLeft = nil
			a.emit(PaneChanged{p.ID})
		}
		held := a.moveEscWord(ag)
		a.setStatus(ag, c.Status)
		if held {
			a.moveEscWordHeard(ag)
		}
		return nil
	case MarkUnread:
		return a.markUnread(c)
	case AgentSetWaiting:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.setWaiting(ag, c.Waiting)
		return nil
	case AgentSetShells:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.Shells > 0 && c.Shells == 0 && ag.Status != Working {
			ag.Running = nil
		}
		if ag.Shells != c.Shells || !slices.Equal(ag.ShellCommands, c.Commands) {
			ag.Shells, ag.ShellCommands = c.Shells, slices.Clone(c.Commands)
			a.emit(PaneChanged{ag.PaneID})
		}
		return nil
	case AgentSetSubagents:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.Subagents != c.Subagents || !slices.Equal(ag.SubagentList, c.List) {
			ag.Subagents, ag.SubagentList = c.Subagents, slices.Clone(c.List)
			a.emit(PaneChanged{ag.PaneID})
			a.moveMayGoOnAsk(ag)
		}
		return nil
	case AgentSetCalls:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if !slices.Equal(ag.Calls, c.Calls) {
			ag.Calls = slices.Clone(c.Calls)
			a.emit(PaneChanged{ag.PaneID})
			a.moveMayGoOnAsk(ag)
		}
		return nil
	case AgentHeard:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if c.At.After(ag.HeardAt) {
			ag.HeardAt = c.At
			if c.At.After(ag.StillSince) {
				ag.StillSince = time.Time{}
			}
			a.emit(PaneChanged{ag.PaneID})
		}
		return nil
	case AgentResumedInBento:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			return NotFoundError{"agent of pane", c.PaneID}
		}
		ag.ResumedInBento, ag.InBentoNew, ag.WaitedSeen = c.Why, c.New, false
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentWaitedForBento:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			return NotFoundError{"agent of pane", c.PaneID}
		}
		ag.WaitedForBento, ag.WaitedSeen = c.Waited, false
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentSetReply:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		ag.LastReply = c.Reply
		if strings.TrimSpace(c.Text) != "" {
			text, whole := keptReply(c.Text)
			said := &AgentReply{Text: text, Whole: whole, At: a.now}
			if p := ag.Prompted; p != nil {
				said.Prompt, said.PromptAt = p.Text, p.At
			}
			ag.Said, ag.Prompted = said, nil
			a.emit(PaneChanged{ag.PaneID})
		}
		if ag.LeftLine != c.LeftLine || ag.Verdict != c.Verdict {
			ag.LeftLine, ag.Verdict = c.LeftLine, c.Verdict
			a.emit(PaneChanged{ag.PaneID})
		}
		return nil
	case ReplyOpened:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.readReply(ag)
		return nil
	case AgentInterrupted:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if a.moveEscHeard(ag, c.Heard) {
			return nil
		}
		if p := a.s.pane(ag.PaneID); p != nil && p.StopLeft != nil && !c.Heard {
			return nil
		}
		ag.turnTook()
		if ag.Status == Working || ag.Status == Blocked {
			ag.OutboxHeld = true
			ag.TurnStopped = true
			a.refusedEnds(ag)
			a.moveCutsTurn(ag)
			a.setStatus(ag, Idle)
			ag.ResultAt = a.now
		}
		return nil
	case AgentPrompted:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.s.Settings.StarAsk.Used(a.now)
		ag.TurnStopped = false
		ag.HeardPrompt, ag.HeardPromptAt = strings.TrimSpace(c.Prompt), a.now
		a.deliversNow(ag, func(it OutboxItem) bool { return a.took(it, PlainPrompt(c.Prompt)) })
		others := takeOthersPrompt(ag, c.Prompt)
		typed := a.keepTurnWords(ag, c.Prompt, others, c.NewTurn)
		upTo := a.now
		if !typed.IsZero() {
			upTo = typed
		}
		a.missedTask(ag, upTo)
		if !others {
			ag.TurnAt, ag.TurnPrompted = a.now, true
			if err := a.usedAgent(ag.Name); err != nil {
				return err
			}
		} else if ag.TurnAt.IsZero() {
			ag.TurnAt = a.now
		}
		a.conversationSaved(ag)
		if c.NewTurn {
			ag.Prompted = &TurnPrompt{Text: cutPrompt(c.Prompt), At: a.now}
			a.warnAfterSend(ag)
		}
		ag.Unsent = false
		ag.API = APITrouble{}
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentPromptedLate:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		at := c.At
		if at.IsZero() {
			at = a.now
		}
		if heardPrompt(ag, c.Prompt, at) || takeOthersPrompt(ag, c.Prompt) || !at.After(ag.TurnAt) {
			return nil
		}
		ag.TurnAt, ag.TurnPrompted = at, true
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentAnswered:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		at := c.At
		if at.IsZero() {
			at = a.now
		}
		if !at.After(ag.TurnAt) {
			return nil
		}
		ag.TurnAt, ag.TurnPrompted, ag.TurnStopped = at, true, false
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentSetTitle:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		title := strings.TrimSpace(c.Title)
		_, _, t := a.s.tab(ag.TabID)
		if a.s.Settings.FixedAgentTitles || title == "" || t == nil {
			return nil
		}
		if p := t.pane(ag.PaneID); p != nil {
			p.Title = title
		}
		a.retitle(t)
		return nil
	case ShellSetTitle:
		_, t := a.s.paneHome(c.PaneID)
		title := strings.TrimSpace(c.Title)
		if t == nil || title == "" {
			return nil
		}
		p := t.pane(c.PaneID)
		if p.Kind != PaneShell || p.AgentID != "" {
			return nil
		}
		p.Title = title
		a.retitle(t)
		return nil
	case SetTabTitles:
		st := &a.s.Settings
		if st.FixedShellTitles == c.FixedShell && st.FixedAgentTitles == c.FixedAgent {
			return nil
		}
		st.FixedShellTitles, st.FixedAgentTitles = c.FixedShell, c.FixedAgent
		a.emit(SettingsChanged{})
		if c.FixedAgent {
			for i := range a.s.Agents {
				a.fixAgentTitle(&a.s.Agents[i])
			}
		}
		return nil
	case SetAgentName:
		return a.setAgentName(c)
	case SetNewSpaceAgent, UsedAgent, SetAgentsFound, SetRanFolders, RecordNewSpaceAgentMigrated:
		return a.applyNewSpaceAgent(cmd)
	case SetAddingFolder:
		a.setAddingFolder(c)
		return nil
	case InstallAgent, AgentInstallPrinted, AgentInstallEnded:
		return a.applyAgentInstall(cmd)
	case SetAgentsOffered:
		return a.setAgentsOffered(c)
	case AgentSetInfo:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		known := c.CostKnown || c.Cost > 0 || ag.CostKnown
		if ag.Model == c.Model && ag.Effort == c.Effort && ag.ContextUsed == c.ContextUsed && ag.Cost == c.Cost && ag.APIDuration == c.APIDuration && ag.CostKnown == known {
			return nil
		}
		a.addSpent(ag, c.Cost)
		a.followEffort(ag, c.Effort)
		modelChanged := ag.Model != c.Model
		ag.Model, ag.Effort, ag.ContextUsed, ag.Cost, ag.APIDuration = c.Model, c.Effort, c.ContextUsed, c.Cost, c.APIDuration
		ag.CostKnown = known
		a.emit(PaneChanged{ag.PaneID})
		if modelChanged {
			a.judgeUsage(time.Time{})
		}
		return nil
	}
	if err := a.applyChanges(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyFileState(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRun(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySpaceLook(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySignIn(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyDeleteFiles(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyDeleteScratch(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPasted(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyCut(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPR(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyEditor(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRemove(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyCreate(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyCreateFront(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyCloseSpace(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPush(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMergeRemoval(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAddRemote(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMove(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyReviewRules(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySeen(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyGitLabHosts(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyViewed(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRegen(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyFolderRead(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyConcierge(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyVersions(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyStartedReach(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyStartedIn(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRolling(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyReminders(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRemEnvGroups(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyUpdateEffect(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTypedAgents(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyDemo(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMCP(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyIntake(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyStartWork(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyShip(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyShipChanged(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyCards(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTeamSide(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRowProgress(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyReview(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRewake(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyNotes(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPerf(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPushed(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyCompose(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPRSuggest(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPRDraft(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyFreshness(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAccounts(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAccountUsage(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRefused(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPlanSignIns(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySignInChanges(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySignIns(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAPITrouble(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAPIDay(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyUsageTokens(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyUsageOutside(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyUsageRecord(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyUsageBudgets(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyUsageTab(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyWhatsNewTab(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyGitHubTab(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyCommitTab(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyBranchHistory(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyOverview(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyDefaultPlace(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySandboxTry(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPortForward(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAgentTools(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTurn(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyDeck(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyBoard(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyBeta(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyFeedback(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySidebar(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyFeedbackPost(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRemEnvs(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyHelperSilent(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyDaemon(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyLauncher(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRemEnvMain(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyEngine(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyVMRestart(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyEngineSilent(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyReach(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyNav(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPing(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyNews(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySandbox(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyStartStop(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyBlocks(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAgentStart(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyStartOut(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyStartBack(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRestart(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAgentRestart(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAgentSleep(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyComputerAwake(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyWakeDraft(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySetAside(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyQuitHold(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyFirstPrompt(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyContinue(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMovePhase(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyWorktreeMove(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMoveBegun(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRerun(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMoveRestart(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMoveForwards(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPastBento(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMayBeDone(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRemEnvConversation(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyShellEnd(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPassword(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySecureInput(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyShellGrant(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTypedCommit(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTypedAction(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTyped(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTypedSetting(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyHeldCommand(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyScripts(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyTeam(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRepoTrust(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySettingsHistory(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAgentSettings(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyAtOnce(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyProposal(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyPRWait(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyStarAsk(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySuggestion(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMark(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applySendPick(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyRemovedList(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	return fmt.Errorf("%w: %T", ErrUnknownCommand, cmd)
}

func (a *applier) newSpace(c NewSpace) error {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return ValidationError{"space name must not be empty"}
	}
	if _, exists := a.s.SpaceByName(name); exists {
		return ValidationError{fmt.Sprintf("space %q already exists", name)}
	}
	branch := strings.TrimSpace(c.Branch)
	if branch == "" && !c.NoGit {
		branch = "main"
	}
	if err := checkSandbox(c.Sandbox); err != nil {
		return err
	}
	sp := Space{ID: a.s.newID("sp"), Name: name, Path: c.Path, Sandbox: c.Sandbox, NoGit: c.NoGit, FirstSheet: c.FirstSheet, Starters: c.FirstSheet != ""}
	a.s.Spaces = append(a.s.Spaces, sp)
	a.adoptKeptRecords(sp)
	for _, g := range c.Grants {
		if !a.s.Sandboxing.Granted(g.Kind, sp.ID, sp.Repo(), g.Value) {
			a.s.Sandboxing.Grants = append(a.s.Sandboxing.Grants, Grant{Kind: g.Kind, SpaceID: sp.ID, Hash: GrantHash(g.Kind, g.Value), At: g.At})
		}
	}
	a.emit(SpaceCreated{ID: sp.ID, SandboxForProject: c.SandboxForProject})
	a.made(spaceChange(sp, SpaceKeyFolder, "", sp.Path))
	spp := a.s.space(sp.ID)
	wt := a.addWorktree(spp, branch, c.Path)
	if c.NoGit {
		wt.Name = folderName(c.Path)
	}
	switch {
	case c.FirstSheet != "":
		a.selectPlace(spp.ID, wt.ID, "", false)
	case !c.NoTab:
		a.openTab(a.s.homeOf(wt), "", PaneAgent, "", false)
	}
	return nil
}

func (a *applier) renameSpace(c RenameSpace) error {
	sp := a.s.space(c.ID)
	if sp == nil {
		return NotFoundError{"space", c.ID}
	}
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return ValidationError{"space name must not be empty"}
	}
	if other, exists := a.s.SpaceByName(name); exists && other.ID != c.ID {
		return ValidationError{fmt.Sprintf("space %q already exists", name)}
	}
	if was := sp.Name; was != name {
		sp.Name = name
		a.made(spaceChange(*sp, SpaceKeyName, was, name))
	}
	a.emit(Renamed{c.ID})
	return nil
}

func (a *applier) closeSpace(c CloseSpace) error {
	idx := -1
	for i := range a.s.Spaces {
		if a.s.Spaces[i].ID == c.ID {
			idx = i
		}
	}
	if idx < 0 {
		return NotFoundError{"space", c.ID}
	}
	for i := range a.s.Spaces[idx].Worktrees {
		wt := &a.s.Spaces[idx].Worktrees[i]
		if wt.Changes.Committing() {
			return ValidationError{fmt.Sprintf("a commit is running in %s; close the space when it has ended", wt.DisplayName())}
		}
		if wt.Removing {
			return ValidationError{fmt.Sprintf("the worktree %s is being removed; close the space when that has ended", wt.DisplayName())}
		}
	}
	a.dropSandboxTry(c.ID)
	a.closedSpaceRows(a.s.Spaces[idx])
	a.forgetInBalloons(a.s.parkedIn(func(r RecentTab) bool { return r.SpaceID == c.ID }))
	for i := range a.s.Recent {
		if r := &a.s.Recent[i]; r.SpaceID == c.ID {
			r.ParkedUntil, r.Agents = time.Time{}, nil
		}
	}
	a.made(spaceChange(a.s.Spaces[idx], SpaceKeyFolder, a.s.Spaces[idx].Path, ""))
	interrupt := a.keepClosedSpace(a.s.Spaces[idx], idx)
	a.keepKeptRecords(a.s.Spaces[idx])
	agents := a.removeAgents(func(ag Agent) bool { return ag.SpaceID == c.ID })
	repo := a.s.Spaces[idx].Repo()
	a.s.Spaces = slices.Delete(a.s.Spaces, idx, idx+1)
	a.forgetTrust(repo)
	a.forgetRecent(func(r RecentTab) bool { return r.SpaceID == c.ID })
	a.forgetNav(func(p NavPlace) bool { return p.SpaceID == c.ID })
	a.s.Removed = slices.DeleteFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.SpaceID == c.ID && !keptWithItsFolder(r) })
	a.emit(SpaceClosed{ID: c.ID, AgentIDs: agents, Kept: true, InterruptPanes: interrupt})
	if a.s.ActiveSpaceID == c.ID {
		a.selectNeighbourSpace(idx)
	}
	return nil
}

func (a *applier) selectNeighbourSpace(closedIdx int) {
	if len(a.s.Spaces) == 0 {
		a.setSelection("", "", "")
		return
	}
	i := min(closedIdx, len(a.s.Spaces)-1)
	sp := &a.s.Spaces[i]
	a.selectFirstWorktree(sp)
	a.s.Nav.Quiet++
}

func (a *applier) moveSpace(c MoveSpace) error {
	if a.s.space(c.ID) == nil {
		return NotFoundError{"space", c.ID}
	}
	if moveByID(a.s.Spaces, func(sp Space) ID { return sp.ID }, c.ID, c.Delta) {
		a.emit(Reordered{c.ID})
	}
	return nil
}

func (a *applier) selectSpace(c SelectSpace) error {
	sp := a.s.space(c.ID)
	if sp == nil {
		return NotFoundError{"space", c.ID}
	}
	if a.s.ActiveSpaceID == sp.ID {
		if _, wt := a.s.worktree(a.s.ActiveWorktreeID); wt != nil {
			a.setSelection(sp.ID, wt.ID, wt.ActiveTabID)
			return nil
		}
	}
	a.selectFirstWorktree(sp)
	return nil
}

func (a *applier) selectFirstWorktree(sp *Space) {
	if len(sp.Worktrees) == 0 {
		a.setSelection(sp.ID, "", "")
		return
	}
	wt := &sp.Worktrees[0]
	a.setSelection(sp.ID, wt.ID, wt.ActiveTabID)
}

func (a *applier) newWorktree(c NewWorktree) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	branch := strings.TrimSpace(c.Branch)
	if branch == "" {
		return ValidationError{"branch name must not be empty"}
	}
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if wt.Branch == branch && (!c.Moves || wt.RemEnv == c.RemEnv) && !startLeaves(*wt, c.RemEnv) {
			return ValidationError{fmt.Sprintf("worktree for %q already exists", branch)}
		}
	}
	if _, running := a.s.RunningCreate(sp.ID, branch); running {
		return ValidationError{fmt.Sprintf("a worktree for %q is being created", branch)}
	}
	if len(sp.Worktrees) == 0 {
		return ValidationError{"space has no main worktree"}
	}
	switch c.Tab {
	case "", PaneAgent:
	case PaneShell:
		if strings.TrimSpace(c.Prompt) != "" {
			return ValidationError{"only an agent tab takes a prompt"}
		}
	default:
		return ValidationError{fmt.Sprintf("a worktree does not open with a %s tab", c.Tab)}
	}
	if err := CheckEffort(c.Effort); err != nil {
		return ValidationError{err.Error()}
	}
	if c.Effort != "" && c.Tab == PaneShell {
		return ValidationError{"only an agent tab takes an effort"}
	}
	if err := checkStartBudget(c); err != nil {
		return err
	}
	if c.Account != "" {
		if c.Tab == PaneShell {
			return ValidationError{"only an agent tab takes an account"}
		}
		if _, ok := a.s.Account(c.Account); !ok {
			return ValidationError{fmt.Sprintf("no account %q", c.Account)}
		}
	}
	if err := a.checkStartPicks(sp, c); err != nil {
		return err
	}
	if c.InFolder && (!sp.NoGit || !a.s.PlaceIn(c.RemEnv).FoldersOnThisMac()) {
		return ValidationError{"only a task of a folder without git works in the folder itself, on this Mac"}
	}
	if err := a.checkOnRemEnv(c); err != nil {
		return err
	}
	for _, from := range []ID{c.Parent, c.StartFrom} {
		if from == "" {
			continue
		}
		if psp, _ := a.s.worktree(from); psp == nil || psp.ID != sp.ID {
			return ValidationError{"the worktree it is made from is not in this space"}
		}
	}
	if c.FromDefault && (strings.TrimSpace(c.Base) != "" || c.PullRequest > 0 || c.Existing) {
		return ValidationError{"a worktree from the default branch has no other base"}
	}
	if c.StartFrom != "" && (c.FromDefault || strings.TrimSpace(c.Base) != "" || c.PullRequest > 0 || c.Existing) {
		return ValidationError{"a worktree from another worktree's commit has no other base"}
	}
	remote := ""
	if c.PullRequest < 0 {
		return ValidationError{"a pull request's number is positive"}
	}
	if c.PullRequest > 0 {
		if strings.TrimSpace(c.Base) != "" {
			return ValidationError{"a worktree from a pull request starts at its head, not at a base"}
		}
		remote = cmp.Or(strings.TrimSpace(c.Remote), "origin")
		c.Remote = remote
	}
	base := strings.TrimSpace(c.Base)
	if c.Existing {
		base = ""
	}
	if a.s.FirstTabs == nil {
		a.s.FirstTabs = map[string]NewWorktree{}
	}
	first := c
	first.Base = base
	if first.Base == "" && c.PullRequest == 0 && !c.Existing {
		first.Base = sp.Worktrees[0].Branch
	}
	a.s.FirstTabs[firstTabKey(sp.ID, branch)] = first
	if c.Tab != PaneShell && !c.NoTab {
		sp.FirstSheet = ""
		a.firstTaskStarted(c)
	}
	var moveOf ID
	if c.For != "" && c.NoTab && a.moveMaking(c.For, branch) {
		moveOf = c.For
	}
	a.emit(WorktreeRequested{MoveOf: moveOf, SpaceID: sp.ID, MainID: sp.Worktrees[0].ID, Branch: branch, Base: base, PullRequest: c.PullRequest, Remote: remote, Repo: strings.TrimSpace(c.Repo),
		Head: strings.TrimSpace(c.Head), HeadRepo: strings.TrimSpace(c.HeadRepo), Existing: c.Existing, Tab: c.Tab, Prompt: strings.TrimSpace(c.Prompt), Images: ImagesIn(c.Prompt, c.Images),
		Effort: c.Effort, Agent: strings.TrimSpace(c.Agent), Model: c.Model, Parent: c.Parent, FromDefault: c.FromDefault, StartFrom: c.StartFrom, Background: c.Background, NoTab: c.NoTab, Moves: c.Moves, RemEnv: c.RemEnv, Sandbox: c.Sandbox, Account: c.Account, InFolder: c.InFolder, Sheet: c.Sheet})
	return nil
}

func (a *applier) checkOnRemEnv(c NewWorktree) error {
	if c.RemEnv == "" {
		return nil
	}
	h := a.s.remEnv(c.RemEnv)
	if h == nil {
		return NotFoundError{"remote environment", c.RemEnv}
	}
	switch {
	case h.Setup.State != SetupDone || h.Revision == 0:
		return ValidationError{h.Name + " isn't set up yet: its tab has Set Up"}
	case c.Tab != PaneShell && !c.NoTab && h.Revision < RemEnvAgentsSince:
		return ValidationError{h.NeedsNewerServer("an agent")}
	}
	from := ""
	switch {
	case c.PullRequest > 0:
		from = "a pull request"
	case c.Existing:
		from = "a branch that exists"
	case c.Parent != "" && !c.FromDefault, c.StartFrom != "":
		from = "another worktree"
	}
	if why := h.StartWhy(from); from != "" && why != "" {
		return ValidationError{why}
	}
	return nil
}

func checkStartBudget(c NewWorktree) error {
	if c.Budget == 0 && !c.Unlimited {
		return nil
	}
	switch {
	case c.Budget < 0 || c.Budget > 100:
		return ValidationError{"A budget is between 1 and 100% of a week."}
	case c.Budget > 0 && c.Unlimited:
		return ValidationError{"a budget is a percent of each week or unlimited, not both"}
	case c.Tab == PaneShell || c.NoTab:
		return ValidationError{"only an agent tab takes a budget"}
	}
	return nil
}

func (a *applier) checkStartPicks(sp *Space, c NewWorktree) error {
	if err := CheckModel(c.Model); err != nil {
		return ValidationError{err.Error()}
	}
	agent := strings.TrimSpace(c.Agent)
	if (agent != "" || c.Model != "") && (c.Tab == PaneShell || c.NoTab) {
		return ValidationError{"only an agent tab takes an agent or a model"}
	}
	if agent == "" {
		return nil
	}
	if strings.ContainsAny(agent, " \t/") {
		return ValidationError{fmt.Sprintf("%q is not the word of an agent's program", agent)}
	}
	if sp.Sandbox.On() && !AgentRunsIn(agent, sp.Sandbox.Type) {
		return ValidationError{a.s.AgentRefusedInSandbox(a.s.AgentNameOf(agent), agent, sp.Sandbox.Type)}
	}
	return nil
}

func (a *applier) importWorktrees(c ImportWorktrees) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if len(c.Found) == 0 && len(c.Listed) == 0 {
		return nil
	}
	unmatched := map[string]bool{}
	for _, f := range c.Found {
		unmatched[f.Path] = true
	}
	match := func(wt Worktree) (WorktreeInfo, bool) {
		for _, f := range c.Found {
			if unmatched[f.Path] && f.RemEnv == wt.RemEnv && f.Path == wt.Path {
				return f, true
			}
		}
		for _, f := range c.Found {
			if unmatched[f.Path] && f.RemEnv == wt.RemEnv && f.Branch == wt.Branch {
				return f, true
			}
		}
		return WorktreeInfo{}, false
	}
	listed := func(remEnv ID) bool {
		return slices.Contains(c.Listed, remEnv) || slices.ContainsFunc(c.Found, func(f WorktreeInfo) bool { return f.RemEnv == remEnv })
	}
	kept := sp.Worktrees[:0:0]
	for _, wt := range sp.Worktrees {
		if !listed(wt.RemEnv) {
			kept = append(kept, wt)
			continue
		}
		if f, ok := match(wt); ok {
			if wt.Name == "" {
				wt.Name = wt.Branch
			}
			wt.Path, wt.Branch = f.Path, f.Branch
			wt.Gone, wt.PartlyRemoved = false, ""
			unmatched[f.Path] = false
			kept = append(kept, wt)
			continue
		}
		if wt.PartlyRemoved != "" {
			kept = append(kept, wt)
			continue
		}
		if c.By != ImportAtStart && (wt.Removing || len(wt.Tabs) > 0) {
			wt.Gone = wt.Gone || !wt.Removing
			kept = append(kept, wt)
			continue
		}
		agents := a.removeAgents(func(ag Agent) bool { return ag.WorktreeID == wt.ID })
		a.forgetShips(wt.ID)
		a.emit(WorktreeRemoved{ID: wt.ID, SpaceID: sp.ID, Branch: wt.Branch, Path: wt.Path, AgentIDs: agents})
		if a.s.ActiveWorktreeID == wt.ID {
			a.s.ActiveWorktreeID = ""
		}
	}
	sp.Worktrees = kept
	var selected ID
	madeForConversation := false
	for _, f := range c.Found {
		if !unmatched[f.Path] {
			continue
		}
		if c.By == ImportByWatch && a.bentoOwns(sp.ID, f) {
			continue
		}
		if f.Branch == "" && a.s.leftByMove(sp.ID, f) {
			continue
		}
		if a.s.cutShortAt(sp.ID, f) {
			continue
		}
		wt := a.addWorktree(sp, f.Branch, f.Path)
		wt.RemEnv = f.RemEnv
		if _, asked := a.s.FirstTabs[firstTabKey(sp.ID, f.Branch)]; asked && f.Branch != "" {
			wt.OwnBranch = f.Branch
		}
		if f.RemEnv != "" {
			if dev := a.remEnvDevice(f.RemEnv); dev != "" {
				wt.RemEnvFolder = RemEnvAgentFolder(dev, wt.ID)
			}
		}
		if key := firstTabKey(sp.ID, f.Branch); a.s.FirstTabs[key].PullRequest > 0 {
			first := a.s.FirstTabs[key]
			wt.From = &PRSource{Remote: first.Remote, Number: first.PullRequest, Repo: strings.TrimSpace(first.Repo),
				Head: strings.TrimSpace(first.Head), HeadRepo: strings.TrimSpace(first.HeadRepo)}
			if wt.From.Head != "" && wt.From.SameRepo() {
				wt.Push = PushTarget{Remote: first.Remote, Branch: wt.From.Head}
			}
			first.PullRequest = 0
			a.s.FirstTabs[key] = first
		}
		if key := firstTabKey(sp.ID, f.Branch); a.s.FirstTabs[key].Base != "" || a.s.FirstTabs[key].Parent != "" || f.Base != "" {
			first := a.s.FirstTabs[key]
			wt.Base, wt.Parent = cmp.Or(f.Base, first.Base), first.Parent
			if _, parent := a.s.worktree(wt.Parent); parent == nil {
				wt.Parent = ""
			}
			if _, ok := a.s.FirstTabs[key]; ok {
				first.Base, first.Parent = "", ""
				a.s.FirstTabs[key] = first
			}
		}
		if key := firstTabKey(sp.ID, f.Branch); a.s.FirstTabs[key].Unnamed {
			first := a.s.FirstTabs[key]
			wt.Unnamed, first.Unnamed = true, false
			a.s.FirstTabs[key] = first
		}
		if key := firstTabKey(sp.ID, f.Branch); a.s.FirstTabs[key].Issue != "" {
			first := a.s.FirstTabs[key]
			wt.Issue, first.Issue = strings.TrimSpace(first.Issue), ""
			a.s.FirstTabs[key] = first
		}
		noTab := false
		if key := firstTabKey(sp.ID, f.Branch); a.s.FirstTabs[key].NoTab {
			delete(a.s.FirstTabs, key)
			noTab = true
		}
		if f.Branch == c.Select && c.Select != "" {
			selected, madeForConversation = wt.ID, noTab
		}
	}
	if madeForConversation {
		selected = ""
	} else if selected == "" && c.Select != "" {
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			if wt.Branch == c.Select && len(wt.Tabs) == 0 {
				selected = wt.ID
			}
		}
	}
	for i := range sp.Worktrees {
		if i > 0 && isMain(c.Found, sp.Worktrees[i].Path) {
			main := sp.Worktrees[i]
			sp.Worktrees = append([]Worktree{main}, slices.Delete(sp.Worktrees, i, i+1)...)
			break
		}
	}
	if selected != "" {
		_, wt := a.s.worktree(selected)
		a.openFirstTab(sp.ID, wt, wt.Branch, false)
	} else if a.s.ActiveWorktreeID == "" && a.s.ActiveSpaceID == sp.ID && a.s.CreateFront == nil {
		a.setSelection(sp.ID, sp.Worktrees[0].ID, sp.Worktrees[0].ActiveTabID)
	}
	return nil
}

func (a *applier) openFirstTab(spaceID ID, wt *Worktree, branch string, background bool) {
	key := firstTabKey(spaceID, branch)
	first := a.s.FirstTabs[key]
	delete(a.s.FirstTabs, key)
	if first.Tab == PaneShell {
		a.openTab(a.s.homeOf(wt), "", PaneShell, "", background)
		a.setNewPaneCwd(a.s.homeOf(wt), "")
		return
	}
	before := len(a.s.Agents)
	a.openTab(a.s.homeOf(wt), "", PaneAgent, "", background)
	if len(wt.Tabs) > 0 && len(a.s.Agents) > before {
		p := wt.Tabs[len(wt.Tabs)-1].only()
		p.Effort, p.Model = first.Effort, first.Model
		p.StartedFrom, p.StartMoved = startedFrom(first, wt), startMovedNow(first.MovedFrom, a.now)
		if agent := strings.TrimSpace(first.Agent); agent != "" {
			p.AgentPick = agent
		}
		if first.Sandbox != nil {
			pick := *first.Sandbox
			p.SandboxPick = &pick
		}
		if first.Account != "" {
			p.AccountPick = a.s.pickFor(p, first.Account)
		}
	}
	if (first.Budget > 0 || first.Unlimited) && len(a.s.Agents) > before {
		a.startBudget(&a.s.Agents[len(a.s.Agents)-1], first.Budget, first.Unlimited)
	}
	if prompt := strings.TrimSpace(first.Prompt); prompt != "" && len(a.s.Agents) > before {
		ag := &a.s.Agents[len(a.s.Agents)-1]
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: prompt, Images: ImagesIn(prompt, first.Images), FirstTask: true, Created: a.now})
		a.emit(OutboxChanged{ag.ID})
		if first.Sheet && first.Background {
			a.emit(BackgroundTaskStarted{AgentID: ag.ID})
		}
	}
	if !first.Background && len(a.s.Agents) > before {
		a.s.opensItself = a.s.Agents[len(a.s.Agents)-1].TabID
	}
}

func (s *State) ReturnFirstTasks() []NewWorktree {
	var back []NewWorktree
	for _, key := range slices.Sorted(maps.Keys(s.FirstTabs)) {
		first := s.FirstTabs[key]
		prompt := strings.TrimSpace(first.Prompt)
		sp := s.space(first.SpaceID)
		if first.Tab == PaneShell || first.NoTab || sp == nil {
			continue
		}
		if first.Sheet {
			sp.StartBack = &StartBack{Start: picksOf(first)}
		} else if prompt == "" {
			continue
		}
		if prompt != "" {
			text, images := prompt, ImagesIn(prompt, first.Images)
			if draft := strings.TrimSpace(sp.TaskDraft); draft != "" && draft != prompt {
				text, images = JoinPrompts(text, images, draft, sp.TaskDraftImages)
			}
			sp.TaskDraft, sp.TaskDraftImages = text, ImagesIn(text, images)
		}
		back = append(back, first)
	}
	s.FirstTabs = nil
	return back
}

func (a *applier) startBudget(ag *Agent, percent int, unlimited bool) {
	why := ""
	if ok, w := a.s.CanBudget(ag.ID); !ok {
		why = w
	} else if err := a.setBudget(SetBudget{Owner: BudgetOwner{Kind: BudgetOfAgent, ID: ag.ID}, Percent: percent, Unlimited: unlimited, Quiet: true}); err != nil {
		why = err.Error()
	}
	if why == "" {
		return
	}
	_ = a.apply(AddNotice{Notice: Notice{Kind: UsageBudgetNotice, Info: true, PaneIDs: []ID{ag.PaneID},
		Title: a.s.agentTitle(ag) + " starts without its budget: " + why}})
}

func firstTabKey(spaceID ID, branch string) string { return string(spaceID) + "\x00" + branch }

func (a *applier) setWorktreeBranch(c SetWorktreeBranch) error {
	_, wt := a.s.worktree(c.ID)
	if wt == nil {
		return NotFoundError{"worktree", c.ID}
	}
	if c.Branch == "" {
		return ValidationError{"branch name must not be empty"}
	}
	if wt.Branch == c.Branch {
		return nil
	}
	if wt.Name == "" {
		wt.Name = wt.Branch
	}
	wt.Branch = c.Branch
	a.emit(SettingsChanged{})
	return nil
}

func isMain(found []WorktreeInfo, path string) bool {
	for _, f := range found {
		if f.Path == path {
			return f.Main
		}
	}
	return false
}

func (a *applier) addWorktree(sp *Space, branch, path string) *Worktree {
	wt := Worktree{ID: a.s.newID("wt"), Name: branch, Branch: branch, Path: path}
	sp.Worktrees = append(sp.Worktrees, wt)
	a.emit(WorktreeCreated{wt.ID})
	return &sp.Worktrees[len(sp.Worktrees)-1]
}

func (a *applier) openTab(h TabHome, title string, kind PaneKind, command string, background bool) {
	renamed := title != ""
	if title == "" && kind == PaneAgent {
		title = a.s.newAgentName(h.Space, command)
	} else if title == "" {
		title = strconv.Itoa(nextTabNumber(h.Strip.Tabs))
	}
	tab := Tab{ID: a.s.newID("tab"), Title: title, Renamed: renamed}
	if !background {
		a.addTab(h, tab, kind, command, "")
		return
	}
	a.insertTab(h, tab, kind, command, "", "", -1, nil)
	switch {
	case h.IsWindow():
		if !a.s.TerminalShown() || h.Strip.ActiveTabID == "" {
			a.selectTabIn(h, tab.ID)
		}
	case a.s.ActiveWorktreeID != h.Worktree.ID || h.Strip.ActiveTabID == "":
		a.setSelectionIfActive(h.SpaceID(), h.ID(), tab.ID)
	}
}

func (a *applier) setNewPaneCwd(h TabHome, dir string) {
	if st := h.Strip; len(st.Tabs) > 0 && len(st.Tabs[len(st.Tabs)-1].Panes) > 0 {
		st.Tabs[len(st.Tabs)-1].only().Cwd = dir
	}
}

func (a *applier) addTab(h TabHome, tab Tab, kind PaneKind, command, sessionID string) {
	a.addTabAt(h, tab, kind, command, sessionID, "", -1, nil)
}

func (a *applier) addTabAt(h TabHome, tab Tab, kind PaneKind, command, sessionID string, paneID ID, index int, kept *Agent) {
	a.insertTab(h, tab, kind, command, sessionID, paneID, index, kept)
	a.selectTabIn(h, tab.ID)
}

func (a *applier) selectTabIn(h TabHome, tabID ID) {
	if !h.IsWindow() {
		a.setSelection(h.SpaceID(), h.ID(), tabID)
		return
	}
	if h.Strip.ActiveTabID != tabID {
		h.Strip.ActiveTabID = tabID
		a.openedAgentTab(tabID)
		a.emit(TerminalSelectionChanged{TabID: tabID})
	}
	if tabID != "" {
		a.visitRecent(tabID)
		a.noteNav(tabID, false)
	}
}

func (a *applier) insertTab(h TabHome, tab Tab, kind PaneKind, command, sessionID string, paneID ID, index int, kept *Agent) {
	pane, resume := a.newPane(h, tab.ID, kind, command, sessionID, paneID, kept)
	tab.Panes = []Pane{pane}
	st := h.Strip
	if index < 0 || index > len(st.Tabs) {
		index = len(st.Tabs)
	}
	st.Tabs = slices.Insert(st.Tabs, index, tab)
	a.emit(TabOpened{ID: tab.ID, PaneID: pane.ID, Kind: kind, AgentID: pane.AgentID, Resume: resume, Parked: paneID != ""})
}

func (a *applier) newPane(h TabHome, tabID ID, kind PaneKind, command, sessionID string, paneID ID, kept *Agent) (pane Pane, resume bool) {
	pane = Pane{ID: a.s.newID("pane"), Kind: kind, Command: strings.TrimSpace(command)}
	if paneID != "" {
		pane.ID = paneID
	}
	sp, wt := h.Space, h.Worktree
	switch kind {
	case PaneAgent:
		name := a.s.newAgentName(sp, pane.Command)
		pane.Name = name
		pane.SessionID = sessionID
		if sessionID == "" {
			pane.SessionID = NewSessionID()
		} else {
			resume = true
		}
		ag := Agent{
			ID:          a.s.newID("ag"),
			Name:        name,
			SpaceID:     sp.ID,
			WorktreeID:  wt.ID,
			TabID:       tabID,
			PaneID:      pane.ID,
			Status:      Idle,
			LastEventAt: a.now,
			LastNews:    NewsStarted,
		}
		if kept != nil {
			ag = *kept
			ag.TabID = tabID
		}
		pane.AgentID = ag.ID
		a.s.Agents = append(a.s.Agents, ag)
		a.agentCame(sp.ID)
	case PaneShell:
		pane.Name = "shell"
	case PaneTask:
		pane.Name = "task"
	case PaneRun:
		pane.Name = "run"
	case PaneSignIn:
		pane.Name = "sign-in"
	case PaneDiff:
		pane.Name = "diff"
	case PanePerf:
		pane.Name = "performance"
	case PaneUsage:
		pane.Name = "usage"
	case PaneWhatsNew:
		pane.Name = "whats-new"
	case PaneFeedback:
		pane.Name = "feedback"
	case PanePushed:
		pane.Name = "pushed"
	case PaneShip:
		pane.Name = "ship"
	case PaneLogs:
		pane.Name = "logs"
	case PaneSandboxes:
		pane.Name = "sandboxes"
	case PaneRemEnv:
		pane.Name = "host"
	case PaneGitHub:
		pane.Name = "github"
	case PaneCommit:
		pane.Name = "commit"
	case PaneEditor:
		pane.Name = "editor"
	}
	return pane, resume
}

func (a *applier) attachAgent(c AttachAgent) error {
	sp, wt, p, ok := a.s.Pane(c.PaneID)
	if !ok {
		if a.s.InTerminalWindow(c.PaneID) {
			return ValidationError{"a shell of the Terminal window runs what is typed there as typed: it belongs to no space, so no agent of one"}
		}
		return NotFoundError{"pane", c.PaneID}
	}
	if p.AgentID != "" {
		return nil
	}
	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = "claude"
	}
	var tabID ID
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		for i := range t.Panes {
			pane := &t.Panes[i]
			if pane.ID == c.PaneID {
				tabID = t.ID
			}
		}
	}
	ag := Agent{ID: a.s.newID("ag"), Name: name, SpaceID: sp.ID, WorktreeID: wt.ID, TabID: tabID, PaneID: c.PaneID, Status: Idle, LastEventAt: a.now, LastNews: NewsStarted}
	a.s.Agents = append(a.s.Agents, ag)
	a.agentCame(sp.ID)
	pane := a.s.pane(c.PaneID)
	pane.AgentID, pane.SessionID, pane.Saved = ag.ID, strings.TrimSpace(c.SessionID), false
	a.emit(AgentAttached{PaneID: c.PaneID, AgentID: ag.ID})
	a.resumeTypedAttached(pane, &a.s.Agents[len(a.s.Agents)-1])
	if a.s.Settings.FixedAgentTitles {
		a.fixAgentTitle(&a.s.Agents[len(a.s.Agents)-1])
	}
	return nil
}

func (a *applier) fixAgentTitle(ag *Agent) {
	_, _, t := a.s.tab(ag.TabID)
	if t == nil || t.Renamed || t.Title == ag.Name {
		return
	}
	if p, ok := t.TitlePane(); !ok || p.AgentID != ag.ID {
		return
	}
	t.Title = ag.Name
	a.emit(Renamed{t.ID})
}

func nextTabNumber(tabs []Tab) int {
	used := map[string]bool{}
	for i := range tabs {
		used[tabs[i].Title] = true
	}
	for n := 1; ; n++ {
		if !used[strconv.Itoa(n)] {
			return n
		}
	}
}

func (a *applier) closeTabs(anchor ID, match func(Tab) bool, now bool) error {
	h, t := a.s.tabHome(anchor)
	if t == nil {
		return NotFoundError{"tab", anchor}
	}
	return a.closeTabsOf(h, match, now)
}

func (a *applier) closeTabsOf(h TabHome, match func(Tab) bool, now bool) error {
	grace := a.closeGrace(now)
	if parked := a.dropTabs(h, match, grace); len(parked) > 0 {
		a.closeBalloon(h, parked, a.now.Add(grace), 1)
	}
	return nil
}

func (a *applier) closeTabsIn(c CloseTabsIn) error {
	wts := make([]*Worktree, 0, len(c.WorktreeIDs))
	for _, id := range c.WorktreeIDs {
		_, wt := a.s.worktree(id)
		if wt == nil {
			return NotFoundError{"worktree", id}
		}
		wts = append(wts, wt)
	}
	grace := a.closeGrace(false)
	var parked []closedTab
	var first *Worktree
	in := 0
	for _, wt := range wts {
		p := a.dropTabs(a.s.homeOf(wt), func(Tab) bool { return true }, grace)
		if len(p) == 0 {
			continue
		}
		if in++; first == nil {
			first = wt
		}
		parked = append(parked, p...)
	}
	if len(parked) > 0 {
		a.closeBalloon(a.s.homeOf(first), parked, a.now.Add(grace), in)
	}
	return nil
}

func (a *applier) killAgents(c KillAgents) error {
	for _, id := range c.IDs {
		if a.s.agent(id) == nil {
			return NotFoundError{"agent", id}
		}
	}
	grace := a.closeGrace(false)
	var parked []closedTab
	var first *Worktree
	in := map[ID]bool{}
	for _, id := range c.IDs {
		ag := a.s.agent(id)
		if ag == nil {
			continue
		}
		_, wt, t := a.s.tabOfPane(ag.PaneID)
		if t == nil {
			if err := a.closeTabs(ag.TabID, func(x Tab) bool { return x.ID == ag.TabID }, false); err != nil {
				return err
			}
			continue
		}
		if len(t.Panes) > 1 {
			if err := a.closePane(ClosePane{PaneID: ag.PaneID}); err != nil {
				return err
			}
			continue
		}
		tabID := t.ID
		p := a.dropTabs(a.s.homeOf(wt), func(x Tab) bool { return x.ID == tabID }, grace)
		if len(p) == 0 {
			continue
		}
		if in[wt.ID] = true; first == nil {
			first = wt
		}
		parked = append(parked, p...)
	}
	if len(parked) > 0 {
		a.closeBalloon(a.s.homeOf(first), parked, a.now.Add(grace), len(in))
	}
	return nil
}

func (a *applier) closeGrace(now bool) time.Duration {
	if now {
		return 0
	}
	return a.s.Settings.CloseGraceFor()
}

func (a *applier) dropTabs(h TabHome, match func(Tab) bool, grace time.Duration) []closedTab {
	st := h.Strip
	activeIdx := -1
	for i := range st.Tabs {
		if st.Tabs[i].ID == st.ActiveTabID {
			activeIdx = i
		}
	}
	var parked []closedTab
	activeClosed := false
	kept := st.Tabs[:0:0]
	for i, t := range st.Tabs {
		if !match(t) {
			kept = append(kept, t)
			continue
		}
		if i == activeIdx {
			activeClosed = true
		}
		ev := TabClosed{ID: t.ID}
		var until time.Time
		of := func(ag Agent) bool { return ag.TabID == t.ID && !staysWith(&t, ag.PaneID) }
		waited := a.waitedFor(of)
		a.tasksToDraft(of)
		a.commentsToBatch(of)
		if grace > 0 && canPark(t) {
			until = a.now.Add(grace)
			ev.Parked = true
			titled, _ := t.TitlePane()
			c := closedTab{tab: t, agent: titled.Kind == PaneAgent}
			if len(t.Panes) == 1 {
				ag := a.s.agentByPane(t.Panes[0].ID)
				c.held = a.s.TaskStageOf(t.Panes[0].ID).For != "" && (ag == nil || ag.Refused == nil)
			}
			for i := range t.Panes {
				p := &t.Panes[i]
				c.readers = a.s.shellReaders(p.ID, c.readers)
				if pc := p.ContinueNext; pc != nil && pc.Goes && !pc.Fork && (pc.Starting || pc.Moves) {
					name := string(AgentClaude)
					if ag := a.s.agentByPane(p.ID); ag != nil && ag.Name != "" {
						name = ag.Name
					}
					c.moving = "the move goes on: " + name + " opens in " + pc.Name + " once it's there"
					if pc.Moves {
						to := pc.Name
						if _, wt := a.s.worktree(pc.WorktreeID); wt != nil {
							to = a.s.placeName(wt.RemEnv)
						}
						c.moving, c.moves = name+"'s move to "+to+" goes on; its tab will be in Recent Tabs there.", true
					}
				}
			}
			for i := range t.Panes {
				p := &t.Panes[i]
				ag := a.s.agentByPane(p.ID)
				if ag == nil || ag.Status != Working {
					continue
				}
				if !c.working {
					c.working, c.activity = true, ag.Activity
				}
				if !a.s.Settings.InterruptWorking {
					continue
				}
				c.interrupted = true
				ev.Interrupt = true
				if len(t.Panes) > 1 {
					ev.InterruptPanes = append(ev.InterruptPanes, p.ID)
				}
			}
			c.waited = waited
			parked = append(parked, c)
		} else {
			a.sayWent(h, t.Title, "the tab", waited)
		}
		for pi := range t.Panes {
			a.keepClosedMove(&t.Panes[pi], t.ID)
		}
		a.closeRecent(h, t, i, until)
		a.keepNavNames(&t)
		if j := a.s.recentIndex(t.ID); !until.IsZero() && j >= 0 {
			for i := range t.Panes {
				p := &t.Panes[i]
				if ag := a.s.agentByPane(p.ID); ag != nil {
					a.s.Recent[j].Agents = append(a.s.Recent[j].Agents, *ag)
				}
			}
		}
		ev.AgentIDs = a.removeAgents(func(ag Agent) bool { return ag.TabID == t.ID })
		for i := range t.Panes {
			p := &t.Panes[i]
			ev.PaneIDs = append(ev.PaneIDs, p.ID)
		}
		a.emit(ev)
		if t.Kind() == PaneShip && h.Worktree != nil {
			a.withdraw(ShipCaller(h.Worktree.ID), "you closed its Ship tab", a.now, false)
		}
	}
	if !activeClosed {
		st.Tabs = kept
		return parked
	}
	keptBefore := 0
	for i := range st.Tabs[:activeIdx] {
		if !match(st.Tabs[i]) {
			keptBefore++
		}
	}
	st.Tabs = kept
	var next ID
	if i := min(keptBefore, len(kept)-1); i >= 0 {
		next = kept[i].ID
	}
	if h.IsWindow() {
		st.ActiveTabID = next
		a.emit(TerminalSelectionChanged{TabID: next})
		return parked
	}
	if a.s.ActiveWorktreeID != h.Worktree.ID {
		st.ActiveTabID = next
		return parked
	}
	a.landSelection(h.SpaceID(), h.ID(), next)
	return parked
}

func (a *applier) setSelectionIfActive(spaceID, worktreeID, tabID ID) {
	if a.s.ActiveWorktreeID == worktreeID {
		a.setSelection(spaceID, worktreeID, tabID)
		return
	}
	_, wt := a.s.worktree(worktreeID)
	wt.ActiveTabID = tabID
}

func moveTab(tabs []Tab, id ID, delta int) bool {
	return moveByID(tabs, func(t Tab) ID { return t.ID }, id, delta)
}

func moveByID[T any](items []T, idOf func(T) ID, id ID, delta int) bool {
	from := -1
	for i, it := range items {
		if idOf(it) == id {
			from = i
		}
	}
	if from < 0 || delta == 0 {
		return false
	}
	to := min(max(from+delta, 0), len(items)-1)
	if to == from {
		return false
	}
	it := items[from]
	if to > from {
		copy(items[from:to], items[from+1:to+1])
	} else {
		copy(items[to+1:from+1], items[to:from])
	}
	items[to] = it
	return true
}

func (a *applier) renamePane(c RenamePane) error {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return ValidationError{"pane name must not be empty"}
	}
	_, t := a.s.paneHome(c.ID)
	if t == nil {
		return NotFoundError{"pane", c.ID}
	}
	p := t.pane(c.ID)
	p.Name, p.Renamed = name, true
	if len(t.Panes) == 1 {
		t.Title, t.Renamed = name, true
	}
	a.emit(Renamed{c.ID})
	return nil
}

func (a *applier) setStatus(ag *Agent, to Status) {
	seen := to == Done && ag.Status != Done && a.lookHandles(ag)
	a.noteTurn(ag, to)
	a.turnBarFollows(ag, to)
	if ag.Status != to {
		a.rewakeTurn(ag, to)
	}
	if (to == Done || to == Blocked) && ag.Status != to {
		ag.LastEventAt, ag.LastNews = a.now, NewsFinished
		if to == Blocked {
			ag.LastNews = NewsAsked
		}
	}
	if to == Interrupted && ag.Status != to {
		ag.LastEventAt, ag.LastNews = a.now, NewsInterrupted
	}
	if to == Working && ag.Status != to {
		ag.TurnStopped = false
		if ag.TurnAt.IsZero() {
			ag.TurnAt = a.now
		}
		a.conversationSaved(ag)
		ag.OutboxHeld = false
		ag.LeftLine, ag.Verdict = "", ""
	}
	if seen {
		to = Idle
		ag.ResultAt = time.Time{}
		ag.DoneAt, ag.DoneByLook = a.now, true
	}
	if ag.Status == to {
		return
	}
	from := ag.Status
	ag.Status = to
	ag.StillSince = time.Time{}
	a.emit(AgentStatusChanged{AgentID: ag.ID, From: from, To: to})
	a.threadsFollowStatus(ag, from, to)
	a.shipAskFollows(ag, from, to)
	if (from == Working || from == Blocked) && to != Working && to != Blocked {
		if p := a.s.pane(ag.PaneID); p != nil {
			a.moveStopEnded(p)
		}
	}
	a.continueTurnEnded(ag, from, to)
	if (from == Working || from == Blocked) && !ag.InTurn() && a.s.typedAgent(*ag) {
		a.carriedTurnEnded(ag.WorktreeID)
	}
	a.accountTurnEnded(ag, from, to)
	a.restartTurnEnded(ag, from, to)
	a.holdTurnEnded(ag, from, to)
	if from == Interrupted {
		ag.Resuming, ag.CutWaiting, ag.CutByHelper, ag.CutReply, ag.CutByExit = false, nil, false, false, false
		ag.CutByEngine, ag.CutCommand, ag.WasDue = "", "", time.Time{}
		a.dropResumeWake(ag)
		if a.s.Interrupted() == 0 {
			a.dropInterruptedNotice()
		}
	}
	if (to == Done || to == Idle || to == Interrupted) && (from == Working || from == Blocked) {
		a.cardsTurnEnded(ag)
	}
	if (to == Done || to == Idle) && (from == Working || from == Blocked) {
		a.firstTurnFinished(ag)
	}
	if to == Done || to == Idle || to == Interrupted {
		ag.Activity, ag.Prompting, ag.Command = "", false, ""
		a.setWaiting(ag, Waiting{})
		if ag.Waits() {
			a.emit(OutboxChanged{ag.ID})
		}
	}
}

func (a *applier) setWaiting(ag *Agent, w Waiting) {
	if ag.Waiting == w {
		return
	}
	ag.Waiting = w
	a.emit(AgentWaitingChanged{ag.ID})
	a.moveMayGoOnAsk(ag)
}

func (a *applier) setSelection(spaceID, worktreeID, tabID ID) {
	a.selectPlace(spaceID, worktreeID, tabID, a.browseSel)
}

func (a *applier) selectPlace(spaceID, worktreeID, tabID ID, browse bool) {
	changed := a.s.ActiveSpaceID != spaceID || a.s.ActiveWorktreeID != worktreeID
	a.s.ActiveSpaceID = spaceID
	a.s.ActiveWorktreeID = worktreeID
	if _, wt := a.s.worktree(worktreeID); wt != nil {
		if wt.ActiveTabID != tabID {
			changed = true
		}
		wt.ActiveTabID = tabID
	}
	if changed {
		a.openedAgentTab(tabID)
		a.emit(SelectionChanged{SpaceID: spaceID, WorktreeID: worktreeID, TabID: tabID})
	}
	if tabID != "" {
		a.visitRecent(tabID)
		a.noteNav(tabID, browse)
	}
}

const SeenDelay = time.Second

func (a *applier) followSeen() {
	visible := a.s.visibleTab()
	if visible != a.s.SeenTab || a.s.Overview.Open != a.s.SeenOverview {
		a.leftWaited()
		a.s.SeenTab, a.s.SeenSince, a.s.SeenOverview = visible, a.now, a.s.Overview.Open
		a.s.KeptUnread = ""
	}
	if visible == "" || a.now.Sub(a.s.SeenSince) < SeenDelay {
		return
	}
	a.dropViewedPings(visible)
	if a.s.Overview.Open {
		return
	}
	a.seeWaited(visible)
	a.seeLookedAt(visible)
	a.seeShellEnds(visible)
	a.seeCommitTabs(visible)
	if k := a.s.PROfTab(visible); !k.IsZero() {
		a.readPR(k)
	}
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.TabID != visible {
			continue
		}
		if a.s.replyUnseen(ag) {
			a.readReply(ag)
		}
		if a.s.lookTakes(ag) {
			a.seeResult(ag)
		}
	}
}

func (s *State) replyUnseen(ag *Agent) bool {
	return ag.ID != s.KeptUnread && ag.Reply().Has() && !ag.Reply().Read
}

func (a *applier) readReply(ag *Agent) {
	r := ag.Reply()
	if !r.Has() || r.Read {
		return
	}
	r.Read = true
	ag.Said = &r
	a.emit(PaneChanged{ag.PaneID})
}

func (a *applier) seeWaited(tabID ID) {
	for i := range a.s.Agents {
		if ag := &a.s.Agents[i]; ag.TabID == tabID && (ag.WaitedForBento > 0 || ag.ResumedInBento != "") {
			ag.WaitedSeen = true
		}
	}
}

func (a *applier) leftWaited() {
	if a.s.SeenTab == "" {
		return
	}
	for i := range a.s.Agents {
		if ag := &a.s.Agents[i]; ag.TabID == a.s.SeenTab && ag.WaitedSeen {
			ag.WaitedForBento, ag.ResumedInBento, ag.InBentoNew, ag.WaitedSeen = 0, "", false, false
			a.emit(PaneChanged{ag.PaneID})
		}
	}
}

func (a *applier) lookHandles(ag *Agent) bool {
	return ag.TabID != "" && !a.s.Overview.Open && a.s.visibleTab() == ag.TabID &&
		a.s.SeenTab == ag.TabID && !a.s.SeenOverview && a.now.Sub(a.s.SeenSince) >= SeenDelay
}

func (s *State) lookTakes(ag *Agent) bool {
	if ag.ID == s.KeptUnread {
		return false
	}
	return ag.Status == Done || ag.Status == Idle && !ag.ResultAt.IsZero()
}

func (a *applier) seeResult(ag *Agent) {
	a.doneWith(ag)
	ag.DoneAt, ag.DoneByLook = a.now, true
}

func (a *applier) isOnScreen(ag *Agent) bool {
	return ag.TabID != "" && a.s.visibleTab() == ag.TabID
}

func (s *State) SeenDue() (time.Time, bool) {
	if s.SeenTab == "" {
		return time.Time{}, false
	}
	if s.hasViewedPing(s.SeenTab) || !s.SeenOverview && s.lookDue(s.SeenTab) {
		return s.SeenSince.Add(SeenDelay), true
	}
	return time.Time{}, false
}

func (s *State) lookDue(tabID ID) bool {
	for i := range s.Agents {
		if ag := &s.Agents[i]; ag.TabID == tabID && (s.lookTakes(ag) || s.replyUnseen(ag) || (ag.WaitedForBento > 0 || ag.ResumedInBento != "") && !ag.WaitedSeen) {
			return true
		}
	}
	if s.lookedAtDue(tabID) || s.shellLookDue(tabID) || s.unseenDue(tabID) {
		return true
	}
	if k := s.PROfTab(tabID); !k.IsZero() {
		_, unread := s.NewsOf(k)
		return unread
	}
	return false
}

func (a *applier) removeAgents(match func(Agent) bool) []ID {
	var removed []ID
	kept := a.s.Agents[:0:0]
	for _, ag := range a.s.Agents {
		if match(ag) {
			removed = append(removed, ag.ID)
			continue
		}
		kept = append(kept, ag)
	}
	a.s.Agents = kept
	if len(removed) > 0 && a.s.Interrupted() == 0 {
		a.dropInterruptedNotice()
	}
	return removed
}

func (a *applier) setToolWindowLayout(c SetToolWindowLayout) error {
	var places []ToolWindowPlace
	seen := map[string]bool{}
	for _, p := range c.Places {
		switch {
		case strings.TrimSpace(p.Window) == "":
			return ValidationError{"a tool window needs its key"}
		case !slices.Contains(Docks, p.Dock):
			return ValidationError{"unknown dock " + p.Dock}
		case seen[p.Window]:
			continue
		}
		seen[p.Window] = true
		places = append(places, p)
	}
	a.s.ToolWindows = places
	a.emit(SettingsChanged{})
	return nil
}

func foldedSpaces(ids []ID) []ID {
	var out []ID
	for _, id := range ids {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func placeNotice(n Notice) Notice {
	n.Title, n.Body = PlaceWords(n.Title), PlaceWords(n.Body)
	if len(n.Actions) > 0 {
		n.Actions = slices.Clone(n.Actions)
		for i := range n.Actions {
			n.Actions[i].Label = PlaceWords(n.Actions[i].Label)
		}
	}
	return n
}
