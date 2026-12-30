package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const CallerConcierge ID = "concierge"

type ApprovalKind string

const (
	KindCreateWorktree ApprovalKind = "create_worktree"
	KindSendPrompt     ApprovalKind = "send_prompt"
	KindSetSetting     ApprovalKind = "set_setting"
	KindReviewRule     ApprovalKind = "review_rule"
	KindRename         ApprovalKind = "rename"
	KindFormatFile     ApprovalKind = "format_file"
	KindCloseTab       ApprovalKind = "close_tab"
	KindReply          ApprovalKind = "reply"
	KindComment        ApprovalKind = "comment"
	KindReview         ApprovalKind = "review"
	KindRemoveWorktree ApprovalKind = "remove_worktree"
	KindKillAgent      ApprovalKind = "kill_agent"
	KindMergePR        ApprovalKind = "merge_pr"
	KindSpaceFile      ApprovalKind = "space_file"
	KindMoveChanges    ApprovalKind = "move_changes"
	KindMCPCall        ApprovalKind = "mcp_call"
	KindRestartAgent   ApprovalKind = "restart_agent"
	KindMoveAccount    ApprovalKind = "move_account"
	KindMoveAgent      ApprovalKind = "move_agent"
	KindPermission     ApprovalKind = "permission"
	KindTool           ApprovalKind = "tool"
)

func (k ApprovalKind) AlwaysAsks() bool { return StepPolicy(k).conciergeAsks }

func (k ApprovalKind) LeavesMac() bool { return StepPolicy(k).leaves }

func (k ApprovalKind) Skippable() bool { return !k.AlwaysAsks() && !k.LeavesMac() }

func (k ApprovalKind) LeavesApp() string {
	switch k {
	case KindSendPrompt:
		return "leaves the app"
	case KindReply, KindComment, KindReview, KindOpenPR, KindMergeOn, KindShipReply, KindRequestReview, KindUpdatePR, KindRunCI, KindUpdateIssue, KindOpenIssue, KindStarBento:
		return "posts to code host"
	case KindPush:
		return "leaves the Mac"
	case KindMCPCall:
		return "goes to an MCP server"
	}
	return ""
}

func (it ApprovalItem) LeavesApp() string {
	s := it.Kind.LeavesApp()
	if s == "posts to code host" {
		return "posts to " + it.PRWords().SiteName()
	}
	return s
}

func (k ApprovalKind) Label() string {
	switch k {
	case KindCreateWorktree:
		return "create worktree"
	case KindSendPrompt:
		return "send prompt"
	case KindSetSetting:
		return "set setting"
	case KindReviewRule:
		return "review rule"
	case KindSpaceFile:
		return "space settings file"
	case KindRename:
		return "rename"
	case KindFormatFile:
		return "format file"
	case KindCloseTab:
		return "close tabs"
	case KindReply:
		return "reply"
	case KindComment:
		return "comment"
	case KindReview:
		return "review"
	case KindMoveChanges:
		return "move changes"
	case KindRemoveWorktree:
		return "remove worktree"
	case KindKillAgent:
		return "kill agent"
	case KindMergePR:
		return "merge pull request"
	case KindRequestReview:
		return "re-request review"
	case KindNewBranch:
		return "new branch"
	case KindCommit:
		return "commit"
	case KindPush:
		return "push"
	case KindPull:
		return "pull"
	case KindOpenPR:
		return "open pull request"
	case KindMergeOn:
		return "auto-merge"
	case KindShipReply:
		return "replies after the push"
	case KindMCPCall:
		return "MCP call"
	case KindUseSpace:
		return "space to work in"
	case KindAddRemote:
		return "add remote"
	case KindRestartAgent:
		return "restart agent"
	case KindMoveAccount:
		return "move to another account"
	case KindMoveAgent:
		return "move to another place"
	case KindSetBudget:
		return "loosen a budget or a rule on pace"
	case KindPermission:
		return "permission rule"
	case KindChangeSetting:
		return "change a setting"
	case KindTool:
		return "tool of a space"
	case KindTakeBack:
		return "revoke a grant"
	case KindFolderRead:
		return "read a folder"
	case KindRollback:
		return "roll back changes"
	case KindTrackFiles:
		return "add to git or ignore files"
	case KindUpdateWorktree:
		return "update a worktree"
	case KindRewriteCommits:
		return "rewrite commits not pushed"
	case KindUpdatePR:
		return "update a pull request"
	case KindRunCI:
		return "re-run CI or run a workflow"
	case KindUpdateIssue:
		return "change an issue"
	case KindOpenIssue:
		return "open an issue"
	case KindStarBento:
		return "star bento on GitHub"
	case KindOpenTab:
		return "open a tab"
	case KindInterrupt:
		return "interrupt an agent"
	case KindCloseSpace:
		return "close a space"
	case KindMark:
		return "mark as read, muted or done"
	case KindRunOnMac:
		return "run a named command, or one the Concierge writes, on the Mac"
	case KindRestore:
		return "restore what an Undo would"
	case KindAddRemEnv:
		return "add a remote environment to bento"
	case KindRemoveRemEnv:
		return "remove a remote environment from bento"
	case KindUpdateRemEnv:
		return "update bento's server in a remote environment"
	case KindSetRemEnvFolder:
		return "change the folder a remote environment keeps source code in"
	case KindRemoveRemEnvServer:
		return "remove bento's server from a remote environment"
	}
	return string(k)
}

type ApprovalResult string

const (
	ResultPending     ApprovalResult = ""
	ResultRunning     ApprovalResult = "running"
	ResultDone        ApprovalResult = "done"
	ResultFailed      ApprovalResult = "failed"
	ResultRejected    ApprovalResult = "rejected"
	ResultNotRun      ApprovalResult = "not_run"
	ResultInterrupted ApprovalResult = "interrupted"
	ResultCancelled   ApprovalResult = "cancelled"
	ResultSkipped     ApprovalResult = "skipped"
)

func (r ApprovalResult) Ended() bool {
	return r != ResultPending && r != ResultRunning && r != ResultInterrupted
}

type ApprovalItem struct {
	ID          ID                `json:"id"`
	Ref         string            `json:"ref,omitempty"`
	Kind        ApprovalKind      `json:"kind"`
	Title       string            `json:"title"`
	Detail      string            `json:"detail,omitempty"`
	Verb        string            `json:"verb,omitempty"`
	Params      map[string]string `json:"params,omitempty"`
	Editable    []string          `json:"editable,omitempty"`
	Needs       []RowNeed         `json:"needs,omitempty"`
	Off         bool              `json:"off,omitempty"`
	OffWhy      string            `json:"offWhy,omitempty"`
	Result      ApprovalResult    `json:"result,omitempty"`
	Error       string            `json:"error,omitempty"`
	Note        string            `json:"note,omitempty"`
	Output      string            `json:"output,omitempty"`
	FailFacts   string            `json:"failFacts,omitempty"`
	NoRetry     bool              `json:"noRetry,omitempty"`
	RetryWhy    string            `json:"retryWhy,omitempty"`
	Way         StopWay           `json:"stopWay,omitempty"`
	StageAgain  string            `json:"stageAgain,omitempty"`
	Progress    *RowProgress      `json:"-"`
	Began       time.Time         `json:"-"`
	Out         map[string]string `json:"out,omitempty"`
	Posted      []string          `json:"posted,omitempty"`
	Proposed    map[string]string `json:"proposed,omitempty"`
	Newer       map[string]string `json:"newer,omitempty"`
	Was         map[string]string `json:"was,omitempty"`
	Seen        string            `json:"seen,omitempty"`
	Suggestion  string            `json:"suggestion,omitempty"`
	ByUser      bool              `json:"byUser,omitempty"`
	Problem     string            `json:"problem,omitempty"`
	PRNow       string            `json:"prNow,omitempty"`
	Step        *ShipStep         `json:"step,omitempty"`
	Facts       []RowFact         `json:"facts,omitempty"`
	Track       *ChangeGrant      `json:"track,omitempty"`
	Danger      bool              `json:"danger,omitempty"`
	TickWhy     string            `json:"tickWhy,omitempty"`
	Cannot      string            `json:"cannot,omitempty"`
	CannotNow   bool              `json:"cannotNow,omitempty"`
	CannotShort string            `json:"cannotShort,omitempty"`
	Alone       bool              `json:"alone,omitempty"`
	Replaces    string            `json:"-"`
	After       []string          `json:"-"`
}

func (i ApprovalItem) CallerRef() string {
	id := string(i.ID)
	if n := strings.LastIndexByte(id, '-'); n >= 0 {
		return "r" + id[n+1:]
	}
	return id
}

func (i ApprovalItem) Touched() bool {
	if i.Edited() || i.Suggestion != "" {
		return true
	}
	if i.TickWhy != "" {
		return !i.Off && !i.Alone
	}
	return i.Off && i.OffWhy == ""
}

type RowNeed struct {
	Ref string `json:"ref"`
	Met bool   `json:"met,omitempty"`
	Why string `json:"why,omitempty"`
}

func (i ApprovalItem) Went(key string) bool { return slices.Contains(i.Posted, key) }

func (i ApprovalItem) Param(key string) string { return i.Params[key] }

func (i ApprovalItem) RefOf() string {
	if i.Ref != "" {
		return i.Ref
	}
	return string(i.ID)
}

func (i ApprovalItem) Edited() bool { return len(i.Proposed) > 0 || i.ByUser }

type CardState string

const (
	CardPending     CardState = "pending"
	CardApplying    CardState = "applying"
	CardDone        CardState = "done"
	CardRejected    CardState = "rejected"
	CardWithdrawn   CardState = "withdrawn"
	CardRevising    CardState = "revising"
	CardInterrupted CardState = "interrupted"
)

type ApprovalCard struct {
	ID                ID                `json:"id"`
	Caller            ID                `json:"caller"`
	CallerName        string            `json:"callerName,omitempty"`
	Items             []ApprovalItem    `json:"items"`
	GaveShow          bool              `json:"gaveShow,omitempty"`
	Waiting           bool              `json:"waiting,omitempty"`
	WaitingSince      time.Time         `json:"waitingSince,omitzero"`
	Away              bool              `json:"away,omitempty"`
	State             CardState         `json:"state"`
	Created           time.Time         `json:"created"`
	Decided           time.Time         `json:"decided,omitzero"`
	Until             time.Time         `json:"until,omitzero"`
	Delivered         bool              `json:"delivered,omitempty"`
	Typed             bool              `json:"typed,omitempty"`
	Large             bool              `json:"-"`
	Proposal          int               `json:"proposal,omitempty"`
	Changed           []string          `json:"changed,omitempty"`
	Note              string            `json:"note,omitempty"`
	Threads           []ID              `json:"threads,omitempty"`
	Suggestion        string            `json:"suggestion,omitempty"`
	Edited            bool              `json:"edited,omitempty"`
	WorktreeID        ID                `json:"worktreeId,omitempty"`
	LastItem          int               `json:"lastItem,omitempty"`
	Checked           time.Time         `json:"checked,omitzero"`
	Stale             string            `json:"stale,omitempty"`
	SeenOnDisk        map[string]string `json:"seenOnDisk,omitempty"`
	ChangedAfter      []string          `json:"changedAfter,omitempty"`
	LeaveOut          []LeftOutFile     `json:"leaveOut,omitempty"`
	StopAfter         ID                `json:"stopAfter,omitempty"`
	MCP               bool              `json:"mcp,omitempty"`
	Ask               bool              `json:"ask,omitempty"`
	AskedMore         int               `json:"askedMore,omitempty"`
	CallOpen          bool              `json:"-"`
	CallBackground    bool              `json:"-"`
	InterruptedByUser bool              `json:"interruptedByUser,omitempty"`
	Undone            bool              `json:"undone,omitempty"`

	RevisingSince      time.Time      `json:"-"`
	Next               []ApprovalItem `json:"-"`
	UserWrote          time.Time      `json:"-"`
	WroteTold          time.Time      `json:"-"`
	AfterUser          string         `json:"afterUser,omitempty"`
	CallerSaid         string         `json:"callerSaid,omitempty"`
	Dropped            []DroppedRow   `json:"dropped,omitempty"`
	ByCaller           bool           `json:"byCaller,omitempty"`
	ActedOn            bool           `json:"-"`
	TakenBack          bool           `json:"-"`
	WroteWhileApplying time.Time      `json:"-"`
}

const (
	AfterMessage = "message"
	AfterRevise  = "revise"
)

type DroppedRow struct {
	Item     ApprovalItem `json:"item"`
	At       int          `json:"at"`
	Proposal int          `json:"proposal"`
}

func (c ApprovalCard) Revising() bool { return !c.RevisingSince.IsZero() }

const RejectUndoFor = 10 * time.Second

func (c ApprovalCard) RejectUndoable(now time.Time) bool {
	return c.State == CardRejected && !c.MCP && !c.ActedOn && now.Sub(c.Decided) < RejectUndoFor
}

func (c ApprovalCard) Apart() bool { return c.MCP || c.Ask }

func (c ApprovalCard) HeldCall() bool { return c.MCP && len(c.Items) == 1 }

func (c ApprovalCard) Open() bool { return c.State == CardPending }

func (c ApprovalCard) Running() bool { return c.State == CardApplying }

func (c ApprovalCard) Applying() (row ApprovalItem, n, of int, ok bool) {
	done := 0
	for _, it := range c.Items {
		if it.Result == ResultRejected {
			continue
		}
		of++
		switch {
		case it.Result == ResultRunning:
			row, ok = it, true
		case it.Result.Ended():
			done++
		}
	}
	return row, min(done+1, of), of, ok && c.Running()
}

func (s *State) ApplyingWords(c ApprovalCard, now time.Time) (string, bool) {
	if !c.Running() {
		return "", false
	}
	row, n, of, running := c.Applying()
	words := "row " + itoa(n) + " of " + itoa(of)
	if !running {
		return words, true
	}
	words += ", " + row.Title
	if p, ok := s.RowNow(c, row); ok {
		if w := p.Words(); w != "" {
			words += ", " + w
		}
		if !p.Started.IsZero() {
			words += ", " + StepTime(max(now.Sub(p.Started), 0))
		}
		if said := p.Said(now); said != "" {
			words += ", " + said
		}
	}
	return words, true
}

func (c ApprovalCard) ShipSteps() int {
	n := c.agentsCommits()
	for _, it := range c.Items {
		if it.Counts() {
			n++
		}
	}
	return n
}

func (c ApprovalCard) agentsCommits() int {
	n := 0
	for _, cm := range c.ShipCommits() {
		if !cm.Pushed && cm.Approved.IsZero() {
			n++
		}
	}
	return n
}

func (it ApprovalItem) Listed() bool {
	switch it.Result {
	case ResultRejected:
		return it.Cannot != "" && !it.LeavesOpen()
	case ResultPending, ResultRunning, ResultDone:
		return true
	}
	return !it.LeavesOpen()
}

func (it ApprovalItem) LeavesOpen() bool {
	return it.Kind == KindMergeOn && MergeWhen(it.Param("when")) == MergeLeave
}

func (it ApprovalItem) Counts() bool { return it.Listed() && !it.LeavesOpen() }

func (c ApprovalCard) StepNumber(id ID) int {
	n := c.agentsCommits()
	for _, it := range c.Items {
		if it.Counts() {
			n++
		}
		if it.ID == id {
			if it.LeavesOpen() {
				return 0
			}
			return n
		}
	}
	return 0
}

func (c ApprovalCard) Summary() string {
	if c.IsShip() {
		n := c.ShipSteps()
		return itoa(n) + " " + plural(n, "step")
	}
	n := len(c.Items)
	text := itoa(n) + " changes"
	if n == 1 {
		text = "1 change"
	}
	switch {
	case n > 0 && TeamAllows(c.Items[0]):
		text += " · allow " + c.Items[0].Param(ChangeParamSpaceName) + "'s space.yml"
	case n > 0 && c.Items[0].Kind != "":
		text += " · " + c.Items[0].Kind.Label()
	}
	return text
}

func (c ApprovalCard) Ticked() int {
	n := 0
	for _, it := range c.Items {
		if !it.Off {
			n++
		}
	}
	return n
}

func (c ApprovalCard) Counts() (done, failed, rejected int) {
	for _, it := range c.Items {
		switch it.Result {
		case ResultDone:
			done++
		case ResultFailed, ResultNotRun, ResultInterrupted, ResultCancelled, ResultSkipped:
			failed++
		case ResultRejected:
			rejected++
		}
	}
	return done, failed, rejected
}

func (c ApprovalCard) Unsettled() int {
	n := 0
	for _, it := range c.Items {
		switch it.Result {
		case ResultFailed, ResultNotRun, ResultInterrupted, ResultCancelled:
			n++
		}
	}
	return n
}

type FilesAccess string

const (
	FilesAllow FilesAccess = ""
	FilesAsk   FilesAccess = "ask"
	FilesOff   FilesAccess = "off"
)

const (
	AgentsGroupLabel  = "Agents in your tabs"
	AgentTabsCanLabel = "Agent tabs can"
	TerminalsLabel    = "Agents can read terminals"
	AgentsPlace       = "Settings › Concierge › " + AgentsGroupLabel
	AgentTabsCanPlace = AgentsPlace + " › " + AgentTabsCanLabel
	TerminalsPlace    = AgentsPlace + " › " + TerminalsLabel
)

type AgentAccess string

const (
	AgentsReadAsk AgentAccess = ""
	AgentsRead    AgentAccess = "read"
	AgentsNone    AgentAccess = "none"
)

type AgentTerminals string

const (
	TerminalsOwnSpace AgentTerminals = ""
	TerminalsNone     AgentTerminals = "none"
	TerminalsSeen     AgentTerminals = "seen"
)

func (t AgentTerminals) Label() string {
	switch t {
	case TerminalsNone:
		return "Nothing"
	case TerminalsSeen:
		return "Every space they see"
	}
	return "Their own space"
}

const agentsAskBefore AgentAccess = "ask"

const AgentsAccessKey = "concierge.agents"

const agentsAccessLabel = "Concierge › " + AgentsGroupLabel + " › " + AgentTabsCanLabel

func (a AgentAccess) Label() string {
	switch a {
	case AgentsNone:
		return "Nothing"
	case AgentsRead:
		return "Read"
	}
	return "Read and ask"
}

func (s *State) MigrateAgentAccess() {
	c := &s.Settings.Concierge
	if c.Agents == agentsAskBefore {
		c.Agents = AgentsReadAsk
		s.Settings.AgentsAskSaid = true
	}
	if c.Agents != AgentsReadAsk {
		s.Settings.AgentsAskSaid = true
	}
}

const AgentsAskWords = "Agents can now propose changes on a card: " + AgentsPlace + ". Choose Read to go back."

type SayAgentsAskDefault struct{ At time.Time }

type SetAgentAccess struct{ Access AgentAccess }

type OpenConciergeSettings struct{}

type ConciergeSettings struct {
	Provider    AgentKind             `json:"provider,omitempty"`
	Account     ID                    `json:"account,omitempty"`
	Command     string                `json:"command,omitempty"`
	Files       FilesAccess           `json:"files,omitempty"`
	Tools       []string              `json:"tools,omitempty"`
	Args        string                `json:"args,omitempty"`
	Allow       map[ApprovalKind]bool `json:"allow,omitempty"`
	Agents      AgentAccess           `json:"agents,omitempty"`
	Terminals   AgentTerminals        `json:"terminals,omitempty"`
	AtOnce      bool                  `json:"atOnce,omitempty"`
	CommandsOff bool                  `json:"commandsOff,omitempty"`
}

func (c ConciergeSettings) AskFirst() bool { return !c.AtOnce }

func (c ConciergeSettings) AgentKind() AgentKind {
	if c.Provider != "" {
		return c.Provider
	}
	return AgentKindOf(c.Command)
}

type ConciergeConversation struct {
	SessionID  string        `json:"sessionId,omitempty"`
	Prompted   bool          `json:"prompted,omitempty"`
	AccountRan ID            `json:"accountRan,omitempty"`
	Outbox     []OutboxItem  `json:"outbox,omitempty"`
	AtOnce     *AtOnceRecord `json:"atOnce,omitempty"`
}

type Concierge struct {
	AccountRan    ID                                  `json:"accountRan,omitempty"`
	Conversations map[AgentKind]ConciergeConversation `json:"conversations,omitempty"`
	SessionID     string                              `json:"sessionId,omitempty"`
	Prompted      bool                                `json:"prompted,omitempty"`
	HintsSeen     bool                                `json:"hintsSeen,omitempty"`
	SetUpSession  string                              `json:"setUpSession,omitempty"`
	FolderReads   []FolderRead                        `json:"folderReads,omitempty"`
	Width         int                                 `json:"width,omitempty"`
	Outbox        []OutboxItem                        `json:"outbox,omitempty"`
	AtOnce        *AtOnceRecord                       `json:"atOnce,omitempty"`
	Unsent        bool                                `json:"-"`
	Working       bool                                `json:"-"`
	Grants        []PaneGrant                         `json:"-"`
}

type ConciergeOutboxDelivered struct{ ItemIDs []ID }

type SendConciergeOutboxNow struct{}

type SetConciergeUnsent struct{ Unsent bool }

type ConciergeOutboxChanged struct{}

const (
	MinRightSidebarWidth     = 320
	MaxRightSidebarWidth     = 900
	DefaultRightSidebarWidth = 460
)

var RiskyTools = []string{"Bash", "Edit", "Write", "MultiEdit", "NotebookEdit", "WebFetch", "WebSearch"}

type SetConciergeSettings struct {
	Settings ConciergeSettings
	From     ChoiceFrom
}

type SetConciergeSession struct {
	SessionID string
	Fresh     bool
}

type SetConciergeAccount struct{ AccountID ID }

type SetConciergeTurn struct{ Working bool }

type ConciergeAccountChanged struct{}

func (ConciergeAccountChanged) isEvent() {}

type ConciergePrompted struct{ Typed TypedMessage }

type TypedMessage string

const (
	TypedSetUp         TypedMessage = "set-up"
	TypedSpaceSetUp    TypedMessage = "space-set-up"
	TypedStartWork     TypedMessage = "start-work"
	TypedNewSpaceSetUp TypedMessage = "new-space-set-up"
	TypedSandboxSetUp  TypedMessage = "sandbox-set-up"
	TypedCardAnswer    TypedMessage = "card-answer"
)

type CloseConciergeHints struct{}

type QueuePrompt struct {
	AgentID  ID
	Text     string
	Images   []PromptImage
	At       time.Time
	Now      bool
	PR       int
	ByOthers bool
	Ship     ID
	Bentos   bool
}

type RestartConcierge struct{ Fresh bool }

type ConciergeType struct {
	Text    string
	Submit  bool
	SetUp   bool
	Typed   TypedMessage
	NewChat bool
}

const SetUpMessage = "Set up Bento with me."

func SetUpSpaceMessage(space string) string {
	return "Set up my space " + space + " with me."
}

func NewSpaceMessage(folder, link, dest, name, runs string) string {
	var b strings.Builder
	switch {
	case link != "":
		b.WriteString("Create a new space by cloning " + link + " into " + dest)
	case folder != "":
		b.WriteString("Create a new space from " + folder)
	default:
		return "Create a new space with me."
	}
	if name != "" {
		b.WriteString(", named " + name)
	}
	if runs != "" {
		b.WriteString(", with " + runs)
	}
	b.WriteString(".")
	return b.String()
}

type MarkConciergeSetUp struct{}

func (MarkConciergeSetUp) isCommand() {}

func (c Concierge) SettingUp() bool {
	return c.SetUpSession != "" && c.SetUpSession == c.SessionID
}

type ConciergeRestartRequested struct{ Fresh bool }

type ConciergeTypeRequested struct {
	Text   string
	Submit bool
	SetUp  bool
	Typed  TypedMessage
}

func (a *applier) applyConcierge(cmd Command) error {
	switch c := cmd.(type) {
	case SayAgentsAskDefault:
		if a.s.Settings.AgentsAskSaid {
			return nil
		}
		a.s.Settings.AgentsAskSaid = true
		if a.s.Settings.Concierge.Agents != AgentsReadAsk {
			return nil
		}
		if err := a.apply(RecordSettingsChanges{Changes: []SettingsChange{{At: c.At, Kind: ChangeOfSetting, Key: AgentsAccessKey, Label: agentsAccessLabel,
			Before: string(AgentsRead), BeforeLabel: AgentsRead.Label(), After: string(AgentsReadAsk), AfterLabel: AgentsReadAsk.Label(), By: SetByUpdate, Why: AgentsAskWords}}}); err != nil {
			return err
		}
		return a.apply(AddNotice{Notice: Notice{Title: "Agents can propose changes", Body: AgentsAskWords, Info: true,
			Open: OpenConciergeSettings{}, OpenLabel: AgentsPlace, OpenInBody: true,
			Actions: []NoticeAction{{Label: "Choose Read", Cmd: SetAgentAccess{Access: AgentsRead}, Plain: true}}}})
	case SetAgentAccess:
		switch c.Access {
		case AgentsRead, AgentsNone, AgentsReadAsk:
		default:
			return ValidationError{"unknown agent access " + string(c.Access)}
		}
		a.s.Settings.Concierge.Agents = c.Access
		a.emit(SettingsChanged{})
		return nil
	case SetConciergeSettings:
		st := c.Settings
		st.Command = strings.TrimSpace(st.Command)
		st.Args = strings.TrimSpace(st.Args)
		before := a.s.ConciergeKind()
		was := a.s.Settings.Concierge
		a.s.Settings.Concierge = st
		kind, known := a.s.ConciergeKind(), true
		a.s.Settings.Concierge = was
		if kind == "" {
			kind, known = before, false
		}
		if kind != before && before != "" {
			if err := a.conciergeKindChangeRefused(); err != nil {
				return err
			}
		}
		if known && !kind.RunsConcierge() {
			return ValidationError{"the Concierge needs a provider with restricted tools"}
		}
		if !known && st.Account != "" {
			return ValidationError{"choose the Agent for New Spaces in Settings › Accounts before the Concierge's account"}
		}
		if st.Account != "" && kind == AgentOpencode {
			return ValidationError{"OpenCode's Concierge runs on each provider's default account in Settings › Accounts"}
		}
		if st.Account != "" {
			acc, ok := a.s.Account(st.Account)
			if !ok || acc.Agent.Name() != kind.Name() || acc.Project() {
				return ValidationError{"choose a Mac account for " + kind.Display()}
			}
		}
		switch st.Files {
		case FilesAllow, FilesAsk, FilesOff:
		default:
			return ValidationError{"unknown project files access " + string(st.Files)}
		}
		switch st.Agents {
		case AgentsRead, AgentsNone, AgentsReadAsk:
		default:
			return ValidationError{"unknown agent access " + string(st.Agents)}
		}
		switch st.Terminals {
		case TerminalsOwnSpace, TerminalsNone, TerminalsSeen:
		default:
			return ValidationError{"unknown terminals agents read " + string(st.Terminals)}
		}
		var tools []string
		for _, t := range st.Tools {
			t = strings.TrimSpace(t)
			if t != "" && !slices.Contains(tools, t) {
				tools = append(tools, t)
			}
		}
		st.Tools = tools
		if f, _ := FactsOf(kind); known && f.ConciergeDropsTools && len(st.Tools) > 0 && !st.ConciergeFollows() {
			return ValidationError{kind.Display() + "'s restricted Concierge does not support extra native tools; clear Other tools to use its restricted tool set"}
		}
		allow := map[ApprovalKind]bool{}
		for k, v := range st.Allow {
			if v && k.Skippable() {
				allow[k] = true
			}
		}
		st.Allow = allow
		if len(allow) == 0 {
			st.Allow = nil
		}
		previous := a.s.Settings.Concierge
		a.s.Settings.Concierge = st
		a.emit(SettingsChanged{})
		if a.s.ConciergeKind() != before && before != "" && a.s.ConciergeKind() != "" {
			a.followConciergeKind(before)
		} else if previous.Account != st.Account {
			a.emit(ConciergeAccountChanged{})
		}
		return nil
	case SetConciergeAccount:
		acc, ok := a.s.Account(c.AccountID)
		if !ok || acc.Agent.Name() != a.s.ConciergeKind().Name() {
			return ValidationError{"the account belongs to another agent type"}
		}
		if a.s.Concierge.AccountRan == c.AccountID {
			return nil
		}
		a.s.Concierge.AccountRan = c.AccountID
		a.emit(SettingsChanged{})
		return nil
	case SetConciergeTurn:
		was := a.s.Concierge.Working
		a.s.Concierge.Working = c.Working
		if was && !c.Working {
			if card := a.proposalCard(CallerConcierge); card != nil && card.Open() && !card.Waiting && !card.CallOpen {
				card.Away = true
				a.emit(ApprovalsChanged{card.ID})
			}
		}
		return nil
	case SetConciergeSession:
		a.s.Concierge.SessionID = c.SessionID
		if c.Fresh {
			a.s.Concierge.HintsSeen = a.s.Concierge.HintsSeen || a.s.Concierge.Prompted
			a.s.Concierge.Prompted = false
			a.s.Concierge.AccountRan = ""
			a.s.Concierge.AtOnce = nil
			a.dropWorkedTries()
		}
		a.emit(SettingsChanged{})
		return nil
	case ConciergePrompted:
		if a.s.Concierge.Prompted && a.s.Concierge.HintsSeen {
			return nil
		}
		a.s.Concierge.Prompted, a.s.Concierge.HintsSeen = true, true
		a.emit(SettingsChanged{})
		return nil
	case CloseConciergeHints:
		if a.s.Concierge.HintsSeen {
			return nil
		}
		a.s.Concierge.HintsSeen = true
		a.emit(SettingsChanged{})
		return nil
	case RestartConcierge:
		a.emit(ConciergeRestartRequested{Fresh: c.Fresh})
		return nil
	case ConciergeType:
		if strings.TrimSpace(c.Text) == "" {
			return ValidationError{"nothing to type"}
		}
		if c.NewChat && a.s.Concierge.Prompted {
			a.emit(ConciergeRestartRequested{Fresh: true})
		}
		a.emit(ConciergeTypeRequested{Text: c.Text, Submit: c.Submit, SetUp: c.SetUp, Typed: c.Typed})
		return nil
	case MarkConciergeSetUp:
		if a.s.Concierge.SessionID == "" || a.s.Concierge.SetUpSession == a.s.Concierge.SessionID {
			return nil
		}
		a.s.Concierge.SetUpSession = a.s.Concierge.SessionID
		a.emit(SettingsChanged{})
		return nil
	case ConciergeOutboxDelivered:
		for _, it := range a.s.Concierge.Outbox {
			if !slices.Contains(c.ItemIDs, it.ID) {
				continue
			}
			if card := a.s.card(it.CardID); card != nil {
				card.Typed = true
				a.emit(ApprovalsChanged{card.ID})
			}
		}
		a.s.Concierge.Outbox = slices.DeleteFunc(a.s.Concierge.Outbox, func(it OutboxItem) bool { return slices.Contains(c.ItemIDs, it.ID) })
		a.emit(ConciergeOutboxChanged{})
		return nil
	case SendConciergeOutboxNow:
		for i := range a.s.Concierge.Outbox {
			a.s.Concierge.Outbox[i].Now, a.s.Concierge.Outbox[i].Forced = true, true
		}
		a.emit(ConciergeOutboxChanged{})
		return nil
	case SetConciergeUnsent:
		if a.s.Concierge.Unsent == c.Unsent {
			return nil
		}
		a.s.Concierge.Unsent = c.Unsent
		if !c.Unsent && len(a.s.Concierge.Outbox) > 0 {
			a.emit(ConciergeOutboxChanged{})
		}
		return nil
	case QueuePrompt:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		text := strings.TrimSpace(c.Text)
		if text == "" {
			return ValidationError{"the prompt is empty"}
		}
		if _, state, asked := a.s.ShipAskOf(c.Ship); asked && state.Open() {
			return nil
		}
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: text, Images: ImagesIn(text, c.Images), Now: c.Now, PR: c.PR, ByOthers: c.ByOthers, Bentos: c.Bentos || c.Ship != "", Ship: c.Ship != "", Created: c.At})
		if c.Ship != "" {
			a.shipAsked(c.Ship, ag, ag.Outbox[len(ag.Outbox)-1])
		}
		a.emit(OutboxChanged{ag.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) newRuntimeID(prefix string) ID {
	a.s.runtimeID++
	return ID(prefix + "-" + strconv.Itoa(a.s.runtimeID))
}

func (SetConciergeSettings) isCommand()     {}
func (SayAgentsAskDefault) isCommand()      {}
func (SetAgentAccess) isCommand()           {}
func (OpenConciergeSettings) isCommand()    {}
func (SetConciergeSession) isCommand()      {}
func (SetConciergeAccount) isCommand()      {}
func (SetConciergeTurn) isCommand()         {}
func (ConciergePrompted) isCommand()        {}
func (CloseConciergeHints) isCommand()      {}
func (QueuePrompt) isCommand()              {}
func (RestartConcierge) isCommand()         {}
func (ConciergeType) isCommand()            {}
func (ConciergeOutboxDelivered) isCommand() {}
func (SendConciergeOutboxNow) isCommand()   {}
func (SetConciergeUnsent) isCommand()       {}
func (ConciergeOutboxChanged) isEvent()     {}

func (ConciergeRestartRequested) isEvent() {}
func (ConciergeTypeRequested) isEvent()    {}
