package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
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
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/blocks"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/perf"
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

const ResumeGrace = 10 * time.Second

type TerminalStarter func(opts term.Options) (*term.Session, error)

type App struct {
	foreground  func(pane core.ID) (argv []string, pid int, ok bool)
	secretsOnce sync.Once
	secretStore secretStore
	actor       analytics.Actor
	startsAsked startsAsked
	movesAsked  map[core.ID]analytics.Actor
	loopSeq     uint64
	State       *core.State
	closing     context.Context
	closeDone   context.CancelFunc

	cardSecrets    cardSecrets
	Clock          func() time.Time
	teamHookFailed map[core.ID]bool

	World
	opened openRepos

	outboxTexts map[core.ID]*outboxText

	store store.Store
	hooks *agent.Receiver

	OnOutput            func()
	codexStarts         map[core.ID]*codexStart
	carrying            map[core.ID]int
	carries             int
	boot                bootQueue
	sleep               sleepState
	starts              map[core.ID]*startTrack
	Perf                *perf.Sampler
	PerfVisible         bool
	perf                perfState
	mcp                 managedMCP
	Worktrees           worktree.Tool
	verdicts            *localcmd.VerdictReader
	Notify              *notify.Notifier
	windowFocused       bool
	noticesDrawn        map[core.ID]time.Time
	accountNoticesDrawn map[core.ID]string
	toastFailedSaid     bool
	soundAt             time.Time
	dockShown           int
	dockSaid            bool
	OverviewHandsAt     time.Time
	HandsAt             time.Time
	shellInteg          atomic.Bool
	shellOutputs        map[core.ID][]shellOutput
	outputsSwept        time.Time
	Background          func(func())
	usage               usagePoll
	usageRec            usageRecording
	outside             outsideReading
	accountUsage        accountPolls
	remote              remoteImages
	changes             changesCache
	compose             composeCache
	shellEnv            shellEnv
	agents              agentsFound
	models              map[core.AgentKind]*modelDefault
	opencodeModels      map[string]*opencodeModelList
	macCfg              macConfigRead
	reverts             reverts
	commitRuns          map[core.ID]*commitRun
	commitsAfterSaves   map[core.ID]core.CommitRequested
	heads               editorHeads
	blames              editorBlames
	pulls               pullsCache
	gitlabForges        atomic.Pointer[forge.Providers]
	glabHosts           []string
	renewMu             sync.Mutex
	glabInstalled       bool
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
	uncommitted         dirtyCache
	repos               repoCache
	remotes             remoteReads
	texts               textCache
	editor              editorFiles
	wtWatch             worktreeWatch
	searches            searches
	lang                langServers
	images              imageCache
	diagrams            diagramCache
	DiagramBudget       int
	look                terminalLook
	commits             commitsCache
	busy                busySet
	rankGen             int

	ConciergeShown bool
	Unsaved        func(wt core.ID) []string
	Updates        BentoUpdates
	RestartBento   func()
	RestartUpdated func()
	updatesDone    []doneUpdate
	bentoRestart   *pendingRestart
	updateReady    bool
	updateErr      string
	ApprovalWait   time.Duration
	AwayAfter      time.Duration
	conc           conciergeRuntime
	mcpx           mcpRuntime
	mcpv           mcpViews
	cmdv           commandViews
	ghChecks       map[core.ID]*githubChecks

	sbx          sandboxRuntime
	catalogue    catalogueRuntime
	keys         keys
	said         apiSaid
	passOnFailed sync.Once
	holds        holdGates
	accts        accountsUI

	sessions        map[core.ID]*session
	carriedIn       map[core.ID]json.RawMessage
	blocksAt        time.Time
	turnNotes       turnNotes
	mainGit         mainGits
	PathReads       func(read func())
	pathFacts       pathFacts
	openers         openers
	linkIndexes     map[core.ID]linkIndexAt
	parked          map[core.ID]*session
	configMu        sync.Mutex
	configOverrides map[string]spaceconfig.Agent
	goodConfigs     map[string]lastGood
	goodKept        map[string]string
	staleSaid       map[core.ID]string
	spaceSettings   spaceSettingsCache
	changeBy        *changeBy
	pickChecks      map[core.ID]int
	rowReads        map[core.ID]bool
	folderChecks    map[core.ID]int
	rowStops        map[core.ID]context.CancelFunc
	pullTabs        map[core.ID]bool
	afterDelivery   map[core.ID]func()
	spaceClones     map[string]*spaceClone
	noLend          map[core.ID]bool
	continues       map[core.ID]*continueRun
	forksSeen       map[core.ID]forkSeen
	committing      map[core.ID]time.Time
	spaceFiles      map[core.ID]string
	localChecked    map[core.ID]bool
	defaults        defaultBranches
	deciding        atomic.Int32
	lastCommits     lastCommits
	scriptWaits     map[core.ID][]func(now time.Time, run bool)
	ranOnce         map[string]bool
	heldOnce        map[core.ID]string
	tasks           map[core.ID]func(now time.Time, code int)
	signIn          *sheetRun
	signInGen       uint64
	signInRetrying  bool
	claudeAuth      claudeAuthLook
	pluginReady     atomic.Bool
	signInLooks     map[core.ID]*signInLook
	addDrafts       map[core.ID]addDraft

	dirtySince time.Time
	dirty      bool
	savedAt    time.Time
	saveCost   time.Duration
	suggest    suggestState
	Log        []core.Event
}

type session struct {
	term                           *term.Session
	run                            agents.Session
	agent                          bool
	ending                         bool
	resume                         bool
	started                        time.Time
	gitCommon                      string
	codex                          agent.CodexController
	codexRun                       *codexStart
	codexSending                   bool
	typingImages                   bool
	imagesUnsure                   *unsureImages
	codexFailed                    core.ID
	codexProblem                   bool
	codexShellProblem              bool
	badThread                      string
	exited                         bool
	fallback                       bool
	shared                         []string
	titled                         bool
	termTitle                      string
	blocks                         *blocks.Scanner
	shellCodex                     bool
	typedOpencode                  *typedOpencodeRun
	foreground                     string
	armed                          bool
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
	subagents                      map[string]time.Time
	asked                          string
	parkedNews                     *agent.Event
	keyAt, outAt, cmdAt, lastEndAt time.Time
	outSeen                        uint64
	cmdOpen, waiting, waitRead     bool
	stopping                       bool
	lost                           *lostEnd
	typed                          *typedWatch
	typedAt                        time.Time
	fg                             *typedWatch
}

const LogLimit = 1000

const (
	UsagePoll     = 5 * time.Minute
	UsageRetry    = 5 * time.Minute
	UsageRetryMax = 20 * time.Minute
	UsageTimeout  = 30 * time.Second
)

var UsageAfterStop = 30 * time.Second

type usagePoll struct {
	next     time.Time
	inflight bool
	failures int

	mu      sync.Mutex
	results []usageResult
}

type usageResult struct {
	snap core.UsageSnapshot
	err  error
}

func New(st store.Store, hooks *agent.Receiver, w World) (*App, error) {
	state, err := st.Load()
	if err != nil {
		return nil, fmt.Errorf("loading state: %w", err)
	}
	return NewFrom(st, state, hooks, w), nil
}

func NewFrom(st store.Store, state *core.State, hooks *agent.Receiver, w World) *App {
	state.Upgrade()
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
	a := &App{State: state, World: w, store: st, hooks: hooks, sessions: map[core.ID]*session{}, parked: map[core.ID]*session{}, configOverrides: map[string]spaceconfig.Agent{}, goodConfigs: map[string]lastGood{}, staleSaid: map[core.ID]string{}, spaceFiles: map[core.ID]string{}, localChecked: map[core.ID]bool{}, scriptWaits: map[core.ID][]func(time.Time, bool){}, ranOnce: map[string]bool{}, heldOnce: map[core.ID]string{}, tasks: map[core.ID]func(time.Time, int){}, Notify: notify.New(), windowFocused: true, changes: changesCache{results: make(chan func(), 256)}}
	a.closing, a.closeDone = context.WithCancel(context.Background())
	a.Worktrees = worktree.Tool{Git: a.gitRepo, Files: w.Files}
	a.Notify.Describe = a.describeNotification
	a.Notify.Log = w.NotifyLog
	if hooks != nil {
		hooks.SetKey(a.keyFor)
		hooks.SetTyped(a.answerTyped)
		hooks.SetAnthropic(a.gatewayProxy)
		hooks.SetResponses(a.responsesProxy)
		hooks.SetConnect(a.agentConnect)
		hooks.SetLoginTyped(a.loginTyped)
	}
	a.writePlugin()
	a.setupMCP()
	a.syncMCPSettings()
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
	a.apply(now, core.SetWindowFocused{Focused: focused})
	if focused {
		a.lookAgainForConcierge(now)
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
	if a.State.WaitKindOf(&ag) == core.WaitHold {
		status = core.Blocked
	}
	if status == core.Done && a.State.WaitKindOf(&ag) == core.WaitCard {
		status = core.Working
	}
	a.Notify.Observe(ag.ID, status, a.visible(ag), a.windowFocused, now)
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
	switch {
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
	SpanWorktrees = "Worktrees"
	SpanAgents    = "Agents"
)

func (a *App) Start(ctx context.Context, now time.Time) {
	a.publishForges()
	a.readGlabHosts()
	a.applyConnectionReuse()
	if home, err := a.Files.UserHomeDir(); err == nil {
		a.State.MacHome = home
	}
	tracer := telemetry.Tracer(ctx, "bento/app")
	wctx, span := tracer.Start(ctx, SpanWorktrees, trace.WithAttributes(attribute.Int("spaces", len(a.State.Spaces))))
	for _, sp := range a.State.Spaces {
		_, s := tracer.Start(wctx, "Listing worktrees", trace.WithAttributes(telemetry.Detail(sp.Name), attribute.String("path", sp.Path)))
		a.importWorktrees(now, sp.ID, "")
		s.End()
	}
	span.End()
	a.afterWorktrees(now)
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

func (a *App) afterWorktrees(now time.Time) {
	a.installShellIntegration()
	a.migrateAgentCommands(now)
	a.migrateMCPRules()
	a.fileSpaces(now)
	a.migrateAccounts(now)
	a.apply(now, core.SayAgentsAskDefault{At: now})
	a.apply(now, core.RecordNewSpaceAgentMigrated{At: now})
	a.sayOldHooks()
	a.loadUsageRecord()
	a.apply(now, core.ResumeNav{})
	a.checkAllPlacedFiles()
	a.sweepSandboxes()
	a.closeLeftSignIns(now)
	a.sweepKept()
	a.cardsAnnouncedBefore()
	a.apply(now, core.AgentsRestarted{})
	a.rebuildHoldGates()
	a.apply(now, core.ShellsRestarted{})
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
	dir := expandHome(a.Files, sp.Path)
	tool := a.Worktrees
	finish := a.startBusy(core.RefreshWorktrees{SpaceID: spaceID})
	a.background(func() {
		list, err := tool.List(dir)
		found := make([]core.WorktreeInfo, 0, len(list))
		for _, w := range list {
			found = append(found, core.WorktreeInfo{Branch: w.Branch, Path: w.Path, Main: w.Main})
		}
		a.post(func() {
			finish(err != nil)
			sp, ok := a.State.Space(spaceID)
			if !ok {
				return
			}
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not refresh the worktrees of " + sp.Name, Body: err.Error()}})
				return
			}
			a.apply(now, core.ImportWorktrees{SpaceID: spaceID, Found: found, By: core.ImportByHand})
		})
	})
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
	if a.StartTerminal == nil {
		return
	}
	_, wt, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	shell := a.Shell
	if shell == "" {
		shell = a.Files.Getenv("SHELL")
	}
	if shell == "" {
		shell = "/bin/sh"
	}
	env := append(gitcmd.UserEnv(), core.NoTrackEnv(a.State.Settings.AskNotToTrack)...)
	env = append(env, a.ExtraEnv...)
	s, err := a.StartTerminal(term.Options{Command: shell, Args: []string{"-lc", p.Command}, Dir: dirOrHome(a.Files, wt.Path), Cols: 80, Rows: 24, Env: env, OnOutput: a.OnOutput})
	if err != nil {
		return
	}
	a.sessions[paneID] = &session{term: s, started: now}
}

func (a *App) Terminal(paneID core.ID) agents.Terminal {
	if paneID == core.CallerConcierge {
		return a.conciergeTerminal()
	}
	a.sawPane(paneID)
	if s, ok := a.sessions[paneID]; ok {
		return s.terminal()
	}
	if st, ok := a.still(paneID); ok {
		return st
	}
	if a.StartTerminal == nil {
		return nil
	}
	_, wt, p, ok := a.State.Pane(paneID)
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
		if !a.sbx.starting[paneID] {
			if a.sbx.starting == nil {
				a.sbx.starting = map[core.ID]bool{}
			}
			a.sbx.starting[paneID] = true
			a.startSandboxed(a.now(), paneID, sandbox.KindShell, false)
		}
		return nil
	}
	noTrack := a.State.Settings.AskNotToTrack
	env := append([]string{"BENTO_PANE_ID=" + string(paneID)}, core.NoTrackEnv(noTrack)...)
	env = append(env, a.ExtraEnv...)
	if a.hooks != nil {
		url := a.hooks.Register(paneID)
		l := agent.Launch{Files: a.Files, HookURL: url, UserSettings: a.UserSettings, NoTrack: noTrack}
		env = append(env, "BENTO_HOOK_URL="+url, "BENTO_CLAUDE_SETTINGS="+l.Settings(), "BENTO_CODEX_ARGS="+l.CodexArgs())
		env = append(env, a.typedEnv(a.ShellIntegrationDir, a.TypedHelper)...)
	}
	opts := term.Options{Dir: shellStartDir(a.Files, wt.Path, p), Cols: 80, Rows: 24, Env: env, OnOutput: a.OnOutput, Preload: a.loadHistory(paneID)}
	if st, ok := a.shellIntegration(); ok {
		opts.Command, opts.Args = a.shellPath(), st.Args
		opts.Env = append(opts.Env, st.Env...)
	}
	s, err := a.StartTerminal(opts)
	if err != nil {
		return nil
	}
	a.sessions[paneID] = &session{term: s, started: a.now()}
	return s
}

func (a *App) startLogs(paneID core.ID, wt core.Worktree, p core.Pane) *term.Session {
	shell := a.Shell
	if shell == "" {
		shell = a.Files.Getenv("SHELL")
	}
	if shell == "" {
		shell = "/bin/sh"
	}
	root := expandHome(a.Files, wt.Path)
	env := append(core.NoTrackEnv(a.State.Settings.AskNotToTrack), a.ExtraEnv...)
	s, err := a.StartTerminal(term.Options{Command: shell, Args: []string{"-lc", a.logsCommand(root, p)}, Dir: dirOrHome(a.Files, root), Cols: 80, Rows: 24, Env: env, OnOutput: a.OnOutput})
	if err != nil {
		return nil
	}
	a.sessions[paneID] = &session{term: s, started: a.now()}
	return s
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
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneShell {
		return
	}
	text := strings.TrimSpace(s.term.History())
	if text == "" {
		return
	}
	if err := a.Files.MkdirAll(a.HistoryDir, 0o755); err != nil {
		return
	}
	_ = a.Files.WriteFile(a.historyFile(paneID), []byte(text), 0o644)
}

func (a *App) stopAgentProcess(paneID core.ID) (gone func()) {
	waits := []func(){a.cancelCodexStart(paneID)}
	if old, ok := a.sessions[paneID]; ok {
		waits = append(waits, a.releaseCodex(old))
		_ = old.close()
		delete(a.sessions, paneID)
	}
	waits = append(waits, a.closeSandboxed(paneID))
	return func() {
		for _, w := range waits {
			w()
		}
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

func (a *App) startAgent(now time.Time, paneID core.ID, resume bool) {
	if a.agentRunner() == nil {
		return
	}
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneAgent {
		return
	}
	a.unqueue(paneID)
	delete(a.carrying, paneID)
	if a.holdsCommand(now, sp, p, resume) {
		return
	}
	if resume && a.keptFor(sp, wt, paneID) {
		resume = false
	}
	a.beginStart(now, paneID, resume)
	a.stopAgentProcess(paneID)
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
		if kind := a.State.AgentTypeOf(command); !core.AgentRunsIn(kind.Name(), a.paneSandbox(sp, p).Type) {
			err := notInSandbox(errors.New(core.NotInSandboxYet(a.State.AgentTypeName(kind))))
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
	if err == nil && p.AgentPick != "" {
		cfg.Command = p.AgentPick
		if a.PickedProgram != nil {
			cfg.Command = a.PickedProgram(p.AgentPick)
		}
	}
	if err == nil && a.AgentProgram != nil {
		cfg.Command = a.AgentProgram(cfg.Command)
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
	if ag, ok := a.State.AgentForPane(paneID); ok {
		a.apply(now, core.SetAgentName{AgentID: ag.ID, Name: kind.Name(), SpaceRuns: p.AgentPick == ""})
	}
	controlled := (a.StartController != nil || a.StartCodex != nil) && agent.CanControlSession(agent.Launch{Files: a.Files, AgentKind: kind, Command: cfg.Command})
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
				gone := errors.New(kind.Name() + "'s conversation " + fork + ", which this tab goes on with, has no transcript on this Mac, so it can't go on here; bento starts no new one in its place")
				a.apply(now, core.SetPaneStart{PaneID: paneID, Error: gone.Error(), Conversation: true})
				a.agentStartFailed(paneID, gone)
				return
			}
		}
	}
	if resume && !controlled && (agent.IsClaudeCommand(cfg.Command) || agent.IsBareCodex(cfg.Command)) {
		if !exists(kind, p.SessionID) {
			if a.State.ConversationSaved(paneID) {
				gone := conversationGone(paneID, kind, "has no transcript on this Mac, so it can't be resumed")
				a.apply(now, gone)
				a.agentStartFailed(paneID, errors.New(gone.Error))
				return
			}
			resume = false
		}
	}
	l := agent.Launch{Files: a.Files, AgentKind: kind, Command: cfg.Command, SessionID: p.SessionID, Resume: resume, ForkFrom: fork, PaneID: paneID, Dir: dir, UserSettings: a.UserSettings, Shell: a.Shell, PluginDir: a.pluginDir()}
	l.MustResume = resume && a.State.ConversationSaved(paneID)
	l.Effort, l.EffortFrom = paneEffort(p, cfg)
	l.Model = p.Model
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
	l.Key, _ = a.handOverKey(paneID, a.State.AgentTypeOf(cfg.Command), sp, true, resume)
	pending, fromConcierge := pendingWorktree{}, false
	if !resume {
		pending, fromConcierge = a.pendingWorktreeFor(sp, wt, paneID)
		l.PermissionMode = pending.mode
	}
	if a.hooks != nil {
		tools := a.State.Settings.Concierge.Agents != core.AgentsNone && a.ConciergeDir != ""
		tok := a.hooks.Issue(paneID, tools)
		l.HookURL = tok.HookURL(a.hooks.Base())
		if a.State.Settings.Channels {
			l.Channel = a.ChannelBinary
		}
		if tools {
			l.ToolsURL = tok.ToolsURL(a.hooks.Base())
			l.MCPConfig = concierge.Config(l.ToolsURL)
		}
	}
	l.ManagedMCP = a.managedMCPOn()
	a.startMCP(&l, paneID, sp, wt, kind, dir)
	if a.hooks != nil && agent.ControllerPublishesHooks(kind) {
		l.DecidePermission = a.hooks.DecidePermission
		l.Instructions = a.hooks.PromptContext(paneID)
	}
	if a.startControlledPane(now, paneID, l, rel, resume, func() {
		if fromConcierge {
			a.handOver(a.now(), paneID, pending)
		}
	}) {
		return
	}
	resolved := l.Resolve(agent.Provenance{Command: core.CommandFromAgents})
	a.setPaneCommand(paneID, agent.Explain(resolved.Invocation))
	a.setToolScope(paneID, allSpaces)
	st := agents.Start{Pane: paneID, Kind: kind, Launch: l, Cols: 80, Rows: 24}
	a.stillInto(paneID, &st)
	run, err := a.agentRunner().Start(context.Background(), st)
	if err != nil {
		a.apply(now, core.SetPaneStart{PaneID: paneID, Error: err.Error(), At: now})
		if term.IsMissingProgram(err) {
			err = notInstalled(err)
		}
		a.agentStartFailed(paneID, err)
		return
	}
	a.apply(now, core.SetPaneStart{PaneID: paneID, Dir: rel, At: now, ManagedMCP: l.MCPLeftOut(), NoEffort: noEffort})
	sess := &session{run: run, agent: true, resume: resume, started: now}
	a.sessions[paneID] = sess
	a.claudeStarting(now, paneID, resume, p.SessionID)
	if fromConcierge {
		a.handOver(now, paneID, pending)
	}
}

func (a *App) holdsCommand(now time.Time, sp core.Space, p core.Pane, resume bool) bool {
	held := ""
	if sp.UnseenCommand != "" && p.AgentPick == "" {
		if cfg, err := a.agentConfig(sp); err == nil && strings.TrimSpace(cfg.Command) == sp.UnseenCommand {
			held = sp.UnseenCommand
		}
	}
	if held == "" && p.AgentPick == "" && !resume && a.paneSandbox(sp, p).On() {
		if a.loadSpaceFile(now, sp.ID) == nil {
			sp, _ = a.State.Space(sp.ID)
		}
	}
	if held == "" && p.AgentPick == "" && !resume && !a.paneSandbox(sp, p).On() {
		once := a.heldOnce[p.ID]
		delete(a.heldOnce, p.ID)
		if sc := worktreeScript(a.Files, sp, core.ScriptAgent); sc.Text != "" && !a.scriptAllowed(sp, sc) && strings.TrimSpace(once) != strings.TrimSpace(sc.Text) {
			held = sc.Text
		}
	}
	if held != p.HeldCommand {
		a.apply(now, core.HoldPaneStart{PaneID: p.ID, Command: held})
	}
	if held != "" {
		a.pendingHeld(sp, p.ID)
	}
	return held != ""
}

func (a *App) pendingHeld(sp core.Space, paneID core.ID) {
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
	a.conc.worktrees[key] = pw
	held(paneID, "choose its command")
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
			a.closeSandboxed(id)
		}
	}
	for id := range a.sbx.starting {
		if _, _, _, ok := a.State.Pane(id); !ok {
			delete(a.sbx.starting, id)
		}
	}
	for id, s := range a.sessions {
		if _, _, _, ok := a.State.Pane(id); ok {
			continue
		}
		delete(a.sessions, id)
		if parked[id] {
			a.parked[id] = s
			continue
		}
		a.endSession(id, s)
	}
	for id, s := range a.parked {
		if _, _, _, ok := a.State.Pane(id); !ok && !parked[id] {
			delete(a.parked, id)
			a.closeSandboxed(id)
			a.endSession(id, s)
		}
	}
}

func (a *App) endSession(id core.ID, s *session) {
	a.releaseCodex(s)
	a.sweepShared(s)
	_ = s.close()
	delete(a.tasks, id)
	if a.HistoryDir != "" {
		_ = a.Files.Remove(a.historyFile(id))
	}
	a.forgetScreen(id)
	if a.hooks != nil {
		a.hooks.Unregister(id)
	}
	a.forgetToolScope(id)
}

func (a *App) interruptParked(paneIDs []core.ID) {
	for _, id := range paneIDs {
		if s, ok := a.sessions[id]; ok && s.agent && s.run != nil {
			_, _ = s.run.Interrupt()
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

func (a *App) Close() {
	a.closeDone()
	a.stopSignIns()
	a.closeSignIn()
	a.editor.writes.Wait()
	a.closeUsageRecord()
	a.closeOutside()
	a.closeCodexStarts()
	if a.conc.session != nil {
		_ = a.conc.session.close()
		a.releaseCodexNow(a.conc.session)
		a.conc.session = nil
	}
	a.conc.state, a.conc.checking = "", false
	a.ConciergeDir = ""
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
	now := a.now()
	for _, s := range a.parked {
		_ = s.close()
		a.releaseCodexNow(s)
	}
	a.parked = map[core.ID]*session{}
	for id, s := range a.sessions {
		a.recordShellDir(now, id, s)
		a.saveHistory(id, s)
		if s.agent && s.run != nil {
			a.saveScreen(id, s.run.Terminal().Screen())
		}
		_ = s.close()
		a.releaseCodexNow(s)
		delete(a.sessions, id)
	}
	for id, st := range a.boot.stills {
		a.saveScreen(id, st.Screen())
		_ = st.Close()
		delete(a.boot.stills, id)
	}
	a.closeKept()
	a.stopMonitors()
	a.stopWatchers()
	a.stopLang()
	a.stopAllSandboxes()
	a.stopServices()
	if a.hooks != nil {
		_ = a.hooks.Close()
	}
}

func (a *App) Running(paneID core.ID) bool {
	s, ok := a.sessions[paneID]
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
	if len(a.creations.typing) > 0 {
		defer a.taskTyped(now, cmd)
	}
	if c, ok := cmd.(core.SetAnalytics); ok {
		a.setSharing(c.On)
	}
	if send, ok := cmd.(core.SendOutboxNow); ok {
		if ag, found := a.State.Agent(send.AgentID); found {
			if s := a.sessions[ag.PaneID]; s != nil {
				s.codexFailed = ""
			}
		}
	}
	if core.OnlyNotices(cmd) {
		a.effects(now, events)
		return
	}
	a.handle(now, events)
}

const refusedFor = 8 * time.Second

func (a *App) DispatchUser(now time.Time, cmd core.Command) error {
	defer a.acting(analytics.You)()
	err := a.Dispatch(now, cmd)
	var refused core.ValidationError
	if errors.As(err, &refused) && refused.Msg != "" {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: sentenceCase(refused.Msg), Until: now.Add(refusedFor)}})
	}
	return err
}

func sentenceCase(msg string) string {
	r, size := utf8.DecodeRuneInString(msg)
	out := string(unicode.ToUpper(r)) + msg[size:]
	if !strings.HasSuffix(out, ".") && !strings.HasSuffix(out, "?") {
		out += "."
	}
	return out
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
	a.tickSleep(now)
	a.tickBoot(now)
	a.tickStarts(now)
	a.tickKept(now)
	a.tickMergeRemovals(now)
	a.tickClosedSpaces(now)
	a.tickParked(now)
	a.tickSettles(now)
	a.tickTools(now)
	if due, ok := a.State.SeenDue(); ok && !now.Before(due) {
		a.apply(now, core.CheckSeen{})
	}
	a.tickConcierge(now)
	a.tickApprovals(now)
	a.tickOutside(now)
	a.tickUsage(now)
	a.tickAccountUsage(now)
	a.tickUsageClock(now)
	a.tickChanges(now)
	a.tickPulls(now)
	a.tickViewed(now)
	a.tickFreshness(now)
	a.tickPRSuggest(now)
	a.tickDirty(now)
	a.tickCompose(now)
	a.tickWatch(now)
	a.tickWorktreeWatch(now)
	a.tickLang(now)
	a.tickBackground(now)
	a.tickImagesUnsure(now)
	a.takeShellKeys(now)
	a.tickShellTitles(now)
	a.tickShellEnds(now)
	a.tickPastBento(now)
	a.tickCodexTitles(now)
	a.tickShellDirs(now)
	a.tickPerf(now)
	a.tickMeasure(now)
	a.tickVMs(now)
	a.tickCodexUsage(now)
	a.tickCodexBackends(now)
	a.tickSignIns(now)
	a.tickBlocks(now)
	for id, s := range a.sessions {
		if s.exited {
			continue
		}
		code, ok := s.exitCode()
		if !ok {
			continue
		}
		s.exited = true
		a.sweepShared(s)
		controlled := s.codex != nil || s.codexRun != nil
		a.releaseCodex(s)
		a.abandonStart(id, "exited before it could work")
		startBy, restart, starting := a.startEnding(id)
		a.endStart(now, id)
		if c, ok := a.sbx.containers[id]; ok {
			delete(a.sbx.containers, id)
			a.removeContainer(c)
		}
		if s.gitCommon != "" {
			c := sandboxContainer{pane: id, gitCommon: s.gitCommon, began: s.started}
			a.backgroundDone(func() { a.clearGitLock(c) })
		}
		if then, ok := a.tasks[id]; ok {
			delete(a.tasks, id)
			then(now, code)
			continue
		}
		if _, _, p, ok := a.State.Pane(id); ok && (p.Kind == core.PaneLogs || p.Kind == core.PaneRun) {
			if p.Kind == core.PaneRun {
				a.processEnded(now, id, s, p, code)
			}
			continue
		}
		if code == 0 && !a.State.Settings.CleanExitKeepsTab && !a.outboxWaits(id) {
			if _, ok := a.State.TabOfPane(id); ok {
				a.apply(now, core.ClosePane{PaneID: id, Now: true})
				continue
			}
		}
		if !s.agent {
			if _, _, p, ok := a.State.Pane(id); ok && p.Kind == core.PaneShell {
				a.processEnded(now, id, s, p, code)
			}
			continue
		}
		if ag, ok := a.State.AgentForPane(id); ok {
			a.apply(now, core.AgentSetStatus{AgentID: ag.ID, Status: core.Idle})
			s.subagents = nil
			a.apply(now, core.AgentSetSubagents{AgentID: ag.ID})
		}
		if _, _, p, ok := a.State.Pane(id); ok && p.AccountFrom != "" && code != 0 && now.Sub(s.started) < ResumeGrace {
			a.apply(now, core.AccountRefused{PaneID: id, Line: s.run.LastLine()})
			if starting {
				a.startFailed(startBy, restart, accountCantBeUsed(errors.New("the account it moved to refused its session")))
			}
			continue
		}
		if s.resume && !controlled && !s.fallback && code != 0 && now.Sub(s.started) < ResumeGrace && a.State.ConversationSaved(id) {
			ag, _ := a.State.AgentForPane(id)
			gone := conversationGone(id, core.AgentKindOfName(ag.Name), fmt.Sprintf("couldn't be resumed (%s ended at once, exit %d)", core.AgentKindOfName(ag.Name).Name(), code))
			a.apply(now, gone)
			if starting {
				a.startFailed(startBy, restart, errors.New(gone.Error))
			}
			continue
		}
		if s.resume && !controlled && !s.fallback && code != 0 && now.Sub(s.started) < ResumeGrace {
			s.fallback = true
			a.apply(now, core.SetPaneSession{PaneID: id, SessionID: core.NewSessionID()})
			if a.sbx.fallback == nil {
				a.sbx.fallback = map[core.ID]bool{}
			}
			a.sbx.fallback[id] = true
			a.startAgent(now, id, false)
			if s, ok := a.sessions[id]; ok {
				s.fallback = true
			}
			continue
		}
		if starting {
			a.startFailed(startBy, restart, startExit(code, s))
		}
	}
	a.tickContinues(now)
	a.tickPings(now)
	a.tickMute(now)
	for _, ev := range a.Notify.Due(now) {
		a.ringDue(now, ev)
	}
	a.tickDock()
	if a.dirty && !now.Before(a.saveAt()) {
		err := a.Flush()
		a.savedAt = now
		return err
	}
	return nil
}

func (a *App) saveAt() time.Time {
	at := a.dirtySince.Add(SaveDebounce)
	if a.savedAt.IsZero() {
		return at
	}
	if next := a.savedAt.Add(min(SaveShare*a.saveCost, SaveMaxWait)); next.After(at) {
		return next
	}
	return at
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

func (a *App) commandsFor(ev agent.Event) []core.Command {
	if ev.SessionID != "" && !core.PlainSessionID(ev.SessionID) {
		slog.Warn("a hook's session id is no plain id: ignored", "pane", ev.PaneID, "hook", ev.Hook, "id", firstRunes(ev.SessionID, 80))
		ev.SessionID = ""
	}
	if s := a.sessions[ev.PaneID]; s != nil && ev.Hook != agent.HookStatusLine {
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
	var cmds []core.Command
	if !ag.Ready && ev.Hook != agent.HookSessionEnd {
		cmds = append(cmds, core.AgentReady{AgentID: ag.ID})
	}
	if _, _, p, found := a.State.Pane(ev.PaneID); found {
		if p.Kind == core.PaneShell && ev.Hook == agent.HookSessionEnd {
			return []core.Command{core.DetachAgent{PaneID: ev.PaneID}}
		}
		if followsSession(ev, p.SessionID) {
			cmds = append(cmds, core.SetPaneSession{PaneID: ev.PaneID, SessionID: ev.SessionID})
		}
	}
	if sub, own := a.followSubagent(ev, ag); own {
		return append(cmds, sub...)
	}
	if st, ok := agent.StatusOf(ev); ok && !(ev.Notification == agent.NotificationIdle && (ag.Status == core.Done || ag.Status == core.Interrupted)) {
		applied := a.followBackground(ev.At, ev, st)
		result := "applied"
		if !applied {
			result = "held"
		}
		a.logHook(ev.At, ev, ag, st, result)
		if applied {
			cmds = append(cmds, core.AgentSetStatus{AgentID: ag.ID, Status: st})
		}
	}
	if ev.Hook == agent.HookStop || ev.Hook == agent.HookSessionEnd {
		cmds = append(cmds, core.AgentSetRunning{AgentID: ag.ID, Running: ev.Running})
	}
	if w, ok := agent.Waiting(ev); ok && (ev.Hook != agent.HookNotification || ag.Waiting.Kind == core.WaitNone) {
		cmds = append(cmds, core.AgentSetWaiting{AgentID: ag.ID, Waiting: w})
	}
	if reply, ok := agent.Reply(ev); ok {
		set := core.AgentSetReply{AgentID: ag.ID, Reply: reply, Text: ev.Reply}
		set.Verdict, set.LeftLine = a.readVerdict(ev.At, ev.Reply)
		cmds = append(cmds, set)
	}
	if text, prompting, ok := agent.Activity(ev); ok {
		cmds = append(cmds, core.AgentSetActivity{AgentID: ag.ID, Activity: text, Prompting: prompting})
	}
	if ev.Hook == agent.HookPreToolUse && agent.Schedules(ev.ToolName) && !ag.Scheduled {
		cmds = append(cmds, core.AgentScheduled{AgentID: ag.ID})
	}
	if ev.Hook == agent.HookPostToolUse {
		cmds = append(cmds, core.AgentSetActivity{AgentID: ag.ID, Activity: ag.Activity, Prompting: false})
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
			} else {
				a.background(func() {
					rel, ok := relInsideResolved(a.Files, root, file)
					if !ok {
						return
					}
					a.post(func() {
						a.apply(a.now(), core.AgentEdited{AgentID: agentID, Path: filepath.ToSlash(rel)})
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
		cmds = append(cmds, core.AgentSetInfo{AgentID: ag.ID, Model: model, ContextUsed: ag.ContextUsed, Cost: ag.Cost, CostKnown: ag.CostKnown, APIDuration: ag.APIDuration})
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
		cmds = append(cmds, core.AgentPrompted{AgentID: ag.ID, Prompt: ev.Prompt, NewTurn: newTurn},
			core.UserWroteToCaller{Caller: ev.PaneID, At: ev.At, Prompt: true, NewTurn: newTurn})
		if s := a.sessions[ev.PaneID]; s != nil && !s.titled {
			s.titled = true
			cmds = append(cmds, core.AgentSetTitle{AgentID: ag.ID, Title: agent.Title(ev.Prompt)})
		}
		if _, wt, ok := a.worktreeOf(ag.WorktreeID); ok && wt.Unnamed {
			a.renameUnnamed(ev.At, wt.ID, ev.Prompt)
		}
	case agent.HookStatusLine:
		if ev.SessionName != "" {
			if s := a.sessions[ev.PaneID]; s != nil {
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
			cmds = append(cmds, core.AgentSetInfo{AgentID: ag.ID, Model: ev.Model, ContextUsed: ev.ContextUsed, Cost: cost, CostKnown: known, APIDuration: duration})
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
	if a.Usage != nil && !a.usage.inflight && !a.usage.next.IsZero() && (!ok || a.usage.next.Before(t)) {
		t, ok = a.usage.next, true
	}
	for _, n := range a.State.Notices {
		if !n.Until.IsZero() && !n.Held && (!ok || n.Until.Before(t)) {
			t, ok = n.Until, true
		}
	}
	if end, due := a.usageClockWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if at, due := a.outsideWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.accountUsageWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if at, due := a.conciergeSignInWake(); due && (!ok || at.Before(t)) {
		t, ok = at, true
	}
	if end, due := a.signInWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.blocksWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.nextParkedWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.settleWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.nextBootWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.sleepWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.startsWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.continueWake(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.State.NextClosedSpace(); due && (!ok || end.Before(t)) {
		t, ok = end, true
	}
	if end, due := a.shellWakeAt(); due && (!ok || end.Before(t)) {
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
		if err := w.Wait(); err != nil {
			return fmt.Errorf("saving state: %w", err)
		}
	}
	return nil
}

func (a *App) Flush() error {
	start := time.Now()
	err := a.store.Save(a.State)
	a.saveCost = time.Since(start)
	if err != nil {
		return fmt.Errorf("saving state: %w", err)
	}
	a.dirty = false
	return nil
}

func (a *App) handle(now time.Time, events []core.Event) {
	if len(events) == 0 {
		return
	}
	if !a.dirty {
		a.dirty, a.dirtySince = true, now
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
		a.trackStartAsks(e)
		a.countAgentEvent(e)
		switch ev := e.(type) {
		case core.AgentStatusChanged:
			a.announce(now, ev.AgentID)
			a.agentTurnEnded(now, ev)
			a.askedTurnEnded(now, ev)
		case core.AgentWaitingChanged:
			a.announce(now, ev.AgentID)
		case core.SelectionChanged:
			if a.windowFocused {
				a.forgetShown(now)
			}
		case core.OverviewChanged:
			if a.windowFocused {
				a.forgetShown(now)
			}
		case core.SpaceWorktreeSaveRequested:
			layer := spacefile.Mine
			if ev.Project {
				layer = spacefile.Project
			}
			if err := spacefile.SetWorktree(a.Files, expandPath(a.Files, ev.Path), layer, spacefile.Worktree{Path: ev.WorktreePath}, []string{"path"}); err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: err.Error(), SpacePath: ev.Path}})
			}
		case core.SpaceSettingRemoveRequested:
			a.removeSpaceSetting(now, ev)
		case core.SettingsChangeUndoRequested:
			a.undoChange(now, ev.Change)
		case core.SpaceConfigSaveRequested:
			undo := a.personalCommandUndo(ev)
			if err := a.saveSpaceConfig(ev); err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title:     "Space settings not saved",
					Body:      err.Error() + ". Agents use them until the app restarts.",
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
					Body:      err.Error() + ".",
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
					Body:      err.Error() + ".",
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
			if a.OpenFile != nil {
				_ = a.OpenFile(expandPath(a.Files, ev.Path))
			}
		case core.OpenInBentoRequested:
			a.openInBento(now, ev)
		case core.ScratchRequested:
			a.newScratch(now, ev)
		case core.OpenLinkRequested:
			a.openLink(ev)
		case core.ChangesRefreshRequested:
			a.refreshChanges(ev.WorktreeID)
		case core.FilesRefreshRequested:
			a.refreshFiles(ev.WorktreeID)
		case core.CommitRequested:
			a.commit(now, ev)
		case core.CommitCancelRequested:
			a.cancelCommit(ev.WorktreeID)
		case core.CommitOutputRequested:
			a.openCommitOutput(now, ev)
		case core.PushRequested:
			a.readOutgoing(ev.WorktreeID)
		case core.PushConfirmed:
			a.runPush(now, ev.WorktreeID, pushOptions{pullFirst: ev.PullFirst, force: ev.Force}, nil, nil)
		case core.PushCancelRequested:
			a.cancelPush(ev.WorktreeID)
		case core.PushInTerminalRequested:
			a.pushInTerminal(now, ev)
		case core.OpenURLRequested:
			a.OpenURL(ev.URL)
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
		case core.RevertRequested:
			a.revert(ev)
		case core.UndoRevertRequested:
			a.undoRevert(ev)
		case core.PROpened:
			a.refreshPRDetail(ev.WorktreeID, ev.Number)
		case core.BranchReviewRequested:
			a.readBranch(ev.WorktreeID)
		case core.PRRefreshRequested:
			if sp, _, ok := a.worktreeOf(ev.WorktreeID); ok {
				a.refreshPulls(sp.ID)
			}
			a.readBranch(ev.WorktreeID)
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
		case core.GitHubLoginRequested:
			a.login(now)
		case core.GitHubLogoutRequested:
			a.logout(now)
		case core.OutboxChanged:
			a.deliverOutbox(now, ev.AgentID)
			a.syncTurnNotes(ev.AgentID)
		case core.TypedRan:
			a.recordTyped(now, ev.Sentence, "ran", ev.Steps)
		case core.TypedUndone:
			a.recordTyped(now, ev.Sentence, "undone", nil)
		case core.TypedMisread:
			a.recordTyped(now, ev.Sentence, "misread", nil)
		case core.TypedSettingRequested:
			a.applyTypedSetting(now, ev)
		case core.ThreadsDone:
			a.announceThreadsDone(now, ev)
		case core.SpaceCreateAsked:
			a.createSpace(now, ev.Create)
		case core.SpaceCloneCancelled:
			a.cancelSpaceClone(ev.Path)
		case core.SpaceCreated:
			a.spaceCreated(now, ev)
			a.decideGit(now, ev.ID)
		case core.SpaceSandboxChanged:
			a.saveSpaceSandbox(now, ev)
		case core.SpaceAccountChanged:
			a.saveSpaceAccount(now, ev)
		case core.WorktreesRefreshRequested:
			a.refreshWorktrees(ev.SpaceID)
		case core.SignInOpened:
			a.openSignIn(now, ev.AccountID, ev.Typed, ev.From)
		case core.SignInReadAsked:
			a.readSignInAgain(ev.AccountID)
		case core.SignInClosed:
			if r := a.signIn; r != nil && r.id == ev.AccountID {
				a.dropSignIn(now, r)
			}
		case core.TabOpened:
			if s, ok := a.parked[ev.PaneID]; ok && ev.Parked {
				delete(a.parked, ev.PaneID)
				a.sessions[ev.PaneID] = s
				a.Notify.Log.Record(notify.Entry{At: now, Event: "undo", Key: string(ev.PaneID)})
				if news := s.parkedNews; news != nil {
					s.parkedNews = nil
					a.apply(now, a.commandsFor(*news)...)
				}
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
				delete(a.parked, ev.PaneID)
				a.sessions[ev.PaneID] = s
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
			a.openOutputTab(ev)
		case core.ComposeRequested:
			a.composeAction(now, ev)
		case core.RunRequested:
			a.startRun(now, ev.PaneID)
		case core.ScriptAnswered:
			a.scriptAnswered(now, ev)
		case core.GitAnswered:
			a.gitAnswered(now, ev)
		case core.GitHubLinkOpenRequested:
			a.openGitHubLink(now, ev)
		case core.PaneScriptsAnswered:
			a.paneScriptsAnswered(now, ev)
		case core.TeamSettingsChanged:
			a.teamChanged(now, ev.SpaceID)
		case core.TeamChangesAllowed:
			a.teamAllowed(now, ev)
		case core.TeamAnswerUndone:
			a.teamAnswerUndone(now, ev)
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
		case core.ComposeProfilesRequested:
			a.setComposeProfiles(now, ev)
		case core.ComposeHiddenRequested:
			a.setComposeHidden(now, ev)
		case core.LogsRetargeted:
			a.restartLogs(ev.PaneID)
		case core.FetchMainRequested:
			a.fetchByHand(now, ev.SpaceID)
		case core.AddRemoteRequested:
			a.addRemoteByHand(ev)
		case core.UpdateFromMainRequested:
			a.updateFromMain(now, ev.WorktreeID, ev.How, ev.Background)
		case core.MergeWithAgentRequested:
			a.mergeWithAgent(now, ev.WorktreeID, ev.Rebase)
		case core.UpdateAbortRequested:
			a.abortUpdate(now, ev.WorktreeID)
		case core.UpdateUndoRequested:
			a.undoUpdate(ev)
		case core.FreshnessSettingsChanged:
			a.freshnessSettingsChanged()
		case core.SettingsChanged:
			a.applyConnectionReuse()
			a.publishForges()
		case core.AccountsChanged:
			a.rebindAccounts()
			if a.agents.known || a.agents.looking {
				a.RefreshInstalledAgents()
			}
		case core.WorktreeRemoved:
			a.closeOrphans()
		case core.WorktreeRemoveRequested:
			a.requestRemoval(now, ev)
		case core.WorktreeRestoreRequested:
			a.restoreRemoved(now, ev)
		case core.WorktreeRestored:
			a.resumeRestored(now, ev.ID)
		case core.MergeRemovalKept:
			a.tellKept(now, ev)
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
		case core.ContinueRequested:
			a.runContinue(now, ev)
		case core.ContinueCancelled:
			a.continueCancelled(ev)
		case core.ContinueDidntRun:
			a.continueCutOff(ev)
		case core.AgentsSlept:
			a.agentsSlept(now, ev.PaneIDs)
		case core.AgentsWoke:
			a.agentsWoke(now, ev.PaneIDs)
		case core.PaneRestartRequested:
			_, _, p, ok := a.State.Pane(ev.PaneID)
			if !ok {
				break
			}
			if p.Kind == core.PaneAgent {
				if ev.Carry != nil {
					a.carryThenStart(now, ev.PaneID, *ev.Carry, !ev.Fresh)
					break
				}
				a.startAgent(now, ev.PaneID, !ev.Fresh)
			} else if p.Kind == core.PaneRun {
				a.startRun(now, ev.PaneID)
			} else if s, ok := a.sessions[ev.PaneID]; ok {
				_ = s.close()
				delete(a.sessions, ev.PaneID)
				a.closeSandboxed(ev.PaneID)
				delete(a.sbx.starting, ev.PaneID)
			} else if p.InSandbox {
				delete(a.sbx.starting, ev.PaneID)
			}
		case core.TabClosed:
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
			a.continuesLeft()
		case core.PaneClosed:
			if ev.AgentID != "" {
				a.Notify.Forget(now, ev.AgentID)
			}
			if ev.Interrupt {
				a.interruptParked([]core.ID{ev.PaneID})
			}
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
		case core.SandboxServiceRestartRequested:
			a.restartService(ev.SpaceID, ev.Name)
		case core.UsageRefreshRequested:
			a.scheduleUsage(now)
			a.accts.codexAsked = time.Time{}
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
			if a.NotificationSettings != nil {
				if err := a.NotificationSettings(); err != nil {
					a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Notification settings did not open", Body: err.Error() + "."}})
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
	if ev.Hook == agent.HookTitle {
		a.codexTitled(now, ev)
		return
	}
	a.firstHook(ev.PaneID)
	a.startHooked(now, ev.PaneID)
	if ev.PaneID == core.CallerConcierge {
		a.conciergeHook(now, ev)
		return
	}
	if ev.Hook == agent.HookClipboard {
		a.copyFromSandbox(ev)
		return
	}
	if ev.Hook == agent.HookBlocked {
		a.blockedInSandbox(now, ev)
		return
	}
	if s, ok := a.parked[ev.PaneID]; ok {
		if ev.AgentID == "" {
			s.parkedNews = &ev
		}
		return
	}
	a.apply(now, a.commandsFor(ev)...)
	a.checkImagesTaken(now, ev)
	a.noteGitWrite(now, ev)
	if agent.Committing(ev) {
		a.noteCommitting(now, ev)
	}
	if ev.Hook == agent.HookStop {
		a.scheduleUsage(now.Add(UsageAfterStop))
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
