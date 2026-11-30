package app

import (
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/blocks"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const blocksEvery = 500 * time.Millisecond

func (a *App) tickBlocks(now time.Time) {
	if now.Before(a.blocksAt) {
		return
	}
	a.blocksAt = now.Add(blocksEvery)
	for id, s := range a.sessions {
		if !s.live() || s.exited {
			continue
		}
		var hits []blocks.Hit
		if s.run != nil {
			hits = s.run.Blocks()
		} else {
			if s.blocks == nil {
				s.blocks = &blocks.Scanner{}
				s.term.Watch(s.blocks)
			}
			hits = s.blocks.Take()
		}
		if len(hits) > 0 {
			a.noteBlocks(now, id, hits)
		}
	}
}

func (a *App) blocksWake() (time.Time, bool) {
	for _, s := range a.sessions {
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

func (a *App) noteBlocks(now time.Time, pane core.ID, hits []blocks.Hit) {
	sb, ok := a.startedSandbox(pane)
	if !ok {
		return
	}
	var notes []core.NoteBlock
	for _, h := range hits {
		n, ok := blocks.Judge(h, sb)
		if !ok {
			continue
		}
		n.PaneID, n.At, n.Where = pane, now, sandbox.PresetOf(sb.Type).Name()
		if i := indexOfKind(notes, n.Kind); i >= 0 {
			n.Count = notes[i].Count + 1
			notes[i] = n
			continue
		}
		notes = append(notes, n)
	}
	for _, n := range notes {
		a.apply(now, n)
	}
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
	for _, it := range ag.Outbox {
		if it.Note && it.Text != "" {
			notes = append(notes, turnNote{agent: ag.ID, item: it.ID, text: it.Text})
		}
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
	if !a.postIfRoom(func() { a.apply(a.clock(), core.OutboxDelivered{AgentID: agentID, ItemIDs: ids}) }) {
		return ""
	}
	delete(t.by, pane)
	return strings.Join(texts, "\n\n")
}
