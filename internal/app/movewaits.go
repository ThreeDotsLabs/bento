package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) moveDirty(ctx context.Context, dir string) ([]string, string, error) {
	r := a.gitAt(dir)
	ch, err := gitdiff.Status(ctx, r)
	if err != nil {
		return nil, "", err
	}
	paths := make([]string, 0, len(ch.Files))
	for _, f := range ch.Files {
		paths = append(paths, f.Path)
	}
	h, err := r.Head(ctx)
	if err != nil {
		return nil, "", err
	}
	return paths, h.Open.Name(), nil
}

const MoveGitRecheck = 15 * time.Second

func (a *App) moveGitRecheck(dir, folder, from string) error {
	ctx, cancel := context.WithTimeout(context.Background(), MoveGitRecheck)
	defer cancel()
	_, op, err := a.moveDirty(ctx, dir)
	switch {
	case errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
		return gitUnreadError{core.MoveGitUnreadWords(folder, from, "no answer in 15s")}
	case err != nil:
		return gitUnreadError{core.MoveGitUnreadWords(folder, from, strings.TrimSuffix(gitSaid("", err), "."))}
	}
	return moveGitOpen(op, folder)
}

type gitUnreadError struct{ words string }

func (e gitUnreadError) Error() string { return e.words }

type gitOpenError struct {
	op       string
	worktree string
}

func (e gitOpenError) Error() string { return core.MoveGitOpenWords(e.op, e.worktree) }

func moveGitOpen(op string, worktree string) error {
	if op == "" {
		return nil
	}
	return gitOpenError{op: op, worktree: worktree}
}

type mcpFate int

const (
	mcpFateTheAgents mcpFate = iota
	mcpFateAnswered
	mcpFateOnBar
)

func (a *App) mcpAskFate(ev agent.Event) mcpFate {
	if ev.Hook != agent.HookPermissionRequest || ev.AgentID != "" || ev.PaneID == core.CallerConcierge {
		return mcpFateTheAgents
	}
	server, tool, ok := agent.SplitMCPTool(ev.ToolName)
	if !ok {
		return mcpFateTheAgents
	}
	rule := a.mcpAskRule(ev.PaneID, agent.MCPCall{Server: server, Tool: tool})
	switch {
	case !rule.known:
		if _, _, p, found := a.State.Pane(ev.PaneID); found && p.JoinedFrom != "" {
			return mcpFateOnBar
		}
		return mcpFateTheAgents
	case !rule.asked:
		return mcpFateTheAgents
	case rule.perm.Off(), rule.perm.Runs():
		return mcpFateAnswered
	}
	return mcpFateOnBar
}

const MoveEscRead = 500 * time.Millisecond

type moveEsc struct {
	sent    time.Time
	tail    convTail
	offset  int64
	partial []byte
	skip    bool
	next    time.Time
	reading bool
	session string
}

type convBase struct {
	end     int64
	tail    convTail
	session string
}

type convTail func(ctx context.Context, offset int64) ([]byte, int64, error)

func (a *App) moveEscSent(now time.Time, pane core.ID) {
	a.moveEscFrom(now, pane, convBase{end: -1})
}

func (a *App) moveEscFrom(now time.Time, pane core.ID, base convBase) {
	if a.moveEscs == nil {
		a.moveEscs = map[core.ID]*moveEsc{}
	}
	e := &moveEsc{sent: now, offset: base.end, next: now, session: a.paneSession(pane)}
	if ag, ok := a.State.AgentForPane(pane); ok && core.AgentKindOfName(ag.Name) == core.AgentClaude {
		e.tail = base.tail
		if base.session != e.session {
			e.tail, e.offset = nil, -1
		}
		if e.tail == nil {
			e.tail = a.convTailOf(pane)
		}
	}
	a.moveEscs[pane] = e
}

func (a *App) paneSession(pane core.ID) string {
	_, _, p, _ := a.State.Pane(pane)
	return p.SessionID
}

func (a *App) moveEscAfterSize(pane core.ID, send func(base convBase)) {
	ag, ok := a.State.AgentForPane(pane)
	var tail convTail
	if ok && core.AgentKindOfName(ag.Name) == core.AgentClaude {
		tail = a.convTailOf(pane)
	}
	session := a.paneSession(pane)
	if tail == nil {
		send(convBase{end: -1, session: session})
		return
	}
	if a.convOnThisMac(pane) {
		send(convBase{end: fileEnd(tail(context.Background(), -1)), tail: tail, session: session})
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), MoveEscRead)
		defer cancel()
		end := fileEnd(tail(ctx, -1))
		a.post(func() { send(convBase{end: end, tail: tail, session: session}) })
	})
}

func (a *App) convOnThisMac(pane core.ID) bool {
	c, ok := a.convPlaceOf(pane)
	return ok && c.Cfg == "" && c.Container.engine == nil
}

func fileEnd(_ []byte, end int64, err error) int64 {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 0
	case err != nil:
		return -1
	}
	return end
}

func (a *App) moveBaseRead(pane core.ID) {
	for p := range a.moveBases {
		if !a.moveWaitsOn(p) {
			delete(a.moveBases, p)
		}
	}
	a.moveEscAfterSize(pane, func(base convBase) {
		if base.end < 0 || !a.moveWaitsOn(pane) {
			return
		}
		if a.moveBases == nil {
			a.moveBases = map[core.ID]convBase{}
		}
		a.moveBases[pane] = base
	})
}

func (a *App) moveEscElsewhere(now time.Time, pane core.ID) {
	if a.moveEscs[pane] != nil {
		return
	}
	base, ok := a.moveBases[pane]
	if !ok {
		base = convBase{end: -1}
	}
	a.moveEscFrom(now, pane, base)
}

func (a *App) moveEscHook(now time.Time, ev agent.Event) {
	if a.moveEscs[ev.PaneID] == nil || ev.Hook != agent.HookInterrupt || ev.AgentID != "" {
		return
	}
	delete(a.moveEscs, ev.PaneID)
	if ag, ok := a.State.AgentForPane(ev.PaneID); ok && a.State.TurnHeld(ev.PaneID) {
		a.apply(now, core.AgentInterrupted{AgentID: ag.ID, Heard: true})
	}
}

const MoveEscReadLater = 2 * time.Second

func moveEscEvery(e *moveEsc, now time.Time) time.Duration {
	if now.Before(e.sent.Add(core.MoveNowAfter)) {
		return MoveEscRead
	}
	return MoveEscReadLater
}

func (a *App) tickMoveEscs(now time.Time) {
	for pane, e := range a.moveEscs {
		_, ok := a.State.AgentForPane(pane)
		_, _, p, _ := a.State.Pane(pane)
		if !ok || !a.State.TurnHeld(pane) || !a.moveWaitsOn(pane) && !p.MoveNow {
			delete(a.moveEscs, pane)
			continue
		}
		if session := a.paneSession(pane); session != e.session && !e.reading {
			e.session, e.tail, e.offset, e.partial, e.skip, e.next = session, a.convTailOf(pane), -1, nil, false, now
		}
		if e.tail == nil || e.reading || now.Before(e.next) {
			continue
		}
		every := moveEscEvery(e, now)
		e.reading, e.next = true, now.Add(every)
		tail, from := e.tail, e.offset
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), every)
			defer cancel()
			data, end, err := tail(ctx, from)
			a.post(func() { a.moveEscRead(pane, e, data, end, err) })
		})
	}
}

const moveEscCarry = 64 << 10

func (a *App) moveEscRead(pane core.ID, e *moveEsc, data []byte, end int64, err error) {
	e.reading = false
	if a.moveEscs[pane] != e {
		return
	}
	if e.offset < 0 && errors.Is(err, fs.ErrNotExist) {
		e.offset = 0
		return
	}
	if err != nil {
		return
	}
	if e.offset < 0 {
		e.offset = end
		return
	}
	e.offset = end
	buf := append(e.partial, data...)
	e.partial = nil
	if e.skip {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			return
		}
		buf, e.skip = buf[i+1:], false
	}
	found, used := claudeInterrupted(buf)
	if rest := buf[used:]; len(rest) > moveEscCarry {
		e.skip = true
	} else {
		e.partial = bytes.Clone(rest)
	}
	if !found {
		return
	}
	delete(a.moveEscs, pane)
	if ag, ok := a.State.AgentForPane(pane); ok && a.State.TurnHeld(pane) {
		a.apply(a.now(), core.AgentInterrupted{AgentID: ag.ID, Heard: true})
	}
}

func claudeInterrupted(data []byte) (found bool, used int) {
	for {
		i := bytes.IndexByte(data[used:], '\n')
		if i < 0 {
			return found, used
		}
		line := data[used : used+i]
		used += i + 1
		if found || !bytes.Contains(line, []byte("[Request interrupted by user")) {
			continue
		}
		var rec struct {
			Type      string `json:"type"`
			Sidechain bool   `json:"isSidechain"`
			Message   struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &rec) != nil || rec.Type != "user" || rec.Sidechain {
			continue
		}
		var text string
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		switch {
		case json.Unmarshal(rec.Message.Content, &text) == nil:
		case json.Unmarshal(rec.Message.Content, &parts) == nil:
			for _, pt := range parts {
				if pt.Type == "text" {
					text += pt.Text
				}
			}
		}
		found = strings.HasPrefix(text, "[Request interrupted by user")
	}
}

func (a *App) nextMoveEscWake() (t time.Time, ok bool) {
	for _, e := range a.moveEscs {
		if e.tail == nil {
			continue
		}
		if !ok || e.next.Before(t) {
			t, ok = e.next, true
		}
	}
	return t, ok
}

const moveEscTailMost = 256 << 10

func readFrom(fsys files.FS, name string, offset int64) ([]byte, int64, error) {
	r, err := fsys.OpenRoot(filepath.Dir(name))
	if err != nil {
		return nil, 0, err
	}
	root, err := files.Fence(r)
	if err != nil {
		r.Close()
		return nil, 0, err
	}
	defer root.Close()
	f, err := root.Open(filepath.Base(name))
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	if err := oneName(f); err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	if offset < 0 {
		offset = info.Size()
	}
	if offset >= info.Size() {
		return nil, info.Size(), nil
	}
	buf := make([]byte, min(info.Size()-offset, moveEscTailMost))
	n, err := f.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, err
	}
	return buf[:n], offset + int64(n), nil
}
