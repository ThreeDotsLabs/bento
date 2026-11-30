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

type SelectSpace struct{ ID ID }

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
	Effort         string
	Agent          string
	Model          string
	Budget         int
	Unlimited      bool
	Background     bool
	Unnamed        bool
	NoTab          bool
	For            ID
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
}

type ImportBy string

const (
	ImportAtStart ImportBy = ""
	ImportByHand  ImportBy = "hand"
	ImportByWatch ImportBy = "watch"
)

type OpenFirstTab struct {
	WorktreeID ID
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
	ID           ID
	Force        bool
	DeleteBranch bool
	Remember     bool
	KeepDefaults bool
	NoHooks      bool
	Undoable     bool
	Merged       bool
	Confirmed    bool
	By           string
	OrClose      ID
}

type OpenWorktree struct{ ID ID }

type NewTab struct {
	WorktreeID ID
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

type FocusAgent struct{ ID ID }

type KillAgent struct {
	ID  ID
	Now bool
}

type KillAgents struct{ IDs []ID }

type RestartPane struct{ PaneID ID }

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

type SetOpenToolWindows struct{ Windows []string }

type SetSidebarWidth struct{ Width int }

type SetSpacesHeight struct{ Height int }

type SetShipStepsWidth struct{ Width int }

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

type SetDiffRendered struct{ On, HTML bool }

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

type SetWindowFocused struct{ Focused bool }

type CheckSeen struct{}

type AgentSetStatus struct {
	AgentID ID
	Status  Status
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
}

type AgentSetReply struct {
	AgentID  ID
	Reply    string
	LeftLine string
	Verdict  string
	Text     string
}

type AgentInterrupted struct{ AgentID ID }

type AgentPrompted struct {
	AgentID ID
	Prompt  string
	NewTurn bool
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
	Cost        float64
	CostKnown   bool
	APIDuration time.Duration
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
}

type SetPaneStart struct {
	PaneID       ID
	Dir          string
	Error        string
	At           time.Time
	File         string
	ManagedMCP   bool
	NoEffort     string
	Conversation bool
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
	LinkHost
)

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
func (SelectSpace) isCommand()             {}
func (NewWorktree) isCommand()             {}
func (SetTaskDraft) isCommand()            {}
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
func (SetAgentsSort) isCommand()           {}
func (SetOpenToolWindows) isCommand()      {}
func (SetSidebarWidth) isCommand()         {}
func (SetSpacesHeight) isCommand()         {}
func (SetRightSidebarWidth) isCommand()    {}
func (SetShipStepsWidth) isCommand()       {}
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
func (SetAskNotToTrack) isCommand()        {}
func (SetWindowFocused) isCommand()        {}
func (AgentSetWaiting) isCommand()         {}
func (AgentSetShells) isCommand()          {}
func (AgentSetSubagents) isCommand()       {}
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
func (RememberFind) isCommand()            {}
func (SetFindOptions) isCommand()          {}
func (AgentSetStatus) isCommand()          {}
func (CheckSeen) isCommand()               {}
func (AgentSetTitle) isCommand()           {}
func (ShellSetTitle) isCommand()           {}
func (SetTabTitles) isCommand()            {}
func (AgentInterrupted) isCommand()        {}
func (AgentPrompted) isCommand()           {}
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
