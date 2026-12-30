package ui

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/secureinput"
	"github.com/ThreeDotsLabs/bento/internal/soundout"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/cpu"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type UI struct {
	windowview.WindowView

	settingsview.SettingsView

	shipview.ShipView

	codeview.CodeView

	findview.FindView

	menus.Menus

	search.Search

	cpu.CPU

	usage.Usage

	kit.Kit

	commitRefusedShown core.ID

	turnBars    map[core.ID]*turnBarState
	turnBarKeys turnBarKeys

	usageTab usage.Tab

	fsys       files.FS
	picker     filepick.Picker
	pathReads  func(read func())
	pathFields map[*widget.Editor]*pathState

	avatars   map[avatarKey]*avatarDrawn
	avatarOps map[image.Image]paint.ImageOp
	demo      demoLayer
	watchDemo func()
	start     startScreen
	icon      paint.ImageOp
	fillsPane bool
	loginOpen bool

	look uiview.Presentation

	fontPinned bool

	stems         theme.Stems
	state         *core.State
	appVersion    string
	sink          *uiview.Sink
	moveShow      map[core.ID]*[2]widget.Clickable
	quitWait      *quitWait
	stoppingKeys  bool
	moveWait      map[core.ID]*[3]widget.Clickable
	moveInterrupt map[core.ID]*widget.Clickable
	moveGoes      map[core.ID]*[3]widget.Clickable
	moveOut       map[core.ID]*moveOutButton
	shells        uiview.ShellLookup

	keyFilters     keyFilters
	twTab          kit.RegionWalk
	vimKey         bool
	spacesArrow    bool
	spacesRun      spacesArrowRun
	vimG           vimWait
	vimFilters     []event.Filter
	sheetKeys      bool
	closeUndo      closeUndoKey
	fullScreenKeys bool

	docks docks

	cards         map[core.ID]*shipview.CardWidgets
	signInRetries []signInRetry
	backOnSignIn  core.ID
	cardsDrawn    map[core.ID]uint64
	statusAssumed []core.ID
	startSheets   map[core.ID]*shipview.StartSheetState
	startAsk      *startAskState

	shipPanes [uiview.HomeKinds]*codeview.DiffPane
	replySeen replyOpened

	prSends    map[core.ID]*uiview.PrSend
	shellNotes map[core.ID]*shellNote
	shellBtns  map[core.ID]*shellButtons

	cardDiffs  map[string]*cardDiff
	spaceFiles map[core.ID]*spaceFileRead

	drawnTexts []drawnText
	drawnAt    uint64
	prStash    *prStash

	updates       updateView
	bentoCommand  func(then func(core.BentoCommand))
	commandFound  *core.BentoCommand
	whatsNew      whatsNewView
	whatsNewSrc   WhatsNewSource
	whatsNewDrawn bool
	whatsNewNew   widget.Clickable
	titleBar      titleBarView

	main        tabArea
	terminal    tabArea
	terminalWin terminalView
	run         runView

	files   filesView
	newMemo newMemo

	diff codeview.DiffPane

	editorSrc uiview.EditorSource

	links        LinkSource
	imageTokens  ImageTokenSource
	opensWith    func(target string) string
	linksPending bool

	filesOpen map[core.ID]bool

	keep treeKeep

	lastScratchExt string
	scratchesOpen  bool
	review         codeview.ReviewState
	statusBar      statusBarView
	sides          [2]side
	plan           bodyPlan
	rowLines       [2]rowLine
	rowTop         int
	drag           stripDrag
	fileDrag       fileDrag
	pastedSeen     map[core.ID]bool
	finder         finderDrops
	bodyTop        int
	tabsBottom     int
	restored       bool
	openDepth      int
	headers        [uiview.TwCount]toolHeader

	titleInset  unit.Dp
	pxPerPoint  float32
	dragRegions []image.Rectangle

	rows              map[core.ID]*windowview.RowState
	rowsSwept, sweeps int
	liveIDs           map[core.ID]bool

	rootTag  int
	icons    kit.IconSet
	soundOut func() soundout.Output
	sbIcons  uiview.SandboxIcons

	restarts restartViews

	askHead *uiview.AskHeadParts

	keyRepeat   bool
	keyAnswered key.Name
	typedInAt   time.Time

	promptRows        []shipview.PromptDrawn
	promptRowsAt      uint64
	permissionsTarget core.OpenPermissions

	infoFolds map[infoSection]bool

	dialog   *dialogState
	stacked  []stackedDialog
	rename   renameState
	hidTools []uiview.ToolWindowID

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
	openMenus                     []*menus.Menu
	keysOnSearch, keysOnMenu      bool
	menuFilters                   []event.Filter
	lastToolWindow                uiview.ToolWindowID
	areaWas                       uiview.FocusArea
	paneFrom                      uiview.ToolWindowID
	paneFromTab                   core.ID
	backPending                   uiview.ToolWindowID
	popup                         popupState
	sheetAgain                    sheetAgain
	menuHere, menuAsked, menuOver bool
	continueDrafts                map[core.ID]string
	continueDraftImages           map[core.ID][]core.PromptImage

	spaceSettings uiview.SpaceSettingsSource

	inProposal bool

	liveState   *core.State
	cardSecrets CardSecrets

	blockShuts  map[string]*widget.Clickable
	blockAdds   map[core.ID]*blockAdd
	blockFull   map[core.ID]bool
	networkShut map[core.ID]int

	parts      map[string]*part
	loud       bool
	crash      uiview.CrashInfo
	rec        *crash.Recorder
	broken     brokenScreen
	focusArea  uiview.FocusArea
	createPane createPane

	keys        *keytally.Keeper
	keysIntro   keysIntro
	suggestSent time.Time
	bow         conciergeBow
	keysErr     error

	pendingAction keymap.Action
	pendingHow    analytics.How
	pendingList   bool
	pendingCopy   string
	lastCopy      string
	repos         RepoTool
	repoReads     func(read func())
	repoCache     map[string]*cachedRepo
	spaceConfig   settingsview.SpaceConfigSource
	sandbox       settingsview.SandboxSource
	remEnvSrc     RemEnvSource
	remEnvTabs    map[core.ID]*remEnvTabState
	forwardSrc    ForwardSource
	forwardBars   map[core.ID]*forwardsBar
	remEnvSb      map[core.ID]*remEnvSbWidgets
	remEnvAgain   map[core.ID]*remEnvSbAgain
	remEnvSheet   remEnvSheetState
	remEnvSet     remEnvSettings
	removedSet    removedSettings

	agentSrc        windowview.AgentSource
	modelSrc        windowview.ModelSource
	taskNamer       TaskNamer
	taskNameSpeed   taskNameSpeed
	taskInkIcons    *taskInkIcons
	agentsLooked    time.Time
	accountsSrc     uiview.AccountsSource
	signIns         SignIns
	signInSheet     signInSheetState
	planSignIns     PlanSignIns
	planSignInSheet planSignInSheetState
	changes         uiview.ChangesSource
	pulls           uiview.PullSource
	fbWindow        bool
	fb              feedbackView
	fbAbout         map[string]*widget.Clickable
	fbBeta          map[core.BetaFeature]*[2]widget.Clickable
	actionHow       analytics.How
	feedbackSrc     uiview.FeedbackSource

	branches   uiview.BranchSource
	branchPick branchListPick
	loose      looseIndex
	fresh      FreshnessSource
	remotes    RemoteSource
	dirty      DirtySource
	looked     map[string]lookedAt
	focused    uint64
	compose    composeView
	composeSrc ComposeSource

	freshHint freshHint
	dirtyHint dirtyHint

	installs                   installsSeen
	fields, fieldsPrev         map[event.Tag]fieldPlace
	treeFilters                map[string]*uiview.TreeFilter
	filterKeys, filterKeysPrev *uiview.TreeFilter
	editors, editorsPrev       map[*widget.Editor]bool
	actions                    uiview.Actions

	promptImages                PromptImageSource
	wakeBoxes                   map[core.ID]*wakeBox
	history                     uiview.HistorySource
	commits                     uiview.CommitSource
	logs                        uiview.LogSource
	commitTab                   commitTabView
	diagrams                    uiview.DiagramSource
	diagramOps                  diagramOps
	windowFocused, reduceMotion bool
	noticesHeight               int
	noticeBoxMax                int
	rollingRowsAt               map[string]*rollingRowState
	rollingSheet                rollingSheetState
	mainX                       int
	keyTipNoted                 core.ID
	footAsks, askCards          []image.Rectangle
	rightOfMain                 int

	frameN      uint64
	atOnceDrawn uint64
	nest        nestHold

	pressAt      time.Time
	held         heldKeys
	heldFilters  []event.Filter
	handsAt      time.Time
	proposalSeen map[core.ID]bool
	goProposal   *proposalGo
	proposalOpen map[core.ID]*widget.Clickable
	keyAt        time.Time
	buttons      pointer.Buttons
	line         keysLine
	resize       resizeMode
	resizeKeys   []event.Filter
	pressMods    key.Modifiers

	dangerIDs []string

	pressTaken   []*widget.Clickable
	lastPressKey string
	lastPressAt  time.Time
	lastPressN   int
	doubleClick  time.Duration
	pinch        func() float32

	systemDark, followsAppearance atomic.Bool
	followsKeyWords               atomic.Bool
	moreContrast, followsContrast atomic.Bool
	pickedAppearance              atomic.Pointer[string]
	md                            codeview.MdViews

	now time.Time

	leaveField, inField bool
	spaceCfgCache       map[string]cachedSpaceConfig
	spaceCfgReads       func(read func())
	ruleScopeAll        bool
	notices             map[core.ID]*shipview.NoticeButtons
	remEnvGroups        remEnvGroupState
	pingBtns            map[core.ID]*shipview.PingButtons
	pingsDrawn          []core.ID
	pingMore            widget.Clickable
	pingsBehind         map[core.ID]bool
	balloonsWaiting     int
	noticeMore          widget.Clickable
	balloonKeys         balloonKeys
	pingDismissAll      widget.Clickable
	pingsLeaving        []core.Ping
	pingsLeavingAt      time.Time
	notifs              notifView

	cornerPane      core.ID
	topBar          bool
	overviewPicture overviewPicture
	paneWaits       bool
	startup         *telemetry.Recorder
	perf            *perf.Sampler

	profiling       bool
	profileDone     chan string
	profileDir      string
	analytics       *analytics.Recorder
	analyticsOffBy  string
	analyticsDir    string
	notificationLog string
	notifyState     func() (settingsview.NotifyState, string)
	perfTab         settingsview.PerfView
	perfRead        kit.ReadingList
	whatsNewRead    kit.ReadingList

	sbxStatus widget.Clickable

	lastPress image.Point
}

type RepoTool interface {
	Inspect(path string) (worktree.Repo, error)
	DefaultBranch(dir string) string
	Branches(dir string) []string
	LocalBranches(dir string) []string
	NoCommits(dir string) bool
	Describe(branch, base string) string
}

func (u *UI) SetRepoTool(t RepoTool) { u.repos = t }

func (u *UI) SetStartupTrace(r *telemetry.Recorder) { u.startup = r }

func (u *UI) SetPerf(s *perf.Sampler) {
	u.perf = s
	if s != nil {
		u.Usual = s.Store().Usual()
	}
}

func (u *UI) SetProfileDir(dir string) { u.profileDir = dir }

func (u *UI) SetNotifyState(f func() (settingsview.NotifyState, string)) { u.notifyState = f }

func (u *UI) SetAnalytics(rec *analytics.Recorder, offBy, dir string) {
	u.analytics, u.analyticsOffBy, u.analyticsDir = rec, offBy, dir
}

func (u *UI) SetNotificationLog(path string) { u.notificationLog = path }

func New(th *theme.Theme, state *core.State, sink *uiview.Sink, shells uiview.ShellLookup) *UI {
	if shells == nil {
		shells = func(core.ID) uiview.Terminal { return nil }
	}
	u := &UI{Kit: kit.Kit{Th: th, Tags: map[string]*int{}}, state: state, sink: sink, shells: shells, rows: map[core.ID]*windowview.RowState{}, icons: kit.NewIconSet(), sbIcons: settingsview.NewSandboxIcons()}
	registerChromeIcons(&u.icons)
	u.NoSecureInput = !secureinput.Supported
	u.terminal.window, u.terminal.tabs.inHead = true, true
	u.keys = keytally.NewKeeper(&keytally.Memory{})
	u.wire()
	sink.Before = u.reportPlace
	sink.Hold = func(cmd core.Command) bool {
		return u.HoldForDraft(cmd) || u.HoldForProposal(cmd) || u.HoldForCard(cmd) || u.HoldForSheetAgain(cmd)
	}
	sink.Each = func(cmd core.Command) {
		u.countPushed(cmd)
		if c, ok := cmd.(core.SelectTab); ok && u.noteTerminalGoTo(c.ID) {
			return
		}
		if windowview.LeavesOverview(cmd) && (u.focusArea == uiview.AreaOverview || u.DockHasKeys()) {
			u.LeaveOverview(true)
		}
	}
	u.profileDone = make(chan string, 1)
	u.loud = testing.Testing()
	u.rec = crash.Default
	u.dialog = &dialogState{}
	u.Term.Tags = map[core.ID]*windowview.TermTag{}
	u.docks = newDocks()
	u.docks.load(state.ToolWindows)
	u.sides = newSides()
	u.rowLines = newRowLines()
	u.Prs.List.Axis = layout.Vertical
	u.Br.Branch = true
	u.PrTab.List.Axis = layout.Vertical
	u.Spaces.List.Axis = layout.Vertical
	u.Agents.List.Axis = layout.Vertical
	u.compose.list.Axis = layout.Vertical
	u.files.list.Axis = layout.Vertical
	u.Commit.List.Axis = layout.Vertical
	u.diff.List.Axis = layout.Vertical
	u.loadFileTrees(state.FileTrees)
	u.loadSheetAtQuit(state)
	return u
}

func (u *UI) Row(id core.ID) *windowview.RowState {
	r, ok := u.rows[id]
	if !ok {
		r = &windowview.RowState{}
		u.rows[id] = r
	}
	r.Asked = u.frameN
	return r
}

func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	u.frameN++
	u.WindowView.Late.NextFrame()
	u.takePickedAppearance()
	u.syncAppearance()
	u.syncUIFont()
	u.syncKeyWords()
	u.Kit.NoteSpaces(u.state.Spaces)
	u.pxPerPoint = gtx.Metric.PxPerDp
	if z := u.InterfaceZoom(); z != 100 {
		gtx.Metric.PxPerDp *= float32(z) / 100
		gtx.Metric.PxPerSp *= float32(z) / 100
	}
	kit.Fill(gtx, theme.Bg)
	u.now = gtx.Now
	u.quitWhenHoldsEnded()
	u.noteLoginWindow()
	u.Strokes.NewFrame()
	u.TermWatch.NewFrame()
	if k := u.Term.TakeKeysPane(); k != u.state.SecureInput.KeysIn {
		u.sink.Push(core.SecureInputKeys{PaneID: k})
	}
	for _, tag := range u.Term.Tags {
		tag.Drawn.ForgetHidden(gtx.Now)
	}
	u.md.Sweep()
	u.pathKeys(gtx)
	u.GhSelectionPrev, u.GhSelection = u.GhSelection, shipview.PreviewSelection{}
	u.FindShown = findview.FindShown{}
	u.noteBranchList(gtx)
	u.dropStaleRows()
	u.keepTreeSelections()
	u.takeProfileResult()
	u.keysIntroFrame(gtx)
	u.freshHint.drawn = false
	u.dirtyHint.drawn = false
	u.fieldsPrev, u.fields = u.fields, u.fieldsPrev
	clear(u.fields)
	u.reportEndedInstalls()
	u.filterKeysPrev, u.filterKeys = u.filterKeys, nil
	if a := u.pendingAction; a != "" {
		u.pendingAction = ""
		if u.pendingList {
			u.pendingList = false
			u.countListRun(a)
			u.doOrSayWhy(gtx, a)
		} else {
			u.RunAction(gtx, a, u.pendingHow)
		}
	}
	if s := u.pendingCopy; s != "" {
		u.pendingCopy, u.lastCopy = "", s
		uiview.CopyText(gtx, s)
	}
	u.WinSize = gtx.Constraints.Max
	u.PressedIDs = u.PressedIDs[:0]
	u.SweepLoads()
	u.noteWhatsNewHidden()
	u.dangerIDs = u.dangerIDs[:0]
	u.PrimaryIDs = u.PrimaryIDs[:0]
	u.Tinted = u.Tinted[:0]
	u.pressTaken = u.pressTaken[:0]
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.rootTag, Kinds: pointer.Press | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Move | pointer.Drag})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			if e.Kind != pointer.Cancel {
				u.PointerAt = e.Position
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
			u.heldKeysOut()
			u.line.pressCame()
			if e.Buttons == pointer.ButtonSecondary {
				u.diff.MenuRow = -1
				if u.commitTab.diff != nil {
					u.commitTab.diff.MenuRow = -1
				}
				for k, sc := range u.ShipSteps {
					if sc != nil {
						u.shipPanes[k].MenuRow = -1
					}
				}
			}
			u.sideButton(gtx, e.Buttons)
		}
	}
	u.FoldSheetOnPressOutside(gtx)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: kit.OverlayPress, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			u.lastPress = e.Position.Round()
			u.heldKeysOut()
			u.line.pressCame()
		}
	}
	if !u.restored {
		u.restored = true
		u.restoreToolWindows()
	}
	u.drag.update(u, gtx)
	u.watchTerminalStrip(gtx.Now)
	u.selectPasted()
	u.finderTick()
	u.SyncOverview()
	u.syncNav()
	u.TickCloses()
	u.Code.Tick(&u.CodeView, gtx)
	u.CaptureInput(gtx)
	u.IconPickerInput(gtx)
	u.editingKeys(gtx)
	u.menuButtonKeys(gtx)
	u.menuKeys(gtx)
	u.balloonKeysRead(gtx)
	u.handleKeys(gtx)
	u.heldKeysFrame(gtx)
	u.openAskedMenu(gtx)
	u.openMenus = u.openMenus[:0]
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
		layout.Flexed(1, u.layoutBodyResizing),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.look.StatusBar {
				return layout.Dimensions{}
			}
			return u.contain(gtx, "the status bar", u.statusBar.layout(u))
		}),
	)
	windowMenus := len(u.openMenus)
	u.diff.Edit.Tick(&u.CodeView, gtx)
	u.PollPushDialog()
	u.pollCommitRefused()
	u.pollRemoveAsk()
	u.pollBentoCommand()
	u.pollSheetAgain()
	u.pollProposals()
	if !u.startShows() {
		u.start.draft = nil
	}
	u.pollStartFromAsk()
	u.pollEndHelper()
	u.pollRestartEngine()
	u.containOver(gtx, "the approval card", u.LayoutApprovalSheet, nil)
	u.tickFeedback()
	u.containOver(gtx, "the budget for a while", u.layoutBudgetWhileSheet, func() { u.usageTab.CloseSheet() })
	u.containOver(gtx, "the popup", u.layoutPopup, func() { u.popup = popupState{} })
	u.containOver(gtx, "the quit's wait", u.layoutQuitWait, func() { u.quitWait = nil })
	u.containOver(gtx, "the dialog", u.DraftLayout, func() { u.dialog, u.stacked = &dialogState{}, nil })
	u.containOver(gtx, "the sign-in", u.layoutSignInSheet, func() {
		if u.signIns != nil {
			u.signIns.CancelSignInSheet()
		}
	})
	u.containOver(gtx, "a Claude plan's sign-in", u.layoutPlanSignInSheet, func() {
		if p, ok := u.PlanSignInShown(); ok {
			u.sink.Push(core.ClosePlanSignIn{ID: p.ID})
		}
	})
	u.containOver(gtx, "a remote environment's sheet", u.layoutRemEnvSheets, func() { u.remEnvSheet.open, u.remEnvSheet.ask = false, nil })
	u.containOver(gtx, "the stop of every agent", u.layoutStoppingAll, nil)
	u.bringReminders(gtx)
	u.bringSuggestion(gtx)
	u.bringStarAsk(gtx)
	u.containOver(gtx, "the notices", u.layoutNotices, nil)
	u.drag.layout(u, gtx)
	u.noteMenuHere(gtx)
	u.closeMenusUnderOverlay(u.openMenus[:windowMenus])
	u.endFrameCards(gtx)
	u.goOnSignedIn(gtx.Now)
	u.KeepTab(gtx)
	u.readHeldKeys(gtx)
	u.readRingTipKeys(gtx)
	u.WakeGiven = u.Wake
	if !u.Wake.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: u.Wake})
		u.Wake = time.Time{}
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
	if u.Modal() != "" {
		return
	}
	u.RunAction(gtx, a, analytics.Shortcut)
}

func (u *UI) layoutMain(gtx layout.Context) layout.Dimensions {
	stash := 0
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.prStashBar(gtx)
			stash = dims.Size.Y
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.contain(gtx, "the tabs", u.main.tabs.layout(u, &u.main))
			u.tabsBottom = u.bodyTop + stash + dims.Size.Y
			u.main.paneAt = image.Pt(u.mainX, u.tabsBottom)
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.FileBand(gtx)
			u.tabsBottom += dims.Size.Y
			u.main.paneAt = image.Pt(u.mainX, u.tabsBottom)
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			u.TermTop, u.PingsTop, u.PingsBottom, u.PingsUnder, u.cornerPane, u.topBar, u.paneWaits = 0, 0, 0, 0, "", false, false
			dims := u.contain(gtx, "this tab", u.main.pane.layout(u, &u.main))
			if _, up := u.shipCardInFront(); !up {
				u.FileCard(gtx)
			}
			u.LayoutPings(gtx, u.pingsTop(gtx))
			return dims
		}),
	)
	return dims
}

func (u *UI) dropStaleRows() {
	if len(u.rows) < max(256, 2*u.rowsSwept) {
		return
	}
	u.sweeps++
	if u.liveIDs == nil {
		u.liveIDs = map[core.ID]bool{}
	}
	live := u.liveIDs
	clear(live)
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
	for id, r := range u.rows {
		if !live[id] && r.Asked+1 < u.frameN {
			delete(u.rows, id)
		}
	}
	u.rowsSwept = len(u.rows)
}

func (u *UI) PushCmd(cmd core.Command) { u.sink.Push(cmd) }

func (u *UI) wire() {
	u.Kit.HintOf, u.Kit.ModalOf = u.Hint, u.Modal
	u.Kit.KeyHereOf = u.KeyHere
	u.Kit.FootOf, u.Kit.FootPress = u.footOf, u.footPress
	u.Kit.DigitOf = func(a keymap.Action) string { return u.Km().IconDigit(a) }
	u.Kit.KeycapOf = u.heldKeycap
	u.Kit.CountClickOf = u.CountByHand
	u.Usage.Kit, u.Usage.Host = &u.Kit, u
	u.usageTab.Kit, u.usageTab.TabHost = &u.Kit, u
	u.CPU.Kit, u.CPU.Host = &u.Kit, u
	u.Search.Kit, u.Search.Host = &u.Kit, u
	u.Menus.Kit, u.Menus.Host = &u.Kit, u
	u.FindView.Kit, u.FindView.Host = &u.Kit, u
	u.CodeView.Kit, u.CodeView.Host = &u.Kit, u
	u.ShipView.Kit, u.ShipView.Host = &u.Kit, u
	u.SettingsView.Kit, u.SettingsView.Host = &u.Kit, u
	u.WindowView.Kit, u.WindowView.Host = &u.Kit, u
}
