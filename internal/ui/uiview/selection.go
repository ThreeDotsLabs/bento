package uiview

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type TreeSelection struct {
	owner  string
	Rows   map[string]bool
	Anchor string
}

func (s *TreeSelection) Reset(owner, anchor string) {
	s.owner, s.Rows, s.Anchor = owner, nil, anchor
}

func (s *TreeSelection) Active(owner string) bool {
	return s.owner == owner && len(s.Rows) > 1
}

func (s *TreeSelection) Has(owner, id string) bool {
	return s.Active(owner) && s.Rows[id]
}

func (s *TreeSelection) Toggle(owner, lead, id string) {
	if s.owner != owner || s.Rows == nil {
		s.owner, s.Rows = owner, map[string]bool{}
		if lead != "" {
			s.Rows[lead] = true
		}
	}
	if s.Rows[id] {
		delete(s.Rows, id)
	} else {
		s.Rows[id] = true
	}
	s.Anchor = id
}

func (s *TreeSelection) Extend(owner, lead string, ids []string, id string) {
	anchor := s.Anchor
	if s.owner != owner || anchor == "" {
		anchor = lead
	}
	a, b := IndexOfString(ids, anchor), IndexOfString(ids, id)
	if b < 0 {
		return
	}
	if a < 0 {
		a = b
	}
	s.owner, s.Rows, s.Anchor = owner, map[string]bool{}, anchor
	for i := min(a, b); i <= max(a, b); i++ {
		s.Rows[ids[i]] = true
	}
}

func (s *TreeSelection) All(owner string, ids []string) {
	s.owner, s.Rows = owner, map[string]bool{}
	for _, id := range ids {
		s.Rows[id] = true
	}
}

func (s *TreeSelection) Clear() bool {
	had := len(s.Rows) > 1
	s.Rows = nil
	return had
}

func IndexOfString(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

type MarkTarget struct {
	Key, Hash string
	Also      []string
	Content   string
}

type MarkState int

const (
	MarksNone MarkState = iota
	MarksSome
	MarksAll
)

func (m MarkState) Suffix() string {
	switch m {
	case MarksAll:
		return ":all"
	case MarksSome:
		return ":some"
	}
	return ":none"
}

func HeaderMenu(prefix, what string, n int, all bool, mark, unmark func(), rest ...menus.MenuItem) []menus.MenuItem {
	noneYet := ""
	if !all && n == 0 {
		noneYet = "none reviewed yet"
	}
	items := []menus.MenuItem{
		{Id: prefix + "-mark-reviewed", Label: fmt.Sprintf("Mark %s as Reviewed (%s)", what, kit.Plural(n, "file", "files")), Action: mark},
		menus.MenuItem{Id: prefix + "-mark-not-reviewed", Label: fmt.Sprintf("Mark %s as Not Reviewed", what), Action: unmark}.Unless(noneYet),
	}
	if len(rest) > 0 {
		items = append(items, menus.Separator())
		items = append(items, rest...)
	}
	return items
}

func JoinPaths(paths []string) string { return strings.Join(paths, "\n") }

const RowStateTTL = 600

type seenState interface{ LastSeen() int }

func SweepRowStates[S seenState](states map[string]S, frame int) {
	if frame%RowStateTTL != 0 {
		return
	}
	for id, st := range states {
		if st.LastSeen() < frame-RowStateTTL {
			delete(states, id)
		}
	}
}

type HideGuard struct {
	owner        string
	hidden, next map[string]bool
	built        bool
	at           time.Time
}

const hideGuardFor = 400 * time.Millisecond

func (g *HideGuard) Begin() {
	if g.next == nil {
		g.next = map[string]bool{}
	}
	clear(g.next)
	g.built = true
}

func (g *HideGuard) Hid(p string) { g.next[p] = true }

func (g *HideGuard) End(owner string, now time.Time) {
	if !g.built {
		return
	}
	g.built = false
	if owner == g.owner {
		for p := range g.next {
			if !g.hidden[p] {
				g.at = now
				break
			}
		}
	}
	g.owner = owner
	g.hidden, g.next = g.next, g.hidden
}

func (g *HideGuard) Holds(now time.Time) bool {
	return !g.at.IsZero() && now.Sub(g.at) < hideGuardFor
}
