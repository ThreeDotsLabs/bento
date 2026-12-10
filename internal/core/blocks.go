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
	Items  []BlockItem
	Shut   []string
}

type BlockItem struct {
	Detail        string
	Command, Line string
	Count         int
	At, Last      time.Time
	Fix           BlockFix
	Told          bool
}

type BlockFix struct {
	Source        string
	Tool, Backend string
}

func (f BlockFix) Known() bool { return f.Tool != "" }

func (f BlockFix) Package() bool { return f.Source == BlockFixDebian }

const (
	BlockFixDebian   = "debian"
	BlockFixPicks    = "picks"
	BlockFixRegistry = "registry"
)

func BlockDetails(b PaneBlock) []string {
	if len(b.Items) == 0 {
		return []string{b.Detail}
	}
	out := make([]string, len(b.Items))
	for i, it := range b.Items {
		out[i] = it.Detail
	}
	return out
}

func (b PaneBlock) Item(detail string) (BlockItem, bool) {
	for _, it := range b.Items {
		if it.Detail == detail {
			return it, true
		}
	}
	return BlockItem{}, false
}

type NoteBlock struct {
	PaneID        ID
	Kind          BlockKind
	Detail        string
	Local         bool
	Count         int
	Where         string
	At            time.Time
	Command, Line string
	Fix           BlockFix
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
		if slices.Contains(b.Shut, c.Detail) {
			return nil
		}
		if b.Count == 0 {
			b.First = c.At
		}
		b.Detail, b.Local, b.Last = c.Detail, c.Local, c.At
		b.Count += n
		j := slices.IndexFunc(b.Items, func(it BlockItem) bool { return it.Detail == c.Detail })
		if j < 0 {
			b.Items = append(b.Items, BlockItem{Detail: c.Detail, At: c.At})
			j = len(b.Items) - 1
		}
		it := &b.Items[j]
		it.Count += n
		it.Last = c.At
		if c.Command != "" || c.Line != "" {
			it.Command, it.Line = c.Command, c.Line
		}
		if c.Fix.Known() {
			it.Fix = c.Fix
		}
		if ag := a.s.agentByPane(c.PaneID); ag != nil && !it.Told {
			it.Told, b.Told = true, true
			a.noteAgent(ag, a.s.BlockTold(c), "", c.At)
		}
		a.emit(PaneBlocksChanged{PaneID: c.PaneID})
		return nil
	case TellSpaceAgents:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				tab := &wt.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					ag := a.s.agentByPane(p.ID)
					if ag == nil || p.Started == nil {
						continue
					}
					a.noteAgent(ag, c.Text, "", c.At)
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
		b := &p.Blocks[i]
		if b.Kind == BlockMemory {
			b.Count, b.Detail, b.Items = 0, "", nil
			a.emit(PaneBlocksChanged{PaneID: c.PaneID})
			return nil
		}
		for _, it := range b.Items {
			if !slices.Contains(b.Shut, it.Detail) {
				b.Shut = append(b.Shut, it.Detail)
			}
		}
		if len(b.Items) == 0 && b.Detail != "" {
			b.Shut = append(b.Shut, b.Detail)
		}
		b.Count, b.Detail, b.Items = 0, "", nil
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

func (s *State) BlockTold(c NoteBlock) string {
	users, the := "the user's Mac", "The Mac's"
	if s.LocalOS != "" && s.LocalOS != "darwin" {
		users, the = "the user's computer", "The computer's"
	}
	where := c.Where
	if where == "" {
		where = "a sandbox"
	}
	switch c.Kind {
	case BlockAddress:
		if c.Local {
			port := c.Detail[strings.LastIndexByte(c.Detail, ':')+1:]
			return "bento: " + c.Detail + " didn't answer. You run in " + where + ": localhost there is your own container, not " + users + ". " +
				the + " port " + port + " is host.docker.internal:" + port + ", reachable only if the sandbox's network lets it through; " +
				"the user sees a notice under your terminal with the way to allow it. Don't work around the sandbox: say what you need."
		}
		if c.Where == "Mac sandbox" {
			return "bento: the Mac sandbox kept you from " + c.Detail + ": it lets through only the ports the user listed. " +
				"The user sees a notice under your terminal with the way to allow it. Don't work around the sandbox: say what you need."
		}
		return "bento: " + where + "'s network turned " + c.Detail + " away: it keeps you off " + users + " and local network, except the addresses they let through. " +
			"The user sees a notice under your terminal with the way to allow it. Don't work around the sandbox: say what you need."
	case BlockMemory:
		return "bento: a process of yours was killed: it reached the " + c.Detail + " of memory " + where + " gives you. " +
			"The user sees a notice with the way to give more. Run lighter (fewer parallel jobs) or say what needs the memory."
	case BlockCommand:
		fix := "The user sees a notice with the way to add it to the image."
		switch {
		case c.Fix.Package():
			fix = c.Detail + " comes in the Debian package " + c.Fix.Tool + ": the user sees a notice with the way to add it."
		case c.Fix.Known():
			fix = c.Detail + " is the tool " + c.Fix.Tool + " in bento's catalogue: the user sees a notice with the way to add it."
		}
		return "bento: " + c.Detail + " isn't installed where you run (" + where + "). " + fix +
			" Don't install system packages to work around it: say what you need."
	}
	return ""
}
