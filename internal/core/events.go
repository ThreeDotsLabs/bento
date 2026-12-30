package core

type Event interface {
	isEvent()
}

type SpaceCreated struct {
	ID                ID
	SandboxForProject bool
}

type SpaceClosed struct {
	ID             ID
	AgentIDs       []ID
	Kept           bool
	InterruptPanes []ID
}

type WorktreeCreated struct{ ID ID }

type WorktreeRequested struct {
	SpaceID        ID
	MainID         ID
	Branch         string
	Base           string
	PullRequest    int
	Remote         string
	Repo           string
	Head, HeadRepo string
	Existing       bool
	Tab            PaneKind
	Prompt         string
	Images         []PromptImage
	Effort         string
	Agent          string
	Model          string
	Parent         ID
	FromDefault    bool
	StartFrom      ID
	Background     bool
	NoTab          bool
	Moves          bool
	RemEnv         ID
	Sandbox        *SandboxType
	Account        ID
	InFolder       bool
	Sheet          bool
	MoveOf         ID
}

type WorktreesRefreshRequested struct{ SpaceID ID }

type WorktreeRemoved struct {
	ID       ID
	SpaceID  ID
	Branch   string
	Path     string
	AgentIDs []ID
}

type TabOpened struct {
	ID      ID
	PaneID  ID
	Kind    PaneKind
	AgentID ID
	Resume  bool
	Parked  bool
}

type TabClosed struct {
	ID             ID
	PaneIDs        []ID
	AgentIDs       []ID
	Parked         bool
	Interrupt      bool
	InterruptPanes []ID
}

type PaneOpened struct {
	TabID   ID
	PaneID  ID
	Kind    PaneKind
	AgentID ID
	Resume  bool
	Parked  bool
}

type PaneClosed struct {
	TabID     ID
	PaneID    ID
	AgentID   ID
	Parked    bool
	Interrupt bool
}

type LayoutChanged struct{ TabID ID }

type SelectionChanged struct {
	SpaceID    ID
	WorktreeID ID
	TabID      ID
}

type TerminalSelectionChanged struct{ TabID ID }

type AgentStatusChanged struct {
	AgentID ID
	From    Status
	To      Status
}

type PaneRestartRequested struct {
	PaneID ID
	Fresh  bool
	Carry  *ConversationCarry
	Retry  bool
	Cause  RestartCause
	From   RestartFrom
}

type AgentAttached struct {
	PaneID  ID
	AgentID ID
}

type AgentDetached struct {
	PaneID   ID
	AgentIDs []ID
}

type AgentWaitingChanged struct{ AgentID ID }

type PaneChanged struct{ PaneID ID }

type SpaceWorktreeSaveRequested struct {
	Path         string
	WorktreePath string
	Project      bool
}

type SpaceSettingRemoveRequested struct {
	SpaceID ID
	Path    string
	Key     string
	Team    bool
	Text    string
}

type SpaceConfigSaveRequested struct {
	Path        string
	Command     string
	Dir         string
	Effort      *string
	Shared      bool
	CommandOnly bool
	UndoFor     ID
}

type NoticesChanged struct{}

type OpenInSystemEditorRequested struct{ Path string }

type OpenInBentoRequested struct {
	Path string
	Line int
}

type OpenLinkRequested struct {
	PaneID ID
	Target string
	Kind   LinkKind
	System bool
}

type SettingsChanged struct{}

type Renamed struct{ ID ID }

type Reordered struct{ ID ID }

func (SpaceCreated) isEvent()                {}
func (SpaceConfigSaveRequested) isEvent()    {}
func (SpaceWorktreeSaveRequested) isEvent()  {}
func (SpaceSettingRemoveRequested) isEvent() {}
func (OpenInSystemEditorRequested) isEvent() {}
func (OpenInBentoRequested) isEvent()        {}
func (OpenLinkRequested) isEvent()           {}
func (NoticesChanged) isEvent()              {}
func (AgentWaitingChanged) isEvent()         {}
func (SpaceClosed) isEvent()                 {}
func (WorktreeCreated) isEvent()             {}
func (WorktreeRequested) isEvent()           {}
func (WorktreeRemoved) isEvent()             {}
func (WorktreesRefreshRequested) isEvent()   {}
func (TabOpened) isEvent()                   {}
func (TabClosed) isEvent()                   {}
func (PaneOpened) isEvent()                  {}
func (PaneClosed) isEvent()                  {}
func (LayoutChanged) isEvent()               {}
func (SelectionChanged) isEvent()            {}
func (TerminalSelectionChanged) isEvent()    {}
func (AgentStatusChanged) isEvent()          {}
func (PaneRestartRequested) isEvent()        {}
func (PaneChanged) isEvent()                 {}
func (AgentAttached) isEvent()               {}
func (AgentDetached) isEvent()               {}
func (SettingsChanged) isEvent()             {}
func (Renamed) isEvent()                     {}
func (Reordered) isEvent()                   {}
