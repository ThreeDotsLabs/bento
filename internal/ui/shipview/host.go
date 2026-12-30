package shipview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ShipView struct {
	*kit.Kit
	Host
	LinesKeys                               event.Tag
	linesBox                                *ChangedLines
	linesKeysIn                             LinesIn
	ShipUnreadOut                           map[core.ID]int
	tabCtx                                  ShipCtx
	ShipFootH                               int
	Ships                                   map[core.ID]*ShipState
	ShipSteps                               [uiview.HomeKinds]*ShipChanges
	ShipAsks                                map[core.ID]*ShipAsk
	PostStates                              map[string]*PostState
	PostClicks                              map[string]*widget.Clickable
	MergeRows                               map[core.ID]*MergeRowState
	TeamDiffs                               map[core.ID]*TeamDiff
	Commit                                  CommitView
	Prs                                     PullsView
	Br                                      PullsView
	Log                                     LogView
	PrCommit                                WindowCommit
	Cm                                      CommitTabFiles
	PrTab                                   PrTabView
	PendingPREdit                           core.PRKey
	PendingIssueEdit, PendingIssueDuplicate string
	GitHub                                  GitHubPageView
	GitHubPages                             uiview.GitHubPageSource
	PromptStates                            map[uiview.PromptKey]*uiview.PromptState
	PromptWs                                map[core.AskRef]*uiview.PromptWidgets
	ProposalWas                             ProposalWhere
	Push                                    PushSource
	PushShown                               core.ID
	PushAsking                              bool
	GhSelection, GhSelectionPrev            PreviewSelection
	PushedPage                              PushedPage
	hostFaces                               map[string]forge.HostState
}

type Host interface {
	AskSentence(ag core.Agent) string
	DirtyRead(wt core.ID) (core.Dirty, bool)
	LookAgain(at string, wt core.ID, greyed bool)
	FieldShows(card core.ID) bool
	LiveCard(card core.ApprovalCard) core.ApprovalCard
	PortForwardView(pane core.ID) forward.View
	PortForwardCheck(pane core.ID, port, macPort int) forward.FieldCheck
	CountAction(a keymap.Action, how analytics.How)
	ShareClick(a keymap.Action)
	CountUse(f func(*reportpb.Usage))
	FocusArea() uiview.FocusArea
	MenusOf() *menus.Menus
	OpenBudgetSheet(owner core.BudgetOwner)
	OpenSettingsOn(p uiview.SettingsPage, section string)
	Restart(panes []core.ID, how core.PendingRestart)
	RunHost() uiview.RunHost
	OpenRunWorkflow(wt core.Worktree, workflow, ref string)
	OpenNewIssue(wt core.Worktree)
	OpenPicker(spec uiview.PickerSpec)
	AccountsSrc() uiview.AccountsSource
	ActiveNoGit() (core.Space, bool)
	AddAskShrink(dy int)
	AddDangerID(id string)
	AgentExited(ag core.Agent) bool
	AgentLabel(ag core.Agent) string
	AgoLive(t time.Time) string
	AlwaysReview(p string)
	ApprovedOnAsk(card core.ID)
	AskApprovedOn(card core.ID) bool
	RestartOthersLabel(card core.ApprovalCard) string
	OpenRestartOthers(card core.ApprovalCard)
	AskConcierge(text string)
	AskDeafFor(pane core.ID, now time.Time) bool
	AskPressDeafFor(pane core.ID, now time.Time) bool
	AskHead() *uiview.AskHeadParts
	AskRequestTitle(card core.ApprovalCard, name string) string
	AskedAgo(at time.Time) string
	BarChord() string
	BatchRow(gtx layout.Context, wt core.Worktree, c *widget.Clickable, id string) layout.Dimensions
	BodyTop() int
	BranchDiffActive(wt core.Worktree) bool
	BranchReviewed(wt core.Worktree) (reviewed int, total int, ok bool)
	Branches() uiview.BranchSource
	BranchList(wt core.Worktree) core.BranchList
	LooseFiles(wt core.ID) map[string]gitdiff.Kind
	DeletableFiles(wt core.ID, files []gitdiff.File) []string
	BranchMarkKey(wt core.ID, list core.BranchList, p string) string
	PickedBranchList(wt core.ID) core.BranchList
	PickBranchList(wt core.ID, list core.BranchList)
	Busy(key string) bool
	BusyButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool, busy bool) layout.Dimensions
	BusyLink(gtx layout.Context, c *widget.Clickable, id string, label string, busy bool) layout.Dimensions
	Byline(gtx layout.Context, login string, want unit.Dp, name layout.Widget) layout.Dimensions
	CallGoneWords(r core.GitHubRead) string
	CallerOf(card core.ApprovalCard) core.ID
	CallerSaidWords(card core.ApprovalCard) string
	CancelButton(gtx layout.Context, card core.ApprovalCard, c *widget.Clickable, id string, p core.RowProgress) layout.Dimensions
	CancelOf(card core.ApprovalCard, now time.Time) (core.ApprovalItem, core.RowProgress, bool)
	CardDeaf(card core.ApprovalCard, now time.Time) bool
	CardDrawn(id core.ID)
	CardFootButtons(card core.ApprovalCard, w *CardWidgets, batch int, newer core.ApprovalCard, now time.Time) []uiview.FootButton
	CardHasNotes(card core.ApprovalCard) bool
	CardMoments(card core.ApprovalCard, m *uiview.MomentsOf, id string, left unit.Dp) []layout.FlexChild
	CardNoteBox(gtx layout.Context, card core.ApprovalCard) layout.Dimensions
	CardNotes(wt core.ID, ref string) []core.Thread
	CardWidgets(id core.ID) *CardWidgets
	Cards() map[core.ID]*CardWidgets
	Changes() uiview.ChangesSource
	Checkbox(id string, b *widget.Bool, label string) layout.Widget
	CheckboxGreyed(id string, on bool, label string) layout.Widget
	ChecksIcon(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions
	ChooseTarget(wt core.Worktree) func(id core.ID, newAgent bool)
	CloseComposer()
	CloseDialog()
	ClosePopup()
	CloseUnsaved()
	CodeBox(gtx layout.Context, w layout.Widget) layout.Dimensions
	ComboBox(id string, c *kit.Combo, hint string) layout.Widget
	ComboBar(id string, c *kit.Combo, hint string) layout.Widget
	ComboList(gtx layout.Context, id string, c *kit.Combo, field image.Point)
	CommandBusy(c core.Command) bool
	CommandSince(c core.Command) time.Time
	CommentBox(gtx layout.Context, b uiview.CommentBox) layout.Dimensions
	CommentCount(gtx layout.Context, id string, n int, c kit.Colour) layout.Dimensions
	CommitMenuItems(gtx layout.Context, wt core.Worktree, src uiview.FileSource, commits []gitdiff.Commit, i int) []menus.MenuItem
	ComposerChord(gtx layout.Context, wt core.Worktree, send bool) bool
	ContinueHead(card core.ApprovalCard, it core.ApprovalItem) (title string, detail string)
	ContinueIsTheCards(pane core.Pane) bool
	ContinueOpenOf(it core.ApprovalItem) (core.ID, core.ID, bool)
	ContinueWaitsSaid(card core.ApprovalCard, now time.Time, withClock bool) (string, bool)
	Crash() uiview.CrashInfo
	DeleteItem(id string, hint keymap.Action, wt core.ID, paths []string, open func()) menus.MenuItem
	DeleteTreeFiles(wt core.Worktree, files []uiview.PrFileRow)
	Dim(s string) material.LabelStyle
	DisabledButton(gtx layout.Context, id string, label string, why string) layout.Dimensions
	DisabledChordButton(gtx layout.Context, id string, label string, hint string, why string) layout.Dimensions
	DockSpace() (core.Space, bool)
	DockWorktree() (core.Worktree, bool)
	DotSized(gtx layout.Context, s core.Status, none bool, size unit.Dp) layout.Dimensions
	DotWidget(s core.Status, none bool) layout.Widget
	DropButton(gtx layout.Context, c *widget.Clickable, id string, icon *widget.Icon, label string, open bool) layout.Dimensions
	DroppedLines(card core.ApprovalCard, m *uiview.MomentsOf, id string, left unit.Dp) []layout.Widget
	Editor(ed *widget.Editor, hint string) material.EditorStyle
	PathFieldLabelled(id, label string, ed *widget.Editor, hint string, o uiview.PathOpts) layout.Widget
	EmptyHint(gtx layout.Context, s string) layout.Dimensions
	FileComments(gtx layout.Context, wt core.ID, ctx core.ThreadContext, p string) layout.Dimensions
	FileIcon(label string, p string, size unit.Dp) layout.Widget
	FillCreatePR(f *PrForm, wt core.Worktree, info forge.CreatePRInfo)
	FindBarInput(gtx layout.Context, f *findview.FindBar) (step int, changed bool, closed bool)
	FinderItem(wt core.Worktree, dir string) menus.MenuItem
	FirstMessage(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, editorID string, hint string) layout.Dimensions
	FirstMessageAdded(it core.ApprovalItem, m core.FirstMessageParts, st *uiview.FirstMessageState, id string, ticks layout.Widget) []layout.FlexChild
	FitText(gtx layout.Context, room int, texts ...string) string
	FlipOpen(card core.ApprovalCard, it core.ApprovalItem)
	FlushSettings()
	FocusToolWindow(gtx layout.Context, id uiview.ToolWindowID)
	FrameN() uint64
	FramedBox(gtx layout.Context, w layout.Widget) layout.Dimensions
	FreshnessOf(wt core.ID) (core.Freshness, bool)
	GitItems(wt core.Worktree, prefix string, files []gitdiff.File) []menus.MenuItem
	GoToAgent(id core.ID)
	GoToAppPage(p uiview.SettingsPage)
	GoToPane(pane core.ID)
	Guarded(h *uiview.CardHome, now time.Time) bool
	HasScopeCombo(wt core.Worktree, src uiview.FileSource) bool
	HeaderEye(gtx layout.Context, c *widget.Clickable, id string, state uiview.MarkState, hovered bool) layout.Dimensions
	HiddenHint(gtx layout.Context, id string, n int) layout.Dimensions
	HideIcon(k uiview.HideKind) *widget.Icon
	Hint(a keymap.Action) string
	History() uiview.HistorySource
	Commits() uiview.CommitSource
	Logs() uiview.LogSource
	Home() string
	HostMark(gtx layout.Context, site string, size unit.Dp, c kit.Colour) layout.Dimensions
	IconCount(gtx layout.Context, id string, ic *widget.Icon, n int, c kit.Colour, sentence string) layout.Dimensions
	Icons() kit.IconSet
	InProposal() bool
	JumpIn(anchor core.ID)
	JustSent(gtx layout.Context, id string) layout.Dimensions
	KeptWords(card core.ApprovalCard) string
	KeyRing(gtx layout.Context, key event.Tag, dims layout.Dimensions)
	Keycap(gtx layout.Context, s string) layout.Dimensions
	KnownPR(wt core.ID, number int) (forge.PR, bool)
	LandsWords(ag core.Agent) string
	LastPress() image.Point
	LayoutBatchBar(gtx layout.Context, wt core.Worktree) layout.Dimensions
	LayoutCommentAs(gtx layout.Context, c core.Comment, divided bool, pendingID string, sentID string, avatar unit.Dp) layout.Dimensions
	LayoutComposer(gtx layout.Context, wt core.Worktree) layout.Dimensions
	LayoutFindBar(gtx layout.Context, f *findview.FindBar, id string, placeholder string) layout.Dimensions
	LayoutScopeChip(gtx layout.Context, c *uiview.ScopeCombo, id string, wt core.Worktree, src uiview.FileSource, d forge.Detail) layout.Dimensions
	LayoutStartSheet(gtx layout.Context) bool
	LayoutTreeFilter(gtx layout.Context, f *uiview.TreeFilter, id string, area uiview.FocusArea, count string, none bool) layout.Dimensions
	LinkedText(gtx layout.Context, id string, s string, page string, click *widget.Clickable, linkID string, size unit.Sp, ink kit.Colour) layout.Dimensions
	LiveState() *core.State
	LoadingHint(gtx layout.Context, s string, load kit.Load) layout.Dimensions
	MarkDirectoryItem(dir string, change func() uiview.MarkChange) menus.MenuItem
	MarkItems(p string, sc review.Score, change func() uiview.MarkChange) []menus.MenuItem
	MarkMany(wt core.Worktree, targets []uiview.MarkTarget, on bool)
	MarkNotGenerated(p string, change uiview.MarkChange)
	MarkSelectionItem(paths []string, change func() uiview.MarkChange) menus.MenuItem
	Markdown(gtx layout.Context, id string, src string, open func(link string)) layout.Dimensions
	McpFieldsOf(it core.ApprovalItem) []uiview.McpField
	McpForm(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, large bool) []layout.FlexChild
	McpToolOf(it core.ApprovalItem) (mcp.Tool, bool)
	McpWhyAsks(card core.ApprovalCard, it core.ApprovalItem) string
	MergedPR(wt core.ID) (core.MergedPR, bool)
	Modal() string
	MomentClicks(gtx layout.Context, card core.ApprovalCard, m *uiview.MomentsOf)
	MorphHost() uiview.MorphHost
	MoveFilesItem(id string, wt core.Worktree, paths []string) menus.MenuItem
	MoveIntoFilesItem(id string, wt core.Worktree, paths []string) menus.MenuItem
	NoGitWindow(gtx layout.Context, id string, sp core.Space) layout.Dimensions
	NotCommitted(wt core.ID, p string) bool
	NoteDrawn(card core.ID, item core.ID, key string, text string)
	NoteHere(card core.ApprovalCard, ref string) bool
	NoteOnCard(gtx layout.Context, card core.ApprovalCard)
	NoteOnHoveredStep(wt core.Worktree, card core.ApprovalCard, view string)
	NoteOnSelection(gtx layout.Context, place uiview.NotePlace, sel string)
	NoteOnStep(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem)
	NotePromptRow(id string, label string, line string, off bool)
	NotesToBatch(card core.ApprovalCard) bool
	NoticeStep(gtx layout.Context, n core.Notice, s core.ProgressStep, b *NoticeButtons) layout.Dimensions
	Now() time.Time
	OpenAgentInfo(pane core.ID)
	OpenCommitWindow(wt core.Worktree)
	OpenConfirm(spec uiview.ConfirmSpec)
	OpenContinued(it core.ApprovalItem)
	OpenCreatePR(wt core.Worktree)
	OpenHistory()
	OpenHistoryOn(stacks []core.ID)
	OpenLink(w core.Worktree, link string)
	OpenLoginDialog()
	OpenNewWorktree(space core.ID)
	OpenMergedPR(wt core.Worktree, pr core.MergedPR)
	OpenPermissions(c core.OpenPermissions)
	OpenReviewSettings()
	OpenSendBack(card core.ApprovalCard)
	ReviewShip(card core.ApprovalCard, inCard bool)
	OpenSettingsAt(p uiview.SettingsPage)
	OpenGitLabSignIn(host string)
	BackOnceSignedIn(wt core.ID)
	OpenAccountEdit(id core.ID)
	OpenSettingsHistory(filter string, change core.ID)
	OpenSource(wt core.ID, path string, line int, col int)
	OpenSpaceSettingsOn(sp core.Space, tab uiview.SpaceTab)
	RunKeyAction(a keymap.Action)
	OpenSubmitReview(r *SubmitReview)
	OpenSubmitReviewOf() *SubmitReview
	OpenToolInSettings(card core.ApprovalCard)
	OpenAskedWorktree(card core.ApprovalCard, it core.ApprovalItem)
	OpenUsagePopup()
	OutlineTag(gtx layout.Context, id string, text string, c color.NRGBA) layout.Dimensions
	OutputBox(gtx layout.Context, label string, o uiview.Output, st *uiview.OutputState) layout.Dimensions
	PickTarget(wt core.ID, t uiview.ReviewTarget)
	Pill(gtx layout.Context, bg color.NRGBA, fg color.NRGBA, s string) layout.Dimensions
	PingPulse(gtx layout.Context, p core.Ping) float32
	PrSendOf(wt core.ID) *uiview.PrSend
	PrSends() map[core.ID]*uiview.PrSend
	PressCount(gtx layout.Context, key string) int
	PressedNow(gtx layout.Context, c *widget.Clickable) (key.Modifiers, bool)
	ProposalBar(gtx layout.Context, id string, showID string, newer core.ApprovalCard, show *widget.Clickable, side unit.Dp) layout.Dimensions
	Pulls() uiview.PullSource
	RadioDot(gtx layout.Context, on bool) layout.Dimensions
	RefreshButton(gtx layout.Context, c *widget.Clickable, id string, spinning bool) layout.Dimensions
	Refusal(gtx layout.Context, id string, r *uiview.ActionRun) layout.Dimensions
	RejectedWords(card core.ApprovalCard) string
	ReloadSettingsControls()
	RemoveWorktree(sp core.Space, wt core.Worktree)
	AskRemoveRemEnvServer(id core.ID)
	ReplyMark(gtx layout.Context, size unit.Dp) layout.Dimensions
	ReplyTerminal(gtx layout.Context, ag core.Agent, focus bool) layout.Dimensions
	RestoreDraft(n int)
	RestoreNote(wt core.Worktree, view string, card core.ApprovalCard) bool
	ReviewCommitAt(wt core.Worktree, src uiview.FileSource, oid string) ([]gitdiff.Commit, int)
	ReviseIsNote(card core.ApprovalCard) bool
	RevisingTitle(card core.ApprovalCard) string
	RootFocusTag() event.Tag
	RowByKind(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions
	RowNoteBox(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) layout.Dimensions
	RowSections(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, wide bool) layout.Widget
	RowSentenceOf(card core.ApprovalCard) (name string, detail string, when string)
	RuleIcon(r review.Rule) *widget.Icon
	RuleMenu(gtx layout.Context, rule review.Rule, rest ...menus.MenuItem) []menus.MenuItem
	SaveAllEditors()
	DiffEditUnsaved(wt core.ID) string
	SaveDiffEdit()
	ScopedChanges(wt core.Worktree, src uiview.FileSource, all gitdiff.Changes, allOK bool) (gitdiff.Changes, bool)
	SectionFields(card core.ApprovalCard, it core.ApprovalItem) []string
	See(gtx layout.Context, h *uiview.CardHome, k uiview.HomeKind, card core.ApprovalCard, auto bool) (shown core.ApprovalCard, newer core.ApprovalCard)
	SeedSettings()
	SegFace(gtx layout.Context, look uiview.SegLook, on bool, held bool, over bool) layout.Dimensions
	SegHeight(gtx layout.Context, look uiview.SegLook) int
	SegTrackOf(gtx layout.Context, look uiview.SegLook, id string, row layout.Widget) layout.Dimensions
	Segment(gtx layout.Context, look uiview.SegLook, height int, id string, btns []*widget.Clickable, labels []string, ids []string, i int, on int) layout.Dimensions
	SegmentedSmall(gtx layout.Context, id string, btns []*widget.Clickable, labels []string, ids []string, on int) layout.Dimensions
	SegmentedTips(gtx layout.Context, size kit.ButtonSize, id string, btns []*widget.Clickable, labels []string, ids []string, tips []string, on int) layout.Dimensions
	SendBackBox(gtx layout.Context, c *ShipCtx) layout.Dimensions
	SendBackButton(gtx layout.Context, c *ShipCtx) layout.Dimensions
	SendBackShows(card core.ApprovalCard) bool
	SendLabel(t uiview.ReviewTarget) string
	SendMode() core.SendMode
	SendNowItems(gtx layout.Context, wt core.Worktree, current uiview.ReviewTarget, pick func(id core.ID, newAgent bool)) []menus.MenuItem
	SetFocusArea(a uiview.FocusArea)
	SetFocusedTab(id core.ID)
	SetKeyAnswered(k key.Name)
	SetLastToolWindow(w uiview.ToolWindowID)
	SetPendingCopy(text string)
	SetRefocus()
	SettingsChip(gtx layout.Context, c *widget.Clickable, id string, name string, on bool) layout.Dimensions
	SettingsOpen() bool
	ShellHereItem(wt core.Worktree, dir string) menus.MenuItem
	Shells() uiview.ShellLookup
	ShipAskAnsweredOnKeys(k uiview.PromptKey, now time.Time)
	ShipAskDeaf(k uiview.PromptKey, now time.Time) bool
	ShipAskPressDeaf(k uiview.PromptKey, now time.Time) bool
	ShipAskRing(k uiview.PromptKey) bool
	ShipAskRingKeys(k uiview.PromptKey) []key.Event
	ShipBatchWidgets() *uiview.BatchWidgets
	ShipCardDiff(gtx layout.Context, id string, path string, fd gitdiff.FileDiff, text string, split bool) layout.Dimensions
	ShipCardEnd(card core.ApprovalCard, now time.Time, w *CardWidgets) (string, []CardEndButton)
	ShipChangesPane(gtx layout.Context, k uiview.HomeKind, wt core.Worktree, src uiview.DiffSrc) layout.Dimensions
	ShipChangesPaneScrollTo(k uiview.HomeKind, thread core.ID)
	ShipClearSettingsUndo()
	ShipComposerOpen() bool
	ShipDialogCancel() *widget.Clickable
	ShipDialogFocusTargets() []event.Tag
	ShipDialogID() string
	ShipDialogKind() uiview.DialogKind
	ShipDialogOK() *widget.Clickable
	ShipDialogTag() event.Tag
	ShipDialogTarget() core.ID
	ShipDialogTitle() string
	ShipDiffTabUnseen(wt core.ID, path string) bool
	ShipDisabledFace() layout.Widget
	ShipFieldNote(gtx layout.Context, c *ShipCtx, ref string, field string) layout.Dimensions
	ShipFieldNoteOpen(c *ShipCtx, ref string, field string) bool
	ShipFootButtons(c *ShipCtx, why string) []uiview.FootButton
	ShipGithubDrafts() *uiview.GithubDrafts
	ShipKindBody(c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Widget
	ShipMdExpectCurrent(n int)
	ShipMdFold(id string) *uiview.MdFold
	MdSelection(id string) string
	MdFollowedLink() bool
	WithPostFiles(id string, f codeview.PostFiles) func()
	PostFile(gtx layout.Context, f codeview.PostFileView) (layout.Dimensions, bool)
	PostFileTook(gtx layout.Context, id string) bool
	GithubPaste(gtx layout.Context, ed *widget.Editor, wp *uiview.WritePreview)
	ShipMdHighlight(f *findview.Finder)
	ShipNewChangesPane(k uiview.HomeKind)
	ShipNotesBar(gtx layout.Context, c *ShipCtx) layout.Dimensions
	ShipOpenPushDialog(wt core.ID)
	PushFixConflicts(wt core.Worktree, upstream string)
	PushFixConflictsCant(wt core.ID) string
	ShipOverviewDrawing() core.ID
	ShipOverviewFilesAction(a keymap.Action) bool
	ShipOverviewPRHead() (string, func(), bool)
	ShipPRDialog() *PrDialog
	ShipPRWindowed() bool
	ShipPaneTerminal(gtx layout.Context, pane core.Pane) layout.Dimensions
	ShipProposalWin() *uiview.ProposalWin
	ShipPushDialog() *PushDialog
	ShipSaveForTeam() bool
	ShipSetSaveForTeam(team bool)
	ShipSetSpaceJump(j uiview.SpaceJump)
	ShipSettingsClose() *widget.Clickable
	ShipSettingsDraft() bool
	ShipSettingsFindEditor() *widget.Editor
	ShipSettingsPage() uiview.SettingsPage
	ShipSideWidth(tw uiview.ToolWindowID) unit.Dp
	ShipSpacePageToTop(tab uiview.SpaceTab)
	ShipSpaceTab() uiview.SpaceTab
	ShipTermLineTyped(caller core.ID) bool
	ShipTermRefocus(caller core.ID)
	ShipTermSlot(caller core.ID) *uiview.PaneSlot
	ShipTermTag(caller core.ID) event.Tag
	ShowConcierge()
	ShowPaneOf(sp core.Space, key string)
	ShowSettingRow(ch core.SettingChange)
	ShowSpacePage(sp core.Space, tab uiview.SpaceTab)
	ShowToolWindow(id uiview.ToolWindowID)
	Sink() *uiview.Sink
	SmallButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool) layout.Dimensions
	SpaceAgent(sp core.Space) (word string, name string)
	SpaceConfigOf(sp core.Space, now time.Time) spaceconfig.Config
	SpaceEdits() map[string]string
	SpaceLanguages(wt core.ID) []string
	SpaceOfWorktree(id core.ID) core.Space
	SpaceSettings() uiview.SpaceSettingsSource
	Spinner(c kit.Colour) layout.Widget
	SplitButton(gtx layout.Context, main *widget.Clickable, arrow *widget.Clickable, m *menus.Menu, id string, lead layout.Widget, label string, items []menus.MenuItem) layout.Dimensions
	SplitChordButton(gtx layout.Context, main *widget.Clickable, arrow *widget.Clickable, m *menus.Menu, id string, lead layout.Widget, label string, hint string, items []menus.MenuItem) layout.Dimensions
	SplitWith(gtx layout.Context, s uiview.Split) layout.Dimensions
	StackParent(wt core.ID, base string) (parent forge.PR, top forge.PR, why string, ok bool)
	StackRow(gtx layout.Context, f *PrForm, wt core.ID) layout.Dimensions
	StartCard(gtx layout.Context, card core.ApprovalCard, docked bool, h *uiview.CardHome, newer core.ApprovalCard) layout.Dimensions
	StartCompare(src uiview.FileSource)
	StartFacts(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Widget
	StartFacts2(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, s *StartSheetState, id string, side unit.Dp) layout.Dimensions
	StartForm(card core.ApprovalCard, row core.ApprovalItem, use core.ApprovalItem, hasUse bool, wr *uiview.ApprovalRow, s *StartSheetState, id string, docked bool, inline bool) []layout.Widget
	StartState(id core.ID) *StartSheetState
	StartWorkFrom(link string)
	StashPRDialog(commit bool)
	State() *core.State
	StepNotes(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Dimensions
	StepToolsKey(wt core.Worktree, steps []*FileTools, cur string) uint64
	StopOf(card core.ApprovalCard, num func(core.ApprovalItem) int) (uiview.StopView, bool)
	StrokeRoundRect(gtx layout.Context, size image.Point, c color.NRGBA, radius int)
	Struck(text string, c kit.Colour) layout.Widget
	TabsBottom() int
	TargetFor(wt core.Worktree, path string) uiview.ReviewTarget
	TargetLabel(t uiview.ReviewTarget, n int) string
	TargetLead(t uiview.ReviewTarget) layout.Widget
	TextField(ed event.Tag, area uiview.FocusArea)
	SetLeaveField(on bool)
	ThreadCounts(wt core.ID, ctx core.ThreadContext, p string) (batch int, other int)
	ToolCardOpens(card core.ApprovalCard) bool
	ToolWindow(gtx layout.Context, title string, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions
	TreeContent(wt core.Worktree, src uiview.FileSource, p string) string
	TreeFilterEmpty(gtx layout.Context, f *uiview.TreeFilter, id string) layout.Dimensions
	TreeFilterFoot(gtx layout.Context, f *uiview.TreeFilter, id string) layout.Dimensions
	TreeFilterFor(key string) *uiview.TreeFilter
	TreeFilterInput(gtx layout.Context, f *uiview.TreeFilter, nav uiview.TreeFilterNav)
	TreeMark(wt core.Worktree, src uiview.FileSource, p string, hash string, content string) core.MarkState
	TreeTag(gtx layout.Context, id string, text string, accent bool) layout.Dimensions
	TypingInSettings(gtx layout.Context) bool
	Uncommitted(wt core.ID) int
	UnderSettingHead(card core.ApprovalCard, it core.ApprovalItem, large bool) bool
	UndoLink(gtx layout.Context, card core.ApprovalCard, m *uiview.MomentsOf, id string) layout.Dimensions
	UndoWake(card core.ApprovalCard, now time.Time)
	UnseenDot(id string) layout.Widget
	UseBorrows(it core.ApprovalItem) []uiview.MergeLine
	FailMark(gtx layout.Context, size int) layout.Dimensions
	WhereWorkCanGo(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, r *uiview.ApprovalRow, fold *uiview.FactsFold, id string, sheet bool) layout.Dimensions
	WideButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool, why string) layout.Dimensions
	WithMacValues(sp core.Space, s *spacesettings.Space) *spacesettings.Space
	WithProposal(fn func())
	WithdrawnWords(card core.ApprovalCard) string
	WorktreeAgent(wt core.ID) (core.Agent, bool)
	WorktreeByID(id core.ID) (core.Worktree, bool)
	WriteOrPreview(gtx layout.Context, id string, wp *uiview.WritePreview, text string, field layout.Widget, open func(link string)) layout.Dimensions
	WriteOrPreviewAt(gtx layout.Context, id string, place uiview.NotePlace, wp *uiview.WritePreview, text string, field layout.Widget, open func(link string)) layout.Dimensions
	WroteWords(card core.ApprovalCard, what string) string
}

func (u *ShipView) readLoad(wt core.ID, who, what, op string) kit.Load {
	words, place := u.LiveState().ReadWait(wt, who, what)
	return kit.Load{What: words, Op: op, Place: string(place)}
}
