package core

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type ID string

type State struct {
	StarOffer          *Notice         `json:"-"`
	StarOfferDay       string          `json:"-"`
	SuggestDue         []SuggestionDue `json:"-"`
	suggestTable       SuggestionTable
	suggestStanding    map[string]bool
	opensItself        ID
	Tries              []SandboxTry `json:"-"`
	lookup             *lookupIndex
	boardOwed          bool
	MacHome            string              `json:"-"`
	SecureInput        SecureInput         `json:"-"`
	ComputerAwake      ComputerAwakeStatus `json:"-"`
	HelperSilent       *HelperSilent       `json:"-"`
	Daemon             *Daemon             `json:"-"`
	FirstQuitSaid      bool                `json:"firstQuitSaid,omitempty"`
	stayed             *stayedIndex
	StoppingAll        *StoppingAll   `json:"-"`
	Engines            []EngineFact   `json:"engines,omitempty"`
	Reach              []ReachFact    `json:"-"`
	LocalOS            string         `json:"-"`
	AgentsFound        []FoundAgent   `json:"-"`
	AgentsFoundKnown   bool           `json:"-"`
	RanFolders         []RanFolder    `json:"-"`
	RanFoldersKnown    bool           `json:"-"`
	Adding             []AddingFolder `json:"-"`
	AgentInstalls      []AgentInstall `json:"-"`
	Cut                *CutFiles      `json:"-"`
	newSpaceAgentMoved bool
	Spaces             []Space `json:"spaces"`
	Agents             []Agent `json:"agents"`

	DemoUnfinished        bool `json:"demoUnfinished,omitempty"`
	FirstWindowUnanswered bool `json:"firstWindowUnanswered,omitempty"`
	DemoPlaying           bool `json:"-"`

	ActiveSpaceID    ID             `json:"activeSpaceId"`
	ActiveWorktreeID ID             `json:"activeWorktreeId"`
	CreateFront      *CreateFront   `json:"-"`
	Terminal         TerminalWindow `json:"terminal,omitzero"`

	Sidebar          Sidebar                                  `json:"sidebar"`
	RightSidebar     RightSidebar                             `json:"rightSidebar,omitzero"`
	BottomRow        BottomRow                                `json:"bottomRow,omitzero"`
	ShipStepsWidth   int                                      `json:"shipStepsWidth,omitempty"`
	AskWidth         int                                      `json:"askWidth,omitempty"`
	AskDiffWidth     int                                      `json:"askDiffWidth,omitempty"`
	ToolWindows      []ToolWindowPlace                        `json:"toolWindows,omitempty"`
	OpenToolWindows  []string                                 `json:"openToolWindows"`
	FindWindow       *FindSearch                              `json:"findWindow,omitempty"`
	Feedback         *FeedbackDraft                           `json:"feedback,omitempty"`
	FeedbackUndo     *FeedbackDraft                           `json:"-"`
	FeedbackRun      FeedbackRun                              `json:"-"`
	FeedbackReview   *FeedbackToReview                        `json:"-"`
	ServersDeclined  []string                                 `json:"serversDeclined,omitempty"`
	Settings         Settings                                 `json:"settings"`
	Usage            Usage                                    `json:"usage,omitzero"`
	HelperUsageTaken HelperReading                            `json:"helperUsageTaken,omitzero"`
	AccountUsage     map[ID]AccountMeter                      `json:"accountUsage,omitempty"`
	LimitsAsks       map[ID]LimitsAsk                         `json:"-"`
	SignIns          map[ID]map[SignInPlace]SignInReading     `json:"signIns,omitempty"`
	SignInTroubles   map[ID]map[SignInPlace]SignInReadTrouble `json:"-"`
	PlanSignIns      []PlanSignIn                             `json:"-"`
	SandboxSignIn    SandboxSignInWhere                       `json:"-"`
	UsageRecord      UsageRecord                              `json:"usageRecord,omitzero"`
	UsageTabRev      uint64                                   `json:"-"`
	Sandboxing       SandboxSettings                          `json:"sandboxing,omitzero"`
	ScriptAsks       []ScriptAsk                              `json:"-"`
	ScriptBatches    []ScriptBatch                            `json:"-"`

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

	Notices         []Notice          `json:"-"`
	PushDialog      ID                `json:"-"`
	CommitRefused   ID                `json:"-"`
	Removed         []RemovedWorktree `json:"removed,omitempty"`
	RemoveAsk       *RemoveAsk        `json:"-"`
	Rolling         []RollingRestart  `json:"rolling,omitempty"`
	MacVersionRan   semver.Version    `json:"macVersionRan,omitzero"`
	HelperWaits     string            `json:"helperWaits,omitempty"`
	HelperStops     []time.Time       `json:"-"`
	Reminders       []Reminder        `json:"reminders,omitempty"`
	StartFromAsk    *StartFromAsk     `json:"-"`
	removeAsked     map[ID]RemoveAsk
	removeAskShown  map[ID]bool
	removeAsksNext  []RemoveAsk
	LeftByMoves     []LeftFolder           `json:"leftByMoves,omitempty"`
	MovingWorktrees []ID                   `json:"-"`
	WorktreeMoves   []WorktreeMove         `json:"worktreeMoves,omitempty"`
	StopsClosed     []ClosedStop           `json:"-"`
	SettingAside    []ID                   `json:"-"`
	JoinedHolds     []QuitHold             `json:"-"`
	HoldFailures    []HoldFailure          `json:"-"`
	SetAside        []SetAsideFolder       `json:"setAside,omitempty"`
	SignIn          ID                     `json:"-"`
	ClosedSpaces    []ClosedSpace          `json:"-"`
	RemEnvMains     []RemEnvMainDiff       `json:"-"`
	RemEnvMainSaid  []RemEnvMainSaid       `json:"remEnvMainSaid,omitempty"`
	FirstTabs       map[string]NewWorktree `json:"firstTabs,omitempty"`
	StartLoad       *StartLoad             `json:"-"`
	ShipDrafts      map[ID]bool            `json:"-"`
	ShipDraftErrs   map[ID]string          `json:"-"`
	ShipAsks        map[ID]ShipAsk         `json:"shipAsks,omitempty"`
	ShipUnread      map[ID]int             `json:"-"`
	Regen           map[ID][]RegenResult   `json:"-"`
	ShipScans       map[ID]ShipScan        `json:"-"`
	Pings           []Ping                 `json:"-"`
	ClaudeCantFork  *ClaudeVersion         `json:"-"`

	WindowAway       bool             `json:"-"`
	AwaySince        time.Time        `json:"-"`
	NotifyPermission NotifyPermission `json:"-"`
	SandboxRuns      SandboxRuns      `json:"-"`
	SeenTab          ID               `json:"-"`
	SeenSince        time.Time        `json:"-"`
	SeenOverview     bool             `json:"-"`
	KeptUnread       ID               `json:"-"`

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
	SheetAtQuit      *SheetAtQuit `json:"sheetAtQuit,omitempty"`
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
	AgentsHideAsleep  bool      `json:"agentsHideAsleep,omitempty"`
	AgentsHideIdleDay bool      `json:"agentsHideIdleDay,omitempty"`
	AgentsFolded      []ID      `json:"agentsFolded,omitempty"`
	SpacesHeight      int       `json:"spacesHeight,omitempty"`
}

func (sb Sidebar) AgentsGroupFolded(space ID) bool {
	return slices.Contains(sb.AgentsFolded, space)
}

func (sb Sidebar) HidesStatus(st Status) bool {
	return st == Idle && sb.AgentsHideIdle || st == Working && sb.AgentsHideWorking
}

const IdleDay = 24 * time.Hour

func (sb Sidebar) HidesAny() bool {
	return sb.AgentsHideIdle || sb.AgentsHideWorking || sb.AgentsHideAsleep || sb.AgentsHideIdleDay
}

func (sb Sidebar) HidesAgent(st Status, ag *Agent, now time.Time) bool {
	if sb.HidesStatus(st) {
		return true
	}
	if st != Idle {
		return false
	}
	return sb.AgentsHideAsleep && ag.Asleep || sb.AgentsHideIdleDay && IdleOverADay(ag, now)
}

func IdleOverADay(ag *Agent, now time.Time) bool {
	since := ag.IdleSince()
	return !since.IsZero() && now.Sub(since) >= IdleDay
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
	HostKinds             map[string]ForgeKind  `json:"hostKinds,omitempty"`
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
	KeyTipsOff            bool                  `json:"keyTipsOff,omitempty"`
	HeldKeysOff           bool                  `json:"heldKeysOff,omitempty"`
	KeysAsSymbols         bool                  `json:"keysAsSymbols,omitempty"`
	LastPlaceOff          bool                  `json:"lastPlaceOff,omitempty"`
	AskNotToTrack         bool                  `json:"askNotToTrack,omitempty"`
	OpencodeSignInBoxed   bool                  `json:"opencodeSignInBoxed,omitempty"`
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
	BetaOn                []BetaFeature         `json:"betaOn,omitempty"`
	RemEnvs               []RemEnv              `json:"remoteEnvironments,omitempty"`
	BlockAgentEscape      bool                  `json:"blockAgentEscape,omitempty"`
	InterfaceZoom         int                   `json:"interfaceZoom,omitempty"`
	NoCopyOnSelect        bool                  `json:"noCopyOnSelect,omitempty"`
	NoSecurePrompts       bool                  `json:"noSecurePrompts,omitempty"`
	SecureKeyboardEntry   bool                  `json:"secureKeyboardEntry,omitempty"`
	SecureEntryTold       bool                  `json:"secureEntryTold,omitempty"`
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
	FeedbackIconOff       bool                  `json:"feedbackIconOff,omitempty"`
	SidebarOff            []string              `json:"sidebarOff,omitempty"`
	InterruptWorking      bool                  `json:"interruptWorking,omitempty"`
	AfterRestart          string                `json:"afterRestart,omitempty"`
	ResumePrompt          string                `json:"resumePrompt,omitempty"`
	ComputerAwake         ComputerAwakeSettings `json:"computerAwake,omitzero"`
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
	LiveChanges           string                `json:"liveChanges,omitempty"`
	Appearance            string                `json:"appearance,omitempty"`
	UIFont                string                `json:"uiFont,omitempty"`
	TerminalColours       string                `json:"terminalColours,omitempty"`
	ClaudeThemeHintOff    bool                  `json:"claudeThemeHintOff,omitempty"`
	PasteTipSeen          bool                  `json:"pasteTipSeen,omitempty"`
	UpdateHeldSaid        string                `json:"updateHeldSaid,omitempty"`
	FirstTaskLines        bool                  `json:"firstTaskLines,omitempty"`
	AgentTabUnopened      bool                  `json:"agentTabUnopened,omitempty"`
	SandboxUsed           bool                  `json:"sandboxUsed,omitempty"`
	KeysIntroSeen         bool                  `json:"keysIntroSeen,omitempty"`
	StarAsk               StarAsk               `json:"starAsk,omitzero"`
	Suggestions           SuggestionsRecord     `json:"suggestions,omitzero"`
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
	FilesHideUnchanged    bool                  `json:"filesHideUnchanged,omitempty"`
	ChangedLinesShown     bool                  `json:"changedLinesShown,omitempty"`
	CommitsShown          bool                  `json:"commitsShown,omitempty"`
	OwnBudgetsShown       bool                  `json:"ownBudgetsShown,omitempty"`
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
	MinInterfaceZoom  = 60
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
	ID                 ID                    `json:"id"`
	Name               string                `json:"name"`
	Path               string                `json:"path"`
	RepoPath           string                `json:"repoPath,omitempty"`
	ForgeKind          ForgeKind             `json:"forgeKind,omitempty"`
	ForgeHost          string                `json:"forgeHost,omitempty"`
	Collapsed          bool                  `json:"collapsed"`
	Worktrees          []Worktree            `json:"worktrees"`
	LegacyAgentCommand string                `json:"agentCommand,omitempty"`
	AgentRuns          AgentKind             `json:"agentRuns,omitempty"`
	Ran                []AgentKind           `json:"ran,omitempty"`
	Sandbox            Sandbox               `json:"sandbox,omitzero"`
	Team               TeamSettings          `json:"team,omitzero"`
	Own                map[string]string     `json:"own,omitempty"`
	AllowGiven         *AllowGiven           `json:"allowGiven,omitempty"`
	LocalFinding       *LocalFinding         `json:"localFinding,omitempty"`
	FileError          *SpaceFileError       `json:"-"`
	FileAside          string                `json:"-"`
	SandboxFiled       bool                  `json:"sandboxFiled,omitempty"`
	SandboxFrom        SandboxSource         `json:"sandboxFrom,omitempty"`
	SandboxRepo        *Sandbox              `json:"sandboxRepo,omitempty"`
	SandboxRepoHash    string                `json:"sandboxRepoHash,omitempty"`
	SandboxKept        string                `json:"sandboxKept,omitempty"`
	ReviewProject      bool                  `json:"reviewProject,omitempty"`
	FirstSheet         FirstSheet            `json:"firstSheet,omitempty"`
	FirstTaskSaid      bool                  `json:"firstTaskSaid,omitempty"`
	Starters           bool                  `json:"starters,omitempty"`
	TaskDraft          string                `json:"taskDraft,omitempty"`
	TaskDraftImages    []PromptImage         `json:"taskDraftImages,omitempty"`
	TaskDraftAt        time.Time             `json:"taskDraftAt,omitzero"`
	CancelledStart     *NewWorktree          `json:"cancelledStart,omitempty"`
	StartBack          *StartBack            `json:"startBack,omitempty"`
	TaskModels         map[AgentKind]string  `json:"taskModels,omitempty"`
	TaskPlace          ID                    `json:"taskPlace,omitempty"`
	TaskPlaceKept      bool                  `json:"taskPlaceKept,omitempty"`
	Account            string                `json:"account,omitempty"`
	AccountMine        bool                  `json:"accountMine,omitempty"`
	Accounts           []Account             `json:"accounts,omitempty"`
	AccountsSeen       map[string]string     `json:"accountsSeen,omitempty"`
	MCP                MCPSettings           `json:"mcp,omitzero"`
	MCPMine            []string              `json:"mcpMine,omitempty"`
	GitHub             []GitHubGrantRow      `json:"github,omitempty"`
	Changes            ChangeRules           `json:"changes,omitzero"`
	CardTally          CardTally             `json:"cardTally,omitzero"`
	AgentToolsOff      bool                  `json:"agentToolsOff,omitempty"`
	NewWorktreesOn     ID                    `json:"newWorktreesOn,omitempty"`
	AlwaysForward      []int                 `json:"alwaysForward,omitempty"`
	LastForwards       []LastForward         `json:"lastForwards,omitempty"`
	IgnoredChoices     []IgnoredChoice       `json:"ignoredChoices,omitempty"`
	UnseenCommand      string                `json:"unseenCommand,omitempty"`
	UnseenWhy          string                `json:"unseenWhy,omitempty"`
	Run                string                `json:"run,omitempty"`
	RunMine            bool                  `json:"runMine,omitempty"`
	RunName            string                `json:"runName,omitempty"`
	RunNameMine        bool                  `json:"runNameMine,omitempty"`
	Icon               string                `json:"icon,omitempty"`
	IconMine           bool                  `json:"iconMine,omitempty"`
	Colour             string                `json:"colour,omitempty"`
	ColourMine         bool                  `json:"colourMine,omitempty"`
	NoGit              bool                  `json:"noGit,omitempty"`
	KnownRepos         []string              `json:"knownRepos,omitempty"`
	KnownReposRead     bool                  `json:"knownReposRead,omitempty"`
	StartHooks         map[string]StartHooks `json:"startHooks,omitempty"`
}

type Notice struct {
	ID               ID
	Title            string
	Body             string
	Ends             string
	BodyList         int
	Lead             bool   `json:",omitempty"`
	Caption          string `json:",omitempty"`
	Code             string
	Retry            Command
	RetryBeside      bool `json:",omitempty"`
	SpacePath        string
	Open             Command
	OpenLabel        string
	OpenInBody       bool
	Info             bool
	Line             NoticeLine
	StopSaid         bool
	StoppedPane      ID
	StoppedSaid      string
	Until            time.Time
	Went             string `json:",omitempty"`
	Kind             string
	WorktreeID       ID
	SpaceID          ID
	AccountID        ID
	PaneIDs          []ID
	Warning          string
	SignInPlace      SignInPlace
	RemEnvID         ID
	RemEnvName       string
	RemEnvAgents     int
	RemEnvLine       string
	Unticked         bool
	PutOff           time.Time
	Branch           string
	Start            *CreateStart
	Progress         *NoticeProgress
	Row              ID
	Actions          []NoticeAction
	ActionsFirst     bool
	NoNotNow         bool
	TabIDs           []ID
	Hidden           bool
	MoveOf           ID
	Held             bool
	Left             time.Duration
	Away             bool
	AtOnce           *AtOnceRun
	Reason, ReasonBy string
	Rows             []NoticeRow
	Asks             bool
	Told             ID
	Lands            ID
	Remind           *Reminder
	WasDue           time.Time
	Suggestion       string `json:",omitempty"`
	Failure          *FeedbackFailure
}

type NoticeLine uint8

const (
	NoticeLineByInfo NoticeLine = iota
	NoticeLineFailed
	NoticeLinePlain
	NoticeLineWaiting
)

type NoticeRow struct {
	Kind, Value string
	Lost, Mono  bool
}

type Worktree struct {
	ID           ID          `json:"id"`
	Name         string      `json:"name,omitempty"`
	NamedByHand  bool        `json:"namedByHand,omitempty"`
	Earlier      []string    `json:"earlierNames,omitempty"`
	Branch       string      `json:"branch"`
	OwnBranch    string      `json:"ownBranch,omitempty"`
	Path         string      `json:"path"`
	Pushed       *PushRecord `json:"pushedByBento,omitempty"`
	OpenedPRs    []PRRecord  `json:"openedPRs,omitempty"`
	RemEnv       ID          `json:"remoteEnvironment,omitempty"`
	RemEnvFolder string      `json:"remoteEnvironmentFolder,omitempty"`
	LeftRemEnv   string      `json:"leftRemoteEnvironment,omitempty"`
	TabStrip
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
	StartLeft     *StartLeft    `json:"startLeft,omitempty"`
	Removing      bool          `json:"-"`
	MadeFor       *MadeForMove  `json:"madeFor,omitempty"`
	LeftByMove    *MadeForMove  `json:"leftByMove,omitempty"`
	MoveWrote     []MoveWrote   `json:"moveWrote,omitempty"`
	MoveWroteBy   ID            `json:"moveWroteBy,omitempty"`
	LeftTips      []LeftTip     `json:"leftTips,omitempty"`
	Gone          bool          `json:"-"`
	PartlyRemoved string        `json:"partlyRemoved,omitempty"`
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

func (t PushTarget) Here() bool { return t.Remote == "" || t.Remote == "origin" }

func (w Worktree) DisplayName() string {
	if w.Name != "" {
		return w.Name
	}
	return w.Branch
}

type TabStrip struct {
	Tabs        []Tab `json:"tabs"`
	ActiveTabID ID    `json:"activeTabId"`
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
	Carry                  *TypedCarry       `json:"carry,omitempty"`
	StartedUnder           PlaceVersion      `json:"startedUnder,omitzero"`
	TypedUnder             PlaceVersion      `json:"typedUnder,omitzero"`
	Bento                  string            `json:"bento,omitempty"`
	Reach                  *SandboxReach     `json:"reach,omitempty"`
	StartedIn              *StartedIn        `json:"startedIn,omitempty"`
	MCPStarted             []MCPRoute        `json:"mcpStarted,omitempty"`
	MCPLacks               []string          `json:"mcpLacks,omitempty"`
	ResumeTyped            bool              `json:"resumeTyped,omitempty"`
	Front                  ShellFront        `json:"-"`
	Stayed                 *Stayed           `json:"stayed,omitempty"`
	StartLine              string            `json:"startLine,omitempty"`
	Ended                  *CommandEnd       `json:"ended,omitempty"`
	Cmd                    *RunningCmd       `json:"-"`
	Waiting                *MayWait          `json:"-"`
	PasswordPrompt         bool              `json:"-"`
	PastBento              *PastBento        `json:"-"`
	PR                     int               `json:"pr,omitempty"`
	Link                   string            `json:"link,omitempty"`
	LinkKind               ForgeKind         `json:"linkKind,omitempty"`
	Pushed                 *Pushed           `json:"pushed,omitempty"`
	Commit                 string            `json:"commit,omitempty"`
	Unseen                 bool              `json:"unseen,omitempty"`
	Path                   string            `json:"path,omitempty"`
	Pinned                 bool              `json:"pinned,omitempty"`
	Line                   int               `json:"line,omitempty"`
	Col                    int               `json:"col,omitempty"`
	Goto                   int               `json:"-"`
	GotoEnd                int               `json:"-"`
	Returned               bool              `json:"-"`
	Past                   *PastRev          `json:"-"`
	Wrap                   string            `json:"wrap,omitempty"`
	MDView                 string            `json:"mdView,omitempty"`
	Scratch                bool              `json:"scratch,omitempty"`
	ReadOnly               bool              `json:"readOnly,omitempty"`
	Compose                string            `json:"compose,omitempty"`
	Service                string            `json:"service,omitempty"`
	ShowsSpace             ID                `json:"showsSpace,omitempty"`
	ShowsRemEnv            ID                `json:"showsRemoteEnvironment,omitempty"`
	RemEnvTerm             string            `json:"remoteEnvironmentTerm,omitempty"`
	HelperTerm             string            `json:"helperTerm,omitempty"`
	InBento                string            `json:"-"`
	KeptCmd                *RunningCmd       `json:"keptCmd,omitempty"`
	JoinedFrom             string            `json:"joinedFrom,omitempty"`
	RemEnvAnswered         string            `json:"-"`
	MoveNow, MoveCut       bool              `json:"-"`
	MoveNoEsc              bool              `json:"-"`
	MoveNoEscWhy           string            `json:"-"`
	MoveStop               *MoveStop         `json:"moveStop,omitempty"`
	StopLeft               *StopLeft         `json:"-"`
	MoveBegun              *PendingContinue  `json:"-"`
	Creation               *PaneCreation     `json:"-"`
	RemEnvLinkDown         bool              `json:"-"`
	RemEnvLinkSince        time.Time         `json:"-"`
	RemEnvLinkNextTry      time.Time         `json:"-"`
	RemEnvEnded            bool              `json:"remoteEnvironmentEnded,omitempty"`
	EngineWait             string            `json:"engineWait,omitempty"`
	View                   string            `json:"view,omitempty"`
	ShipFile               string            `json:"shipFile,omitempty"`
	StartError             string            `json:"-"`
	StartErrorFile         string            `json:"-"`
	StartErrorConversation bool              `json:"-"`
	StartErrorTools        bool              `json:"-"`
	StartErrorWaits        bool              `json:"-"`
	StartErrorRow          string            `json:"-"`
	StartNetFault          *NetFault         `json:"-"`
	StartErrorAttach       bool              `json:"-"`
	StartErrorStopped      bool              `json:"-"`
	StartErrorOutput       string            `json:"-"`
	StartErrorBegan        time.Time         `json:"-"`
	StartErrorEnded        time.Time         `json:"-"`
	StartCause             string            `json:"-"`
	StartTries             int               `json:"-"`
	HeldCommand            string            `json:"-"`
	HeldFrom               string            `json:"-"`
	HeldIn                 string            `json:"-"`
	ManagedMCP             bool              `json:"-"`
	NoEffort               string            `json:"-"`
	MCP                    []MCPServerUse    `json:"-"`
	Started                []CommandLine     `json:"-"`
	Wrapped                bool              `json:"-"`
	InSandbox              bool              `json:"inSandbox,omitempty"`
	Sandbox                PaneSandbox       `json:"-"`
	Starting               AgentStart        `json:"-"`
	StartedFrom            *NewWorktree      `json:"startedFrom,omitempty"`
	StartMoved             *StartMoved       `json:"-"`
	LastStart              AgentStart        `json:"-"`
	StartHold              HoldFacts         `json:"-"`
	SandboxPick            *SandboxType      `json:"sandboxPick,omitempty"`
	OpenNetwork            bool              `json:"openNetwork,omitempty"`
	Forwards               []PortForward     `json:"forwards,omitempty"`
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
	AccountNextSignIn      bool              `json:"accountNextSignIn,omitempty"`
	AccountFrom            ID                `json:"accountFrom,omitempty"`
	MovedAtOnce            bool              `json:"-"`
	LimitsSaid             []UsageLimit      `json:"limitsSaid,omitempty"`
	RestartNext            *PendingRestart   `json:"-"`
	RunStopping            bool              `json:"-"`
	ContinueNext           *PendingContinue  `json:"continueNext,omitempty"`
	FirstPrompt            *FirstPrompt      `json:"firstPrompt,omitempty"`
	ContinueStopped        *PendingContinue  `json:"-"`
	ContinueWords          string            `json:"-"`
	Fork                   *ForkOf           `json:"fork,omitempty"`
	MovingFrom             ID                `json:"movingFrom,omitempty"`
	Grants                 []PaneGrant       `json:"grants,omitempty"`
	Allows                 map[string]int    `json:"allows,omitempty"`
	ShowRevoked            bool              `json:"-"`
	OpenedBy               ID                `json:"openedBy,omitempty"`
}

type WorktreeInfo struct {
	Branch string
	Path   string
	Main   bool
	Base   string
	RemEnv ID
}

type PaneKind string

const (
	PaneAgent     PaneKind = "agent"
	PaneShell     PaneKind = "shell"
	PaneTask      PaneKind = "task"
	PaneConcierge PaneKind = "concierge"
)

type Agent struct {
	ID              ID                 `json:"id"`
	Name            string             `json:"name"`
	SpaceID         ID                 `json:"spaceId"`
	WorktreeID      ID                 `json:"worktreeId"`
	TabID           ID                 `json:"tabId"`
	PaneID          ID                 `json:"paneId"`
	Status          Status             `json:"status"`
	StartHeld       bool               `json:"-"`
	LastEventAt     time.Time          `json:"lastEventAt,omitzero"`
	LastNews        News               `json:"lastNews,omitempty"`
	DoneAt          time.Time          `json:"seenAt,omitzero"`
	DoneByLook      bool               `json:"doneByLook,omitempty"`
	TurnAt          time.Time          `json:"turnAt,omitzero"`
	TurnPrompted    bool               `json:"turnPrompted,omitempty"`
	TurnStopped     bool               `json:"turnStopped,omitempty"`
	ResultAt        time.Time          `json:"resultAt,omitzero"`
	OutboxHeld      bool               `json:"-"`
	Unsent          bool               `json:"-"`
	OthersPrompts   []string           `json:"-"`
	Model           string             `json:"model,omitempty"`
	ContextUsed     int                `json:"contextUsed,omitempty"`
	Effort          string             `json:"effort,omitempty"`
	Cost            float64            `json:"cost,omitempty"`
	CostKnown       bool               `json:"costKnown,omitempty"`
	APIDuration     time.Duration      `json:"apiDuration,omitempty"`
	BilledOn        ID                 `json:"billedOn,omitempty"`
	Activity        string             `json:"-"`
	ActivityAt      time.Time          `json:"-"`
	Prompting       bool               `json:"-"`
	StartAsks       string             `json:"-"`
	AnsweredAt      time.Time          `json:"-"`
	TaskHeldAt      time.Time          `json:"-"`
	HookCheck       HookCheck          `json:"-"`
	HeardAt         time.Time          `json:"-"`
	StillSince      time.Time          `json:"-"`
	Running         []string           `json:"running,omitempty"`
	CutWaiting      []string           `json:"cutWaiting,omitempty"`
	CutByHelper     bool               `json:"cutByHelper,omitempty"`
	CutReply        bool               `json:"cutReply,omitempty"`
	TurnEndFailed   bool               `json:"turnEndFailed,omitempty"`
	TurnEndRefused  bool               `json:"turnEndRefused,omitempty"`
	Refused         *TurnRefused       `json:"refused,omitempty"`
	TurnWords       []OutboxItem       `json:"turnWords,omitempty"`
	TurnRanTool     bool               `json:"turnRanTool,omitempty"`
	Sent            []SentWords        `json:"sent,omitempty"`
	CutByExit       bool               `json:"cutByExit,omitempty"`
	Exited          bool               `json:"-"`
	TaskTaken       *OutboxItem        `json:"taskTaken,omitempty"`
	CutByEngine     string             `json:"cutByEngine,omitempty"`
	CutCommand      string             `json:"cutCommand,omitempty"`
	WasDue          time.Time          `json:"wasDue,omitzero"`
	Command         string             `json:"-"`
	Asleep          bool               `json:"asleep,omitempty"`
	AsleepAt        time.Time          `json:"asleepAt,omitzero"`
	SleptByHelper   bool               `json:"sleptByHelper,omitempty"`
	Schedule        AgentSchedule      `json:"schedule,omitzero"`
	OldStartedUnder uint64             `json:"startedUnder,omitempty"`
	API             APITrouble         `json:"-"`
	Waiting         Waiting            `json:"-"`
	LastReply       string             `json:"-"`
	LeftLine        string             `json:"leftLine,omitempty"`
	Verdict         string             `json:"verdict,omitempty"`
	TurnBarAt       time.Time          `json:"turnBarAt,omitzero"`
	TurnBarShut     bool               `json:"-"`
	TurnWork        *TurnWork          `json:"turnWork,omitempty"`
	WaitedForBento  time.Duration      `json:"waitedForBento,omitempty"`
	WaitedSeen      bool               `json:"-"`
	ResumedInBento  string             `json:"resumedInBento,omitempty"`
	InBentoNew      bool               `json:"inBentoNew,omitempty"`
	Said            *AgentReply        `json:"said,omitempty"`
	Prompted        *TurnPrompt        `json:"prompted,omitempty"`
	Shells          int                `json:"shells,omitempty"`
	ShellCommands   []string           `json:"-"`
	Subagents       int                `json:"-"`
	SubagentList    []Subagent         `json:"-"`
	Calls           []string           `json:"-"`
	Ready           bool               `json:"-"`
	Resuming        bool               `json:"-"`
	StartedAt       time.Time          `json:"-"`
	Edited          []string           `json:"edited,omitempty"`
	EditedAt        time.Time          `json:"editedAt,omitzero"`
	HeardPrompt     string             `json:"-"`
	HeardPromptAt   time.Time          `json:"-"`
	Outbox          []OutboxItem       `json:"outbox,omitempty"`
	Notes           []AgentNote        `json:"notes,omitempty"`
	Rewake          *Rewake            `json:"rewake,omitempty"`
	WakeDraft       WakeDraft          `json:"wakeDraft,omitzero"`
	UsedBefore      map[string]float64 `json:"usedBefore,omitempty"`
	Hold            *UsageHold         `json:"hold,omitempty"`
	LastHeld        *HeldSpan          `json:"lastHeld,omitempty"`
	UsageSaid       *UsageSaid         `json:"usageSaid,omitempty"`
	Pace            []PaceSlot         `json:"pace,omitempty"`
	Uncounted       *Uncounted         `json:"uncounted,omitempty"`
}

func (ag Agent) OrderAt() time.Time {
	if ag.TurnAt.After(ag.LastEventAt) || ag.Status == Working && !ag.TurnAt.IsZero() {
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

func (s *State) SpaceOfWorktree(id ID) (Space, bool) {
	if sp, _ := s.worktree(id); sp != nil {
		return *sp, true
	}
	return Space{}, false
}

func (s *State) worktree(id ID) (*Space, *Worktree) {
	at, ok := s.idxWorktree(id)
	if !ok {
		return nil, nil
	}
	return &s.Spaces[at.sp], &s.Spaces[at.sp].Worktrees[at.wt]
}

func (s *State) tab(id ID) (*Space, *Worktree, *Tab) {
	at, ok := s.idxTab(id)
	if !ok {
		return nil, nil, nil
	}
	wt := &s.Spaces[at.sp].Worktrees[at.wt]
	return &s.Spaces[at.sp], wt, &wt.Tabs[at.tab]
}

func (s *State) pane(id ID) *Pane {
	if at, ok := s.idxPane(id); ok {
		return &s.Spaces[at.sp].Worktrees[at.wt].Tabs[at.tab].Panes[at.p]
	}
	if t := s.terminalTabOfPane(id); t != nil {
		return t.pane(id)
	}
	if _, _, t := s.tryTabOfPane(id); t != nil {
		return t.pane(id)
	}
	return nil
}

func (s *State) Pane(id ID) (Space, Worktree, Pane, bool) {
	at, ok := s.idxPane(id)
	if !ok {
		if sp, wt, t := s.tryTabOfPane(id); t != nil {
			paneCopies.Add(1)
			return *sp, *wt, t.Panes[0], true
		}
		return Space{}, Worktree{}, Pane{}, false
	}
	paneCopies.Add(1)
	sp := &s.Spaces[at.sp]
	wt := &sp.Worktrees[at.wt]
	return *sp, *wt, wt.Tabs[at.tab].Panes[at.p], true
}

var paneCopies atomic.Int64

func PaneCopies() int64 { return paneCopies.Load() }

func (s *State) agent(id ID) *Agent {
	if i, ok := s.idxAgent(id); ok {
		return &s.Agents[i]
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

func (s *State) AgentRef(id ID) *Agent { return s.agent(id) }

func (s *State) WorktreeRef(id ID) (*Space, *Worktree) { return s.worktree(id) }

func (s *State) AgentPtr(paneID ID) *Agent { return s.agentByPane(paneID) }

func (s *State) agentByPane(paneID ID) *Agent {
	if i, ok := s.idxAgentOfPane(paneID); ok {
		return &s.Agents[i]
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
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if sp.Name == name {
			return *sp, true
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
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.ID == wt.ActiveTabID {
			return *t, true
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

func (l UsageLimit) Overage() bool { return l.Kind == "overage" }

const fableWeek = "Fable"

func (l UsageLimit) ScopeName() string {
	if l.Scope == "" && l.Kind == "weekly_scoped" {
		return fableWeek
	}
	return l.Scope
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
	case "monthly":
		return "mo"
	case "spend":
		return "$"
	case "overage":
		return "overage"
	case "weekly_scoped":
		return l.ScopeName()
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
	case "monthly":
		return "Month"
	case "spend":
		return "Spend limit"
	case "overage":
		return "Overage"
	case "weekly_scoped":
		return "Week (" + l.ScopeName() + ")"
	}
	return l.Kind
}

func (l UsageLimit) Length() time.Duration {
	if l.Kind == "session" {
		return 5 * time.Hour
	}
	if l.Kind == "monthly" {
		return 30 * 24 * time.Hour
	}
	return 7 * 24 * time.Hour
}

func (l UsageLimit) Key() string {
	if l.Scope == "" {
		return l.Kind
	}
	return l.Kind + ":" + l.Scope
}

type UsageSnapshot struct {
	At     time.Time
	Plan   string
	Limits []UsageLimit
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
	Kind     WaitKind
	Detail   string
	Tool     string  `json:"tool,omitempty"`
	Ship     bool    `json:"ship,omitempty"`
	Commit   bool    `json:"commit,omitempty"`
	Hand     bool    `json:"hand,omitempty"`
	Wider    bool    `json:"wider,omitempty"`
	PRWords  PRWords `json:"prWords,omitzero"`
	Bento    bool    `json:"bento,omitempty"`
	Subagent bool    `json:"subagent,omitempty"`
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
