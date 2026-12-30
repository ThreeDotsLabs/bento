package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) helperSandboxBase() (base string, port int, ok bool) {
	base = a.helperBase()
	if base == "" {
		return "", 0, false
	}
	if port = keptPort(base); port == 0 {
		return "", 0, false
	}
	return base, port, true
}

func (a *App) keptRecord(paneID core.ID, t agent.Tokens) []byte {
	var aliases map[string]string
	if a.hooks != nil {
		aliases = a.hooks.MCPAliasesOf(paneID)
	}
	k := agent.Kept{Pane: paneID, Hook: t.Hook, Tools: t.Tools, MCPAliases: aliases, Server: a.helperRun.serverOf(paneID)}
	if _, _, p, ok := a.State.Pane(paneID); ok {
		k.StartedIn = p.StartedIn
	}
	b, _ := json.Marshal(k)
	return b
}

func (a *App) adoptStart(w agent.Kept) {
	_, _, p, ok := a.State.Pane(w.Pane)
	if !ok {
		return
	}
	if at, known := p.StartedPlace(); w.Server == "" && known && w.StartedIn != nil && w.StartedIn.StartPlace == at {
		return
	}
	a.apply(a.now(), core.SetPaneStartedIn{PaneID: w.Pane, In: w.StartedIn})
}

func (a *App) startSandboxedOrKept(s *sandboxStart, opts term.Options) (*term.Session, agents.Session, error) {
	if s.kept == nil {
		return a.startSandboxedTerminal(s, opts)
	}
	if opts.Environ == nil && !opts.OnlyEnv {
		opts.Environ = a.Files.Environ()
	}
	if opts.Cols <= 0 || opts.Rows <= 0 {
		size := s.termSize()
		opts.Cols, opts.Rows = size.Cols, size.Rows
	}
	t, terr := a.startHelperTermOr(s.paneID, "", opts, a.keptRecord(s.paneID, *s.kept), "")
	if t == nil {
		return nil, nil, helperAgentNotStarted(terr)
	}
	return t, nil, nil
}

func keptPort(base string) int {
	i := strings.LastIndexByte(base, ':')
	if i < 0 {
		return 0
	}
	n, _ := strconv.Atoi(base[i+1:])
	return n
}

func (a *App) helperKeepsContainer(pane core.ID) bool {
	if a.Helper == nil {
		return false
	}
	_, _, p, ok := a.State.Pane(pane)
	return ok && p.HelperTerm != ""
}

func (a *App) keptSandboxes() (panes, dirs map[string]bool) {
	panes, dirs = map[string]bool{}, map[string]bool{}
	if a.Helper == nil {
		return panes, dirs
	}
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if p.HelperTerm != "" && (p.Kind == core.PaneAgent || p.Kind == core.PaneShell && p.InSandbox) {
						panes[string(p.ID)] = true
						dirs[expandHome(a.Files, wt.Path)] = true
					}
				}
			}
		}
	}
	return panes, dirs
}

func (a *App) reclaimKeptContainer(paneID core.ID) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	if p.Sandbox.Type == "" {
		a.sayKeptSandbox(sp, p)
	}
	if a.State.Sandboxing.InstallID == "" {
		return
	}
	if _, have := a.sbx.containers[paneID]; have {
		return
	}
	engineOf, ok := a.keptEngine(sp, p)
	if !ok {
		return
	}
	s := &sandboxStart{settings: settingsSnapshot(a.State.Sandboxing)}
	where := keptType(p, a.paneSandbox(sp, p).Type)
	kind := sandbox.KindAgent
	if p.Kind == core.PaneShell {
		kind = sandbox.KindShell
	}
	a.background(func() {
		worktree := dirOrHome(a.Files, wt.Path)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		eng, err := engineOf(ctx)
		if err != nil {
			return
		}
		list, err := eng.List(ctx, map[string]string{sandbox.LabelOwner: s.settings.InstallID, sandbox.LabelPane: string(paneID)})
		if err != nil {
			return
		}
		id := keptContainerOf(list, kind)
		if id == "" {
			return
		}
		a.post(func() {
			sp, _, p, ok := a.State.Pane(paneID)
			if !ok {
				a.background(func() { _ = eng.Remove(context.Background(), id) })
				return
			}
			if _, have := a.sbx.containers[paneID]; have || p.HelperTerm == "" {
				return
			}
			if a.sbx.containers == nil {
				a.sbx.containers = map[core.ID]sandboxContainer{}
			}
			_, relay, _ := a.helperSandboxBase()
			a.sbx.containers[paneID] = sandboxContainer{id: id, engine: eng, worktree: worktree, locked: true, pane: paneID, began: a.now(), bentoPorts: bentoPortsOf(relay)}
			if p.Sandbox.Type == "" {
				a.sayRunsIn(sp, p, where)
			}
			a.attachKeptServerAgain(paneID)
		})
	})
}

func (a *App) sayKeptSandbox(sp core.Space, p core.Pane) {
	t, known := startedType(p)
	switch {
	case !known:
	case t != core.SandboxNone:
		a.sayRunsIn(sp, p, t)
	case p.Kind == core.PaneAgent && sp.Sandbox.On():
		a.apply(a.now(), core.SetPaneSandbox{PaneID: p.ID, Sandbox: core.PaneSandbox{Unsandboxed: true}})
	}
}

func (a *App) sayRunsIn(sp core.Space, p core.Pane, t core.SandboxType) {
	sb := sandbox.Pick(a.paneSandbox(sp, p), t, a.State.Sandboxing.UsualNetwork)
	if in := p.StartedIn; in != nil && in.NoAsking {
		sb.Edits = core.EditsAllow
	} else {
		sb.Edits = core.EditsAsk
	}
	a.apply(a.now(), core.SetPaneSandbox{PaneID: p.ID, Sandbox: core.PaneSandbox{Type: t, Phase: core.PhaseRunning, Key: sandbox.Key(sb), Started: a.now()}})
}

func keptContainerOf(list []sandbox.Container, kind string) string {
	for _, want := range []string{kind, sandbox.KindShell} {
		for _, c := range list {
			if c.Labels[sandbox.LabelKind] == want {
				return c.ID
			}
		}
	}
	return ""
}

func (a *App) dropKeptContainer(paneID core.ID) {
	if _, have := a.sbx.containers[paneID]; have {
		a.closeSandboxed(paneID)
		return
	}
	sp, _, p, ok := a.State.Pane(paneID)
	if !ok || a.State.Sandboxing.InstallID == "" {
		return
	}
	engineOf, ok := a.keptEngine(sp, p)
	if !ok {
		return
	}
	owner := a.State.Sandboxing.InstallID
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		eng, err := engineOf(ctx)
		if err != nil {
			return
		}
		list, err := eng.List(ctx, map[string]string{sandbox.LabelOwner: owner, sandbox.LabelPane: string(paneID)})
		if err != nil {
			return
		}
		for _, c := range list {
			_ = eng.Remove(ctx, c.ID)
		}
	})
}

func bridgeOptions(self string, t SandboxTerminal, pane core.ID) term.Options {
	return term.Options{Command: self, Args: bridgeArgs(t, pane), Dir: "/"}
}

func (a *App) selfGone() bool {
	if a.SelfBinary == "" {
		return false
	}
	_, err := a.Files.Stat(a.SelfBinary)
	return errors.Is(err, fs.ErrNotExist)
}

var errSelfGone = errors.New("Bento was moved or removed since it opened, and its sandboxes need it where it was: quit Bento and open it again")

func bridgeArgs(t SandboxTerminal, pane core.ID) []string {
	args := []string{"sandbox-attach", "--endpoint", t.Endpoint, "--container", t.Container}
	if t.Kept {
		args = append(args, "--end-with-terminal", "--pane", string(pane))
	}
	return args
}

func (a *App) keptServiceSpaces() map[core.ID]bool {
	out := map[core.ID]bool{}
	if a.Helper == nil {
		return out
	}
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if p.HelperTerm != "" && p.Kind == core.PaneAgent && a.paneSandbox(sp, p).On() {
						out[sp.ID] = true
					}
				}
			}
		}
	}
	return out
}

func (a *App) reattachKeptShell(now time.Time, paneID core.ID, p core.Pane) *term.Session {
	had := p.HelperTerm
	a.helperRun.keep(paneID, had)
	create := func(ctx context.Context, api remenv.API, _ io.Writer, cols, rows int) (string, error) {
		if a.hooks != nil {
			if _, err := a.helperRelay(ctx); err != nil {
				return "", err
			}
		}
		if _, err := keptProbe(ctx, api, had, cols, rows); err != nil {
			if errors.Is(err, remenv.ErrNoTerminal) {
				a.post(func() { a.keptShellGone(paneID, had) })
			}
			return "", err
		}
		return had, nil
	}
	road := a.helperRoad(paneID, "the shell")
	g := a.paneGrid(paneID, true)
	road.waitSize = g.wait
	s := a.keptTerminal(road, g.cols, g.rows, create, func(string) {}, nil)
	if s == nil {
		return nil
	}
	sess := &session{term: s, started: now}
	sess.pasteMac, sess.pasteInside = a.keptPasteTargets(paneID)
	if p.KeptCmd != nil {
		kept := *p.KeptCmd
		sess.keptCmd = &kept
	}
	a.sessions.put(paneID, sess)
	a.reclaimKeptContainer(paneID)
	return s
}

func (a *App) keptShellGone(paneID core.ID, had string) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.HelperTerm != had {
		return
	}
	a.helperRun.forget(paneID)
	a.apply(a.now(), core.SetPaneHelperTerm{PaneID: paneID})
	a.dropKeptContainer(paneID)
}

func (a *App) keptPasteTargets(paneID core.ID) (mac, inside string) {
	sp, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return "", ""
	}
	sb := a.paneSandbox(sp, p)
	if !sb.On() {
		return "", ""
	}
	return a.pasteTargets(&sandboxStart{sb: sb, sp: startSpace(sp), paneID: paneID})
}

func (a *App) keptEngine(sp core.Space, p core.Pane) (func(context.Context) (sandbox.Engine, error), bool) {
	switch keptType(p, a.paneSandbox(sp, p).Type) {
	case core.SandboxDocker:
		s := &sandboxStart{settings: settingsSnapshot(a.State.Sandboxing)}
		return func(ctx context.Context) (sandbox.Engine, error) {
			eng, _, err := a.engineNow(ctx, s)
			return eng, err
		}, true
	case core.SandboxVM:
		sock := a.lima(a.sbx.detection).Socket(a.vmName(sp.ID))
		return func(ctx context.Context) (sandbox.Engine, error) {
			eng, _, err := a.vmDocker(ctx, sock)
			return eng, err
		}, true
	}
	return nil, false
}

func keptType(p core.Pane, now core.SandboxType) core.SandboxType {
	if p.Sandbox.Type != "" {
		return p.Sandbox.Type
	}
	if t, known := startedType(p); known {
		return t
	}
	return now
}

func startedType(p core.Pane) (core.SandboxType, bool) {
	if at, known := p.StartedPlace(); known {
		return at.Type, true
	}
	if p.Reach != nil {
		return p.Reach.Type, true
	}
	return core.SandboxNone, false
}

func (a *App) startSandboxedShell(paneID core.ID) {
	if !a.keepsRunning() || a.hooks == nil || a.helperRun.relayAddr() != "" {
		a.startSandboxed(a.now(), paneID, sandbox.KindShell, false)
		return
	}
	a.background(func() {
		_, err := a.helperRelay(context.Background())
		a.post(func() {
			sp, _, p, ok := a.State.Pane(paneID)
			if !ok {
				delete(a.sbx.starting, paneID)
				return
			}
			if err != nil {
				delete(a.sbx.starting, paneID)
				a.apply(a.now(), core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{Type: a.paneSandbox(sp, p).Type, Phase: core.PhaseBlocked, Problem: a.helperUnreached(paneID, "tabs", err)}})
				return
			}
			a.startSandboxed(a.now(), paneID, sandbox.KindShell, false)
		})
	})
}

func (a *App) handOverServices() {
	h := &a.helperRun
	h.relayMu.Lock()
	send := h.services
	h.relayMu.Unlock()
	if send == nil {
		return
	}
	svcs := a.helperServices()
	h.sendMu.Lock()
	defer h.sendMu.Unlock()
	_ = send(svcs)
}

func (a *App) helperServices() []helper.KeptService {
	terms := map[core.ID][]string{}
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if p.HelperTerm != "" && p.Kind == core.PaneAgent && a.paneSandbox(sp, p).On() {
						terms[sp.ID] = append(terms[sp.ID], p.HelperTerm)
					}
				}
			}
		}
	}
	a.sbx.svcMu.Lock()
	defer a.sbx.svcMu.Unlock()
	out := []helper.KeptService{}
	for key, p := range a.sbx.services {
		space, name, _ := strings.Cut(key, "\x00")
		ts := terms[core.ID(space)]
		if p.exited || p.stamp == 0 || len(ts) == 0 {
			continue
		}
		out = append(out, helper.KeptService{Space: space, Name: name, PID: p.pid, Stamp: p.stamp, Terms: ts})
	}
	slices.SortFunc(out, func(x, y helper.KeptService) int { return strings.Compare(x.Space+x.Name, y.Space+y.Name) })
	return out
}
