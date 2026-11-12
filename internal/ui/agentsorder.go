package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const agentsHoldRelease = 300 * time.Millisecond

func agentOrder(s *core.State) []core.ID {
	idx := make([]int, len(s.Agents))
	for i := range idx {
		idx[i] = i
	}
	if s.Sidebar.AgentsSort == core.SortBySpace {
		spaceIdx := make(map[core.ID]int, len(s.Spaces))
		for i := range s.Spaces {
			spaceIdx[s.Spaces[i].ID] = i
		}
		sort.SliceStable(idx, func(i, j int) bool {
			return spaceIdx[s.Agents[idx[i]].SpaceID] < spaceIdx[s.Agents[idx[j]].SpaceID]
		})
	} else {
		sort.SliceStable(idx, func(i, j int) bool {
			return s.Agents[idx[i]].OrderAt().After(s.Agents[idx[j]].OrderAt())
		})
	}
	ids := make([]core.ID, len(idx))
	for i, at := range idx {
		ids[i] = s.Agents[at].ID
	}
	return ids
}

type agentOrderMemo struct {
	sort   core.AgentSort
	spaces []core.ID
	agents []agentOrderInput
	ids    []core.ID
}

type agentOrderInput struct {
	id, space core.ID
	at        time.Time
}

func (u *UI) agentOrder() []core.ID {
	m, s := &u.agents.orderMemo, u.state
	if m.ids == nil || !m.same(s) {
		m.ids = agentOrder(s)
		m.note(s)
	}
	return m.ids
}

func (m *agentOrderMemo) note(s *core.State) {
	m.sort = s.Sidebar.AgentsSort
	m.spaces = m.spaces[:0]
	for i := range s.Spaces {
		m.spaces = append(m.spaces, s.Spaces[i].ID)
	}
	m.agents = m.agents[:0]
	for i := range s.Agents {
		a := &s.Agents[i]
		m.agents = append(m.agents, agentOrderInput{id: a.ID, space: a.SpaceID, at: a.OrderAt()})
	}
}

func (m *agentOrderMemo) same(s *core.State) bool {
	if m.sort != s.Sidebar.AgentsSort || len(m.spaces) != len(s.Spaces) || len(m.agents) != len(s.Agents) {
		return false
	}
	for i := range s.Spaces {
		if m.spaces[i] != s.Spaces[i].ID {
			return false
		}
	}
	for i := range s.Agents {
		a, in := &s.Agents[i], &m.agents[i]
		if in.id != a.ID || in.space != a.SpaceID || !in.at.Equal(a.OrderAt()) {
			return false
		}
	}
	return true
}

func heldOrder(held, fresh []core.ID) []core.ID {
	out := make([]core.ID, 0, len(fresh))
	for _, id := range fresh {
		if !slices.Contains(held, id) {
			out = append(out, id)
		}
	}
	for _, id := range held {
		if slices.Contains(fresh, id) {
			out = append(out, id)
		}
	}
	return out
}

func agentRowsFor(s *core.State, order []core.ID, grouped bool) []agentRow {
	byID := make(map[core.ID]*core.Agent, len(s.Agents))
	for i := range s.Agents {
		byID[s.Agents[i].ID] = &s.Agents[i]
	}
	spaceOf := func(id core.ID) *core.Space {
		for i := range s.Spaces {
			if s.Spaces[i].ID == id {
				return &s.Spaces[i]
			}
		}
		return &core.Space{}
	}
	row := func(ag *core.Agent) agentRow {
		sp := spaceOf(ag.SpaceID)
		branch := ""
		for i := range sp.Worktrees {
			if sp.Worktrees[i].ID == ag.WorktreeID {
				branch = agentBranch(sp.Worktrees[i])
			}
		}
		return agentRow{agent: ag, space: sp, branch: branch}
	}
	rows := make([]agentRow, 0, len(order)+len(s.Spaces))
	if !grouped {
		for _, id := range order {
			if ag, ok := byID[id]; ok {
				rows = append(rows, row(ag))
			}
		}
		return rows
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		header := false
		for _, id := range order {
			ag, ok := byID[id]
			if !ok || ag.SpaceID != sp.ID {
				continue
			}
			if !header {
				rows = append(rows, agentRow{header: sp.Name, space: sp})
				header = true
			}
			rows = append(rows, row(ag))
		}
	}
	return rows
}

func agentBranch(wt core.Worktree) string {
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return wt.DisplayName()
	}
	return wt.Branch
}

func ageUnit(d time.Duration) time.Duration {
	switch {
	case d < time.Hour:
		return time.Minute
	case d < 24*time.Hour:
		return time.Hour
	}
	return 24 * time.Hour
}

func ageLabel(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
}

func showsAge(ag core.Agent) bool {
	return !ag.OrderAt().IsZero() && !resumable(ag)
}

func dialSweep(d time.Duration) float32 {
	const hand = 0.3
	minutes := min(int(d/time.Minute), 60)
	return max(float32(minutes)/60*2*math.Pi, hand)
}

func (u *UI) runningDial(gtx layout.Context, d time.Duration, c color.NRGBA) layout.Dimensions {
	px := gtx.Dp(9)
	width := float32(max(gtx.Dp(1), 1))
	r := float32(px)/2 - width/2
	u.strokes.arc(gtx, px, r, 0, 2*math.Pi, width, c)
	u.strokes.sector(gtx, px, r, -math.Pi/2, dialSweep(d), c)
	return layout.Dimensions{Size: image.Pt(px, px)}
}

func nextAgeChange(agents []core.Agent, now time.Time) (time.Time, bool) {
	var next time.Time
	for _, ag := range agents {
		if !showsAge(ag) {
			continue
		}
		d := max(now.Sub(ag.OrderAt()), 0)
		step := ageUnit(d)
		at := ag.OrderAt().Add((d/step + 1) * step)
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	return next, !next.IsZero()
}

func clockTime(t, now time.Time) string {
	t = t.In(now.Location())
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("Mon 2 Jan 15:04")
}

func ageTip(ag core.Agent, now time.Time) string {
	at := clockTime(ag.LastEventAt, now)
	turn := "working since " + clockTime(ag.TurnAt, now)
	if ag.TurnPrompted {
		turn = "prompt sent " + clockTime(ag.TurnAt, now)
	}
	switch {
	case ag.Status == core.Interrupted:
		return "Interrupted by the restart " + at + " · its turn did not finish"
	case ag.Status == core.Working && ag.TurnPrompted:
		return "Prompt sent " + clockTime(ag.TurnAt, now) + " · working"
	case ag.Status == core.Working && !ag.TurnAt.IsZero():
		return "Working since " + clockTime(ag.TurnAt, now)
	case ag.Status == core.Blocked:
		return "Asked for input " + at
	case ag.TurnAt.After(ag.LastEventAt) && ag.TurnStopped:
		return "Stopped by you · " + turn
	case ag.TurnAt.After(ag.LastEventAt):
		return strings.ToUpper(turn[:1]) + turn[1:]
	case ag.LastNews == core.NewsAsked:
		return "Asked for input " + at
	case ag.LastNews == core.NewsStarted:
		return "Started " + at
	case ag.Status == core.Done:
		return "Finished " + at + " · in Needs you until you open it"
	case !ag.DoneAt.Before(ag.LastEventAt) && ag.DoneByLook:
		return "Finished " + at + " · seen " + clockTime(ag.DoneAt, now)
	case !ag.DoneAt.Before(ag.LastEventAt):
		return "Finished " + at + " · Done " + clockTime(ag.DoneAt, now)
	}
	return "Finished " + at
}

type hoverState struct {
	tag     int
	inside  bool
	movedAt time.Time
}

func (h *hoverState) layout(gtx layout.Context, w layout.Widget) layout.Dimensions {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &h.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			h.inside = e.Kind == pointer.Enter || e.Kind == pointer.Move
			if h.inside {
				h.movedAt = gtx.Now
			}
		}
	}
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &h.tag)
	call.Add(gtx.Ops)
	return dims
}

func (v *agentsView) updateOrder(u *UI, gtx layout.Context) {
	fresh := u.agentOrder()
	sortNow := u.state.Sidebar.AgentsSort
	if v.using(u) {
		v.holdUntil = gtx.Now.Add(agentsHoldRelease)
	}
	hidden := u.state.Sidebar.AgentsHideSaid
	if v.order == nil || sortNow != v.orderSort || hidden != v.said.hidden || !gtx.Now.Before(v.holdUntil) {
		v.order, v.orderSort = fresh, sortNow
		v.said.take(u)
		return
	}
	v.order = heldOrder(v.order, fresh)
	if !slices.Equal(v.order, fresh) || v.said.stale(u) {
		u.wakeAt(v.holdUntil)
	}
}

func (v *agentsView) using(u *UI) bool {
	if v.hover.inside || v.sortMenu.area.Active() || u.focusArea == areaAgents {
		return true
	}
	for _, ag := range u.state.Agents {
		if u.rename.active(renamePane, ag.PaneID) {
			return true
		}
		if st, ok := u.rows[ag.ID]; ok && st.menu.area.Active() {
			return true
		}
	}
	return false
}
