package search

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CommandRead struct {
	Query  string
	Typing bool
	Items  []SearchItem
	Spans  []localcmd.Span
	Took   time.Duration
}

type CommandName struct {
	Before      string
	Text        string
	Kind, Typed string
	Fresh       bool
}

type CommandLine struct {
	Text  string
	Names []CommandName
	Task  string
	Why   string
}

type AskedAgent struct {
	Status     core.Status
	Where, Age string
}

type StatusCount struct {
	Status core.Status
	N      int
}

type AgentAsk struct {
	Label    string
	Status   string
	Space    core.ID
	OlderMin int
}

func (a *AgentAsk) Matches(s *core.State, ag *core.Agent, now time.Time) bool {
	if a.Space != "" && ag.SpaceID != a.Space {
		return false
	}
	want := map[string]core.Status{"blocked": core.Blocked, "working": core.Working, "done": core.Done, "idle": core.Idle}
	if st, ok := want[a.Status]; ok && s.AgentStatus(ag) != st {
		return false
	}
	return a.OlderMin == 0 || now.Sub(ag.OrderAt()) >= time.Duration(a.OlderMin)*time.Minute
}

func (u *Search) SearchCommand(query string) []SearchItem {
	q := strings.TrimSpace(query)
	if q == "" || u.State().Settings.NoLocalCommands {
		u.Command = CommandRead{}
		return nil
	}
	typing := !strings.HasSuffix(query, " ")
	if u.Command.Query == q && u.Command.Typing == typing {
		return u.Command.Items
	}
	if u.Reader == nil {
		r, err := localcmd.New()
		if err != nil {
			panic(err)
		}
		u.Reader = r
	}
	world := u.CommandWorld()
	world.Typing = typing
	start := time.Now()
	res := u.Reader.Read(world, q)
	u.Command = CommandRead{Query: q, Typing: typing, Items: u.CommandItems(q, res), Spans: res.Spans, Took: time.Since(start)}
	if len(u.Command.Items) == 0 {
		u.Command.Spans = nil
	}
	return u.Command.Items
}

func (u *Search) CommandWorld() localcmd.World {
	var w localcmd.World
	for _, sp := range u.State().Spaces {
		s := localcmd.Space{Name: sp.Name}
		for _, wt := range sp.Worktrees {
			s.Worktrees = append(s.Worktrees, wt.DisplayName())
		}
		w.Spaces = append(w.Spaces, s)
	}
	if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
		w.Current.Space = sp.Name
	}
	if wt, ok := u.State().ActiveWorktree(); ok {
		w.Current.Worktree = wt.DisplayName()
	}
	return w
}

func (u *Search) CommandItems(sentence string, r localcmd.Result) []SearchItem {
	c := r.Call
	switch {
	case r.Mixed:
		return u.SeveralItems(sentence, r.Parts)
	case c.Action == localcmd.None:
		return nil
	case c.Action == localcmd.ListAgents:
		return u.AgentAskItems(sentence, c)
	case c.Action == localcmd.Several:
		return u.SeveralItems(sentence, r.Parts)
	}
	if len(r.Candidates) > 0 {
		return u.CandidateItems(sentence, r)
	}
	if r.Problem != "" {
		return []SearchItem{{Kind: SearchCommand, Id: "command:problem", Title: u.CommandTitle(c), Detail: r.Problem, Sentence: sentence}}
	}
	p, ok := u.CommandPart(c)
	if !ok {
		return nil
	}
	for i := range p.Names {
		n := &p.Names[i]
		if typed := TypedAs(sentence, r.Spans, n.Kind); !n.Fresh && typed != "" && !SameName(typed, n.Text) && !localcmd.PartOf(typed, n.Text) {
			n.Typed = typed
		}
	}
	it := u.CommandItem(sentence, c, p)
	if c.Action == localcmd.Show {
		it.Id += ":" + c.Window
	}
	return []SearchItem{it}
}

func (u *Search) CommandItem(sentence string, c localcmd.Call, p CommandPart) SearchItem {
	it := SearchItem{Kind: SearchCommand, Id: "command:" + c.Action, Title: p.Title, Detail: p.Where, Sentence: sentence, Runs: p.Runs, Names: p.Names, Task: c.Prompt}
	if p.Cmd != nil {
		it.Steps = []core.TypedStep{{Label: p.Title, Where: p.Where, Cmd: p.Cmd}}
	}
	return it
}

const CandidatesShown = 6

func (u *Search) CandidateItems(sentence string, r localcmd.Result) []SearchItem {
	if len(r.Candidates) > CandidatesShown {
		return []SearchItem{{Kind: SearchCommand, Id: "command:problem", Title: u.CommandTitle(r.Call), Detail: r.Problem + ": type more of the name", Sentence: sentence}}
	}
	var items []SearchItem
	for _, place := range r.Candidates {
		c := r.Call
		c.Space, c.Worktree = place.Space, place.Worktree
		p, ok := u.CommandPart(c)
		if !ok {
			continue
		}
		it := u.CommandItem(sentence, c, p)
		it.Id += ":" + place.Space + "/" + place.Worktree
		items = append(items, it)
	}
	return items
}

func TypedAs(sentence string, spans []localcmd.Span, kind string) string {
	for _, sp := range spans {
		if sp.Kind == kind && sp.Start >= 0 && sp.End <= len(sentence) {
			return sentence[sp.Start:sp.End]
		}
	}
	return ""
}

func SameName(typed, name string) bool {
	plain := func(s string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(s))
	}
	return plain(typed) == plain(name)
}

type CommandPart struct {
	Title, Where string
	Names        []CommandName
	Cmd          core.Command
	Runs         []func()
}

func (u *Search) CommandPart(c localcmd.Call) (CommandPart, bool) {
	p := CommandPart{Title: u.CommandTitle(c)}
	if c.Action == localcmd.Show {
		switch c.Window {
		case "settings":
			p.Title, p.Runs = "Show Settings", []func(){u.OpenSettings}
		case "pull_requests":
			p.Title, p.Runs = "Show Pull Requests", []func(){func() { u.ShowToolWindow(uiview.TwPulls) }}
		case "commit":
			p.Title, p.Runs = "Show Commit", []func(){func() { u.ShowToolWindow(uiview.TwCommit) }}
		default:
			return p, false
		}
		return p, true
	}
	sp, ok := u.State().SpaceByName(c.Space)
	if !ok {
		return p, false
	}
	if c.Action == localcmd.NewWorktree {
		p.Where = sp.Name + " › " + c.Branch
		p.Names = []CommandName{
			{Text: c.Branch, Kind: localcmd.SpanWorktree, Fresh: true},
			{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace},
		}
		if c.Base != "" {
			p.Where += " from " + c.Base
			p.Names = append(p.Names, CommandName{Before: "from", Text: c.Base, Kind: localcmd.SpanBase})
		}
		p.Cmd = core.NewWorktree{SpaceID: sp.ID, Branch: c.Branch, Base: c.Base}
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
	p.Where = sp.Name + " › " + wt.DisplayName()
	p.Names = []CommandName{
		{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace},
		{Before: "›", Text: wt.DisplayName(), Kind: localcmd.SpanWorktree},
	}
	switch c.Action {
	case localcmd.NewAgent:
		p.Cmd = core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Prompt: c.Prompt}
	case localcmd.NewShell:
		p.Cmd = core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell}
	case localcmd.OpenWorktree:
		p.Cmd = core.OpenWorktree{ID: wt.ID}
	default:
		return p, false
	}
	return p, true
}

func (u *Search) SeveralItems(sentence string, parts []localcmd.Part) []SearchItem {
	if len(parts) < 2 {
		return nil
	}
	it := SearchItem{Kind: SearchCommand, Id: "command:several", Sentence: sentence}
	bad := false
	for _, part := range parts {
		p, ok := u.CommandPart(part.Call)
		if part.InNew && len(it.Steps) > 0 {
			if nw, isNew := it.Steps[len(it.Steps)-1].Cmd.(core.NewWorktree); isNew {
				if part.Call.Action == localcmd.NewShell {
					nw.Tab = core.PaneShell
				} else {
					nw.Prompt = part.Call.Prompt
				}
				it.Steps[len(it.Steps)-1].Cmd = nw
				it.Lines = append(it.Lines, CommandLine{Text: u.CommandTitle(part.Call), Task: part.Call.Prompt,
					Names: []CommandName{{Before: "in", Text: nw.Branch, Kind: localcmd.SpanWorktree, Fresh: true}}})
				continue
			}
		}
		switch a := part.Call.Action; {
		case a == localcmd.None || a == localcmd.ListAgents || a == localcmd.Several:
			bad = true
			it.Lines = append(it.Lines, CommandLine{Text: "“" + part.Q + "”", Why: "not done from here"})
		case part.Problem != "" || !ok:
			bad = true
			why := part.Problem
			if why == "" {
				why = "nothing by that name"
			}
			it.Lines = append(it.Lines, CommandLine{Text: u.CommandTitle(part.Call), Why: why})
		default:
			it.Lines = append(it.Lines, CommandLine{Text: p.Title, Names: p.Names, Task: part.Call.Prompt})
			it.Runs = append(it.Runs, p.Runs...)
			if p.Cmd != nil {
				it.Steps = append(it.Steps, core.TypedStep{Label: p.Title, Where: p.Where, Cmd: p.Cmd})
			}
		}
	}
	it.Title, it.Detail = fmt.Sprintf("Run %d commands", len(parts)), AllOf(len(parts))
	if bad {
		it.Detail = ""
		it.Id, it.Title = "command:not-run", "Not run: one of these is not something the box does"
		it.Steps, it.Runs = nil, nil
	}
	return []SearchItem{it}
}

func AllOf(n int) string {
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

func (u *Search) AgentAskItems(sentence string, c localcmd.Call) []SearchItem {
	ask := &AgentAsk{Status: c.Status, OlderMin: c.OlderMin}
	words := []string{"Agents"}
	if w := StatusWords(c.Status); w != "" {
		words = append(words, w)
	}
	if sp, ok := u.State().SpaceByName(c.Space); ok && c.Space != "" {
		ask.Space = sp.ID
		words = append(words, "in "+sp.Name)
	}
	if c.OlderMin > 0 {
		words = append(words, fmt.Sprintf("over %d min", c.OlderMin))
	}
	ask.Label = strings.Join(words, " · ")
	if c.Count && u.SearchRef().Counted != sentence {
		return []SearchItem{u.CountItem(sentence, *ask)}
	}
	var rows []SearchItem
	for i := range u.State().Agents {
		ag := &u.State().Agents[i]
		if !ask.Matches(u.State(), ag, u.Now()) {
			continue
		}
		shown := u.State().AgentStatus(ag)
		row := &AskedAgent{Status: shown, Age: uiview.AgentState(shown)}
		if sp, wt, _, ok := u.State().Pane(ag.PaneID); ok {
			row.Where = sp.Name + " › " + wt.DisplayName()
		}
		if age := u.Now().Sub(ag.OrderAt()); age >= time.Minute {
			row.Age += fmt.Sprintf(" %d min", int(age/time.Minute))
		}
		rows = append(rows, SearchItem{Kind: SearchCommand, Id: "command:agent:" + string(ag.ID), Title: u.AgentTitle(ag), Detail: row.Where + " · " + row.Age, Cmd: core.FocusAgent{ID: ag.ID}, Agent: row})
	}
	head := SearchItem{Kind: SearchCommand, Id: "command:agents", Title: ask.Label, Detail: kit.Plural(len(rows), "agent", "agents"), Ask: ask}
	return append([]SearchItem{head}, rows...)
}

func (u *Search) CountItem(sentence string, ask AgentAsk) SearchItem {
	ask.Status = ""
	n := map[core.Status]int{}
	for i := range u.State().Agents {
		if ag := &u.State().Agents[i]; ask.Matches(u.State(), ag, u.Now()) {
			n[u.State().AgentStatus(ag)]++
		}
	}
	it := SearchItem{Kind: SearchCommand, Id: "command:count", Sentence: sentence}
	var words []string
	for _, st := range []core.Status{core.Working, core.Blocked, core.Done, core.Idle} {
		if n[st] == 0 {
			continue
		}
		it.Counts = append(it.Counts, StatusCount{Status: st, N: n[st]})
		words = append(words, fmt.Sprintf("%d %s", n[st], AgentCountWord(st, n[st])))
	}
	it.Title = strings.Join(words, " · ")
	if len(it.Counts) == 0 {
		it.Title = "No agents"
	}
	return it
}

func AgentCountWord(st core.Status, n int) string {
	if st == core.Blocked && n != 1 {
		return "need you"
	}
	return uiview.AgentState(st)
}

func StatusWords(status string) string {
	switch status {
	case "blocked":
		return "needs you"
	case "working", "done", "idle":
		return status
	}
	return ""
}

func CommandTitle(c localcmd.Call) string {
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
