package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const agentsNamesKey = "agents-names"

func (u *UI) agentsFilter() *treeFilter {
	f := u.treeFilterFor(agentsNamesKey)
	f.hint, f.noun = "Filter agents", "agent"
	return f
}

func (u *UI) agentTitle(ag *core.Agent) string {
	tab, ok := u.tabOf(ag)
	if !ok {
		return ag.Name
	}
	p, hasPane := tab.Pane(ag.PaneID)
	switch {
	case hasPane && p.Renamed && p.Name != "":
		return p.Name
	case tab.Title != "" && !isNumber(tab.Title):
		return tab.Title
	case hasPane && p.Name != "":
		return p.Name
	}
	return ag.Name
}

type agentMarks struct {
	space, branch, title []int
}

type agentMatcher struct {
	text  string
	words []*fuzzy.Filter
}

func (m *agentMatcher) sync(query string) {
	if m.words != nil && query == m.text {
		return
	}
	m.text, m.words = query, nil
	for _, w := range strings.Fields(query) {
		m.words = append(m.words, fuzzy.NewFilter(w))
	}
}

func (m *agentMatcher) match(space, branch, title string) (agentMarks, bool) {
	var out agentMarks
	for _, w := range m.words {
		found := false
		for _, in := range []struct {
			text  string
			marks *[]int
		}{{title, &out.title}, {branch, &out.branch}, {space, &out.space}} {
			if pos := inOneWord(w, in.text); len(pos) > 0 {
				*in.marks = append(*in.marks, pos...)
				found = true
			}
		}
		if !found {
			return agentMarks{}, false
		}
	}
	return out, true
}

func inOneWord(w *fuzzy.Filter, text string) []int {
	var out []int
	for at := 0; at < len(text); {
		n := strings.IndexByte(text[at:], ' ')
		if n < 0 {
			n = len(text) - at
		}
		if pos, ok := w.Match(text[at : at+n]); ok {
			for _, p := range pos {
				out = append(out, at+p)
			}
		}
		at += n + 1
	}
	return out
}

func (u *UI) filterAgentRows(rows []agentRow) []agentRow {
	rows = u.askedAgentRows(rows)
	f := u.agentsFilter()
	if !f.active() {
		return rows
	}
	m := &u.agents.match
	m.sync(f.query())
	out := make([]agentRow, 0, len(rows))
	header := -1
	for i, r := range rows {
		if r.agent == nil {
			header = i
			continue
		}
		marks, ok := m.match(r.space.Name, r.branch, u.agentTitle(r.agent))
		if !ok {
			continue
		}
		r.marks = marks
		if header >= 0 {
			h := rows[header]
			h.marks.space = marks.space
			out = append(out, h)
			header = -1
		}
		out = append(out, r)
	}
	return out
}

func (u *UI) agentsFilterCount(f *treeFilter, rows []agentRow) (text string, none bool) {
	if !f.active() {
		return "", false
	}
	shown := 0
	for _, r := range rows {
		if r.agent != nil {
			shown++
		}
	}
	return filterCount(shown, len(u.state.Agents), "agents"), shown == 0
}

func (v *agentsView) filterUpdate(u *UI, gtx layout.Context) {
	if !v.search.Clicked(gtx) {
		return
	}
	if f := u.agentsFilter(); f.open {
		f.close()
	} else {
		f.show()
		u.focusToolWindow(gtx, twAgents)
	}
}

func (v *agentsView) toolbar(u *UI, gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sortButton(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, "agents:filter", "", keymap.FilterAgents, tipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &v.search, "agents:filter", u.icons.search, u.agentsFilter().open, 24)
			})
		}),
	)
}

func (u *UI) agentsFilterInput(gtx layout.Context) {
	f := u.agentsFilter()
	u.treeFilterInput(gtx, f, treeFilterNav{
		step: func(n int) { u.moveAgentsSelection(n) },
		open: func() {
			if len(u.listedAgents()) == 0 {
				return
			}
			u.moveAgentsSelection(0)
			f.close()
			f.blur = false
			u.focusArea = areaPane
			u.refocus = true
		},
	})
}

func (u *UI) askedAgentRows(rows []agentRow) []agentRow {
	ask := u.agents.ask
	if ask == nil {
		return rows
	}
	out := make([]agentRow, 0, len(rows))
	header := -1
	for i, r := range rows {
		if r.agent == nil {
			header = i
			continue
		}
		if !ask.matches(u.state, r.agent, u.now) {
			continue
		}
		if header >= 0 {
			out = append(out, rows[header])
			header = -1
		}
		out = append(out, r)
	}
	return out
}

func (v *agentsView) askLine(u *UI, gtx layout.Context) layout.Dimensions {
	if v.ask == nil {
		return layout.Dimensions{}
	}
	if v.askClear.Clicked(gtx) {
		v.ask = nil
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 8, Right: 4, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.area("agents:ask", u.label(theme.FontUI, theme.TextSizeSmall, theme.Accent, v.ask.label).Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &v.askClear, "agents:ask-clear", u.icons.close, false, 20)
			}),
		)
	})
}
