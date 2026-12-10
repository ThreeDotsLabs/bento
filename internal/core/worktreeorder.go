package core

import (
	"slices"
)

type MoveWorktree struct {
	ID    ID
	Delta int
}

type PlaceWorktrees struct {
	IDs    []ID
	Before ID
}

type OrderWorktrees struct {
	SpaceID ID
	IDs     []ID
}

func (MoveWorktree) isCommand()   {}
func (PlaceWorktrees) isCommand() {}
func (OrderWorktrees) isCommand() {}

func treeParent(sp *Space, wt *Worktree) ID {
	if wt.Parent == "" || wt.Parent == wt.ID {
		return ""
	}
	if slices.ContainsFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == wt.Parent }) {
		return wt.Parent
	}
	return ""
}

func WorktreeSiblings(sp *Space, id ID) []ID {
	at := slices.IndexFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == id })
	if at <= 0 {
		return nil
	}
	parent := treeParent(sp, &sp.Worktrees[at])
	var out []ID
	for i := 1; i < len(sp.Worktrees); i++ {
		if treeParent(sp, &sp.Worktrees[i]) == parent {
			out = append(out, sp.Worktrees[i].ID)
		}
	}
	return out
}

func worktreeFamily(sp *Space, id ID) map[ID]bool {
	in := map[ID]bool{id: true}
	for grew := true; grew; {
		grew = false
		for i := range sp.Worktrees {
			w := &sp.Worktrees[i]
			if !in[w.ID] && in[treeParent(sp, w)] && treeParent(sp, w) != "" {
				in[w.ID], grew = true, true
			}
		}
	}
	return in
}

func (a *applier) moveWorktree(c MoveWorktree) error {
	sp, wt := a.s.worktree(c.ID)
	if wt == nil {
		return NotFoundError{"worktree", c.ID}
	}
	if sp.Worktrees[0].ID == c.ID {
		return ValidationError{"main stays first in " + sp.Name}
	}
	if c.Delta == 0 {
		return nil
	}
	sib := WorktreeSiblings(sp, c.ID)
	from := slices.Index(sib, c.ID)
	to := min(max(from+c.Delta, 0), len(sib)-1)
	if to == from {
		return nil
	}
	rest := slices.Delete(slices.Clone(sib), from, from+1)
	before := ID("")
	if to < len(rest) {
		before = rest[to]
	}
	return a.placeWorktrees(PlaceWorktrees{IDs: []ID{c.ID}, Before: before})
}

func (a *applier) placeWorktrees(c PlaceWorktrees) error {
	if len(c.IDs) == 0 {
		return nil
	}
	sp, first := a.s.worktree(c.IDs[0])
	if first == nil {
		return NotFoundError{"worktree", c.IDs[0]}
	}
	sib := WorktreeSiblings(sp, first.ID)
	if sib == nil {
		return ValidationError{"main stays first in " + sp.Name}
	}
	moving := map[ID]bool{}
	for _, id := range c.IDs {
		if !slices.Contains(sib, id) {
			return ValidationError{"worktrees move only among the worktrees beside them in " + sp.Name}
		}
		moving[id] = true
	}
	if c.Before != "" && (!slices.Contains(sib, c.Before) || moving[c.Before]) {
		return ValidationError{"worktrees move only among the worktrees beside them in " + sp.Name}
	}
	carried := map[ID]bool{}
	var block []Worktree
	for _, id := range c.IDs {
		fam := worktreeFamily(sp, id)
		for i := range sp.Worktrees {
			w := &sp.Worktrees[i]
			if fam[w.ID] && !carried[w.ID] {
				carried[w.ID] = true
				block = append(block, *w)
			}
		}
	}
	rest := make([]Worktree, 0, len(sp.Worktrees))
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if !carried[w.ID] {
			rest = append(rest, *w)
		}
	}
	at := len(rest)
	if c.Before != "" {
		at = slices.IndexFunc(rest, func(w Worktree) bool { return w.ID == c.Before })
	} else if parent := treeParent(sp, first); parent != "" {
		fam := worktreeFamily(sp, parent)
		at = slices.IndexFunc(rest, func(w Worktree) bool { return w.ID == parent }) + 1
		for i := range rest {
			if fam[rest[i].ID] {
				at = max(at, i+1)
			}
		}
	}
	next := slices.Insert(rest, at, block...)
	if slices.EqualFunc(next, sp.Worktrees, func(x, y Worktree) bool { return x.ID == y.ID }) {
		return nil
	}
	sp.Worktrees = next
	a.emit(Reordered{first.ID})
	return nil
}

func (a *applier) orderWorktrees(c OrderWorktrees) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	rank := make(map[ID]int, len(c.IDs))
	for i, id := range c.IDs {
		rank[id] = i
	}
	keys := make(map[ID]float64, len(sp.Worktrees))
	last := -1.0
	for i := range sp.Worktrees {
		id := sp.Worktrees[i].ID
		if r, ok := rank[id]; ok {
			keys[id] = float64(r)
			last = float64(r)
			continue
		}
		keys[id] = last + 0.5 + float64(i)*1e-6
	}
	next := slices.Clone(sp.Worktrees)
	slices.SortStableFunc(next, func(x, y Worktree) int {
		switch kx, ky := keys[x.ID], keys[y.ID]; {
		case kx < ky:
			return -1
		case kx > ky:
			return 1
		}
		return 0
	})
	if len(next) > 0 && next[0].ID != sp.Worktrees[0].ID {
		return ValidationError{"main stays first in " + sp.Name}
	}
	if slices.EqualFunc(next, sp.Worktrees, func(x, y Worktree) bool { return x.ID == y.ID }) {
		return nil
	}
	sp.Worktrees = next
	a.emit(Reordered{sp.Worktrees[0].ID})
	return nil
}
