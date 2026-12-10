package core

import (
	"fmt"
	"slices"
	"time"
)

const SetAsideFor = 7 * 24 * time.Hour

type SetAsideFolder struct {
	ID         ID        `json:"id"`
	SpaceID    ID        `json:"spaceId"`
	RemEnv     ID        `json:"remoteEnvironment,omitempty"`
	Path       string    `json:"path"`
	Trash      string    `json:"trash"`
	Branch     string    `json:"branch,omitempty"`
	Agent      string    `json:"agent,omitempty"`
	To         ID        `json:"to,omitempty"`
	At         time.Time `json:"at"`
	Ended      bool      `json:"ended,omitempty"`
	Left       []string  `json:"left,omitempty"`
	BranchDone bool      `json:"branchDone,omitempty"`
}

type AddSetAside struct{ Folder SetAsideFolder }

type RestoreSetAside struct{ ID ID }

type ForgetSetAside struct {
	ID   ID
	Back bool
}

type SetAsideEnded struct{ ID ID }

type SetAsideBranchDone struct{ ID ID }

func (AddSetAside) isCommand()     {}
func (RestoreSetAside) isCommand() {}
func (ForgetSetAside) isCommand()  {}
func (SetAsideEnded) isCommand()   {}

func (SetAsideBranchDone) isCommand() {}

type SetAsideRestoreRequested struct{ Folder SetAsideFolder }

func (SetAsideRestoreRequested) isEvent() {}

func (s *State) SetAsideNow(now time.Time) []SetAsideFolder {
	var out []SetAsideFolder
	for i := len(s.SetAside) - 1; i >= 0; i-- {
		if f := s.SetAside[i]; now.Sub(f.At) < SetAsideFor {
			out = append(out, f)
		}
	}
	return out
}

func (s *State) ExpiredSetAside(now time.Time) []ID {
	var out []ID
	for _, f := range s.SetAside {
		if now.Sub(f.At) >= SetAsideFor {
			out = append(out, f.ID)
		}
	}
	return out
}

func (a *applier) applySetAside(cmd Command) error {
	switch c := cmd.(type) {
	case AddSetAside:
		f := c.Folder
		f.ID = a.s.newID("aside")
		if f.At.IsZero() {
			f.At = a.now
		}
		a.s.SetAside = append(a.s.SetAside, f)
		return nil
	case RestoreSetAside:
		i := slices.IndexFunc(a.s.SetAside, func(f SetAsideFolder) bool { return f.ID == c.ID })
		if i < 0 {
			return ValidationError{"that folder is no longer kept: its 7 days are over"}
		}
		a.emit(SetAsideRestoreRequested{Folder: a.s.SetAside[i]})
		return nil
	case SetFolderAside:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if n := len(wt.Tabs); n > 0 {
			return ValidationError{"the old folder stays: " + pluralWord(n, "tab is", "tabs are") + " open in it"}
		}
		if why := a.s.MoveHolds(wt.ID); why != "" {
			return ValidationError{"the old folder stays: " + why}
		}
		a.s.SettingAside = append(a.s.SettingAside, wt.ID)
		a.emit(SetFolderAsideRequested(c))
		return nil
	case SetAsideEnded:
		if i := slices.IndexFunc(a.s.SetAside, func(f SetAsideFolder) bool { return f.ID == c.ID }); i >= 0 {
			a.s.SetAside[i].Ended = true
		}
		return nil
	case SetAsideBranchDone:
		if i := slices.IndexFunc(a.s.SetAside, func(f SetAsideFolder) bool { return f.ID == c.ID }); i >= 0 {
			a.s.SetAside[i].BranchDone = true
		}
		return nil
	case FolderAsideEnded:
		a.s.SettingAside = slices.DeleteFunc(a.s.SettingAside, func(id ID) bool { return id == c.WorktreeID })
		return nil
	case ForgetSetAside:
		i := slices.IndexFunc(a.s.SetAside, func(f SetAsideFolder) bool { return f.ID == c.ID })
		if i < 0 {
			return nil
		}
		if f := a.s.SetAside[i]; c.Back {
			a.s.LeftByMoves = append(a.s.LeftByMoves, LeftFolder{SpaceID: f.SpaceID, RemEnv: f.RemEnv, Path: f.Path, At: a.now})
		}
		a.s.SetAside = slices.Delete(a.s.SetAside, i, i+1)
		return nil
	}
	return ErrUnknownCommand
}

type SetFolderAside struct {
	WorktreeID    ID
	Agent         string
	To            ID
	Result        MoveResult
	Ignored       []string
	Move          ID
	KeepIfIgnored bool
}

func (SetFolderAside) isCommand() {}

type FolderAsideEnded struct{ WorktreeID ID }

func (FolderAsideEnded) isCommand() {}

type SetFolderAsideRequested struct {
	WorktreeID    ID
	Agent         string
	To            ID
	Result        MoveResult
	Ignored       []string
	Move          ID
	KeepIfIgnored bool
}

type MoveResult struct {
	Opening string
	Took    *NoticeProgress
	Open    Command
}

func MoveResultOpening(from string, files int, fresh, cut bool) string {
	s := "from " + from
	switch {
	case !fresh:
		s += ", " + ContinueWithWords(files, true)
	case files > 0:
		s += fmt.Sprintf(", with its %d %s", files, plural(files, "file"))
	}
	if cut {
		s += " · its turn goes on there"
	}
	return s
}

func MoveTurnWait(steps []StartStep, since, ended time.Time) time.Duration {
	if since.IsZero() || !ended.After(since) {
		return 0
	}
	type span struct{ from, to time.Time }
	var ran []span
	for _, st := range steps {
		if st.Began.IsZero() {
			continue
		}
		to := ended
		if st.State == StepDone {
			to = st.Began.Add(st.Took)
		}
		ran = append(ran, span{st.Began, to})
	}
	slices.SortFunc(ran, func(a, b span) int { return a.from.Compare(b.from) })
	var waited time.Duration
	idle := since
	for _, r := range append(ran, span{ended, ended}) {
		if gap := r.from.Sub(idle); gap >= WaitShownAfter {
			waited += gap
		}
		if r.to.After(idle) {
			idle = r.to
		}
	}
	return waited
}

func MoveWaitedWords(waited, moved time.Duration) string {
	if waited <= 0 {
		return ""
	}
	return "waited " + StepTime(waited) + " for its turn, then moved in " + StepTime(moved)
}

func MoveResultProgress(steps []StartStep, began, now time.Time) *NoticeProgress {
	if began.IsZero() {
		return nil
	}
	p := &NoticeProgress{Started: began, Ended: now}
	for _, st := range steps {
		if st.State != StepDone && st.State != StepNow {
			continue
		}
		ps := ProgressStep{Name: st.Name, State: StepDone, Start: st.Began}
		switch {
		case st.Began.IsZero():
		case st.State == StepDone:
			ps.End = st.Began.Add(st.Took)
		default:
			ps.End = now
		}
		p.Steps = append(p.Steps, ps)
	}
	return p
}

func (SetFolderAsideRequested) isEvent() {}
