package core

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

type ID string

type State struct {
	MacHome            string       `json:"-"`
	AgentsFound        []FoundAgent `json:"-"`
	AgentsFoundKnown   bool         `json:"-"`
	newSpaceAgentMoved bool
	Spaces             []Space `json:"spaces"`
	Agents             []Agent `json:"agents"`

	DemoUnfinished bool `json:"demoUnfinished,omitempty"`
	DemoPlaying    bool `json:"-"`

	ActiveSpaceID    ID `json:"activeSpaceId"`
	ActiveWorktreeID ID `json:"activeWorktreeId"`

	Sidebar         Sidebar             `json:"sidebar"`
	RightSidebar    RightSidebar        `json:"rightSidebar,omitzero"`
	BottomRow       BottomRow           `json:"bottomRow,omitzero"`
	ShipStepsWidth  int                 `json:"shipStepsWidth,omitempty"`
	ToolWindows     []ToolWindowPlace   `json:"toolWindows,omitempty"`
	OpenToolWindows []string            `json:"openToolWindows"`
	ServersDeclined []string            `json:"serversDeclined,omitempty"`
	Settings        Settings            `json:"settings"`
	Usage           Usage               `json:"usage,omitzero"`
	AccountUsage    map[ID]AccountMeter `json:"accountUsage,omitempty"`
	UsageRecord     UsageRecord         `json:"usageRecord,omitzero"`
	UsageTabRev     uint64              `json:"-"`
	Sandboxing      SandboxSettings     `json:"sandboxing,omitzero"`
	ScriptAsks      []ScriptAsk         `json:"-"`
	GitAsks         []GitAsk            `json:"-"`

	Recent []RecentTab `json:"recent,omitempty"`

	Nav Nav `json:"nav,omitzero"`

	History            []HistoryEntry   `json:"history,omitempty"`
	HistorySeq         int              `json:"historySeq,omitempty"`
	HistorySeen        time.Time        `json:"historySeen,omitzero"`
	PRNews             []PRNews         `json:"prNews,omitempty"`
	MutedPRs           []PRKey          `json:"mutedPrs,omitempty"`
	PRMemory           []PRSpaceMemory  `json:"prMemory,omitempty"`
	SettingsHistory    []SettingsChange `json:"settingsHistory,omitempty"`
	SettingsHistoryRev int              `json:"-"`

	Notices        []Notice               `json:"-"`
	PushDialog     ID                     `json:"-"`
	Removed        []RemovedWorktree      `json:"removed,omitempty"`
	RemoveAsk      *RemoveAsk             `json:"-"`
	SignIn         ID                     `json:"-"`
	ClosedSpaces   []ClosedSpace          `json:"-"`
	FirstTabs      map[string]NewWorktree `json:"-"`
	StartLoad      *StartLoad             `json:"-"`
	ShipDrafts     map[ID]bool            `json:"-"`
	ShipDraftErrs  map[ID]string          `json:"-"`
	ShipUnread     map[ID]int             `json:"-"`
	Regen          map[ID][]RegenResult   `json:"-"`
	ShipScans      map[ID]ShipScan        `json:"-"`
	Pings          []Ping                 `json:"-"`
	ClaudeCantFork *ClaudeVersion         `json:"-"`

	WindowAway   bool      `json:"-"`
	SeenTab      ID        `json:"-"`
	SeenSince    time.Time `json:"-"`
	SeenOverview bool      `json:"-"`
	KeptUnread   ID        `json:"-"`

	Overview Overview `json:"overview,omitzero"`

	Concierge        Concierge             `json:"concierge,omitzero"`
	Approvals        []ApprovalCard        `json:"approvals,omitempty"`
	ShellGrants      []ShellGrant          `json:"-"`
	SessionAllow     map[ApprovalKind]bool `json:"-"`
	TakenBackThisRun map[ID]bool           `json:"-"`
	MCP              MCPState              `json:"mcp,omitzero"`
	PRWaits          map[ID]PRWait         `json:"-"`
	PRHandled        map[ID]PRHandled      `json:"prHandled,omitempty"`
	SendPicks        map[ID]SendTarget     `json:"-"`
	UsageLately      []UsageLately         `json:"usageLately,omitempty"`
	UsageReadAt      map[ID]time.Time      `json:"-"`
	Budgets          []Budget              `json:"budgets,omitempty"`
	Allowances       []Allowance           `json:"allowances,omitempty"`
	usageTold        []paceTold
	While            *BudgetWhile `json:"budgetWhile,omitempty"`
	FileTrees        FileTrees    `json:"fileTrees,omitzero"`
	runtimeID        int

	LastID int `json:"lastId"`
}

type Sidebar struct {
	Collapsed         bool      `json:"collapsed,omitempty"`
	Width             int       `json:"width"`
	AgentsGrouped     bool      `json:"agentsGrouped"`
	AgentsSort        AgentSort `json:"agentsSort"`
	AgentsHideSaid    bool      `json:"agentsHideSaid,omitempty"`
	AgentsHideIdle    bool      `json:"agentsHideIdle,omitempty"`
	AgentsHideWorking bool      `json:"agentsHideWorking,omitempty"`
	AgentsFolded      []ID      `json:"agentsFolded,omitempty"`
	SpacesHeight      int       `json:"spacesHeight,omitempty"`
}

func (sb Sidebar) AgentsGroupFolded(space ID) bool {
	return slices.Contains(sb.AgentsFolded, space)
}

func (sb Sidebar) HidesStatus(st Status) bool {
	return st == Idle && sb.AgentsHideIdle || st == Working && sb.AgentsHideWorking
}

type RightSidebar struct {
	Width     int `json:"width,omitempty"`
	TopHeight int `json:"topHeight,omitempty"`
}

type BottomRow struct {
	Height int `json:"height,omitempty"`
	Split  int `json:"split,omitempty"`
}

const MaxBottomRowShare = 1000

type ToolWindowPlace struct {
	Window string `json:"window"`
	Dock   string `json:"dock"`
}

const (
	DockLeftTop     = "left-top"
	DockLeftBottom  = "left-bottom"
	DockRightTop    = "right-top"
	DockRightBottom = "right-bottom"
	DockBottomLeft  = "bottom-left"
	DockBottomRight = "bottom-right"
)

var Docks = []string{DockLeftTop, DockLeftBottom, DockBottomLeft, DockRightTop, DockRightBottom, DockBottomRight}

const FindHistoryLimit = 20

const (
	LiveAnimated = "animated"
	LiveStatic   = "static"
	LiveOff      = "off"
)

const (
	AppearanceAuto  = "auto"
	AppearanceLight = "light"
	AppearanceDark  = "dark"
)

const (
	TerminalColoursMatch = "match"
	TerminalColoursDark  = "dark"
)

type Settings struct {
	MCP                   MCPSettingsApp        `json:"mcp,omitzero"`
	Permissions           PermissionSettings    `json:"permissions,omitzero"`
	Clone                 CloneSettings         `json:"clone,omitzero"`
	GitLabHosts           []string              `json:"gitLabHosts,omitempty"`
	ViewedSyncOff         bool                  `json:"viewedSyncOff,omitempty"`
	KeymapPreset          string                `json:"keymapPreset,omitempty"`
	Keybindings           map[string]string     `json:"keybindings,omitempty"`
	SoundOff              bool                  `json:"soundOff,omitempty"`
	ToastOff              bool                  `json:"toastOff,omitempty"`
	SoundDone             string                `json:"soundDone,omitempty"`
	SoundInput            string                `json:"soundRequest,omitempty"`
	SoundMessage          string                `json:"soundMessage,omitempty"`
	AnalyticsOff          bool                  `json:"analyticsOff,omitempty"`
	AskNotToTrack         bool                  `json:"askNotToTrack,omitempty"`
	NoticeOff             bool                  `json:"noticeOff,omitempty"`
	PulseOff              bool                  `json:"pulseOff,omitempty"`
	DockBadgeOff          bool                  `json:"dockBadgeOff,omitempty"`
	PRNotifyOff           bool                  `json:"prNotifyOff,omitempty"`
	PRCommentsOff         bool                  `json:"prCommentsOff,omitempty"`
	PRBots                bool                  `json:"prBots,omitempty"`
	PRReviewsOff          bool                  `json:"prReviewsOff,omitempty"`
	PRChecksOff           bool                  `json:"prChecksOff,omitempty"`
	PRWeakChecks          bool                  `json:"prWeakChecks,omitempty"`
	PRAfterMergeOff       bool                  `json:"prAfterMergeOff,omitempty"`
	PRChecksPassOff       bool                  `json:"prChecksPassOff,omitempty"`
	PRAfterMergePassOff   bool                  `json:"prAfterMergePassOff,omitempty"`
	PRAfterPushOff        bool                  `json:"prAfterPushOff,omitempty"`
	PRReviewAskOff        bool                  `json:"prReviewAskOff,omitempty"`
	SoundPR               string                `json:"soundPr,omitempty"`
	PRNotifyIntroduced    bool                  `json:"prNotifyIntroduced,omitempty"`
	MutedUntil            time.Time             `json:"pausedUntil,omitzero"`
	MuteNoEnd             bool                  `json:"muteNoEnd,omitempty"`
	MutedAt               time.Time             `json:"mutedAt,omitzero"`
	RemoveWorktree        RemoveWorktreeOptions `json:"removeWorktree,omitzero"`
	BetaOff               []BetaFeature         `json:"betaOff,omitempty"`
	BlockAgentEscape      bool                  `json:"blockAgentEscape,omitempty"`
	InterfaceZoom         int                   `json:"interfaceZoom,omitempty"`
	NoCopyOnSelect        bool                  `json:"noCopyOnSelect,omitempty"`
	TerminalFontSize      float64               `json:"terminalFontSize,omitempty"`
	TerminalFont          string                `json:"terminalFont,omitempty"`
	TerminalWeight        string                `json:"terminalWeight,omitempty"`
	TerminalThickness     int                   `json:"terminalThickness,omitempty"`
	UsageHidden           bool                  `json:"usageHidden,omitempty"`
	UsageCompact          bool                  `json:"usageCompact,omitempty"`
	UsageWarn             int                   `json:"usageWarn,omitempty"`
	UsageAlert            int                   `json:"usageAlert,omitempty"`
	UsageAlertsOff        bool                  `json:"usageAlertsOff,omitempty"`
	UsagePaceOff          bool                  `json:"usagePaceOff,omitempty"`
	UsageResetOff         bool                  `json:"usageResetOff,omitempty"`
	UsageShares           bool                  `json:"usageShares,omitempty"`
	SoundUsage            string                `json:"soundUsage,omitempty"`
	UsageBurst            UsageRule             `json:"usageBurst,omitzero"`
	UsageDay              UsageRule             `json:"usageDay,omitzero"`
	CloseGrace            int                   `json:"closeGrace,omitempty"`
	CloseGraceOff         bool                  `json:"closeGraceOff,omitempty"`
	CleanExitKeepsTab     bool                  `json:"cleanExitKeepsTab,omitempty"`
	SendPause             int                   `json:"sendPause,omitempty"`
	SendPauseOff          bool                  `json:"sendPauseOff,omitempty"`
	WorkingPause          int                   `json:"workingPause,omitempty"`
	WorkingPauseOff       bool                  `json:"workingPauseOff,omitempty"`
	FixedShellTitles      bool                  `json:"fixedShellTitles,omitempty"`
	FixedAgentTitles      bool                  `json:"fixedAgentTitles,omitempty"`
	InterruptWorking      bool                  `json:"interruptWorking,omitempty"`
	AfterRestart          string                `json:"afterRestart,omitempty"`
	ResumePrompt          string                `json:"resumePrompt,omitempty"`
	SleepAfter            *time.Duration        `json:"sleepAfter,omitempty"`
	NoShellRerun          bool                  `json:"noShellRerun,omitempty"`
	ShellIntegrationOff   bool                  `json:"shellIntegrationOff,omitempty"`
	TypedAgentsPlain      bool                  `json:"typedAgentsPlain,omitempty"`
	NoLocalCommands       bool                  `json:"noLocalCommands,omitempty"`
	NoCommandLog          bool                  `json:"noCommandLog,omitempty"`
	RemoveForeground      bool                  `json:"removeForeground,omitempty"`
	PushNoCheck           bool                  `json:"pushNoCheck,omitempty"`
	PushNoReuse           bool                  `json:"pushNoReuse,omitempty"`
	PushShowOutput        bool                  `json:"pushShowOutput,omitempty"`
	FindHistory           []string              `json:"findHistory,omitempty"`
	FindCase              bool                  `json:"findCase,omitempty"`
	FindWords             bool                  `json:"findWords,omitempty"`
	FindRegex             bool                  `json:"findRegex,omitempty"`
	DiffFontSize          float64               `json:"diffFontSize,omitempty"`
	DiffWrap              bool                  `json:"diffWrap,omitempty"`
	DiffUnified           bool                  `json:"diffUnified,omitempty"`
	DiffRendered          bool                  `json:"diffRendered,omitempty"`
	DiffRenderedHTML      bool                  `json:"diffRenderedHTML,omitempty"`
	LiveChanges           string                `json:"liveChanges,omitempty"`
	Appearance            string                `json:"appearance,omitempty"`
	UIFont                string                `json:"uiFont,omitempty"`
	TerminalColours       string                `json:"terminalColours,omitempty"`
	ClaudeThemeHintOff    bool                  `json:"claudeThemeHintOff,omitempty"`
	PasteTipSeen          bool                  `json:"pasteTipSeen,omitempty"`
	ChangesStaged         bool                  `json:"changesStaged,omitempty"`
	ChangesSort           ChangesSort           `json:"changesSort,omitempty"`
	ChangesPreviewOff     bool                  `json:"changesPreviewOff,omitempty"`
	CommitMessages        []string              `json:"commitMessages,omitempty"`
	ChangesShowReviewed   bool                  `json:"changesShowReviewed,omitempty"`
	ChangesShowGenerated  bool                  `json:"changesShowGenerated,omitempty"`
	ChangesShowIdentical  bool                  `json:"changesShowIdentical,omitempty"`
	CommitFormHidden      bool                  `json:"commitFormHidden,omitempty"`
	PRSort                ChangesSort           `json:"prSort,omitempty"`
	PRShowReviewed        bool                  `json:"prShowReviewed,omitempty"`
	PRShowGenerated       bool                  `json:"prShowGenerated,omitempty"`
	PRShowIdentical       bool                  `json:"prShowIdentical,omitempty"`
	PRTree                bool                  `json:"prTree,omitempty"`
	Channels              bool                  `json:"channels,omitempty"`
	Editor                EditorSettings        `json:"editor,omitzero"`
	BatchIntroDone        bool                  `json:"batchIntroDone,omitempty"`
	BatchBalloonDone      bool                  `json:"batchBalloonDone,omitempty"`
	Review                ReviewSettings        `json:"review,omitzero"`
	Concierge             ConciergeSettings     `json:"concierge,omitzero"`
	Freshness             FreshnessSettings     `json:"freshness,omitzero"`
	Perf                  PerfSettings          `json:"perf,omitzero"`
	Accounts              []Account             `json:"accounts,omitempty"`
	DefaultAccounts       map[string]ID         `json:"defaultAccounts,omitempty"`
	AgentTypes            []AgentType           `json:"agentTypes,omitempty"`
	AgentsNotOffered      []string              `json:"agentsNotOffered,omitempty"`
	AccountsMigrated      bool                  `json:"accountsMigrated,omitempty"`
	AgentsAskSaid         bool                  `json:"agentsAskSaid,omitempty"`
	NewSpaceAgent         string                `json:"newSpaceAgent,omitempty"`
	NewSpaceAgentMigrated bool                  `json:"newSpaceAgentMigrated,omitempty"`
	OldHooksSaid          bool                  `json:"oldHooksSaid,omitempty"`
}

const (
	MinInterfaceZoom  = 80
	MaxInterfaceZoom  = 160
	InterfaceZoomStep = 10
)

const (
	MinTerminalFontSize = 8
	MaxTerminalFontSize = 32
)

const (
	MinTerminalThickness = -3
	MaxTerminalThickness = 3
)

type RemoveWorktreeOptions struct {
	Force        bool `json:"force,omitempty"`
	DeleteBranch bool `json:"deleteBranch,omitempty"`
	Remember     bool `json:"remember,omitempty"`
}

type News string

const (
	NewsStarted     News = "started"
	NewsFinished    News = "finished"
	NewsAsked       News = "asked"
	NewsInterrupted News = "interrupted"
)

type AgentSort string

const (
	SortByRecent AgentSort = "recent"
	SortBySpace  AgentSort = "space"
)

func (s *AgentSort) UnmarshalJSON(b []byte) error {
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v == "priority" {
		v = string(SortByRecent)
	}
	*s = AgentSort(v)
	return nil
}

type Space struct {
	ID                 ID                   `json:"id"`
	Name               string               `json:"name"`
	Path               string               `json:"path"`
	RepoPath           string               `json:"repoPath,omitempty"`
	Collapsed          bool                 `json:"collapsed"`
	Worktrees          []Worktree           `json:"worktrees"`
	LegacyAgentCommand string               `json:"agentCommand,omitempty"`
	AgentRuns          AgentKind            `json:"agentRuns,omitempty"`
	Sandbox            Sandbox              `json:"sandbox,omitzero"`
	Team               TeamSettings         `json:"team,omitzero"`
	SandboxFiled       bool                 `json:"sandboxFiled,omitempty"`
	SandboxFrom        SandboxSource        `json:"sandboxFrom,omitempty"`
	SandboxRepo        *Sandbox             `json:"sandboxRepo,omitempty"`
	SandboxRepoHash    string               `json:"sandboxRepoHash,omitempty"`
	SandboxKept        string               `json:"sandboxKept,omitempty"`
	ReviewProject      bool                 `json:"reviewProject,omitempty"`
	TaskDraft          string               `json:"taskDraft,omitempty"`
	TaskDraftImages    []PromptImage        `json:"taskDraftImages,omitempty"`
	TaskModels         map[AgentKind]string `json:"taskModels,omitempty"`
	Account            string               `json:"account,omitempty"`
	AccountMine        bool                 `json:"accountMine,omitempty"`
	Accounts           []Account            `json:"accounts,omitempty"`
	AccountsSeen       map[string]string    `json:"accountsSeen,omitempty"`
	MCP                MCPSettings          `json:"mcp,omitzero"`
	MCPMine            []string             `json:"mcpMine,omitempty"`
	GitHub             []GitHubGrantRow     `json:"github,omitempty"`
	AgentToolsOff      bool                 `json:"agentToolsOff,omitempty"`
	UnseenCommand      string               `json:"unseenCommand,omitempty"`
	UnseenWhy          string               `json:"unseenWhy,omitempty"`
	Run                string               `json:"run,omitempty"`
	RunMine            bool                 `json:"runMine,omitempty"`
	NoGit              bool                 `json:"noGit,omitempty"`
}

type Notice struct {
	ID               ID
	Title            string
	Body             string
	Code             string
	Retry            Command
	SpacePath        string
	Open             Command
	OpenLabel        string
	OpenInBody       bool
	Info             bool
	Until            time.Time
	Kind             string
	WorktreeID       ID
	SpaceID          ID
	AccountID        ID
	PaneIDs          []ID
	Branch           string
	Progress         *NoticeProgress
	Row              ID
	Actions          []NoticeAction
	ActionsFirst     bool
	TabIDs           []ID
	Hidden           bool
	Held             bool
	Left             time.Duration
	AtOnce           *AtOnceRun
	Reason, ReasonBy string
	Rows             []NoticeRow
	Asks             bool
}

type NoticeRow struct {
	Kind, Value string
	Lost, Mono  bool
}

type Worktree struct {
	ID            ID            `json:"id"`
	Name          string        `json:"name,omitempty"`
	Branch        string        `json:"branch"`
	Path          string        `json:"path"`
	Tabs          []Tab         `json:"tabs"`
	ActiveTabID   ID            `json:"activeTabId"`
	Changes       Changes       `json:"changes,omitzero"`
	Review        Review        `json:"review,omitzero"`
	PR            PRView        `json:"pr,omitzero"`
	Push          PushTarget    `json:"push,omitzero"`
	GitHubGrants  []GitHubGrant `json:"githubGrants,omitempty"`
	From          *PRSource     `json:"from,omitempty"`
	Issue         string        `json:"issue,omitempty"`
	Parent        ID            `json:"parent,omitempty"`
	Base          string        `json:"base,omitempty"`
	AskedBy       ID            `json:"askedBy,omitempty"`
	AskedStopped  bool          `json:"askedStopped,omitempty"`
	Unnamed       bool          `json:"unnamed,omitempty"`
	RemoveOnMerge *MergeRemoval `json:"removeOnMerge,omitempty"`
	Removing      bool          `json:"-"`
	Gone          bool          `json:"-"`
	Deleted       []DeletedFile `json:"deleted,omitempty"`
	UserEdited    []string      `json:"userEdited,omitempty"`
	Made          []MadeCommit  `json:"made,omitempty"`
	ShipCard      ID            `json:"-"`
}

type DeletedFile struct {
	Path    string `json:"path"`
	Trashed string `json:"trashed,omitempty"`
}

type PRSource struct {
	Remote   string `json:"remote,omitempty"`
	Number   int    `json:"number,omitempty"`
	Repo     string `json:"repo,omitempty"`
	Head     string `json:"head,omitempty"`
	HeadRepo string `json:"headRepo,omitempty"`
}

func (p PRSource) SameRepo() bool {
	return p.HeadRepo == "" || p.Repo == "" || strings.EqualFold(p.HeadRepo, p.Repo)
}

func (w Worktree) PushTo() PushTarget {
	t := w.Push
	if t.Remote == "" {
		t.Remote = "origin"
	}
	if t.Branch == "" {
		t.Branch = w.Branch
	}
	return t
}

func (w Worktree) DisplayName() string {
	if w.Name != "" {
		return w.Name
	}
	return w.Branch
}

type Tab struct {
	ID           ID          `json:"id"`
	Title        string      `json:"title"`
	Panes        []Pane      `json:"panes"`
	Renamed      bool        `json:"renamed,omitempty"`
	Layout       *LayoutNode `json:"layout,omitempty"`
	ActivePaneID ID          `json:"activePaneId,omitempty"`
	LastPaneID   ID          `json:"lastPaneId,omitempty"`
	Zoomed       bool        `json:"zoomed,omitempty"`
}

type Pane struct {
	Blocks                 []PaneBlock       `json:"-"`
	ID                     ID                `json:"id"`
	Kind                   PaneKind          `json:"kind"`
	Name                   string            `json:"name"`
	AgentID                ID                `json:"agentId"`
	Renamed                bool              `json:"renamed,omitempty"`
	Title                  string            `json:"title,omitempty"`
	SessionID              string            `json:"sessionId,omitempty"`
	Saved                  bool              `json:"saved,omitempty"`
	Command                string            `json:"command,omitempty"`
	AgentDir               string            `json:"agentDir,omitempty"`
	Cwd                    string            `json:"cwd,omitempty"`
	Running                ShellRun          `json:"running,omitzero"`
	Rerun                  Rerun             `json:"rerun,omitzero"`
	Ended                  *CommandEnd       `json:"ended,omitempty"`
	Cmd                    *RunningCmd       `json:"-"`
	Waiting                *MayWait          `json:"-"`
	PastBento              *PastBento        `json:"-"`
	PR                     int               `json:"pr,omitempty"`
	Link                   string            `json:"link,omitempty"`
	Pushed                 *Pushed           `json:"pushed,omitempty"`
	Path                   string            `json:"path,omitempty"`
	Pinned                 bool              `json:"pinned,omitempty"`
	Line                   int               `json:"line,omitempty"`
	Col                    int               `json:"col,omitempty"`
	Goto                   int               `json:"-"`
	Past                   *PastRev          `json:"-"`
	Wrap                   string            `json:"wrap,omitempty"`
	MDView                 string            `json:"mdView,omitempty"`
	Scratch                bool              `json:"scratch,omitempty"`
	Compose                string            `json:"compose,omitempty"`
	Service                string            `json:"service,omitempty"`
	ShowsSpace             ID                `json:"showsSpace,omitempty"`
	View                   string            `json:"view,omitempty"`
	ShipFile               string            `json:"shipFile,omitempty"`
	StartError             string            `json:"-"`
	StartErrorFile         string            `json:"-"`
	StartErrorConversation bool              `json:"-"`
	HeldCommand            string            `json:"-"`
	ManagedMCP             bool              `json:"-"`
	NoEffort               string            `json:"-"`
	MCP                    []MCPServerUse    `json:"-"`
	Started                []CommandLine     `json:"-"`
	InSandbox              bool              `json:"inSandbox,omitempty"`
	Sandbox                PaneSandbox       `json:"-"`
	Starting               AgentStart        `json:"-"`
	LastStart              AgentStart        `json:"-"`
	SandboxPick            *SandboxType      `json:"sandboxPick,omitempty"`
	MainGit                MainGitAnswer     `json:"mainGit,omitempty"`
	LeftInSandbox          *LeftConversation `json:"leftInSandbox,omitempty"`
	AgentPick              string            `json:"agentPick,omitempty"`
	AgentRan               AgentKind         `json:"agentRan,omitempty"`
	Effort                 string            `json:"effort,omitempty"`
	Model                  string            `json:"model,omitempty"`
	AccountPick            ID                `json:"accountPick,omitempty"`
	ProviderPicks          map[Provider]ID   `json:"providerPicks,omitempty"`
	AccountRan             ID                `json:"accountRan,omitempty"`
	AccountNext            ID                `json:"accountNext,omitempty"`
	AccountNextFrom        ChoiceFrom        `json:"accountNextFrom,omitempty"`
	AccountFrom            ID                `json:"accountFrom,omitempty"`
	MovedAtOnce            bool              `json:"-"`
	RestartNext            *PendingRestart   `json:"-"`
	ContinueNext           *PendingContinue  `json:"continueNext,omitempty"`
	ContinueWords          string            `json:"-"`
	Fork                   *ForkOf           `json:"fork,omitempty"`
	Grants                 []PaneGrant       `json:"grants,omitempty"`
	Allows                 map[string]int    `json:"allows,omitempty"`
}

type WorktreeInfo struct {
	Branch string
	Path   string
	Main   bool
	Base   string
}

type PaneKind string

const (
	PaneAgent     PaneKind = "agent"
	PaneShell     PaneKind = "shell"
	PaneTask      PaneKind = "task"
	PaneConcierge PaneKind = "concierge"
)

type Agent struct {
	ID            ID                 `json:"id"`
	Name          string             `json:"name"`
	SpaceID       ID                 `json:"spaceId"`
	WorktreeID    ID                 `json:"worktreeId"`
	TabID         ID                 `json:"tabId"`
	PaneID        ID                 `json:"paneId"`
	Status        Status             `json:"status"`
	StartHeld     bool               `json:"-"`
	LastEventAt   time.Time          `json:"lastEventAt,omitzero"`
	LastNews      News               `json:"lastNews,omitempty"`
	DoneAt        time.Time          `json:"seenAt,omitzero"`
	DoneByLook    bool               `json:"doneByLook,omitempty"`
	TurnAt        time.Time          `json:"turnAt,omitzero"`
	TurnPrompted  bool               `json:"turnPrompted,omitempty"`
	TurnStopped   bool               `json:"turnStopped,omitempty"`
	ResultAt      time.Time          `json:"resultAt,omitzero"`
	OutboxHeld    bool               `json:"-"`
	Unsent        bool               `json:"-"`
	Model         string             `json:"model,omitempty"`
	ContextUsed   int                `json:"contextUsed,omitempty"`
	Cost          float64            `json:"cost,omitempty"`
	CostKnown     bool               `json:"costKnown,omitempty"`
	APIDuration   time.Duration      `json:"apiDuration,omitempty"`
	Activity      string             `json:"-"`
	ActivityAt    time.Time          `json:"-"`
	Prompting     bool               `json:"-"`
	Running       []string           `json:"running,omitempty"`
	CutWaiting    []string           `json:"cutWaiting,omitempty"`
	Asleep        bool               `json:"asleep,omitempty"`
	AsleepAt      time.Time          `json:"asleepAt,omitzero"`
	Scheduled     bool               `json:"-"`
	API           APITrouble         `json:"-"`
	Waiting       Waiting            `json:"-"`
	LastReply     string             `json:"-"`
	LeftLine      string             `json:"leftLine,omitempty"`
	Verdict       string             `json:"verdict,omitempty"`
	Said          *AgentReply        `json:"said,omitempty"`
	Prompted      *TurnPrompt        `json:"prompted,omitempty"`
	Shells        int                `json:"shells,omitempty"`
	ShellCommands []string           `json:"-"`
	Subagents     int                `json:"-"`
	Ready         bool               `json:"-"`
	Resuming      bool               `json:"-"`
	StartedAt     time.Time          `json:"-"`
	Edited        []string           `json:"edited,omitempty"`
	EditedAt      time.Time          `json:"editedAt,omitzero"`
	Outbox        []OutboxItem       `json:"outbox,omitempty"`
	UsedBefore    map[string]float64 `json:"usedBefore,omitempty"`
	Hold          *UsageHold         `json:"hold,omitempty"`
	LastHeld      *HeldSpan          `json:"lastHeld,omitempty"`
	UsageSaid     *UsageSaid         `json:"usageSaid,omitempty"`
	Uncounted     *Uncounted         `json:"uncounted,omitempty"`
}

func (ag Agent) OrderAt() time.Time {
	if ag.TurnAt.After(ag.LastEventAt) {
		return ag.TurnAt
	}
	return ag.LastEventAt
}

func PlainSessionID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for i := 0; i < len(id); i++ {
		switch c := id[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case (c == '-' || c == '_') && i > 0:
		default:
			return false
		}
	}
	return true
}

var NewSessionID = func() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (s *State) newID(prefix string) ID {
	s.LastID++
	return ID(fmt.Sprintf("%s%d", prefix, s.LastID))
}

func (s *State) space(id ID) *Space {
	for i := range s.Spaces {
		if s.Spaces[i].ID == id {
			return &s.Spaces[i]
		}
	}
	return nil
}

func (s *State) Worktree(id ID) (Worktree, bool) {
	if _, wt := s.worktree(id); wt != nil {
		return *wt, true
	}
	return Worktree{}, false
}

func (s *State) worktree(id ID) (*Space, *Worktree) {
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			if s.Spaces[i].Worktrees[j].ID == id {
				return &s.Spaces[i], &s.Spaces[i].Worktrees[j]
			}
		}
	}
	return nil, nil
}

func (s *State) tab(id ID) (*Space, *Worktree, *Tab) {
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			wt := &s.Spaces[i].Worktrees[j]
			for k := range wt.Tabs {
				if wt.Tabs[k].ID == id {
					return &s.Spaces[i], wt, &wt.Tabs[k]
				}
			}
		}
	}
	return nil, nil, nil
}

func (s *State) pane(id ID) *Pane {
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			for k := range s.Spaces[i].Worktrees[j].Tabs {
				panes := s.Spaces[i].Worktrees[j].Tabs[k].Panes
				for p := range panes {
					if panes[p].ID == id {
						return &panes[p]
					}
				}
			}
		}
	}
	return nil
}

func (s *State) Pane(id ID) (Space, Worktree, Pane, bool) {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			for k := range wt.Tabs {
				panes := wt.Tabs[k].Panes
				for p := range panes {
					if panes[p].ID == id {
						return *sp, *wt, panes[p], true
					}
				}
			}
		}
	}
	return Space{}, Worktree{}, Pane{}, false
}

func (s *State) agent(id ID) *Agent {
	for i := range s.Agents {
		if s.Agents[i].ID == id {
			return &s.Agents[i]
		}
	}
	return nil
}

func (s *State) PanePlace(id ID) (*Space, *Worktree, *Tab, *Pane) {
	sp, wt, t := s.tabOfPane(id)
	if t == nil {
		return nil, nil, nil, nil
	}
	return sp, wt, t, t.pane(id)
}

func (s *State) AgentPtr(paneID ID) *Agent { return s.agentByPane(paneID) }

func (s *State) agentByPane(paneID ID) *Agent {
	for i := range s.Agents {
		if s.Agents[i].PaneID == paneID {
			return &s.Agents[i]
		}
	}
	return nil
}

func (s *State) Space(id ID) (Space, bool) {
	sp := s.space(id)
	if sp == nil {
		return Space{}, false
	}
	return *sp, true
}

func (s *State) SpaceByName(name string) (Space, bool) {
	for _, sp := range s.Spaces {
		if sp.Name == name {
			return sp, true
		}
	}
	return Space{}, false
}

func (s *State) Agent(id ID) (Agent, bool) {
	a := s.agent(id)
	if a == nil {
		return Agent{}, false
	}
	return *a, true
}

func (s *State) AgentForPane(paneID ID) (Agent, bool) {
	a := s.agentByPane(paneID)
	if a == nil {
		return Agent{}, false
	}
	return *a, true
}

func (s *State) ActiveWorktree() (Worktree, bool) {
	_, wt := s.worktree(s.ActiveWorktreeID)
	if wt == nil {
		return Worktree{}, false
	}
	return *wt, true
}

func (s *State) ActiveTab() (Tab, bool) {
	_, wt := s.worktree(s.ActiveWorktreeID)
	if wt == nil {
		return Tab{}, false
	}
	for _, t := range wt.Tabs {
		if t.ID == wt.ActiveTabID {
			return t, true
		}
	}
	return Tab{}, false
}

func (s *State) SpaceStatus(spaceID ID) Status {
	return s.worstOf(func(a *Agent) bool { return a.SpaceID == spaceID })
}

func (s *State) WorktreeStatus(worktreeID ID) Status {
	return s.worstOf(func(a *Agent) bool { return a.WorktreeID == worktreeID })
}

func (s *State) TabStatus(tabID ID) Status {
	return s.worstOf(func(a *Agent) bool { return a.TabID == tabID })
}

type UsageLimit struct {
	Kind     string    `json:"kind"`
	Scope    string    `json:"scope,omitempty"`
	Percent  float64   `json:"percent"`
	ResetsAt time.Time `json:"resetsAt"`
}

func (l UsageLimit) Label() string {
	switch l.Kind {
	case "session":
		if l.Scope != "" {
			return l.Scope + " 5h"
		}
		return "5h"
	case "weekly_all":
		return "wk"
	case "spend":
		return "$"
	case "weekly_scoped":
		if l.Scope != "" {
			return l.Scope
		}
	}
	return l.Kind
}

func (l UsageLimit) Name() string {
	switch l.Kind {
	case "session":
		if l.Scope != "" {
			return "Session (" + l.Scope + ")"
		}
		return "Session (5h)"
	case "weekly_all":
		return "Week (all models)"
	case "spend":
		return "Spend limit"
	case "weekly_scoped":
		if l.Scope != "" {
			return "Week (" + l.Scope + ")"
		}
	}
	return l.Kind
}

func (l UsageLimit) Length() time.Duration {
	if l.Kind == "session" {
		return 5 * time.Hour
	}
	return 7 * 24 * time.Hour
}

func (l UsageLimit) Key() string {
	if l.Scope == "" {
		return l.Kind
	}
	return l.Kind + ":" + l.Scope
}

type UsageRow struct {
	Key     string  `json:"key"`
	Name    string  `json:"name"`
	Percent float64 `json:"percent"`
}

type UsageSnapshot struct {
	At        time.Time    `json:"at"`
	Plan      string       `json:"plan,omitempty"`
	Limits    []UsageLimit `json:"limits"`
	Breakdown []UsageRow   `json:"breakdown,omitempty"`
}

func (s UsageSnapshot) Limit(key string) (UsageLimit, bool) {
	for _, l := range s.Limits {
		if l.Key() == key {
			return l, true
		}
	}
	return UsageLimit{}, false
}

type WaitKind int

const (
	WaitNone WaitKind = iota
	WaitPermission
	WaitQuestion
	WaitPlan
	WaitCard
	WaitSignIn
	WaitPR
	WaitStart
	WaitRead
	WaitHold
)

func (k WaitKind) String() string {
	switch k {
	case WaitPermission:
		return "permission"
	case WaitQuestion:
		return "question"
	case WaitPlan:
		return "plan"
	case WaitCard:
		return "approval"
	case WaitSignIn:
		return "sign-in"
	case WaitPR:
		return "pull request"
	case WaitStart:
		return "start"
	case WaitRead:
		return "read"
	case WaitHold:
		return "hold"
	}
	return ""
}

type Waiting struct {
	Kind    WaitKind
	Detail  string
	Ship    bool    `json:"ship,omitempty"`
	Commit  bool    `json:"commit,omitempty"`
	Wider   bool    `json:"wider,omitempty"`
	PRWords PRWords `json:"prWords,omitzero"`
}

func (w Waiting) Words() (what, detail string) {
	switch w.Kind {
	case WaitPermission:
		return "Needs permission", w.Detail
	case WaitQuestion:
		if w.Detail == "" {
			return "Asks a question", ""
		}
		return "Asks:", w.Detail
	case WaitPlan:
		return "Plan ready", w.Detail
	case WaitCard:
		if w.Ship && w.Commit {
			return "Wants to commit", w.Detail
		}
		if w.Ship {
			return "Wants to ship", w.Detail
		}
		return "Wants to make changes", w.Detail
	case WaitSignIn:
		return "Needs a sign-in", w.Detail
	case WaitRead:
		return "Wants to read", w.Detail
	case WaitHold:
		return "Held", w.Detail
	case WaitPR:
		return capitalise(w.PRWords.PR()) + " needs you", w.Detail
	}
	return "", ""
}
