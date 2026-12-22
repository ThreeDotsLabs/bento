package core

import (
	"path"
)

const ScratchesBalloonPlace = "Scratches"

type DeleteScratch struct {
	Path string
}

type ScratchDeleteRequested struct {
	Path string
}

type ScratchDeleted struct {
	Path, Trashed string
}

type RestoreScratch struct {
	Path, Trashed string
	Reopen        []ID
}

type ScratchRestoreRequested struct {
	Path, Trashed string
	Reopen        []ID
}

type ScratchRestored struct {
	Path   string
	Reopen []ID
}

func (DeleteScratch) isCommand()         {}
func (ScratchDeleted) isCommand()        {}
func (RestoreScratch) isCommand()        {}
func (ScratchRestored) isCommand()       {}
func (ScratchDeleteRequested) isEvent()  {}
func (ScratchRestoreRequested) isEvent() {}

func scratchPathWhy(p string) string {
	if p == "" || !path.IsAbs(p) || path.Clean(p) != p || p == "/" {
		return "delete: not a scratch file: " + p
	}
	return ""
}

func (a *applier) applyDeleteScratch(cmd Command) error {
	switch c := cmd.(type) {
	case DeleteScratch:
		if why := scratchPathWhy(c.Path); why != "" {
			return ValidationError{why}
		}
		a.emit(ScratchDeleteRequested(c))
		return nil
	case ScratchDeleted:
		return a.scratchDeleted(c)
	case RestoreScratch:
		if why := scratchPathWhy(c.Path); why != "" {
			return ValidationError{why}
		}
		a.emit(ScratchRestoreRequested(c))
		return nil
	case ScratchRestored:
		for _, id := range c.Reopen {
			if _, wt := a.s.worktree(id); wt == nil {
				continue
			}
			if err := a.openFile(OpenFile{WorktreeID: id, Path: c.Path, Scratch: true, Pin: true}); err != nil {
				return err
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func isScratchTab(t Tab, p string) bool {
	return len(t.Panes) > 0 && t.Panes[0].Kind == PaneEditor && t.Panes[0].Scratch && t.Panes[0].Path == p
}

func (a *applier) scratchDeleted(c ScratchDeleted) error {
	gone := func(t Tab) bool { return isScratchTab(t, c.Path) }
	var reopen []ID
	for si := range a.s.Spaces {
		for wi := range a.s.Spaces[si].Worktrees {
			wt := &a.s.Spaces[si].Worktrees[wi]
			has := false
			for ti := range wt.Tabs {
				if gone(wt.Tabs[ti]) {
					has = true
					break
				}
			}
			if !has {
				continue
			}
			reopen = append(reopen, wt.ID)
			if err := a.closeTabsOf(a.s.homeOf(wt), gone, true); err != nil {
				return err
			}
		}
	}
	if c.Trashed == "" {
		return nil
	}
	n := Notice{
		ID:      a.s.newID("notice"),
		Kind:    DeleteNoticeKind,
		Title:   "Deleted " + path.Base(c.Path),
		Body:    ScratchesBalloonPlace + " · in " + Place{}.Trash(),
		Info:    true,
		Until:   a.now.Add(DeleteUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: RestoreScratch{Path: c.Path, Trashed: c.Trashed, Reopen: reopen}}},
	}
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
	return nil
}
