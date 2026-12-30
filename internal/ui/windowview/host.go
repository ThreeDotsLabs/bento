package windowview

import (
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/cpu"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type WindowView struct {
	ProposalCard  core.ID
	NoSecureInput bool
	Late          lateValues
	*kit.Kit
	Host
	AskOpen           map[core.ID]*widget.Clickable
	NoSpace           map[string]*widget.Clickable
	TermWords         []string
	TermWatch         TermWatch
	Sizes             uiview.TermSizes
	Clicks            uiview.TermClicks
	Spaces            SpacesView
	Agents            AgentsView
	Overview          OverviewView
	Term              TermPane
	PlaceWidths       map[RowText]int
	PlaceAt           PlaceFace
	SpacesSelFile     string
	Asks              map[uiview.PromptKey]*PaneAsks
	AskShrink         int
	AskApproved       map[core.ID]bool
	RestartPutAway    map[core.ID]string
	CmdViews          map[string]*CommandView
	CmdSrc            CommandSource
	ToTab             bool
	SpacesSelWorktree bool
	SpacesSel         SpacesSelection
	AgentsSel         AgentsSelection
	HiddenOpen        map[core.ID]bool
	BackAt            time.Time
	BackHeld          bool
	TermTop, PingsTop int
	PingsUnder        int
	PingsBottom       int
	holds             holdViews
}

type Host interface {
	FeedbackAboutDo(fl core.FeedbackFailure) func()
	LiveCard(card core.ApprovalCard) core.ApprovalCard
	BalloonToastBegin(gtx layout.Context, label string)
	BalloonButton(gtx layout.Context, c *widget.Clickable, bid, id, label string, primary bool) layout.Dimensions
	BalloonStopEnd(gtx layout.Context, size image.Point)
	RemEnvCopy(pane core.ID) (remenv.WaitingCopy, bool)
	HoldRemEnvCopy(pane core.ID)
	DropRemEnvCopy(pane core.ID)
	TerminalHeat(pane string) (perf.HeatMark, bool)
	PulsedDot(gtx layout.Context, s core.Status, none bool, of uiview.PulseOf) layout.Dimensions
	MenusOf() *menus.Menus
	CountFindShown(current bool)
	AccountMoveBar(pane core.Pane) uiview.SlotView
	ActiveAgent() (core.Agent, string, bool)
	AddressBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView
	AgentCPUMark(gtx layout.Context, ms *cpu.CpuMarkState, label string, ag core.Agent) (layout.Dimensions, bool)
	AgentCPUTip(gtx layout.Context, ms *cpu.CpuMarkState, ag *core.Agent, row image.Point)
	AgentMenu(ag core.Agent, paneName string) []menus.MenuItem
	AgentShareBox(gtx layout.Context, ag core.Agent) layout.Dimensions
	AgentRemEnvBox(gtx layout.Context, ag core.Agent) layout.Dimensions
	RemEnvOverloaded(h core.RemEnv) string
	RemEnvRowFailed(wt core.Worktree) string
	AgentSrc() AgentSource
	AgentTooltip(gtx layout.Context, ag core.Agent, title string, where string) layout.Dimensions
	AnyMenuOpen() bool
	ApprovalAskView(gtx layout.Context, card core.ApprovalCard, where string) uiview.SlotView
	ApprovalBar(card core.ApprovalCard) uiview.SlotView
	ApprovalCard(gtx layout.Context, card core.ApprovalCard, large bool) layout.Dimensions
	AskDiffOpen(card core.ApprovalCard) bool
	ApprovalCardIn(gtx layout.Context, card core.ApprovalCard, large bool, ask bool) layout.Dimensions
	CardAsk(gtx layout.Context, card core.ApprovalCard, id string, head *uiview.AskHeadParts, deaf bool, lit string, inCard bool) layout.Dimensions
	ArmPrefix(gtx layout.Context, e key.Event, scopes []keymap.Scope) bool
	AskHeadOf(a uiview.PromptAsk, group []uiview.PromptAsk) string
	AskHeldProposal(card core.ID) int
	AskedAgo(at time.Time) string
	AtLimit(paneID core.ID) bool
	BarCard(caller core.ID) (core.ApprovalCard, bool)
	BarChord() string
	BarPrimary(paneID core.ID) bool
	BarTakesReturn(paneID core.ID) bool
	BatchChip(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions
	BudgetMenuItem(ag core.Agent) menus.MenuItem
	BusyButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool, busy bool) layout.Dimensions
	Buttons() pointer.Buttons
	CallerOf(card core.ApprovalCard) core.ID
	CardAskReview(card core.ID) *widget.Clickable
	CardBatch(card core.ApprovalCard) (threads []core.ID, n int)
	ApproveCard(cmd core.ApproveCard) bool
	CardCallee(card core.ApprovalCard) string
	CardDeaf(card core.ApprovalCard, now time.Time) bool
	CardFootKeys(card core.ID) (n int, main int)
	CardFootLit(card core.ID) bool
	CardOfTab(id core.ID) (core.ID, bool)
	CardShown(card core.ApprovalCard, now time.Time) bool
	CardTitle(card core.ApprovalCard) string
	CellHeight(gtx layout.Context, f font.Font, size unit.Sp) (height int, baseline int)
	CellWidth(gtx layout.Context, f font.Font, size unit.Sp) int
	Changes() uiview.ChangesSource
	ChordContent(label string, hint string, kind kit.ButtonKind, size kit.ButtonSize) func(ink color.NRGBA) layout.Widget
	ClickCount(gtx layout.Context, key string) int
	ClosePaneCmd(id core.ID) core.Command
	ClosePeek()
	CloseTab(tab core.Tab)
	CloseTabs(tabs []core.Tab, cmd core.Command)
	CollectAsks(caller core.ID, out []uiview.PromptAsk) []uiview.PromptAsk
	ComingRows(rows []uiview.TreeRow, sp *core.Space, idx int) []uiview.TreeRow
	ComingWorktrees(sp *core.Space) int
	CommandBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView
	CommandBusy(c core.Command) bool
	CommandSince(c core.Command) time.Time
	ComposerChord(gtx layout.Context, wt core.Worktree, send bool) bool
	ConciergeOutboxBar() uiview.SlotView
	ConciergePeeking() bool
	ConfirmRemoveMerged(sp core.Space)
	ContinueBar(pane core.Pane) uiview.SlotView
	WakeBoxType(pane core.ID, text string)
	WakeBoxOpen(pane core.ID, auto bool) bool
	WakeBoxGone(gtx layout.Context, pane core.ID, term event.Tag)
	WakeBox(gtx layout.Context, pane core.Pane, term event.Tag) layout.Dimensions
	WakeBoxWaiting(gtx layout.Context, pane core.Pane) layout.Dimensions
	ContinueHolds(pane core.ID) bool
	ContinueMenuItem(pane core.ID) menus.MenuItem
	MoveItems(pane core.ID) []menus.MenuItem
	MoveSelectionItems(sel []core.Agent) []menus.MenuItem
	MoveToAccountSub(sel []core.Agent) []menus.MenuItem
	ForkMenuItem(pane core.ID) menus.MenuItem
	CornerPane() core.ID
	CountFailed(wt core.ID) (line, whole string)
	DirtyBadge(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions
	DirtyCard(gtx layout.Context, sp core.Space, wt core.Worktree, d core.Dirty, links *DirtyLinks) layout.Dimensions
	DirtyCardShown(wt core.ID) (core.Dirty, bool)
	DirtyCountTip(gtx layout.Context, id string, sentence string) layout.Dimensions
	DirtyLabel(wt core.ID) string
	DirtyOf(wt core.ID) (core.Dirty, bool)
	DirtyRead(wt core.ID) (core.Dirty, bool)
	DirtyRollup(gtx layout.Context, sp core.Space) layout.Dimensions
	DisabledButton(gtx layout.Context, id string, label string, why string) layout.Dimensions
	SmallDisabledButton(gtx layout.Context, id string, label string, why string) layout.Dimensions
	MoveOutButton(gtx layout.Context, pane core.ID) layout.Dimensions
	MoveOutItems(pane core.ID) []menus.MenuItem
	DockHasKeys() bool
	OverviewHasKeyboard() bool
	Dot(gtx layout.Context, s core.Status, none bool) layout.Dimensions
	DotWidget(s core.Status, none bool) layout.Widget
	DropButton(gtx layout.Context, c *widget.Clickable, id string, icon *widget.Icon, label string, open bool) layout.Dimensions
	EatPrefixText() bool
	Editor(ed *widget.Editor, hint string) material.EditorStyle
	Escape()
	FetchFailed(sp *core.Space) (line, whole string)
	FileIcon(label string, p string, size unit.Dp) layout.Widget
	FileRows(rows []uiview.TreeRow, sp *core.Space, idx int, wt *core.Worktree) []uiview.TreeRow
	FilesChevron(gtx layout.Context, c *widget.Clickable, sp core.Space, wt core.Worktree, row bool) layout.Dimensions
	ToggleFiles(wt core.ID)
	FindBarInput(gtx layout.Context, f *findview.FindBar) (step int, changed bool, closed bool)
	FocusArea() uiview.FocusArea
	FocusToolWindow(gtx layout.Context, id uiview.ToolWindowID)
	FocusedToolWindow() uiview.ToolWindowID
	FrameN() uint64
	FreshBadge(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions
	FreshCard(gtx layout.Context, sp core.Space, wt core.Worktree, f core.Freshness, links *FreshLinks) layout.Dimensions
	FreshnessOf(wt core.ID) (core.Freshness, bool)
	FromWhenRoom(gtx layout.Context, id string, parent string) layout.Dimensions
	WindowHandsAt() time.Time
	HasFreshnessSource() bool
	HasLinkSource() bool
	HasSandboxSource() bool
	HeatOf(key string) (perf.HeatMark, bool)
	Hint(a keymap.Action) string
	HoldSpacesTop(gtx layout.Context, l *layout.List, rows []uiview.TreeRow) bool
	SpacesCursor(rows []uiview.TreeRow) int
	Home() string
	Icons() kit.IconSet
	InField() bool
	InfoShownFor(pane core.ID) bool
	OpenForwards(pane core.ID)
	ForwardsOff(pane core.ID) string
	InterruptedBar(ag core.Agent, now time.Time) uiview.SlotView
	KeyAnswered() key.Name
	KeyAt() time.Time
	KeyRepeat() bool
	Keycap(gtx layout.Context, s string) layout.Dimensions
	Km() keymap.Keymap
	LargeCard() (core.ApprovalCard, bool)
	ProposalComes(card core.ApprovalCard) bool
	LayoutFileRow(gtx layout.Context, r uiview.TreeRow, h uiview.FileHost) layout.Dimensions
	FileDragEvents(gtx layout.Context, host string, geo uiview.TreeGeo)
	FileDragArea(gtx layout.Context, host string)
	LayoutFileDragChip(gtx layout.Context, host string)
	LayoutFindBar(gtx layout.Context, f *findview.FindBar, id string, placeholder string) layout.Dimensions
	LayoutLinkPick(gtx layout.Context, pane core.ID, size image.Point, anchor func(link term.Link, panel image.Point) image.Point)
	LayoutPings(gtx layout.Context, top int)
	LayoutSlotIn(gtx layout.Context, pane core.Pane, ag core.Agent, urg [uiview.SlotKinds]int8, _ int, home uiview.PromptHome) layout.Dimensions
	LayoutTreeFilter(gtx layout.Context, f *uiview.TreeFilter, id string, area uiview.FocusArea, count string, none bool) layout.Dimensions
	LetChildrenGo(ids ...core.ID)
	Lines(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions
	LinkPickPane() (pane core.ID, ok bool)
	LinkPreview(found core.LinkTargets) string
	OpensWith(target string) string
	LinkTargets(pane core.ID, text string) core.LinkTargets
	TokenImage(pane core.ID, n int, line string) (core.TokenImage, bool)
	TokenPicture(key string) (diffimage.Picture, bool)
	LinksPending() bool
	Look() uiview.Presentation
	LookForAgents()
	LooserLines(picked core.Sandbox) []string
	McpAskAnsweredOf(pane core.ID) (core.MCPAsk, bool)
	McpAskBar(pane core.Pane) uiview.SlotView
	McpAsked(pane core.ID, name string) bool
	McpNewBar(pane core.Pane, ag core.Agent) uiview.SlotView
	McpNewAsk(pane core.Pane, ag core.Agent) (asksheet.Ask, bool)
	McpNewAnswer(pane core.Pane, press asksheet.Press)
	McpRestartAsk(pane core.Pane, ag core.Agent) (asksheet.Ask, bool)
	McpRestartAnswer(pane core.Pane, press asksheet.Press)
	McpRestartAsks(pane core.Pane) (key string, ok bool)
	McpWaiting(pane core.Pane) []core.MCPServerUse
	MemoryBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView
	MergeAnyway(wt core.ID, number int)
	MergeWaitMark(gtx layout.Context, space string, wt core.Worktree) layout.Dimensions
	MergedShown(wt core.ID) bool
	MoveToAccountItem(ag core.Agent) menus.MenuItem
	Modal() string
	MoveAgentsSelection(step int)
	NavAsked() bool
	NavGo(cmd core.Command)
	NavLine(p core.NavPlace) (string, string)
	NestedFrom(sp *core.Space, wt *core.Worktree) string
	NestedWorktrees(sp *core.Space, kept []*core.Worktree, wts []*core.Worktree, depths []int8) ([]*core.Worktree, []int8)
	NetworkBar(pane core.Pane, r *uiview.PaneRun) uiview.SlotView
	NetworkShut() map[core.ID]int
	NotePromptRow(id string, label string, line string, off bool)
	NoteComposer() (open bool, card core.ID)
	NoteHere(card core.ApprovalCard, ref string) bool
	NoticesHeight() int
	RightOfMain() int
	Now() time.Time
	OpenAgentInfo(pane core.ID)
	OpenAskedWorktree(card core.ApprovalCard, it core.ApprovalItem)
	OpenConfirm(spec uiview.ConfirmSpec)
	OpenCreatePR(wt core.Worktree)
	OpenInBento(path string, line int)
	OpenLinkPick(pane core.ID, link term.Link, found core.LinkTargets, system bool)
	OpenLinkTarget(pane core.ID, found core.LinkTargets, t core.LinkTarget, system bool)
	OpenMenus() []*menus.Menu
	OpenNewSpaceSheet()
	OpenOverviewNewTab()
	OpenOverviewRecent()
	OpenSettingsAt(p uiview.SettingsPage)
	OpenShellNote(pane core.ID, news *core.ShellNews)
	OpenSpaceMCP(sp core.Space, server ...string)
	OpenSpaceSettings(sp core.Space)
	OpenSpaceSettingsOn(sp core.Space, tab uiview.SpaceTab)
	OpenSpaceSettingsRow(sp core.Space, key string)
	OpenTab(at NewTabPlace, cmd core.NewTab)
	OutboxBar(ag core.Agent, now time.Time) uiview.SlotView
	OutboxSays(ag core.Agent, now time.Time) core.OutboxSaid
	OverviewPanelRight() bool
	OverviewPanelShown() bool
	OverviewRecentOpen() bool
	OverviewShipLayout(gtx layout.Context, f *OvShipFrame, view string, pr layout.Widget, prFoot layout.Widget) layout.Dimensions
	OverviewShipSee(gtx layout.Context, f *OvShipFrame, wt core.Worktree, front core.ApprovalCard, behind bool) (core.Worktree, core.ApprovalCard)
	OverviewShipViewName(gtx layout.Context, f *OvShipFrame, wt core.Worktree, card core.ApprovalCard, view string) (label string, id string, tip string)
	PaneLacks(p core.Pane) []restart.Lack
	RestartWords(lacks []restart.Lack, who string) string
	PaneMatch(e key.Event, scopes ...keymap.Scope) (keymap.Action, bool)
	PaneMenu(pane core.Pane) []menus.MenuItem
	PaneRestartBar(pane core.Pane, ag core.Agent) (uiview.SlotView, bool)
	RollingBar(pane core.Pane) uiview.SlotView
	OwnRestart(pane core.Pane, lacks []restart.Lack) bool
	RowLacks(pane core.Pane) []restart.Lack
	RestartAsk(pane core.Pane, ag core.Agent) (asksheet.Ask, bool)
	SignInTabAsk(pane core.Pane) (asksheet.Ask, bool)
	SignInTabAnswer(pane core.Pane, press asksheet.Press)
	RestartAnswer(pane core.Pane, press asksheet.Press)
	PaneRuns(pane core.Pane) (r uiview.PaneRun)
	PaneTookFocus(id core.ID)
	PathTargets(pane core.ID, text string) (core.LinkTargets, bool)
	CommitLink(pane core.ID, hash string) (core.OpenCommit, bool)
	Peeking() bool
	Pinch() func() float32
	TurnBarOf(ag core.Agent) (core.TurnBar, bool)
	TurnBarView(gtx layout.Context, pane core.Pane, ag core.Agent) uiview.SlotView
	TurnBarWords(ag core.Agent) string
	PrAfterBar(pane core.Pane, ag core.Agent, p uiview.PrAfter) uiview.SlotView
	PrAfterOf(wt core.ID) (uiview.PrAfter, bool)
	ApprovedPRPreparing(wt core.ID, p uiview.PrAfter) bool
	PrBadge(gtx layout.Context, spaceName string, wt core.Worktree, m *uiview.PRMarks) layout.Dimensions
	PrBadgeButton(wt *core.Worktree, m *uiview.PRMarks, named bool) (*widget.Clickable, string)
	PrCards(spaceName string, wt core.Worktree, m *uiview.PRMarks) (badge, want layout.Widget)
	PrSendBody(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend, foot bool) layout.Dimensions
	PrSendButton(gtx layout.Context, wt core.Worktree, ps *uiview.PrSend, id string, moves bool) layout.Dimensions
	PrSendFill(wt core.ID, ps *uiview.PrSend)
	PrSendFor(wt core.ID, from uiview.PrSendFrom) *uiview.PrSend
	PrSendGo(wt core.ID, ps *uiview.PrSend) bool
	PrSendNothing(gtx layout.Context) layout.Dimensions
	PrSendShown(wt core.ID, agent core.ID) bool
	PrSendUnder(gtx layout.Context, ag core.Agent) layout.Dimensions
	PrSendWords(wt core.ID, from uiview.PrSendFrom, numbered bool) string
	PrSends() map[core.ID]*uiview.PrSend
	PrTooltip(gtx layout.Context, wt core.ID, pr forge.PR) layout.Dimensions
	PrWant(wt core.Worktree) (core.PRWant, bool)
	PrWantTooltip(gtx layout.Context, w core.PRWant, written *core.PRDraft) layout.Dimensions
	PrefixKey(gtx layout.Context, e key.Event, scopes []keymap.Scope, run func(keymap.Action)) bool
	PrefixRelease(e key.Event) bool
	PreparingOf(ag *core.Agent) string
	PressCount(gtx layout.Context, key string) int
	PressedNow(gtx layout.Context, c *widget.Clickable) (key.Modifiers, bool)
	Prompt(gtx layout.Context, caller core.ID, home uiview.PromptHome) layout.Dimensions
	PromptAllow(p *uiview.PromptDraw, scope core.GrantScope) bool
	PromptAllowOnce(caller core.ID, home uiview.PromptHome) bool
	PromptCount(caller core.ID) int
	PromptFront(caller core.ID, home uiview.PromptHome) (*uiview.PromptState, uiview.PromptAsk, bool)
	PromptGiveKeysBack(caller core.ID)
	PromptInFront(paneID core.ID) bool
	PromptOf(caller core.ID, home uiview.PromptHome, now time.Time) (*uiview.PromptDraw, bool)
	PromptSee(caller core.ID, home uiview.PromptHome)
	PromptStateOf(caller core.ID, home uiview.PromptHome) *uiview.PromptState
	PromptTakeKeys(gtx layout.Context, caller core.ID) bool
	ProposalDone(card core.ApprovalCard) bool
	ProposalUndoWake(card core.ApprovalCard, now time.Time)
	PullNewWorktree(pane core.ID, link string) (core.Worktree, bool)
	Pulls() uiview.PullSource
	ReadGroupOf(st *uiview.PromptState, a uiview.PromptAsk) []uiview.PromptAsk
	ReduceMotion() bool
	ReleaseNested()
	RenameAgent(ag core.Agent)
	RenameEditor(gtx layout.Context, id string) layout.Dimensions
	Renaming(kind uiview.RenameKind, id core.ID) bool
	ReplyTakesReturn() bool
	ReplyWaitsForReturn() bool
	ReplyTerminal(gtx layout.Context, ag core.Agent, focus bool) layout.Dimensions
	RepoFile(root string) (sandbox.RepoFile, error)
	RestartChanges(sp core.Space, pane core.Pane, ag core.Agent) []string
	ReviewServer(pane core.ID, name string)
	RootFocusTag() event.Tag
	Row(id core.ID) *RowState
	RowPanelOpen() bool
	RowResume(gtx layout.Context, st *RowState, ag core.Agent) layout.Dimensions
	Rows() map[core.ID]*RowState
	RunAction(gtx layout.Context, a keymap.Action, how analytics.How)
	SplitAlong(pane core.ID)
	CountAction(a keymap.Action, how analytics.How)
	ShareClick(a keymap.Action)
	CountByHand(a keymap.Action)
	CountUse(f func(*reportpb.Usage))
	RunCommand(cmd core.Command)
	TakeCreateTyped(pane core.ID) string
	SandboxBar(gtx layout.Context, pane core.Pane, r *uiview.PaneRun) uiview.SlotView
	SandboxPaste(pane core.ID, text string, ctrlV bool, ask func(core.PictureAsk, func(int)), typeText, nothing func())
	SandboxState(gtx layout.Context, pane core.Pane) layout.Dimensions
	DidntStartCard(gtx layout.Context, pane core.Pane, c uiview.DidntStartCard) layout.Dimensions
	StartToast(gtx layout.Context, pane core.Pane) layout.Dimensions
	MoveToast(gtx layout.Context, pane core.Pane) layout.Dimensions
	SandboxTabOf(pane core.ID) *uiview.SandboxTab
	SaveBuffers(tabs []core.Tab, wts []core.ID)
	SbIcons() uiview.SandboxIcons
	Scopes() []keymap.Scope
	ScratchRows(rows []uiview.TreeRow) []uiview.TreeRow
	ScratchesOpen() bool
	SegmentedTips(gtx layout.Context, size kit.ButtonSize, id string, btns []*widget.Clickable, labels []string, ids []string, tips []string, on int) layout.Dimensions
	SelectTreeRow(r uiview.TreeRow)
	SendBackHere(pane core.ID) (core.ApprovalCard, bool)
	SendBackOverTerminal(gtx layout.Context, pane core.ID, size image.Point, top int)
	SendHereBar(gtx layout.Context, ag core.Agent) uiview.SlotView
	SendHereShown(ag core.Agent) bool
	SetAskHead(h *uiview.AskHeadParts)
	SetCardFootKeys(card core.ID, pressed int, lit int)
	SetCardPress(card core.ID, name string)
	SetFocusArea(a uiview.FocusArea)
	SetFocusedTab(id core.ID)
	SetHandsAt(at time.Time)
	SeenKey(e key.Event)
	ProgramGotKey()
	SetKeyAnswered(k key.Name)
	SetKeyAt(at time.Time)
	SetKeyRepeat(on bool)
	SetLastToolWindow(w uiview.ToolWindowID)
	SetLeaveField(on bool)
	SetLinksPending(on bool)
	SetPendingCopy(text string)
	SetRefocus()
	ShareLabel(id string, pct float64) layout.Widget
	ShellDisc(gtx layout.Context, n *core.ShellNews) layout.Dimensions
	ShellHereItem(wt core.Worktree, dir string) menus.MenuItem
	ShellNewsOf(pane core.ID) (*core.ShellNews, bool)
	ShellNoteField(gtx layout.Context, pane core.ID, news *core.ShellNews) layout.Dimensions
	ShellNoteOpen(pane core.ID, seq int) bool
	ShellSendLabel(pane core.ID) (label string, start bool)
	Shells() uiview.ShellLookup
	ShipButton(gtx layout.Context, c *widget.Clickable, id string, label string, hint string, kind kit.ButtonKind) layout.Dimensions
	ShipChangesActionIn(k uiview.HomeKind, a keymap.Action, wt core.Worktree) bool
	ShipDecide(gtx layout.Context, wt core.Worktree, card core.ApprovalCard, send bool)
	ShipEnded(card core.ApprovalCard) string
	ShipLand(k uiview.HomeKind, card core.ApprovalCard)
	ShipTabView() (string, core.Worktree, core.ApprovalCard, bool)
	ShipViews(card core.ApprovalCard) []string
	ShowCPUUse(terminal string)
	ShowShipFileLater(k uiview.HomeKind, key string)
	ShownPings() []core.Ping
	SignInBar(pane core.Pane, ag core.Agent, where string) uiview.SlotView
	SignInBarOf(pane core.Pane, ag core.Agent, where string, w core.MCPSignIn) uiview.SlotView
	BrowserBarOf(pane core.Pane, ag core.Agent, where string, b core.BrowserAsk) uiview.SlotView
	SignInFromBar(w core.MCPSignIn)
	SignInOf(pane core.ID) (core.MCPSignIn, bool)
	SignInViewOf(url string, name string, now time.Time) uiview.SignInView
	Sink() *uiview.Sink
	SmallButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool) layout.Dimensions
	SmallButtonKind(gtx layout.Context, c *widget.Clickable, id string, label string, kind kit.ButtonKind) layout.Dimensions
	SpaceCPUMark(gtx layout.Context, ms *cpu.CpuMarkState, sp *core.Space) layout.Dimensions
	SpaceCPUTip(gtx layout.Context, ms *cpu.CpuMarkState, sp *core.Space, row image.Point)
	SpaceConfigOf(sp core.Space, now time.Time) spaceconfig.Config
	SpaceMenu(sp core.Space, idx int) []menus.MenuItem
	ScratchMenu(p string) []menus.MenuItem
	SpaceRollupMarks(gtx layout.Context, name string, r SpaceRollup) layout.Dimensions
	SpaceRollupOf(sp core.Space) SpaceRollup
	SpaceShare(gtx layout.Context, sp core.Space, share float64) layout.Dimensions
	SpacesEmptyMenu() []menus.MenuItem
	SpacesFileHost(inGroup bool, depth int8) uiview.FileHost
	SpacesFilterInput(gtx layout.Context)
	SpacesTreeDrawn()
	Spinner(c kit.Colour) layout.Widget
	StartRename(kind uiview.RenameKind, id core.ID, current string)
	StartWorkFrom(link string)
	State() *core.State
	StemTable(gtx layout.Context, f font.Font, size unit.Sp) *theme.StemTable
	StripButton(strip string, id string) *kit.ActionClick
	TabByID(id core.ID) (core.Worktree, core.Tab, bool)
	TerminalModeNow() theme.Mode
	TextField(ed event.Tag, area uiview.FocusArea)
	TextWidth(gtx layout.Context, f font.Font, size unit.Sp, text string) int
	TileCPUMark(gtx layout.Context, terminal string) layout.Dimensions
	ToggleScratches()
	ToolWindowShown(id uiview.ToolWindowID) bool
	ToolWindowSub(gtx layout.Context, title string, sub layout.Widget, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions
	TreeFilterEmpty(gtx layout.Context, f *uiview.TreeFilter, id string) layout.Dimensions
	TreeFilterFor(key string) *uiview.TreeFilter
	TreeFilterInput(gtx layout.Context, f *uiview.TreeFilter, nav uiview.TreeFilterNav)
	TreeFilters() map[string]*uiview.TreeFilter
	UnansweredAmong(tabs []core.Tab, wts []core.ID) bool
	UnsendPR(wt core.ID, send uiview.PrSent) (undone bool, copied bool)
	VimOn() bool
	WaitWordOf(pane core.ID, k core.WaitKind) string
	FailMark(gtx layout.Context, size int) layout.Dimensions
	WindowFocused() bool
	WithNetworkShut(gtx layout.Context, v uiview.SlotView, pane core.Pane) uiview.SlotView
	WorktreeAgent(wt core.ID) (core.Agent, bool)
	WorktreeByID(id core.ID) (core.Worktree, bool)
	WorktreeCPUBox(wt *core.Worktree) layout.Widget
	WorktreeCPUMark(gtx layout.Context, ms *cpu.CpuMarkState, spaceName string, wt *core.Worktree) layout.Dimensions
	WorktreeCPUTip(gtx layout.Context, ms *cpu.CpuMarkState, spaceName string, wt *core.Worktree, row image.Point)
	WorktreeMenu(gtx layout.Context, sp core.Space, wt core.Worktree) []menus.MenuItem
	WorktreeTooltip(gtx layout.Context, sp core.Space, wt core.Worktree) layout.Dimensions
	ZoomTerminal(step int)
}
