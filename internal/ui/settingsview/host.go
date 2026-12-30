package settingsview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type SettingsView struct {
	*kit.Kit
	Host
	Concierge    ConciergeView
	ConciergeSrc ConciergeSource
	langOrder    LangOrderSource
	SbTabs       map[core.ID]*uiview.SandboxTab
	startMores   map[core.ID]*startMore
	plans        map[core.ID]*planMem
	tryBtns      map[core.ID]*tryButtons
	repoMems     map[core.ID]*repoMem
	fileBand     fileBandState
	CreateListSt CreateListState
	McpSrc       MCPSource
	Mcpv         McpViews
	PermSearch   PermSearchCache
	Settings     SettingsState
	SettingsWas  SettingsWhere
	RepoFiles    RepoFilesSource
	RepoReads    map[string]*RepoRead
	ToolsSrc     ToolsSource
	GhChecker    GitHubChecker
	ReviewSrc    ReviewSource
	SbxPage      SandboxesView
	Sheets       AskSheets
	localNet     map[string]*widget.Clickable
}

type Host interface {
	RollingRowWords(place core.ID) (string, bool)
	AskForceRolling(place, pane core.ID)
	RollingNowOff(place core.ID) string
	HelperWaitsWords() string
	AskUpdateHelperNow()
	DaemonRow() core.DaemonRow
	SecureInputHere() bool
	HasModelMark(model string) bool
	ModelMark(gtx layout.Context, model string, size unit.Dp, c kit.Colour) layout.Dimensions
	ProgramMark(gtx layout.Context, kind core.AgentKind, size unit.Dp) layout.Dimensions
	WakeBoxOpen(pane core.ID, auto bool) bool
	BudgetPlaceName(owner core.BudgetOwner) string
	BudgetRows(owner core.BudgetOwner) []menus.MenuItem
	HoldBarPrimary(pane core.Pane, ag core.Agent) bool
	HoldBarTakesReturn(pane core.Pane, ag core.Agent) bool
	MenusOf() *menus.Menus
	AccountsSrc() uiview.AccountsSource
	ActiveAgent() (core.Agent, string, bool)
	ActivityText(ag core.Agent, now time.Time) string
	AddDangerID(id string)
	AgeLit(gtx layout.Context, st *uiview.LiveRow, seeing bool, mode string) float32
	AgentGets(space core.ID, kind core.AgentKind, setting string, staged core.CommandInputs, from string, keep func(core.CommandLine) bool) layout.Widget
	AgentSourceSet() bool
	AppProposalMarks(b *PageRows) map[int]core.ApprovalItem
	AppProposalRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, w layout.Widget) layout.Dimensions
	AppearanceTiles(gtx layout.Context) layout.Dimensions
	ApplyingLine(gtx layout.Context, card core.ApprovalCard) layout.Dimensions
	ConciergeAtOnce(gtx layout.Context) layout.Dimensions
	ApprovalCard(gtx layout.Context, card core.ApprovalCard, large bool) layout.Dimensions
	AskDeafFor(pane core.ID, now time.Time) bool
	AskPressDeafFor(pane core.ID, now time.Time) bool
	AskInPlace(gtx layout.Context, pane core.Pane, home uiview.PromptHome) layout.Dimensions
	AskPrimary(pane core.ID, home uiview.PromptHome) bool
	AskTakesReturn(pane core.ID) bool
	AskShown(pane core.ID, home uiview.PromptHome) bool
	BarCard(caller core.ID) (core.ApprovalCard, bool)
	Beta(f core.BetaFeature) bool
	BetaMark(gtx layout.Context, f core.BetaFeature) layout.Dimensions
	BetaMarkPlain(gtx layout.Context, f core.BetaFeature, ink color.NRGBA) layout.Dimensions
	BetaMarkWidth(gtx layout.Context) int
	BetaPage(gtx layout.Context) layout.Dimensions
	BetaRows(b *PageRows)
	RemEnvsPage(gtx layout.Context) layout.Dimensions
	RemovedWorktreesPage(gtx layout.Context) layout.Dimensions
	OpenRemovedWorktrees()
	OutputBox(gtx layout.Context, label string, o uiview.Output, st *uiview.OutputState) layout.Dimensions
	SbRemEnvPlaces(gtx layout.Context, sp core.Space) []SbPlace
	SbRemEnvGroups(gtx layout.Context) []SbPlaceGroup
	RemEnvsRows(b *PageRows)
	RemEnvsFound(b *PageRows)
	RemEnvsCrumbs() []CrumbPart
	RemEnvsLead() (string, kit.Colour)
	RemovedLead() (string, kit.Colour)
	RemEnvsToList()
	RemEnvTabRunning(id core.ID) string
	BlockShut(pane core.ID, k core.BlockKind) (*widget.Clickable, string)
	BusyButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool, busy bool) layout.Dimensions
	ButtonHeight(gtx layout.Context, size kit.ButtonSize) int
	CardCallee(card core.ApprovalCard) string
	CardShown(card core.ApprovalCard, now time.Time) bool
	CellHeight(gtx layout.Context, f font.Font, size unit.Sp) (height int, baseline int)
	CellWidth(gtx layout.Context, f font.Font, size unit.Sp) int
	ChangedRowBar(gtx layout.Context, yours bool, w layout.Widget) layout.Dimensions
	Changes() uiview.ChangesSource
	Checkbox(id string, b *widget.Bool, label string) layout.Widget
	CheckboxGreyed(id string, on bool, label string) layout.Widget
	CheckboxSmall(id string, b *widget.Bool, label string) layout.Widget
	Chip(gtx layout.Context, c *widget.Clickable, id string, label string, on bool) layout.Dimensions
	CloseDialog()
	ComboField(id string, label string, c *kit.Combo, hint string) layout.Widget
	ComboRow(id string, c *kit.Combo, hint string) layout.Widget
	RowField(id string, ed *widget.Editor, hint string, holds kit.FieldText) layout.Widget
	PathRowField(id string, ed *widget.Editor, hint string, o uiview.PathOpts) layout.Widget
	PathFieldLabelled(id, label string, ed *widget.Editor, hint string, o uiview.PathOpts) layout.Widget
	FinderOverField(key string, over bool) bool
	TakeFinderDrop(key string) (string, bool)
	PathAround(id string, ed *widget.Editor, o uiview.PathOpts, field layout.Widget) layout.Widget
	CommandHeader(gtx layout.Context, key string, title string, lines []core.CommandLine) layout.Dimensions
	CommandLines(gtx layout.Context, key string, sp core.Space, lines []core.CommandLine, maxHeight unit.Dp) layout.Dimensions
	CompareRow(gtx layout.Context, card core.ApprovalCard, r *uiview.ApprovalRow, id string, key string, newer string) layout.Dimensions
	CompareView(gtx layout.Context, card core.ApprovalCard) layout.Dimensions
	ConciergeInColumn() bool
	ConciergeFillsPane() bool
	ConciergeOpen() bool
	ConciergePulse(gtx layout.Context) float32
	CopyCommand(gtx layout.Context, key string, lines []core.CommandLine) layout.Dimensions
	CopyLinkWords(c *uiview.SignInControls, now time.Time) string
	DangerButton(gtx layout.Context, c *widget.Clickable, id string, label string) layout.Dimensions
	DisabledButton(gtx layout.Context, id string, label string, why string) layout.Dimensions
	SmallDisabledButton(gtx layout.Context, id string, label string, why string) layout.Dimensions
	MoveOutButton(gtx layout.Context, pane core.ID) layout.Dimensions
	MoveOutItems(pane core.ID) []menus.MenuItem
	StartOutShown(pane core.ID) bool
	CancelStartSheet(pane core.ID)
	RemEnvBusySince(id core.ID) string
	DisabledButtonFace(gtx layout.Context) layout.Dimensions
	Dot(gtx layout.Context, s core.Status, none bool) layout.Dimensions
	DotSized(gtx layout.Context, s core.Status, none bool, size unit.Dp) layout.Dimensions
	DotWidget(s core.Status, none bool) layout.Widget
	DrawConciergeTerm(gtx layout.Context, t uiview.Terminal) layout.Dimensions
	DropButton(gtx layout.Context, c *widget.Clickable, id string, icon *widget.Icon, label string, open bool) layout.Dimensions
	Editor(ed *widget.Editor, hint string) material.EditorStyle
	Editors() map[*widget.Editor]bool
	EffectWords(sp core.Space, eff spacesettings.Effect, keys []string) (string, kit.Colour)
	EmptyHint(gtx layout.Context, s string) layout.Dimensions
	Field(id string, label string, ed *widget.Editor, hint string, readOnly bool) layout.Widget
	FieldFor(id string, label string, ed *widget.Editor, hint string, holds kit.FieldText) layout.Widget
	FieldOf(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, key string, multi bool) (ed *widget.Editor, editable bool)
	FlushProposal(card core.ApprovalCard, cmds []core.Command)
	FocusArea() uiview.FocusArea
	GoToCard(c core.ApprovalCard)
	HeldInProposal() bool
	HideToolWindow(id uiview.ToolWindowID)
	Hint(a keymap.Action) string
	Home() string
	Icons() kit.IconSet
	InProposal() bool
	InfoShownFor(pane core.ID) bool
	InspectRepoAt(path string) (worktree.Repo, error)
	ReadBehind(read func())
	InstallLangServer(langID string)
	CheckLangServer(langID string)
	LangDownloads() []lang.Download
	RemoveLangDownload(r server.Runtime)
	InstalledAgentList() (list []core.FoundAgent, looked bool)
	InterfaceZoom() int
	KeepProposalWhere()
	Km() keymap.Keymap
	LangSourceSet() bool
	LayoutDialog(gtx layout.Context)
	LayoutPerf(gtx layout.Context, v *PerfView) layout.Dimensions
	LayoutSlot(gtx layout.Context, pane core.Pane, ag core.Agent, urg [uiview.SlotKinds]int8, n int) layout.Dimensions
	LinkedText(gtx layout.Context, id string, s string, page string, click *widget.Clickable, linkID string, size unit.Sp, ink kit.Colour) layout.Dimensions
	Live() *core.State
	LiveMode() string
	Look() uiview.Presentation
	McpCredential(url string) (mcp.CredentialInfo, bool)
	McpPrimary(pane core.ID, home uiview.PromptHome) bool
	McpWaitOf(pane core.ID) uiview.McpWait
	MdBodySize() unit.Sp
	CodeText(gtx layout.Context, id, lang, text string, notes map[int]uiview.LineNote) layout.Dimensions
	ReportText(gtx layout.Context, id, text string, notes map[int]uiview.LineNote) layout.Dimensions
	MuteSetting(gtx layout.Context) layout.Dimensions
	NewAgentCommand(space core.ID, kind core.AgentKind, staged core.CommandInputs) ([]core.CommandLine, bool)
	NewDialog(kind uiview.DialogKind, target core.ID) SettingsDialog
	NewSpaceProposalItems(gtx layout.Context, p *SpacePage)
	NoteDrawn(card core.ID, item core.ID, key string, text string)
	NoteNetworkShut(pane core.ID, total int)
	NoteProposalDrawn(card core.ApprovalCard, now time.Time)
	NotificationLog() string
	AnalyticsRecorder() *analytics.Recorder
	CountUse(f func(*reportpb.Usage))
	AnalyticsOffBy() string
	AnalyticsDir() string
	NotifyState() func() (NotifyState, string)
	Now() time.Time
	OpenAgentInfo(pane core.ID)
	AskRestartUnsandboxed(pane core.ID)
	OpenConfirm(spec uiview.ConfirmSpec)
	AskUpdateRemEnv(id core.ID)
	OpenCommandSetting(sp core.Space, setting string)
	OpenCommitWindow(wt core.Worktree)
	OpenPermissions(c core.OpenPermissions)
	OpenUsagePopup()
	OpenWhileSheet()
	OutlineTag(gtx layout.Context, id string, text string, c color.NRGBA) layout.Dimensions
	OverviewArrivalHolds(paneID core.ID, home uiview.PromptHome) bool
	OverviewInside() bool
	OverviewOpen() bool
	PageInProposal(card core.ApprovalCard) bool
	PaneAskCount(paneID core.ID, home uiview.PromptHome) int
	PaneAskDrawnLast(paneID core.ID, home uiview.PromptHome) bool
	PaneNotRunning(pane core.Pane) string
	ParamRow(gtx layout.Context, id string, f uiview.ParamField, ed *widget.Editor, editable bool, large bool) layout.Dimensions
	PermsBesideBlocks(gtx layout.Context, f *SpaceMCPForm, sp core.Space, s *uiview.PermServer) layout.Dimensions
	PermsReviewBlock(gtx layout.Context, f *SpaceMCPForm, sp core.Space, s *uiview.PermServer, id string) layout.Dimensions
	Pill(gtx layout.Context, bg color.NRGBA, fg color.NRGBA, s string) layout.Dimensions
	PressCount(gtx layout.Context, key string) int
	PressedNow(gtx layout.Context, c *widget.Clickable) (key.Modifiers, bool)
	PromptCount(caller core.ID) int
	PromptSee(caller core.ID, home uiview.PromptHome)
	ProposalAsk(card core.ApprovalCard) asksheet.Ask
	ProposalAnswered(now time.Time) (asksheet.Result, []core.ID, bool)
	UndoAnsweredProposal(now time.Time) bool
	ProposalPressed(gtx layout.Context, card core.ApprovalCard, press asksheet.Press)
	ProposalNote(gtx layout.Context, card core.ApprovalCard) layout.Dimensions
	ProposalNowAfter(card core.ApprovalCard, word func(gtx layout.Context, ch core.SettingChange, yours bool) layout.Dimensions) layout.Widget
	ProposalChangesAt(card core.ApprovalCard, space core.ID, keys []string) []core.ApprovalItem
	ProposalCommitPage(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) layout.Dimensions
	ProposalFoot(gtx layout.Context, card core.ApprovalCard) layout.Dimensions
	ProposalInput(gtx layout.Context, card core.ApprovalCard)
	ProposalKeys(gtx layout.Context, card core.ApprovalCard)
	ProposalNavHead(gtx layout.Context, p uiview.ProposalPage) layout.Dimensions
	ProposalNavRow(gtx layout.Context, p uiview.ProposalPage, i int) layout.Dimensions
	ProposalPages(card core.ApprovalCard) []uiview.ProposalPage
	ProposalRowLines(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, effect bool) []layout.FlexChild
	ProposalSettingsOf(sp core.Space) *spacesettings.Space
	ProposalSpacePage(p *SpacePage)
	ProposalTag(gtx layout.Context, id string, yours bool) layout.Dimensions
	ProposalWhy(ch core.SettingChange) string
	ProposalAskAbout(ch core.SettingChange)
	ProposalWaitsLine(card core.ApprovalCard) asksheet.Result
	ProposalWaitsPressed(card core.ApprovalCard, press asksheet.ResultPress)
	ProposedSpaceHead(gtx layout.Context, sp core.Space) layout.Dimensions
	Pulls() uiview.PullSource
	Radio(id string, g *kit.RadioGroup, key string, label string) layout.Widget
	RadioButton(gtx layout.Context, c *widget.Clickable, id string, label string, note string, on bool) layout.Dimensions
	RadioDot(gtx layout.Context, on bool) layout.Dimensions
	ReduceMotion() bool
	Modal() string
	RefocusConcierge()
	ConciergeKeysAsked() bool
	SuggestionsKey() string
	RefreshInstalledAgents()
	NoteAgentInstallDrawn(word string)
	ReposKnown() bool
	Restart(panes []core.ID, how core.PendingRestart)
	RestartLacksAction(pane core.Pane, ag core.Agent) (uiview.StripAction, bool)
	RestartOfferBar(gtx layout.Context) layout.Dimensions
	RestartSheetAt(gtx layout.Context, size image.Point, footH int)
	ReviewServer(pane core.ID, name string)
	ReviewWaitingProposal()
	RowEffect(p *SpacePage, keys []string) (spacesettings.Effect, bool)
	RowOrder(pane core.Pane, ag core.Agent, urg [uiview.SlotKinds]int8, out []uiview.SlotKind) []uiview.SlotKind
	RuleIcon(r review.Rule) *widget.Icon
	Sandbox() SandboxSource
	SandboxRuns(t core.SandboxType) bool
	SandboxTypeName(t core.SandboxType, w layout.Widget) layout.Widget
	SandboxTypeOffered(t core.SandboxType, keep core.SandboxType) bool
	SbIcons() uiview.SandboxIcons
	ScriptInfoRow(id string, label string, value string, help string) layout.Widget
	ScriptNoneRow(k core.ScriptKind) layout.Widget
	ScriptRow(gtx layout.Context, p *SpacePage, sc core.Script) layout.Widget
	SetDialog(d SettingsDialog)
	SetUpWithConcierge()
	SetUpSpaceWithConcierge(space string)
	SetUpNewSpaceWithConcierge(words string)
	SetUpWhy() string
	AskSuggested(id string, ask core.ConciergeType)
	ShowKeyboardShortcuts()
	SetFocusArea(a uiview.FocusArea)
	SetLastToolWindow(w uiview.ToolWindowID)
	SetPendingCopy(text string)
	SettingsLangStatus(wt core.ID, path string) lang.Status
	Shells() uiview.ShellLookup
	ShowToolWindow(id uiview.ToolWindowID)
	ShownDialog() SettingsDialog
	ShownPageKey() string
	ShownProposal() (core.ApprovalCard, bool)
	SignInControlsOf(key string) *uiview.SignInControls
	SignInExtras(gtx layout.Context, c *uiview.SignInControls, v uiview.SignInView)
	SignInLinks(gtx layout.Context, c *uiview.SignInControls, prefix string, key string, v uiview.SignInView, sentence bool) layout.Dimensions
	SignInMain(gtx layout.Context, b *widget.Clickable, c *uiview.SignInControls, id string, v uiview.SignInView, look uiview.SignInLook) layout.Dimensions
	SignInPress(c *uiview.SignInControls, v uiview.SignInView, now time.Time)
	SignInState(gtx layout.Context, id string, v uiview.SignInView) layout.Dimensions
	SignInProblem(id core.ID) string
	SignInUnread(id core.ID) string
	ReadsSignIns() bool
	OwnSignIns(id core.ID) []core.ProviderConnection
	SignInViewOf(url string, name string, now time.Time) uiview.SignInView
	Sink() *uiview.Sink
	RunCommand(cmd core.Command)
	SlotBars(now time.Time, pane core.Pane, ag core.Agent, hasAgent bool) (urg [uiview.SlotKinds]int8, n int)
	SmallBusyButton(gtx layout.Context, c *widget.Clickable, id string, label string) layout.Dimensions
	SmallButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool) layout.Dimensions
	SmallDangerButton(gtx layout.Context, c *widget.Clickable, id string, label string) layout.Dimensions
	SpaceAgent(sp core.Space) (word string, name string)
	SpaceCfgReads() func(read func())
	SpaceConfig() SpaceConfigSource
	SpaceConfigOf(sp core.Space, now time.Time) spaceconfig.Config
	SpaceSettings() uiview.SpaceSettingsSource
	SpaceTeamWaitLine(gtx layout.Context, d SettingsDialog, sp core.Space) layout.Dimensions
	SpaceWaiting(sp core.Space) []uiview.WaitingUse
	SpeedSection(gtx layout.Context, v *SandboxesView, sp core.Space) (head layout.Widget, rows []layout.Widget)
	SpeedSummary() string
	Spinner(c kit.Colour) layout.Widget
	StackDialog(open func())
	StartLogin()
	Startup() *telemetry.Recorder
	State() *core.State
	PlaceItems(id string, sp core.Space, ticked core.ID, pick func(core.ID)) []menus.MenuItem
	StemTable(gtx layout.Context, f font.Font, size unit.Sp) *theme.StemTable
	StripButton(strip string, id string) *kit.ActionClick
	SyncProposal(gtx layout.Context)
	TerminalFontSize() unit.Sp
	TerminalModeNow() theme.Mode
	TextField(ed event.Tag, area uiview.FocusArea)
	TextWidth(gtx layout.Context, f font.Font, size unit.Sp, text string) int
	ToolWindow(gtx layout.Context, title string, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions
	ToolWindowSub(gtx layout.Context, title string, sub layout.Widget, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions
	WaitingProposal() (core.ApprovalCard, bool)
	WalkConciergeAsks(gtx layout.Context) (asked int, folded bool)
	FailMark(gtx layout.Context, size int) layout.Dimensions
	WhileSettingsButton() *widget.Clickable
	WithStateOver(st *core.State, fn func())
}
