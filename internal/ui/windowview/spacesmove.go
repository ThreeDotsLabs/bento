package windowview

import (
	"slices"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const maxSpacesUndo = 100

type spacesUndo struct {
	steps []spacesUndoStep
}

type spacesUndoStep struct {
	name    string
	cmds    []core.Command
	at      time.Time
	notices int
}

func (s *spacesUndo) push(u *WindowView, step spacesUndoStep) {
	step.notices = len(u.State().Notices)
	s.steps = append(s.steps, step)
	if len(s.steps) > maxSpacesUndo {
		s.steps = s.steps[len(s.steps)-maxSpacesUndo:]
	}
}

func worktreeOrder(sp *core.Space) []core.ID {
	out := make([]core.ID, len(sp.Worktrees))
	for i, w := range sp.Worktrees {
		out[i] = w.ID
	}
	return out
}

func (u *WindowView) MoveWorktree(sp *core.Space, wt *core.Worktree, delta int) {
	sib := core.WorktreeSiblings(sp, wt.ID)
	from := slices.Index(sib, wt.ID)
	if from < 0 || delta == 0 {
		u.Sink().Push(core.MoveWorktree{ID: wt.ID, Delta: delta})
		return
	}
	if to := min(max(from+delta, 0), len(sib)-1); to == from {
		return
	}
	u.Spaces.undo.push(u, spacesUndoStep{name: "Move " + wt.DisplayName(), at: u.Now(),
		cmds: []core.Command{core.OrderWorktrees{SpaceID: sp.ID, IDs: worktreeOrder(sp)}}})
	u.Sink().Push(core.MoveWorktree{ID: wt.ID, Delta: delta})
}

func (u *WindowView) PlaceWorktrees(sp *core.Space, ids []core.ID, before core.ID) {
	if len(ids) == 0 {
		return
	}
	name := "Move " + spacesMoveName(sp, ids)
	u.Spaces.undo.push(u, spacesUndoStep{name: name, at: u.Now(),
		cmds: []core.Command{core.OrderWorktrees{SpaceID: sp.ID, IDs: worktreeOrder(sp)}}})
	u.Sink().Push(core.PlaceWorktrees{IDs: ids, Before: before})
}

func spacesMoveName(sp *core.Space, ids []core.ID) string {
	if len(ids) > 1 {
		return strconv.Itoa(len(ids)) + " Worktrees"
	}
	for i := range sp.Worktrees {
		if sp.Worktrees[i].ID == ids[0] {
			return sp.Worktrees[i].DisplayName()
		}
	}
	return "Worktree"
}

func (u *WindowView) MoveSpace(sp *core.Space, delta int) {
	spaces := u.State().Spaces
	from := slices.IndexFunc(spaces, func(s core.Space) bool { return s.ID == sp.ID })
	if from < 0 {
		return
	}
	to := min(max(from+delta, 0), len(spaces)-1)
	if to == from {
		return
	}
	u.Spaces.undo.push(u, spacesUndoStep{name: "Move " + sp.Name, at: u.Now(),
		cmds: []core.Command{core.MoveSpace{ID: sp.ID, Delta: from - to}}})
	u.Sink().Push(core.MoveSpace{ID: sp.ID, Delta: to - from})
}

func (u *WindowView) SpacesUndoNext() (name string, notices int) {
	s := u.Spaces.undo.steps
	if len(s) == 0 {
		return "", 0
	}
	return s[len(s)-1].name, s[len(s)-1].notices
}

func (u *WindowView) UndoSpacesMove() bool {
	s := &u.Spaces.undo
	if len(s.steps) == 0 {
		return false
	}
	step := s.steps[len(s.steps)-1]
	s.steps = s.steps[:len(s.steps)-1]
	for _, c := range step.cmds {
		u.Sink().Push(c)
	}
	return true
}

func WorktreeMoveWhy(sp *core.Space, wt *core.Worktree, dir int) string {
	sib := core.WorktreeSiblings(sp, wt.ID)
	if sib == nil {
		return "main stays first in " + sp.Name
	}
	at := slices.Index(sib, wt.ID)
	under := " in " + sp.Name
	if wt.Parent != "" && sp.Worktrees[0].ID != wt.Parent {
		for i := range sp.Worktrees {
			if sp.Worktrees[i].ID == wt.Parent {
				under = " under " + sp.Worktrees[i].DisplayName()
			}
		}
	}
	switch {
	case dir < 0 && at == 0 && under == " in "+sp.Name:
		return wt.DisplayName() + " is first under main in " + sp.Name
	case dir < 0 && at == 0:
		return wt.DisplayName() + " is first" + under
	case dir > 0 && at == len(sib)-1:
		return wt.DisplayName() + " is last" + under
	}
	return ""
}

func SpaceMoveWhy(spaces []core.Space, sp *core.Space, dir int) string {
	at := slices.IndexFunc(spaces, func(s core.Space) bool { return s.ID == sp.ID })
	switch {
	case dir < 0 && at == 0:
		return sp.Name + " is the first space"
	case dir > 0 && at == len(spaces)-1:
		return sp.Name + " is the last space"
	}
	return ""
}
