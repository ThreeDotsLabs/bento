package codeview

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
	"github.com/ThreeDotsLabs/bento/internal/display"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CodeView struct {
	*kit.Kit
	Host
	Code          EditorPane
	Closes        []*PendingClose
	GaveUp        *PendingClose
	StripBtns     map[string]*kit.ActionClick
	DirOpen       OpenDirs
	ChangedFolds  map[string]bool
	FilesSelFile  string
	FileSels      map[string]*uiview.TreeSelection
	FileTrees     map[core.ID]*uiview.FileTree
	FlatFiles     map[core.ID]*FlatFiles
	LangSrc       LangSource
	langCopied    time.Time
	VimIntroShown bool
	MdHinted      bool
	Texts         TextSource
	Images        ImageSource
	RemoteImages  RemoteImageSource
	Display       display.Info
}

type Host interface {
	DocPathFound(text string) bool
	OpenDocPath(text string)
	DocPathPreview(text string) string
	ActionGroup(gtx layout.Context, id, name, site string, buttons ...layout.FlexChild) layout.Dimensions
	AgeLit(gtx layout.Context, st *uiview.LiveRow, seeing bool, mode string) float32
	AgentName(id core.ID) string
	BatchButton(gtx layout.Context, wt core.Worktree) layout.Dimensions
	BranchDiffActive(wt core.Worktree) bool
	BranchFilesDeletable() bool
	Branches() uiview.BranchSource
	BranchList(wt core.Worktree) core.BranchList
	BranchMarkKey(wt core.ID, list core.BranchList, p string) string
	BusyButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool, busy bool) layout.Dimensions
	Byline(gtx layout.Context, login string, want unit.Dp, name layout.Widget) layout.Dimensions
	CardCallee(card core.ApprovalCard) string
	CellWidth(gtx layout.Context, f font.Font, size unit.Sp) int
	Changes() uiview.ChangesSource
	Commits() uiview.CommitSource
	MarkCommitFileReviewed(wt core.Worktree)
	Chip(gtx layout.Context, c *widget.Clickable, id string, label string, on bool) layout.Dimensions
	ChipBox(gtx layout.Context, c *widget.Clickable, id string, on bool, content func(layout.Context, color.NRGBA) layout.Dimensions) layout.Dimensions
	ClearPopup()
	ClosePopup()
	CommitHash(path string) string
	CompareRow(gtx layout.Context, card core.ApprovalCard, r *uiview.ApprovalRow, id string, key string, newer string) layout.Dimensions
	DeleteCommitFiles(wt core.Worktree, files []gitdiff.File)
	DeleteTreeFiles(wt core.Worktree, files []uiview.PrFileRow)
	DeleteTreeRow(host string, wt core.ID, p string)
	Diagrams() uiview.DiagramSource
	DiffChanges(wt core.Worktree, pr int, branch bool, scope core.CommitScope) (gitdiff.Changes, uiview.ShipSource, bool)
	DiffFileContent(wt core.Worktree, f gitdiff.File, src uiview.ShipSource, scope core.CommitScope, base map[string]string) string
	DiffFontSize() unit.Sp
	DiffPaneHere() *DiffPane
	DiffRef() *DiffPane
	Dim(s string) material.LabelStyle
	DisabledButton(gtx layout.Context, id string, label string, why string) layout.Dimensions
	DotSized(gtx layout.Context, s core.Status, none bool, size unit.Dp) layout.Dimensions
	DotWidget(s core.Status, none bool) layout.Widget
	Editor(ed *widget.Editor, hint string) material.EditorStyle
	EditorSrc() uiview.EditorSource
	EmptyHint(gtx layout.Context, s string) layout.Dimensions
	Escape()
	FieldOf(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, key string, multi bool) (ed *widget.Editor, editable bool)
	FileIcon(label string, p string, size unit.Dp) layout.Widget
	FileKind(wt core.Worktree, src uiview.FileSource, path string) review.Kind
	FilesOpen() map[core.ID]bool
	FilteredFileRows(rows []uiview.TreeRow, sp *core.Space, idx int, wt *core.Worktree, f *uiview.TreeFilter) []uiview.TreeRow
	FindBarInput(gtx layout.Context, f *findview.FindBar) (step int, changed bool, closed bool)
	FindFill(gtx layout.Context, r image.Rectangle, current bool)
	FindOpts() findview.FindOptions
	FinderItem(wt core.Worktree, dir string) menus.MenuItem
	FindInFolder(remEnv string, wt core.ID, p string)
	FocusArea() uiview.FocusArea
	FocusToolWindowOf(gtx layout.Context, a uiview.FocusArea)
	ForgetNote(wt core.ID)
	GithubPreview(gtx layout.Context, place uiview.NotePlace, id string, text string, open func(link string)) layout.Dimensions
	NoteOnSelectionLink(gtx layout.Context, place uiview.NotePlace, id string) layout.Dimensions
	GithubRowField(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, f uiview.ParamField, ed *widget.Editor, editable bool) layout.Dimensions
	HasScopeCombo(wt core.Worktree, src uiview.FileSource) bool
	Hint(a keymap.Action) string
	History() uiview.HistorySource
	Icons() kit.IconSet
	KeepNote(wt core.Worktree, c *ComposerState)
	Keycap(gtx layout.Context, s string) layout.Dimensions
	LayoutAgentTerminal(gtx layout.Context, pane core.Pane) layout.Dimensions
	LeaveDiffCaret(gtx layout.Context)
	LayoutBatchBar(gtx layout.Context, wt core.Worktree) layout.Dimensions
	LayoutFindBar(gtx layout.Context, f *findview.FindBar, id string, placeholder string) layout.Dimensions
	LayoutGitHubThread(gtx layout.Context, wt core.Worktree, d forge.Detail, t forge.Thread, inDiff bool) layout.Dimensions
	LayoutRenameEditor(gtx layout.Context, id string) layout.Dimensions
	LayoutScopeChip(gtx layout.Context, c *uiview.ScopeCombo, id string, wt core.Worktree, src uiview.FileSource, d forge.Detail) layout.Dimensions
	LayoutSpacesFilterRow(gtx layout.Context, r uiview.TreeRow, h uiview.FileHost) layout.Dimensions
	LetChildrenGo(ids ...core.ID)
	LiveMode() string
	LoadingHint(gtx layout.Context, s string, load kit.Load) layout.Dimensions
	MarkSelectedReviewed()
	MarkSelectedTreeReviewed(wt core.Worktree)
	MatchInText(e key.Event, scopes ...keymap.Scope) (keymap.Action, bool)
	MdDiagram(gtx layout.Context, id string, src string) layout.Dimensions
	MdReading() core.EditorSettings
	MdRef() *MdViews
	MenusOf() *menus.Menus
	Modal() string
	MoveFilesItem(id string, wt core.Worktree, paths []string) menus.MenuItem
	MoveIntoFilesItem(id string, wt core.Worktree, paths []string) menus.MenuItem
	NavFrom() string
	NavPopupRef() NavPopupRef
	NeedsGitAt(wt core.ID, it menus.MenuItem) menus.MenuItem
	NewMenuItem(area uiview.FocusArea, wt core.ID, dir string) menus.MenuItem
	NewFolderMenuItem(area uiview.FocusArea, wt core.ID, dir string) menus.MenuItem
	RefreshFilesItem(wt core.ID) menus.MenuItem
	NoteFor(wt core.Worktree, c *ComposerState) (uiview.ReviewTarget, bool)
	NoteHere(card core.ApprovalCard, ref string) bool
	NoteTitle(wt core.Worktree, c *ComposerState, toCard bool) string
	Now() time.Time
	OpenBatchSheet(wt core.Worktree, target uiview.ReviewTarget)
	OpenConfirm(spec uiview.ConfirmSpec)
	OpenGotoLine()
	OpenNavPopup(n NavPopup, l uiview.PopupList)
	OpenPR(active core.Worktree, pr forge.PR)
	OpenSettingsOn(p uiview.SettingsPage, section string)
	OpenSpaceToolSearch(spaceID core.ID, query string)
	OpensWith(target string) string
	OverviewOpen() bool
	PaneMatch(e key.Event, scopes ...keymap.Scope) (keymap.Action, bool)
	PasteDir(wt core.ID, p string) string
	PasteFiles(wt core.ID, dir string)
	Spinner(c kit.Colour) layout.Widget
	TreePaths(host string, wt core.ID) []string
	FileDragRow(host string, wt core.ID, p string) (held, ring, under bool)
	SelectForMenu(host string, wt core.ID, p string)
	FileOpsItems(host string, wt core.Worktree, p, dir string) (edit, paths, show []menus.MenuItem)
	SelectedCount(host string, wt core.ID, p string) int
	DeleteSelectionItem(host string, wt core.ID, p string) menus.MenuItem
	OpenSelectionItem(host string, wt core.ID, p string) menus.MenuItem
	PopupDigitRow(n int) int
	PopupList() *uiview.PopupList
	PopupRowKey(i int) string
	PostCode(gtx layout.Context, id string, c core.PostContext) layout.Dimensions
	PostsHead(gtx layout.Context, id string, number int, c core.PostContext, wt core.ID, on core.ApprovalItem, resolves bool, rows []string) layout.Dimensions
	PrDiffActive(wt core.Worktree) bool
	PressCount(gtx layout.Context, key string) int
	FolderPressCount(gtx layout.Context, key string) int
	PressedNow(gtx layout.Context, c *widget.Clickable) (key.Modifiers, bool)
	Pulls() uiview.PullSource
	Readable() bool
	RenamingFile(key string, id core.ID) bool
	RepointNote(next ComposerState)
	RestoreNote(wt core.Worktree, view string, card core.ApprovalCard) bool
	ReviewRef() *ReviewState
	Rollback(wt core.Worktree, files []gitdiff.File)
	RootFocusTag() event.Tag
	RowInput(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow)
	RowNumber(id string, label string) layout.FlexChild
	RowOf(card core.ApprovalCard, it core.ApprovalItem, large bool) *uiview.ApprovalRow
	RowSuggestion(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, large bool, left unit.Dp) layout.Widget
	RowWidgets(id core.ID) (*widget.Clickable, *menus.Menu)
	RunAction(gtx layout.Context, a keymap.Action, how analytics.How)
	CountAction(a keymap.Action, how analytics.How)
	ShareClick(a keymap.Action)
	CountUse(f func(*reportpb.Usage))
	AnalyticsRecorder() *analytics.Recorder
	RunHost() uiview.RunHost
	SegmentedBar(gtx layout.Context, id string, btns []*widget.Clickable, labels []string, ids []string, on int) layout.Dimensions
	SegmentedOff(gtx layout.Context, size kit.ButtonSize, id string, btns []*widget.Clickable, labels []string, ids []string, offs []string, on int) layout.Dimensions
	SelectTab(id core.ID)
	SendBackNow(wt core.Worktree) bool
	SendCardNote(c *ComposerState, now bool)
	SendToNewAgentLabel(wt core.Worktree) string
	SetFilesOpen(wt core.ID, open bool)
	ShowUsages(word string, matches []grep.Match)
	ShowProblems(title string, list []lang.Diagnostic)
	SetFocusArea(a uiview.FocusArea)
	SetHandsAt(at time.Time)
	SeenKey(e key.Event)
	SetPendingCopy(text string)
	SetPopupList(l uiview.PopupList)
	SetRefocus()
	ShellHereItem(wt core.Worktree, dir string) menus.MenuItem
	Shells() uiview.ShellLookup
	ShipMarkStrip(gtx layout.Context, f uiview.ShipFile) layout.Dimensions
	Sink() *uiview.Sink
	SpacesSelFileRef() *string
	StartFileRename(host string, wt core.ID, p string)
	State() *core.State
	StemTable(gtx layout.Context, f font.Font, size unit.Sp) *theme.StemTable
	TabOf(ag *core.Agent) (core.Tab, bool)
	TextButton(gtx layout.Context, c *widget.Clickable, id string, glyph string) layout.Dimensions
	TextField(ed event.Tag, area uiview.FocusArea)
	ThreadTarget(wt core.Worktree, t core.Thread) uiview.ReviewTarget
	ToggleDiffWrap()
	TreeFileComments(gtx layout.Context, wt core.ID, p string) layout.Dimensions
	TreeFilters() map[string]*uiview.TreeFilter
	TreeHashes(wt core.Worktree, src uiview.FileSource) map[string]string
	TreeMark(wt core.Worktree, src uiview.FileSource, p string, hash string, content string) core.MarkState
	TreeSourceFor(wt core.Worktree) (uiview.FileSource, string, bool)
	WindowFocused() bool
	WorktreeByID(id core.ID) (core.Worktree, bool)
	ZoomDiff(step int)
}

func (u *CodeView) readLoad(wt core.ID, who, what, op string) kit.Load {
	words, place := u.State().ReadWait(wt, who, what)
	return kit.Load{What: words, Op: op, Place: string(place)}
}
