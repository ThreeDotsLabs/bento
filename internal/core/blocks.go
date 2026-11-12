package core

import (
	"slices"
	"strings"
	"time"
)

type BlockKind string

const (
	BlockAddress BlockKind = "address"
	BlockMemory  BlockKind = "memory"
	BlockCommand BlockKind = "command"
)

var BlockKinds = []BlockKind{BlockAddress, BlockMemory, BlockCommand}

type PaneBlock struct {
	Kind   BlockKind
	Detail string
	Local  bool
	Count  int
	First  time.Time
	Last   time.Time
	Told   bool
}

type NoteBlock struct {
	PaneID ID
	Kind   BlockKind
	Detail string
	Local  bool
	Count  int
	Where  string
	At     time.Time
}

type DismissBlock struct {
	PaneID ID
	Kind   BlockKind
}

type PaneBlocksChanged struct{ PaneID ID }

func (NoteBlock) isCommand()       {}
func (TellSpaceAgents) isCommand() {}
func (DismissBlock) isCommand()    {}
func (PaneBlocksChanged) isEvent() {}
func (k BlockKind) valid() bool    { return slices.Contains(BlockKinds, k) }

func (p Pane) BlockOf(k BlockKind) (PaneBlock, bool) {
	for _, b := range p.Blocks {
		if b.Kind == k && b.Count > 0 {
			return b, true
		}
	}
	return PaneBlock{}, false
}

func (a *applier) applyBlocks(cmd Command) error {
	switch c := cmd.(type) {
	case NoteBlock:
		if !c.Kind.valid() {
			return ValidationError{"unknown kind of block " + string(c.Kind)}
		}
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		n := max(c.Count, 1)
		i := slices.IndexFunc(p.Blocks, func(b PaneBlock) bool { return b.Kind == c.Kind })
		if i < 0 {
			p.Blocks = append(p.Blocks, PaneBlock{Kind: c.Kind, First: c.At})
			i = len(p.Blocks) - 1
		}
		b := &p.Blocks[i]
		if b.Count == 0 {
			b.First = c.At
		}
		b.Detail, b.Local, b.Last = c.Detail, c.Local, c.At
		b.Count += n
		if ag := a.s.agentByPane(c.PaneID); ag != nil && !b.Told {
			b.Told = true
			ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: BlockTold(c), Note: true, Created: c.At})
			a.emit(OutboxChanged{ag.ID})
		}
		a.emit(PaneBlocksChanged{PaneID: c.PaneID})
		return nil
	case TellSpaceAgents:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					ag := a.s.agentByPane(p.ID)
					if ag == nil || p.Started == nil {
						continue
					}
					ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: c.Text, Note: true, Created: c.At})
					a.emit(OutboxChanged{ag.ID})
				}
			}
		}
		return nil
	case DismissBlock:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		i := slices.IndexFunc(p.Blocks, func(b PaneBlock) bool { return b.Kind == c.Kind && b.Count > 0 })
		if i < 0 {
			return nil
		}
		p.Blocks[i].Count, p.Blocks[i].Detail = 0, ""
		a.emit(PaneBlocksChanged{PaneID: c.PaneID})
		return nil
	}
	return ErrUnknownCommand
}

type TellSpaceAgents struct {
	SpaceID ID
	Text    string
	At      time.Time
}

func BlockTold(c NoteBlock) string {
	where := c.Where
	if where == "" {
		where = "a sandbox"
	}
	switch c.Kind {
	case BlockAddress:
		if c.Local {
			port := c.Detail[strings.LastIndexByte(c.Detail, ':')+1:]
			return "bento: " + c.Detail + " didn't answer. You run in " + where + ": localhost there is your own container, not the user's Mac. " +
				"The Mac's port " + port + " is host.docker.internal:" + port + ", reachable only if the sandbox's network lets it through; " +
				"the user sees a notice under your terminal with the way to allow it. Don't work around the sandbox: say what you need."
		}
		if c.Where == "Mac sandbox" {
			return "bento: the Mac sandbox kept you from " + c.Detail + ": it lets through only the ports the user listed. " +
				"The user sees a notice under your terminal with the way to allow it. Don't work around the sandbox: say what you need."
		}
		return "bento: " + where + "'s network turned " + c.Detail + " away: it keeps you off the user's Mac and local network, except the addresses they let through. " +
			"The user sees a notice under your terminal with the way to allow it. Don't work around the sandbox: say what you need."
	case BlockMemory:
		return "bento: a process of yours was killed: it reached the " + c.Detail + " of memory " + where + " gives you. " +
			"The user sees a notice with the way to give more. Run lighter (fewer parallel jobs) or say what needs the memory."
	case BlockCommand:
		return "bento: " + c.Detail + " isn't installed where you run (" + where + "). " +
			"The user sees a notice with the way to add it to the image. Don't install system packages to work around it: say what you need."
	}
	return ""
}
