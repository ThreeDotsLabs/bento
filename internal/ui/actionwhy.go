package ui

import (
	"cmp"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/secureinput"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const NoSpaceWhy = uiview.NoSpaceWhy

const (
	noTabInTerminal    = "No tab is open in the Terminal window"
	noAgentsInTerminal = "The Terminal window holds shells only"
	noTerminalInFront  = "No terminal in front: open an agent's or a shell's tab first"
	noMenuHere         = "No tab or row to show a menu for"
	noFileInBranch     = "No file selected in the Branch tree"
	noFileInChanges    = "No file selected in the Commit or Branch tree"
	noFileInTrees      = "No file selected in Files or Spaces"
	notInTrees         = "The keyboard isn't in Files or Spaces"
	notInFolds         = "The keyboard isn't in a list that folds: Commit, Branch, Spaces or Agents"
	nothingNeedsYou    = "Nothing needs you now"
	noNotesInBatch     = "No notes in the batch: comment on a diff's lines first"
	nothingToReopen    = "Nothing closed to reopen"
)

func beingRemoved(wt core.Worktree) string { return wt.DisplayName() + " is being removed" }

var needsWorktree = map[keymap.Action]bool{
	keymap.CopyAgentPath: true, keymap.CopyWorktreePath: true, keymap.MoveChanges: true,
	keymap.RemoveWorktree: true, keymap.RenameWorktree: true, keymap.RunToggle: true,
	keymap.Update: true, keymap.PullBranch: true, keymap.MergeIntoBase: true, keymap.FetchMain: true,
	keymap.BringMainHere: true, keymap.UseMacMainThere: true, keymap.RemoveWhenMerged: true,

	keymap.NewAgentTab: true, keymap.NewShellTab: true, keymap.CloseAllTabs: true, keymap.ToggleTerminal: true,
	keymap.CloseTab: true, keymap.CloseTabNow: true, keymap.RenameTab: true,
	keymap.SplitPane: true, keymap.SplitRight: true, keymap.SplitDown: true, keymap.ClosePane: true,
	keymap.GotoFile: true, keymap.NewScratch: true, keymap.OpenUsage: true, keymap.WhatsNew: true, keymap.Sandboxes: true,

	keymap.AddToGit: true, keymap.KeepOnDisk: true, keymap.AddToGitignore: true, keymap.IgnoreForMe: true,
	keymap.Commit: true, keymap.CommitNow: true, keymap.CommitAndPush: true, keymap.Push: true, keymap.RefreshChanges: true,
	keymap.ShowDiff: true, keymap.RollbackSelected: true, keymap.DeleteFiles: true, keymap.DeleteBranchFiles: true,
	keymap.ToggleTicked: true, keymap.MarkReviewed: true, keymap.BranchChanges: true, keymap.BranchHistory: true,
	keymap.ShipStart: true, keymap.ShipAsk: true, keymap.ShipShow: true,
	keymap.SendBatch: true, keymap.ShowBatch: true, keymap.DiscardBatch: true,

	keymap.CreatePullRequest: true, keymap.RefreshPulls: true, keymap.OpenOnGitHub: true, keymap.OpenConversation: true,
	keymap.SendPRToAgent: true, keymap.RunWorkflow: true, keymap.NewIssue: true, keymap.ForwardingPanel: true,
}

var needsSpace = map[keymap.Action]bool{
	keymap.AddRemote: true, keymap.RenameSpace: true, keymap.SpaceSettings: true, keymap.SpaceSettingsInSpaces: true, keymap.DeleteSelected: true,
}

type actionTarget struct {
	terminal                bool
	sp                      core.Space
	wt                      core.Worktree
	tab                     core.Tab
	hasSpace, hasWt, hasTab bool
}

func (u *UI) targetOf(stays bool) actionTarget {
	t := actionTarget{}
	t.wt, t.hasWt = u.state.ActiveWorktree()
	if stays {
		t.wt, t.hasWt = u.DockWorktree()
	}
	if w, ok := u.Overview.FilesWorktree(&u.WindowView); ok {
		t.wt, t.hasWt = w, true
	}
	t.tab, t.hasTab = u.state.ActiveTab()
	t.sp, t.hasSpace = u.state.Space(u.state.ActiveSpaceID)
	if stays && u.focusArea == uiview.AreaSpaces {
		s, w := u.SpacesChosen()
		t.sp, t.hasSpace = core.Space{}, s != nil
		if s != nil {
			t.sp = *s
		}
		t.wt, t.hasWt = core.Worktree{}, w != nil
		if w != nil {
			t.wt = *w
		}
	}
	return t
}

func (u *UI) overviewStays(a keymap.Action) bool {
	return windowview.OverviewKeeps(a) || u.Overview.KeepsInFiles(&u.WindowView, a) || u.DockKeeps(a)
}

func (u *UI) inTerminalWindow(modal string) bool {
	return u.focusArea == uiview.AreaTerminal && modal == ""
}

func (u *UI) ActionWhy(a keymap.Action) string {
	modal := u.Modal()
	if modal == "popup" {
		modal = ""
	}
	n := u.refusal(a, modal)
	return cmp.Or(n.Body, n.Title)
}

func (u *UI) refuses(a keymap.Action) bool {
	n := u.refusal(a, u.Modal())
	if n.Title == "" {
		return false
	}
	u.sink.Push(core.AddNotice{Notice: n})
	return true
}

var saidByViewKeys = map[keymap.Action]bool{keymap.AgentRestart: true, keymap.AgentRestartFresh: true, keymap.AgentSleep: true, keymap.AgentWake: true}

func (u *UI) quietKey(a keymap.Action) bool {
	if saidByViewKeys[a] {
		return false
	}
	if _, noGit := u.ActiveNoGit(); noGit && gitChords[a] {
		return false
	}
	info, ok := keymap.Lookup(a)
	return ok && info.Scope != keymap.Global
}

func (u *UI) press(run func(), no core.Notice) {
	if run != nil {
		run()
		return
	}
	u.sink.Push(core.AddNotice{Notice: no})
}

var needsNoSpace = map[keymap.Action]bool{
	keymap.SecureKeyboardEntry: true, keymap.TurnOffSecureInput: true, keymap.SetUpWithConcierge: true, keymap.ReviewProposal: true,
	keymap.ResizeMode: true, keymap.ResizeNarrower: true, keymap.ResizeWider: true,
	keymap.TerminalZoomReset: true, keymap.DiffZoomReset: true, keymap.ZoomInterfaceReset: true,
	keymap.ReopenClosedTab: true, keymap.NextBlocked: true, keymap.PreviousBlocked: true,
	keymap.UpdateRemEnv: true, keymap.ChangeRemEnvFolder: true, keymap.RemoveRemEnvServer: true,
}

func (u *UI) refusal(a keymap.Action, modal string) core.Notice {
	if u.inTerminalWindow(modal) {
		if why, its := u.terminalWhy(a); its {
			return core.Notice{Title: why}
		}
	}
	n := u.refusalHere(a, modal)
	if n.Title != "" && len(u.state.Spaces) == 0 && !needsNoSpace[a] && scopeOf[a] != keymap.Overview {
		return core.Notice{Title: NoSpaceWhy}
	}
	return n
}

func (u *UI) refusalHere(a keymap.Action, modal string) core.Notice {
	say := func(why string) core.Notice { return core.Notice{Title: why} }
	stays := false
	if u.OverviewOpen() || u.Overview.Opening {
		switch a {
		case keymap.NewTab:
			return core.Notice{}
		case keymap.NextBlocked, keymap.PreviousBlocked:
			return say(u.Overview.ActionWhy(&u.WindowView, a))
		}
		if _, files := u.Overview.FilesWorktree(&u.WindowView); files && a == keymap.MarkReviewed {
			return core.Notice{}
		}
		stays = u.overviewStays(a)
	}
	if gitChords[a] {
		if sp, ok := u.ActiveNoGit(); ok {
			return say(core.NoGitWhy(sp.Name))
		}
	}
	if v, _, card, ok := u.ShipTabView(); ok && a == keymap.MarkReviewed && !u.OverviewOpen() && v == core.ShipViewChanges && uiview.ShipTabOpen(card) {
		return core.Notice{}
	}
	if _, _, making := u.state.CreationInFront(); making && a == keymap.CloseTab {
		return core.Notice{}
	}
	t := u.targetOf(stays)
	if n, its := u.viewWhy(a, t, stays); its {
		return n
	}
	if why := u.selectionWhy(a); why != "" {
		return say(why)
	}
	if u.actsOnSelection(a) {
		return core.Notice{}
	}
	switch {
	case !t.hasSpace && (needsSpace[a] || needsWorktree[a]):
		return say(NoSpaceWhy)
	case !t.hasWt && (needsWorktree[a] || a == keymap.NewTab && t.hasSpace):
		return say("No worktree is open in " + t.sp.Name + ": open one in Spaces")
	}
	if _, no, its := u.pressOf(a, t); its {
		return no
	}
	if n, its := u.windowWhy(a, t, modal); its {
		return n
	}
	return say(cmp.Or(u.tabWhy(a, t), u.agentWhy(a, t), u.worktreeWhy(a, t), u.filesWhy(a, t)))
}

func (u *UI) actsOnSelection(a keymap.Action) bool {
	switch a {
	case keymap.CopyAgentPath, keymap.KillAgent, keymap.AgentsRestart:
		return len(u.SelectedAgents()) > 0
	case keymap.CopyWorktreePath:
		_, _, _, file := u.treeFiles()
		return file && u.focusArea == uiview.AreaSpaces || len(u.SelectedWorktrees()) > 0
	case keymap.RenameSpace:
		_, _, _, file := u.treeFiles()
		return file
	case keymap.DeleteSelected:
		_, _, _, file := u.treeFiles()
		_, scratch := u.scratchSelPath()
		return file || scratch || len(u.SelectedWorktrees()) > 0
	}
	return false
}

func (u *UI) selectionWhy(a keymap.Action) string {
	switch a {
	case keymap.AgentSleep, keymap.AgentWake, keymap.MarkAgentUnread:
	default:
		return ""
	}
	sel := u.agentsActedOn()
	if len(sel) == 0 {
		return NoAgentInView
	}
	if a == keymap.AgentSleep {
		for _, ag := range sel {
			if why := u.state.SleepRefused(ag.PaneID); why != "" {
				return why
			}
		}
	}
	one, all := u.AgentTitle(&sel[0]), true
	can := func(ag core.Agent) bool { return ag.Asleep }
	is, are := " is awake already", " are awake already"
	switch a {
	case keymap.AgentSleep:
		can = func(ag core.Agent) bool { return !ag.Asleep }
		is, are = " is asleep already", " are asleep already"
	case keymap.MarkAgentUnread:
		can = func(ag core.Agent) bool { return ag.Status == core.Idle }
		is, are = uiview.NotIdleWhy, " aren't idle: only an idle agent is marked as unread"
	}
	for _, ag := range sel {
		all = all && !can(ag)
	}
	switch {
	case !all:
		return ""
	case len(sel) > 1:
		return fmt.Sprintf("The %d agents selected%s", len(sel), are)
	}
	return one + is
}

func (u *UI) diffToShow(wt core.Worktree) core.Command {
	if v := u.Review(); shipview.InReview(u.focusArea) && v.TreeShown() {
		if p := v.Src.Selected(wt); p != "" {
			return v.Src.SelectCmd(wt.ID, p, true)
		}
		return nil
	}
	if p := wt.Changes.Selected; p != "" {
		return core.SelectChange{WorktreeID: wt.ID, Path: p, Open: true}
	}
	return nil
}

func (u *UI) agentsActedOn() []core.Agent {
	if sel := u.SelectedAgents(); len(sel) > 0 {
		return sel
	}
	if ag, _, ok := u.ActiveAgent(); ok {
		return []core.Agent{ag}
	}
	return nil
}

func (u *UI) pressOf(a keymap.Action, t actionTarget) (run func(), no core.Notice, its bool) {
	its = true
	switch a {
	case keymap.PRToDraft, keymap.PRReady:
		run, no = u.DraftKey(a == keymap.PRReady)
	case keymap.PRClose, keymap.PRReopen:
		run, no = u.CloseKey(a == keymap.PRReopen)
	case keymap.PREdit:
		run, no = u.EditKey()
	case keymap.PRRerunFailed:
		run, no = u.RerunFailedKey()
	case keymap.PRRerequestReview:
		run, no = u.ReRequestKey()
	case keymap.IssueClose:
		run, no = u.IssueKey(core.IssueClose)
	case keymap.IssueReopen:
		run, no = u.IssueKey(core.IssueReopen)
	case keymap.IssueEdit:
		run, no = u.IssueKey(core.IssueEdit)
	case keymap.MoveToAccount:
		run, no = u.moveToAccountKey()
	case keymap.AgentFork:
		run, no = u.forkKey()
	case keymap.AgentMovePlace:
		run, no = u.moveKey()
	case keymap.AddToGit, keymap.KeepOnDisk, keymap.AddToGitignore, keymap.IgnoreForMe:
		run, no = u.commitGitKey(a, t.wt)
	case keymap.Update, keymap.PullBranch, keymap.MergeIntoBase, keymap.FetchMain:
		run, no = u.updateKey(a, t.sp, t.wt)
	case keymap.BringMainHere, keymap.UseMacMainThere:
		run, no = u.remEnvMainKey(a, t.sp, t.wt)
	case keymap.RemoveWhenMerged:
		run, no = u.removeWhenMergedKey(t.sp, t.wt)
	case keymap.ShipReword, keymap.ShipUndoCommit:
		run, no = u.ShipCommitKey(a == keymap.ShipUndoCommit)
	default:
		its = false
	}
	return run, no, its
}

func (u *UI) windowWhy(a keymap.Action, t actionTarget, modal string) (no core.Notice, its bool) {
	switch a {
	case keymap.TerminalZoomReset, keymap.DiffZoomReset, keymap.ZoomInterfaceReset:
		return core.Notice{Title: uiview.DefaultSizeWhy(u.state, a)}, true
	case keymap.ResizeMode, keymap.ResizeNarrower, keymap.ResizeWider:
		return u.resizeWhy(modal, a != keymap.ResizeMode), true
	case keymap.SecureKeyboardEntry:
		if u.NoSecureInput {
			return core.Notice{Title: "No Secure Keyboard Entry here", Body: secureinput.Why, Info: true}, true
		}
	case keymap.TurnOffSecureInput:
		if !u.state.SecureInput.Held {
			return u.noSecureInputToTurnOff(), true
		}
	case keymap.SetUpWithConcierge:
		return core.Notice{Title: u.conciergeStuckWhy()}, true
	case keymap.NewIssue:
		if u.issueRepo(t.wt.ID) == "" {
			return u.issueNotRead(t.wt.ID), true
		}
	}
	return core.Notice{}, false
}

func noTabIn(t actionTarget) string {
	return "No tab is open in " + t.sp.Name + " › " + t.wt.DisplayName()
}

func (u *UI) tabWhy(a keymap.Action, t actionTarget) string {
	switch a {
	case keymap.CloseTab, keymap.CloseTabNow, keymap.RenameTab:
		if !t.hasTab {
			return noTabIn(t)
		}
	case keymap.CloseAllTabs:
		if len(t.wt.Tabs) == 0 {
			return noTabIn(t)
		}
	case keymap.SplitPane, keymap.SplitRight, keymap.SplitDown, keymap.ClosePane:
		switch {
		case !t.hasTab:
			return noTabIn(t)
		case core.Splittable(t.tab.Active().Kind):
		case a == keymap.ClosePane:
			return "No agent's or shell's pane in front in " + uiview.NameOfTab(t.tab).In + ": close it with Close Tab"
		case len(t.tab.Panes) > 1:
			return "The pane in front in " + uiview.NameOfTab(t.tab).In + " can't be split: only an agent's or a shell's pane splits"
		default:
			return uiview.NameOfTab(t.tab).First + " can't be split: only an agent's or a shell's tab splits"
		}
	case keymap.SendPrefix:
		if u.prefixTerminal() == nil {
			return noTerminalInFront
		}
	case keymap.ContextMenu, keymap.ContextMenuKey:
		if _, _, row := u.menuOfKeyboard(); row || u.menuKeyOpens() {
			return ""
		}
		if _, tab := u.frontTabMenu(); !tab {
			return noMenuHere
		}
	case keymap.ToggleTerminal:
		for i := range t.wt.Tabs {
			tab := &t.wt.Tabs[i]
			if tab.Kind() != core.PaneShell {
				continue
			}
			if prev := u.main.previousTab; tab.ID == t.wt.ActiveTabID && (prev == "" || prev == tab.ID) {
				return uiview.NameOfTab(*tab).First + " is in front already, with no tab before it to go back to"
			}
			return ""
		}
	case keymap.ReopenClosedTab:
		if _, _, _, ok := u.state.LastClosed(); !ok && len(u.state.SetAsideNow(u.now)) == 0 {
			return nothingToReopen
		}
	case keymap.ForwardingPanel:
		switch {
		case u.popup.Kind == uiview.PopupForwards:
		case !t.hasTab:
			return noTabIn(t)
		default:
			return uiview.UpperFirst(u.ForwardsOff(t.tab.Active().ID))
		}
	}
	return ""
}

func (u *UI) terminalWhy(a keymap.Action) (why string, its bool) {
	_, hasTab := u.state.TerminalTabActive()
	switch a {
	case keymap.NewAgentTab:
		return noAgentsInTerminal, true
	case keymap.NewTab, keymap.NewShellTab:
		return "", true
	case keymap.CloseTab, keymap.CloseTabNow, keymap.CloseAllTabs, keymap.RenameTab, keymap.SplitPane, keymap.SplitRight, keymap.SplitDown, keymap.ClosePane:
		if !hasTab {
			why = noTabInTerminal
		}
		return why, true
	case keymap.ReopenClosedTab:
		if _, ok := u.closedInTerminal(); !ok {
			why = nothingToReopen + " in the Terminal window"
		}
		return why, true
	}
	return "", false
}

func (u *UI) agentWhy(a keymap.Action, t actionTarget) string {
	switch a {
	case keymap.AgentRestart, keymap.AgentRestartFresh, keymap.KillAgent, keymap.KillAgentNow, keymap.RenamePane, keymap.AgentsRestart:
		if _, _, ok := u.ActiveAgent(); !ok {
			return NoAgentInView
		}
	case keymap.AgentInfo, keymap.AgentInfoInEditor:
		if _, _, ok := u.agentToInform(a == keymap.AgentInfoInEditor); !ok {
			return NoAgentInView
		}
	case keymap.ShipAsk:
		ag, _, _ := u.ActiveAgent()
		return u.AskToShipWhy(t.wt, ag.ID)
	case keymap.NextBlocked, keymap.PreviousBlocked:
		if len(u.state.NeedsYou()) == 0 {
			return nothingNeedsYou
		}
	case keymap.ReviewProposal:
		return u.ReviewProposalWhy()
	case keymap.RemoveRemEnvServer:
		if h, ok := u.activeRemEnv(); ok {
			return u.remEnvServerWhy(h)
		}
	case keymap.UpdateRemEnv, keymap.ChangeRemEnvFolder:
		if h, ok := u.activeRemEnv(); ok {
			return u.remEnvAwayWhy(h)
		}
	}
	return ""
}

func (u *UI) worktreeWhy(a keymap.Action, t actionTarget) string {
	switch a {
	case keymap.MoveChanges:
		if t.wt.Removing {
			return beingRemoved(t.wt)
		}
	case keymap.RemoveWorktree:
		return u.removeWorktreeWhy(t.sp, t.wt)
	case keymap.DeleteSelected:
		switch {
		case u.SpacesSelFile == windowview.ScratchesSel:
			return "No scratch file selected: Scratches has no Delete of its own"
		case u.SpacesSelWorktree && t.hasWt:
			return u.removeWorktreeWhy(t.sp, t.wt)
		}
	case keymap.RenameWorktree:
		if sp, ok := u.state.SpaceOfWorktree(t.wt.ID); ok {
			return renameWorktreeWhy(sp, t.wt)
		}
	case keymap.RunToggle:
		if sp, _ := u.state.SpaceOfWorktree(t.wt.ID); sp.Run != "" {
			break
		}
		if _, running := u.runOf(t.wt); !running {
			return uiview.UpperFirst(core.NoRunCommand)
		}
	case keymap.CommitNow, keymap.CommitAndPush:
		return u.commitWhy(t.wt)
	case keymap.OpenConversation:
		return u.OpenConversationWhy(t.wt)
	case keymap.OpenOnGitHub:
		return u.OpenOnGitHubWhy(t.wt)
	case keymap.SendPRToAgent:
		return u.SendPRWhy(t.wt)
	case keymap.SendBatch, keymap.ShowBatch, keymap.DiscardBatch:
		if u.state.BatchCount(t.wt.ID) == 0 {
			return noNotesInBatch
		}
	}
	return ""
}

func (u *UI) commitWhy(wt core.Worktree) string {
	why := u.CommitFormWhy(wt)
	if unsaved, kept := u.UnsavedFile(wt.ID); unsaved != "" && !kept && why != shipview.CommitRunning {
		return ""
	}
	if why == shipview.WriteMessageFirst && u.docks.shown(uiview.TwCommit) {
		return ""
	}
	return why
}

func (u *UI) filesWhy(a keymap.Action, t actionTarget) string {
	switch a {
	case keymap.RollbackSelected:
		if len(u.SelectedCommitFiles(t.wt)) == 0 {
			return shipview.NoFileInCommit
		}
	case keymap.DeleteFiles:
		files := u.commitFilesToDelete(t.wt)
		switch {
		case len(files) == 0:
			return shipview.NoFileInCommit
		case len(shipview.OnDisk(files)) == 0:
			return "What is selected in the Commit tree is deleted already"
		}
	case keymap.DeleteBranchFiles:
		v := u.Review()
		if !v.TreeShown() || len(v.SelectedFiles(t.wt)) == 0 {
			return noFileInBranch
		}
		return u.deleteTreeFilesWhy(t.wt.ID, v.SelectedFiles(t.wt))
	case keymap.ToggleTicked:
		return u.ToggleTickWhy()
	case keymap.ShowDiff:
		if u.diffToShow(t.wt) == nil {
			return noFileInChanges
		}
	case keymap.MarkReviewed:
		return u.MarkReviewedWhy(t.wt)
	case keymap.ExpandAll, keymap.CollapseAll:
		return u.foldWhy(t)
	case keymap.CopyTreeFiles, keymap.CutTreeFiles, keymap.DuplicateTreeFiles, keymap.RenameFile, keymap.DeleteTreeFiles, keymap.TrashTreeFiles:
		if _, _, _, ok := u.treeFiles(); !ok {
			return noFileInTrees
		}
	case keymap.NewInTree:
		if _, _, _, ok := u.newTarget(); !ok {
			return u.treeWhy()
		}
	case keymap.PasteFiles, keymap.MoveHere:
		if _, _, ok := u.pasteTarget(); !ok {
			return u.treeWhy()
		}
	}
	return ""
}

func (u *UI) treeWhy() string {
	if u.focusArea == uiview.AreaFiles || u.focusArea == uiview.AreaSpaces {
		return noFileInTrees
	}
	return notInTrees
}

func (u *UI) foldWhy(t actionTarget) string {
	switch {
	case u.focusArea == uiview.AreaSpaces:
	case u.focusArea == uiview.AreaAgents:
		if !u.state.Sidebar.AgentsGrouped {
			return "The Agents list has no groups to fold"
		}
	case shipview.InReview(u.focusArea) && u.Review().TreeShown():
	case t.hasWt && u.docks.shown(uiview.TwCommit) && u.Commit.Folds():
	case t.hasWt && u.focusArea == uiview.AreaCommit:
		return "The Commit tree has no folders to fold"
	default:
		return notInFolds
	}
	return ""
}

func (u *UI) removeWorktreeWhy(sp core.Space, wt core.Worktree) string {
	why := ""
	switch {
	case wt.Removing:
		why = core.RemovingAlready
	case len(sp.Worktrees) == 1:
		why = core.MainCheckoutStays
	case u.state.RemEnvGone(wt):
	case wt.Gone:
		why = core.GoneRemoval
	case sp.Worktrees[0].ID == wt.ID:
		why = core.MainCheckoutStays
	default:
		return cmp.Or(u.state.MoveHolds(wt.ID), u.state.PlaceSilentWhy(wt.ID))
	}
	return uiview.UpperFirst(why)
}

func renameWorktreeWhy(sp core.Space, wt core.Worktree) string {
	switch {
	case wt.Removing:
		return beingRemoved(wt)
	case wt.Gone:
		return wt.DisplayName() + " was removed outside bento: it leaves when its tabs close"
	}
	return uiview.UpperFirst(core.RenameWorktreeOff(sp, wt))
}
