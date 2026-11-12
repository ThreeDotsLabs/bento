package ui

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/display"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/settingsreader"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type Sink struct {
	cmds   []core.Command
	before func()
	each   func(core.Command)
	hold   func(core.Command) bool
}

func (s *Sink) Push(cmd core.Command) {
	if s.hold != nil && s.hold(cmd) {
		return
	}
	if s.before != nil {
		s.before()
	}
	if s.each != nil {
		s.each(cmd)
	}
	s.cmds = append(s.cmds, cmd)
}

func (s *Sink) Drain() []core.Command {
	out := s.cmds
	s.cmds = nil
	return out
}

type UI struct {
	fsys          files.FS
	demo          demoLayer
	watchDemo     func()
	quiet         bool
	look          Presentation
	shipUnreadOut map[core.ID]int
	fontPinned    bool
	th            *theme.Theme
	stems         theme.Stems
	state         *core.State
	sink          *Sink
	shells        ShellLookup
	strokes       strokes
	findShown     findShown
	keyFilters    keyFilters
	closeUndo     closeUndoKey
	termWatch     termWatch

	docks         docks
	concierge     conciergeView
	conciergeSrc  ConciergeSource
	cards         map[core.ID]*cardWidgets
	cardsDrawn    map[core.ID]uint64
	statusAssumed []core.ID
	startSheets   map[core.ID]*startSheetState
	startAsk      *startAskState
	ships         map[core.ID]*shipState
	shipSteps     [homeKinds]*shipChanges
	replySeen     replyOpened
	shipAsks      map[core.ID]*shipAsk
	prSends       map[core.ID]*prSend
	shellNotes    map[core.ID]*shellNote
	shellBtns     map[core.ID]*shellButtons
	postStates    map[string]*postState
	postClicks    map[string]*widget.Clickable
	mergeRows     map[core.ID]*mergeRowState
	cardDiffs     map[string]*cardDiff
	spaceFiles    map[core.ID]*spaceFileRead
	teamDiffs     map[core.ID]*teamDiff
	drawnTexts    []drawnText
	drawnAt       uint64
	prStash       *prStash

	updates        updateView
	titleBar       titleBarView
	spaces         spacesView
	agents         agentsView
	overview       overviewView
	tabs           tabsView
	run            runView
	pane           paneView
	term           termPane
	commit         commitView
	prs            pullsView
	files          filesView
	newMemo        newMemo
	prTab          prTabView
	diff           diffPane
	code           editorPane
	editorSrc      EditorSource
	placeWidths    map[string]int
	placeAt        placeFace
	closes         []*pendingClose
	gaveUp         *pendingClose
	links          LinkSource
	linksPending   bool
	stripBtns      map[string]*widget.Clickable
	filesOpen      map[core.ID]bool
	dirOpen        openDirs
	keep           treeKeep
	spacesSelFile  string
	filesSelFile   string
	fileTrees      map[core.ID]*fileTree
	flatFiles      map[core.ID]*flatFiles
	find           findState
	searchSrc      SearchSource
	langSrc        LangSource
	vimIntroShown  bool
	lastScratchExt string
	scratchesOpen  bool
	review         reviewState
	statusBar      statusBarView
	sides          [2]side
	drag           stripDrag
	bodyTop        int
	tabsBottom     int
	restored       bool
	openDepth      int
	headers        [twCount]toolHeader

	titleInset  unit.Dp
	pxPerPoint  float32
	dragRegions []image.Rectangle

	rows              map[core.ID]*rowState
	tags              map[string]*int
	rootTag           int
	icons             iconSet
	sbIcons           sandboxIcons
	sbTabs            map[core.ID]*sandboxTab
	mcpSrc            MCPSource
	mcpv              mcpViews
	restarts          restartViews
	promptStates      map[promptKey]*promptState
	promptWs          map[core.AskRef]*promptWidgets
	promptRows        []promptDrawn
	promptRowsAt      uint64
	permissionsTarget core.OpenPermissions
	permSearch        permSearchCache
	cmdViews          map[string]*commandView
	cmdSrc            CommandSource
	infoFolds         map[infoSection]bool

	dialog      *dialogState
	stacked     []stackedDialog
	rename      renameState
	focusedTab  core.ID
	previousTab core.ID
	refocus     bool
	shownPane   core.ID

	navCursor int
	navLen    int
	navQuiet  int
	navSeen   bool
	navAsked  bool
	navInSent navInSent

	keymapSet                     bool
	keymapPreset                  string
	keymapKeys                    map[string]string
	keymapCache                   keymap.Keymap
	shifts                        shiftTap
	prefix                        prefixState
	menus                         []*menu
	menuFilters                   []event.Filter
	lastToolWindow                toolWindowID
	popup                         popupState
	continueDrafts                map[core.ID]string
	reader                        *localcmd.Reader
	command                       commandRead
	settingsReader                *settingsreader.Reader
	setting                       settingRead
	settings                      settingsState
	settingsWas                   settingsWhere
	spaceSettings                 SpaceSettingsSource
	proposalWas                   proposalWhere
	inProposal                    bool
	toTab                         bool
	liveState                     *core.State
	cardSecrets                   CardSecrets
	repoFiles                     RepoFilesSource
	repoReads                     map[string]*repoRead
	blockShuts                    map[string]*widget.Clickable
	mdHinted                      bool
	parts                         map[string]*part
	loud                          bool
	crash                         CrashInfo
	rec                           *crash.Recorder
	broken                        brokenScreen
	focusArea                     focusArea
	spacesSelWorktree             bool
	spacesSel                     spacesSelection
	agentsSel                     agentsSelection
	pendingAction                 keymap.Action
	pendingCopy                   string
	lastCopy                      string
	repos                         RepoTool
	spaceConfig                   SpaceConfigSource
	sandbox                       SandboxSource
	toolsSrc                      ToolsSource
	agentSrc                      AgentSource
	agentsLooked                  time.Time
	accountsSrc                   AccountsSource
	signInTabs                    SignInTabs
	changes                       ChangesSource
	pulls                         PullSource
	ghChecker                     GitHubChecker
	push                          PushSource
	pushShown                     core.ID
	pushAsking                    bool
	branches                      BranchSource
	fresh                         FreshnessSource
	dirty                         DirtySource
	compose                       composeView
	composeSrc                    ComposeSource
	hiddenOpen                    map[core.ID]bool
	freshHint                     freshHint
	dirtyHint                     dirtyHint
	reviewSrc                     ReviewSource
	fields, fieldsPrev            map[event.Tag]fieldPlace
	treeFilters                   map[string]*treeFilter
	filterKeys, filterKeysPrev    *treeFilter
	editors, editorsPrev          map[*widget.Editor]bool
	actions                       Actions
	texts                         TextSource
	images                        ImageSource
	remoteImages                  RemoteImageSource
	history                       HistorySource
	diagrams                      DiagramSource
	diagramOps                    diagramOps
	windowFocused, reduceMotion   bool
	noticesHeight                 int
	backAt                        time.Time
	backHeld                      bool
	late                          lateValues
	frameN                        uint64
	nest                          nestHold
	tipWarmUntil                  time.Time
	stickyTip                     *tooltip
	pressAt                       time.Time
	handsAt                       time.Time
	keyAt                         time.Time
	buttons                       pointer.Buttons
	pressMods                     key.Modifiers
	pressedIDs                    []string
	dangerIDs                     []string
	primaryIDs                    []string
	tinted                        []tintedButton
	pressTaken                    []*widget.Clickable
	lastPressKey                  string
	lastPressAt                   time.Time
	lastPressN                    int
	doubleClick                   time.Duration
	pinch                         func() float32
	display                       display.Info
	systemDark, followsAppearance atomic.Bool
	moreContrast, followsContrast atomic.Bool
	pickedAppearance              atomic.Pointer[string]
	md                            mdViews
	ghSelection, ghSelectionPrev  previewSelection
	now                           time.Time
	wake, wakeGiven               time.Time
	tips                          map[string]*tooltip
	githubCols                    githubColumns
	leaveField, inField           bool
	spaceCfgCache                 map[string]cachedSpaceConfig
	spaceCfgReads                 func(read func())
	ruleScopeAll                  bool
	notices                       map[core.ID]*noticeButtons
	pingBtns                      map[core.ID]*pingButtons
	pingsDrawn                    []core.ID
	pingMore                      widget.Clickable
	notifs                        notifView
	termTop, pingsTop             int
	cornerPane                    core.ID
	startup                       *telemetry.Recorder
	perf                          *perf.Sampler
	heatRankedBuf                 []perf.HeatRank
	profiling                     bool
	profileDone                   chan string
	profileDir                    string
	notificationLog               string
	notifyState                   func() NotifyState
	perfTab                       perfView
	pushedPage                    pushedPage
	sbxPage                       sandboxesView
	sbxStatus                     widget.Clickable
	winSize                       image.Point
	lastPress                     image.Point
	pointerAt                     f32.Point
	tipProbe                      tipProbe
}

type RepoTool interface {
	Inspect(path string) (worktree.Repo, error)
	DefaultBranch(dir string) string
	Branches(dir string) []string
	LocalBranches(dir string) []string
	Describe(branch, base string) string
}

func (u *UI) SetRepoTool(t RepoTool) { u.repos = t }

func (u *UI) SetStartupTrace(r *telemetry.Recorder) { u.startup = r }

func (u *UI) SetPerf(s *perf.Sampler) { u.perf = s }

func (u *UI) SetProfileDir(dir string) { u.profileDir = dir }

type NotifyState int

const (
	NotifyFallback NotifyState = iota
	NotifyAllowed
	NotifyDenied
	NotifyPending
)

func (u *UI) SetNotifyState(f func() NotifyState) { u.notifyState = f }

func (u *UI) SetNotificationLog(path string) { u.notificationLog = path }

type focusArea int

const (
	areaPane focusArea = iota
	areaSpaces
	areaAgents
	areaCommit
	areaPulls
	areaConcierge
	areaFind
	areaFiles
	areaCompose
	areaOverview
)

type rowState struct {
	lines                        agentLinesDraw
	click                        widget.Clickable
	extra                        widget.Clickable
	files                        widget.Clickable
	prSuggest                    widget.Clickable
	prOpen                       widget.Clickable
	pushTip                      tooltip
	menu                         menu
	middle, middleDown           bool
	middleSize                   image.Point
	tip                          tooltip
	ageTip                       tooltip
	shellsTip, subsTip, shareTip tooltip
	cpu                          widget.Clickable
	cpuTip                       tooltip
	resume                       widget.Clickable
	resumeTip                    tooltip
	fresh                        freshLinks
	dirty                        dirtyLinks
	agentMenu                    func() []menuItem
	agentMenuOf                  core.ID
	ids                          agentRowIDs
}

type agentRowIDs struct {
	of                                      core.ID
	age, running, subs, shells, outbox, cpu string
	share, limit, row, place                string
	ageText                                 string
	ageOf                                   time.Duration
}

func (x *agentRowIDs) ageWords(d time.Duration) string {
	unit := ageUnit(d)
	if at := d / unit * unit; x.ageText == "" || at != x.ageOf {
		x.ageText, x.ageOf = ageLabel(d), at
	}
	return x.ageText
}

func (st *rowState) agentIDsOf(id core.ID) *agentRowIDs {
	if x := &st.ids; x.of != id || x.age == "" {
		a := string(id)
		*x = agentRowIDs{of: id, age: "agent-age:" + a, running: "agent-running:" + a, subs: "agent-subagents:" + a,
			shells: "agent-shells:" + a, outbox: "agent-outbox:" + a, cpu: "cpu:agent:" + a, share: "usage:agent-share:" + a,
			limit: "usage:agent-limit:" + a,
			row:   "agent:" + a, place: "agent-place:" + a}
	}
	return &st.ids
}

func (st *rowState) partTip(now time.Time) bool {
	for _, t := range []*tooltip{&st.ageTip, &st.subsTip, &st.shellsTip, &st.shareTip, &st.resumeTip, &st.pushTip, &st.cpuTip} {
		if t.showing(now) {
			return true
		}
	}
	return false
}

func New(th *theme.Theme, state *core.State, sink *Sink, shells ShellLookup) *UI {
	if shells == nil {
		shells = func(core.ID) Terminal { return nil }
	}
	u := &UI{th: th, state: state, sink: sink, shells: shells, rows: map[core.ID]*rowState{}, tags: map[string]*int{}, icons: newIconSet(), sbIcons: newSandboxIcons()}
	sink.before = u.reportPlace
	sink.hold = func(cmd core.Command) bool {
		return u.holdForDraft(cmd) || u.holdForProposal(cmd) || u.holdForCard(cmd)
	}
	sink.each = func(cmd core.Command) {
		if leavesOverview(cmd) && (u.focusArea == areaOverview || u.dockHasKeys()) {
			u.leaveOverview(true)
		}
	}
	u.profileDone = make(chan string, 1)
	u.loud = testing.Testing()
	u.rec = crash.Default
	u.dialog = &dialogState{}
	u.term.tags = map[core.ID]*termTag{}
	u.term.u = u
	u.docks = newDocks()
	u.docks.load(state.ToolWindows)
	u.sides = newSides()
	u.prs.list.Axis = layout.Vertical
	u.prTab.list.Axis = layout.Vertical
	u.spaces.list.Axis = layout.Vertical
	u.agents.list.Axis = layout.Vertical
	u.compose.list.Axis = layout.Vertical
	u.files.list.Axis = layout.Vertical
	u.commit.list.Axis = layout.Vertical
	u.diff.list.Axis = layout.Vertical
	u.loadFileTrees(state.FileTrees)
	return u
}

func (u *UI) row(id core.ID) *rowState {
	r, ok := u.rows[id]
	if !ok {
		r = &rowState{}
		u.rows[id] = r
	}
	return r
}

func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	u.frameN++
	u.late.nextFrame()
	u.takePickedAppearance()
	u.syncAppearance()
	u.syncUIFont()
	u.pxPerPoint = gtx.Metric.PxPerDp
	if z := u.interfaceZoom(); z != 100 {
		gtx.Metric.PxPerDp *= float32(z) / 100
		gtx.Metric.PxPerSp *= float32(z) / 100
	}
	fill(gtx, theme.Bg)
	u.now = gtx.Now
	u.strokes.newFrame()
	u.termWatch.newFrame()
	for _, tag := range u.term.tags {
		tag.drawn.forgetHidden(gtx.Now)
	}
	u.md.sweep()
	u.ghSelectionPrev, u.ghSelection = u.ghSelection, previewSelection{}
	u.findShown = findShown{}
	u.dropStaleRows()
	u.dropBetaOff()
	u.takeProfileResult()
	u.freshHint.drawn = false
	u.dirtyHint.drawn = false
	u.fieldsPrev, u.fields = u.fields, u.fieldsPrev
	clear(u.fields)
	u.filterKeysPrev, u.filterKeys = u.filterKeys, nil
	if a := u.pendingAction; a != "" {
		u.pendingAction = ""
		u.runAction(gtx, a)
	}
	if s := u.pendingCopy; s != "" {
		u.pendingCopy, u.lastCopy = "", s
		copyText(gtx, s)
	}
	u.winSize = gtx.Constraints.Max
	u.pressedIDs = u.pressedIDs[:0]
	u.dangerIDs = u.dangerIDs[:0]
	u.primaryIDs = u.primaryIDs[:0]
	u.tinted = u.tinted[:0]
	u.pressTaken = u.pressTaken[:0]
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.rootTag, Kinds: pointer.Press | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Move | pointer.Drag})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			if e.Kind != pointer.Cancel {
				u.pointerAt = e.Position
			}
			if e.Kind == pointer.Release || e.Kind == pointer.Cancel {
				u.buttons = 0
			}
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			u.buttons = e.Buttons
			u.lastPress = e.Position.Round()
			u.pressAt, u.pressMods = gtx.Now, e.Modifiers
			u.handsAt = gtx.Now
			if e.Buttons == pointer.ButtonSecondary {
				u.diff.menuRow = -1
				for _, sc := range u.shipSteps {
					if sc != nil {
						sc.pane.menuRow = -1
					}
				}
			}
			u.sideButton(gtx, e.Buttons)
		}
	}
	if !u.restored {
		u.restored = true
		u.restoreToolWindows()
	}
	u.drag.update(u, gtx)
	u.syncOverview()
	u.syncNav()
	u.tickCloses()
	u.code.tick(u, gtx)
	u.captureInput(gtx)
	u.editingKeys(gtx)
	u.menuKeys(gtx)
	u.handleKeys(gtx)
	u.menus = u.menus[:0]
	u.rename.update(u, gtx)
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.rootTag)
	event.Op(gtx.Ops, &u.drag.tag)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.look.TitleBar {
				u.bodyTop, u.tabsBottom = 0, 0
				return layout.Dimensions{}
			}
			dims := u.contain(gtx, "the title bar", u.titleBar.layout(u))
			u.bodyTop, u.tabsBottom = dims.Size.Y, 0
			return dims
		}),
		layout.Flexed(1, u.layoutBody),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.look.StatusBar {
				return layout.Dimensions{}
			}
			return u.contain(gtx, "the status bar", u.statusBar.layout(u))
		}),
	)
	windowMenus := len(u.menus)
	u.diff.edit.tick(u, gtx)
	u.pollPushDialog()
	u.pollRemoveAsk()
	u.containOver(gtx, "the approval card", u.layoutApprovalSheet, nil)
	u.containOver(gtx, "the popup", u.layoutPopup, func() { u.popup = popupState{} })
	u.containOver(gtx, "the dialog", u.draftLayout, func() { u.dialog, u.stacked = &dialogState{}, nil })
	u.containOver(gtx, "the notices", u.layoutNotices, nil)
	u.drag.layout(u, gtx)
	u.closeMenusUnderOverlay(u.menus[:windowMenus])
	u.endFrameCards(gtx)
	u.wakeGiven = u.wake
	if !u.wake.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: u.wake})
		u.wake = time.Time{}
	}
	u.broken.shown = false
	u.keep.leaveReveal = false
	return dims
}

func (u *UI) sideButton(gtx layout.Context, b pointer.Buttons) {
	var a keymap.Action
	switch b {
	case pointer.ButtonQuaternary:
		a = keymap.NavigateBack
	case pointer.ButtonQuinary:
		a = keymap.NavigateForward
	default:
		return
	}
	if u.modal() != "" {
		return
	}
	u.runAction(gtx, a)
}

func (u *UI) wakeAt(t time.Time) {
	if u.wake.IsZero() || t.Before(u.wake) {
		u.wake = t
	}
}

func (u *UI) layoutMain(gtx layout.Context) layout.Dimensions {
	stash := 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.prStashBar(gtx)
			stash = dims.Size.Y
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.contain(gtx, "the tabs", u.tabs.layout(u))
			u.tabsBottom = u.bodyTop + stash + dims.Size.Y
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			u.termTop, u.pingsTop, u.cornerPane = 0, 0, ""
			dims := u.contain(gtx, "this tab", u.pane.layout(u))
			u.layoutPings(gtx, u.pingsTop)
			return dims
		}),
	)
}

func (u *UI) dropStaleRows() {
	if len(u.rows) < 256 {
		return
	}
	live := map[core.ID]bool{}
	for _, sp := range u.state.Spaces {
		live[sp.ID] = true
		for _, wt := range sp.Worktrees {
			live[wt.ID] = true
			for _, t := range wt.Tabs {
				live[t.ID] = true
			}
		}
	}
	for _, ag := range u.state.Agents {
		live[ag.ID] = true
	}
	for id := range u.rows {
		if !live[id] {
			delete(u.rows, id)
		}
	}
}
