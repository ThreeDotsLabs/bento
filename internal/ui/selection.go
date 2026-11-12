package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type treeSelection struct {
	owner  string
	rows   map[string]bool
	anchor string
}

func (s *treeSelection) reset(owner, anchor string) {
	s.owner, s.rows, s.anchor = owner, nil, anchor
}

func (s *treeSelection) active(owner string) bool {
	return s.owner == owner && len(s.rows) > 1
}

func (s *treeSelection) has(owner, id string) bool {
	return s.active(owner) && s.rows[id]
}

func (s *treeSelection) toggle(owner, lead, id string) {
	if s.owner != owner || s.rows == nil {
		s.owner, s.rows = owner, map[string]bool{}
		if lead != "" {
			s.rows[lead] = true
		}
	}
	if s.rows[id] {
		delete(s.rows, id)
	} else {
		s.rows[id] = true
	}
	s.anchor = id
}

func (s *treeSelection) extend(owner, lead string, ids []string, id string) {
	anchor := s.anchor
	if s.owner != owner || anchor == "" {
		anchor = lead
	}
	a, b := indexOfString(ids, anchor), indexOfString(ids, id)
	if b < 0 {
		return
	}
	if a < 0 {
		a = b
	}
	s.owner, s.rows, s.anchor = owner, map[string]bool{}, anchor
	for i := min(a, b); i <= max(a, b); i++ {
		s.rows[ids[i]] = true
	}
}

func (s *treeSelection) all(owner string, ids []string) {
	s.owner, s.rows = owner, map[string]bool{}
	for _, id := range ids {
		s.rows[id] = true
	}
}

func (s *treeSelection) clear() bool {
	had := len(s.rows) > 1
	s.rows = nil
	return had
}

func indexOfString(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func (u *UI) clearMultiSelection() bool {
	switch u.focusArea {
	case areaCommit:
		return u.commit.sel.clear()
	case areaPulls:
		return u.prs.sel.clear()
	case areaSpaces:
		had := u.spacesSel.active(spacesSelOwner)
		u.dropSpacesSelection()
		return had
	case areaAgents:
		had := u.agentsSel.active(agentsSelOwner)
		u.dropAgentsSelection()
		return had
	}
	return false
}

func (u *UI) treeRowFill(gtx layout.Context, c *widget.Clickable, id string, lead, multi bool, area focusArea, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.treeRowQuiet(gtx, c, id, lead, multi, area, colour{}, height, content)
}

func (u *UI) treeRowQuiet(gtx layout.Context, c *widget.Clickable, id string, lead, multi bool, area focusArea, quiet colour, height unit.Dp, content layout.Widget) layout.Dimensions {
	fill := theme.SelectedInactive
	if u.focusArea == area {
		fill = theme.Selected
	}
	if multi && !lead {
		fill = theme.MultiSelected
	}
	return u.clickRowBase(gtx, c, id, lead || multi, fill, quiet, height, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(lead || multi).Add(gtx.Ops)
		return content(gtx)
	})
}

type markTarget struct {
	key, hash string
	also      []string
	content   string
}

func (u *UI) markMany(wt core.Worktree, targets []markTarget, on bool) {
	listed := map[string]bool{}
	cmd := core.SetMarks{WorktreeID: wt.ID}
	files := 0
	list := func(key string) {
		if !listed[key] {
			listed[key] = true
			cmd.Paths = append(cmd.Paths, key)
		}
	}
	for _, t := range targets {
		if listed[t.key] {
			continue
		}
		files++
		list(t.key)
		if on {
			cmd.Marks = append(cmd.Marks, core.ReviewMark{Path: t.key, Hash: t.hash, Hunks: u.diffPaneHere().hunksFor(wt.ID, t.key), Content: t.content})
			continue
		}
		for _, k := range t.also {
			list(k)
		}
	}
	if files == 0 {
		return
	}
	if len(cmd.Paths) == 1 {
		t := targets[0]
		mr := core.MarkReviewed{WorktreeID: wt.ID, Path: t.key, Hash: t.hash, On: on, Content: t.content}
		if on {
			mr.Hunks = u.diffPaneHere().hunksFor(wt.ID, t.key)
		}
		u.sink.Push(mr)
		return
	}
	undo := core.SetMarks{WorktreeID: wt.ID, Paths: cmd.Paths}
	for _, m := range wt.Review.Marks {
		if listed[m.Path] {
			undo.Marks = append(undo.Marks, m)
		}
	}
	u.sink.Push(cmd)
	if files < 2 {
		return
	}
	what := "reviewed"
	if !on {
		what = "not reviewed"
	}
	u.sink.Push(core.AddNotice{Notice: core.Notice{
		Title:     fmt.Sprintf("Marked %s as %s", plural(files, "file", "files"), what),
		Info:      true,
		Open:      undo,
		OpenLabel: "Undo",
	}})
}

type markState int

const (
	marksNone markState = iota
	marksSome
	marksAll
)

func (m markState) suffix() string {
	switch m {
	case marksAll:
		return ":all"
	case marksSome:
		return ":some"
	}
	return ":none"
}

func (u *UI) headerEye(gtx layout.Context, c *widget.Clickable, id string, state markState, hovered bool) layout.Dimensions {
	colour := theme.TextFaint
	switch {
	case state == marksAll:
		colour = theme.StatusColor(core.Done)
	case state == marksSome || hovered:
		colour = theme.TextDim
	}
	return c.Layout(gtx, labelled(id+state.suffix(), func(gtx layout.Context) layout.Dimensions {
		return smallIconColour(gtx, u.icons.eye, theme.IconInline, colour)
	}))
}

func headerMenu(prefix, what string, n int, all bool, mark, unmark func(), rest ...menuItem) []menuItem {
	items := []menuItem{
		{id: prefix + "-mark-reviewed", label: fmt.Sprintf("Mark %s as Reviewed (%s)", what, plural(n, "file", "files")), action: mark},
		{id: prefix + "-mark-not-reviewed", label: fmt.Sprintf("Mark %s as Not Reviewed", what), disabled: !all && n == 0, action: unmark},
	}
	if len(rest) > 0 {
		items = append(items, separator())
		items = append(items, rest...)
	}
	return items
}

func joinPaths(paths []string) string { return strings.Join(paths, "\n") }

const rowStateTTL = 600

type seenState interface{ lastSeen() int }

func (s *changeRowState) lastSeen() int { return s.seen }
func (s *prRowState) lastSeen() int     { return s.seen }

func sweepRowStates[S seenState](states map[string]S, frame int) {
	if frame%rowStateTTL != 0 {
		return
	}
	for id, st := range states {
		if st.lastSeen() < frame-rowStateTTL {
			delete(states, id)
		}
	}
}

type hideGuard struct {
	owner        string
	hidden, next map[string]bool
	built        bool
	at           time.Time
}

const hideGuardFor = 400 * time.Millisecond

func (g *hideGuard) begin() {
	if g.next == nil {
		g.next = map[string]bool{}
	}
	clear(g.next)
	g.built = true
}

func (g *hideGuard) hid(p string) { g.next[p] = true }

func (g *hideGuard) end(owner string, now time.Time) {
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

func (g *hideGuard) holds(now time.Time) bool {
	return !g.at.IsZero() && now.Sub(g.at) < hideGuardFor
}
