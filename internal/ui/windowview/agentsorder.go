package windowview

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const agentsHoldRelease = 300 * time.Millisecond

func AgentOrder(s *core.State) []core.ID {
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

func (u *WindowView) AgentOrder() []core.ID {
	m, s := &u.Agents.orderMemo, u.State()
	if m.ids == nil || !m.same(s) {
		m.ids = AgentOrder(s)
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

func HeldOrder(held, fresh []core.ID) []core.ID {
	if slices.Equal(held, fresh) {
		return fresh
	}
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

func AgentRowsFor(s *core.State, order []core.ID, grouped bool) []agentRow {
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
		if wsp, wt := s.WorktreeRef(ag.WorktreeID); wt != nil && wsp == sp {
			branch = wt.DisplayName()
		}
		return agentRow{Agent: ag, Space: sp, branch: branch}
	}
	rows := make([]agentRow, 0, len(order)+len(s.Spaces))
	if !grouped {
		for _, id := range order {
			if ag := s.AgentRef(id); ag != nil {
				rows = append(rows, row(ag))
			}
		}
		return rows
	}
	at := make([]int32, len(s.Spaces)+1)
	spaceIdx := func(id core.ID) int {
		for i := range s.Spaces {
			if s.Spaces[i].ID == id {
				return i
			}
		}
		return -1
	}
	agents := make([]*core.Agent, 0, len(order))
	where := make([]int32, 0, len(order))
	for _, id := range order {
		ag := s.AgentRef(id)
		if ag == nil {
			continue
		}
		i := spaceIdx(ag.SpaceID)
		if i < 0 {
			continue
		}
		agents = append(agents, ag)
		where = append(where, int32(i))
		at[i+1]++
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if at[i+1] == 0 {
			continue
		}
		rows = append(rows, agentRow{Header: sp.Name, Space: sp})
		for k, ag := range agents {
			if int(where[k]) == i {
				rows = append(rows, row(ag))
			}
		}
	}
	return rows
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

func AgeLabel(d time.Duration) string { return core.AgeLabel(d) }

func showsAge(ag core.Agent) bool { return core.ShowsAge(ag) }

func DialSweep(d time.Duration) float32 {
	const hand = 0.3
	minutes := min(int(d/time.Minute), 60)
	return max(float32(minutes)/60*2*math.Pi, hand)
}

func (u *WindowView) runningDial(gtx layout.Context, d time.Duration, c color.NRGBA) layout.Dimensions {
	px := gtx.Dp(9)
	width := float32(max(gtx.Dp(1), 1))
	r := float32(px)/2 - width/2
	u.Strokes.Arc(gtx, px, r, 0, 2*math.Pi, width, c)
	u.Strokes.Sector(gtx, px, r, -math.Pi/2, DialSweep(d), c)
	return layout.Dimensions{Size: image.Pt(px, px)}
}

func NextAgeChange(agents []core.Agent, now time.Time) (time.Time, bool) {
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

func ClockTime(t, now time.Time) string {
	t = t.In(now.Location())
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("Mon 2 Jan 15:04")
}

func AgeTip(ag core.Agent, now time.Time) string {
	at := ClockTime(ag.LastEventAt, now)
	turn := "working since " + ClockTime(ag.TurnAt, now)
	if ag.TurnPrompted {
		turn = "prompt sent " + ClockTime(ag.TurnAt, now)
	}
	switch {
	case ag.Status == core.Interrupted:
		return "Interrupted" + ag.InterruptedBy() + " " + at + " · " + ag.InterruptedWhy()
	case ag.Status == core.Working && ag.TurnPrompted:
		return "Prompt sent " + ClockTime(ag.TurnAt, now) + " · working"
	case ag.Status == core.Working && !ag.TurnAt.IsZero():
		return "Working since " + ClockTime(ag.TurnAt, now)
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
		return "Finished " + at + " · seen " + ClockTime(ag.DoneAt, now)
	case !ag.DoneAt.Before(ag.LastEventAt):
		return "Finished " + at + " · Done " + ClockTime(ag.DoneAt, now)
	}
	return "Finished " + at
}

func (v *AgentsView) updateOrder(u *WindowView, gtx layout.Context) {
	fresh := u.AgentOrder()
	sortNow := u.State().Sidebar.AgentsSort
	if v.using(u) {
		v.holdUntil = gtx.Now.Add(agentsHoldRelease)
	}
	hidden := u.State().Sidebar.AgentsHideSaid
	if v.order == nil || sortNow != v.orderSort || hidden != v.said.hidden || v.hide.stale(u.State().Sidebar) || !gtx.Now.Before(v.holdUntil) {
		v.order, v.orderSort = fresh, sortNow
		v.said.take(u)
		v.hide.take(u)
		return
	}
	v.order = HeldOrder(v.order, fresh)
	if !slices.Equal(v.order, fresh) || v.said.stale(u) || v.hide.behind(u) {
		u.WakeAt(v.holdUntil)
	}
}

func (v *AgentsView) KeyUsed(now time.Time) {
	v.holdUntil = now.Add(agentsHoldRelease)
	v.keyAt = now
}

func (v *AgentsView) using(u *WindowView) bool {
	if v.hover.Inside || v.sortMenu.Area.Active() || (u.FocusArea() == uiview.AreaAgents && u.AgentsFilter().Open) {
		return true
	}
	for _, ag := range u.State().Agents {
		if u.Renaming(uiview.RenamePane, ag.PaneID) {
			return true
		}
		if st, ok := u.Rows()[ag.ID]; ok && st.Menu.Area.Active() {
			return true
		}
	}
	return false
}
