package core

import (
	"slices"
	"strings"
)

type RenameWorktree struct {
	ID   ID
	Name string
}

func (RenameWorktree) isCommand() {}

const earlierNamesKept = 8

func RenameWorktreeOff(sp Space, wt Worktree) string {
	switch {
	case sp.NoGit:
		return "a space without git is called by its folder"
	case len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == wt.ID:
		return "the main checkout is called by its branch"
	}
	return ""
}

func WorktreeNameTaken(sp Space, id ID, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for i := range sp.Worktrees {
		if o := &sp.Worktrees[i]; o.ID != id && (o.DisplayName() == name || o.Branch == name) {
			return name + " is another worktree of " + sp.Name
		}
	}
	return ""
}

func (a *applier) renameWorktree(c RenameWorktree) error {
	sp, wt := a.s.worktree(c.ID)
	if wt == nil {
		return NotFoundError{"worktree", c.ID}
	}
	if why := RenameWorktreeOff(*sp, *wt); why != "" {
		return ValidationError{why}
	}
	name := strings.TrimSpace(c.Name)
	was := wt.DisplayName()
	if name == "" || name == was {
		return nil
	}
	if why := WorktreeNameTaken(*sp, wt.ID, name); why != "" {
		return ValidationError{why}
	}
	earlier := slices.DeleteFunc(slices.Clone(wt.Earlier), func(n string) bool { return n == name || n == was })
	earlier = append(earlier, was)
	if n := len(earlier); n > earlierNamesKept {
		earlier = earlier[n-earlierNamesKept:]
	}
	wt.Earlier = earlier
	wt.Name = name
	wt.NamedByHand = name != wt.Branch
	a.emit(Renamed{c.ID})
	return nil
}

func (w Worktree) GoesBy(name string) bool {
	return name != "" && (w.DisplayName() == name || slices.Contains(w.Earlier, name))
}

func RenameWorktreeTitle(was, name string) string {
	return "Rename worktree “" + was + "” → “" + strings.TrimSpace(name) + "”"
}

func (s *State) ItemTitleNow(card ApprovalCard, it ApprovalItem) string {
	if id := it.Param("worktree"); it.Kind == KindRename && id != "" && card.Open() {
		if wt, ok := s.Worktree(ID(id)); ok {
			return RenameWorktreeTitle(wt.DisplayName(), it.Param("name"))
		}
	}
	return it.Title
}
