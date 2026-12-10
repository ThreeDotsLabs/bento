package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/blocks"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const blocksEvery = 500 * time.Millisecond

type blockRun struct {
	command string
	source  string
	shell   bool
}

func (a *App) tickBlocks(now time.Time) {
	if now.Before(a.blocksAt) {
		return
	}
	a.blocksAt = now.Add(blocksEvery)
	for id, s := range a.sessions.each() {
		if !s.live() || s.exited || s.term == nil || s.run != nil || s.agent {
			continue
		}
		if s.blocks == nil {
			s.blocks = &blocks.Scanner{}
			s.term.Watch(s.blocks)
		}
		hits := s.blocks.Take()
		if len(hits) == 0 || s.term.ShellIntegrated() {
			continue
		}
		if _, attached := a.State.AgentForPane(id); attached {
			continue
		}
		a.noteBlocks(now, id, hits, blockRun{source: "screen", shell: true})
	}
}

func (a *App) blocksFromHook(now time.Time, ev agent.Event) {
	if ev.Hook != agent.HookPostToolUse || !ev.Failed || ev.ToolOutput == "" {
		return
	}
	if hits := blocks.Lines(ev.ToolOutput); len(hits) > 0 {
		a.noteBlocks(now, ev.PaneID, hits, blockRun{command: ev.ToolCommand, source: "hook"})
	}
}

func (a *App) blocksFromShell(now time.Time, pane core.ID, line string, code int, output []byte) {
	if code == 0 || len(output) == 0 {
		return
	}
	if _, attached := a.State.AgentForPane(pane); attached {
		return
	}
	if hits := blocks.Lines(string(output)); len(hits) > 0 {
		a.noteBlocks(now, pane, hits, blockRun{command: line, source: "marks", shell: true})
	}
}

func (a *App) blocksWake() (time.Time, bool) {
	for _, s := range a.sessions.each() {
		if s.blocks != nil && s.blocks.Pending() {
			return a.blocksAt, true
		}
	}
	return time.Time{}, false
}

func (a *App) startedSandbox(pane core.ID) (core.Sandbox, bool) {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.Sandbox.Unsandboxed {
		return core.Sandbox{}, false
	}
	sb, ok := sandbox.FromKey(p.Sandbox.Key)
	return sb, ok && sb.On()
}

func (a *App) noteBlocks(now time.Time, pane core.ID, hits []blocks.Hit, run blockRun) {
	sb, ok := a.startedSandbox(pane)
	if !ok {
		return
	}
	for _, h := range hits {
		n, ok := blocks.Judge(h, sb)
		if !ok {
			continue
		}
		n.PaneID, n.At, n.Where = pane, now, sandbox.PresetOf(sb.Type).Name()
		n.Command, n.Line = run.command, h.Line
		if n.Kind == core.BlockCommand {
			n.Fix = a.blockFix(n.Detail)
			if run.shell && !n.Fix.Known() {
				continue
			}
		}
		a.apply(now, n)
		a.logBlock(n, run.source)
	}
}

func (a *App) blockFix(command string) core.BlockFix {
	c := &a.catalogue
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded == nil {
		return core.BlockFix{}
	}
	if c.fixes == nil {
		c.fixes = map[string]core.BlockFix{}
		for _, n := range c.loaded.Names() {
			c.fixes[n.Command] = core.BlockFix{Source: fixSource(n.Source), Tool: n.Tool, Backend: n.Backend}
		}
	}
	return c.fixes[command]
}

func fixSource(s catalog.Source) string {
	switch s {
	case catalog.FromDebian:
		return core.BlockFixDebian
	case catalog.FromPicks:
		return core.BlockFixPicks
	}
	return core.BlockFixRegistry
}

type BlockLogEntry struct {
	At       time.Time `json:"at"`
	Space    string    `json:"space"`
	Worktree string    `json:"worktree"`
	Pane     string    `json:"pane"`
	Agent    string    `json:"agent,omitempty"`
	Kind     string    `json:"kind"`
	Detail   string    `json:"detail"`
	Command  string    `json:"command,omitempty"`
	Line     string    `json:"line,omitempty"`
	Source   string    `json:"source"`
	Fix      string    `json:"fix,omitempty"`
	Shown    bool      `json:"shown"`
}

func (a *App) logBlock(n core.NoteBlock, source string) {
	log := a.BlockLog
	if log == nil {
		return
	}
	e := BlockLogEntry{At: n.At, Pane: string(n.PaneID), Kind: string(n.Kind), Detail: n.Detail, Command: n.Command, Line: n.Line, Source: source, Fix: n.Fix.Tool}
	if sp, wt, p, ok := a.State.Pane(n.PaneID); ok {
		e.Space, e.Worktree = sp.Name, wt.DisplayName()
		if ag, ok := a.State.Agent(p.AgentID); ok {
			e.Agent = agentName(ag)
		}
		b, _ := p.BlockOf(n.Kind)
		_, e.Shown = b.Item(n.Detail)
	}
	a.background(func() { log.Record(e) })
}

func DefaultBlockLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "blocks.jsonl")
}

func indexOfKind(notes []core.NoteBlock, k core.BlockKind) int {
	for i, n := range notes {
		if n.Kind == k {
			return i
		}
	}
	return -1
}

func (a *App) noteMemoryKill(at time.Time, o perf.OOM) {
	sb, ok := a.startedSandbox(core.ID(o.Pane))
	if !ok {
		return
	}
	limit := sandbox.MemoryWords(sb.Limits)
	if o.Limit > 0 {
		limit = sandbox.GBWords(int(o.Limit >> 20))
	}
	a.apply(at, core.NoteBlock{PaneID: core.ID(o.Pane), Kind: core.BlockMemory, Detail: limit, Count: 1, Where: sandbox.PresetOf(sb.Type).Name(), At: at})
}

type turnNotes struct {
	mu sync.Mutex
	by map[core.ID][]turnNote
}

type turnNote struct {
	agent, item core.ID
	text        string
}

func (a *App) syncTurnNotes(agentID core.ID) {
	ag, ok := a.State.Agent(agentID)
	if !ok {
		return
	}
	var notes []turnNote
	for _, n := range ag.Notes {
		notes = append(notes, turnNote{agent: ag.ID, item: n.ID, text: n.Text})
	}
	t := &a.turnNotes
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(notes) == 0 {
		delete(t.by, ag.PaneID)
		return
	}
	if t.by == nil {
		t.by = map[core.ID][]turnNote{}
	}
	t.by[ag.PaneID] = notes
}

func (a *App) takeTurnNotes(pane core.ID) string {
	t := &a.turnNotes
	t.mu.Lock()
	defer t.mu.Unlock()
	notes := t.by[pane]
	if len(notes) == 0 {
		return ""
	}
	ids := make([]core.ID, len(notes))
	texts := make([]string, len(notes))
	for i, n := range notes {
		ids[i], texts[i] = n.item, n.text
	}
	agentID := notes[0].agent
	if !a.postIfRoom(func() { a.apply(a.clock(), core.NotesTold{AgentID: agentID, NoteIDs: ids}) }) {
		return ""
	}
	delete(t.by, pane)
	return strings.Join(texts, "\n\n")
}
