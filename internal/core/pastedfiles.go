package core

import (
	"fmt"
	"path"
	"strings"
)

const PasteNoticeKind = "paste"

type PasteOp string

const (
	PasteOpCopy      PasteOp = "copy"
	PasteOpMove      PasteOp = "move"
	PasteOpDuplicate PasteOp = "duplicate"
	PasteOpRename    PasteOp = "rename"
)

type PastedFile struct {
	FromWorktree ID
	From, To     string
}

type FilesPasted struct {
	WorktreeID    ID
	Dir           string
	Op            PasteOp
	Files         []PastedFile
	Gone          []string
	Failed        string
	Stopped       bool
	Copied, Total int
}

const PasteProgressKind = "paste-progress"

type StopPaste struct{ Job ID }

type StopPasteRequested StopPaste

type UndoPaste struct {
	WorktreeID ID
	Op         PasteOp
	Files      []PastedFile
}

type UndoPasteRequested UndoPaste

type PasteUndone struct {
	WorktreeID ID
	Op         PasteOp
	Back       []PastedFile
	Stuck      []string
}

func (FilesPasted) isCommand()      {}
func (UndoPaste) isCommand()        {}
func (PasteUndone) isCommand()      {}
func (StopPaste) isCommand()        {}
func (StopPasteRequested) isEvent() {}
func (UndoPasteRequested) isEvent() {}

func (a *applier) applyPasted(cmd Command) error {
	switch c := cmd.(type) {
	case FilesPasted:
		return a.filesPasted(c)
	case UndoPaste:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(UndoPasteRequested(c))
		return nil
	case PasteUndone:
		return a.pasteUndone(c)
	case StopPaste:
		a.emit(StopPasteRequested(c))
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) filesPasted(c FilesPasted) error {
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if c.Op == PasteOpMove || c.Op == PasteOpRename {
		for _, f := range c.Files {
			if err := a.followMove(f.FromWorktree, f.From, c.WorktreeID, f.To); err != nil {
				return err
			}
		}
	}
	if len(c.Files) == 0 && len(c.Gone) == 0 && c.Failed == "" {
		return nil
	}
	n := Notice{
		ID:         a.s.newID("notice"),
		Kind:       PasteNoticeKind,
		WorktreeID: wt.ID,
		Title:      pastedTitle(a.s, c),
		Body:       pastedBody(sp, wt, c),
		Info:       c.Failed == "",
		Until:      a.now.Add(DeleteUndoFor),
	}
	if len(c.Files) > 0 {
		n.Actions = []NoticeAction{{Label: "Undo", Cmd: UndoPaste{WorktreeID: wt.ID, Op: c.Op, Files: c.Files}}}
	}
	a.s.Notices = append(a.s.Notices, n)
	return nil
}

func (a *applier) followMove(fromWT ID, from string, toWT ID, to string) error {
	if fromWT == "" {
		return nil
	}
	if fromWT == toWT {
		return a.fileRenamed(FileRenamed{WorktreeID: toWT, From: from, To: to})
	}
	_, wt := a.s.worktree(fromWT)
	if wt == nil {
		return nil
	}
	return a.closeTabsOf(a.s.homeOf(wt), func(t Tab) bool { return editorUnder(t, from) }, true)
}

func editorUnder(t Tab, p string) bool {
	return len(t.Panes) > 0 && t.Panes[0].Kind == PaneEditor && !t.Panes[0].Scratch && Under(t.Panes[0].Path, p)
}

func pastedTitle(s *State, c FilesPasted) string {
	if c.Stopped {
		return fmt.Sprintf("Stopped: %s of %s %s copied", thousands(c.Copied), thousands(c.Total), plural(c.Total, "file"))
	}
	what := pasteVerb(c.Op)
	if len(c.Files) == 0 && c.Failed != "" {
		return c.Failed
	}
	if len(c.Files) == 0 {
		return "Nothing was " + what
	}
	first := path.Base(c.Files[0].To)
	items := first
	if len(c.Files) > 1 {
		items = fmt.Sprintf("%d items", len(c.Files))
	}
	switch c.Op {
	case PasteOpRename:
		return fmt.Sprintf("Renamed %s to %s", path.Base(c.Files[0].From), first)
	case PasteOpDuplicate:
		return "Duplicated " + items
	}
	where := c.Dir
	if where == "" {
		where = "the worktree's root"
	}
	for _, f := range c.Files {
		if f.FromWorktree != "" && f.FromWorktree != c.WorktreeID {
			if _, wt := s.worktree(c.WorktreeID); wt != nil {
				where = wt.DisplayName() + " · " + where
			}
			break
		}
	}
	return fmt.Sprintf("%s %s to %s", strings.ToUpper(what[:1])+what[1:], items, where)
}

func pasteVerb(op PasteOp) string {
	switch op {
	case PasteOpMove:
		return "moved"
	case PasteOpDuplicate:
		return "duplicated"
	case PasteOpRename:
		return "renamed"
	}
	return "copied"
}

func pastedBody(sp *Space, wt *Worktree, c FilesPasted) string {
	if c.Stopped {
		where := c.Dir
		if where == "" {
			where = "the worktree's root"
		}
		return "They stay in " + where
	}
	parts := []string{sp.Name + " · " + wt.DisplayName()}
	since := " since you cut it"
	if c.Op != PasteOpMove {
		since = " before it could be copied"
	}
	switch len(c.Gone) {
	case 0:
	case 1:
		parts = append(parts, c.Gone[0]+" was gone"+since)
	default:
		parts = append(parts, fmt.Sprintf("%d items were gone%s", len(c.Gone), strings.Replace(since, " it", " them", 1)))
	}
	if c.Failed != "" && len(c.Files) > 0 {
		stop := "Stopped at " + c.Failed
		if len(c.Files) > 0 {
			stop += "; the ones before it are done"
		}
		parts = append(parts, stop)
	}
	return strings.Join(parts, " · ")
}

func (a *applier) pasteUndone(c PasteUndone) error {
	_, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	for _, f := range c.Back {
		switch c.Op {
		case PasteOpMove, PasteOpRename:
			if f.FromWorktree == c.WorktreeID {
				if err := a.fileRenamed(FileRenamed{WorktreeID: c.WorktreeID, From: f.To, To: f.From}); err != nil {
					return err
				}
				continue
			}
			fallthrough
		default:
			if err := a.closeTabsOf(a.s.homeOf(wt), func(t Tab) bool { return editorUnder(t, f.To) }, true); err != nil {
				return err
			}
		}
	}
	if len(c.Stuck) > 0 {
		title := "Not everything went back"
		if len(c.Back) == 0 {
			title = "Nothing went back"
		}
		a.s.Notices = append(a.s.Notices, Notice{ID: a.s.newID("notice"), WorktreeID: wt.ID, Title: title, Body: strings.Join(c.Stuck, " · ")})
	}
	return nil
}

func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
