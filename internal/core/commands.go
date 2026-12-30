package core

import "time"

type Command interface {
	isCommand()
}

type NewSpace struct {
	Name              string
	Path              string
	Branch            string
	NoGit             bool
	Sandbox           Sandbox
	Grants            []GrantSandbox
	SandboxForProject bool
	NoTab             bool
	FirstSheet        FirstSheet
}

type SaveSpaceWorktree struct {
	Path         string
	WorktreePath string
	Project      bool
}

type RemoveSpaceSetting struct {
	SpaceID ID
	Key     string
	Team    bool
}

type WriteSpaceSetting struct {
	SpaceID ID
	Key     string
	Text    string
	Team    bool
}

type SaveSpaceConfig struct {
	Path    string
	Command string
	Dir     string
	Effort  *string
	Shared  bool
}

type ClearLegacyAgentCommand struct{ SpaceID ID }

type RenameSpace struct {
	ID   ID
	Name string
}

type CloseSpace struct{ ID ID }

type MoveSpace struct {
	ID    ID
	Delta int
}

type ToggleSpaceCollapsed struct{ ID ID }

type SetSpacesCollapsed struct{ Collapsed bool }

type SelectSpace struct {
	ID     ID
	Browse bool
}

type NewWorktree struct {
	SpaceID        ID
	Branch         string
	Base           string
	Tab            PaneKind
	Prompt         string
	Images         []PromptImage
	PullRequest    int
	Remote         string
	Repo           string
	Head, HeadRepo string
	Issue          string
	Existing       bool
	FromDefault    bool
	Parent         ID
	StartFrom      ID
	Effort         string
	Agent          string
	Model          string
	Budget         int
	Unlimited      bool
	Background     bool
	Unnamed        bool
	NoTab          bool
	For            ID
	Moves          bool
	RemEnv         ID
	Sandbox        *SandboxType
	Account        ID
	InFolder       bool        `json:",omitempty"`
	Sheet          bool        `json:",omitempty"`
	MovedFrom      *StartMoved `json:",omitempty"`
}

type EditNewWorktree struct {
	SpaceID ID
	Branch  string
	Request *NewWorktree
}

type ForgetFirstTab struct {
	SpaceID ID
	Branch  string
}

type SetTaskDraft struct {
	SpaceID ID
	Text    string
	Images  []PromptImage
}

type SetTaskModel struct {
	SpaceID ID
	Kind    AgentKind
	Model   string
}

type ImportWorktrees struct {
	SpaceID ID
	Found   []WorktreeInfo
	Select  string
	By      ImportBy
	Listed  []ID
}

type ImportBy string

const (
	ImportAtStart ImportBy = ""
	ImportByHand  ImportBy = "hand"
	ImportByWatch ImportBy = "watch"
)

type OpenFirstTab struct {
	WorktreeID ID
	Branch     string
	Background bool
}

type RefreshWorktrees struct{ SpaceID ID }

type SetWorktreeBranch struct {
	ID     ID
	Branch string
}

type RenameUnnamed struct {
	ID     ID
	Branch string
}

func (RenameUnnamed) isCommand() {}

type RemoveWorktree struct {
	ID            ID
	FromBentoOnly bool
	Force         bool
	DeleteBranch  bool
	Remember      bool
	KeepDefaults  bool
	NoHooks       bool
	Undoable      bool
	Merged        bool
	Confirmed     bool
	By            string
	Copies        ID
	OrClose       ID
	Quiet         bool
	Answered      ID
	Unlocks       bool
	shown         *RemoveAsk
}

type OpenWorktree struct {
	ID     ID
	Browse bool
}

type NewTab struct {
	WorktreeID ID
	Home       ID
	Kind       PaneKind
	Title      string
	Command    string
	Dir        string
	InSandbox  bool
	Sandbox    *SandboxType
	Agent      string
	Background bool
	Prompt     string
	Images     []PromptImage
	Effort     string
	Model      string
	Budget     int
	Unlimited  bool
	FromOutbox ID
}

type CloseTab struct {
	ID           ID
	Now          bool
	KeepWorktree bool
}

type CloseOtherTabs struct {
	ID  ID
	Now bool
}

type CloseAllTabs struct {
	WorktreeID ID
	Home       ID
	Now        bool
}

type CloseTabsIn struct{ WorktreeIDs []ID }

type RenameTab struct {
	ID    ID
	Title string
}

type MoveTab struct {
	ID    ID
	Delta int
}

type SelectTab struct{ ID ID }

type FocusAgent struct {
	ID     ID
	Browse bool
}

type KillAgent struct {
	ID  ID
	Now bool
}

type KillAgents struct{ IDs []ID }

type RestartPane struct {
	PaneID  ID
	Stopped bool
	Retry   bool
	Cause   RestartCause
	From    RestartFrom
}

func (c RestartPane) restartFrom() RestartFrom {
	if c.From == RestartFromOther {
		return RestartFromEnded
	}
	return c.From
}

type RestartCause string

const (
	RestartAsked        RestartCause = ""
	RestartAfterAnswer  RestartCause = "answer"
	RestartAfterSetting RestartCause = "setting"
	RestartAfterAccount RestartCause = "account"
)

type RestartFrom int

const (
	RestartFromOther RestartFrom = iota
	RestartFromEnded
	RestartFromAgentMenu
	RestartFromChange
	RestartFromTool
)

type RenamePane struct {
	ID   ID
	Name string
}

type SetAgentsGrouped struct{ Grouped bool }

type SetAgentsFolded struct{ Spaces []ID }

type SetAgentsSort struct{ Sort AgentSort }

type SetAgentsSaid struct{ Hide bool }

type SetAgentsHideIdle struct{ On bool }

type SetAgentsHideWorking struct{ On bool }

type SetAgentsHideAsleep struct{ On bool }

type SetAgentsHideIdleDay struct{ On bool }

type SetOpenToolWindows struct{ Windows []string }

type SetSidebarWidth struct{ Width int }

type SetSpacesHeight struct{ Height int }

type SetShipStepsWidth struct{ Width int }

type SetAskWidth struct {
	Width int
	Diff  bool
}

type SetServerDeclined struct {
	Group    string
	Declined bool
}

type SetRightSidebarWidth struct{ Width int }

type SetRightTopHeight struct{ Height int }

type SetBottomRowHeight struct{ Share int }

type SetBottomRowSplit struct{ Share int }

type SetToolWindowLayout struct{ Places []ToolWindowPlace }

type SetKeymapPreset struct{ Name string }

type SetKeybinding struct {
	Action string
	Chord  string
}

type ResetKeybinding struct{ Action string }

type ResetKeybindings struct{}

type SetTerminalFontSize struct{ Size float64 }

type SetInterfaceZoom struct{ Percent int }

type SetDiffFontSize struct{ Size float64 }

type SetDiffWrap struct{ On bool }

type SetDiffUnified struct{ On bool }

type SetDiffRendered struct{ On bool }

type SetTerminalFont struct{ Family string }

type SetTerminalWeight struct{ Weight string }

type SetTerminalThickness struct{ Thickness int }

type SetAppearance struct{ Mode string }

type SetUIFont struct{ Family string }

type SetTerminalColours struct{ Mode string }

type SetBlockAgentEscape struct{ Enabled bool }

type SetCopyOnSelect struct{ Off bool }

type HideClaudeThemeHint struct{}

type PasteTipSeen struct{}

type KeysIntroSeen struct{}

type RunKeyAction struct{ Action string }

type SetLiveChanges struct{ Mode string }

type RememberFind struct{ Query string }

type SetFindOptions struct{ Case, Words, Regex bool }

type SetNotifications struct {
	Sound       bool
	Toast       bool
	DonePath    string
	InputPath   string
	MessagePath string
}

type SetAnalytics struct{ On bool }

type SetAskNotToTrack struct{ On bool }

type SetOpencodeSignInBoxed struct{ On bool }

type SetWindowFocused struct{ Focused bool }

type CheckSeen struct{}

type AgentSetStatus struct {
	AgentID ID
	Status  Status
	Failed  bool
	Refused *RefusedOn
}

type AgentSetWaiting struct {
	AgentID ID
	Waiting Waiting
}

type AgentSetShells struct {
	AgentID  ID
	Shells   int
	Commands []string
}

type AgentSetSubagents struct {
	AgentID   ID
	Subagents int
	List      []Subagent
}

type AgentSetCalls struct {
	AgentID ID
	Calls   []string
}

func (AgentSetCalls) isCommand() {}

type AgentHeard struct {
	AgentID ID
	At      time.Time
}

type AgentWaitedForBento struct {
	PaneID ID
	Waited time.Duration
}

func (AgentWaitedForBento) isCommand() {}

type AgentResumedInBento struct {
	PaneID ID
	Why    string
	New    bool
}

func (AgentResumedInBento) isCommand() {}

type AgentSetReply struct {
	AgentID  ID
	Reply    string
	LeftLine string
	Verdict  string
	Text     string
}

type AgentInterrupted struct {
	AgentID ID
	Heard   bool
}

type AgentPrompted struct {
	AgentID ID
	Prompt  string
	NewTurn bool
}

type AgentPromptedLate struct {
	AgentID ID
	Prompt  string
	At      time.Time
}

type AgentAnswered struct {
	AgentID ID
	At      time.Time
}

type AgentSetTitle struct {
	AgentID ID
	Title   string
}

type ShellSetTitle struct {
	PaneID ID
	Title  string
}

type SetTabTitles struct {
	FixedShell bool
	FixedAgent bool
}

type AgentSetInfo struct {
	AgentID     ID
	Model       string
	ContextUsed int
	Effort      string
	Cost        float64
	CostKnown   bool
	APIDuration time.Duration
}

func OnlyStatusLine(cmd Command) bool {
	_, ok := cmd.(AgentSetInfo)
	return ok
}

type AttachAgent struct {
	PaneID    ID
	Name      string
	SessionID string
}

type DetachAgent struct{ PaneID ID }

type PromotePane struct{ PaneID ID }

type SetPaneSession struct {
	PaneID    ID
	SessionID string
	Saved     bool
	Cleared   bool
}

type SetPaneStart struct {
	PaneID         ID
	Dir            string
	Error          string
	At             time.Time
	File           string
	Row            string
	NetFault       *NetFault
	ManagedMCP     bool
	NoEffort       string
	Conversation   bool
	Tools          bool
	Waits          bool
	Attach         bool
	StoppedForMove bool
	Output         string
	Cause          string
	Tries          int
	Began          time.Time
}

type SetPaneCwd struct {
	PaneID ID
	Dir    string
}

type AddNotice struct{ Notice Notice }

type DismissNotice struct{ ID ID }

type HoverNotice struct {
	ID    ID
	Hover bool
	At    time.Time
}

const NoticeLinger = PingLinger

type OpenInSystemEditor struct{ Path string }

type OpenInBento struct {
	Path string
	Line int
}

type LinkKind int

const (
	LinkOSC8 LinkKind = iota + 1
	LinkURL
	LinkPath
	LinkRemEnv
	LinkImage
	LinkCommit
)

type TermClick struct {
	Pane     ID
	Step     string
	Col, Row int
	Link     string
	Kind     LinkKind
	Around   string
}

type TokenImage struct {
	N    int
	Key  string
	Path string
}

type LinkTarget struct {
	Full       string
	WorktreeID ID
	Path       string
	Dir        bool
	Changed    bool
	Open       bool
}

type LinkTargets struct {
	Text      string
	Line, Col int
	Targets   []LinkTarget
	Whole     bool
	Pending   bool
}

type OpenLink struct {
	PaneID ID
	Target string
	Kind   LinkKind
	System bool
}

func (NewSpace) isCommand()                {}
func (RenameSpace) isCommand()             {}
func (CloseSpace) isCommand()              {}
func (MoveSpace) isCommand()               {}
func (ToggleSpaceCollapsed) isCommand()    {}
func (SetSpacesCollapsed) isCommand()      {}
func (SelectSpace) isCommand()             {}
func (NewWorktree) isCommand()             {}
func (SetTaskDraft) isCommand()            {}
func (EditNewWorktree) isCommand()         {}
func (ForgetFirstTab) isCommand()          {}
func (SetTaskModel) isCommand()            {}
func (ImportWorktrees) isCommand()         {}
func (OpenFirstTab) isCommand()            {}
func (RefreshWorktrees) isCommand()        {}
func (SetWorktreeBranch) isCommand()       {}
func (RemoveWorktree) isCommand()          {}
func (OpenWorktree) isCommand()            {}
func (NewTab) isCommand()                  {}
func (CloseTab) isCommand()                {}
func (CloseOtherTabs) isCommand()          {}
func (CloseTabsIn) isCommand()             {}
func (KillAgents) isCommand()              {}
func (CloseAllTabs) isCommand()            {}
func (RenameTab) isCommand()               {}
func (MoveTab) isCommand()                 {}
func (SelectTab) isCommand()               {}
func (FocusAgent) isCommand()              {}
func (KillAgent) isCommand()               {}
func (RenamePane) isCommand()              {}
func (SetAgentsGrouped) isCommand()        {}
func (SetAgentsFolded) isCommand()         {}
func (SetAgentsSaid) isCommand()           {}
func (SetAgentsHideIdle) isCommand()       {}
func (SetAgentsHideWorking) isCommand()    {}
func (SetAgentsHideAsleep) isCommand()     {}
func (SetAgentsHideIdleDay) isCommand()    {}
func (SetAgentsSort) isCommand()           {}
func (SetOpenToolWindows) isCommand()      {}
func (SetSidebarWidth) isCommand()         {}
func (SetSpacesHeight) isCommand()         {}
func (SetRightSidebarWidth) isCommand()    {}
func (SetShipStepsWidth) isCommand()       {}
func (SetAskWidth) isCommand()             {}
func (SetServerDeclined) isCommand()       {}
func (SetRightTopHeight) isCommand()       {}
func (SetBottomRowHeight) isCommand()      {}
func (SetBottomRowSplit) isCommand()       {}
func (SetToolWindowLayout) isCommand()     {}
func (SetKeymapPreset) isCommand()         {}
func (SetKeybinding) isCommand()           {}
func (ResetKeybinding) isCommand()         {}
func (ResetKeybindings) isCommand()        {}
func (SetNotifications) isCommand()        {}
func (SetAnalytics) isCommand()            {}
func (SetKeyTips) isCommand()              {}
func (SetHeldKeys) isCommand()             {}
func (SetKeysAs) isCommand()               {}
func (SetAskNotToTrack) isCommand()        {}
func (SetOpencodeSignInBoxed) isCommand()  {}
func (SetWindowFocused) isCommand()        {}
func (AgentSetWaiting) isCommand()         {}
func (AgentSetShells) isCommand()          {}
func (AgentSetSubagents) isCommand()       {}
func (AgentHeard) isCommand()              {}
func (AgentSetReply) isCommand()           {}
func (SetTerminalFontSize) isCommand()     {}
func (SetInterfaceZoom) isCommand()        {}
func (SetDiffFontSize) isCommand()         {}
func (SetDiffWrap) isCommand()             {}
func (SetDiffUnified) isCommand()          {}
func (SetDiffRendered) isCommand()         {}
func (SetTerminalFont) isCommand()         {}
func (SetTerminalWeight) isCommand()       {}
func (SetTerminalThickness) isCommand()    {}
func (SetLiveChanges) isCommand()          {}
func (SetAppearance) isCommand()           {}
func (SetUIFont) isCommand()               {}
func (SetBlockAgentEscape) isCommand()     {}
func (SetCopyOnSelect) isCommand()         {}
func (SetTerminalColours) isCommand()      {}
func (HideClaudeThemeHint) isCommand()     {}
func (PasteTipSeen) isCommand()            {}
func (KeysIntroSeen) isCommand()           {}
func (RunKeyAction) isCommand()            {}
func (RememberFind) isCommand()            {}
func (SetFindOptions) isCommand()          {}
func (AgentSetStatus) isCommand()          {}
func (CheckSeen) isCommand()               {}
func (AgentSetTitle) isCommand()           {}
func (ShellSetTitle) isCommand()           {}
func (SetTabTitles) isCommand()            {}
func (AgentInterrupted) isCommand()        {}
func (AgentPrompted) isCommand()           {}
func (AgentPromptedLate) isCommand()       {}
func (AgentAnswered) isCommand()           {}
func (AgentSetInfo) isCommand()            {}
func (SetPaneSession) isCommand()          {}
func (AttachAgent) isCommand()             {}
func (DetachAgent) isCommand()             {}
func (PromotePane) isCommand()             {}
func (SaveSpaceConfig) isCommand()         {}
func (SaveSpaceWorktree) isCommand()       {}
func (RemoveSpaceSetting) isCommand()      {}
func (WriteSpaceSetting) isCommand()       {}
func (ClearLegacyAgentCommand) isCommand() {}
func (SetPaneStart) isCommand()            {}
func (SetPaneCwd) isCommand()              {}
func (OpenInSystemEditor) isCommand()      {}
func (OpenInBento) isCommand()             {}
func (OpenLink) isCommand()                {}
func (AddNotice) isCommand()               {}
func (DismissNotice) isCommand()           {}
func (HoverNotice) isCommand()             {}
func (RestartPane) isCommand()             {}
