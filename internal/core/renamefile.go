package core

import (
	"path"
	"strings"
)

type RenameFile struct {
	WorktreeID ID
	Path       string
	Name       string
}

type FileRenamed struct {
	WorktreeID ID
	From, To   string
}

type FileRenameRequested struct {
	WorktreeID ID
	From, To   string
}

func (RenameFile) isCommand()        {}
func (FileRenamed) isCommand()       {}
func (FileRenameRequested) isEvent() {}

func insideWorktree(p string) bool {
	return p != "" && p != "." && !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../")
}

func (a *applier) renameFile(c RenameFile) error {
	if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if !insideWorktree(c.Path) {
		return ValidationError{"rename: path outside the worktree: " + c.Path}
	}
	name := strings.TrimSpace(c.Name)
	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return ValidationError{"rename: not a file name: " + c.Name}
	}
	to := path.Join(path.Dir(c.Path), name)
	if to == c.Path {
		return nil
	}
	a.emit(FileRenameRequested{WorktreeID: c.WorktreeID, From: c.Path, To: to})
	return nil
}

func (a *applier) fileRenamed(c FileRenamed) error {
	_, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if len(t.Panes) == 0 || t.Panes[0].Kind != PaneEditor || t.Panes[0].Scratch {
			continue
		}
		p := &t.Panes[0]
		switch {
		case p.Path == c.From:
			p.Path = c.To
		case strings.HasPrefix(p.Path, c.From+"/"):
			p.Path = c.To + strings.TrimPrefix(p.Path, c.From)
		default:
			continue
		}
		if !t.Renamed {
			t.Title = EditorTabTitle(p.Path)
		}
	}
	return nil
}
