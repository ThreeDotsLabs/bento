package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const exportFetchWait = 30 * time.Second

type conversationExport struct {
	server        agent.ConversationExporter
	keptDir, kept string
	files         files.FS
	taken         json.RawMessage
	stored        func(context.Context) (json.RawMessage, bool, error)
	who           string
}

func (e conversationExport) run(ctx context.Context) (json.RawMessage, error) {
	var serverErr error
	if e.server != nil {
		ctx, cancel := context.WithTimeout(ctx, exportFetchWait)
		data, err := e.server.ExportConversation(ctx)
		cancel()
		if err == nil {
			return data, nil
		}
		serverErr = err
	}
	if len(e.taken) > 0 {
		return e.taken, nil
	}
	if e.kept != "" {
		if data, err := e.readKept(); err == nil && json.Valid(data) {
			return data, nil
		}
	}
	if e.stored != nil {
		ctx, cancel := context.WithTimeout(ctx, exportFetchWait)
		data, found, err := e.stored(ctx)
		cancel()
		switch {
		case err != nil:
			return nil, fmt.Errorf("its server isn't running, and reading it from %s's database: %w", e.who, err)
		case !found:
			return nil, errors.New("its server isn't running, and " + e.who + "'s database here has no such conversation")
		}
		return data, nil
	}
	if serverErr != nil {
		return nil, fmt.Errorf("%s's server didn't export its conversation: %w", e.who, serverErr)
	}
	return nil, errors.New(e.who + "'s server isn't running and bento keeps no copy of its conversation, so it can't go on there")
}

const keptExportMax = 512 << 20

func (e conversationExport) readKept() ([]byte, error) {
	f, err := files.OpenUnder(e.files, e.keptDir, e.kept)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return files.ReadAllMax(f, e.kept, keptExportMax)
}

func (a *App) conversationExportFor(caller core.ID, session string, own, target core.Worktree, dst core.Space) *conversationExport {
	if !a.exportCarries(caller) {
		return nil
	}
	kind := a.State.PaneAgentKind(caller)
	sp, _, _, ok := a.State.Pane(caller)
	if !ok {
		return nil
	}
	from, _, _, _ := a.State.ContinueEdge(caller)
	if a.exportPlace(sp.ID, own, from) == a.exportPlace(dst.ID, target, dst.Sandbox) {
		return nil
	}
	facts, _ := core.FactsOf(kind)
	e := &conversationExport{files: a.Files, who: facts.Display}
	if s, ok := a.sessions.lookup(caller); ok {
		e.server, _ = s.codex.(agent.ConversationExporter)
	}
	if name := agent.ServerConversationID(kind, session) + ".json"; a.State.WorktreePlace(own).CopiesConversationsToThisMac() && a.RemEnvConversationsDir != "" && filepath.IsLocal(name) && filepath.Base(name) == name {
		e.keptDir, e.kept = filepath.Join(a.RemEnvConversationsDir, string(own.RemEnv)), name
	}
	e.taken = a.takenAtStop(caller, session)
	if c, ok := a.exportConvOf(caller); ok {
		e.stored = a.exportConvStored(c)
	}
	return e
}

func (a *App) exportPlace(space core.ID, wt core.Worktree, sb core.Sandbox) string {
	switch {
	case !a.State.WorktreePlace(wt).KeepsConversationsOnThisMac():
		return "remote:" + string(wt.RemEnv) + ":" + wt.AgentFolder()
	case !sb.On():
		return "this-mac"
	case sb.Type == core.SandboxMac:
		return "mac-sandbox:" + string(space)
	}
	return "container:" + string(space)
}

func (a *App) stageCarried(session string, data json.RawMessage) {
	if len(data) == 0 {
		return
	}
	if a.carriedFork == nil {
		a.carriedFork = map[string]json.RawMessage{}
	}
	a.carriedFork[session] = data
}

func (a *App) unstageCarried(session string, pane core.ID) {
	data, ok := a.carriedFork[session]
	if !ok {
		return
	}
	delete(a.carriedFork, session)
	if pane == "" {
		return
	}
	if a.carriedIn == nil {
		a.carriedIn = map[core.ID]json.RawMessage{}
	}
	a.carriedIn[pane] = data
}

func (a *App) carriedFor(pane core.ID, forkFrom string) json.RawMessage {
	if data, ok := a.carriedIn[pane]; ok {
		delete(a.carriedIn, pane)
		return data
	}
	if forkFrom == "" {
		return nil
	}
	if data, ok := a.carriedFork[forkFrom]; ok {
		delete(a.carriedFork, forkFrom)
		return data
	}
	return nil
}

func (a *App) continuePaneOf(caller core.ID) core.ID {
	if _, _, p, ok := a.State.MovePane(caller); ok && p.ContinueNext != nil {
		return p.ContinueNext.Pane
	}
	return ""
}

func (a *App) exportCarries(pane core.ID) bool {
	facts, _ := core.FactsOf(a.State.PaneAgentKind(pane))
	return facts.CarriedByExport
}
