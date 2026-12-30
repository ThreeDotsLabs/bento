package app

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const keptServerUp = time.Minute

const maxSocketPath = 103

func (a *App) serverInHelper(kind core.AgentKind, command string) bool {
	if !agent.KeepsServer(kind, command) || a.SelfBinary == "" || a.Root == "" {
		return false
	}
	return len(filepath.Join(a.Root, "agent-servers", strings.Repeat("x", 40), agent.KeptControlSocket)) <= maxSocketPath
}

func (a *App) keptServerDir(paneID core.ID) string {
	return filepath.Join(a.Root, "agent-servers", fileSafe(string(paneID)))
}

type keptServerStart struct {
	tok           agent.Tokens
	rel           string
	resume        bool
	noEffort      string
	sessionID     string
	fromConcierge bool
	pending       pendingWorktree
	after         func()
}

func (a *App) startKeptServer(now time.Time, paneID core.ID, l agent.Launch, st keptServerStart) {
	a.cancelCodexStart(paneID)
	run := &codexStart{done: make(chan struct{})}
	if a.codexStarts == nil {
		a.codexStarts = map[core.ID]*codexStart{}
	}
	a.codexStarts[paneID] = run
	l.Key.Env = append([]string(nil), l.Key.Env...)
	self, dir := a.SelfBinary, a.keptServerDir(paneID)
	a.background(func() {
		defer close(run.done)
		if !run.begin() {
			return
		}
		kept, password, err := agent.KeptServerLaunch(l, self, dir)
		var lines []core.CommandLine
		if err == nil {
			lines = agent.ExplainKept(l, kept.Invocation(agent.Provenance{Command: core.CommandFromAgents}))
		}
		a.post(func() {
			if a.codexStarts[paneID] != run {
				return
			}
			delete(a.codexStarts, paneID)
			if _, _, _, exists := a.State.Pane(paneID); !exists {
				return
			}
			if err != nil {
				a.apply(a.now(), startFailed(paneID, err))
				a.agentStartFailed(paneID, err)
				return
			}
			kept.ArgsDir = a.keptArgsDir(paneID)
			a.setPaneCommand(paneID, lines, false)
			a.helperRun.setServer(paneID, password)
			a.startHelperAgent(now, paneID, kept, st.tok, st.rel, st.resume, st.noEffort, st.sessionID, st.fromConcierge, st.pending)
			if st.after != nil {
				st.after()
			}
			if s := a.sessions.get(paneID); s != nil && s.term != nil {
				a.attachKeptServer(paneID, l, password, true)
			}
		})
	})
}

func (h *helperRun) setServer(pane core.ID, password string) {
	h.relayMu.Lock()
	defer h.relayMu.Unlock()
	if password == "" {
		delete(h.servers, pane)
		return
	}
	if h.servers == nil {
		h.servers = map[core.ID]string{}
	}
	h.servers[pane] = password
}

func (h *helperRun) serverOf(pane core.ID) string {
	h.relayMu.Lock()
	defer h.relayMu.Unlock()
	return h.servers[pane]
}

func (a *App) attachKeptServerAgain(paneID core.ID) {
	password := a.helperRun.serverOf(paneID)
	sp, wt, p, ok := a.State.Pane(paneID)
	sess := a.sessions.get(paneID)
	if password == "" || !ok || sess == nil || sess.control != nil {
		return
	}
	if keptType(p, a.paneSandbox(sp, p).Type).Containers() {
		if _, known := a.sbx.containers[paneID]; !known {
			return
		}
	}
	kind := a.keptKind(paneID)
	words, noAsking := startedWords(p, kind, kind.Name())
	l := agent.Launch{Files: a.Files, PaneID: paneID, AgentKind: kind, Command: words, NoAsking: noAsking, SessionID: p.SessionID, Resume: true, Dir: expandPath(a.Files, wt.Path)}
	if a.hooks != nil {
		l.DecidePermission = a.hooks.DecidePermission
		l.Instructions = a.opencodeInstructions(paneID)
	}
	a.attachKeptServer(paneID, l, password, false)
}

func (a *App) attachKeptServer(paneID core.ID, l agent.Launch, password string, fresh bool) {
	sess := a.sessions.get(paneID)
	if sess == nil {
		return
	}
	if fresh {
		l.CarryIn = a.carriedFor(paneID, l.ForkFrom)
	}
	sock := filepath.Join(a.keptServerDir(paneID), agent.KeptControlSocket)
	dial := func(ctx context.Context) (io.ReadWriteCloser, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", sock)
	}
	if c, ok := a.sbx.containers[paneID]; ok && c.engine != nil && c.id != "" {
		eng, id := c.engine, c.id
		dial = func(ctx context.Context) (io.ReadWriteCloser, error) {
			return eng.ExecPipe(ctx, id, "", []string{sandbox.Helper, agentinit.ControlCommand})
		}
	}
	a.attachServerVia(paneID, l, agent.KeptServerDial{
		Dial:     dial,
		Password: password,
		Up:       keptServerUp,
		Ended:    sess.programDone(),
	}, fresh)
}

func (a *App) attachServerVia(paneID core.ID, l agent.Launch, remote agent.KeptServerDial, fresh bool) {
	sess := a.sessions.get(paneID)
	if sess == nil {
		return
	}
	start := a.AttachKeptServer
	if start == nil {
		start = agent.AttachKeptServer
	}
	hooks, wake := a.hooks, a.OnOutput
	ctx, cancel := context.WithTimeout(context.Background(), remote.Up)
	control := &boxControl{cancel: cancel}
	sess.control = control
	a.background(func() {
		defer cancel()
		srv, err := start(ctx, l, remote, func(ev agent.Event) {
			if hooks == nil || ev.Hook == agent.HookSessionControl {
				if wake != nil {
					wake()
				}
				return
			}
			ev.PaneID = paneID
			if !hooks.Publish(ev) && wake != nil {
				wake()
			}
		})
		if err == nil && !control.set(srv, ctx) {
			crash.Go("letting go of a kept server", func() { detachServer(srv) })
			return
		}
		a.post(func() { a.keptServerAttached(paneID, sess, l, srv, err, fresh) })
	})
}

func detachServer(srv agent.ControlledSession) {
	if d, ok := srv.(interface{ Detach() error }); ok {
		_ = d.Detach()
		return
	}
	_ = srv.Close()
}

func (a *App) keptServerAttached(paneID core.ID, sess *session, l agent.Launch, srv agent.ControlledSession, err error, fresh bool) {
	if a.sessions.get(paneID) != sess {
		if srv != nil {
			a.background(func() { detachServer(srv) })
		}
		return
	}
	if err != nil {
		if !fresh {
			a.logHelper(helperEvent{Event: helperAttachFailed, Pane: paneID, Why: "its server: " + err.Error()})
			return
		}
		facts, _ := core.FactsOf(l.Kind())
		err = controlledStartWords(facts.Display, err)
		a.apply(a.now(), startFailedKeeping(paneID, err))
		a.agentStartFailed(paneID, err)
		return
	}
	sess.codex, sess.control = srv, srv
	interruptThroughController(sess)
	snap := srv.Snapshot()
	if core.PlainSessionID(snap.ThreadID) {
		a.apply(a.now(), core.SetPaneSession{PaneID: paneID, SessionID: snap.ThreadID})
	}
	if fresh && a.hooks != nil {
		a.hooks.Publish(agent.Event{PaneID: paneID, Hook: agent.HookSessionStart, SessionID: snap.ThreadID, Agent: l.Kind()})
	}
}
