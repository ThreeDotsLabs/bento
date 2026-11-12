package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
)

type commandRead struct {
	query  string
	typing bool
	items  []searchItem
	spans  []localcmd.Span
	took   time.Duration
}

type commandName struct {
	before      string
	text        string
	kind, typed string
	fresh       bool
}

type commandLine struct {
	text  string
	names []commandName
	task  string
	why   string
}

type askedAgent struct {
	status     core.Status
	where, age string
}

type statusCount struct {
	status core.Status
	n      int
}

type agentAsk struct {
	label    string
	status   string
	space    core.ID
	olderMin int
}

func (a *agentAsk) matches(s *core.State, ag *core.Agent, now time.Time) bool {
	if a.space != "" && ag.SpaceID != a.space {
		return false
	}
	want := map[string]core.Status{"blocked": core.Blocked, "working": core.Working, "done": core.Done, "idle": core.Idle}
	if st, ok := want[a.status]; ok && s.AgentStatus(ag) != st {
		return false
	}
	return a.olderMin == 0 || now.Sub(ag.OrderAt()) >= time.Duration(a.olderMin)*time.Minute
}

func (u *UI) searchCommand(query string) []searchItem {
	q := strings.TrimSpace(query)
	if q == "" || u.state.Settings.NoLocalCommands {
		u.command = commandRead{}
		return nil
	}
	typing := !strings.HasSuffix(query, " ")
	if u.command.query == q && u.command.typing == typing {
		return u.command.items
	}
	if u.reader == nil {
		r, err := localcmd.New()
		if err != nil {
			panic(err)
		}
		u.reader = r
	}
	world := u.commandWorld()
	world.Typing = typing
	start := time.Now()
	res := u.reader.Read(world, q)
	u.command = commandRead{query: q, typing: typing, items: u.commandItems(q, res), spans: res.Spans, took: time.Since(start)}
	if len(u.command.items) == 0 {
		u.command.spans = nil
	}
	return u.command.items
}

func (u *UI) commandWorld() localcmd.World {
	var w localcmd.World
	for _, sp := range u.state.Spaces {
		s := localcmd.Space{Name: sp.Name}
		for _, wt := range sp.Worktrees {
			s.Worktrees = append(s.Worktrees, wt.DisplayName())
		}
		w.Spaces = append(w.Spaces, s)
	}
	if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
		w.Current.Space = sp.Name
	}
	if wt, ok := u.state.ActiveWorktree(); ok {
		w.Current.Worktree = wt.DisplayName()
	}
	return w
}

func (u *UI) commandItems(sentence string, r localcmd.Result) []searchItem {
	c := r.Call
	switch {
	case r.Mixed:
		return u.severalItems(sentence, r.Parts)
	case c.Action == localcmd.None:
		return nil
	case c.Action == localcmd.ListAgents:
		return u.agentAskItems(sentence, c)
	case c.Action == localcmd.Several:
		return u.severalItems(sentence, r.Parts)
	}
	if len(r.Candidates) > 0 {
		return u.candidateItems(sentence, r)
	}
	if r.Problem != "" {
		return []searchItem{{kind: searchCommand, id: "command:problem", title: u.commandTitle(c), detail: r.Problem, sentence: sentence}}
	}
	p, ok := u.commandPart(c)
	if !ok {
		return nil
	}
	for i := range p.names {
		n := &p.names[i]
		if typed := typedAs(sentence, r.Spans, n.kind); !n.fresh && typed != "" && !sameName(typed, n.text) && !localcmd.PartOf(typed, n.text) {
			n.typed = typed
		}
	}
	it := u.commandItem(sentence, c, p)
	if c.Action == localcmd.Show {
		it.id += ":" + c.Window
	}
	return []searchItem{it}
}

func (u *UI) commandItem(sentence string, c localcmd.Call, p commandPart) searchItem {
	it := searchItem{kind: searchCommand, id: "command:" + c.Action, title: p.title, detail: p.where, sentence: sentence, runs: p.runs, names: p.names, task: c.Prompt}
	if p.cmd != nil {
		it.steps = []core.TypedStep{{Label: p.title, Where: p.where, Cmd: p.cmd}}
	}
	return it
}

const candidatesShown = 6

func (u *UI) candidateItems(sentence string, r localcmd.Result) []searchItem {
	if len(r.Candidates) > candidatesShown {
		return []searchItem{{kind: searchCommand, id: "command:problem", title: u.commandTitle(r.Call), detail: r.Problem + ": type more of the name", sentence: sentence}}
	}
	var items []searchItem
	for _, place := range r.Candidates {
		c := r.Call
		c.Space, c.Worktree = place.Space, place.Worktree
		p, ok := u.commandPart(c)
		if !ok {
			continue
		}
		it := u.commandItem(sentence, c, p)
		it.id += ":" + place.Space + "/" + place.Worktree
		items = append(items, it)
	}
	return items
}

func typedAs(sentence string, spans []localcmd.Span, kind string) string {
	for _, sp := range spans {
		if sp.Kind == kind && sp.Start >= 0 && sp.End <= len(sentence) {
			return sentence[sp.Start:sp.End]
		}
	}
	return ""
}

func sameName(typed, name string) bool {
	plain := func(s string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(s))
	}
	return plain(typed) == plain(name)
}

type commandPart struct {
	title, where string
	names        []commandName
	cmd          core.Command
	runs         []func()
}

func (u *UI) commandPart(c localcmd.Call) (commandPart, bool) {
	p := commandPart{title: u.commandTitle(c)}
	if c.Action == localcmd.Show {
		switch c.Window {
		case "settings":
			p.title, p.runs = "Show Settings", []func(){u.openSettings}
		case "pull_requests":
			p.title, p.runs = "Show Pull Requests", []func(){func() { u.showToolWindow(twPulls) }}
		case "commit":
			p.title, p.runs = "Show Commit", []func(){func() { u.showToolWindow(twCommit) }}
		default:
			return p, false
		}
		return p, true
	}
	sp, ok := u.state.SpaceByName(c.Space)
	if !ok {
		return p, false
	}
	if c.Action == localcmd.NewWorktree {
		p.where = sp.Name + " › " + c.Branch
		p.names = []commandName{
			{text: c.Branch, kind: localcmd.SpanWorktree, fresh: true},
			{before: "in", text: sp.Name, kind: localcmd.SpanSpace},
		}
		if c.Base != "" {
			p.where += " from " + c.Base
			p.names = append(p.names, commandName{before: "from", text: c.Base, kind: localcmd.SpanBase})
		}
		p.cmd = core.NewWorktree{SpaceID: sp.ID, Branch: c.Branch, Base: c.Base}
		return p, true
	}
	var wt core.Worktree
	found := false
	for _, w := range sp.Worktrees {
		if w.DisplayName() == c.Worktree {
			wt, found = w, true
			break
		}
	}
	if !found {
		return p, false
	}
	p.where = sp.Name + " › " + wt.DisplayName()
	p.names = []commandName{
		{before: "in", text: sp.Name, kind: localcmd.SpanSpace},
		{before: "›", text: wt.DisplayName(), kind: localcmd.SpanWorktree},
	}
	switch c.Action {
	case localcmd.NewAgent:
		p.cmd = core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Prompt: c.Prompt}
	case localcmd.NewShell:
		p.cmd = core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell}
	case localcmd.OpenWorktree:
		p.cmd = core.OpenWorktree{ID: wt.ID}
	default:
		return p, false
	}
	return p, true
}

func (u *UI) severalItems(sentence string, parts []localcmd.Part) []searchItem {
	if len(parts) < 2 {
		return nil
	}
	it := searchItem{kind: searchCommand, id: "command:several", sentence: sentence}
	bad := false
	for _, part := range parts {
		p, ok := u.commandPart(part.Call)
		if part.InNew && len(it.steps) > 0 {
			if nw, isNew := it.steps[len(it.steps)-1].Cmd.(core.NewWorktree); isNew {
				if part.Call.Action == localcmd.NewShell {
					nw.Tab = core.PaneShell
				} else {
					nw.Prompt = part.Call.Prompt
				}
				it.steps[len(it.steps)-1].Cmd = nw
				it.lines = append(it.lines, commandLine{text: u.commandTitle(part.Call), task: part.Call.Prompt,
					names: []commandName{{before: "in", text: nw.Branch, kind: localcmd.SpanWorktree, fresh: true}}})
				continue
			}
		}
		switch a := part.Call.Action; {
		case a == localcmd.None || a == localcmd.ListAgents || a == localcmd.Several:
			bad = true
			it.lines = append(it.lines, commandLine{text: "“" + part.Q + "”", why: "not done from here"})
		case part.Problem != "" || !ok:
			bad = true
			why := part.Problem
			if why == "" {
				why = "nothing by that name"
			}
			it.lines = append(it.lines, commandLine{text: u.commandTitle(part.Call), why: why})
		default:
			it.lines = append(it.lines, commandLine{text: p.title, names: p.names, task: part.Call.Prompt})
			it.runs = append(it.runs, p.runs...)
			if p.cmd != nil {
				it.steps = append(it.steps, core.TypedStep{Label: p.title, Where: p.where, Cmd: p.cmd})
			}
		}
	}
	it.title, it.detail = fmt.Sprintf("Run %d commands", len(parts)), allOf(len(parts))
	if bad {
		it.detail = ""
		it.id, it.title = "command:not-run", "Not run: one of these is not something the box does"
		it.steps, it.runs = nil, nil
	}
	return []searchItem{it}
}

func allOf(n int) string {
	switch n {
	case 2:
		return "both"
	case 3:
		return "all three"
	case 4:
		return "all four"
	}
	return fmt.Sprintf("all %d", n)
}

func (u *UI) agentAskItems(sentence string, c localcmd.Call) []searchItem {
	ask := &agentAsk{status: c.Status, olderMin: c.OlderMin}
	words := []string{"Agents"}
	if w := statusWords(c.Status); w != "" {
		words = append(words, w)
	}
	if sp, ok := u.state.SpaceByName(c.Space); ok && c.Space != "" {
		ask.space = sp.ID
		words = append(words, "in "+sp.Name)
	}
	if c.OlderMin > 0 {
		words = append(words, fmt.Sprintf("over %d min", c.OlderMin))
	}
	ask.label = strings.Join(words, " · ")
	if c.Count && u.popup.counted != sentence {
		return []searchItem{u.countItem(sentence, *ask)}
	}
	var rows []searchItem
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		if !ask.matches(u.state, ag, u.now) {
			continue
		}
		shown := u.state.AgentStatus(ag)
		row := &askedAgent{status: shown, age: agentState(shown)}
		if sp, wt, _, ok := u.state.Pane(ag.PaneID); ok {
			row.where = sp.Name + " › " + wt.DisplayName()
		}
		if age := u.now.Sub(ag.OrderAt()); age >= time.Minute {
			row.age += fmt.Sprintf(" %d min", int(age/time.Minute))
		}
		rows = append(rows, searchItem{kind: searchCommand, id: "command:agent:" + string(ag.ID), title: u.agentTitle(ag), detail: row.where + " · " + row.age, cmd: core.FocusAgent{ID: ag.ID}, agent: row})
	}
	head := searchItem{kind: searchCommand, id: "command:agents", title: ask.label, detail: plural(len(rows), "agent", "agents"), ask: ask}
	return append([]searchItem{head}, rows...)
}

func (u *UI) countItem(sentence string, ask agentAsk) searchItem {
	ask.status = ""
	n := map[core.Status]int{}
	for i := range u.state.Agents {
		if ag := &u.state.Agents[i]; ask.matches(u.state, ag, u.now) {
			n[u.state.AgentStatus(ag)]++
		}
	}
	it := searchItem{kind: searchCommand, id: "command:count", sentence: sentence}
	var words []string
	for _, st := range []core.Status{core.Working, core.Blocked, core.Done, core.Idle} {
		if n[st] == 0 {
			continue
		}
		it.counts = append(it.counts, statusCount{status: st, n: n[st]})
		words = append(words, fmt.Sprintf("%d %s", n[st], agentCountWord(st, n[st])))
	}
	it.title = strings.Join(words, " · ")
	if len(it.counts) == 0 {
		it.title = "No agents"
	}
	return it
}

func agentCountWord(st core.Status, n int) string {
	if st == core.Blocked && n != 1 {
		return "need you"
	}
	return agentState(st)
}

func statusWords(status string) string {
	switch status {
	case "blocked":
		return "needs you"
	case "working", "done", "idle":
		return status
	}
	return ""
}

func commandTitle(c localcmd.Call) string {
	switch c.Action {
	case localcmd.NewAgent:
		return "New Agent Tab"
	case localcmd.NewShell:
		return "New Shell Tab"
	case localcmd.OpenWorktree:
		return "Open Worktree"
	case localcmd.NewWorktree:
		return "New Worktree"
	case localcmd.Show:
		return "Show"
	}
	return c.Action
}
