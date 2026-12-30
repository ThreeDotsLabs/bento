package keymap

import (
	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/forward"
)

const KeyTipsLine = "After you do something by hand five times, bento shows its shortcut."

const (
	NewSpace                Action = "space.new"
	SelectSpace1            Action = "space.select.1"
	SelectSpace2            Action = "space.select.2"
	SelectSpace3            Action = "space.select.3"
	SelectSpace4            Action = "space.select.4"
	SelectSpace5            Action = "space.select.5"
	SelectSpace6            Action = "space.select.6"
	SelectSpace7            Action = "space.select.7"
	SelectSpace8            Action = "space.select.8"
	SelectSpace9            Action = "space.select.9"
	NextSpace               Action = "space.next"
	PreviousSpace           Action = "space.previous"
	RenameSpace             Action = "space.rename"
	MoveSpaceUp             Action = "space.moveUp"
	MoveSpaceDown           Action = "space.moveDown"
	SpaceSettings           Action = "space.settings"
	SpaceSettingsInSpaces   Action = "space.settingsInSpaces"
	DeleteSelected          Action = "spaces.delete"
	NewWorktree             Action = "worktree.new"
	StartWork               Action = "work.start"
	OpenLink                Action = "work.openLink"
	MoveChanges             Action = "worktree.moveChanges"
	RenameWorktree          Action = "worktree.rename"
	RemoveWorktree          Action = "worktree.remove"
	CopyWorktreePath        Action = "worktree.copyPath"
	RunToggle               Action = "worktree.run"
	NewTab                  Action = "tab.new"
	NewAgentTab             Action = "tab.newAgent"
	NewShellTab             Action = "tab.newShell"
	CloseTab                Action = "tab.close"
	CloseTabNow             Action = "tab.closeNow"
	ReopenClosedTab         Action = "tab.reopen"
	UndoClose               Action = "tab.undoClose"
	CloseAllTabs            Action = "tab.closeAll"
	NextTab                 Action = "tab.next"
	PreviousTab             Action = "tab.previous"
	SelectTab1              Action = "tab.select.1"
	SelectTab2              Action = "tab.select.2"
	SelectTab3              Action = "tab.select.3"
	SelectTab4              Action = "tab.select.4"
	SelectTab5              Action = "tab.select.5"
	SelectTab6              Action = "tab.select.6"
	SelectTab7              Action = "tab.select.7"
	SelectTab8              Action = "tab.select.8"
	SelectTab9              Action = "tab.select.9"
	RenameTab               Action = "tab.rename"
	MoveTabLeft             Action = "tab.moveLeft"
	MoveTabRight            Action = "tab.moveRight"
	KillAgent               Action = "agent.kill"
	KillAgentNow            Action = "agent.killNow"
	RenamePane              Action = "agent.rename"
	CopyAgentPath           Action = "agent.copyPath"
	MarkAgentUnread         Action = "agent.markUnread"
	AgentSleep              Action = "agent.sleep"
	AgentWake               Action = "agent.wake"
	AgentInfo               Action = "agent.info"
	AgentInfoInEditor       Action = "agent.info.editor"
	AgentRestart            Action = "agent.restart"
	AgentsRestart           Action = "agents.restart"
	AgentRestartFresh       Action = "agent.restartFresh"
	EngineStart             Action = "engine.start"
	EngineDontStart         Action = "engine.dontStart"
	EngineOpen              Action = "engine.open"
	EngineInterruptAll      Action = "engine.interruptAll"
	EngineRestart           Action = "engine.restart"
	RemEnvTryAgain          Action = "remenv.tryAgain"
	AgentFork               Action = "agent.fork"
	AgentMovePlace          Action = "agent.movePlace"
	FilterAgents            Action = "agents.filter"
	NextBlocked             Action = "agent.nextBlocked"
	PreviousBlocked         Action = "agent.previousBlocked"
	ToggleSpaces            Action = "tw.spaces"
	ToggleAgents            Action = "tw.agents"
	ToggleFiles             Action = "tw.files"
	ToggleCompose           Action = "tw.compose"
	ToggleTerminal          Action = "tw.terminal"
	ToggleTerminalWindow    Action = "tw.terminalWindow"
	ToggleFind              Action = "tw.find"
	FocusPane               Action = "tw.pane"
	HideActiveTool          Action = "tw.hideActive"
	HideAllTools            Action = "tw.hideAll"
	ResizeMode              Action = "tw.resize"
	ResizeNarrower          Action = "tw.resizeNarrower"
	ResizeWider             Action = "tw.resizeWider"
	Switcher                Action = "nav.switcher"
	SwitcherBack            Action = "nav.switcherBack"
	RecentTabs              Action = "nav.recent"
	ToggleOverview          Action = "nav.overview"
	OverviewStepIn          Action = "overview.stepIn"
	OverviewStepOut         Action = "overview.stepOut"
	OverviewPutDown         Action = "overview.putCardsDown"
	OverviewOpenTab         Action = "overview.openTab"
	OverviewHide            Action = "overview.hide"
	OverviewClose           Action = "overview.close"
	OverviewNext            Action = "overview.next"
	OverviewPrevious        Action = "overview.previous"
	OverviewFilter          Action = "overview.filter"
	OverviewZoomIn          Action = "overview.zoomIn"
	OverviewZoomOut         Action = "overview.zoomOut"
	OverviewZoomReset       Action = "overview.zoomReset"
	OverviewNextKey         Action = "overview.nextAlt"
	OverviewPreviousKey     Action = "overview.previousAlt"
	OverviewNextPrefix      Action = "overview.nextPrefix"
	OverviewPreviousPrefix  Action = "overview.previousPrefix"
	OverviewDone            Action = "overview.done"
	OverviewDoneAll         Action = "overview.doneAll"
	OverviewResumeAll       Action = "overview.resumeAll"
	OverviewQuickLook       Action = "overview.quickLook"
	OverviewRecent          Action = "overview.recent"
	OverviewUndo            Action = "overview.undo"
	OverviewBringForward    Action = "overview.bringForward"
	OverviewQuiet           Action = "overview.quiet"
	OverviewPin             Action = "overview.pin"
	OverviewMoveLeft        Action = "overview.moveLeft"
	OverviewMoveRight       Action = "overview.moveRight"
	OverviewLarger          Action = "overview.larger"
	OverviewSmaller         Action = "overview.smaller"
	OverviewKeep            Action = "overview.keep"
	OverviewLater           Action = "overview.later"
	OverviewView            Action = "overview.view"
	NotificationHistory     Action = "nav.notifications"
	MuteNotifications       Action = "nav.mute-notifications"
	DismissAllNotifications Action = "nav.dismiss-all-notifications"
	BalloonKeys             Action = "nav.balloon-keys"
	ContextMenu             Action = "nav.context-menu"
	ContextMenuKey          Action = "nav.context-menu-key"
	ShowCPUUse              Action = "nav.cpu-use"
	Sandboxes               Action = "nav.sandboxes"
	ShowRemEnvs             Action = "nav.remote-environments"
	ShowRemovedWorktrees    Action = "nav.removed-worktrees"
	AddRemEnv               Action = "remote-environments.add"
	RemoveRemEnv            Action = "remote-environments.remove"
	UpdateRemEnv            Action = "remote-environments.update"
	UpdateRemEnvs           Action = "remote-environments.update-all"
	ChangeRemEnvFolder      Action = "remote-environments.folder"
	RemoveRemEnvServer      Action = "remote-environments.remove-server"
	ShowRemEnvConversations Action = "remote-environments.conversations"
	SearchEverywhere        Action = "nav.searchEverywhere"
	FindAction              Action = "nav.findAction"
	KeyboardShortcuts       Action = "nav.keyboardShortcuts"
	KeyboardShortcutsKey    Action = "nav.keyboardShortcutsKey"
	ForwardingPanel         Action = "nav.forwarding"
	ShareFeedback           Action = "help.shareFeedback"
	WhatsNew                Action = "help.whatsNew"
	BentoDocs               Action = "help.bentoDocs"
	InstallBentoCommand     Action = "help.installBentoCommand"
	WriteFeedbackOnGitHub   Action = "help.writeFeedbackOnGitHub"
	Settings                Action = "nav.settings"
	CycleAppearance         Action = "view.cycleAppearance"
	KeepComputerAwake       Action = "view.keepComputerAwake"
	SecureKeyboardEntry     Action = "view.secureKeyboardEntry"
	TurnOffSecureInput      Action = "view.turnOffSecureInput"
	TerminalCopy            Action = "term.copy"
	TerminalPaste           Action = "term.paste"
	TerminalSelAll          Action = "term.selectAll"
	TerminalClear           Action = "term.clear"
	TerminalFind            Action = "term.find"
	TerminalRerun           Action = "term.rerun"
	PromptKeys              Action = "prompt.keys"
	TerminalPageUp          Action = "term.scrollPageUp"
	TerminalPageDown        Action = "term.scrollPageDown"
	TerminalToTop           Action = "term.scrollTop"
	TerminalToBottom        Action = "term.scrollBottom"
	EditCopy                Action = "page.copy"
	EditSelectAll           Action = "page.selectAll"
	FindInPage              Action = "page.find"
	FilterFiles             Action = "tree.filter"
	SelectOpenedFile        Action = "tree.selectOpened"
	PasteFiles              Action = "tree.paste"
	RenameFile              Action = "tree.rename"
	NewInTree               Action = "tree.new"
	DeleteTreeFiles         Action = "tree.delete"
	TrashTreeFiles          Action = "tree.trash"
	CopyTreeFiles           Action = "tree.copy"
	CutTreeFiles            Action = "tree.cut"
	MoveHere                Action = "tree.moveHere"
	DuplicateTreeFiles      Action = "tree.duplicate"
	TerminalZoomIn          Action = "term.zoomIn"
	TerminalZoomOut         Action = "term.zoomOut"
	TerminalZoomReset       Action = "term.zoomReset"
	ZoomInterfaceIn         Action = "window.zoomIn"
	ZoomInterfaceOut        Action = "window.zoomOut"
	ZoomInterfaceReset      Action = "window.zoomReset"
	ToggleCommit            Action = "tw.commit"
	Commit                  Action = "commit.commit"
	CommitNow               Action = "commit.now"
	CommitAndPush           Action = "commit.andPush"
	ShipApprove             Action = "ship.approve"
	ShipSendBack            Action = "ship.sendBack"
	ShipSendBackNote        Action = "ship.sendBackNote"
	ShipView                Action = "ship.view"
	ShipNextStep            Action = "ship.nextStep"
	ShipPreviousStep        Action = "ship.previousStep"
	ShipStart               Action = "ship.start"
	ShipAsk                 Action = "ship.ask"
	ShipShow                Action = "ship.show"
	Push                    Action = "commit.push"
	ShowDiff                Action = "commit.showDiff"
	RollbackSelected        Action = "commit.rollback"
	DeleteFiles             Action = "commit.delete"
	DeleteBranchFiles       Action = "branch.delete"
	ToggleTicked            Action = "commit.toggle"
	ExpandAll               Action = "commit.expandAll"
	CollapseAll             Action = "commit.collapseAll"
	RefreshChanges          Action = "commit.refresh"
	NextChange              Action = "diff.nextChange"
	PreviousChange          Action = "diff.previousChange"
	NextFile                Action = "diff.nextFile"
	PreviousFile            Action = "diff.previousFile"
	ToggleUnified           Action = "diff.unified"
	NextUnseen              Action = "diff.nextUnseen"
	PreviousUnseen          Action = "diff.previousUnseen"
	DiffExpandAll           Action = "diff.expandAll"
	CommentOnLines          Action = "diff.comment"
	DiffRevert              Action = "diff.revert"
	AgentBeside             Action = "diff.beside"
	Outbox                  Action = "review.outbox"
	MarkReviewed            Action = "review.markReviewed"
	SendBatch               Action = "review.sendBatch"
	ShowBatch               Action = "review.showBatch"
	DiscardBatch            Action = "review.discardBatch"
	TogglePullRequests      Action = "tw.pulls"
	ToggleBranch            Action = "tw.branch"
	BranchChanges           Action = "tw.branchChanges"
	BranchHistory           Action = "tw.branchHistory"
	CreatePullRequest       Action = "pr.create"
	RefreshPulls            Action = "pr.refresh"
	OpenOnGitHub            Action = "pr.openOnGitHub"
	OpenConversation        Action = "pr.openConversation"
	SendPRToAgent           Action = "pr.sendToAgent"
	CompareCommits          Action = "diff.compareCommits"
	ShowAllCommits          Action = "diff.showAllCommits"
	DiffZoomIn              Action = "diff.zoomIn"
	DiffZoomOut             Action = "diff.zoomOut"
	DiffZoomReset           Action = "diff.zoomReset"
	DiffSoftWrap            Action = "diff.softWrap"
	ToggleConcierge         Action = "tw.concierge"
	AskConcierge            Action = "concierge.ask"
	ReviewProposal          Action = "concierge.reviewProposal"
	SetUpWithConcierge      Action = "concierge.setUp"
	StarBento               Action = "help.starBento"

	GotoFile             Action = "editor.gotoFile"
	FindInFiles          Action = "editor.findInFiles"
	NewScratch           Action = "editor.newScratch"
	EditorSave           Action = "editor.save"
	EditorGotoLine       Action = "editor.gotoLine"
	EditorReplace        Action = "editor.replace"
	EditorFindNext       Action = "editor.findNext"
	EditorFindPrev       Action = "editor.findPrevious"
	EditorDuplicate      Action = "editor.duplicate"
	EditorDeleteLine     Action = "editor.deleteLine"
	EditorMoveLineUp     Action = "editor.moveLineUp"
	EditorMoveLineDown   Action = "editor.moveLineDown"
	EditorMoveStmtUp     Action = "editor.moveStatementUp"
	EditorMoveStmtDown   Action = "editor.moveStatementDown"
	EditorComment        Action = "editor.comment"
	EditorExtendSel      Action = "editor.extendSelection"
	EditorShrinkSel      Action = "editor.shrinkSelection"
	EditorSelectNext     Action = "editor.selectNextOccurrence"
	EditorUnselectLast   Action = "editor.unselectOccurrence"
	EditorSelectAllOcc   Action = "editor.selectAllOccurrences"
	EditorCloneCaretUp   Action = "editor.cloneCaretAbove"
	EditorCloneCaretDown Action = "editor.cloneCaretBelow"
	EditorDeclaration    Action = "editor.gotoDeclaration"
	EditorImplementation Action = "editor.gotoImplementation"
	EditorUsages         Action = "editor.findUsages"
	EditorUsagesInFile   Action = "editor.usagesInFile"
	EditorGotoSymbol     Action = "editor.gotoSymbol"
	EditorCommentLines   Action = "editor.commentOnLines"
	EditorReformat       Action = "editor.reformatCode"
	EditorShowDocs       Action = "editor.quickDocumentation"
	EditorReformatFile   Action = "editor.reformatFile"
	EditorRollbackLines  Action = "editor.rollbackLines"
	EditorNextChange     Action = "editor.nextChange"
	EditorAnnotate       Action = "editor.annotate"
	EditorPrevChange     Action = "editor.previousChange"
	EditorZoomIn         Action = "editor.zoomIn"
	EditorZoomOut        Action = "editor.zoomOut"
	EditorZoomReset      Action = "editor.zoomReset"
	EditorSoftWrap       Action = "editor.softWrap"
	EditorToggleRendered Action = "editor.toggleRendered"
	EditorToggleVim      Action = "editor.toggleVim"
	ServerLog            Action = "editor.serverLog"
	CodeProblems         Action = "editor.problems"
	EditorVimKeys        Action = "editor.vimKeys"
	EditorPinTab         Action = "editor.pinTab"
	MarkdownBold         Action = "markdown.bold"
	MarkdownItalic       Action = "markdown.italic"
	MarkdownStrike       Action = "markdown.strikethrough"
	MarkdownCode         Action = "markdown.code"
	MarkdownLink         Action = "markdown.link"
	MarkdownTask         Action = "markdown.task"
	MarkdownCopyPlain    Action = "markdown.copyPlain"
	Prefix               Action = "keys.prefix"
	LastPane             Action = "nav.lastPane"
	NavigateBack         Action = "nav.back"
	NavigateForward      Action = "nav.forward"
	SendPrefix           Action = "term.sendPrefix"
	SplitRight           Action = "pane.splitRight"
	SplitDown            Action = "pane.splitDown"
	SplitPane            Action = "pane.split"
	FocusLeft            Action = "pane.focusLeft"
	FocusRight           Action = "pane.focusRight"
	FocusUp              Action = "pane.focusUp"
	FocusDown            Action = "pane.focusDown"
	NextPane             Action = "pane.next"
	ClosePane            Action = "pane.close"
	ZoomPane             Action = "pane.zoom"
	OpenUsage            Action = "usage.open"
	StartBudgetWhile     Action = "usage.startWhile"
	EndBudgetWhile       Action = "usage.endWhile"

	PRToDraft         Action = "pr.toDraft"
	PRReady           Action = "pr.ready"
	AddToGit          Action = "commit.addToGit"
	KeepOnDisk        Action = "commit.keepOnDisk"
	AddToGitignore    Action = "commit.addToGitignore"
	IgnoreForMe       Action = "commit.ignoreForMe"
	Update            Action = "worktree.update"
	PullBranch        Action = "worktree.pullBranch"
	MergeIntoBase     Action = "worktree.fastForwardBase"
	FetchMain         Action = "worktree.fetchMain"
	BringMainHere     Action = "worktree.bringMainHere"
	UseMacMainThere   Action = "worktree.useMacMainThere"
	ShipReword        Action = "ship.reword"
	ShipUndoCommit    Action = "ship.undoCommit"
	RemoveWhenMerged  Action = "worktree.removeWhenMerged"
	PRRerequestReview Action = "pr.rerequestReview"
	PRClose           Action = "pr.close"
	PRReopen          Action = "pr.reopen"
	PREdit            Action = "pr.edit"
	PRRerunFailed     Action = "pr.rerunFailedJobs"
	RunWorkflow       Action = "github.runWorkflow"
	HideChangedLines  Action = "pr.hideChangedLines"
	ShowChangedLines  Action = "pr.showChangedLines"
	NewIssue          Action = "github.newIssue"
	IssueClose        Action = "issue.close"
	IssueReopen       Action = "issue.reopen"
	IssueEdit         Action = "issue.edit"
	MoveToAccount     Action = "agent.moveToAccount"
	AddRemote         Action = "space.addRemote"
)

var SelectSpaceActions = []Action{
	SelectSpace1, SelectSpace2, SelectSpace3, SelectSpace4, SelectSpace5,
	SelectSpace6, SelectSpace7, SelectSpace8, SelectSpace9,
}

var SelectTabActions = []Action{
	SelectTab1, SelectTab2, SelectTab3, SelectTab4, SelectTab5,
	SelectTab6, SelectTab7, SelectTab8, SelectTab9,
}

var Actions = []Info{
	{Prefix, "Prefix Key", "Prefix", Global},

	{NewSpace, "New Space…", "Spaces", Global},
	{SelectSpace1, "Select Space 1", "Spaces", Global},
	{SelectSpace2, "Select Space 2", "Spaces", Global},
	{SelectSpace3, "Select Space 3", "Spaces", Global},
	{SelectSpace4, "Select Space 4", "Spaces", Global},
	{SelectSpace5, "Select Space 5", "Spaces", Global},
	{SelectSpace6, "Select Space 6", "Spaces", Global},
	{SelectSpace7, "Select Space 7", "Spaces", Global},
	{SelectSpace8, "Select Space 8", "Spaces", Global},
	{SelectSpace9, "Select Space 9", "Spaces", Global},
	{NextSpace, "Next Space", "Spaces", Global},
	{PreviousSpace, "Previous Space", "Spaces", Global},
	{RenameSpace, "Rename Space", "Spaces", Spaces},
	{MoveSpaceUp, "Move Space Up", "Spaces", Spaces},
	{MoveSpaceDown, "Move Space Down", "Spaces", Spaces},
	{SpaceSettings, "Space Settings…", "Spaces", Global},
	{SpaceSettingsInSpaces, "Space Settings… (Spaces Window)", "Spaces", Spaces},
	{AddRemote, "Add Remote…", "Spaces", Global},
	{DeleteSelected, "Delete Selected (Close Space / Remove Worktree)…", "Spaces", Spaces},

	{NewWorktree, "New Worktree…", "Worktrees", Global},
	{StartWork, "Start Work from a Link…", "Worktrees", Global},
	{OpenLink, "Open a Link in bento…", "Worktrees", Global},
	{RemoveWorktree, "Remove Worktree…", "Worktrees", Spaces},
	{RenameWorktree, "Rename Worktree", "Worktrees", Worktrees},
	{MoveChanges, "Move Changes to New Worktree…", "Worktrees", Global},
	{CopyWorktreePath, "Copy Path", "Worktrees", Spaces},
	{RunToggle, "Run / Stop", "Worktrees", Global},
	{Update, "Update from Main", "Worktrees", Global},
	{PullBranch, "Pull the Branch from origin", "Worktrees", Global},
	{MergeIntoBase, "Merge the Branch into Main", "Worktrees", Global},
	{FetchMain, "Fetch Main from origin", "Worktrees", Global},
	{BringMainHere, "Bring Main from the Remote Environment to This Mac", "Worktrees", Global},
	{UseMacMainThere, "Use This Mac's Main on the Remote Environment", "Worktrees", Global},
	{RemoveWhenMerged, "Remove When Merged", "Worktrees", Global},

	{NewTab, "New Tab…", "Tabs", Global},
	{NewAgentTab, "New Agent Tab", "Tabs", Global},
	{NewShellTab, "New Shell Tab", "Tabs", Global},
	{CloseTab, "Close Tab", "Tabs", Global},
	{CloseTabNow, "Close Tab Now", "Tabs", Global},
	{ReopenClosedTab, "Reopen Closed Tab", "Tabs", Global},
	{UndoClose, "Undo from the Balloon", "Tabs", Global},
	{CloseAllTabs, "Close All Tabs", "Tabs", Global},
	{NextTab, "Next Tab", "Tabs", Global},
	{PreviousTab, "Previous Tab", "Tabs", Global},
	{SelectTab1, "Select Tab 1", "Tabs", Global},
	{SelectTab2, "Select Tab 2", "Tabs", Global},
	{SelectTab3, "Select Tab 3", "Tabs", Global},
	{SelectTab4, "Select Tab 4", "Tabs", Global},
	{SelectTab5, "Select Tab 5", "Tabs", Global},
	{SelectTab6, "Select Tab 6", "Tabs", Global},
	{SelectTab7, "Select Tab 7", "Tabs", Global},
	{SelectTab8, "Select Tab 8", "Tabs", Global},
	{SelectTab9, "Select Tab 9", "Tabs", Global},
	{RenameTab, "Rename Tab", "Tabs", Pane},
	{MoveTabLeft, "Move Tab Left", "Tabs", Pane},
	{MoveTabRight, "Move Tab Right", "Tabs", Pane},

	{KillAgent, "Close Agent", "Agents", Agents},
	{KillAgentNow, "Close Agent Now", "Agents", Agents},
	{RenamePane, "Rename Agent", "Agents", Agents},
	{CopyAgentPath, "Copy Path", "Agents", Agents},
	{MarkAgentUnread, "Mark as Unread", "Agents", Agents},
	{AgentSleep, "Put Agent to Sleep", "Agents", Agents},
	{AgentWake, "Wake Up Agent", "Agents", Agents},
	{MoveToAccount, "Move to Account…", "Agents", Global},
	{AgentInfo, "Get Info on This Agent", "Agents", Pane},
	{AgentInfoInEditor, "Get Info on This Worktree's Agent", "Agents", Editor},
	{AgentRestart, "Restart Agent", "Agents", Pane},
	{AgentsRestart, "Restart Selected Agents", "Agents", Agents},
	{AgentRestartFresh, "Restart Agent in a New Conversation", "Agents", Pane},
	{AgentFork, "Fork Conversation", "Agents", Global},
	{EngineStart, "Start the Docker Engine That Stopped", "Agents", Global},
	{EngineDontStart, "Don't Start the Docker Engine That Stopped", "Agents", Global},
	{EngineOpen, "Open the Docker Engine That Didn't Start", "Agents", Global},
	{EngineInterruptAll, "Interrupt the Agents That Went On", "Agents", Global},
	{EngineRestart, "Restart the Docker Engine That Doesn't Answer…", "Agents", Global},
	{RemEnvTryAgain, "Try the Remote Environment Not Reached Again", "Agents", Global},
	{AgentMovePlace, "Move Agent to Another Place…", "Agents", Global},
	{FilterAgents, "Filter Agents", "Agents", Agents},
	{NextBlocked, "Next That Needs You", "Agents", Global},
	{PreviousBlocked, "Previous That Needs You", "Agents", Global},

	{ToggleSpaces, "Spaces Tool Window", "Tool Windows", Global},
	{ToggleAgents, "Agents Tool Window", "Tool Windows", Global},
	{ToggleFiles, "Worktree Tool Window", "Tool Windows", Global},
	{ToggleCompose, "Compose Tool Window", "Tool Windows", Global},
	{ToggleTerminalWindow, "Terminal Tool Window", "Tool Windows", Global},
	{ToggleFind, "Find Tool Window", "Tool Windows", Global},
	{ToggleBranch, "Branch Tool Window", "Tool Windows", Global},
	{BranchChanges, "Branch Changes", "Tool Windows", Global},
	{BranchHistory, "Branch History", "Tool Windows", Global},
	{ToggleTerminal, "Shell Tab of This Worktree", "Tool Windows", Global},
	{FocusPane, "Focus Active Pane", "Tool Windows", Global},
	{HideActiveTool, "Hide Active Tool Window", "Tool Windows", Global},
	{HideAllTools, "Hide All Tool Windows", "Tool Windows", Global},
	{ResizeMode, "Resize…", "Tool Windows", Global},
	{ResizeNarrower, "Resize Narrower", "Tool Windows", Global},
	{ResizeWider, "Resize Wider", "Tool Windows", Global},

	{OpenUsage, "Open Usage", "Usage", Global},
	{StartBudgetWhile, "Budget for a While…", "Usage", Global},
	{EndBudgetWhile, "End the Budget for a While", "Usage", Global},

	{NavigateBack, "Back", "Navigation", Global},
	{NavigateForward, "Forward", "Navigation", Global},
	{Switcher, "Switcher", "Navigation", Global},
	{SwitcherBack, "Switcher Backward", "Navigation", Global},
	{RecentTabs, "Recent Tabs", "Navigation", Global},
	{ToggleOverview, "Overview", "Navigation", Global},
	{OverviewStepIn, "Open the Card", "Overview", Overview},
	{OverviewStepOut, "Back to Board", "Overview", Overview},
	{OverviewPutDown, "Put the Cards Down", "Overview", Overview},
	{OverviewOpenTab, "Open Its Tab", "Overview", Overview},
	{OverviewHide, "Hide or Show on the Board", "Overview", Overview},
	{OverviewClose, "Close", "Overview", Overview},
	{OverviewNext, "Next Card", "Overview", Overview},
	{OverviewPrevious, "Previous Card", "Overview", Overview},
	{OverviewNextPrefix, "Next Card (Prefix)", "Overview", Overview},
	{OverviewPreviousPrefix, "Previous Card (Prefix)", "Overview", Overview},
	{OverviewDone, "Done", "Overview", Overview},
	{OverviewDoneAll, "Done With All Finished", "Overview", Overview},
	{OverviewResumeAll, "Resume All", "Overview", Overview},
	{OverviewQuickLook, "Quick Look", "Overview", Overview},
	{OverviewPin, "Pin or Unpin the Balloon", "Overview", Overview},
	{OverviewRecent, "Recent", "Overview", Overview},
	{OverviewUndo, "Undo", "Overview", Overview},
	{OverviewFilter, "Find", "Overview", Overview},
	{OverviewZoomIn, "Zoom In", "Overview", Overview},
	{OverviewZoomOut, "Zoom Out", "Overview", Overview},
	{OverviewZoomReset, "Actual Size", "Overview", Overview},
	{OverviewView, "Next View of the Card (Steps, Files, Terminal)", "Overview", Overview},
	{NotificationHistory, "Notifications", "Navigation", Global},
	{MuteNotifications, "Mute Notifications for 1 Hour / Unmute", "Navigation", Global},
	{DismissAllNotifications, "Dismiss All Notifications", "Navigation", Global},
	{BalloonKeys, "Go to the Newest Balloon", "Navigation", Global},
	{ContextMenu, "Show Context Menu", "Navigation", Global},
	{ContextMenuKey, "Show Context Menu (Menu Key)", "Navigation", Global},
	{ShowCPUUse, "Show CPU Use", "Navigation", Global},
	{Sandboxes, "Sandboxes", "Navigation", Global},
	{ShowRemEnvs, "Remote Environments", "Navigation", Global},
	{ShowRemovedWorktrees, "Removed Worktrees…", "Navigation", Global},
	{AddRemEnv, "Add a Remote Environment…", "Remote Environments", Global},
	{RemoveRemEnv, "Remove This Remote Environment from Bento…", "Remote Environments", Global},
	{UpdateRemEnv, "Update bento's Server in This Remote Environment…", "Remote Environments", Global},
	{UpdateRemEnvs, "Update bento's Server in Every Remote Environment…", "Remote Environments", Global},
	{ChangeRemEnvFolder, "Change This Remote Environment's Folder for Source Code…", "Remote Environments", Global},
	{RemoveRemEnvServer, "Remove bento's Server from This Remote Environment…", "Remote Environments", Global},
	{ShowRemEnvConversations, "Show This Remote Environment's Conversations…", "Remote Environments", Global},
	{LastPane, "Last Pane", "Navigation", Global},
	{SearchEverywhere, "Search Everywhere", "Navigation", Global},
	{FindAction, "Find Action", "Navigation", Global},
	{KeyboardShortcuts, "Keyboard Shortcuts", "Navigation", Global},
	{KeyboardShortcutsKey, "Keyboard Shortcuts (Second Key)", "Navigation", Global},
	{ForwardingPanel, forward.PanelName, "Navigation", Global},
	{ShareFeedback, "Share Feedback…", "Navigation", Global},
	{WhatsNew, "What's New", "Navigation", Global},
	{BentoDocs, "bento Docs", "Navigation", Global},
	{InstallBentoCommand, "Install the bento Command…", "Navigation", Global},
	{WriteFeedbackOnGitHub, "Write Feedback on GitHub", "Navigation", Global},
	{Settings, "Settings…", "Navigation", Global},
	{CycleAppearance, "Cycle Appearance", "Navigation", Global},
	{KeepComputerAwake, "Keep This Mac Awake While Agents Work", "Navigation", Global},
	{SecureKeyboardEntry, "Secure Keyboard Entry", "Navigation", Global},
	{TurnOffSecureInput, "Turn Off Secure Input Now", "Navigation", Global},

	{TerminalCopy, "Copy", "Terminal", Terminal},
	{TerminalPaste, "Paste", "Terminal", Terminal},
	{TerminalSelAll, "Select All", "Terminal", Terminal},
	{TerminalClear, "Clear Buffer", "Terminal", Terminal},
	{TerminalFind, "Find", "Terminal", Terminal},
	{TerminalRerun, "Press the Bar's Main Button", "Terminal", Terminal},
	{PromptKeys, "Answer the Permission Prompt with the Keyboard", "Terminal", Terminal},
	{TerminalPageUp, "Scroll Page Up", "Terminal", Terminal},
	{TerminalPageDown, "Scroll Page Down", "Terminal", Terminal},
	{TerminalToTop, "Scroll to Top", "Terminal", Terminal},
	{TerminalToBottom, "Scroll to Bottom", "Terminal", Terminal},
	{FindInPage, "Find", "Pane", Pane},
	{FilterFiles, "Filter Files", "File Trees", Trees},
	{SelectOpenedFile, "Select Opened File", "File Trees", Global},
	{NewInTree, "New…", "File Trees", Trees},
	{PasteFiles, "Paste", "File Trees", Trees},
	{RenameFile, "Rename", "File Trees", Trees},
	{DeleteTreeFiles, "Delete", "File Trees", Trees},
	{TrashTreeFiles, trashLabel, "File Trees", Trees},
	{CutTreeFiles, "Cut", "File Trees", Trees},
	{CopyTreeFiles, "Copy", "File Trees", Trees},
	{MoveHere, "Move Here", "File Trees", Trees},
	{DuplicateTreeFiles, "Duplicate", "File Trees", Trees},
	{EditCopy, "Copy", "Pane", Pane},
	{EditSelectAll, "Select All", "Pane", Pane},
	{TerminalZoomIn, "Increase Font Size", "Terminal", Terminal},
	{TerminalZoomOut, "Decrease Font Size", "Terminal", Terminal},
	{TerminalZoomReset, "Reset Font Size", "Terminal", Terminal},
	{ZoomInterfaceIn, "Zoom Interface In", "Window", Global},
	{ZoomInterfaceOut, "Zoom Interface Out", "Window", Global},
	{ZoomInterfaceReset, "Reset Interface Zoom", "Window", Global},
	{SendPrefix, "Send Prefix Key", "Terminal", Terminal},

	{SplitPane, "Split Pane", "Panes", Terminal},
	{SplitRight, "Split Right", "Panes", Pane},
	{SplitDown, "Split Down", "Panes", Pane},
	{FocusLeft, "Focus Pane on the Left", "Panes", Pane},
	{FocusRight, "Focus Pane on the Right", "Panes", Pane},
	{FocusUp, "Focus Pane Above", "Panes", Pane},
	{FocusDown, "Focus Pane Below", "Panes", Pane},
	{NextPane, "Next Pane", "Panes", Pane},
	{ZoomPane, "Zoom Pane", "Panes", Pane},
	{ClosePane, "Close Pane", "Panes", Pane},

	{ToggleCommit, "Commit Tool Window", "Commit", Global},
	{Commit, "Commit…", "Commit", Global},
	{Push, "Push…", "Commit", Global},
	{CommitNow, "Commit", "Commit", CommitWindow},
	{CommitAndPush, "Commit and Push…", "Commit", CommitWindow},
	{ShipApprove, "Ship: Approve", "Ship", Ship},
	{ShipSendBack, "Ship: Send Notes to Agent", "Ship", Ship},
	{ShipSendBackNote, "Ship: Send Back to the Agent…", "Ship", Global},
	{ShipView, "Ship: Next View (Steps, Terminal)", "Ship", Ship},
	{ShipNextStep, "Ship: Next Step", "Ship", Ship},
	{ShipPreviousStep, "Ship: Previous Step", "Ship", Ship},
	{ShipStart, "Ship…", "Ship", Global},
	{ShipAsk, "Ask the Agent to Ship", "Ship", Global},
	{ShipShow, "Ship: Show", "Ship", Global},
	{ShipReword, "Ship: Reword Commit…", "Ship", Global},
	{ShipUndoCommit, "Ship: Undo Commit", "Ship", Global},
	{ShowDiff, "Show Diff", "Commit", CommitWindow},
	{RollbackSelected, "Rollback", "Commit", CommitWindow},
	{DeleteFiles, "Delete", "Commit", CommitWindow},
	{DeleteBranchFiles, "Delete", "Pull Requests", PullsWindow},
	{ToggleTicked, "Include in Commit", "Commit", CommitWindow},
	{AddToGit, "Add to Git", "Commit", CommitWindow},
	{KeepOnDisk, "Keep on Disk", "Commit", CommitWindow},
	{AddToGitignore, "Add to .gitignore", "Commit", CommitWindow},
	{IgnoreForMe, "Ignore for Me", "Commit", CommitWindow},
	{ExpandAll, "Expand All", "Commit", Outlines},
	{CollapseAll, "Collapse All", "Commit", Outlines},
	{RefreshChanges, "Refresh", "Commit", CommitWindow},
	{NextChange, "Next Change", "Diff", Diff},
	{PreviousChange, "Previous Change", "Diff", Diff},
	{NextFile, "Next File", "Diff", Diff},
	{PreviousFile, "Previous File", "Diff", Diff},
	{ToggleUnified, "Unified / Side-by-Side", "Diff", Diff},
	{DiffExpandAll, "Expand All Unchanged Lines", "Diff", Diff},
	{NextUnseen, "Next Unseen Change", "Diff", Diff},
	{PreviousUnseen, "Previous Unseen Change", "Diff", Diff},
	{CommentOnLines, "Comment on Lines…", "Diff", Diff},
	{DiffRevert, "Rollback Changes", "Diff", Diff},
	{CompareCommits, "Compare Two Commits…", "Diff", Diff},
	{ShowAllCommits, "Show All Commits", "Diff", Diff},
	{DiffZoomIn, "Increase Font Size", "Diff", Diff},
	{DiffZoomOut, "Decrease Font Size", "Diff", Diff},
	{DiffZoomReset, "Reset Font Size", "Diff", Diff},
	{DiffSoftWrap, "Soft-Wrap Lines", "Diff", Diff},
	{AgentBeside, "Agent Beside the Diff", "Diff", Diff},
	{Outbox, "Outbox…", "Review", Global},
	{MarkReviewed, "Mark Reviewed and Go to Next", "Review", Global},
	{SendBatch, "Send Batch to Agent…", "Review", Global},
	{ShowBatch, "Show Batch", "Review", Global},
	{DiscardBatch, "Discard Batch", "Review", Global},

	{TogglePullRequests, "Pull Requests Tool Window", "Pull Requests", Global},
	{CreatePullRequest, "Create Pull Request…", "Pull Requests", Global},
	{RefreshPulls, "Refresh Pull Requests", "Pull Requests", PullsWindow},
	{OpenOnGitHub, "Open on GitHub", "Pull Requests", Global},
	{OpenConversation, "Open Pull Request Conversation", "Pull Requests", Global},
	{SendPRToAgent, "Send Pull Request to Agent…", "Pull Requests", Global},
	{PRToDraft, "Convert to Draft", "Pull Requests", Global},
	{PRReady, "Ready for Review", "Pull Requests", Global},
	{PRRerequestReview, "Re-request Review", "Pull Requests", Global},
	{PRClose, "Close Pull Request", "Pull Requests", Global},
	{PRReopen, "Reopen Pull Request", "Pull Requests", Global},
	{PREdit, "Edit Pull Request…", "Pull Requests", Global},
	{PRRerunFailed, "Re-run Failed Jobs", "Pull Requests", Global},
	{RunWorkflow, "Run Workflow…", "Pull Requests", Global},
	{HideChangedLines, "Hide Changed Lines", "Pull Requests", Global},
	{ShowChangedLines, "Show Changed Lines", "Pull Requests", Global},
	{NewIssue, "New Issue…", "Pull Requests", Global},
	{IssueClose, "Close Issue", "Pull Requests", Global},
	{IssueReopen, "Reopen Issue", "Pull Requests", Global},
	{IssueEdit, "Edit Issue", "Pull Requests", Global},

	{ToggleConcierge, "Concierge Tool Window", "Concierge", Global},
	{AskConcierge, "Ask the Concierge…", "Concierge", Global},
	{ReviewProposal, "Review Proposal in Settings…", "Concierge", Global},
	{SetUpWithConcierge, "Set Up bento with the Concierge…", "Concierge", Global},
	{StarBento, "Star bento on GitHub…", "Navigation", Global},

	{GotoFile, "Go to File…", "Editor", Global},
	{FindInFiles, "Find in Files…", "Editor", Global},
	{NewScratch, "New Scratch File…", "Editor", Global},
	{EditorSave, "Save", "Editor", Editor},
	{EditorGotoLine, "Go to Line…", "Editor", Editor},
	{EditorReplace, "Replace…", "Editor", Editor},
	{EditorFindNext, "Find Next", "Editor", Editor},
	{EditorFindPrev, "Find Previous", "Editor", Editor},
	{EditorDuplicate, "Duplicate Line or Selection", "Editor", Editor},
	{EditorDeleteLine, "Delete Line", "Editor", Editor},
	{EditorMoveLineUp, "Move Line Up", "Editor", Editor},
	{EditorMoveLineDown, "Move Line Down", "Editor", Editor},
	{EditorMoveStmtUp, "Move Statement Up", "Editor", Editor},
	{EditorMoveStmtDown, "Move Statement Down", "Editor", Editor},
	{EditorComment, "Comment with Line Comment", "Editor", Editor},
	{EditorExtendSel, "Extend Selection", "Editor", Editor},
	{EditorShrinkSel, "Shrink Selection", "Editor", Editor},
	{EditorSelectNext, "Add Selection for Next Occurrence", "Editor", Editor},
	{EditorUnselectLast, "Unselect Occurrence", "Editor", Editor},
	{EditorSelectAllOcc, "Select All Occurrences", "Editor", Editor},
	{EditorCloneCaretUp, "Clone Caret Above", "Editor", Editor},
	{EditorCloneCaretDown, "Clone Caret Below", "Editor", Editor},
	{EditorDeclaration, "Go to Declaration", "Editor", Editor},
	{EditorImplementation, "Go to Implementation(s)", "Editor", Editor},
	{EditorUsages, "Find Usages", "Editor", Editor},
	{EditorUsagesInFile, "Usages in File", "Editor", Editor},
	{EditorGotoSymbol, "Go to Symbol…", "Editor", Editor},
	{EditorCommentLines, "Comment on Lines…", "Editor", Editor},
	{EditorShowDocs, "Show Documentation", "Editor", Editor},
	{EditorReformat, "Reformat Code", "Editor", Editor},
	{EditorReformatFile, "Reformat File", "Editor", Editor},
	{EditorRollbackLines, "Rollback Lines", "Editor", Editor},
	{EditorNextChange, "Next Change", "Editor", Editor},
	{EditorAnnotate, "Annotate with Git Blame", "Editor", Editor},
	{EditorPrevChange, "Previous Change", "Editor", Editor},
	{EditorZoomIn, "Increase Font Size", "Editor", Editor},
	{EditorZoomOut, "Decrease Font Size", "Editor", Editor},
	{EditorZoomReset, "Reset Font Size", "Editor", Editor},
	{EditorSoftWrap, "Soft-Wrap Lines", "Editor", Editor},
	{EditorToggleRendered, "Toggle Rendered Markdown", "Editor", Editor},
	{EditorToggleVim, "Toggle Vim Motions", "Editor", Editor},
	{ServerLog, "Show Language Server Log", "Editor", Editor},
	{CodeProblems, "Show Problems in Code", "Editor", Editor},
	{EditorVimKeys, "Show Vim Keys", "Editor", Editor},
	{EditorPinTab, "Keep Tab Open (Pin)", "Editor", Editor},

	{MarkdownBold, "Bold", "Markdown", Markdown},
	{MarkdownItalic, "Italic", "Markdown", Markdown},
	{MarkdownStrike, "Strikethrough", "Markdown", Markdown},
	{MarkdownCode, "Code", "Markdown", Markdown},
	{MarkdownLink, "Create Link", "Markdown", Markdown},
	{MarkdownTask, "Toggle Task", "Markdown", Markdown},
	{MarkdownCopyPlain, "Copy as Plain Text", "Markdown", Markdown},
}

const (
	PresetJetBrains = "JetBrains"
	PresetPrefix    = "Prefix"
	DefaultPreset   = PresetJetBrains
)

func cmd(n key.Name) Chord      { return Chord{Mods: key.ModCommand, Name: n} }
func shiftCmd(n key.Name) Chord { return Chord{Mods: key.ModCommand | key.ModShift, Name: n} }
func altCmd(n key.Name) Chord   { return Chord{Mods: key.ModCommand | key.ModAlt, Name: n} }
func altShiftCmd(n key.Name) Chord {
	return Chord{Mods: key.ModCommand | key.ModAlt | key.ModShift, Name: n}
}
func ctrl(n key.Name) Chord { return Chord{Mods: key.ModCtrl, Name: n} }
func ctrlShift(n key.Name) Chord {
	return Chord{Mods: key.ModCtrl | key.ModShift, Name: n}
}
func ctrlCmd(n key.Name) Chord {
	return Chord{Mods: key.ModCtrl | key.ModCommand, Name: n}
}
func ctrlAlt(n key.Name) Chord {
	return Chord{Mods: key.ModCtrl | key.ModAlt, Name: n}
}
func shift(n key.Name) Chord { return Chord{Mods: key.ModShift, Name: n} }
func alt(n key.Name) Chord   { return Chord{Mods: key.ModAlt, Name: n} }
func plain(n key.Name) Chord { return Chord{Name: n} }

func pre(c Chord) Chord { c.Prefix = true; return c }

var jetbrains = map[Action]Chord{
	AgentInfo:              cmd("I"),
	AgentInfoInEditor:      altCmd("I"),
	AgentRestart:           cmd("R"),
	AgentsRestart:          cmd("R"),
	Prefix:                 ctrl("A"),
	LastPane:               pre(ctrl("A")),
	SendPrefix:             pre(plain("A")),
	SplitPane:              cmd("D"),
	SplitRight:             pre(shift("5")),
	SplitDown:              pre(shift("'")),
	FocusLeft:              pre(plain(key.NameLeftArrow)),
	FocusRight:             pre(plain(key.NameRightArrow)),
	FocusUp:                pre(plain(key.NameUpArrow)),
	FocusDown:              pre(plain(key.NameDownArrow)),
	NextPane:               pre(plain("O")),
	ZoomPane:               pre(plain("Z")),
	ClosePane:              pre(plain("X")),
	NewWorktree:            cmd("N"),
	SelectSpace1:           altCmd("1"),
	SelectSpace2:           altCmd("2"),
	SelectSpace3:           altCmd("3"),
	SelectSpace4:           altCmd("4"),
	SelectSpace5:           altCmd("5"),
	SelectSpace6:           altCmd("6"),
	SelectSpace7:           altCmd("7"),
	SelectSpace8:           altCmd("8"),
	SelectSpace9:           altCmd("9"),
	NextSpace:              cmd("`"),
	PreviousSpace:          shiftCmd("`"),
	RenameSpace:            shiftCmd("R"),
	MoveSpaceUp:            shiftCmd(key.NameUpArrow),
	MoveSpaceDown:          shiftCmd(key.NameDownArrow),
	SpaceSettings:          cmd(";"),
	SpaceSettingsInSpaces:  cmd(key.NameDownArrow),
	DeleteSelected:         plain(key.NameDeleteBackward),
	CopyWorktreePath:       shiftCmd("C"),
	RenameWorktree:         shiftCmd("R"),
	RunToggle:              ctrlAlt("R"),
	NewTab:                 cmd("T"),
	NewShellTab:            altCmd("T"),
	CloseTab:               cmd("W"),
	CloseTabNow:            altCmd("W"),
	ReopenClosedTab:        shiftCmd("T"),
	UndoClose:              cmd("Z"),
	CloseAllTabs:           shiftCmd("W"),
	NextTab:                shiftCmd("]"),
	PreviousTab:            shiftCmd("["),
	SelectTab1:             ctrl("1"),
	SelectTab2:             ctrl("2"),
	SelectTab3:             ctrl("3"),
	SelectTab4:             ctrl("4"),
	SelectTab5:             ctrl("5"),
	SelectTab6:             ctrl("6"),
	SelectTab7:             ctrl("7"),
	SelectTab8:             ctrl("8"),
	SelectTab9:             ctrl("9"),
	MoveTabLeft:            shiftCmd(key.NameLeftArrow),
	MoveTabRight:           shiftCmd(key.NameRightArrow),
	NavigateBack:           cmd("["),
	NavigateForward:        cmd("]"),
	RenameTab:              shift(key.NameF6),
	RenamePane:             shift(key.NameF6),
	CopyAgentPath:          shiftCmd("C"),
	FilterAgents:           cmd("F"),
	NextBlocked:            plain(key.NameF2),
	PreviousBlocked:        shift(key.NameF2),
	ToggleSpaces:           cmd("1"),
	ToggleAgents:           cmd("2"),
	ToggleFiles:            cmd("5"),
	ToggleCompose:          cmd("8"),
	ToggleTerminal:         alt(key.NameF12),
	ToggleTerminalWindow:   cmd("7"),
	ToggleFind:             cmd("9"),
	HideActiveTool:         shift(key.NameEscape),
	HideAllTools:           shiftCmd(key.NameF12),
	ResizeMode:             pre(plain("R")),
	ResizeNarrower:         shiftCmd("-"),
	ResizeWider:            shiftCmd("="),
	Switcher:               ctrl(key.NameTab),
	SwitcherBack:           ctrlShift(key.NameTab),
	RecentTabs:             cmd("E"),
	ToggleOverview:         cmd("6"),
	OverviewStepIn:         plain(key.NameReturn),
	OverviewStepOut:        shift(key.NameEscape),
	OverviewOpenTab:        shiftCmd(key.NameReturn),
	OverviewHide:           shiftCmd("H"),
	OverviewClose:          cmd("W"),
	OverviewView:           alt(key.NameTab),
	OverviewNext:           cmd(key.NameUpArrow),
	OverviewPrevious:       cmd(key.NameDownArrow),
	OverviewNextPrefix:     pre(plain("K")),
	OverviewPreviousPrefix: pre(plain("J")),
	OverviewDone:           cmd(key.NameReturn),
	OverviewQuickLook:      plain(key.NameSpace),
	OverviewUndo:           cmd("Z"),
	OverviewFilter:         cmd("F"),
	OverviewZoomIn:         cmd("="),
	OverviewZoomOut:        cmd("-"),
	OverviewZoomReset:      cmd("0"),
	OverviewPin:            cmd("P"),
	NotificationHistory:    altCmd("N"),
	BalloonKeys:            shiftCmd(key.NameReturn),
	ContextMenu:            ctrl(key.NameReturn),
	Sandboxes:              altCmd("S"),
	FindAction:             shiftCmd("A"),
	KeyboardShortcuts:      ctrlCmd("K"),
	ForwardingPanel:        ctrlCmd("P"),
	Settings:               cmd(","),
	TerminalCopy:           cmd("C"),
	TerminalPaste:          cmd("V"),
	TerminalSelAll:         cmd("A"),
	TerminalClear:          cmd("K"),
	TerminalFind:           cmd("F"),
	TerminalRerun:          cmd(key.NameReturn),
	PromptKeys:             shiftCmd(key.NameReturn),
	TerminalPageUp:         cmd(key.NamePageUp),
	TerminalPageDown:       cmd(key.NamePageDown),
	TerminalToTop:          cmd(key.NameHome),
	TerminalToBottom:       cmd(key.NameEnd),
	FindInPage:             cmd("F"),
	FilterFiles:            cmd("F"),
	SelectOpenedFile:       alt(key.NameF1),
	PasteFiles:             cmd("V"),
	RenameFile:             shift(key.NameF6),
	DeleteTreeFiles:        plain(key.NameDeleteBackward),
	TrashTreeFiles:         cmd(key.NameDeleteBackward),
	CutTreeFiles:           cmd("X"),
	CopyTreeFiles:          cmd("C"),
	MoveHere:               altCmd("V"),
	DuplicateTreeFiles:     cmd("D"),
	EditCopy:               cmd("C"),
	EditSelectAll:          cmd("A"),
	DiffZoomIn:             cmd("="),
	DiffZoomOut:            cmd("-"),
	DiffZoomReset:          cmd("0"),
	TerminalZoomIn:         cmd("="),
	TerminalZoomOut:        cmd("-"),
	TerminalZoomReset:      cmd("0"),
	ZoomInterfaceIn:        ctrlAlt("="),
	ZoomInterfaceOut:       ctrlAlt("-"),
	ZoomInterfaceReset:     ctrlAlt("0"),
	ToggleBranch:           cmd("3"),
	Commit:                 altCmd("K"),
	CommitNow:              cmd(key.NameReturn),
	CommitAndPush:          altCmd(key.NameReturn),
	ShipApprove:            cmd(key.NameReturn),
	ShipSendBack:           altCmd(key.NameReturn),
	ShipView:               alt(key.NameTab),
	ShipNextStep:           ctrlCmd(key.NameDownArrow),
	ShipPreviousStep:       ctrlCmd(key.NameUpArrow),
	Push:                   shiftCmd("K"),
	ShowDiff:               cmd("D"),
	RollbackSelected:       altCmd("Z"),
	DeleteFiles:            plain(key.NameDeleteBackward),
	DeleteBranchFiles:      plain(key.NameDeleteBackward),
	ToggleTicked:           plain(key.NameSpace),
	ExpandAll:              cmd("="),
	CollapseAll:            cmd("-"),
	RefreshChanges:         altCmd("R"),
	NextChange:             plain(key.NameF7),
	PreviousChange:         shift(key.NameF7),
	NextFile:               altCmd(key.NameDownArrow),
	PreviousFile:           altCmd(key.NameUpArrow),
	ToggleUnified:          altCmd("U"),
	DiffExpandAll:          altCmd("="),
	NextUnseen:             alt(key.NameF7),
	PreviousUnseen:         Chord{Mods: key.ModAlt | key.ModShift, Name: key.NameF7},
	CommentOnLines:         shiftCmd("M"),
	DiffRevert:             altCmd("Z"),
	AgentBeside:            altCmd("B"),
	Outbox:                 altCmd("O"),
	MarkReviewed:           shiftCmd("R"),
	SendBatch:              shiftCmd("B"),
	TogglePullRequests:     cmd("4"),
	CreatePullRequest:      altCmd("P"),
	RefreshPulls:           altCmd("R"),
	OpenOnGitHub:           altShiftCmd("G"),
	SecureKeyboardEntry:    altShiftCmd("S"),
	NewIssue:               altCmd("I"),
	OpenConversation:       shiftCmd("P"),
	SendPRToAgent:          altShiftCmd("P"),
	ToggleConcierge:        altCmd("C"),
	ReviewProposal:         altCmd(","),
	GotoFile:               shiftCmd("O"),
	FindInFiles:            shiftCmd("F"),
	NewScratch:             shiftCmd("N"),
	EditorSave:             cmd("S"),
	EditorGotoLine:         cmd("L"),
	EditorReplace:          cmd("R"),
	EditorFindNext:         cmd("G"),
	EditorFindPrev:         shiftCmd("G"),
	EditorDuplicate:        cmd("D"),
	EditorDeleteLine:       cmd(key.NameDeleteBackward),
	EditorMoveLineUp:       Chord{Mods: key.ModAlt | key.ModShift, Name: key.NameUpArrow},
	EditorMoveLineDown:     Chord{Mods: key.ModAlt | key.ModShift, Name: key.NameDownArrow},
	EditorMoveStmtUp:       shiftCmd(key.NameUpArrow),
	EditorMoveStmtDown:     shiftCmd(key.NameDownArrow),
	EditorComment:          cmd("/"),
	EditorExtendSel:        alt(key.NameUpArrow),
	EditorShrinkSel:        alt(key.NameDownArrow),
	EditorSelectNext:       ctrl("G"),
	EditorUnselectLast:     Chord{Mods: key.ModCtrl | key.ModShift, Name: "G"},
	EditorSelectAllOcc:     Chord{Mods: key.ModCtrl | key.ModCommand, Name: "G"},
	EditorDeclaration:      cmd("B"),
	EditorImplementation:   altCmd("B"),
	EditorUsages:           alt(key.NameF7),
	EditorUsagesInFile:     cmd(key.NameF7),
	EditorGotoSymbol:       cmd("O"),
	EditorCommentLines:     shiftCmd("M"),
	EditorRollbackLines:    altCmd("Z"),
	EditorShowDocs:         Chord{Name: key.NameF1},
	EditorReformat:         altCmd("L"),
	EditorReformatFile:     Chord{Mods: key.ModAlt | key.ModShift | key.ModCommand, Name: "L"},
	EditorNextChange:       Chord{Mods: key.ModCtrl | key.ModAlt | key.ModShift, Name: key.NameDownArrow},
	EditorPrevChange:       Chord{Mods: key.ModCtrl | key.ModAlt | key.ModShift, Name: key.NameUpArrow},
	EditorToggleRendered:   shiftCmd("V"),
	EditorZoomIn:           cmd("="),
	EditorZoomOut:          cmd("-"),
	EditorZoomReset:        cmd("0"),
	MarkdownBold:           cmd("B"),
	MarkdownItalic:         cmd("I"),
	MarkdownStrike:         shiftCmd("S"),
	MarkdownCode:           shiftCmd("C"),
	MarkdownLink:           shiftCmd("U"),
	MarkdownTask:           shiftCmd("X"),
}

func prefixOf(p Platform, base map[Action]Chord) map[Action]Chord {
	m := map[Action]Chord{}
	for a, c := range base {
		m[a] = c
	}
	delete(m, ClosePane)
	for i, a := range SelectTabActions {
		m[a] = pre(plain(key.Name(rune('1' + i))))
	}
	if p == Mac {
		for i, a := range SelectSpaceActions {
			m[a] = cmd(key.Name(rune('1' + i)))
		}
		m[ToggleSpaces] = altCmd("1")
		m[ToggleAgents] = altCmd("2")
		m[ToggleBranch] = altCmd("3")
		m[TogglePullRequests] = altCmd("4")
		m[ToggleFiles] = altCmd("5")
		m[ToggleCompose] = altCmd("8")
		m[ToggleTerminalWindow] = altCmd("7")
		m[ToggleFind] = altCmd("9")
		m[ToggleOverview] = altCmd("6")
	}
	for a, n := range map[Action]key.Name{
		NewTab:       "C",
		NewShellTab:  "T",
		CloseTab:     "X",
		NextTab:      "N",
		PreviousTab:  "P",
		RenameTab:    ",",
		RecentTabs:   "W",
		ToggleSpaces: "S",
	} {
		m[a] = pre(plain(n))
	}
	return m
}

var Presets = active.presets()
