package app

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const AgentStartsAtOnce = 4

const AgentStartSettles = 3 * time.Second

func startsAtOnce(pressure string) int {
	switch pressure {
	case "critical":
		return 1
	case "warn":
		return 2
	}
	return AgentStartsAtOnce
}

type bootQueue struct {
	drawn       bool
	queue       []core.ID
	starting    map[core.ID]time.Time
	read        map[core.ID]*spaceAhead
	stills      map[core.ID]*term.Session
	listing     int
	onDisk      map[core.ID]bool
	envPending  bool
	attach      []core.ID
	attachReady []readyAttach
	done        time.Time
	queued      int
	deferred    bool
	shell       shownShell
	pressure    string
	pressureAt  time.Time
}

type NewEmulator func(cols, rows int) (term.Emulator, error)

func (a *App) StartDeferred(ctx context.Context, now time.Time) {
	a.noteThisMac()
	a.noteHelperBeta()
	a.findKept()
	a.noteKeptAtStart()
	a.restoreKept()
	a.renewalGate()
	if a.WindowMayOpen != nil {
		a.WindowMayOpen()
	}
	tracer := telemetry.Tracer(ctx, "bento/app")
	beforeCtx, before := tracer.Start(ctx, SpanBeforeAgents)
	step := func(name string, f func()) {
		_, s := tracer.Start(beforeCtx, name)
		f()
		s.End()
	}
	step("Code hosts", func() {
		a.publishForges()
		a.readGlabHosts()
		a.readGHHosts()
		a.loadDetectedHosts()
	})
	step("Plan sign-ins", a.readPlanSignIns)
	step("Sandbox sign-in", a.LookForSandboxSignIn)
	step("Connection reuse", a.applyConnectionReuse)
	step("Worktree listings", a.listWorktreesLater)
	a.afterWorktrees(now, step)
	before.End()
	_, span := tracer.Start(ctx, SpanAgents)
	n := a.resumeAgents(now, func(paneID core.ID, _ string) {
		a.boot.queue = append(a.boot.queue, paneID)
	})
	a.makeStills(a.boot.queue)
	a.boot.queued = n
	a.boot.deferred = true
	a.sortQueue()
	a.sleepAtLaunch(now)
	a.takeKeptOutOfLine()
	for _, id := range a.boot.queue {
		if st, ok := a.startOf(id); !ok || !st.Active() {
			a.queueStart(now, id, false)
		}
	}
	for _, id := range a.boot.attach {
		if st, ok := a.startOf(id); !ok || !st.Active() {
			a.queueStart(now, id, false)
		}
	}
	a.boot.queued = len(a.boot.queue) + len(a.boot.attach)
	a.noteQueue(now)
	a.lookOnDisk()
	a.lookManagedMCP()
	a.adoptShellEnv(ctx)
	a.startShownShells(now)
	span.SetAttributes(attribute.Int("agents", n), telemetry.Detail(fmt.Sprintf("%d queued", n)))
	span.End()
	a.remindMuted(now)
}

func (a *App) startShownShells(now time.Time) {
	a.readLastTabGrid()
	_, tab, ok := a.State.TabHomeOf(a.State.ShownTab())
	if !ok {
		return
	}
	var shells []core.ID
	for i := range tab.Panes {
		if p := &tab.Panes[i]; p.Kind == core.PaneShell && p.AgentID == "" {
			shells = append(shells, p.ID)
		}
	}
	for _, id := range shells {
		if a.Terminal(id) != nil && a.boot.shell.pane == "" {
			a.boot.shell = shownShell{pane: id, at: now}
		}
	}
}

type shownShell struct {
	pane core.ID
	at   time.Time
}

func (a *App) ShownShell() (started time.Time, drew, ok bool) {
	sh := a.boot.shell
	if sh.pane == "" {
		return time.Time{}, false, false
	}
	s, in := a.sessions.lookup(sh.pane)
	if !in {
		return sh.at, false, true
	}
	t, _ := s.terminal().(interface{ Drew() bool })
	return sh.at, t != nil && t.Drew(), true
}

func (a *App) FirstFrameDrawn() { a.boot.drawn = true }

func (a *App) QueuedAgents() int { return a.boot.queued }

func (a *App) AgentsStarted() (time.Time, bool) {
	return a.boot.done, !a.boot.done.IsZero()
}

func (a *App) listWorktreesLater() {
	tool := a.Worktrees
	for _, sp := range a.State.Spaces {
		if sp.Path == "" {
			continue
		}
		id, dir := sp.ID, expandHome(a.Files, sp.Path)
		a.boot.listing++
		a.background(func() {
			list, err := tool.List(dir)
			if err == nil && !sp.NoGit {
				a.defaults.keep(id, tool.DefaultBranch(dir))
			}
			a.post(func() {
				a.boot.listing--
				now := a.now()
				if err == nil {
					a.reconcileWorktrees(now, id, list, "")
				}
				if a.boot.listing == 0 {
					a.apply(now, core.ResumeNav{})
				}
			})
		})
	}
}

func (a *App) makeStills(panes []core.ID) {
	if a.NewEmulator == nil || len(panes) == 0 {
		return
	}
	stills := make([]*term.Session, len(panes))
	kept := make([]string, len(panes))
	for i, paneID := range panes {
		kept[i] = a.keptTermOf(paneID)
	}
	sideBySide("making agents' last screens", len(panes), func(i int) {
		stills[i] = a.newStill(a.loadScreen(panes[i], kept[i]))
	})
	for i, paneID := range panes {
		a.keepStill(paneID, stills[i])
	}
}

const bootReaders = 8

func sideBySide(what string, n int, each func(i int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(bootReaders, n) {
		wg.Add(1)
		crash.Go(what, func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				each(i)
			}
		})
	}
	wg.Wait()
}

func (a *App) makeStill(paneID core.ID, sc *term.Screen) {
	a.keepStill(paneID, a.newStill(sc))
}

func (a *App) newStill(sc *term.Screen) *term.Session {
	cols, rows := 80, 24
	if sc != nil {
		cols, rows = sc.Cols, sc.Rows
	}
	emu, err := a.NewEmulator(cols, rows)
	if err != nil {
		return nil
	}
	return term.NewStill(emu, cols, rows, sc)
}

func (a *App) keepStill(paneID core.ID, st *term.Session) {
	if st == nil {
		return
	}
	if a.boot.stills == nil {
		a.boot.stills = map[core.ID]*term.Session{}
	}
	a.boot.stills[paneID] = st
}

func (a *App) sortQueue() {
	rank := map[core.ID]int{}
	shown := a.State.ShownTab()
	activeWT := a.State.ActiveWorktreeID
	recent := map[core.ID]int{}
	for i, r := range a.State.Recent {
		if _, ok := recent[r.TabID]; !ok {
			recent[r.TabID] = i
		}
	}
	for _, id := range a.boot.queue {
		_, wt, _, ok := a.State.Pane(id)
		if !ok {
			continue
		}
		tab := a.tabOfPane(wt, id)
		r := 3_000_000
		switch {
		case tab == shown:
			r = 0
		case wt.ID == activeWT:
			r = 1
		default:
			if i, ok := recent[tab]; ok {
				r = 2 + i
			}
		}
		rank[id] = r
	}
	slices.SortStableFunc(a.boot.queue, func(x, y core.ID) int { return rank[x] - rank[y] })
}

func (a *App) tabOfPane(wt core.Worktree, paneID core.ID) core.ID {
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			if p.ID == paneID {
				return t.ID
			}
		}
	}
	return ""
}

func (a *App) toFront(paneID core.ID) {
	i := slices.Index(a.boot.queue, paneID)
	if i <= 0 {
		return
	}
	a.boot.queue = slices.Delete(a.boot.queue, i, i+1)
	a.boot.queue = slices.Insert(a.boot.queue, 0, paneID)
}

func (a *App) startNow(now time.Time, paneID core.ID) {
	if !slices.Contains(a.boot.queue, paneID) {
		return
	}
	if a.boot.starting == nil {
		a.boot.starting = map[core.ID]time.Time{}
	}
	a.boot.starting[paneID] = now
	a.startAgent(now, paneID, true)
	a.noteQueue(now)
}

func (a *App) unqueue(paneID core.ID) {
	if i := slices.Index(a.boot.queue, paneID); i >= 0 {
		a.boot.queue = slices.Delete(a.boot.queue, i, i+1)
	}
}

func (a *App) tickBoot(now time.Time) {
	if !a.boot.drawn {
		return
	}
	a.attachKept(now)
	if a.managedMCPPending() || a.boot.envPending {
		return
	}
	for id, st := range a.boot.stills {
		if _, _, _, ok := a.State.Pane(id); !ok {
			_ = st.Close()
			delete(a.boot.stills, id)
		}
	}
	for id, at := range a.boot.starting {
		if a.startSettled(id, at, now) {
			delete(a.boot.starting, id)
		}
	}
	a.startShown(now)
	for len(a.boot.starting) < startsAtOnce(a.memoryPressure(now)) {
		id, ok := a.nextToStart()
		if !ok {
			break
		}
		if a.boot.starting == nil {
			a.boot.starting = map[core.ID]time.Time{}
		}
		a.boot.starting[id] = now
		a.startAfterRead(now, id)
	}
	a.noteQueue(now)
	if len(a.boot.queue) == 0 && len(a.boot.attach) == 0 && len(a.boot.starting) == 0 && a.boot.done.IsZero() {
		a.boot.done = now
	}
}

func (a *App) startAfterRead(now time.Time, id core.ID) {
	sp, _, _, ok := a.State.Pane(id)
	if !ok || sp.Path == "" {
		a.startAgent(now, id, true)
		return
	}
	gen := a.stopGen[id]
	a.background(func() {
		read := a.readForStart(sp)
		a.post(func() {
			if _, _, _, ok := a.State.Pane(id); !ok || a.stopGen[id] != gen {
				delete(a.boot.starting, id)
				return
			}
			a.startWithRead(id, true, read)
		})
	})
}

func (a *App) readForStart(sp core.Space) *spaceAhead {
	if sp.Path == "" {
		return nil
	}
	read := readSpaceAhead(a.Files, sp, a.askGitLocal, a.localStore)
	read.config = a.readConfigOf(sp.Path)
	return read
}

func (a *App) startWithRead(id core.ID, resume bool, read *spaceAhead) {
	if a.boot.read == nil {
		a.boot.read = map[core.ID]*spaceAhead{}
	}
	a.boot.read[id] = read
	a.startAgent(a.now(), id, resume)
	delete(a.boot.read, id)
}

func (a *App) readAheadFor(pane core.ID, sp core.Space) *spaceAhead {
	if !sp.SandboxFiled {
		delete(a.boot.read, pane)
	}
	return a.boot.read[pane]
}

func (a *App) adoptShellEnv(ctx context.Context) {
	if a.AdoptEnv == nil {
		return
	}
	a.boot.envPending = true
	_, span := telemetry.Tracer(ctx, "bento/app").Start(ctx, "Shell environment")
	a.background(func() {
		env := a.userShellEnv()
		span.End()
		a.post(func() {
			if env != nil {
				a.AdoptEnv(env)
			}
			a.boot.envPending = false
			a.lookForBentoCommand()
		})
	})
}

func (a *App) lookOnDisk() {
	paths := map[core.ID]string{}
	for _, id := range a.boot.queue {
		if _, wt, _, ok := a.State.Pane(id); ok && wt.Path != "" {
			paths[wt.ID] = expandHome(a.Files, wt.Path)
		}
	}
	a.background(func() {
		found := map[core.ID]bool{}
		for id, p := range paths {
			if _, err := a.Files.Stat(p); err == nil {
				found[id] = true
			}
		}
		a.post(func() { a.boot.onDisk = found })
	})
}

func (a *App) nextToStart() (core.ID, bool) {
	for i, id := range a.boot.queue {
		_, wt, _, ok := a.State.Pane(id)
		if !ok {
			a.boot.queue = slices.Delete(a.boot.queue, i, i+1)
			return a.nextToStart()
		}
		if !a.mayStartListed(wt) {
			continue
		}
		a.boot.queue = slices.Delete(a.boot.queue, i, i+1)
		return id, true
	}
	return "", false
}

func (a *App) mayStartListed(wt core.Worktree) bool {
	return a.boot.listing == 0 || a.boot.onDisk[wt.ID] || !a.State.WorktreePlace(wt).FoldersOnThisMac()
}

func (a *App) takeKeptOutOfLine() {
	var line []core.ID
	for _, id := range a.boot.queue {
		if _, ok := a.keptAttachStep(id); ok {
			a.boot.attach = append(a.boot.attach, id)
			continue
		}
		line = append(line, id)
	}
	a.boot.queue = line
}

func (a *App) attachKept(now time.Time) {
	ids := a.boot.attach
	a.boot.attach = nil
	for _, id := range ids {
		a.attachAfterRead(id)
	}
}

func (a *App) attachAfterRead(id core.ID) {
	sp, _, _, ok := a.State.Pane(id)
	if !ok {
		return
	}
	gen := a.stopGen[id]
	a.background(func() {
		read := a.readConfigOf(sp.Path)
		a.post(func() {
			a.boot.attachReady = append(a.boot.attachReady, readyAttach{id: id, gen: gen, root: sp.Path, read: read})
		})
	})
}

type readyAttach struct {
	id   core.ID
	gen  int
	root string
	read *readConfig
}

const attachesATick = 4

func (a *App) tickAttaches() {
	n := 0
	for n < attachesATick && len(a.boot.attachReady) > 0 {
		r := a.boot.attachReady[0]
		a.boot.attachReady = a.boot.attachReady[1:]
		if _, _, _, ok := a.State.Pane(r.id); !ok || a.stopGen[r.id] != r.gen {
			continue
		}
		a.withConfigAhead(r.root, r.read, func() { a.startAgent(a.now(), r.id, true) })
		n++
	}
	if len(a.boot.attachReady) == 0 {
		a.boot.attachReady = nil
	}
}

func (a *App) startShown(now time.Time) {
	shown := a.State.ShownTab()
	if shown == "" {
		return
	}
	for i, id := range a.boot.queue {
		_, wt, _, ok := a.State.Pane(id)
		if !ok || a.tabOfPane(wt, id) != shown || !a.mayStartListed(wt) {
			continue
		}
		a.boot.queue = slices.Delete(a.boot.queue, i, i+1)
		if a.boot.starting == nil {
			a.boot.starting = map[core.ID]time.Time{}
		}
		a.boot.starting[id] = now
		a.startAfterRead(now, id)
		return
	}
}

func (a *App) placesFree(now time.Time) int {
	n := startsAtOnce(a.memoryPressure(now))
	for id, at := range a.boot.starting {
		if !a.startSettled(id, at, now) {
			n--
		}
	}
	return n
}

func (a *App) startSettled(id core.ID, at, now time.Time) bool {
	_, _, p, ok := a.State.Pane(id)
	if !ok {
		return true
	}
	ag, _ := a.State.AgentForPane(id)
	s, live := a.sessions.lookup(id)
	return startSettles(p, ag, live && !s.still(), now.Sub(at))
}

func startSettles(p core.Pane, ag core.Agent, drew bool, took time.Duration) bool {
	switch {
	case p.HeldCommand != "", p.StartError != "":
		return true
	case p.Sandbox.Phase == core.PhaseBlocked, p.Sandbox.Phase == core.PhaseNeedsGrant:
		return true
	case ag.Ready:
		return true
	case drew && took >= AgentStartSettles:
		return true
	}
	return took >= core.StartGivesUp
}

func (a *App) memoryPressure(now time.Time) string {
	if a.MemoryPressure == nil {
		return ""
	}
	if now.Sub(a.boot.pressureAt) >= time.Second || a.boot.pressureAt.IsZero() {
		a.boot.pressure, a.boot.pressureAt = a.MemoryPressure(), now
	}
	return a.boot.pressure
}

func (a *App) nextBootWake() (time.Time, bool) {
	if !a.boot.drawn || len(a.boot.starting) == 0 {
		return time.Time{}, false
	}
	var t time.Time
	for _, at := range a.boot.starting {
		end := at.Add(AgentStartSettles)
		if !end.After(a.now()) {
			end = at.Add(core.StartGivesUp)
		}
		if t.IsZero() || end.Before(t) {
			t = end
		}
	}
	return t, !t.IsZero()
}

func (a *App) still(paneID core.ID) (*term.Session, bool) {
	st, ok := a.boot.stills[paneID]
	if ok {
		a.toFront(paneID)
	}
	return st, ok
}

func (a *App) fromStill(paneID core.ID, opts *term.Options) {
	st, ok := a.boot.stills[paneID]
	if !ok {
		return
	}
	delete(a.boot.stills, paneID)
	sc := st.KeptScreen()
	opts.Placeholder = &sc
	opts.Typeahead = st.TakeTyped()
	opts.Cols, opts.Rows = st.Size()
	_ = st.Close()
}

func (a *App) stillInto(paneID core.ID, st *agents.Start) {
	s, ok := a.boot.stills[paneID]
	if !ok {
		return
	}
	delete(a.boot.stills, paneID)
	sc := s.KeptScreen()
	st.Still = &sc
	st.Typeahead = s.TakeTyped()
	st.Cols, st.Rows = s.Size()
	_ = s.Close()
}

func (a *App) screenFile(paneID core.ID) string {
	return filepath.Join(a.HistoryDir, string(paneID)+".screen")
}

const screenHeader = "bento-screen"

func (a *App) saveScreen(paneID core.ID, sc term.Screen) {
	if a.HistoryDir == "" || sc.Cols <= 0 || sc.Rows <= 0 {
		return
	}
	if err := a.Files.MkdirAll(a.HistoryDir, historyDirMode); err != nil {
		return
	}
	head := screenHead(sc, a.keptTermOf(paneID))
	dir, name, fsys := a.HistoryDir, filepath.Base(a.screenFile(paneID)), a.Files
	a.screens.save(paneID, func() {
		r, err := fsys.OpenRoot(dir)
		if err != nil {
			return
		}
		defer r.Close()
		_ = files.Replace(r, name, append([]byte(head), sc.VT...), historyFileMode)
	})
}

func screenHead(sc term.Screen, kept string) string {
	head := fmt.Sprintf("%s %d %d", screenHeader, sc.Cols, sc.Rows)
	if sc.Counted && kept != "" && !strings.ContainsAny(kept, " \n=") {
		head += fmt.Sprintf(" term=%s at=%d", kept, sc.At)
	}
	if sc.HasCursor {
		head += fmt.Sprintf(" cursor=%d,%d", sc.CursorRow, sc.CursorCol)
	}
	return head + "\n"
}

func parseScreenHead(head, kept string) (term.Screen, bool) {
	fields := strings.Fields(head)
	if len(fields) < 3 || fields[0] != screenHeader {
		return term.Screen{}, false
	}
	cols, err1 := strconv.Atoi(fields[1])
	rows, err2 := strconv.Atoi(fields[2])
	if err1 != nil || err2 != nil || cols <= 0 || rows <= 0 {
		return term.Screen{}, false
	}
	sc := term.Screen{Cols: cols, Rows: rows}
	var of string
	var at uint64
	var hasAt bool
	for _, f := range fields[3:] {
		key, val, _ := strings.Cut(f, "=")
		switch key {
		case "term":
			of = val
		case "at":
			n, err := strconv.ParseUint(val, 10, 64)
			at, hasAt = n, err == nil
		case "cursor":
			r, c, _ := strings.Cut(val, ",")
			row, err1 := strconv.Atoi(r)
			col, err2 := strconv.Atoi(c)
			if err1 == nil && err2 == nil && row >= 0 && col >= 0 {
				sc.CursorRow, sc.CursorCol, sc.HasCursor = row, col, true
			}
		}
	}
	if hasAt && of != "" && of == kept {
		sc.At, sc.Counted = at, true
	}
	return sc, true
}

func (a *App) keptTermOf(paneID core.ID) string {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return ""
	}
	if p.HelperTerm != "" {
		return p.HelperTerm
	}
	return p.RemEnvTerm
}

func (a *App) resumeKept(road *termRoad) {
	if road.pane == "" {
		return
	}
	had := a.keptTermOf(road.pane)
	if had == "" {
		return
	}
	if road.placeholder == nil {
		road.placeholder = a.takeKeptScreen(road.pane, had)
	}
	if sc := road.placeholder; sc != nil && sc.Counted {
		at := sc.At
		road.from, road.fromTerm = &at, had
	}
}

func (a *App) takeKeptScreen(pane core.ID, had string) *term.Screen {
	if st, ok := a.boot.stills[pane]; ok {
		delete(a.boot.stills, pane)
		sc := st.KeptScreen()
		_ = st.Close()
		return &sc
	}
	sc := a.loadScreen(pane, had)
	if _, _, p, ok := a.State.Pane(pane); sc != nil && ok && p.Kind != core.PaneAgent {
		a.forgetScreen(pane)
	}
	return sc
}

type keptScreens struct {
	mu     sync.Mutex
	writes map[core.ID]*keptScreen
}

type keptScreen struct {
	n    uint64
	file sync.Mutex
}

func (k *keptScreens) of(pane core.ID) *keptScreen {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.writes == nil {
		k.writes = map[core.ID]*keptScreen{}
	}
	s := k.writes[pane]
	if s == nil {
		s = &keptScreen{}
		k.writes[pane] = s
	}
	return s
}

func (k *keptScreens) save(pane core.ID, write func()) {
	s := k.of(pane)
	s.file.Lock()
	defer s.file.Unlock()
	k.mu.Lock()
	s.n++
	k.mu.Unlock()
	write()
}

func (k *keptScreens) removeUnlessSaved(pane core.ID, seen uint64, remove func()) {
	s := k.of(pane)
	s.file.Lock()
	defer s.file.Unlock()
	k.mu.Lock()
	n := s.n
	k.mu.Unlock()
	if n == seen {
		remove()
	}
}

func (k *keptScreens) seen(pane core.ID) uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	if s := k.writes[pane]; s != nil {
		return s.n
	}
	return 0
}

func (a *App) forgetScreen(paneID core.ID) {
	if a.HistoryDir == "" {
		return
	}
	fsys, path, seen := a.Files, a.screenFile(paneID), a.screens.seen(paneID)
	a.background(func() {
		a.screens.removeUnlessSaved(paneID, seen, func() { _ = fsys.Remove(path) })
	})
}

func (a *App) loadScreen(paneID core.ID, kept string) *term.Screen {
	if a.HistoryDir == "" {
		return nil
	}
	b, err := a.Files.ReadFile(a.screenFile(paneID))
	if err != nil {
		return nil
	}
	head, body, ok := strings.Cut(string(b), "\n")
	if !ok {
		return nil
	}
	sc, ok := parseScreenHead(head, kept)
	if !ok {
		return nil
	}
	if bentosWordsAlone(body) {
		a.forgetScreen(paneID)
		return nil
	}
	sc.VT = []byte(body)
	return &sc
}

var bentosStartWords = []string{"Bento's daemon ", "Bento couldn't ", "bento's helper ", "bento couldn't ", "bento's server on "}

const bentosWordsMax = 600

var escapes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b[()][0-9A-Za-z]|\x1b[=>78]`)

func bentosWordsAlone(vt string) bool {
	var b strings.Builder
	next := 2 * bentosWordsMax
	for rest := vt; ; {
		loc := escapes.FindStringIndex(rest)
		if loc == nil {
			b.WriteString(rest)
			break
		}
		b.WriteString(rest[:loc[0]])
		b.WriteByte(' ')
		rest = rest[loc[1]:]
		if b.Len() > next {
			if len(strings.Join(strings.Fields(b.String()), " ")) > bentosWordsMax {
				return false
			}
			next *= 2
		}
	}
	text := strings.Join(strings.Fields(b.String()), " ")
	if len(text) > bentosWordsMax {
		return false
	}
	for _, w := range bentosStartWords {
		if strings.HasPrefix(text, w) {
			return true
		}
	}
	return false
}
