package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/secureinput"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/blocks"
	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/store"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const SaveDebounce = 500 * time.Millisecond

const SaveShare = 50

const SaveMaxWait = 5 * time.Second

const SaveBytesPerSecond = 100 << 10

const SaveBytesMaxWait = time.Minute

const SyncedSaveMaxWait = 10 * time.Second

const StatusSaveWait = 30 * time.Second

const ResumeGrace = 10 * time.Second

type TerminalStarter func(opts term.Options) (*term.Session, error)

type App struct {
	answers           answerGate
	remEnvFiles       *remEnvFiles
	watchWakes        remEnvWakes
	speeds            linkSpeeds
	owned             ownRepos
	moveFacts         map[moveFactsKey]*moveFactsRead
	leftDrops         map[core.ID][]func()
	madeBeside        map[string]string
	alongEnds         map[core.ID]alongEnd
	alongBehind       map[core.ID][]core.ContinueDidntRun
	cancelsCounted    map[core.ID]bool
	cutsCounted       map[core.ID]bool
	forwarding        map[core.ID]chan struct{}
	stallForward      chan struct{}
	beforeAsideRename func()
	beforeAsideLeave  func()
	afterKept         func()
	lookMu            sync.Mutex
	lookFails         map[string]bool
	holdPanics        map[string]bool
	holdsSeen         func(core.Command)
	linkDownSet       map[core.ID]bool
	moveLinkWaits     map[core.ID]moveLinkWait
	emptyMoves        map[core.ID]*emptyMove
	sawRemoval        func(core.WorktreeRemoveRequested)
	sawCommand        func(core.Command)
	helperRun         helperRun
	saidByBento       sync.Map
	screens           keptScreens
	sizes             termSizes
	sums              fileSums
	cutChecked        time.Time
	pastes            pasteJobs
	foreground        func(pane core.ID) (argv []string, pid int, ok bool)
	secretsOnce       sync.Once
	secretStore       secretStore
	actor             analytics.Actor
	startsAsked       startsAsked
	readyWaits        readyWaits
	unprompted        unprompted
	movesAsked        map[core.ID]analytics.Actor
	loopSeq           uint64
	State             *core.State
	closing           context.Context
	closeDone         context.CancelFunc

	cardSecrets    cardSecrets
	Clock          func() time.Time
	teamHookFailed map[core.ID]bool

	World
	opened openRepos

	outboxTexts map[core.ID]*outboxText

	store store.Store
	hooks *agent.Receiver

	OnOutput    func()
	codexStarts map[core.ID]*codexStart

	WindowMayOpen func()

	carrying            map[core.ID]int
	carries             int
	boot                bootQueue
	engines             enginesState
	sleep               sleepState
	holdsAt             time.Time
	starts              map[core.ID]*startTrack
	looks               secondLooks
	tries               map[core.ID]*tryTrack
	cardSandboxes       map[core.ID]map[core.ID]core.Sandbox
	launchers           launcherState
	Perf                *perf.Sampler
	PerfVisible         bool
	perf                perfState
	mcp                 managedMCP
	Worktrees           worktree.Tool
	verdicts            *localcmd.VerdictReader
	Notify              *notify.Notifier
	windowFocused       bool
	keyUses             func() keytally.Tally
	noticesDrawn        map[core.ID]time.Time
	accountNoticesDrawn map[core.ID]string
	toastFailedSaid     bool
	soundAt             time.Time
	toasts              toasts
	dockShown           int
	dockSaid            bool
	OverviewHandsAt     time.Time
	HandsAt             time.Time
	shellInteg          atomic.Bool
	shellOutputs        map[core.ID][]shellOutput
	outputsSwept        time.Time
	stillRead           time.Time
	Background          func(func())
	SecureInput         secureinput.System
	secure              secureOwner
	ComputerAwake       computerawake.System
	awake               awakeRun
	usageRec            usageRecording
	outside             outsideReading
	remote              remoteImages
	whatsNew            whatsNewFeed
	changes             changesCache
	compose             composeCache
	shellEnv            shellEnv
	agents              agentsFound
	commandMissing      bool
	ranFolders          ranFoldersRead
	models              map[core.AgentKind]*modelDefault
	opencodeModels      map[string]*opencodeModelList
	opencodeCreds       opencodeCreds
	mirror              conversationMirror
	providerConns       providerConns
	macCfg              macConfigRead
	reverts             reverts
	commitRuns          map[core.ID]*commitRun
	commitsAfterSaves   map[core.ID]core.CommitRequested
	heads               editorHeads
	blames              editorBlames
	pulls               pullsCache
	feedback            feedbackRT
	hostTable           atomic.Pointer[hostTable]
	glabHosts           []string
	ghHosts             []string
	ssh                 sshHosts
	probes              forgeProbes
	renewMu             sync.Mutex
	glabInstalled       bool
	gitlabAdd           gitlabAddRun
	viewed              map[core.ID]*viewedRun
	ViewedEvery         time.Duration
	regenRuns           map[string]context.CancelFunc
	ghPages             map[string]*ghPage
	settles             []settleRead
	issueChoices        map[string]*choicesRead
	attachments         map[string]*attachmentRead
	attachmentPics      map[string]*attachmentPic
	branches            branchCache
	pushes              pushCache
	removals            removals
	effort              effortCheck
	renaming            map[core.ID]bool
	merges              mergeWatch
	creations           creations
	moves               moves
	fresh               freshCache
	landWaits           []landWait
	uncommitted         dirtyCache
	turnStarts          map[core.ID]*turnStart
	shipLooks           map[core.ID]time.Time
	shipAsks            shipAskReads
	repos               repoCache
	remotes             remoteReads
	texts               textCache
	editor              editorFiles
	prLines             map[prLinesKey]prLinesKept
	languages           spaceLanguages
	wtWatch             worktreeWatch
	searches            searches
	lang                langServers
	images              imageCache
	tokens              map[core.ID]*tokenImages
	diagrams            diagramCache
	DiagramBudget       int
	look                terminalLook
	commits             commitsCache
	busy                busySet
	rankGen             int

	ConciergeShown  bool
	Unsaved         func(wt core.ID) []string
	Updates         BentoUpdates
	UpdateHeld      core.UpdateHeld
	RestartBento    func()
	RestartUpdated  func()
	ReadyMacVersion func() (core.MacVersionSaid, error)
	AppVersion      string
	FullCommandLog  bool
	typedRead       map[string][]string
	resumesAsked    map[core.ID]time.Time
	updatesDone     []doneUpdate
	bentoRestart    *pendingRestart
	updatePane      core.ID
	updateReady     bool
	updateErr       string
	ApprovalWait    time.Duration
	AwayAfter       time.Duration
	conc            conciergeRuntime
	mcpx            mcpRuntime
	mcpv            mcpViews
	browserWays     map[core.ID]*browserWay
	ownApps         ownAppCache
	cmdv            commandViews
	ghChecks        map[core.ID]*githubChecks
	toType          map[core.ID]heldCommand

	sbx          sandboxRuntime
	reach        hostReach
	back         settingsBackRuntime
	signIns      signInStarts
	catalogue    catalogueRuntime
	keys         keys
	said         apiSaid
	passOnFailed sync.Once
	holds        holdGates
	heldRang     map[core.ID]time.Time
	accts        accountsUI

	sessions          sessionTable
	carriedIn         map[core.ID]json.RawMessage
	carriedFork       map[string]json.RawMessage
	blocksAt          time.Time
	turnNotes         turnNotes
	rewakes           rewakes
	PathReads         func(read func())
	pathFacts         pathFacts
	openers           openers
	linkIndexes       map[core.ID]linkIndexAt
	parked            map[core.ID]*session
	configMu          sync.Mutex
	configOverrides   map[string]spaceconfig.Agent
	goodConfigs       map[string]lastGood
	configAhead       map[string]readConfig
	touchedReads      map[core.ID]bool
	goodKept          map[string]string
	staleSaid         map[core.ID]string
	ownOpenSaid       map[core.ID]bool
	mainCutSaid       map[core.ID]bool
	spaceSettings     spaceSettingsCache
	changeBy          *changeBy
	pickChecks        map[core.ID]int
	rowReads          map[core.ID]bool
	folderChecks      map[core.ID]int
	rowStops          map[core.ID]context.CancelFunc
	pullTabs          map[core.ID]bool
	pullStarts        map[core.ID]pullStart
	mainActed         map[string]int
	stackProbes       stackProbes
	lookBeforeUpdate  func(ctx context.Context, r git.Repo, ref string, how git.MergeHow) error
	afterDelivery     map[core.ID]func()
	spaceClones       map[string]*spaceClone
	beingAdded        core.ID
	noLend            map[core.ID]bool
	continues         map[core.ID]*continueRun
	forksSeen         map[core.ID]forkSeen
	remEnvForkFiles   map[core.ID]string
	carryCopying      map[core.ID]bool
	stopGen           map[core.ID]int
	launchReading     map[core.ID]bool
	stoppedForMove    map[core.ID]*stoppedMove
	exportsAtStop     map[core.ID]exportAtStop
	stopCut           map[core.ID]string
	startEnds         map[core.ID]<-chan struct{}
	stoppedOverPosted bool
	moveEscs          map[core.ID]*moveEsc
	moveBases         map[core.ID]convBase
	ending            []chan struct{}
	committing        map[core.ID]time.Time
	spaceFiles        map[core.ID]string
	fileCommands      map[core.ID]string
	localChecked      map[core.ID]bool
	localAsking       map[core.ID]bool
	defaults          defaultBranches
	deciding          atomic.Int32
	lastCommits       lastCommits
	scriptWaits       map[core.ID][]func(now time.Time, run bool)
	ranOnce           map[string]bool
	askingAgain       bool
	heldOnce          map[core.ID]string
	tasks             map[core.ID]func(now time.Time, code int)
	agentInstallWaits map[string]agentInstallWait
	signIn            *sheetRun
	signInGen         uint64
	signInRetrying    bool
	signInLooks       map[core.ID]*signInLook
	addDrafts         map[core.ID]addDraft

	dirtySince   time.Time
	dirty        bool
	dirtyStatus  bool
	savedAt      time.Time
	saveCost     time.Duration
	pacedWaits   []chan func() error
	pacedDue     bool
	savesStopped bool
	unsaved      error
	suggest      suggestState
	Log          []core.Event
}

type session struct {
	front                          func() (argv []string, pid int, ok bool)
	there                          func() (dir string, ok bool)
	term                           *term.Session
	password                       passwordWatch
	run                            agents.Session
	agent                          bool
	ending                         bool
	resume                         bool
	started                        time.Time
	gitCommon                      string
	codex                          agent.CodexController
	stops                          atomic.Pointer[interruptingTerminal]
	codexRun                       *codexStart
	codexSending                   bool
	exporting                      bool
	control                        io.Closer
	typing                         bool
	typedResult                    atomic.Pointer[func()]
	remEnvTyping                   core.ID
	remEnvCodex                    bool
	imagesUnsure                   *unsureImages
	unconfirmed                    *unconfirmedPrompt
	codexFailed                    core.ID
	noteAfter                      time.Time
	codexProblem                   bool
	modelFallbackSaid              bool
	codexShellProblem              bool
	badThread                      string
	endedStart                     core.AgentStart
	exited                         bool
	fallback                       bool
	shared                         []string
	titled                         bool
	bentosWords                    []string
	heldLook                       time.Time
	startAskNext                   time.Time
	startAskOut                    uint64
	startAskRead                   bool
	startAskedMCP                  bool
	mcpBefore                      map[string]mcpAnswersFile
	termTitle                      string
	blocks                         *blocks.Scanner
	shellCodex                     bool
	typedOpencode                  *typedOpencodeRun
	opencodeSignIns                bool
	typedPlace                     typedPlace
	foreground                     string
	armed                          bool
	frontAgent                     core.AgentKind
	toldFront                      string
	frontTold                      bool
	running, runArmed, runPiped    bool
	runArgv                        []string
	runSince                       time.Time
	pushing                        bool
	fixedTitle                     bool
	cwd                            string
	pasteMac, pasteInside          string
	stopHeld                       time.Time
	quietSince                     time.Time
	shellsDue                      time.Time
	shellsBusy                     bool
	turning                        bool
	subagents                      map[string]runningSubagent
	ended                          map[string]bool
	asked                          string
	calls                          map[string]agentCall
	joined                         joinedConv
	parkedNews                     []agent.Event
	keyAt, outAt, cmdAt, lastEndAt time.Time
	outSeen                        uint64
	stillOut                       uint64
	stillOutAt, stillShown         time.Time
	cmdOpen, waiting, waitRead     bool
	stopping                       bool
	lost                           *lostEnd
	typed                          *typedWatch
	typedAt                        time.Time
	fg                             *typedWatch
	keptCmd                        *core.RunningCmd
	keptEnd                        *term.CommandEvent
}

const LogLimit = 1000

func New(st store.Store, hooks *agent.Receiver, w World) (*App, error) {
	state, err := st.Load()
	if err != nil {
		return nil, fmt.Errorf("loading state: %w", err)
	}
	return NewFrom(st, state, hooks, w), nil
}

func NewFrom(st store.Store, state *core.State, hooks *agent.Receiver, w World) *App {
	state.Upgrade()
	cut := make([]core.NewWorktree, 0, len(state.FirstTabs))
	for _, key := range slices.Sorted(maps.Keys(state.FirstTabs)) {
		cut = append(cut, state.FirstTabs[key])
	}
	back := state.ReturnFirstTasks()
	if w.Git == nil {
		panic("app.NewFrom: the world has no Git")
	}
	if w.Files == nil {
		panic("app.NewFrom: the world has no Files")
	}
	if home, err := w.Files.UserHomeDir(); err != nil || home == "" {
		panic(fmt.Sprintf("app.NewFrom: the world's Files have no home (%v)", err))
	}
	if len(w.Files.Environ()) == 0 {
		panic("app.NewFrom: the world's Files have no environment")
	}
	if w.Programs == nil {
		w.Programs = &RefusedPrograms{}
	}
	w.Docker.Files = w.Files
	w.GitHub.Keychain.Files = w.Files
	if start := w.StartTerminal; start != nil {
		fsys := w.Files
		w.StartTerminal = func(o term.Options) (*term.Session, error) {
			if o.Environ == nil && !o.OnlyEnv {
				o.Environ = fsys.Environ()
			}
			return start(o)
		}
	}
	a := &App{State: state, World: w, store: st, hooks: hooks, parked: map[core.ID]*session{}, configOverrides: map[string]spaceconfig.Agent{}, goodConfigs: map[string]lastGood{}, staleSaid: map[core.ID]string{}, spaceFiles: map[core.ID]string{}, localChecked: map[core.ID]bool{}, scriptWaits: map[core.ID][]func(time.Time, bool){}, ranOnce: map[string]bool{}, heldOnce: map[core.ID]string{}, tasks: map[core.ID]func(time.Time, int){}, Notify: notify.New(), windowFocused: true, changes: changesCache{results: make(chan func(), 256)}}
	a.creations.back, a.creations.cut = back, cut
	a.closing, a.closeDone = context.WithCancel(context.Background())
	a.remEnvFiles = newRemEnvFiles(w.Files, func() remenv.Link { return a.RemEnvs.Link })
	a.remEnvFiles.dir.set(state.Settings.RemEnvs)
	a.remEnvsState()
	a.remEnvFiles.clients.knownDown = func(id core.ID) bool { return a.RemEnvs.run != nil && a.reachKnownDown(id) }
	a.remEnvFiles.askedGit = func(remEnv core.ID) { a.post(func() { a.sayGitHooksLeftOut(remEnv) }) }
	a.remEnvFiles.token = func(host string) string {
		if host != gitcmd.LentHost {
			return ""
		}
		return a.currentToken()
	}
	a.World.Files = a.remEnvFiles
	a.Worktrees = worktree.Tool{Git: a.gitRepo, Files: a.World.Files, Swept: a.logSweep, Held: a.removals.held.has}
	if w.RecordKey != "" {
		gitdiff.SetRecordKey(recordKey(w.Files, w.RecordKey))
		gitdiff.SetRecordLedger(&recordLedger{fsys: w.Files, path: filepath.Join(filepath.Dir(w.RecordKey), "record-live.json")})
	}
	a.Notify.Describe = a.describeNotification
	a.Notify.Log = w.NotifyLog
	if hooks != nil {
		hooks.SetKey(a.keyFor)
		hooks.SetTyped(a.answerTyped)
		hooks.SetAnthropic(a.gatewayProxy)
		hooks.SetResponses(a.responsesProxy)
		hooks.SetConnect(a.agentConnect)
	}
	a.setupMCP()
	a.syncMCPSettings()
	a.publishForges()
	return a
}

func (a *App) SetWindowFocused(now time.Time, focused bool) {
	a.windowFocused = focused
	if focused {
		a.readOpenPRIfOld(now)
		a.PerfEvent(now, "window focused", "")
	} else {
		a.PerfEvent(now, "window lost focus", "")
	}
	a.Notify.Log.Record(notify.Entry{At: now, Event: "focus", Focused: focused, Active: a.activePlace()})
	if focused {
		a.readNotifyPermission(now)
	}
	a.apply(now, core.SetWindowFocused{Focused: focused})
	a.tickSecureInput(now)
	if focused {
		a.toastsInFront(now)
		a.lookAgainForConcierge(now)
		a.lookForWaitedSignIns(now)
		a.lookAgainForPrograms(now)
		a.lookForBentoCommand()
		a.checkWorktreeStamps(now)
		a.refreshLoadedChanges()
		a.readAllDirty(now)
		a.refreshLookedCompose()
		a.recheckAllFiles()
		a.lookAgainForSignIns()
		a.refreshDuePulls()
		a.forgetShown(now)
	}
}

func (a *App) forgetShown(now time.Time) {
	for _, ag := range a.State.Agents {
		if a.visible(ag) {
			a.Notify.Forget(now, ag.ID)
		}
	}
}

func (a *App) visible(ag core.Agent) bool {
	return ag.TabID != "" && a.State.ShownTab() == ag.TabID
}

func (a *App) announce(now time.Time, id core.ID) {
	ag, ok := a.State.Agent(id)
	if !ok {
		a.Notify.Forget(now, id)
		return
	}
	status := ag.Status
	if status == core.Working && (ag.Waiting.Kind == core.WaitQuestion || ag.Waiting.Kind == core.WaitPlan) {
		status = core.Blocked
	}
	visible := a.visible(ag)
	if a.State.WaitKindOf(&ag) == core.WaitHold && a.rangHold(ag) {
		return
	}
	if a.State.WaitKindOf(&ag) == core.WaitHold {
		status, visible = core.Blocked, false
	}
	if status == core.Done && a.State.WaitKindOf(&ag) == core.WaitCard {
		status = core.Working
	}
	a.Notify.Observe(ag.ID, status, visible, a.windowFocused, now)
}

func (a *App) agentToast(ev notify.Event) (notify.Toast, bool) {
	ag, ok := a.State.Agent(ev.Key)
	if !ok {
		return notify.Toast{}, false
	}
	t := notify.Toast{ID: string(ag.ID), Subtitle: toastName(ag.Name)}
	if title := a.tabTitle(ag.TabID); title != "" {
		t.Subtitle = title + " — " + t.Subtitle
	}
	sp, _ := a.State.Space(ag.SpaceID)
	where := sp.Name
	for _, wt := range sp.Worktrees {
		if wt.ID == ag.WorktreeID {
			where += " · " + wt.DisplayName()
		}
	}
	var detail string
	v, refused := a.State.RefusedTurn(&ag)
	switch {
	case ev.Kind != notify.Done && a.State.WaitKindOf(&ag) == core.WaitHold:
		if h, ok := a.State.HoldToastOf(ag.ID, a.clock()); ok {
			t.Title, detail = h.Title, h.Line
			t.Action = notify.ToastAction{ID: core.HoldToastAction, Title: h.Button}
		} else {
			t.Title, detail = "Held", ""
		}
	case ev.Kind == notify.Done && refused:
		t.Title, detail = "Needs you", oswords.Say(v.Says)
	case ev.Kind == notify.Done:
		t.Title, detail = "Finished", ag.LastReply
		switch ag.Verdict {
		case localcmd.VerdictAsks:
			t.Title, detail = "Asks you", ag.LeftLine
		case localcmd.VerdictFailed:
			t.Title = "Finished: reads as failed"
		case localcmd.VerdictPartial:
			t.Title = "Finished: reads as part done"
		}
	case ag.Waiting.Kind == core.WaitQuestion:
		t.Title, detail = "Asks a question", ag.Waiting.Detail
	case ag.Waiting.Kind == core.WaitPlan:
		t.Title, detail = "Plan ready", "Approve the plan"
		if ag.Waiting.Detail != "" {
			detail += fmt.Sprintf(": %q", ag.Waiting.Detail)
		}
	default:
		t.Title, detail = "Needs permission", ag.Waiting.Detail
		if detail == "" {
			detail = "Waiting for your approval"
		}
	}
	t.Body = where
	if detail != "" {
		t.Body += "\n" + detail
	}
	return t, true
}

func toastName(name string) string {
	if name == "" {
		return "Agent"
	}
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[size:]
}

const (
	SpanWorktrees    = "Worktrees"
	SpanAgents       = "Agents"
	SpanBeforeAgents = "Before the agents"
)

func (a *App) noteThisMac() {
	if home, err := a.Files.UserHomeDir(); err == nil {
		a.State.MacHome = home
	}
	a.State.LocalOS = cmp.Or(a.LocalOS, runtime.GOOS)
	a.readyHookTransport()
}

func (a *App) Start(ctx context.Context, now time.Time) {
	a.warmOwnApps()
	a.noteHelperBeta()
	a.findKept()
	a.noteKeptAtStart()
	a.restoreKept()
	a.renewalGate()
	a.publishForges()
	a.readGlabHosts()
	a.readGHHosts()
	a.loadDetectedHosts()
	a.applyConnectionReuse()
	a.noteThisMac()
	tracer := telemetry.Tracer(ctx, "bento/app")
	wctx, span := tracer.Start(ctx, SpanWorktrees, trace.WithAttributes(attribute.Int("spaces", len(a.State.Spaces))))
	for _, sp := range a.State.Spaces {
		_, s := tracer.Start(wctx, "Listing worktrees", trace.WithAttributes(telemetry.Detail(sp.Name), attribute.String("path", sp.Path)))
		a.importWorktrees(now, sp.ID, "")
		a.recordKnownRepos(sp)
		s.End()
	}
	span.End()
	a.afterWorktrees(now, func(_ string, f func()) { f() })
	actx, span := tracer.Start(ctx, SpanAgents)
	n := a.resumeAgents(now, func(paneID core.ID, detail string) {
		_, s := tracer.Start(actx, "Resuming agent", trace.WithAttributes(telemetry.Detail(detail)))
		if ag, ok := a.State.AgentForPane(paneID); ok && ag.Asleep {
			a.apply(now, core.WakeAgents{PaneIDs: []core.ID{paneID}})
		} else {
			a.startAgent(now, paneID, true)
		}
		s.End()
	})
	span.SetAttributes(attribute.Int("agents", n))
	span.End()
	a.remindMuted(now)
}

func (a *App) afterWorktrees(now time.Time, step func(name string, f func())) {
	step("Shell integration and migrations", func() {
		a.closeHistory()
		a.installShellIntegration()
		a.migrateAgentCommands(now)
		a.migrateMCPRules()
	})
	step("Space files", func() { a.fileSpaces(now) })
	step("Notices and usage", func() {
		a.apply(now, core.SayAgentsAskDefault{At: now})
		a.apply(now, core.RecordNewSpaceAgentMigrated{At: now})
		a.sayOldHooks()
		a.loadUsageRecord()
	})
	step("Back stack and placed files", func() {
		a.apply(now, core.ResumeNav{})
		a.checkAllPlacedFiles()
	})
	step("Sweeps", func() {
		a.sweepSandboxes()
		a.adoptKeptServices(now)
		a.closeLeftSignIns(now)
		a.lookAtRemovals()
		a.sayCutHooks()
		a.sayServerAsksCut()
		a.sweepKept()
	})
	step("Restarted processes", func() {
		a.cardsAnnouncedBefore()
		a.sweepMoveLeftovers()
		a.finishSetAsides()
		a.apply(now, core.AgentsRestarted{})
		a.rebuildHoldGates()
		a.apply(now, core.ShellsRestarted{})
		a.apply(now, core.RollLagging{})
		if v, ok := a.State.RollingAt(""); ok && v.Major() {
			a.apply(now, core.RestartLaggingNow{})
		}
		a.afterRestart(now)
	})
}

func (a *App) resumeAgents(now time.Time, resume func(paneID core.ID, detail string)) int {
	n := 0
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					detail := sp.Name + " · " + wt.Branch + " · " + t.Title
					if p.Kind == core.PaneShell && p.AgentID != "" {
						if p.SessionID == "" {
							a.apply(now, core.DetachAgent{PaneID: p.ID})
							continue
						}
						n++
						if a.HistoryDir != "" {
							_ = a.Files.Remove(a.historyFile(p.ID))
						}
						a.apply(now, core.PromotePane{PaneID: p.ID})
						continue
					}
					if p.Kind != core.PaneAgent {
						continue
					}
					n++
					resume(p.ID, detail)
				}
			}
		}
	}
	return n
}

func (a *App) importWorktrees(now time.Time, spaceID core.ID, selectBranch string) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" || sp.NoGit {
		return
	}
	dir := expandHome(a.Files, sp.Path)
	list, err := a.Worktrees.List(dir)
	if err != nil {
		return
	}
	if places := a.placesOf(sp); len(places) > 0 {
		a.noteListed(spaceID, places[:1])
	}
	a.reconcileWorktrees(now, spaceID, list, selectBranch)
}

func (a *App) reconcileWorktrees(now time.Time, spaceID core.ID, list []worktree.Info, selectBranch string) {
	found := make([]core.WorktreeInfo, 0, len(list))
	for _, w := range list {
		found = append(found, core.WorktreeInfo{Branch: w.Branch, Path: w.Path, Main: w.Main})
	}
	a.apply(now, core.ImportWorktrees{SpaceID: spaceID, Found: found, Select: selectBranch})
}

func (a *App) refreshWorktrees(spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" {
		return
	}
	var places []listPlace
	for _, p := range a.placesOf(sp) {
		if reached(a.Files, p.checkouts[0]) {
			places = append(places, p)
		}
	}
	finish := a.startBusy(core.RefreshWorktrees{SpaceID: spaceID})
	left, failed := len(places), false
	for _, p := range places {
		a.background(func() {
			got := a.listSpace([]listPlace{p})
			a.post(func() {
				left--
				failed = failed || got.err != nil
				if left == 0 {
					finish(failed)
				}
				sp, ok := a.State.Space(spaceID)
				if !ok {
					return
				}
				now := a.now()
				if got.err != nil {
					n := core.Notice{}
					gitFailed(&n, "Could not refresh the worktrees of "+sp.Name, "", got.err)
					a.apply(now, core.AddNotice{Notice: n})
					return
				}
				a.noteListed(spaceID, got.places)
				if len(got.found) > 0 || len(got.listed) > 0 {
					a.apply(now, core.ImportWorktrees{SpaceID: spaceID, Found: got.found, Listed: got.listed, By: core.ImportByHand})
				}
			})
		})
	}
	if left == 0 {
		finish(false)
	}
}

func (a *App) openCreatedWorktree(spaceID core.ID, branch string, done func()) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" {
		done()
		return
	}
	dir := expandHome(a.Files, sp.Path)
	tool := a.Worktrees
	a.background(func() {
		var found []core.WorktreeInfo
		created, err := tool.Find(dir, branch)
		if err != nil {
			list, _ := tool.List(dir)
			for _, w := range list {
				found = append(found, core.WorktreeInfo{Branch: w.Branch, Path: w.Path, Main: w.Main})
			}
		}
		a.post(func() {
			defer done()
			sp, ok := a.State.Space(spaceID)
			if !ok {
				return
			}
			if err == nil {
				for i, wt := range sp.Worktrees {
					if wt.Path != created.Path {
						found = append(found, core.WorktreeInfo{Branch: wt.Branch, Path: wt.Path, Main: i == 0})
					}
				}
				found = append(found, core.WorktreeInfo{Branch: created.Branch, Path: created.Path})
			}
			a.apply(a.now(), core.ImportWorktrees{SpaceID: spaceID, Found: found, Select: branch})
		})
	})
}

func (a *App) openTask(now time.Time, worktreeID core.ID, title, command string, then func(now time.Time)) core.ID {
	return a.openTaskOr(now, worktreeID, title, command, then, nil)
}

func (a *App) openTaskOr(now time.Time, worktreeID core.ID, title, command string, then, failed func(now time.Time)) core.ID {
	return a.openTaskHeld(now, worktreeID, title, command, func(now time.Time, closeTab func()) {
		then(now)
		closeTab()
	}, failed)
}

func (a *App) openTaskHeld(now time.Time, worktreeID core.ID, title, command string, then func(now time.Time, closeTab func()), failed func(now time.Time)) core.ID {
	return a.openTaskTab(now, core.NewTab{WorktreeID: worktreeID, Kind: core.PaneTask, Title: title, Command: command}, then, failed)
}

func (a *App) openTaskTab(now time.Time, tab core.NewTab, then func(now time.Time, closeTab func()), failed func(now time.Time)) core.ID {
	if failed == nil {
		failed = func(time.Time) {}
	}
	events, err := core.ApplyAt(a.State, tab, now)
	if err != nil {
		failed(now)
		return ""
	}
	var opened core.TabOpened
	for _, ev := range events {
		if o, ok := ev.(core.TabOpened); ok && o.Kind == core.PaneTask {
			opened = o
		}
	}
	a.handle(now, events)
	if opened.PaneID == "" {
		failed(now)
		return ""
	}
	a.tasks[opened.PaneID] = func(now time.Time, code int) {
		if code != 0 {
			failed(now)
			return
		}
		then(now, func() { a.apply(a.now(), core.CloseTab{ID: opened.ID}) })
	}
	return opened.PaneID
}

func (a *App) onTaskFailure(id core.ID, f func(code int)) {
	then, ok := a.tasks[id]
	if !ok {
		return
	}
	a.tasks[id] = func(now time.Time, code int) {
		then(now, code)
		if code != 0 {
			f(code)
		}
	}
}

func (a *App) startTask(now time.Time, paneID core.ID) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneTask {
		return
	}
	a.startCommand(now, paneID)
}

func (a *App) startCommand(now time.Time, paneID core.ID) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	env := append(gitcmd.UserEnvHooks(a.taskHooksOf(sp, dir)), core.NoTrackEnv(a.State.Settings.AskNotToTrack)...)
	if s := a.startCommandIn(paneID, dir, p.Command, env); s != nil {
		a.sessions.get(paneID).started = now
	}
}

func (a *App) Terminal(paneID core.ID) agents.Terminal {
	if paneID == core.CallerConcierge {
		return a.conciergeTerminal()
	}
	if paneID == core.SignInTermID {
		if r := a.signIn; r != nil && r.session != nil {
			return r.session
		}
		return nil
	}
	a.sawPane(paneID)
	if s, ok := a.sessions.lookup(paneID); ok {
		return s.terminal()
	}
	if st, ok := a.still(paneID); ok {
		return st
	}
	paneSp, wt, p, ok := a.State.Pane(paneID)
	if !ok {
		if wp, in := a.anyPane(paneID); in && a.State.InTerminalWindow(paneID) {
			return a.terminalWindowShell(paneID, wp)
		}
	}
	if ok && waitsForRetry(p) {
		return nil
	}
	if ok && p.Kind == core.PaneShell && wt.RemEnv != "" {
		if a.remEnvsState().shellStopped[paneID] {
			return nil
		}
		s := a.startRemEnvShell(paneID, wt, p)
		if s == nil {
			return nil
		}
		a.sessions.put(paneID, &session{term: s, started: a.now(), front: a.remEnvShellFront(paneID), there: a.remEnvShellCwd(paneID, wt.RemEnv, p.InSandbox)})
		return s
	}
	if a.StartTerminal == nil {
		return nil
	}
	if ok && p.Kind == core.PaneLogs {
		if s := a.startLogs(paneID, wt, p); s != nil {
			return s
		}
		return nil
	}
	if !ok || p.Kind != core.PaneShell {
		return nil
	}
	if p.InSandbox {
		if p.HelperTerm != "" && a.Helper != nil {
			if s := a.reattachKeptShell(a.now(), paneID, p); s != nil {
				return s
			}
			return nil
		}
		if !a.sbx.starting[paneID] {
			if a.sbx.starting == nil {
				a.sbx.starting = map[core.ID]bool{}
			}
			a.sbx.starting[paneID] = true
			a.startSandboxedShell(paneID)
		}
		return nil
	}
	noTrack := a.State.Settings.AskNotToTrack
	env := append([]string{"BENTO_PANE_ID=" + string(paneID)}, core.NoTrackEnv(noTrack)...)
	env = append(env, a.ExtraEnv...)
	if p.HelperTerm != "" && a.Helper != nil && a.helperRun.silent.Load() {
		return nil
	}
	takes, why := a.helperTakesWhy(sandbox.KindShell, "", "", false, core.Sandbox{})
	inHelper := a.keepsRunning() && !a.helperRun.silent.Load() && takes || a.Helper != nil && p.HelperTerm != ""
	if !inHelper {
		a.noteInBento(paneID, a.inBentoWhy(paneID, takes, why))
	}
	var kept []byte
	rebase := ""
	if a.hooks != nil {
		url := ""
		if inHelper {
			tok, had := a.hooks.TokensOf(paneID)
			if !had || p.HelperTerm == "" {
				tok = a.hooks.Issue(paneID, a.typedTools(paneSp, core.Sandbox{}))
			}
			kept = a.keptRecord(paneID, tok)
			url, rebase = tok.HookURL(a.hooks.Base()), a.hooks.Base()
		} else {
			url = a.hooks.Register(paneID)
		}
		l := agent.Launch{Files: a.Files, HookURL: url, Hooks: a.hookTransport(), UserSettings: a.UserSettings, NoTrack: noTrack}
		env = append(env, "BENTO_HOOK_URL="+url, "BENTO_CLAUDE_SETTINGS="+l.Settings(), "BENTO_CODEX_ARGS="+l.CodexArgs())
		env = append(env, a.typedEnv(a.ShellIntegrationDir, a.TypedHelper)...)
	}
	cols, rows := a.startSize(paneID)
	opts := term.Options{Dir: shellStartDir(a.Files, wt.Path, p), Cols: cols, Rows: rows, Env: env, OnOutput: a.OnOutput, Preload: a.loadHistory(paneID)}
	if st, ok := a.shellIntegration(); ok {
		opts.Command, opts.Args = a.shellPath(), st.Args
		opts.Env = append(opts.Env, st.Env...)
	}
	if inHelper {
		if opts.Environ == nil {
			opts.Environ = a.Files.Environ()
		}
		s := a.startHelperShell(paneID, p, opts, kept, rebase)
		if s == nil {
			return nil
		}
		if p.HelperTerm == "" {
			a.noteStartedLater(paneID)
		}
		sess := &session{term: s, started: a.now(), there: a.helperShellDir(paneID)}
		if p.HelperTerm != "" && p.KeptCmd != nil {
			kept := *p.KeptCmd
			sess.keptCmd = &kept
		}
		a.sessions.put(paneID, sess)
		return s
	}
	s, err := a.StartTerminal(opts)
	if err != nil {
		a.lookDidntStart(paneID, err)
		return nil
	}
	a.noteStartedLater(paneID)
	a.sessions.put(paneID, &session{term: s, started: a.now()})
	return s
}

func (a *App) startLogs(paneID core.ID, wt core.Worktree, p core.Pane) *term.Session {
	root := expandHome(a.Files, wt.Path)
	return a.startCommandIn(paneID, root, a.logsCommand(root, p), core.NoTrackEnv(a.State.Settings.AskNotToTrack))
}

func (a *App) historyFile(paneID core.ID) string {
	return filepath.Join(a.HistoryDir, string(paneID)+".vt")
}

func (a *App) loadHistory(paneID core.ID) []byte {
	if a.HistoryDir == "" {
		return nil
	}
	b, err := a.Files.ReadFile(a.historyFile(paneID))
	if err != nil {
		return nil
	}
	_ = a.Files.Remove(a.historyFile(paneID))
	b = []byte(strings.TrimRight(string(b), "\n"))
	return append(b, []byte("\r\n\x1b[2m── previous session ──\x1b[0m\r\n")...)
}

func (a *App) saveHistory(paneID core.ID, s *session) {
	if a.HistoryDir == "" || s.agent {
		return
	}
	p, ok := a.anyPane(paneID)
	if !ok || p.Kind != core.PaneShell {
		return
	}
	text := strings.TrimSpace(s.term.History())
	if text == "" {
		return
	}
	if err := a.Files.MkdirAll(a.HistoryDir, historyDirMode); err != nil {
		return
	}
	_ = a.Files.WriteFile(a.historyFile(paneID), []byte(text), historyFileMode)
}

func (a *App) stopAgentProcess(paneID core.ID) (gone func()) {
	says := a.stopAgentProcessSays(paneID)
	return func() { _ = says() }
}

func (a *App) nextStopGen(paneID core.ID) {
	if a.stopGen == nil {
		a.stopGen = map[core.ID]int{}
	}
	a.stopGen[paneID]++
}

func (a *App) stopAgentProcessSays(paneID core.ID) (gone func() error) {
	a.nextStopGen(paneID)
	waits := []func(){a.cancelCodexStart(paneID)}
	closed := func() {}
	if old, ok := a.sessions.lookup(paneID); ok {
		waits = append(waits, a.releaseCodex(old))
		_, closed = a.closeSession(paneID)
		waits = append(waits, closed)
		waits = append(waits, a.endHelperAgent(paneID))
	}
	waits = append(waits, a.closeRemEnvPaneTerm(paneID))
	container := a.closeSandboxedSays(paneID, closed)
	return func() error {
		for _, w := range waits {
			w()
		}
		return container()
	}
}

type forkSeen struct{ own, from bool }

func (a *App) forkTranscripts(pane core.ID, kind core.AgentKind, own, from string) (forkSeen, bool) {
	if seen, ok := a.forksSeen[pane]; ok {
		delete(a.forksSeen, pane)
		return seen, true
	}
	exists := a.SessionExists
	if exists == nil {
		exists = func(k core.AgentKind, id string) bool { return agent.SessionExistsFor(a.Files, k, id) }
	}
	a.background(func() {
		seen := forkSeen{own: exists(kind, own), from: exists(kind, from)}
		a.post(func() {
			if _, _, _, ok := a.State.Pane(pane); !ok {
				return
			}
			if a.forksSeen == nil {
				a.forksSeen = map[core.ID]forkSeen{}
			}
			a.forksSeen[pane] = seen
			a.startAgent(a.now(), pane, false)
		})
	})
	return forkSeen{}, false
}

func (a *App) startGated(paneID core.ID) bool {
	if a.leftAsleep(paneID) {
		return true
	}
	signIn := a.signInRefused(paneID)
	if a.State.StartRefused(paneID) == "" && signIn == "" {
		return false
	}
	if signIn != "" {
		a.abandonStart(paneID, signIn)
		a.endStart(a.now(), paneID)
	}
	a.unqueue(paneID)
	return true
}

func (a *App) startAgent(now time.Time, paneID core.ID, resume bool) {
	if a.startGated(paneID) {
		return
	}
	if sp, wt, p, ok := a.State.Pane(paneID); ok && p.Kind == core.PaneAgent && wt.RemEnv != "" {
		if p.Sandbox.Phase == core.PhaseNeedsGrant {
			a.apply(now, core.SetPaneSandbox{PaneID: paneID})
		}
		a.unqueue(paneID)
		_, running := a.sessions.lookup(paneID)
		attach := p.JoinedFrom != "" || p.RemEnvTerm != "" && !running
		kind := a.remEnvAgentKind(paneID, resume)
		if attach {
			kind = a.remEnvRanKind(paneID)
		}
		if !attach && a.stopsForFile(now, paneID, sp.ID) {
			a.nextStopGen(paneID)
			return
		}
		if !attach {
			a.noteStartWhileAsked(wt.RemEnv, paneID)
		}
		h, remote, why := a.remEnvStartable(wt)
		if why != "" {
			a.remEnvRefused(now, paneID, errors.New(why), false)
			return
		}
		if p.JoinedFrom != "" {
			a.joinRemEnvAgent(now, paneID, h, p, kind)
			return
		}
		if attach {
			a.beginAttach(now, paneID, core.StepAttachingServer)
		}
		if !attach {
			if a.startHolds(now, sp, p, resume, true) {
				return
			}
			if !a.fileGate(now, paneID, sp) {
				a.remEnvRefused(now, paneID, errors.New(a.paneStartError(paneID)), true)
				return
			}
			a.nameAgent(now, p, kind)
			if acc, ok := a.startsOn(paneID, kind, resume); ok {
				gen := a.stopGen[paneID]
				again := func() {
					if _, _, _, alive := a.State.Pane(paneID); alive && a.stopGen[paneID] == gen {
						a.startAgent(a.now(), paneID, resume)
					}
				}
				if !a.awaitSignIn(now, paneID, acc, kind, again, nil) {
					return
				}
				a.signInUsed(paneID)
			}
		}
		if kind == core.AgentOpencode {
			a.startRemEnvOpencode(now, paneID, wt, p, h, remote, resume)
			return
		}
		var own []string
		if !attach {
			var err error
			if own, err = a.remEnvOwnWords(paneID, h, kind, resume); err != nil {
				a.remEnvRefused(now, paneID, err, false)
				return
			}
		}
		if !kind.BuiltIn() {
			a.startRemEnvOwnType(now, paneID, wt, p, h, remote, kind, own, resume)
			return
		}
		a.startRemEnvAgent(now, paneID, wt, p, h, remote, kind, own, resume)
		return
	}
	if a.agentRunner() == nil {
		return
	}
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneAgent {
		return
	}
	if _, live := a.sessions.lookup(paneID); !live && p.HelperTerm != "" && a.Helper != nil {
		a.unqueue(paneID)
		if a.helperRun.silent.Load() {
			a.quietKept(now, paneID)
			return
		}
		if p.StartError != "" {
			a.apply(now, core.SetPaneStart{PaneID: paneID, At: now, Attach: true})
		}
		a.beginAttach(now, paneID, core.StepAttaching)
		a.reattachHelperAgent(now, paneID)
		a.reclaimKeptContainer(paneID)
		return
	}
	if !a.helperRelayReady(now, paneID, resume) {
		return
	}
	if a.stopsForFile(now, paneID, sp.ID) {
		return
	}
	if a.startHolds(now, sp, p, resume, false) {
		return
	}
	if resume && a.keptFor(sp, wt, paneID) {
		resume = false
	}
	a.beginStart(now, paneID, resume)
	a.stopAgentProcess(paneID)
	a.apply(now, core.SetPaneStartedIn{PaneID: paneID})
	if !a.fileGate(now, paneID, sp) {
		return
	}
	sp, _ = a.State.Space(sp.ID)
	var ps core.PaneSandbox
	if a.paneSandbox(sp, p).On() {
		command := p.AgentPick
		if command == "" {
			if cfg, err := a.paneAgentConfig(sp, p, resume); err == nil {
				command = cfg.Command
			}
		}
		if kind, t := a.State.AgentTypeOf(command), a.paneSandbox(sp, p).Type; !core.AgentRunsIn(kind.Name(), t) {
			err := notInSandbox(errors.New(a.State.NotInSandbox(a.State.AgentTypeName(kind), kind.Name(), t)))
			a.apply(now, startFailed(paneID, err))
			a.agentStartFailed(paneID, err)
			return
		}
		if ag, ok := a.State.AgentForPane(paneID); ok {
			a.apply(now, core.SetAgentName{AgentID: ag.ID, Name: a.State.AgentTypeOf(command).Name()})
		}
	}
	if a.paneSandbox(sp, p).On() {
		if !a.sbx.once[paneID] {
			a.startSandboxed(now, paneID, sandbox.KindAgent, resume)
			return
		}
		delete(a.sbx.once, paneID)
		ps.Unsandboxed = true
	} else if sp.Sandbox.On() {
		ps.Unsandboxed = true
	}
	cfg, err := a.paneAgentConfig(sp, p, resume)
	if err == nil {
		cfg.Command = a.paneProgram(p, cfg.Command)
	}
	if err == nil {
		ps.SkipsPermissions = agent.SkipsPermissions(cfg.Command)
	}
	a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: ps})
	var rel, dir string
	if err == nil {
		rel, dir, err = startDir(a.Files, dirOrHome(a.Files, wt.Path), p, cfg, resume)
	}
	if err != nil {
		a.apply(now, startFailed(paneID, err))
		a.agentStartFailed(paneID, err)
		return
	}
	kind := a.State.AgentTypeOf(cfg.Command)
	cfg.Command = core.OwnTypeCommand(cfg.Command)
	a.nameAgent(now, p, kind)
	controlled := a.controlled(kind, cfg.Command)
	exists := a.SessionExists
	if exists == nil {
		exists = func(k core.AgentKind, id string) bool { return agent.SessionExistsFor(a.Files, k, id) }
	}
	fork := ""
	if p.Fork != nil && !p.Saved {
		fork, resume = p.Fork.Session, false
		if !controlled && (agent.IsClaudeCommand(cfg.Command) || agent.IsBareCodex(cfg.Command)) {
			seen, known := a.forkTranscripts(paneID, kind, p.SessionID, fork)
			if !known {
				return
			}
			switch {
			case seen.own:
				fork, resume = "", true
			case !seen.from:
				gone := errors.New("Can't resume " + kind.Name() + " conversation " + fork + ": transcript not found on this Mac")
				a.apply(now, core.SetPaneStart{PaneID: paneID, Error: gone.Error(), Conversation: true})
				a.agentStartFailed(paneID, gone)
				return
			}
		}
	}
	plan := agentPlan{sp: sp, wt: wt, p: p, cfg: cfg, kind: kind, rel: rel, dir: dir, fork: fork, resume: resume, controlled: controlled}
	if !resume || controlled || !(agent.IsClaudeCommand(cfg.Command) || agent.IsBareCodex(cfg.Command)) {
		exists = nil
	}
	a.launchAfterRead(paneID, plan, exists)
}

type agentPlan struct {
	sp             core.Space
	wt             core.Worktree
	p              core.Pane
	cfg            spaceconfig.Agent
	kind           core.AgentKind
	rel, dir, fork string
	resume         bool
	controlled     bool
	ahead          *launchAhead
}

type launchAhead struct {
	claude     string
	codex      string
	statusLine string
	theme      string
	dir, root  string
	repo       claudeFiles
	own        []mcp.File
	ownOK      bool
}

func (a *App) readLaunchAhead(plan agentPlan) *launchAhead {
	r := &launchAhead{dir: plan.dir, root: dirOrHome(a.Files, plan.wt.Path)}
	switch plan.kind {
	case core.AgentClaude:
		r.claude = agent.ResolveClaude(a.Files)
	case core.AgentCodex:
		r.codex = agent.ResolveCodex(a.Files)
	}
	settings := agent.Launch{Files: a.Files, UserSettings: a.UserSettings}
	r.statusLine, r.theme = settings.ReadStatusLine(), settings.ReadTheme()
	mcpRead := a.readMCPAhead(plan.kind, plan.dir, plan.wt.Path)
	r.root, r.repo, r.own, r.ownOK = mcpRead.root, mcpRead.repo, mcpRead.own, mcpRead.ownOK
	return r
}

func (a *App) readMCPAhead(kind core.AgentKind, dir, wtPath string) *launchAhead {
	r := &launchAhead{dir: dir, root: dirOrHome(a.Files, wtPath)}
	r.repo = readMCPJSON(a.Files, r.dir, r.root, a.UserSettings)
	r.own, r.ownOK = agent.OwnProjectMCPFiles(kind, a.Files, r.dir)
	return r
}

func (a *App) launchAfterRead(paneID core.ID, plan agentPlan, exists func(core.AgentKind, string) bool) {
	gen := a.stopGen[paneID]
	kind, id := plan.kind, plan.p.SessionID
	if a.launchReading == nil {
		a.launchReading = map[core.ID]bool{}
	}
	a.launchReading[paneID] = true
	a.background(func() {
		found := exists == nil || exists(kind, id)
		plan.ahead = a.readLaunchAhead(plan)
		a.post(func() {
			delete(a.launchReading, paneID)
			if a.stopGen[paneID] != gen || a.sessions.get(paneID) != nil {
				return
			}
			if _, _, _, ok := a.State.Pane(paneID); !ok {
				return
			}
			now := a.now()
			if !found {
				if a.State.ConversationSaved(paneID) {
					gone := conversationGone(paneID, kind, "has no transcript on this Mac, so it can't be resumed")
					a.apply(now, gone)
					a.agentStartFailed(paneID, errors.New(gone.Error))
					return
				}
				plan.resume = false
			}
			a.launchAgent(now, paneID, plan)
		})
	})
}

func (a *App) launchAgent(now time.Time, paneID core.ID, plan agentPlan) {
	if a.startGated(paneID) {
		return
	}
	sp, wt, p, cfg, kind := plan.sp, plan.wt, plan.p, plan.cfg, plan.kind
	rel, dir, fork, resume, controlled := plan.rel, plan.dir, plan.fork, plan.resume, plan.controlled
	at := sandbox.Place{}
	words, noAsking := agentWords(sp.Sandbox, at, kind, cfg.Command, "")
	a.recordStart(paneID, at, noAsking)
	l := agent.Launch{Files: a.Files, AgentKind: kind, Command: words, NoAsking: noAsking, SessionID: p.SessionID, Resume: resume, ForkFrom: fork, PaneID: paneID, Dir: dir, UserSettings: a.UserSettings, Shell: a.Shell, Hooks: a.hookTransport()}
	l.MustResume = a.mustResume(paneID, resume)
	if plan.ahead != nil {
		l.ClaudeProgram, l.CodexProgram = plan.ahead.claude, plan.ahead.codex
		l.StatusLine, l.Theme = &plan.ahead.statusLine, &plan.ahead.theme
	}
	if kind == core.AgentCodex {
		l.SettingsTimes = a.codexSettingsTimes()
	}
	l.Effort, l.EffortFrom = paneEffort(p, cfg)
	l.Model = p.Model
	l.FallbackModels = a.opencodeFallbackModels(paneID)
	l.SignInsFirst = a.opencodeSignInsFirst(paneID)
	l.NoTrack = a.State.Settings.AskNotToTrack
	asked := l.Effort
	effort, known := a.claudeEffort(paneID, resume, cfg.Command, l.Effort)
	if !known {
		return
	}
	if effort != l.Effort {
		l.Effort, l.EffortFrom = effort, ""
	}
	noEffort := ""
	if asked != "" && effort == "" {
		noEffort = asked
	}
	var home string
	if acc, ok := a.startsOn(paneID, kind, resume); ok {
		gen := a.stopGen[paneID]
		again := func() {
			if _, _, _, alive := a.State.Pane(paneID); alive && a.stopGen[paneID] == gen && a.sessions.get(paneID) == nil {
				a.launchAfterRead(paneID, plan, nil)
			}
		}
		if !a.awaitSignIn(now, paneID, acc, kind, again, nil) {
			return
		}
		h, ready, err := a.planHome(paneID, acc, kind, again)
		if !ready {
			return
		}
		if err != nil {
			a.apply(now, startFailed(paneID, err))
			a.agentStartFailed(paneID, err)
			return
		}
		home = h
	}
	l.Key, _ = a.registerStart(paneID, sp, startRegs{kind: a.State.AgentTypeOf(cfg.Command), resume: resume})
	if home != "" {
		l.Key.Env = append(l.Key.Env, "CLAUDE_CONFIG_DIR="+home)
	}
	pending, fromConcierge := pendingWorktree{}, false
	if !resume {
		pending, fromConcierge = a.pendingWorktreeFor(sp, wt, paneID)
		l.PermissionMode = pending.mode
	}
	helperBase := ""
	takes, why := a.helperTakesWhy(sandbox.KindAgent, kind, cfg.Command, controlled, core.Sandbox{})
	if takes && !a.startsInBento(paneID) {
		helperBase = a.helperBase()
	}
	keptCodex := controlled && a.keepsCodex(kind, cfg.Command) && helperBase != ""
	keptServer := controlled && !keptCodex && a.serverInHelper(kind, cfg.Command) && helperBase != ""
	route := codexRouteOf(kind, codexWhere{controlled: controlled, helper: keptCodex})
	if helperBase == "" {
		a.noteInBento(paneID, a.inBentoWhy(paneID, takes, why))
	} else {
		a.noteInBento(paneID, "")
	}
	var tok agent.Tokens
	if a.hooks != nil {
		tools := a.agentsGetTools(sp.Sandbox)
		tok = a.hooks.Issue(paneID, tools)
		base := cmp.Or(helperBase, a.hooks.Base())
		l.HookURL = tok.HookURL(base)
		if a.State.Settings.Channels {
			l.Channel = a.ChannelBinary
		}
		if tools {
			l.ToolsURL = tok.ToolsURL(base)
			l.MCPConfig = concierge.Config(l.ToolsURL)
		}
	}
	l.ManagedMCP = a.managedMCPOn()
	a.startMCP(&l, paneID, sp, wt, kind, dir, route, plan.ahead)
	if a.hooks != nil && agent.ControllerPublishesHooks(kind) {
		l.DecidePermission = a.hooks.DecidePermission
		l.Instructions = a.opencodeInstructions(paneID)
	}
	native := l
	if keptCodex {
		l = a.keptCodexLaunch(l)
	} else if keptServer {
		a.startKeptServer(now, paneID, l, keptServerStart{tok: tok, rel: rel, resume: resume, noEffort: noEffort, sessionID: p.SessionID, fromConcierge: fromConcierge, pending: pending})
		return
	} else if a.startControlledPane(now, paneID, l, rel, resume, func() {
		if fromConcierge {
			a.handOver(a.now(), paneID, pending)
		}
	}) {
		return
	}
	if helperBase != "" {
		l.ArgsDir = a.keptArgsDir(paneID)
	}
	resolved := l.Resolve(agent.Provenance{Command: core.CommandFromAgents})
	if keptCodex {
		a.setPaneCommand(paneID, agent.ExplainKept(native, resolved.Invocation), false)
	} else {
		a.setPaneCommand(paneID, agent.Explain(resolved.Invocation), resolved.Invocation.Wrapped)
	}
	if helperBase != "" {
		a.helperRun.setServer(paneID, "")
		a.startHelperAgent(now, paneID, l, tok, rel, resume, noEffort, p.SessionID, fromConcierge, pending)
		return
	}
	cols, rows := a.startSize(paneID)
	st := agents.Start{Pane: paneID, Kind: kind, Launch: l, Cols: cols, Rows: rows}
	a.stillInto(paneID, &st)
	run, err := a.agentRunner().Start(context.Background(), st)
	if err != nil {
		why := kind.Display() + " didn't start: " + said.Of(err) + "."
		if term.IsMissingProgram(err) {
			why = a.notInstalledWords(paneID, kind)
			err = notInstalled(err)
		}
		a.apply(now, core.SetPaneStart{PaneID: paneID, Error: why, At: now})
		a.agentStartFailed(paneID, err)
		return
	}
	a.apply(now, core.SetPaneStart{PaneID: paneID, Dir: rel, At: now, ManagedMCP: l.MCPLeftOut(), NoEffort: noEffort})
	a.noteStarted(now, paneID)
	sess := &session{run: run, agent: true, resume: resume, started: now}
	a.sessions.put(paneID, sess)
	a.claudeStarting(now, paneID, resume, p.SessionID)
	if fromConcierge {
		a.handOver(now, paneID, pending)
	}
}

func (a *App) holdsCommand(now time.Time, sp core.Space, p core.Pane, resume, contained bool) bool {
	read := a.readAheadFor(p.ID, sp)
	held := ""
	if sp.UnseenCommand != "" && p.AgentPick == "" && !a.scriptAllowed(sp, core.Script{Kind: core.ScriptAgent, Key: "agent.command", Text: sp.UnseenCommand}) {
		if cfg, err := a.agentConfig(sp); err == nil && strings.TrimSpace(cfg.Command) == sp.UnseenCommand {
			held = sp.UnseenCommand
		}
	}
	if held == "" && p.AgentPick == "" && (contained || a.paneSandbox(sp, p).On()) {
		if a.loadSpaceFileFrom(now, sp.ID, read) == nil {
			sp, _ = a.State.Space(sp.ID)
		}
	}
	once := ""
	if p.AgentPick == "" {
		once = strings.TrimSpace(a.heldOnce[p.ID])
		delete(a.heldOnce, p.ID)
	}
	if held == "" && p.AgentPick == "" && !contained && !a.paneSandbox(sp, p).On() {
		if sc := scriptOfKind(scriptsIn(a.Files, sp, read), core.ScriptAgent); sc.Text != "" && !a.scriptAllowed(sp, sc) && once != strings.TrimSpace(sc.Text) {
			held = sc.Text
		}
	}
	from, in := "", ""
	if held == "" && p.AgentPick == "" {
		a.withConfigAhead(sp.Path, read.configNow(expandPath(a.Files, sp.Path)), func() {
			if cmd := a.tomlCommand(sp); cmd != "" && !a.scriptAllowed(sp, tomlScript(cmd)) && once != cmd {
				held, from, in = cmd, a.tomlCommandFrom(sp), a.heldCommandIn(sp, p, contained)
			}
		})
	}
	if held != p.HeldCommand || from != p.HeldFrom || in != p.HeldIn {
		a.apply(now, core.HoldPaneStart{PaneID: p.ID, Command: held, From: from, In: in})
	}
	if held != "" {
		a.pendingHeld(sp, p.ID, "choose its command")
	}
	return held != ""
}

func (a *App) pendingHeld(sp core.Space, paneID core.ID, waits string) {
	_, wt, _, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	key := string(sp.ID) + "\x00" + wt.Branch
	pw, ok := a.conc.worktrees[key]
	if !ok || pw.held == nil {
		return
	}
	held := pw.held
	pw.held, pw.done = nil, func(error) {}
	a.pendTask(key, pw)
	if pw.prompt != "" {
		a.apply(a.now(), core.KeepFirstPrompt{PaneID: paneID, Prompt: core.FirstPrompt{Text: pw.prompt, Images: pw.images}})
	}
	held(paneID, waits)
}

func (a *App) handOver(now time.Time, paneID core.ID, pw pendingWorktree) {
	ag, ok := a.State.AgentForPane(paneID)
	if !ok {
		pw.done(errors.New("the new worktree has no agent"))
		return
	}
	if err := a.Dispatch(now, core.QueuePrompt{AgentID: ag.ID, Text: pw.prompt, Images: pw.images, At: now}); err != nil {
		pw.done(err)
		return
	}
	a.apply(now, core.FirstPromptGiven{PaneID: paneID})
	if title := strings.TrimSpace(pw.title); title != "" {
		a.apply(now, core.RenameTab{ID: ag.TabID, Title: title})
	}
	pw.done(nil)
}

func relInside(root, file string) (string, bool) {
	if rel, err := filepath.Rel(root, file); err == nil && !strings.HasPrefix(rel, "..") {
		return rel, true
	}
	return "", false
}

func relInsideResolved(fsys files.FS, root, file string) (string, bool) {
	realRoot, err := fsys.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	realFile := file
	if r, err := fsys.EvalSymlinks(file); err == nil {
		realFile = r
	} else if r, err := fsys.EvalSymlinks(filepath.Dir(file)); err == nil {
		realFile = filepath.Join(r, filepath.Base(file))
	}
	if rel, err := filepath.Rel(realRoot, realFile); err == nil && !strings.HasPrefix(rel, "..") {
		return rel, true
	}
	return "", false
}

func expandHome(fsys files.FS, p string) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	if p == "" {
		return home
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

func dirOrHome(fsys files.FS, p string) string {
	p = expandHome(fsys, p)
	if st, err := fsys.Stat(p); err != nil || !st.IsDir() {
		home, _ := fsys.UserHomeDir()
		return home
	}
	return p
}

func sandboxSettingsRoot(fsys files.FS, wtPath string) string {
	if p := expandPath(fsys, wtPath); filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return "."
}

func (a *App) closeOrphans() {
	for id := range a.codexStarts {
		if id == core.CallerConcierge {
			continue
		}
		if _, _, _, ok := a.State.Pane(id); !ok {
			a.cancelCodexStart(id)
		}
	}
	parked := a.State.ParkedPanes()
	for id := range a.sbx.containers {
		if _, _, _, ok := a.State.Pane(id); !ok && !parked[id] {
			a.closeSandboxedAfter(id, a.closeHelperPaneTerm(id))
		}
	}
	for id := range a.sbx.starting {
		if _, _, _, ok := a.State.Pane(id); !ok {
			delete(a.sbx.starting, id)
		}
	}
	for id, s := range a.sessions.each() {
		if _, ok := a.anyPane(id); ok {
			continue
		}
		if parked[id] {
			a.parkSession(id)
			continue
		}
		a.endSession(id, s)
	}
	for id, s := range a.parked {
		if _, ok := a.anyPane(id); !ok && !parked[id] {
			delete(a.parked, id)
			a.closeSandboxedAfter(id, a.closeHelperPaneTerm(id))
			a.endSession(id, s)
		}
	}
	for id := range a.remEnvsState().paneTerms {
		if _, ok := a.anyPane(id); ok || parked[id] {
			continue
		}
		if _, ok := a.sessions.lookup(id); ok {
			continue
		}
		if _, ok := a.parked[id]; ok {
			continue
		}
		a.closeRemEnvPaneTerm(id)
	}
	a.helperRun.mu.Lock()
	held := slices.Collect(maps.Keys(a.helperRun.terms))
	a.helperRun.mu.Unlock()
	for _, id := range held {
		if _, ok := a.anyPane(id); ok || parked[id] {
			continue
		}
		if _, ok := a.sessions.lookup(id); ok {
			continue
		}
		if _, ok := a.parked[id]; ok {
			continue
		}
		a.closeHelperPaneTerm(id)
	}
}

func (a *App) endSession(id core.ID, s *session) {
	a.closeRemEnvPaneTerm(id)
	a.closeHelperPaneTerm(id)
	a.releaseCodex(s)
	a.sweepShared(s)
	history := ""
	if a.HistoryDir != "" {
		history = a.historyFile(id)
	}
	fsys := a.Files
	if a.sessions.get(id) == s {
		a.closeSession(id)
	} else {
		a.closeBehind(s)
	}
	if history != "" {
		a.background(func() { _ = fsys.Remove(history) })
	}
	delete(a.tasks, id)
	a.forgetScreen(id)
	if a.hooks != nil {
		a.hooks.Unregister(id)
	}
	a.forgetToolScope(id)
}

func (a *App) interruptParked(paneIDs []core.ID) {
	for _, id := range paneIDs {
		if s, ok := a.sessions.lookup(id); ok && s.agent {
			a.sendInterrupt(id)
		}
	}
}

func (a *App) logClose(now time.Time, tabID core.ID, panes []core.ID, parked bool, entry func(core.RecentTab) bool) {
	if a.Notify.Log == nil || len(panes) == 0 {
		return
	}
	e := notify.Entry{At: now, Event: "close", Key: string(panes[0]), Result: "ended", Notice: "none"}
	for _, r := range a.State.Recent {
		if r.Closed && entry(r) {
			e.Title, e.Kind, tabID = r.Title, string(r.Kind), r.TabID
		}
	}
	if parked {
		e.Result = "parked"
		for _, n := range a.State.Notices {
			if n.Kind == core.CloseNoticeKind && slices.Contains(n.TabIDs, tabID) {
				e.Notice = "shown"
			}
		}
	}
	a.Notify.Log.Record(e)
}

func (a *App) tickParked(now time.Time) {
	if due := a.State.ParkedDue(now); len(due) > 0 {
		a.apply(now, core.ExpireParked{TabIDs: due})
	}
	if len(a.parked) > 0 {
		a.closeOrphans()
	}
}

func (a *App) nextParkedWake() (time.Time, bool) {
	var t time.Time
	for _, r := range a.State.Parked() {
		if a.State.CloseHeld(r.TabID) {
			continue
		}
		if t.IsZero() || r.ParkedUntil.Before(t) {
			t = r.ParkedUntil
		}
	}
	return t, !t.IsZero()
}

func (a *App) Close() { a.closeWith(nil) }

func (a *App) closeWith(q *Quitting) {
	q.Step("releaseSecureInput")
	a.releaseSecureInput()
	q.Step("closeDone")
	a.closeDone()
	q.Step("stopSignIns")
	a.stopSignIns()
	q.Step("closeSignIn")
	a.closeSignIn()
	q.Step("closePlanRuns")
	a.closePlanRuns()
	q.Step("closeBrowserWays")
	for id := range a.browserWays {
		a.closeBrowserWay(id)
	}
	q.phase("bento is writing your files to disk")
	q.Step("editorWrites")
	a.editor.writes.Wait()
	if n := len(a.ending); n > 0 {
		q.phase(plural(n, "closed tab's program is ending", "closed tabs' programs are ending"))
	}
	q.Step("endTries")
	a.endRemoteTries(EndingWait)
	q.Step("waitEnding")
	a.waitEnding(EndingWait)
	q.Step("closeUsageRecord")
	a.closeUsageRecord()
	q.Step("closeOutside")
	a.closeOutside()
	q.Step("closeCodexStarts")
	a.closeCodexStarts()
	q.Step("closeConcierge")
	if a.conc.session != nil {
		_ = a.conc.session.close()
		a.releaseCodexNow(a.conc.session)
		a.conc.session = nil
	}
	a.conc.state, a.conc.checking = "", false
	a.ConciergeDir = ""
	q.Step("cancelStarts")
	for pane, cancel := range a.sbx.cancels {
		cancel()
		delete(a.sbx.cancels, pane)
	}
	for _, c := range a.spaceClones {
		c.cancel()
	}
	for _, stop := range a.rowStops {
		stop()
	}
	q.Step("closeParked")
	now := a.now()
	for _, s := range a.parked {
		_ = s.close()
		a.releaseCodexNow(s)
	}
	a.parked = map[core.ID]*session{}
	q.Step("sortTabs")
	var kept, ending []core.ID
	agentsOnly := true
	for id, s := range a.sessions.each() {
		if a.helperKeepsContainer(id) {
			kept = append(kept, id)
			agentsOnly = agentsOnly && s.agent
		} else {
			ending = append(ending, id)
		}
	}
	q.tabCounts(len(kept), len(ending))
	closeAll := func(ids []core.ID) {
		for _, id := range ids {
			s := a.sessions.get(id)
			at := q.clock()
			a.recordShellDir(now, id, s)
			a.saveHistory(id, s)
			at = q.tab(quitTabHistory, at)
			switch {
			case s.agent && a.startSaidByBento(s):
			case s.agent && s.run != nil:
				a.saveScreen(id, s.run.Terminal().KeptScreen())
			case s.term != nil && (s.agent || a.keptTermOf(id) != ""):
				a.saveScreen(id, s.term.KeptScreen())
			}
			at = q.tab(quitTabScreen, at)
			if _, _, p, ok := a.State.Pane(id); ok && (p.HelperTerm != "" || p.RemEnvTerm != "") {
				_ = s.detach()
			} else {
				_ = s.close()
			}
			a.releaseCodexNow(s)
			a.sessions.take(id)
			q.tab(quitTabClose, at)
		}
	}
	if n := len(kept); n > 0 {
		noun := plural(n, "agent", "agents")
		if !agentsOnly {
			noun = plural(n, "tab", "tabs")
		}
		q.phase("Bento's daemon is taking over " + noun)
		q.Step("keptTabs")
		closeAll(kept)
	}
	if n := len(ending); n > 0 {
		q.phase("bento is ending " + plural(n, "tab", "tabs"))
		q.Step("endingTabs")
		closeAll(ending)
	}
	q.Step("saveTabGrid")
	a.saveTabGrid()
	q.Step("saveStills")
	for id, st := range a.boot.stills {
		a.saveScreen(id, st.KeptScreen())
		_ = st.Close()
		delete(a.boot.stills, id)
	}
	q.Step("closeKept")
	a.closeKept()
	if len(a.State.Settings.RemEnvs) > 0 {
		q.phase("bento is closing its links to remote environments")
	}
	q.Step("closeRemEnvClients")
	a.closeRemEnvClients()
	q.Step("tickHelperTell")
	a.tickHelperTell()
	q.Step("handOverAllowances")
	a.handOverAllowances()
	q.Step("handOverServices")
	a.handOverServices()
	q.Step("letComputerSleep")
	a.letComputerSleep(q != nil && q.restart)
	q.Step("tellQuitting")
	a.tellQuitting(q != nil && q.restart)
	q.Step("closeHelper")
	a.closeHelper()
	q.Step("closeUsageRecordAgain")
	a.closeUsageRecord()
	q.Step("stopMonitors")
	a.stopMonitors()
	q.Step("stopWatchers")
	a.stopWatchers()
	q.phase("bento is stopping the language servers")
	q.Step("stopLang")
	a.stopLang()
	q.Step("stopAllSandboxes")
	a.stopAllSandboxes(q)
	q.Step("stopServices")
	a.sbx.svcMu.Lock()
	services := len(a.sbx.services)
	a.sbx.svcMu.Unlock()
	if services > 0 {
		q.phase("bento is stopping the spaces' services")
	}
	a.stopServices()
	q.Step("waitUnseenAnswers")
	if !a.answers.waitUnseen() {
		slog.Warn("bento quit with a model answer still streaming that began as the quit did")
	}
	q.Step("closeHooks")
	if a.hooks != nil {
		_ = a.hooks.CloseNow()
	}
}

func (a *App) Running(paneID core.ID) bool {
	s, ok := a.sessions.lookup(paneID)
	if !ok {
		return false
	}
	_, exited := s.exitCode()
	return !exited
}

func (a *App) Dispatch(now time.Time, cmd core.Command) error {
	return a.applyOne(now, cmd)
}

func (a *App) handleCmd(now time.Time, cmd core.Command, events []core.Event) {
	if a.sawCommand != nil {
		a.sawCommand(cmd)
	}
	if len(a.stoppedForMove) > 0 && !a.stoppedOverPosted {
		a.stoppedOverPosted = a.postIfRoom(func() {
			a.stoppedOverPosted = false
			a.stoppedForMoveOver(a.now())
		})
	}
	a.noteHelperBeta()
	a.noteHeldTrash()
	if len(a.creations.typing) > 0 || len(a.creations.given) > 0 {
		defer a.taskTyped(now, cmd)
	}
	if c, ok := cmd.(core.SetAnalytics); ok {
		a.setSharing(c.On)
	}
	if send, ok := cmd.(core.SendOutboxNow); ok {
		if ag, found := a.State.Agent(send.AgentID); found {
			if s := a.sessions.get(ag.PaneID); s != nil {
				s.codexFailed = ""
			}
		}
	}
	if core.OnlyNotices(cmd) || core.OnlyComputerAwake(cmd) {
		a.effects(now, events)
		return
	}
	if core.OnlyStatusLine(cmd) && len(events) > 0 {
		if !a.dirty {
			a.dirty, a.dirtyStatus, a.dirtySince = true, true, now
		}
		a.effects(now, events)
		return
	}
	a.handle(now, events)
	if send, ok := cmd.(core.SendOutboxNow); ok {
		a.pressOver(now, send.AgentID)
	}
}

func (a *App) pressOver(now time.Time, agentID core.ID) {
	ag, ok := a.State.Agent(agentID)
	if !ok || !slices.ContainsFunc(ag.Outbox, func(it core.OutboxItem) bool { return it.Forced }) {
		return
	}
	if s := a.sessions.get(ag.PaneID); s != nil && (s.typing || s.codexSending || s.remEnvTyping != "" || a.readsForOutbox(ag)) {
		return
	}
	a.apply(now, core.OutboxNotSent{AgentID: agentID})
}

func (a *App) readsForOutbox(ag core.Agent) bool {
	return slices.ContainsFunc(ag.Outbox, func(it core.OutboxItem) bool {
		e := a.outboxTexts[it.ID]
		return e != nil && e.loading
	})
}

const refusedFor = 8 * time.Second

func (a *App) DispatchUser(now time.Time, cmd core.Command) error {
	defer a.acting(analytics.You)()
	cmd = a.State.FirstInFront(cmd)
	cmd, kept := a.commentKept(cmd)
	err := a.Dispatch(now, cmd)
	if err == nil {
		err = kept
	}
	if a.sheetRefused(now, cmd, err) {
		return err
	}
	if err == nil {
		a.learnAgent(now, cmd)
	}
	if n, ok := RefusalNotice(now, err); ok {
		a.apply(now, core.AddNotice{Notice: n})
	}
	return err
}

func RefusalNotice(now time.Time, err error) (core.Notice, bool) {
	var refused core.ValidationError
	if !errors.As(err, &refused) || refused.Msg == "" {
		return core.Notice{}, false
	}
	n := core.Notice{Title: sentenceCase(refused.Msg), Until: now.Add(refusedFor)}
	var way core.WayOnError
	if errors.As(err, &way) && way.Cmd != nil {
		n.Actions = []core.NoticeAction{{Label: way.Label, Cmd: way.Cmd}}
		n.Until, n.NoNotNow = time.Time{}, way.Alone
	}
	return n, true
}

func sentenceCase(msg string) string {
	r, size := utf8.DecodeRuneInString(msg)
	out := string(unicode.ToUpper(r)) + msg[size:]
	if startsWithProgram(msg) {
		out = msg
	}
	if !strings.HasSuffix(out, ".") && !strings.HasSuffix(out, "?") {
		out += "."
	}
	return out
}

func startsWithProgram(msg string) bool {
	for _, k := range core.BuiltInAgents {
		rest, ok := strings.CutPrefix(msg, k.Name())
		if ok && (rest == "" || strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "'") || strings.HasPrefix(rest, ":")) {
			return true
		}
	}
	return false
}

func (a *App) Tick(now time.Time) error {
	a.claudeThemeNotice(now)
	a.countUpdate()
	a.tickBentoRestart()
	var events []agent.Event
	if a.hooks != nil {
		events = a.hooks.Drain()
	}
	if r := a.agentRunner(); r != nil {
		events = append(events, r.Drain()...)
	}
	for _, ev := range events {
		a.heard(now, ev)
	}
	a.hideDoneNotices(now)
	if len(a.stoppedForMove) > 0 {
		a.stoppedForMoveOver(now)
	}
	if len(a.moveEscs) > 0 {
		a.tickMoveEscs(now)
	}
	a.tickRemEnvCopies(now)
	a.tickMacSettings(now)
	a.tickRemEnvReads(now)
	a.tickRemEnvWaits(now)
	a.tickForwards(now)
	a.tickRemEnvChores()
	a.tickSleep(now)
	a.tickBoot(now)
	a.tickAttaches()
	a.tickStarts(now)
	a.tickTries(now)
	a.tickReady(now)
	a.tickStartHolds(now)
	a.tickResumes(now)
	a.tickKept(now)
	a.tickPlanted(now)
	a.tickMergeRemovals(now)
	a.tickClosedSpaces(now)
	a.tickParked(now)
	a.tickCut(now)
	a.tickSettles(now)
	a.tickTools(now)
	if due, ok := a.State.SeenDue(); ok && !now.Before(due) {
		a.apply(now, core.CheckSeen{})
	}
	a.tickConcierge(now)
	a.tickApprovals(now)
	a.tickOutside(now)
	a.tickUsageClock(now)
	a.tickChanges(now)
	a.tickHelperUpdate()
	a.tickHelperRelay(now)
	a.tickHelperSilent(now)
	a.tickPulls(now)
	a.tickViewed(now)
	a.tickFreshness(now)
	a.tickPRSuggest(now)
	a.tickShipLooks(now)
	a.tickShipAsks(now)
	a.tickNotifyPermission(now)
	a.tickSandboxRuns(now)
	a.tickDirty(now)
	a.tickCompose(now)
	a.tickWatch(now)
	a.tickWorktreeWatch(now)
	a.tickLang(now)
	a.tickBackground(now)
	if a.State.StaleMoveDue(now) {
		a.apply(now, core.AskStaleMoves{})
	}
	a.tickStaleMoveNotices(now)
	if a.State.RollSlowDue(now) {
		a.apply(now, core.RollSlowStarts{})
	}
	a.tickImagesUnsure(now)
	a.tickUnconfirmed(now)
	a.takeShellKeys(now)
	a.tickRollingShells()
	a.tickShellTitles(now)
	a.tickPasswordPrompts(now)
	a.tickSecureInput(now)
	a.tickShellEnds(now)
	a.setupsGone(now)
	a.tickStill(now)
	a.tickComputerAwake(now)
	a.tickPastBento(now)
	a.tickCodexTitles(now)
	a.tickStartQuestions(now)
	a.tickHeldTasks(now)
	a.tickMissedTasks(now)
	a.tickSpaceClones(now)
	a.tickShellDirs(now)
	a.tickPerf(now)
	a.tickEngines(now)
	a.tickMeasure(now)
	a.tickVMs(now)
	a.tickCodexUsage(now)
	a.tickOpencodeUsage(now)
	a.tickOpencodeSignIns(now)
	a.tickConversationMirror(now)
	a.tickCodexBackends(now)
	a.tickSignIns(now)
	a.tickPlanSignIns(now)
	a.tickSignInWaits(now)
	a.tickBlocks(now)
	for id, s := range a.sessions.each() {
		if s.exited {
			continue
		}
		code, ok := s.exitCode()
		if !ok {
			continue
		}
		if a.helperSilentEnd(id) {
			continue
		}
		s.exited = true
		a.sweepShared(s)
		controlled := s.codex != nil || s.codexRun != nil
		a.releaseCodex(s)
		a.abandonStart(id, "exited before it could work")
		s.endedStart, _ = a.startOf(id)
		startBy, restart, starting := a.startEnding(id)
		a.endedBeforeReady(id)
		a.endStart(now, id)
		c, inContainer := a.sbx.containers[id]
		engine := a.engineOfEnd(id, c, inContainer, code)
		if inContainer {
			delete(a.sbx.containers, id)
			a.endForwards(id)
			if engine == "" {
				a.removeContainer(c)
			}
		}
		if s.gitCommon != "" {
			c := sandboxContainer{pane: id, gitCommon: s.gitCommon, began: s.started}
			a.backgroundDone(func() { a.clearGitLock(c) })
		}
		if a.helperGoneEnd(id) {
			continue
		}
		if a.helperRun.endsByUpdate(id) {
			continue
		}
		a.helperProgramEnded(now, id, s, code)
		if a.trying(id) && engine == "" {
			a.tryProgramEnded(now, id, s, code)
			continue
		}
		if then, ok := a.tasks[id]; ok {
			delete(a.tasks, id)
			then(now, code)
			continue
		}
		if p, ok := a.anyPane(id); ok && (p.Kind == core.PaneLogs || p.Kind == core.PaneRun) {
			if p.Kind == core.PaneRun {
				a.processEnded(now, id, s, p, code)
			}
			continue
		}
		if engine != "" {
			a.holdEnd(now, id, heldEnd{key: engine, s: s, code: code, controlled: controlled, startBy: startBy, restart: restart, starting: starting, container: c, inContainer: inContainer})
			continue
		}
		if to, cut := a.stopCut[id]; cut {
			delete(a.stopCut, id)
			a.apply(now, core.SetPaneStart{PaneID: id, Error: StoppedForMoveWords(a.callerAgentName(id), to), StoppedForMove: true, At: now})
			continue
		}
		if code == 0 && !a.State.Settings.CleanExitKeepsTab && !a.outboxWaits(id) && !a.State.InTerminalWindow(id) && !a.moveWaitsOn(id) {
			if _, ok := a.State.TabOfPane(id); ok {
				a.apply(now, core.ClosePane{PaneID: id, Now: true, Exited: true})
				continue
			}
		}
		a.programEnded(now, id, s, code, controlled, startBy, restart, starting)
	}
	a.tickContinues(now)
	a.tickRewakes(now)
	a.takeAlongNew(now)
	a.tickPings(now)
	a.tickMute(now)
	a.tickToasts(now)
	for _, ev := range a.Notify.Due(now) {
		a.ringDue(now, ev)
	}
	a.tickDock()
	if a.dirty && !now.Before(a.saveAt()) {
		if len(a.pacedWaits) > 0 {
			a.flushPaced()
			return nil
		}
		err := a.Flush()
		a.savedAt = now
		return err
	}
	return nil
}

func (a *App) programEnded(now time.Time, id core.ID, s *session, code int, controlled bool, startBy analytics.Actor, restart, starting bool) {
	if ag, ok := a.State.AgentForPane(id); ok && a.State.TurnHeld(id) && a.moveWaitsOn(id) {
		a.apply(now, core.AgentSetStatus{AgentID: ag.ID, Status: core.Idle})
	}
	if p, ok := a.anyPane(id); ok && p.Kind == core.PaneAgent {
		if n, ok := launchnote.Failed(s.launcherNotes()); ok {
			if ag, ok := a.State.AgentForPane(id); ok {
				a.apply(now, core.AgentSetStatus{AgentID: ag.ID, Status: core.Idle})
			}
			a.launcherFailed(now, id, s, n, startBy, restart, starting)
			return
		}
	}
	if !s.agent {
		if p, ok := a.anyPane(id); ok && p.Kind == core.PaneShell {
			a.processEnded(now, id, s, p, code)
			return
		}
		if _, _, p, ok := a.State.Pane(id); ok && a.remEnvAgentPane(id) && p.Sandbox.Phase != core.PhaseBlocked {
			a.agentProgramEnded(now, id, s, code)
		}
		return
	}
	a.agentProgramEnded(now, id, s, code)
	if place, ok := a.State.PlaceOfPane(id); ok && place.StartsInLoginShell() && (starting || now.Sub(s.started) < ResumeGrace) && exitedMissing(code, s) {
		ag, _ := a.State.AgentForPane(id)
		why := a.notInstalledWords(id, core.AgentKindOfName(ag.Name))
		a.apply(now, core.SetPaneStart{PaneID: id, Error: why})
		if starting {
			a.startFailed(startBy, restart, notInstalled(errors.New(why)))
		}
		return
	}
	if _, _, p, ok := a.State.Pane(id); ok && p.AccountFrom != "" && code != 0 && now.Sub(s.started) < ResumeGrace {
		screen := s.screen()
		a.apply(now, core.AccountRefused{PaneID: id, Line: said.Why(screen), Output: screen})
		if starting {
			a.startFailed(startBy, restart, accountCantBeUsed(errors.New("the account it moved to refused its session")))
		}
		return
	}
	if s.resume && !controlled && !s.fallback && code != 0 && now.Sub(s.started) < ResumeGrace && a.State.ConversationSaved(id) {
		ag, _ := a.State.AgentForPane(id)
		gone := conversationGone(id, core.AgentKindOfName(ag.Name), fmt.Sprintf("couldn't be resumed (%s ended at once, exit %d)", core.AgentKindOfName(ag.Name).Name(), code))
		a.apply(now, gone)
		if starting {
			a.startFailed(startBy, restart, errors.New(gone.Error))
		}
		return
	}
	if s.resume && !controlled && !s.fallback && code != 0 && now.Sub(s.started) < ResumeGrace {
		s.fallback = true
		a.apply(now, core.SetPaneSession{PaneID: id, SessionID: core.NewSessionID()})
		if a.sbx.fallback == nil {
			a.sbx.fallback = map[core.ID]bool{}
		}
		a.sbx.fallback[id] = true
		a.startAgent(now, id, false)
		if s, ok := a.sessions.lookup(id); ok {
			s.fallback = true
		}
		return
	}
	if starting {
		a.startFailed(startBy, restart, startExit(code, s))
	}
}

func (a *App) agentProgramEnded(now time.Time, id core.ID, s *session, code int) {
	ag, ok := a.State.AgentForPane(id)
	if !ok {
		return
	}
	a.apply(now, core.ProgramExited{PaneID: id, Code: code})
	s.subagents, s.calls = nil, nil
	a.apply(now, core.AgentSetSubagents{AgentID: ag.ID})
	a.apply(now, core.AgentSetCalls{AgentID: ag.ID})
}

func (a *App) saveAt() time.Time {
	at := a.dirtySince.Add(SaveDebounce)
	if a.dirtyStatus {
		return a.dirtySince.Add(StatusSaveWait)
	}
	if a.savedAt.IsZero() {
		return at
	}
	if next := a.savedAt.Add(a.savePace()); next.After(at) {
		return next
	}
	return at
}

func (a *App) savePace() time.Duration { return a.paceWithin(SaveBytesMaxWait) }

func (a *App) syncedSavePace() time.Duration { return a.paceWithin(SyncedSaveMaxWait) }

func (a *App) paceWithin(most time.Duration) time.Duration {
	cost := a.saveCost
	if s, ok := a.store.(interface{ EncodeTook() time.Duration }); ok {
		cost = max(cost, s.EncodeTook())
	}
	pace := min(SaveShare*cost, SaveMaxWait)
	if s, ok := a.store.(interface{ Wrote() int }); ok {
		bytes := time.Duration(s.Wrote()) * time.Second / SaveBytesPerSecond
		pace = max(pace, min(bytes, most))
	}
	return pace
}

func promptedLate(ev agent.Event, ag core.Agent) []core.Command {
	prompt := ev
	prompt.Hook = agent.HookUserPromptSubmit
	if ev.AgentID != "" || agent.TaskNotice(prompt) {
		return nil
	}
	return []core.Command{core.AgentPromptedLate{AgentID: ag.ID, Prompt: core.PlainPrompt(ev.Prompt)}}
}

func endsMCPAsks(ev agent.Event) bool {
	switch ev.Hook {
	case agent.HookPostToolUse, agent.HookUserPromptSubmit, agent.HookStop, agent.HookSessionEnd:
		return true
	}
	return false
}

func followsSession(ev agent.Event, current string) bool {
	return ev.SessionID != "" && ev.SessionID != current && ev.Hook != agent.HookSessionEnd
}

func resumedSession(ev agent.Event) bool {
	return ev.Hook == agent.HookSessionStart && ev.SessionID != "" && (ev.Source == "resume" || ev.Source == "compact")
}

func heard(ev agent.Event) bool {
	switch ev.Hook {
	case agent.HookStatusLine, agent.HookNotification, agent.HookSessionEnd:
		return false
	}
	return !ev.At.IsZero()
}

func (a *App) applyHook(now time.Time, ev agent.Event) {
	a.apply(now, a.commandsFor(ev)...)
	switch ev.Hook {
	case agent.HookPreToolUse, agent.HookPostToolUse, agent.HookPostToolUseFailure:
		if ag, ok := a.State.AgentForPane(ev.PaneID); ok {
			a.turnTool(ag.ID, ev.At)
		}
	}
}

func (a *App) commandsFor(ev agent.Event) []core.Command {
	if ev.SessionID != "" && !core.PlainSessionID(ev.SessionID) {
		slog.Warn("a hook's session id is no plain id: ignored", "pane", ev.PaneID, "hook", ev.Hook, "id", firstRunes(ev.SessionID, 80))
		ev.SessionID = ""
	}
	if s := a.sessions.get(ev.PaneID); s != nil && ev.Hook != agent.HookStatusLine {
		s.ending = ev.Hook == agent.HookSessionEnd && ev.Reason != "clear"
	}
	ag, ok := a.State.AgentForPane(ev.PaneID)
	if !ok {
		_, _, p, found := a.State.Pane(ev.PaneID)
		if !found || p.Kind != core.PaneShell || ev.Hook == agent.HookSessionEnd || ev.Hook == agent.HookStatusLine {
			return nil
		}
		a.apply(a.now(), core.AttachAgent{PaneID: ev.PaneID, Name: ev.Agent.Name(), SessionID: ev.SessionID})
		if ag, ok = a.State.AgentForPane(ev.PaneID); !ok {
			return nil
		}
	}
	if ev.Hook == agent.HookPromptLate {
		return promptedLate(ev, ag)
	}
	var cmds []core.Command
	if !ag.Ready && ev.Hook != agent.HookSessionEnd {
		cmds = append(cmds, core.AgentReady{AgentID: ag.ID})
	}
	if _, _, p, found := a.State.Pane(ev.PaneID); found {
		if p.Kind == core.PaneShell && ev.Hook == agent.HookSessionEnd {
			return []core.Command{core.DetachAgent{PaneID: ev.PaneID}}
		}
		if followsSession(ev, p.SessionID) {
			cleared := ev.Hook == agent.HookSessionStart && ev.Source == "clear"
			cmds = append(cmds, core.SetPaneSession{PaneID: ev.PaneID, SessionID: ev.SessionID, Saved: resumedSession(ev), Cleared: cleared})
			if s := a.sessions.get(ev.PaneID); s != nil && cleared {
				s.titled = false
			}
		}
		if p.JoinedFrom != "" && !p.Saved && ev.Hook != agent.HookSessionEnd {
			a.askJoinedConversation(ev.PaneID, ev.SessionID)
		}
	}
	if ev.Hook == agent.HookNotification && ev.Notification == agent.NotificationSignedIn {
		if ag.Refused != nil {
			cmds = append(cmds, core.RefusalOver{AgentID: ag.ID})
		}
		if _, own := a.State.OwnSignIn(ev.PaneID); !own {
			a.readPaneSignIn(ev.PaneID, core.SignInFromTab, false)
		}
	}
	switch ev.Hook {
	case agent.HookPreToolUse, agent.HookPostToolUse, agent.HookPostToolUseFailure:
		if !ag.TurnRanTool && (len(ag.TurnWords) > 0 || len(ag.Sent) > 0) {
			cmds = append(cmds, core.AgentRanTool{AgentID: ag.ID})
		}
	}
	if heard(ev) {
		cmds = append(cmds, core.AgentHeard{AgentID: ag.ID, At: ev.At})
	}
	sub, own := a.followSubagent(ev, ag)
	cmds = append(cmds, sub...)
	if own {
		return cmds
	}
	cmds = append(cmds, a.followCalls(ev, ag)...)
	fate := a.mcpAskFate(ev)
	if w, ok := agent.Waiting(ev); ok && fate != mcpFateAnswered && (ev.Hook != agent.HookNotification || ag.Waiting.Kind == core.WaitNone) {
		w.Bento = fate != mcpFateTheAgents
		cmds = append(cmds, core.AgentSetWaiting{AgentID: ag.ID, Waiting: w})
	}
	if st, ok := agent.StatusOf(ev); ok && fate != mcpFateAnswered && !(ev.Notification == agent.NotificationIdle && (ag.Status == core.Done || ag.Status == core.Interrupted)) {
		applied := a.followBackground(ev.At, ev, st)
		result := "applied"
		if !applied {
			result = "held"
		}
		a.logHook(ev.At, ev, ag, st, result)
		if applied {
			cmds = append(cmds, core.AgentSetStatus{AgentID: ag.ID, Status: st, Failed: ev.StopFailed, Refused: a.refusedOn(ev)})
		}
	}
	if ev.Hook == agent.HookStop || ev.Hook == agent.HookSessionEnd {
		cmds = append(cmds, core.AgentSetRunning{AgentID: ag.ID, Running: ev.Running})
		a.mirrorSoon(ev.PaneID)
	}
	if reply, ok := agent.Reply(ev); ok {
		set := core.AgentSetReply{AgentID: ag.ID, Reply: reply, Text: ev.Reply}
		set.Verdict, set.LeftLine = a.readVerdict(ev.At, ev.Reply)
		cmds = append(cmds, set)
	}
	if text, prompting, ok := agent.Activity(ev); ok {
		set := core.AgentSetActivity{AgentID: ag.ID, Activity: text, Prompting: prompting}
		if ev.ToolName == "Bash" {
			set.Command = ev.ToolCommand
		}
		cmds = append(cmds, set)
	}
	if sc, ok := agent.ScheduleAfter(ev, ag.Schedule); ok {
		cmds = append(cmds, core.AgentSetSchedule{AgentID: ag.ID, Schedule: sc})
	}
	if ev.Hook == agent.HookPostToolUse && agent.ReadsSchedule(ev.ToolName) || ev.Hook == agent.HookSessionStart ||
		ev.Hook == agent.HookStop && ag.Schedule.Called != "" {
		a.readControllerSchedule(ev.PaneID)
	}
	if ev.Hook == agent.HookSessionStart && ev.Source == "resume" && core.AgentKindOfName(ag.Name) == core.AgentClaude {
		a.readResumedSchedule(ev.PaneID, ev.SessionID)
	}
	if agent.Answered(ev) {
		cmds = append(cmds, core.AgentAnswered{AgentID: ag.ID, At: ev.At})
	}
	if ev.Hook == agent.HookPostToolUse {
		cmds = append(cmds, core.AgentSetActivity{AgentID: ag.ID, Activity: ag.Activity, Prompting: false, Command: ag.Command})
	}
	if endsMCPAsks(ev) && len(a.State.MCPAsksOf(ev.PaneID)) > 0 {
		end := core.EndMCPAsks{Caller: ev.PaneID, InTerminal: ev.Hook != agent.HookSessionEnd, At: ev.At}
		if ev.Hook == agent.HookPostToolUse {
			end.Ran = ev.ToolName
		}
		cmds = append(cmds, end)
	}
	if file, ok := agent.Edits(ev); ok {
		if !filepath.IsAbs(file) && ev.Cwd != "" {
			file = filepath.Join(ev.Cwd, file)
		}
		if _, wt, _, found := a.State.Pane(ev.PaneID); found {
			root, agentID := expandHome(a.Files, wt.Path), ag.ID
			if rel, ok := relInside(root, file); ok {
				cmds = append(cmds, core.AgentEdited{AgentID: agentID, Path: filepath.ToSlash(rel)})
				a.turnEdited(wt.ID, agentID, filepath.ToSlash(rel))
			} else {
				a.background(func() {
					rel, ok := relInsideResolved(a.Files, root, file)
					if !ok {
						return
					}
					a.post(func() {
						a.apply(a.now(), core.AgentEdited{AgentID: agentID, Path: filepath.ToSlash(rel)})
						a.turnEdited(wt.ID, agentID, filepath.ToSlash(rel))
					})
				})
			}
		}
	}
	if ev.Model != "" && ev.Hook != agent.HookStatusLine && ev.Model != ag.Model {
		model := ag.Model
		if model == "" {
			model = ev.Model
		}
		cmds = append(cmds, core.AgentSetInfo{AgentID: ag.ID, Model: model, Effort: ag.Effort, ContextUsed: ag.ContextUsed, Cost: ag.Cost, CostKnown: ag.CostKnown, APIDuration: ag.APIDuration})
	}
	if actsOnRejection(ev) && a.State.UndoableRejectOf(ev.PaneID, ev.At) {
		cmds = append(cmds, core.CallerActed{Caller: ev.PaneID})
	}
	switch ev.Hook {
	case agent.HookUserPromptSubmit:
		if agent.TaskNotice(ev) {
			break
		}
		newTurn := ag.Status != core.Working && ag.Status != core.Blocked
		ev.Prompt = core.PlainPrompt(ev.Prompt)
		if i := slices.IndexFunc(ag.Outbox, func(it core.OutboxItem) bool {
			return it.Kept() && it.Text != "" && core.SamePrompt(it.Text, ev.Prompt) || core.TookWords(it.TypedAs, ev.Prompt)
		}); i >= 0 {
			cmds = append(cmds, core.OutboxDelivered{AgentID: ag.ID, ItemIDs: []core.ID{ag.Outbox[i].ID}})
		}
		cmds = append(cmds, core.AgentPrompted{AgentID: ag.ID, Prompt: ev.Prompt, NewTurn: newTurn},
			core.UserWroteToCaller{Caller: ev.PaneID, At: ev.At, Prompt: true, NewTurn: newTurn})
		s := a.sessions.get(ev.PaneID)
		bentos := s.tookBentosWords(ev.Prompt)
		if s != nil && !s.titled && !bentos {
			s.titled = true
			cmds = append(cmds, core.AgentSetTitle{AgentID: ag.ID, Title: agent.Title(ev.Prompt)})
		}
		if _, wt, ok := a.worktreeOf(ag.WorktreeID); ok && wt.Unnamed && !bentos {
			a.renameUnnamed(ev.At, wt.ID, ev.Prompt)
		}
		a.readAfterPrompt(ev.PaneID)
	case agent.HookStatusLine:
		if ev.SessionName != "" {
			if s := a.sessions.get(ev.PaneID); s != nil {
				s.titled = true
			}
			cmds = append(cmds, core.AgentSetTitle{AgentID: ag.ID, Title: ev.SessionName})
		}
		if ev.Model != "" {
			cost, known, duration := ev.Cost, ev.CostKnown, ev.APIDuration
			if !known && cost == 0 {
				cost, known = ag.Cost, ag.CostKnown
			}
			if duration == 0 {
				duration = ag.APIDuration
			}
			cmds = append(cmds, core.AgentSetInfo{AgentID: ag.ID, Model: ev.Model, Effort: ev.Effort, ContextUsed: ev.ContextUsed, Cost: cost, CostKnown: known, APIDuration: duration})
		}
		if len(ev.Limits) > 0 {
			cmds = append(cmds, core.ReportAccountLimits{PaneID: ev.PaneID, Limits: ev.Limits, At: ev.At})
		}
	}
	return cmds
}

func (a *App) apply(now time.Time, cmds ...core.Command) {
	for _, cmd := range cmds {
		_ = a.applyOne(now, cmd)
	}
}

func (a *App) applyOne(now time.Time, cmd core.Command) error {
	cmd = a.withUsualSteps(cmd)
	if err := a.takesNoPrompt(cmd); err != nil {
		return err
	}
	before := a.historyBefore(cmd)
	counted := a.countOf(now, cmd)
	events, err := core.ApplyAt(a.State, cmd, now)
	if err != nil {
		return err
	}
	a.spacesBefore(&before, events)
	if counted != nil {
		counted()
	}
	a.syncOwnAsks(events)
	a.handleCmd(now, cmd, events)
	a.recordHistory(now, before, events)
	return nil
}

func (a *App) hideDoneNotices(now time.Time) {
	var done []core.ID
	for _, n := range a.State.Notices {
		if !n.Until.IsZero() && !now.Before(n.Until) && !n.Held {
			done = append(done, n.ID)
		}
	}
	for _, id := range done {
		a.apply(now, core.DismissNotice{ID: id})
	}
}

func (a *App) NextWake() (t time.Time, ok bool) {
	t, ok = a.Notify.NextDue()
	if a.dirty {
		save := a.saveAt()
		if !ok || save.Before(t) {
			t, ok = save, true
		}
	}
	for _, n := range a.State.Notices {
		if !n.Until.IsZero() && !n.Held && (!ok || n.Until.Before(t)) {
			t, ok = n.Until, true
		}
	}
	if len(a.boot.attachReady) > 0 {
		t, ok = a.now(), true
	}
	if at, due := a.State.NextReminderAfter(a.now()); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.State.NextStaleMove(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.State.NextRollSlow(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.nextSilent(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.nextMoveEscWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if end, due := a.usageClockWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if at, due := a.outsideWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.conciergeSignInWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if end, due := a.signInWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.planSignInWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if at, due := a.signInWaitWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if end, due := a.blocksWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.nextParkedWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if at, due := a.remEnvChoreWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.remEnvWaitWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.remEnvReadsWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.spaceCloneWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.missedTaskWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.heldTaskWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.startAskWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.passwordWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.computerAwakeWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.helperRelayWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if end, due := a.settleWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if at, due := a.enginesWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if end, due := a.nextBootWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.sleepWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.helperSilentWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.startsWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.triesWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.continueWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.rewakeWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.State.NextClosedSpace(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.shellWakeAt(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.stillWakeAt(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.pastBentoWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.State.NextPingExpiry(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.nextMuteWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.nextToastsWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if poll, due := a.nextChangesPoll(); due && (!ok || poll.Before(t)) {
		t, ok = poll, true
	}
	if w, due := a.nextStaleWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if poll, due := a.nextPullsPoll(); due && (!ok || poll.Before(t)) {
		t, ok = poll, true
	}
	if poll, due := a.nextViewedWake(); due && (!ok || poll.Before(t)) {
		t, ok = poll, true
	}
	if w, due := a.nextFreshnessWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextDirtyWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextShipReadWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextComposeWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextWatchWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextApprovalWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextVMCheck(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextMeasureCheck(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextPerfSample(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.nextBackgroundWake(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	if w, due := a.State.SeenDue(); due && (!ok || w.Before(t)) {
		t, ok = w, true
	}
	return t, ok
}

func (a *App) FlushAndWait() error {
	if err := a.Flush(); err != nil {
		return err
	}
	if w, ok := a.store.(interface{ Wait() error }); ok {
		if err := a.saveSaid(w.Wait()); err != nil {
			return fmt.Errorf("saving state: %w", err)
		}
	}
	return nil
}

func (a *App) Flush() error {
	start := time.Now()
	err := a.store.Save(a.State)
	a.saveCost = time.Since(start)
	if err := a.saveSaid(err); err != nil {
		a.unsaved = err
		return fmt.Errorf("saving state: %w", err)
	}
	a.unsaved = nil
	a.dirty, a.dirtyStatus = false, false
	return nil
}

func (a *App) handle(now time.Time, events []core.Event) {
	if len(events) == 0 {
		return
	}
	if !a.dirty || a.dirtyStatus {
		a.dirty, a.dirtyStatus, a.dirtySince = true, false, now
	}
	a.effects(now, events)
}

func (a *App) effects(now time.Time, events []core.Event) {
	for _, e := range events {
		a.handleConcierge(now, e)
		a.handleStartWork(now, e)
		a.handleMCP(now, e)
		a.handleUsageRecord(e)
		a.handleUsageHold(now, e)
		a.handleRemEnvs(now, e)
		a.handleHelperUpdate(e)
		a.handleHelperSilent(e)
		a.handleEngines(now, e)
		a.handleReach(now, e)
		a.handleQuitBento(e)
		a.handleHelperKeys(e)
		a.trackStartAsks(now, e)
		a.handleHookCheck(e)
		a.countAgentEvent(e)
		switch ev := e.(type) {
		case core.AgentStatusChanged:
			a.announce(now, ev.AgentID)
			a.agentTurnEnded(now, ev)
			a.turnWorkFollows(ev)
			a.askedTurnEnded(now, ev)
		case core.AgentWaitingChanged:
			a.announce(now, ev.AgentID)
		case core.AgentInterruptLogged:
			a.Notify.Log.Record(notify.Entry{At: now, Event: ev.Event, Key: string(ev.AgentID), Title: ev.Title, Where: ev.Cause})
		case core.SelectionChanged:
			if a.windowFocused {
				a.forgetShown(now)
			}
		case core.OverviewChanged:
			if a.windowFocused {
				a.forgetShown(now)
			}
		case core.KeptStayReadRequested:
			a.readKeptStay(ev.ID)
		case core.KeptSizesRequested:
			a.readKeptSizes()
		case core.SpaceWorktreeSaveRequested:
			layer := spacefile.Mine
			if ev.Project {
				layer = spacefile.Project
			}
			root := expandPath(a.Files, ev.Path)
			if err := spacefile.SetWorktree(a.Files, root, layer, spacefile.Worktree{Path: ev.WorktreePath}, []string{"path"}); err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".", SpacePath: ev.Path}})
			}
		case core.SpaceSettingRemoveRequested:
			a.removeSpaceSetting(now, ev)
		case core.SettingsChangeUndoRequested:
			a.undoChange(now, ev.Change)
		case core.ForwardRulesChanged:
			a.forwardRulesChanged(ev)
		case core.ForwardTypedRequested:
			a.forwardTyped(now, ev)
		case core.StopForwardingRequested:
			a.StopForward(ev.PaneID, ev.Port)
		case core.ForwardAgainRequested:
			a.forwardAgain(now, ev)
		case core.SpaceConfigSaveRequested:
			undo := a.personalCommandUndo(ev)
			if err := a.saveSpaceConfig(ev); err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title:     "Space settings not saved",
					Body:      spaceWriteWords(a.State.PlaceNameOfPath(ev.Path), expandPath(a.Files, ev.Path), err) + ". Agents use them until the app restarts.",
					Retry:     core.SaveSpaceConfig{Path: ev.Path, Command: ev.Command, Dir: ev.Dir, Effort: ev.Effort, Shared: ev.Shared},
					SpacePath: ev.Path,
				}})
			} else if undo != nil {
				a.plainClaudeNotice(now, ev, undo)
			}
		case core.ReviewSettingsChanged:
			a.rerank("")
		case core.SpaceReviewEditRequested:
			if err := a.editSpaceReview(ev); err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title:     "Review rules not saved",
					Body:      errSentence(err),
					Retry:     ev.Edit,
					SpacePath: ev.Path,
				}})
				break
			}
			a.rerank(ev.Path)
		case core.SpaceReviewEditsRequested:
			if err := a.editSpaceReviews(ev); err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title:     "Review rules not saved",
					Body:      errSentence(err),
					Retry:     ev.Cmd,
					SpacePath: ev.Path,
				}})
				a.rerank(ev.Path)
				break
			}
			a.rerank(ev.Path)
			if ev.Done != nil {
				a.apply(now, core.AddNotice{Notice: *ev.Done})
			}
		case core.OpenInSystemEditorRequested:
			if why := a.State.OnRemEnvWhy(ev.Path); why != "" {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not opened in the system editor", Body: why + ". Use bento's editor instead."}})
				break
			}
			if a.OpenFile != nil {
				_ = a.OpenFile(expandPath(a.Files, ev.Path))
			}
		case core.OpenInBentoRequested:
			a.openInBento(now, ev)
		case core.ScratchRequested:
			a.newScratch(now, ev)
		case core.OpenLinkRequested:
			if why := a.State.OnRemEnvWhy(ev.Target); why != "" && strings.HasPrefix(ev.Target, "/") && (ev.System || ev.Kind == core.LinkURL) {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Not opened on this Mac", Body: why + "."}})
				break
			}
			a.openLink(ev)
		case core.ChangesRefreshRequested:
			a.readFailedAgain(ev.WorktreeID)
			a.refreshChanges(ev.WorktreeID)
		case core.FilesRefreshRequested:
			a.refreshFiles(ev.WorktreeID)
		case core.CommitRequested:
			a.commit(now, ev)
		case core.CommitCancelRequested:
			a.cancelCommit(ev.WorktreeID)
		case core.PushRequested:
			a.readOutgoing(ev.WorktreeID)
		case core.PushConfirmed:
			a.runPush(now, ev.WorktreeID, pushOptions{pullFirst: ev.PullFirst, force: ev.Force}, nil, nil)
		case core.PushCancelRequested:
			a.cancelPush(ev.WorktreeID)
		case core.SaveGitIdentityRequested:
			a.saveGitIdentity(now, ev)
		case core.PushInTerminalRequested:
			a.pushInTerminal(now, ev)
		case core.OpenURLRequested:
			a.OpenURL(ev.URL)
		case core.BentoCommandAsked:
			a.installBentoCommand(ev)
		case core.FeedbackPostAsked:
			a.postFeedback(ev)
		case core.SuggestionCounted:
			a.countSuggestion(ev)
		case core.StarAskRequested:
			a.askForStar()
		case core.StarRequested:
			a.star(now)
		case core.UnstarRequested:
			a.unstar(now)
		case core.StarAskShown:
			a.countStarShown()
		case core.StarAnsweredEvent:
			a.countStarAnswer(ev.Answer)
		case core.ChangesActionRequested:
			a.changesAction(now, ev)
		case core.PasteFilesRequested:
			a.pasteFiles(ev)
		case core.FileRenameRequested:
			a.renameFile(ev)
		case core.FileCreateRequested:
			a.createFile(ev)
		case core.TreeDeleteRequested:
			a.deleteTreeFiles(ev)
		case core.RestoreRequested:
			a.restoreDeleted(ev)
		case core.ScratchDeleteRequested:
			a.deleteScratch(ev)
		case core.ScratchRestoreRequested:
			a.restoreScratch(ev)
		case core.UndoPasteRequested:
			a.undoPaste(ev)
		case core.StopPasteRequested:
			a.stopPaste(ev)
		case core.CopyTreeFilesRequested:
			a.copyTreeFiles(ev)
		case core.ShowInFinderRequested:
			a.showInFinder(ev)
		case core.RevertRequested:
			a.revert(ev)
		case core.UndoRevertRequested:
			a.undoRevert(ev)
		case core.PROpened:
			a.refreshPRDetail(ev.WorktreeID, ev.Number)
		case core.BranchReviewRequested:
			a.readFailedAgain(ev.WorktreeID)
			a.readBranch(ev.WorktreeID)
		case core.PRRefreshRequested:
			a.readFailedAgain(ev.WorktreeID)
			if sp, _, ok := a.worktreeOf(ev.WorktreeID); ok {
				a.refreshPulls(sp.ID)
			}
			a.refreshThen(ev.WorktreeID, func() { a.readBranch(ev.WorktreeID) })
			if _, wt, ok := a.worktreeOf(ev.WorktreeID); ok && wt.PR.Number > 0 {
				a.refreshPRDetail(wt.ID, wt.PR.Number)
			}
			if _, wt, ok := a.worktreeOf(ev.WorktreeID); ok && ev.Number > 0 && ev.Number != wt.PR.Number {
				a.refreshPRDetail(wt.ID, ev.Number)
			}
		case core.PRActionRequested:
			a.prAction(now, ev.Action)
		case core.CIActionRequested:
			a.ciAction(now, ev.Action)
		case core.IssueActionRequested:
			a.issueAction(now, ev.Action)
		case core.IssueCreateRequested:
			a.issueCreate(now, ev.Create)
		case core.PRCreateRequested:
			a.createPR(now, ev.Create)
		case core.PRCreateCancelRequested:
			a.cancelCreatePR(ev.WorktreeID)
		case core.PRAttachRequested:
			a.attachToPR(now, ev.Attach)
		case core.AgentSettingsUseRequested:
			a.useOffer(ev.Offer)
		case core.GitHubLoginRequested:
			a.login(now)
		case core.GitHubLogoutRequested:
			a.logout(now)
		case core.OutboxChanged:
			a.deliverOutbox(now, ev.AgentID)
		case core.NotesChanged:
			a.syncTurnNotes(ev.AgentID)
		case core.RewakeChanged:
			a.syncRewake(ev.AgentID)
		case core.TypedRan:
			a.recordRan(now, ev)
		case core.TypedUndone:
			a.recordTyped(now, ev.Sentence, "undone", nil)
		case core.TypedMisread:
			a.recordMisread(now, ev)
		case core.SentenceNoted:
			a.recordNoted(now, ev)
		case core.TypedSettingRequested:
			a.applyTypedSetting(now, ev)
		case core.ThreadsDone:
			a.announceThreadsDone(now, ev)
		case core.SpaceCreateAsked:
			a.createSpace(now, ev.Create)
		case core.AddDroppedAsked:
			a.addDropped(ev.AddDropped)
		case core.FirstTaskStarted:
			if ev.Link {
				a.countFirstTaskLink()
			}
		case core.AgentLearned:
			a.agentLearned(ev.Word)
		case core.AgentInstallAsked:
			a.installAgent(ev)
		case core.SpaceCloneCancelled:
			a.cancelSpaceClone(ev.Path)
		case core.SpaceCreated:
			a.spaceCreated(now, ev)
			if sp, ok := a.State.Space(ev.ID); ok {
				a.recordKnownRepos(sp)
			}
			a.decideGit(now, ev.ID)
		case core.SpaceSandboxChanged:
			a.spaceSandboxChanged(now, ev)
		case core.SandboxTryRequested:
			a.sandboxTryRequested(now, ev.SpaceID)
		case core.SandboxTryStarted:
			a.startTry(now, ev.PaneID)
		case core.SandboxTryEnded:
			a.sandboxTryEnded(now, ev)
		case core.StopFixRequested:
			a.fixStop(now, ev)
		case core.StopFixUndoRequested:
			a.undoStopFix(now, ev.Undo)
		case core.SpaceAccountChanged:
			a.saveSpaceAccount(now, ev)
		case core.WorktreesRefreshRequested:
			a.refreshWorktrees(ev.SpaceID)
		case core.SignInOpened:
			a.openSignIn(now, ev.AccountID, ev.From, ev.SignOut, ev.RemEnv)
		case core.SignInClosed:
			if r := a.signIn; r != nil && r.id == ev.AccountID {
				a.dropSignIn(now, r)
			}
		case core.TabOpened:
			if s, ok := a.parked[ev.PaneID]; ok && ev.Parked {
				a.unpark(now, ev.PaneID, s)
				a.Notify.Log.Record(notify.Entry{At: now, Event: "undo", Key: string(ev.PaneID)})
				break
			}
			switch ev.Kind {
			case core.PaneAgent:
				a.startAgent(now, ev.PaneID, ev.Resume)
			case core.PaneTask:
				a.startTask(now, ev.PaneID)
			case core.PaneRun:
				a.startRun(now, ev.PaneID)
			}
		case core.PaneOpened:
			if s, ok := a.parked[ev.PaneID]; ok && ev.Parked {
				a.unpark(now, ev.PaneID, s)
				break
			}
			if ev.Kind == core.PaneAgent {
				a.startAgent(now, ev.PaneID, ev.Resume)
			}
		case core.WorktreeRequested:
			a.requestCreate(now, ev)
		case core.CreateCancelRequested:
			a.cancelCreate(ev)
		case core.CreateInTerminalRequested:
			a.createInTerminal(now, ev)
		case core.OutputTabRequested:
			a.openOutputTab(now, ev)
		case core.ComposeRequested:
			a.composeAction(now, ev)
		case core.RunRequested:
			a.startRun(now, ev.PaneID)
		case core.ScriptAnswered:
			a.scriptAnswered(now, ev)
		case core.GitHubLinkOpenRequested:
			a.openGitHubLink(now, ev)
		case core.PaneScriptsAnswered:
			a.paneScriptsAnswered(now, ev)
		case core.PaneScriptsSettled:
			a.paneScriptsSettled(now, ev)
		case core.TeamSettingsChanged:
			a.teamChanged(now, ev.SpaceID)
		case core.TeamChangesAllowed:
			a.teamAllowed(now, ev)
		case core.RepoTrustChanged:
			a.repoTrustChanged(now, ev)
		case core.TeamAnswerUndone:
			a.teamAnswerUndone(now, ev)
		case core.TeamTakenOut:
			a.teamTakenOut(now, ev)
		case core.ShellRunAgainRequested:
			a.runAgain(now, ev)
		case core.PastBentoAddRequested:
			a.addPastBentoLine(ev.PaneID)
		case core.PastBentoRestartRequested:
			a.restartPastBento(ev)
		case core.RunStopRequested:
			a.stopRun(ev.PaneID)
		case core.SpaceRunChanged:
			a.saveSpaceRun(now, ev)
		case core.SpaceLookChanged:
			a.saveSpaceLook(now, ev)
		case core.ComposeProfilesRequested:
			a.setComposeProfiles(now, ev)
		case core.ComposeHiddenRequested:
			a.setComposeHidden(now, ev)
		case core.LogsRetargeted:
			a.restartLogs(ev.PaneID)
		case core.FetchMainRequested:
			a.fetchByHand(now, ev.SpaceID)
		case core.UseMacMainThereRequested:
			a.useMacMainThere(ev.WorktreeID)
		case core.BringRemEnvMainRequested:
			a.bringRemEnvMain(ev.WorktreeID)
		case core.AddRemoteRequested:
			a.addRemoteByHand(ev)
		case core.UpdateFromMainRequested:
			a.updateFromMain(now, ev.WorktreeID, ev.How, ev.Background)
		case core.MergeWithAgentRequested:
			a.mergeWithAgent(now, ev.WorktreeID, ev.Rebase, ev.Ref, ev.To)
		case core.FixConflictsRequested:
			a.fixConflicts(now, ev)
		case core.UpdateAbortRequested:
			a.abortUpdate(now, ev)
		case core.UpdateUndoRequested:
			a.undoUpdate(ev)
		case core.FreshnessSettingsChanged:
			a.freshnessSettingsChanged()
		case core.SettingsChanged:
			a.applyConnectionReuse()
			a.settingsChangedForges()
		case core.AccountsChanged:
			a.rebindAccounts()
			a.writeTypedWrappers()
			a.keysChanged()
			if a.agents.known || a.agents.looking {
				a.RefreshInstalledAgents()
			}
		case core.WorktreeRemoved:
			a.closeOrphans()
		case core.WorktreeRemoveRequested:
			if a.sawRemoval != nil {
				a.sawRemoval(ev)
			}
			a.requestRemoval(now, ev)
		case core.RemoveAskEnded:
			a.removeAskEnded(ev)
		case core.WorktreeRestoreRequested:
			a.restoreRemoved(now, ev)
		case core.CutShortPutBackRequested:
			a.putBackCutShortOf(ev.ID)
		case core.KeptDeleteRequested:
			a.deleteKeptNow(now, ev)
		case core.UndoReplaceRequested:
			a.undoReplace(ev)
		case core.SetFolderAsideRequested:
			a.setFolderAside(ev)
		case core.SetAsideRestoreRequested:
			a.restoreSetAside(ev.Folder)
		case core.WorktreeRestored:
			a.resumeRestored(now, ev.ID)
		case core.WorktreeTabsClosed:
			for _, id := range ev.AgentIDs {
				a.Notify.Forget(now, id)
			}
			a.closeOrphans()
		case core.RemovalCancelRequested:
			a.cancelRemoval(ev.SpaceID)
		case core.MoveRequested:
			a.requestMove(now, ev)
		case core.MoveCancelRequested:
			a.cancelMove(ev.WorktreeID)
		case core.MoveBackRequested:
			a.moveBack(ev.NoticeID)
		case core.RemoveInTerminalRequested:
			a.removeInTerminal(now, ev)
		case core.BranchDeleteRequested:
			a.deleteBranch(ev)
		case core.AgentDetached:
			for _, id := range ev.AgentIDs {
				a.Notify.Forget(now, id)
			}
			a.typedEnded(ev.PaneID)
		case core.PaneKeyMoved:
			if a.State.OpencodePane(ev.PaneID) {
				a.moveProviderKeys(now, ev.PaneID)
			} else {
				a.moveKey(now, ev.PaneID)
			}
		case core.StartNowRequested:
			a.startNow(now, ev.PaneID)
		case core.HeldAgentStartRequested:
			if ev.Once != "" {
				a.heldOnce[ev.PaneID] = ev.Once
			}
			a.startAgent(now, ev.PaneID, false)
		case core.ContinueByHandRequested:
			a.continueByHand(now, ev)
		case core.MoveAgentRequested:
			a.moveAgent(now, ev)
		case core.MoveInterruptAsked:
			a.moveInterrupt(now, ev.Panes)
		case core.MoveEndsTyped:
			a.moveEndsTyped(now, ev.Panes)
		case core.MoveEscWatch:
			a.moveEscElsewhere(now, ev.PaneID)
		case core.MoveWaitPut:
			a.logWaitingMove(ev.PaneID, "asked by "+a.moveAskedBy(ev.PaneID))
			a.moveBaseRead(ev.PaneID)
		case core.MoveAsksAgain:
			a.moveAsksAgain(now, ev)
		case core.MoveStopAsked:
			a.moveStopProcess(now, ev.PaneID)
		case core.MoveOnUsersWord:
			a.logMoveOnUsersWord(ev)
		case core.MoveConvWatchAsked:
			a.watchMoveConversation(ev)
		case core.MoveOnConversationsWord:
			a.logMoveOnConversationsWord(ev)
		case core.MoveLinkTryAsked:
			a.moveTryLink(ev.PaneID)
		case core.MoveEmptyWorktreeRequested:
			a.moveEmptyWorktree(now, ev)
		case core.WorktreeMoveCancelAsked:
			a.moveEmptyCancelAsked(ev.WorktreeID)
		case core.WorktreeMoveCut:
			if m := ev.Move; m.Agent != nil {
				pc := m.Agent.Continue
				pc.Phase = m.Phase
				a.continueCutOff(core.ContinueDidntRun{PaneID: m.Agent.Pane, Agent: m.Agent.Name, Continue: pc})
				break
			}
			a.moveEmptyCutOff(ev.Move)
		case core.ContinueRequested:
			a.runContinue(now, ev)
		case core.ContinueCancelled:
			a.continueCancelled(ev)
		case core.MoveCancelAsked:
			a.moveCancelAsked(ev)
		case core.ContinueDidntRun:
			a.continueCutOff(ev)
		case core.MoveSettleAsked:
			a.settleCutMove(ev)
		case core.AgentsSlept:
			a.agentsSlept(now, ev.PaneIDs)
		case core.AgentsWoke:
			a.agentsWoke(now, ev.PaneIDs)
		case core.PaneRestartRequested:
			p, ok := a.anyPane(ev.PaneID)
			if !ok {
				break
			}
			if ev.Retry {
				a.retryShared(now, ev.PaneID)
			}
			if p.Kind == core.PaneAgent {
				if ev.Carry != nil {
					a.carryThenStart(now, ev.PaneID, *ev.Carry, !ev.Fresh)
					break
				}
				a.startAgent(now, ev.PaneID, !ev.Fresh)
			} else if p.Kind == core.PaneRun {
				a.startRun(now, ev.PaneID)
			} else if _, ok := a.sessions.lookup(ev.PaneID); ok {
				_, gone := a.closeSession(ev.PaneID)
				a.closeSandboxedAfter(ev.PaneID, gone)
				delete(a.sbx.starting, ev.PaneID)
			} else if p.InSandbox {
				delete(a.sbx.starting, ev.PaneID)
				delete(a.remEnvsState().shellStopped, ev.PaneID)
				a.looksAgain(ev.PaneID)
			} else {
				a.looksAgain(ev.PaneID)
			}
		case core.ShellRestartRequested:
			a.restartShell(ev)
		case core.TabClosed:
			a.closedWhileStopped(ev.PaneIDs)
			for _, id := range ev.PaneIDs {
				delete(a.startEnds, id)
			}
			for _, id := range ev.PaneIDs {
				a.endForwards(id)
			}
			for _, id := range ev.AgentIDs {
				a.Notify.Forget(now, id)
			}
			if ev.Interrupt {
				panes := ev.InterruptPanes
				if len(panes) == 0 {
					panes = ev.PaneIDs
				}
				a.interruptParked(panes)
			}
			a.logClose(now, ev.ID, ev.PaneIDs, ev.Parked, func(r core.RecentTab) bool { return r.TabID == ev.ID })
			a.closeOrphans()
			a.endGoneSignInWaits()
			a.continuesLeft()
		case core.PaneClosed:
			if ev.AgentID != "" {
				a.Notify.Forget(now, ev.AgentID)
			}
			if ev.Interrupt {
				a.interruptParked([]core.ID{ev.PaneID})
			}
			a.endForwards(ev.PaneID)
			a.endGoneSignInWaits()
			a.logClose(now, ev.TabID, []core.ID{ev.PaneID}, ev.Parked, func(r core.RecentTab) bool {
				return r.FromTabID == ev.TabID && r.PaneID == ev.PaneID
			})
			a.closeOrphans()
			a.continuesLeft()
		case core.ParkedExpired:
			for _, id := range ev.PaneIDs {
				a.Notify.Log.Record(notify.Entry{At: now, Event: "expired", Key: string(id)})
			}
			a.closeOrphans()
		case core.SpaceClosed:
			a.spaceClosed(ev)
		case core.SpaceReopened:
			a.spaceReopened(now, ev.ID)
		case core.SpaceCloseExpired:
			a.endSpace(ev.ID)
		case core.SandboxedPanesRestartRequested:
			a.restartLeftBehind(ev.SpaceID)
		case core.UnsandboxedStartRequested:
			if a.sbx.once == nil {
				a.sbx.once = map[core.ID]bool{}
			}
			a.sbx.once[ev.PaneID] = true
			a.startAgent(now, ev.PaneID, true)
		case core.SandboxStartCancelled:
			a.cancelStart(now, ev.PaneID)
		case core.StartCancelled:
			a.startCancelled(now, ev)
		case core.SignInChanged:
			a.signedInNow(now, ev)
		case core.PlanSignInStarted:
			a.startPlanRun(ev.ID)
		case core.PlanSignInStopped:
			a.stopPlanRun(ev.ID, ev.Drop)
		case core.PlanSignInReadAsked:
			if acc, ok := a.State.Account(ev.Account); ok {
				a.readSignInAs(acc, ev.Place, signInReason{cause: core.SignInLooked}, nil)
			}
		case core.PaneSignInHanded:
			a.handSignIn(ev.PaneID)
		case core.SandboxServiceRestartRequested:
			a.restartService(ev.SpaceID, ev.Name)
		case core.UsageRefreshRequested:
			a.accts.codexAsked = time.Time{}
			a.accts.opencodeAsked = time.Time{}
		case core.PlanLimitsAsked:
			a.askPlanLimits(now, ev)
		case core.UsageTold:
			a.ringUsageTold(now, ev)
		case core.UsageAlert:
			a.ringUsage(now, ev)
			switch ev.Kind {
			case core.UsageLimitReached:
				a.apply(now, core.AccountRanOut{AccountID: ev.AccountID, Limit: ev.Limit})
			case core.UsageWindowReset:
				a.apply(now, core.AccountBack{AccountID: ev.AccountID, Limit: ev.Limit})
			}
		case core.NotificationTestRequested:
			a.ringTest(now)
		case core.PingsGone:
			a.noticesGone(now, ev)
		case core.NotificationSettingsRequested:
			a.openNotificationSettings(now)
		case core.NotificationsTurnOnRequested:
			a.turnOnNotifications(now)
		case core.LocalNetworkSettingsRequested:
			if a.LocalNetworkSettings != nil {
				if err := a.LocalNetworkSettings(); err != nil {
					a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Local Network settings did not open", Body: errSentence(err)}})
				}
			}
		}
	}
	a.Log = append(a.Log, events...)
	if len(a.Log) > LogLimit {
		a.Log = a.Log[len(a.Log)-LogLimit:]
	}
}

func (a *App) toast(ev notify.Event) (notify.Toast, bool) {
	if strings.HasPrefix(string(ev.Key), "card:") {
		return a.cardToast(ev.Key)
	}
	return a.agentToast(ev)
}

func (a *App) now() time.Time {
	if a != nil && a.World.Now != nil {
		return a.World.Now()
	}
	return time.Now()
}

func (a *App) heard(now time.Time, ev agent.Event) {
	if a.trying(ev.PaneID) {
		a.firstHook(ev.PaneID)
		a.startHooked(now, ev.PaneID)
		a.tryHeard(ev)
		return
	}
	if ev.Hook == agent.HookTitle {
		a.codexTitled(now, ev)
		return
	}
	if ev.Hook == agent.HookPassword {
		a.passwordTold(now, ev)
		return
	}
	if s := a.sessions.get(ev.PaneID); s != nil {
		a.settleTyped(s)
	}
	a.firstHook(ev.PaneID)
	a.startHooked(now, ev.PaneID)
	a.settingsHeard(ev)
	if ev.PaneID == core.CallerConcierge {
		a.conciergeHook(now, ev)
		return
	}
	if ev.Hook == agent.HookClipboard {
		a.copyFromSandbox(ev)
		return
	}
	if ev.Hook == agent.HookBrowser {
		a.browserFromSandbox(now, ev)
		return
	}
	if ev.Hook == agent.HookBlocked {
		a.blockedInSandbox(now, ev)
		return
	}
	if s, ok := a.parked[ev.PaneID]; ok {
		if ev.AgentID == "" {
			s.parkedNews = append(s.parkedNews, ev)
		}
		return
	}
	a.moveEscHook(now, ev)
	a.applyHook(now, ev)
	a.checkImagesTaken(now, ev)
	a.checkPromptConfirmed(now, ev)
	a.blocksFromHook(now, ev)
	if agent.Committing(ev) {
		a.noteCommitting(now, ev)
	}
	if ev.Hook == agent.HookPostToolUse || ev.Hook == agent.HookStop {
		if _, wt, _, ok := a.State.Pane(ev.PaneID); ok {
			a.refreshIfLoaded(wt.ID)
			a.readDirty(wt.ID)
			a.recheckFiles(wt.ID, nil)
			if ev.Hook == agent.HookStop {
				a.readFreshness(wt.ID)
			}
			if agent.Pushed(ev) || agent.WroteToGitHub(ev) {
				if _, _, p, ok := a.State.Pane(ev.PaneID); ok {
					if ag, ok := a.State.Agent(p.AgentID); ok {
						a.notePush(now, wt.ID, pendingPush{by: ag.Name, agentID: ag.ID, paneID: ev.PaneID, waiting: true})
					}
				}
			}
		}
	}
}
