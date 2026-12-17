package windowview

import (
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const agentsNamesKey = "agents-names"

func (u *WindowView) AgentsFilter() *uiview.TreeFilter {
	f := u.TreeFilterFor(agentsNamesKey)
	f.Hint, f.Noun = "Filter agents", "agent"
	return f
}

func (u *WindowView) AgentTitle(ag *core.Agent) string { return u.State().RowTitle(ag) }

type agentMarks struct {
	space, branch, title []int
}

func (m *agentMarks) Space() []int {
	if m == nil {
		return nil
	}
	return m.space
}

func (m *agentMarks) Branch() []int {
	if m == nil {
		return nil
	}
	return m.branch
}

func (m *agentMarks) Title() []int {
	if m == nil {
		return nil
	}
	return m.title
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
			if pos := InOneWord(w, in.text); len(pos) > 0 {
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

func InOneWord(w *fuzzy.Filter, text string) []int {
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

func (u *WindowView) filterAgentRows(rows []agentRow) []agentRow {
	rows = u.askedAgentRows(rows)
	f := u.AgentsFilter()
	if !f.Active() {
		return rows
	}
	m := &u.Agents.match
	m.sync(f.Query())
	out := make([]agentRow, 0, len(rows))
	header := -1
	for i, r := range rows {
		if r.Agent == nil {
			header = i
			continue
		}
		marks, ok := m.match(r.Space.Name, r.branch, u.AgentTitle(r.Agent))
		if !ok {
			continue
		}
		r.marks = &marks
		if header >= 0 {
			h := rows[header]
			h.marks = &agentMarks{space: marks.space}
			out = append(out, h)
			header = -1
		}
		out = append(out, r)
	}
	return out
}

func (u *WindowView) agentsFilterCount(f *uiview.TreeFilter, rows []agentRow) (text string, none bool) {
	if !f.Active() {
		return "", false
	}
	shown := 0
	for _, r := range rows {
		if r.Agent != nil {
			shown++
		}
	}
	return uiview.FilterCount(shown, len(u.State().Agents), "agents"), shown == 0
}

func (v *AgentsView) filterUpdate(u *WindowView, gtx layout.Context) {
	if !v.search.Clicked(gtx) {
		return
	}
	u.ShareClick(keymap.FilterAgents)
	if f := u.AgentsFilter(); f.Open {
		f.Close()
	} else {
		f.Show()
		u.FocusToolWindow(gtx, uiview.TwAgents)
	}
}

func (v *AgentsView) toolbar(u *WindowView, gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.foldAllButtons(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sortButton(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.locateButton(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ButtonTip(gtx, "agents:filter", "", &v.search, keymap.FilterAgents, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &v.search.Clickable, "agents:filter", u.Icons().Search, u.AgentsFilter().Open, 24)
			})
		}),
	)
}

func (u *WindowView) agentsFilterInput(gtx layout.Context) {
	f := u.AgentsFilter()
	u.TreeFilterInput(gtx, f, uiview.TreeFilterNav{
		Step: func(n int) { u.MoveAgentsSelection(n) },
		Open: func() {
			if len(u.listedAgents()) == 0 {
				return
			}
			u.MoveAgentsSelection(0)
			f.Close()
			f.Blur = false
			u.SetFocusArea(uiview.AreaPane)
			u.SetRefocus()
		},
	})
}

func (u *WindowView) askedAgentRows(rows []agentRow) []agentRow {
	ask := u.Agents.Ask
	if ask == nil {
		return rows
	}
	out := make([]agentRow, 0, len(rows))
	header := -1
	for i, r := range rows {
		if r.Agent == nil {
			header = i
			continue
		}
		if !ask.Matches(u.State(), r.Agent, u.Now()) {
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

func (v *AgentsView) askLine(u *WindowView, gtx layout.Context) layout.Dimensions {
	if v.Ask == nil {
		return layout.Dimensions{}
	}
	if v.askClear.Clicked(gtx) {
		v.Ask = nil
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 8, Right: 4, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.Area("agents:ask", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Accent, v.Ask.Label).Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &v.askClear, "agents:ask-clear", u.Icons().Close, false, 20)
			}),
		)
	})
}
