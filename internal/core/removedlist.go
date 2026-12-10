package core

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type RemovedRow struct {
	RemovedWorktree
	Space   string
	Closed  bool
	Reopens bool
}

func (r RemovedRow) Waits() bool { return (r.Trash != "" || r.UndeletedIn != "") && !r.Missing }

func (r RemovedWorktree) RestoreRefused() string {
	if r.Undeleted != "" && r.Trash != "" {
		return "part of it was deleted"
	}
	return ""
}

func (r RemovedWorktree) LeftIn() string {
	if r.Trash != "" {
		return r.Trash
	}
	return r.UndeletedIn
}

func (s *State) RemovedList() []RemovedRow {
	var out []RemovedRow
	for _, r := range s.Removed {
		if !r.Gone {
			continue
		}
		if sp := s.space(r.SpaceID); sp != nil {
			out = append(out, RemovedRow{RemovedWorktree: r, Space: sp.Name})
			continue
		}
		if r.SpacePath == "" {
			continue
		}
		row := RemovedRow{RemovedWorktree: r, Space: filepath.Base(r.SpacePath), Closed: true}
		for _, c := range s.ClosedSpaces {
			if c.Space.ID == r.SpaceID {
				row.Space, row.Reopens = c.Space.Name, true
			}
		}
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(a, b RemovedRow) int { return b.At.Compare(a.At) })
	return out
}

func (s *State) RemovedSizeWhy(r RemovedWorktree) string {
	p := s.WorktreePlace(r.Worktree)
	if why := p.GoneWhy(); why != "" {
		return why
	}
	if !p.ReachedThroughItsServer() {
		return ""
	}
	if f, ok := s.Reached(r.Worktree.RemEnv); ok && f.Shown() && f.Phase != ReachBack {
		return p.Name + " doesn't answer"
	}
	return ""
}

func (s *State) RemovedSizeWords(r RemovedWorktree) string {
	if why := s.RemovedSizeWhy(r); why != "" {
		return "size unknown: " + why
	}
	if r.SizeOf == r.LeftIn() && r.LeftIn() != "" {
		return KeptSizeWords(r.Size)
	}
	if r.SizeWhy != "" {
		return "size unknown: " + r.SizeWhy
	}
	return "…"
}

func KeptSizeWords(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	return strings.Replace(SizeWords(n), ".0 GB", " GB", 1)
}

func DaysLeftWords(until, now time.Time) string {
	left := until.Sub(now)
	d := int((left + 24*time.Hour - 1) / (24 * time.Hour))
	if d <= 1 {
		return "today"
	}
	return strconv.Itoa(d) + " days left"
}

func RemovedByWords(by string) string {
	if by == "" {
		return "by you"
	}
	return by
}

type ReadKeptSizes struct{}

type KeptSizesRequested struct{}

type KeptSizeRead struct {
	ID    ID
	Trash string
	Bytes int64
	Why   string
}

func (ReadKeptSizes) isCommand()    {}
func (KeptSizeRead) isCommand()     {}
func (KeptSizesRequested) isEvent() {}

func (a *applier) applyRemovedList(cmd Command) error {
	switch c := cmd.(type) {
	case ReadKeptSizes:
		a.emit(KeptSizesRequested{})
		return nil
	case KeptSizeRead:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID && r.LeftIn() == c.Trash && c.Trash != "" })
		if i < 0 {
			return nil
		}
		r := &a.s.Removed[i]
		if c.Why != "" {
			r.SizeWhy = c.Why
			return nil
		}
		r.Size, r.SizeOf, r.SizeWhy = c.Bytes, c.Trash, ""
		return nil
	}
	return ErrUnknownCommand
}

func (r RemovedWorktree) WaitsUntil() (time.Time, bool) {
	switch {
	case !r.KeptUntil.IsZero():
		return r.KeptUntil, true
	case r.Trash == "":
		return r.At.Add(RemovedFor), true
	}
	return time.Time{}, false
}
