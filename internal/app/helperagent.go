package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) startHelperAgent(now time.Time, paneID core.ID, l agent.Launch, tok agent.Tokens, rel string, resume bool, noEffort, sessionID string, fromConcierge bool, pending pendingWorktree) {
	opts := l.Options()
	opts.Env = append(opts.Env, a.ExtraEnv...)
	if opts.Environ == nil {
		opts.Environ = a.Files.Environ()
	}
	opts.Cols, opts.Rows = a.startSize(paneID)
	s, serr := a.startHelperTermOr(paneID, "", opts, a.keptRecord(paneID, tok), "")
	if s == nil {
		err := helperAgentNotStarted(serr)
		a.apply(now, core.SetPaneStart{PaneID: paneID, Error: err.Error(), At: now})
		a.agentStartFailed(paneID, err)
		return
	}
	a.apply(now, core.SetPaneStart{PaneID: paneID, Dir: rel, At: now, ManagedMCP: l.MCPLeftOut(), NoEffort: noEffort})
	a.noteStarted(now, paneID)
	sess := &session{term: s, agent: true, resume: resume, started: now}
	a.attachRun(sess, paneID, l.AgentKind)
	a.sessions.put(paneID, sess)
	a.claudeStarting(now, paneID, resume, sessionID)
	if fromConcierge {
		a.handOver(now, paneID, pending)
	}
}

func (a *App) reattachHelperAgent(now time.Time, paneID core.ID) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	had := p.HelperTerm
	kind := a.keptKind(paneID)
	a.helperRun.keep(paneID, had)
	create := func(ctx context.Context, api remenv.API, _ io.Writer, cols, rows int) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, keptAttachWait)
		defer cancel()
		if a.hooks != nil {
			if _, err := a.helperRelay(ctx); err != nil {
				a.keptAttachFailed(paneID, err)
				return "", err
			}
		}
		exited, err := keptProbe(ctx, api, had, cols, rows)
		if err == nil && exited {
			_ = api.CloseTerminal(ctx, had)
			a.helperRun.markEndedThere(paneID)
			return "", errEndedThere
		}
		if err != nil {
			if errors.Is(err, remenv.ErrNoTerminal) {
				a.helperRun.markGone(paneID)
			} else {
				a.keptAttachFailed(paneID, err)
			}
			return "", err
		}
		a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.KeepRunning.AgentsFoundAgain++ })
		a.logHelper(helperEvent{Event: helperFoundAgain, Pane: paneID, Term: had})
		if a.helperRun.serverOf(paneID) != "" {
			a.post(func() { a.attachKeptServerAgain(paneID) })
		}
		relay := a.helperRun.relayAddr()
		a.background(func() { a.proveKept(relay, paneID) })
		return had, nil
	}
	road := a.helperRoad(paneID, "the agent")
	cols, rows, kept, drawn := a.keptScreen(paneID)
	road.placeholder = kept
	road.waitSize = !drawn
	if g := a.paneGrid(paneID, true); !g.wait {
		cols, rows, road.waitSize = g.cols, g.rows, false
	}
	s := a.keptTerminal(road, cols, rows, create, func(string) {}, a.helperAgentLink(paneID))
	if s == nil {
		return
	}
	sess := &session{term: s, agent: true, resume: true, started: now}
	sess.pasteMac, sess.pasteInside = a.keptPasteTargets(paneID)
	a.attachRun(sess, paneID, kind)
	a.sessions.put(paneID, sess)
}

var errEndedThere = errors.New("its program there ended while bento was closed")

const keptAttachWait = 30 * time.Second

func (a *App) keptAttachFailed(paneID core.ID, err error) {
	why := fmt.Sprintf("Bento's daemon didn't answer in %d s. The agent may still run there.", int(keptAttachWait.Seconds()))
	other := errors.Is(err, remenv.ErrOtherWire)
	if other {
		why = keptOtherWire
	}
	a.logHelper(helperEvent{Event: helperAttachFailed, Pane: paneID, Why: err.Error()})
	if !other && a.helperDoesntAnswer(err.Error()) {
		return
	}
	a.post(func() {
		a.keptAttachStopped(paneID, why)
		if other {
			a.helperOfOtherWire()
		}
	})
}

const keptOtherWire = "Bento's daemon runs from an older Bento, which this one can't talk to. The agent may still run there: update the daemon from the balloon to reach it."

const keptFirstScreenWait = 30 * time.Second

var keptNoScreen = fmt.Sprintf("Bento's daemon sent no screen in %d s. The agent may still run there.", int((keptAttachWait + keptFirstScreenWait).Seconds()))

func keptScreenDue(st core.AgentStart) (time.Time, bool) {
	cur, ok := st.Now()
	if !ok || cur.Name != core.StepAttaching || cur.Began.IsZero() {
		return time.Time{}, false
	}
	return cur.Began.Add(keptAttachWait + keptFirstScreenWait), true
}

func (a *App) keptAttachStopped(paneID core.ID, why string) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.HelperTerm == "" || a.State.HelperSilent != nil {
		return
	}
	if _, ok := a.sessions.lookup(paneID); ok {
		a.closeSession(paneID)
	}
	a.endStart(a.now(), paneID)
	a.apply(a.now(), core.SetPaneStart{PaneID: paneID, Error: why, Attach: true, At: a.now()})
}

const (
	keptAttachTries = 5
	keptAttachPause = time.Second
)

func keptProbe(ctx context.Context, api remenv.API, id string, cols, rows int) (exited bool, err error) {
	for try := 1; ; try++ {
		if exited, err = api.ResizeTerminal(ctx, id, cols, rows); err == nil || errors.Is(err, remenv.ErrNoTerminal) || errors.Is(err, remenv.ErrOtherWire) || try == keptAttachTries {
			return exited, err
		}
		select {
		case <-time.After(keptAttachPause):
		case <-ctx.Done():
			return false, err
		}
	}
}

func (a *App) keptScreen(paneID core.ID) (cols, rows int, sc *term.Screen, drawn bool) {
	if st, ok := a.boot.stills[paneID]; ok {
		delete(a.boot.stills, paneID)
		screen := st.KeptScreen()
		cols, rows = st.Size()
		w, _ := st.PixelSize()
		_ = st.Close()
		return cols, rows, &screen, w > 0
	}
	if sc := a.loadScreen(paneID, a.keptTermOf(paneID)); sc != nil {
		return sc.Cols, sc.Rows, sc, false
	}
	cols, rows = a.startSize(paneID)
	return cols, rows, nil, false
}

func (a *App) keptKind(paneID core.ID) core.AgentKind {
	if ag, ok := a.State.AgentForPane(paneID); ok && ag.Name != "" {
		return a.State.AgentTypeOf(ag.Name)
	}
	return core.AgentClaude
}

func (a *App) restoreKept() {
	if a.Helper == nil {
		return
	}
	var plans []mcpStart
	for _, p := range a.State.KeptPanes() {
		if st, ok := a.restoreKeptAgent(p.ID); ok {
			plans = append(plans, st)
		}
	}
	a.helperRun.keepPlans(plans)
}

func (a *App) restoreKeptAgent(paneID core.ID) (mcpStart, bool) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok || p.HelperTerm == "" || wt.RemEnv != "" {
		return mcpStart{}, false
	}
	switch {
	case p.Kind == core.PaneAgent:
		return a.restoreKeptTab(sp, wt, p)
	case p.Kind == core.PaneShell && p.AgentID != "":
		return a.restoreKeptTyped(sp, wt, p)
	case p.Kind == core.PaneShell:
		a.restoreKeptShell(sp, p)
	}
	return mcpStart{}, false
}

func (a *App) restoreKeptShell(sp core.Space, p core.Pane) {
	if sb := a.typedSandbox(sp, p); listedAddresses(sb) {
		a.setShellTunnel(p.ID, tunnelRuleOf(sb))
	}
}

func (a *App) restoreKeptTab(sp core.Space, wt core.Worktree, p core.Pane) (mcpStart, bool) {
	kind := a.keptKind(p.ID)
	sb := a.paneSandbox(sp, p)
	dir := dirOrHome(a.Files, wt.Path)
	if abs, err := spaceconfig.ResolveDir(a.Files, dir, p.AgentDir); err == nil {
		dir = abs
	}
	var others []sandbox.OtherSpaceFiles
	if sb.Type.Containers() && sb.Contains() {
		others = a.otherFilesOf(sp)
	}
	a.registerStart(p.ID, sp, startRegs{kind: kind, sb: sb, others: others, kept: true})
	if !sb.On() {
		return a.restoreOwnMCP(p.ID, sp, wt, kind, dir, codexRouteOf(kind, codexWhere{controlled: a.controlled(kind, kind.Name()), helper: true})), true
	}
	st := a.mcpStartFor(p.ID, sp, wt, kind, dir, true, sb.Home == core.HomeShared, codexRouteOf(kind, codexWhere{sandboxed: true}))
	st.base, st.running = a.keptMCPBase(), true
	st.macLocalhost = sandbox.SharesMacLocalhost(sb)
	if sb.Type.Containers() {
		st.managed = false
	}
	return st, true
}

func (a *App) restoreKeptTyped(sp core.Space, wt core.Worktree, p core.Pane) (mcpStart, bool) {
	kind := a.keptKind(p.ID)
	if agent.KeepsServer(kind, kind.Name()) {
		a.restoreKeptTypedServer(p.ID)
		return mcpStart{}, false
	}
	sb := a.typedSandbox(sp, p)
	a.registerStart(p.ID, sp, startRegs{kind: kind, sb: sb, typed: true, kept: true})
	if sb.Type.Containers() {
		return mcpStart{}, false
	}
	dir := p.Cwd
	if dir == "" {
		dir = dirOrHome(a.Files, wt.Path)
	}
	return a.restoreOwnMCP(p.ID, sp, wt, kind, dir, codexRouteOf(kind, codexWhere{typed: true, helper: true})), true
}

func (a *App) restoreKeptTypedServer(pane core.ID) {
	dir, fsys := a.keptServerDir(pane), a.Files
	a.background(func() {
		password := readKeptPassword(fsys, dir)
		a.post(func() {
			if password == "" {
				a.apply(a.now(), core.DetachAgent{PaneID: pane})
				return
			}
			a.helperRun.setServer(pane, password)
			a.attachKeptServerAgain(pane)
		})
	})
}

func (a *App) restoreOwnMCP(pane core.ID, sp core.Space, wt core.Worktree, kind core.AgentKind, dir string, route codexRoute) mcpStart {
	st := a.mcpStartFor(pane, sp, wt, kind, dir, false, true, route)
	st.base, st.running = a.keptMCPBase(), true
	a.registerOwnMCP(&st, a.managedMCPOn())
	return st
}

func (a *App) keptMCPBase() string {
	if a.hooks == nil {
		return ""
	}
	return a.hooks.Base()
}

func (a *App) helperAgentGone(paneID core.ID, had string) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.HelperTerm != had {
		return
	}
	a.apply(a.now(), core.SetPaneHelperTerm{PaneID: paneID})
	a.stillOf(paneID)
	if _, ok := a.boot.stills[paneID]; !ok && a.NewEmulator != nil {
		a.makeStill(paneID, nil)
	}
	if _, ok := a.sessions.lookup(paneID); ok {
		a.closeSession(paneID)
	}
	a.dropKeptContainer(paneID)
	byHand, updated := a.helperRun.endedByHand(had), a.helperRun.takeUpdated(paneID)
	if updated {
		byHand = false
	} else if byHand {
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.KeepRunning.AgentsGone.EndedFromMenuBar++ })
	} else {
		a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.KeepRunning.AgentsGone.Lost++ })
	}
	why := "its terminal there is gone: Bento's daemon stopped or was ended"
	if a.helperRun.takeEndedThere(paneID) {
		why = "its program there ended while bento was closed"
	}
	if byHand {
		why = "ended from Bento's mark while Bento was closed"
	}
	if updated {
		why = "the user's update replaced Bento's daemon"
	}
	a.logHelper(helperEvent{Event: helperGone, Pane: paneID, Term: had, Why: why})
	a.apply(a.now(), core.HelperStopped{PaneIDs: []core.ID{paneID}, ByHand: byHand, Updated: updated})
}

func (a *App) helperAgentLink(paneID core.ID) linkSaid {
	return func(_, gone bool, _ time.Time) {
		if gone {
			a.helperRun.markGone(paneID)
		}
	}
}

func (a *App) helperGoneEnd(paneID core.ID) bool {
	if !a.helperRun.takeGone(paneID) {
		return false
	}
	if _, _, p, ok := a.State.Pane(paneID); ok && p.HelperTerm != "" {
		a.helperAgentGone(paneID, p.HelperTerm)
	}
	return true
}

func (a *App) helperProgramEnded(now time.Time, paneID core.ID, s *session, code int) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.HelperTerm == "" || !s.agent {
		return
	}
	a.logHelper(helperEvent{Event: helperEndedThere, Pane: paneID, Term: p.HelperTerm,
		Why: fmt.Sprintf("exit %d, %s after its start", code, now.Sub(s.started).Round(100*time.Millisecond))})
	a.endHelperAgent(paneID)
}

func (a *App) endHelperAgent(paneID core.ID) (ended func()) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.HelperTerm == "" || a.Helper == nil {
		return func() {}
	}
	a.helperRun.keep(paneID, p.HelperTerm)
	ended = a.closeHelperPaneTerm(paneID)
	a.apply(a.now(), core.SetPaneHelperTerm{PaneID: paneID})
	return ended
}

func (a *App) EndKept() (int, error) {
	kept := a.State.KeptPanes()
	if len(kept) == 0 || a.Helper == nil {
		return 0, nil
	}
	n := 0
	err := a.endKeptOff(kept, func(onLoop func()) {
		onLoop()
		n++
	})
	return n, err
}

func (a *App) QuitAndStop(everywhere bool, quit func()) {
	if a.State.StoppingAll != nil {
		return
	}
	w := stopWork{kept: a.State.KeptPanes(), silent: a.State.HelperSilent != nil}
	if a.Helper == nil {
		w.kept = nil
	}
	if everywhere {
		w.remote = a.remEnvStopWork()
	}
	total := len(w.kept) + w.remoteCount()
	if total == 0 {
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.KeepRunning.QuitAndEndAgents.Ok++ })
		quit()
		return
	}
	a.apply(a.now(), core.SetStoppingAll{Total: total})
	done := 0
	stopped := func(onLoop func()) {
		a.post(func() {
			onLoop()
			done++
			a.apply(a.now(), core.SetStoppingAll{Total: total, Done: done})
		})
	}
	a.background(func() {
		r := a.runStop(w, stopped)
		a.post(func() { a.stopEnded(everywhere, quit, r) })
	})
}

type stopWork struct {
	kept   []core.Pane
	silent bool
	remote []remEnvStop
}

func (w stopWork) remoteCount() int {
	n := 0
	for _, r := range w.remote {
		n += len(r.panes)
	}
	return n
}

type stopResult struct {
	keptErr    error
	remoteLeft int
	remoteErr  error
}

func (a *App) runStop(w stopWork, stopped func(onLoop func())) stopResult {
	var r stopResult
	if len(w.remote) > 0 {
		r.remoteLeft, r.remoteErr = a.stopRemEnvAgents(w.remote, stopped)
	}
	if len(w.kept) == 0 {
		return r
	}
	r.keptErr = a.endKeptOff(w.kept, stopped)
	if r.keptErr != nil && (w.silent || !a.helperAnswers()) {
		ctx, cancel := context.WithTimeout(context.Background(), helperEndWait)
		ended := a.Helper.End(ctx)
		cancel()
		a.logHelper(helperEvent{Event: helperEndedEvent, Why: "Quit and Stop All Agents, the helper not answering"})
		if ended == nil {
			r.keptErr = nil
		}
	}
	return r
}

func (a *App) endKeptOff(kept []core.Pane, stopped func(onLoop func())) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	api, release, err := a.helperAPI(ctx)
	if err != nil {
		return fmt.Errorf("Bento couldn't reach its daemon to end what it keeps: %w", err)
	}
	defer release()
	n := 0
	var failed error
	for _, p := range kept {
		if err := api.CloseTerminal(ctx, p.HelperTerm); err != nil && !errors.Is(err, remenv.ErrNoTerminal) {
			failed = err
			continue
		}
		n++
		stopped(func() {
			a.helperRun.forget(p.ID)
			a.apply(a.now(), core.SetPaneHelperTerm{PaneID: p.ID})
		})
	}
	why := "Quit and Stop All Agents"
	if failed != nil {
		why += "; the helper didn't end them all: " + errLine(failed)
	}
	a.logHelper(helperEvent{Event: helperEndedAll, Count: n, Why: why})
	return failed
}

func (a *App) stopEnded(everywhere bool, quit func(), r stopResult) {
	a.apply(a.now(), core.SetStoppingAll{})
	switch {
	case r.remoteErr != nil:
		a.quitAndStopFailed(everywhere, plural(r.remoteLeft, "agent", "agents")+" on remote environments didn't stop: "+errLine(r.remoteErr), "They go on there, and bento stays open.", r.remoteErr)
	case r.keptErr != nil:
		left := a.State.KeptPanes()
		agents := len(a.State.KeptAgents())
		what := plural(agents, "agent", "agents")
		if agents == 0 {
			what = plural(len(left), "shell tab", "shell tabs")
		}
		why := "Bento's daemon didn't answer"
		if errors.Is(r.keptErr, remenv.ErrOtherWire) {
			why = "Bento's daemon runs from an older Bento"
		}
		a.quitAndStopFailed(everywhere, what+" didn't stop: "+why, "They go on in the background, and Bento stays open.", r.keptErr)
	default:
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.KeepRunning.QuitAndEndAgents.Ok++ })
		quit()
	}
}

func (a *App) quitAndStopFailed(everywhere bool, title, body string, err error) {
	a.Analytics.Error(analytics.WithActor(context.Background(), analytics.You), analytics.WrapFailure(err, func(u *reportpb.Usage) { u.KeepRunning.QuitAndEndAgents.Failed++ }))
	a.dismissQuitAndEnd()
	again := core.NoticeAction{Label: "Quit and Stop All Agents", Cmd: core.QuitBento{EndAgents: true, Everywhere: everywhere}}
	if errors.Is(err, remenv.ErrOtherWire) {
		again = core.NoticeAction{Label: "End Daemon and Quit", Cmd: core.QuitBento{EndHelper: true}, Danger: true}
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{
		Kind:  quitAndEndKind,
		Title: title,
		Body:  body,
		Actions: []core.NoticeAction{
			again,
			{Label: "Quit", Cmd: core.QuitBento{}, Plain: true},
		},
	}})
}

const quitAndEndKind = "quit-and-end"

func (a *App) handleQuitBento(e core.Event) {
	ev, ok := e.(core.QuitBentoAsked)
	if !ok || a.Quit == nil {
		return
	}
	a.dismissQuitAndEnd()
	if ev.EndHelper {
		a.endHelperAndQuit()
		return
	}
	if ev.EndAgents {
		a.QuitAndStop(ev.Everywhere, a.Quit)
		return
	}
	a.Quit()
}

func (a *App) endHelperAndQuit() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	a.closeHelper()
	if err := a.Helper.Replace(ctx); err != nil {
		a.helperReplaceFailed(err)
		return
	}
	kept := a.State.KeptPanes()
	for _, p := range kept {
		a.helperRun.forget(p.ID)
		a.apply(a.now(), core.SetPaneHelperTerm{PaneID: p.ID})
	}
	a.logHelper(helperEvent{Event: helperEndedAll, Count: len(kept), Why: "Quit and Stop All Agents: its helper, of another wire, ended"})
	a.Quit()
}

func (a *App) dismissQuitAndEnd() {
	for _, n := range a.State.Notices {
		if n.Kind == quitAndEndKind {
			a.apply(a.now(), core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) keptArgsDir(paneID core.ID) string {
	if a.Root == "" {
		return ""
	}
	return filepath.Join(a.Root, "agent-args", fileSafe(string(paneID)))
}
