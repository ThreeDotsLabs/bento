package core

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

const DeleteNoticeKind = "delete"

const DeleteUndoFor = 10 * time.Second

type DeleteTreeFiles struct {
	WorktreeID ID
	Paths      []string
}

type TrashedFile struct {
	Path, Trashed string
}

type TreeFilesDeleted struct {
	WorktreeID ID
	Files      []TrashedFile
}

type RestoreDeleted struct {
	WorktreeID ID
	Files      []TrashedFile
	Reopen     []string
}

type FilesRestored struct {
	WorktreeID ID
	Back       []string
	Reopen     []string
}

type FilesOnDisk struct {
	WorktreeID ID
	Gone, Back []string
}

const MaxDeletedFiles = 200

type TreeDeleteRequested struct {
	WorktreeID ID
	Paths      []string
}

type RestoreRequested struct {
	WorktreeID ID
	Files      []TrashedFile
	Reopen     []string
}

func (DeleteTreeFiles) isCommand()   {}
func (TreeFilesDeleted) isCommand()  {}
func (RestoreDeleted) isCommand()    {}
func (FilesRestored) isCommand()     {}
func (FilesOnDisk) isCommand()       {}
func (TreeDeleteRequested) isEvent() {}
func (RestoreRequested) isEvent()    {}

func Under(p, dir string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }

func (a *applier) applyDeleteFiles(cmd Command) error {
	switch c := cmd.(type) {
	case DeleteTreeFiles:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if len(c.Paths) == 0 {
			return ValidationError{"no files selected"}
		}
		for _, p := range c.Paths {
			if !insideWorktree(p) {
				return ValidationError{"delete: path outside the worktree: " + p}
			}
		}
		if why := a.s.RemEnvFileWhy(FileOpDelete, c.WorktreeID, c.WorktreeID); why != "" {
			return ValidationError{CantOnRemEnv(FileOpDelete, why)}
		}
		a.emit(TreeDeleteRequested{WorktreeID: c.WorktreeID, Paths: c.Paths})
		return nil
	case TreeFilesDeleted:
		return a.treeFilesDeleted(c)
	case RestoreDeleted:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(RestoreRequested(c))
		return nil
	case FilesRestored:
		if _, wt := a.s.worktree(c.WorktreeID); wt != nil {
			wt.forgetDeleted(c.Back)
		}
		for _, p := range c.Reopen {
			if err := a.openFile(OpenFile{WorktreeID: c.WorktreeID, Path: p, Pin: true}); err != nil {
				return err
			}
		}
		return nil
	case FilesOnDisk:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		for _, p := range c.Gone {
			if _, ok := wt.deletedFile(p); !ok {
				wt.noteDeleted(DeletedFile{Path: p})
			}
		}
		wt.forgetDeleted(c.Back)
		return nil
	}
	return ErrUnknownCommand
}

func (w *Worktree) deletedFile(p string) (DeletedFile, bool) {
	for i := len(w.Deleted) - 1; i >= 0; i-- {
		if d := w.Deleted[i]; Under(p, d.Path) {
			return d, true
		}
	}
	return DeletedFile{}, false
}

func (w *Worktree) noteDeleted(d DeletedFile) {
	w.Deleted = slices.DeleteFunc(w.Deleted, func(o DeletedFile) bool { return o.Path == d.Path })
	w.Deleted = append(w.Deleted, d)
	if n := len(w.Deleted); n > MaxDeletedFiles {
		w.Deleted = slices.Delete(w.Deleted, 0, n-MaxDeletedFiles)
	}
}

func (w *Worktree) forgetDeleted(back []string) {
	if len(back) == 0 || len(w.Deleted) == 0 {
		return
	}
	w.Deleted = slices.DeleteFunc(w.Deleted, func(d DeletedFile) bool { return slices.Contains(back, d.Path) })
}

func (s *State) FileDeleted(worktreeID ID, p string) (DeletedFile, bool) {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return DeletedFile{}, false
	}
	return wt.deletedFile(p)
}

func (s *State) PlacedFiles(worktreeID ID) []string {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return nil
	}
	var out []string
	add := func(p string) {
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for _, p := range s.Nav.Places {
		if p.Kind == PaneEditor && p.WorktreeID == worktreeID {
			add(p.Path)
		}
	}
	for _, r := range s.Recent {
		if r.Kind == PaneEditor && r.WorktreeID == worktreeID {
			add(r.Path)
		}
	}
	for _, d := range wt.Deleted {
		add(d.Path)
	}
	return out
}

func (a *applier) treeFilesDeleted(c TreeFilesDeleted) error {
	_, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if len(c.Files) == 0 {
		return nil
	}
	for _, f := range c.Files {
		wt.noteDeleted(DeletedFile{Path: f.Path, Trashed: f.Trashed})
	}
	gone := func(t Tab) bool {
		if len(t.Panes) == 0 || t.Panes[0].Kind != PaneEditor || t.Panes[0].Scratch {
			return false
		}
		for _, f := range c.Files {
			if Under(t.Panes[0].Path, f.Path) {
				return true
			}
		}
		return false
	}
	var reopen []string
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if gone(*t) {
			reopen = append(reopen, t.Panes[0].Path)
		}
	}
	if len(reopen) > 0 {
		if err := a.closeTabsOf(a.s.homeOf(wt), gone, true); err != nil {
			return err
		}
	}
	title := "Deleted " + path.Base(c.Files[0].Path)
	if len(c.Files) > 1 {
		title = fmt.Sprintf("Deleted %d items", len(c.Files))
	}
	n := Notice{
		ID:         a.s.newID("notice"),
		Kind:       DeleteNoticeKind,
		WorktreeID: wt.ID,
		Title:      title,
		Body:       wt.DisplayName() + " · in " + a.s.WorktreePlace(*wt).Trash(),
		Info:       true,
		Until:      a.now.Add(DeleteUndoFor),
		Actions:    []NoticeAction{{Label: "Undo", Cmd: RestoreDeleted{WorktreeID: wt.ID, Files: c.Files, Reopen: reopen}}},
	}
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
	return nil
}
