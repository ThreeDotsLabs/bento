package core

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type SeenMarks map[string]SeenFile

type SeenFile struct {
	Contents []string
	Changes  []string
	At       int64
}

const (
	MaxSeenFiles    = 20000
	maxSeenContents = 8
	maxSeenChanges  = 512
)

func (m SeenMarks) Has(path, content string) bool {
	return content != "" && slices.Contains(m[path].Contents, content)
}

func (m SeenMarks) HasChange(path, key string) bool {
	return key != "" && slices.Contains(m[path].Changes, key)
}

type SeeChanges struct {
	WorktreeID ID
	Path       string
	Content    string
	Changes    []string
}

type SeenTarget struct {
	Path, Content string
}

type MarkSeen struct {
	WorktreeID ID
	Files      []SeenTarget
	On         bool
	Unmark     []string
}

type SetSeen struct {
	WorktreeID ID
	Paths      []string
	Marks      SeenMarks
	MarkPaths  []string
	Reviewed   []ReviewMark
}

func (SeeChanges) isCommand() {}
func (MarkSeen) isCommand()   {}
func (SetSeen) isCommand()    {}

func (a *applier) applySeen(cmd Command) error {
	switch c := cmd.(type) {
	case SeeChanges:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Path == "" || c.Content == "" && len(c.Changes) == 0 {
			return nil
		}
		f := wt.Review.Seen[c.Path]
		before := len(f.Contents) + len(f.Changes)
		f.Contents = addKeys(f.Contents, maxSeenContents, c.Content)
		f.Changes = addKeys(f.Changes, maxSeenChanges, c.Changes...)
		if len(f.Contents)+len(f.Changes) == before && sameKeys(wt.Review.Seen[c.Path], f) {
			return nil
		}
		f.At = a.now.Unix()
		wt.Review.Seen = wt.Review.Seen.with(map[string]SeenFile{c.Path: f}, nil)
		a.emit(ReviewChanged{wt.ID})
		return nil
	case MarkSeen:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		set := map[string]SeenFile{}
		var drop []string
		for _, t := range c.Files {
			if t.Path == "" {
				continue
			}
			if !c.On {
				if _, ok := wt.Review.Seen[t.Path]; ok {
					drop = append(drop, t.Path)
				}
				continue
			}
			if t.Content == "" || wt.Review.Seen.Has(t.Path, t.Content) {
				continue
			}
			f, ok := set[t.Path]
			if !ok {
				f = wt.Review.Seen[t.Path]
			}
			f.Contents = addKeys(f.Contents, maxSeenContents, t.Content)
			f.At = a.now.Unix()
			set[t.Path] = f
		}
		unmarked := false
		if !c.On && len(c.Unmark) > 0 {
			before := len(wt.Review.Marks)
			marks := slices.DeleteFunc(slices.Clone(wt.Review.Marks), func(m ReviewMark) bool { return slices.Contains(c.Unmark, m.Path) })
			if len(marks) == 0 {
				marks = nil
			}
			wt.Review.Marks, unmarked = marks, len(marks) != before
		}
		if len(set) == 0 && len(drop) == 0 && !unmarked {
			return nil
		}
		if len(set) > 0 || len(drop) > 0 {
			wt.Review.Seen = wt.Review.Seen.with(set, drop)
		}
		a.emit(ReviewChanged{wt.ID})
		return nil
	case SetShipUnread:
		if a.s.ShipUnread == nil {
			a.s.ShipUnread = map[ID]int{}
		}
		if len(a.s.ShipUnread) > 64 {
			clear(a.s.ShipUnread)
		}
		a.s.ShipUnread[c.CardID] = c.Unread
		return nil
	case SetSeen:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		set := map[string]SeenFile{}
		var drop []string
		for _, p := range c.Paths {
			if f, ok := c.Marks[p]; ok {
				set[p] = f
			} else {
				drop = append(drop, p)
			}
		}
		wt.Review.Seen = wt.Review.Seen.with(set, drop)
		if len(c.MarkPaths) > 0 {
			marks := slices.DeleteFunc(slices.Clone(wt.Review.Marks), func(m ReviewMark) bool { return slices.Contains(c.MarkPaths, m.Path) })
			for _, m := range c.Reviewed {
				if slices.Contains(c.MarkPaths, m.Path) {
					marks = append(marks, m)
				}
			}
			if len(marks) == 0 {
				marks = nil
			}
			wt.Review.Marks = marks
		}
		a.emit(ReviewChanged{wt.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (m SeenMarks) with(set map[string]SeenFile, drop []string) SeenMarks {
	out := make(SeenMarks, len(m)+len(set))
	maps.Copy(out, m)
	maps.Copy(out, set)
	for _, p := range drop {
		delete(out, p)
	}
	if len(out) > MaxSeenFiles {
		paths := slices.Collect(maps.Keys(out))
		slices.SortFunc(paths, func(a, b string) int {
			if d := out[a].At - out[b].At; d != 0 {
				if d < 0 {
					return -1
				}
				return 1
			}
			return strings.Compare(a, b)
		})
		for _, p := range paths[:len(out)-MaxSeenFiles] {
			delete(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func addKeys(keys []string, max int, add ...string) []string {
	out := keys
	cloned := false
	for _, k := range add {
		if k == "" || slices.Contains(out, k) {
			continue
		}
		if !cloned {
			out, cloned = slices.Clone(out), true
		}
		out = append(out, k)
	}
	if len(out) > max {
		out = slices.Clone(out[len(out)-max:])
	}
	return out
}

func sameKeys(a, b SeenFile) bool {
	return slices.Equal(a.Contents, b.Contents) && slices.Equal(a.Changes, b.Changes)
}

func (m SeenMarks) MarshalJSON() ([]byte, error) {
	paths := slices.Sorted(maps.Keys(m))
	var b strings.Builder
	for _, p := range paths {
		if p == "" || strings.ContainsAny(p, "\n\r") {
			continue
		}
		f := m[p]
		b.WriteString(strconv.FormatInt(f.At, 10))
		b.WriteByte(' ')
		writeKeys(&b, f.Contents)
		b.WriteByte(' ')
		writeKeys(&b, f.Changes)
		b.WriteByte(' ')
		b.WriteString(p)
		b.WriteByte('\n')
	}
	return json.Marshal(b.String())
}

func writeKeys(b *strings.Builder, keys []string) {
	if len(keys) == 0 {
		b.WriteByte('-')
		return
	}
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k)
	}
}

func (m *SeenMarks) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	out := SeenMarks{}
	for line := range strings.SplitSeq(s, "\n") {
		at, rest, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		contents, rest, ok := strings.Cut(rest, " ")
		if !ok {
			continue
		}
		changes, p, ok := strings.Cut(rest, " ")
		if !ok || p == "" {
			continue
		}
		n, err := strconv.ParseInt(at, 10, 64)
		if err != nil {
			continue
		}
		out[p] = SeenFile{Contents: readKeys(contents), Changes: readKeys(changes), At: n}
	}
	if len(out) == 0 {
		out = nil
	}
	*m = out
	return nil
}

func readKeys(s string) []string {
	if s == "-" || s == "" {
		return nil
	}
	var out []string
	for k := range strings.SplitSeq(s, ",") {
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}
