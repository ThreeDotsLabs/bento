package search

import (
	"cmp"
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
	Starts *localcmd.Result
	Spans  []localcmd.Span
}

type CommandName struct {
	Before      string
	Text        string
	Kind, Typed string
	Fresh       bool
	What        string
	Said        bool
	Gives       bool
}

const (
	ChipPicked = "picked"
	ChipUnread = "unread"
)

type Start struct {
	Why        string
	Cmd        core.Command
	Opens      string
	Open       func()
	Said, Uses []CommandName
}

func (s Start) said() []CommandName {
	var out []CommandName
	for _, n := range s.Uses {
		if n.Kind == localcmd.SpanPick {
			n.Before = ""
			out = append(out, n)
		}
	}
	return append(out, s.Said...)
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
		if u.Command.Starts != nil {
			u.Command.Items = u.CommandItems(q, *u.Command.Starts)
		}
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
	res := u.Reader.Read(world, q)
	u.Command = CommandRead{Query: q, Typing: typing, Items: u.CommandItems(q, res), Spans: res.Spans}
	switch res.Call.Action {
	case localcmd.NewAgent, localcmd.NewWorktree, localcmd.Several, localcmd.Commit,
		localcmd.Find, localcmd.StartWork, localcmd.CreatePR, localcmd.NewIssue,
		localcmd.Mute, localcmd.Unmute, localcmd.SetBudget, localcmd.Rename, localcmd.ForwardPort:
		u.Command.Starts = &res
	}
	if len(u.Command.Items) == 0 {
		u.Command.Spans = nil
		if res.Call.Action != localcmd.Find {
			u.Command.Starts = nil
		}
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
	if wt, ok := u.DockWorktree(); ok {
		if sp, ok := u.State().SpaceOfWorktree(wt.ID); ok {
			w.Commit = localcmd.Place{Space: sp.Name, Worktree: wt.DisplayName()}
		}
	}
	for _, kind := range core.BuiltInAgents {
		p := localcmd.Program{Word: string(kind), Name: kind.Display(), Efforts: kind.EffortLevels()}
		if models, ok := core.ModelsOf(kind); ok {
			for _, m := range models.Models() {
				p.Models = append(p.Models, m.ID)
			}
		}
		w.Programs = append(w.Programs, p)
	}
	for _, h := range u.State().Settings.RemEnvs {
		w.Remotes = append(w.Remotes, h.Name)
	}
	return w
}

func (u *Search) CommandItems(sentence string, r localcmd.Result) []SearchItem {
	items := u.commandItems(sentence, r)
	for i := range items {
		if items[i].Does = r.Call.Action; r.Mixed {
			items[i].Does = localcmd.Several
		}
	}
	return items
}

func (u *Search) commandItems(sentence string, r localcmd.Result) []SearchItem {
	items := u.readItems(sentence, r)
	if r.Whole == nil || len(items) != 1 || items[0].Id == "command:not-run" {
		return items
	}
	whole := u.readItems(sentence, *r.Whole)
	if len(whole) != 1 || !Runs(whole[0]) {
		return items
	}
	whole[0].Id += ":whole"
	return append(items, whole[0])
}

func (u *Search) readItems(sentence string, r localcmd.Result) []SearchItem {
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
		return []SearchItem{u.problemItem(sentence, c, r.Problem)}
	}
	switch c.Action {
	case localcmd.Find:
		return u.findItems(sentence, r)
	case localcmd.StartWork:
		return u.workItems(sentence, r)
	}
	p, ok := u.CommandPart(c)
	if !ok {
		return nil
	}
	noteTyped(sentence, r, p.Names)
	it := u.CommandItem(sentence, c, p)
	if c.Action == localcmd.Show {
		it.Id += ":" + c.Window
	}
	return []SearchItem{it}
}

func noteTyped(sentence string, r localcmd.Result, names []CommandName) {
	for i := range names {
		n := &names[i]
		if typed := TypedAs(sentence, r.Spans, n.Kind); !n.Fresh && !n.Said && typed != "" && !SameName(typed, n.Text) && !SameName(typed, r.Call.Space+" "+n.Text) && !localcmd.PartOf(typed, n.Text) {
			n.Typed = typed
		}
	}
}

func (u *Search) CommandItem(sentence string, c localcmd.Call, p CommandPart) SearchItem {
	if p.Row != nil {
		it := *p.Row
		it.Sentence = sentence
		return it
	}
	if why := cmp.Or(p.Start.Why, p.Why); why != "" {
		it := u.problemItem(sentence, c, why)
		if c.Action == localcmd.CreatePR || c.Action == localcmd.NewIssue {
			it.Title, it.Off = p.Title, true
		}
		if smallActions[c.Action] {
			it.Off = true
		}
		if c.Action == localcmd.Commit {
			it.Off = true
			if !p.WhyNames {
				it.Names = p.Names[:len(p.Names)-1]
			}
		}
		return it
	}
	it := SearchItem{Kind: SearchCommand, Id: "command:" + c.Action, Title: p.Title, Detail: p.Where, Sentence: sentence, Runs: p.Runs, Names: p.Names, Task: c.Prompt}
	it.Uses, it.Said, it.Files, it.Right = p.Start.Uses, p.Start.Said, p.Files, p.Right
	switch {
	case p.Start.Opens != "":
		it.Opens, it.Runs = "opens New Worktree: "+p.Start.Opens, []func(){p.Start.Open}
	case p.Cmd != nil:
		it.Steps = []core.TypedStep{{Label: p.Title, Where: p.Where, Cmd: p.Cmd}}
	}
	return it
}

func (u *Search) problemItem(sentence string, c localcmd.Call, why string) SearchItem {
	it := SearchItem{Kind: SearchCommand, Id: "command:problem", Title: u.CommandTitle(c), Detail: why, Sentence: sentence}
	if c.Action == localcmd.NewAgent || c.Action == localcmd.NewWorktree {
		sp, ok := u.State().SpaceByName(c.Space)
		if !ok {
			sp, _ = u.State().Space(u.State().ActiveSpaceID)
		}
		it.Names = u.TypedStart(sp, core.Worktree{RemEnv: ""}, c).said()
	}
	if c.Action == localcmd.Mute || c.Action == localcmd.Unmute || c.Action == localcmd.SetBudget && c.Percent == 0 {
		it.Off = true
	}
	return it
}

const CandidatesShown = 6

func (u *Search) CandidateItems(sentence string, r localcmd.Result) []SearchItem {
	if len(r.Candidates) > CandidatesShown {
		return []SearchItem{{Kind: SearchCommand, Id: "command:problem", Title: u.CommandTitle(r.Call), Detail: r.Problem + ": type more of the name", Sentence: sentence}}
	}
	var items, blocked []SearchItem
	for _, place := range r.Candidates {
		c := r.Call
		c.Space, c.Worktree = place.Space, place.Worktree
		p, ok := u.CommandPart(c)
		if !ok {
			continue
		}
		it := u.CommandItem(sentence, c, p)
		if !Runs(it) {
			if c.Action == localcmd.Commit {
				blocked = append(blocked, it)
				continue
			}
			return []SearchItem{it}
		}
		it.Id += ":" + place.Space + "/" + place.Worktree
		items = append(items, it)
	}
	if len(items) == 0 && len(blocked) > 0 {
		return []SearchItem{u.problemItem(sentence, r.Call, r.Problem)}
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
	Start        Start
	Why, Files   string
	WhyNames     bool
	Right        string
	Row          *SearchItem
}

type CommitReady struct {
	Why     string
	Nothing bool
	Files   int
	Read    bool
}

func (u *Search) commitPart(c localcmd.Call, sp core.Space) (CommandPart, bool) {
	p := CommandPart{Title: u.CommandTitle(c)}
	dock, docked := u.DockWorktree()
	here, _ := u.State().SpaceOfWorktree(dock.ID)
	wt := dock
	if !docked || here.ID != sp.ID || dock.DisplayName() != c.Worktree {
		var named []core.Worktree
		for i := range sp.Worktrees {
			if w := &sp.Worktrees[i]; w.DisplayName() == c.Worktree {
				named = append(named, *w)
			}
		}
		if len(named) == 0 {
			return p, false
		}
		wt = named[0]
		if len(named) > 1 {
			p.Why = fmt.Sprintf("%q fits %d worktrees", c.Worktree, len(named))
		}
	}
	p.Where = sp.Name + " › " + wt.DisplayName()
	name := CommandName{Before: "in", Text: wt.DisplayName(), Kind: localcmd.SpanWorktree}
	if docked && here.ID != sp.ID {
		p.Names = []CommandName{{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace}}
		name.Before = "›"
	}
	p.Names = append(p.Names, name, CommandName{Before: "message", Text: c.Message, Kind: localcmd.SpanTask, Said: true})
	if p.Why != "" {
		return p, true
	}
	switch ready := u.TypedCommit(wt, c.Message); {
	case ready.Nothing:
		p.Why, p.WhyNames = "nothing to commit in "+wt.DisplayName(), true
	case ready.Why != "":
		p.Why = ready.Why
	case ready.Read:
		p.Files = kit.Plural(ready.Files, "file", "files")
	}
	p.Cmd = core.CommitTyped{WorktreeID: wt.ID, Message: c.Message}
	return p, true
}

func (u *Search) CommandPart(c localcmd.Call) (CommandPart, bool) {
	if smallActions[c.Action] {
		return u.smallPart(c)
	}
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
	if c.Action == localcmd.Commit {
		return u.commitPart(c, sp)
	}
	if c.Action == localcmd.CreatePR || c.Action == localcmd.NewIssue {
		return u.createPart(c, sp)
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
		p.Start = u.TypedStart(sp, core.Worktree{}, c)
		p.Cmd = p.Start.Cmd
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
		p.Start = u.TypedStart(sp, wt, c)
		p.Cmd = p.Start.Cmd
	case localcmd.NewShell:
		p.Cmd = core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Background: c.Background}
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
	var made localcmd.Call
	for _, part := range parts {
		p, ok := u.CommandPart(part.Call)
		if part.InNew && len(it.Steps) > 0 {
			if nw, isNew := it.Steps[len(it.Steps)-1].Cmd.(core.NewWorktree); isNew {
				shell := part.Call.Action == localcmd.NewShell
				line := CommandLine{Text: u.CommandTitle(part.Call)}
				sp, _ := u.State().Space(nw.SpaceID)
				var start Start
				both, two := made.With(u.CommandWorld(), part.Call)
				if nw.Prompt != "" && (shell || part.Call.Prompt != "") || shell && made.Picks() {
					switch {
					case shell && nw.Prompt != "":
						line.Why = "not done from here: the shell would take the place of " + nw.Branch + "'s task"
					case shell:
						line.Why = "not done from here: the shell would take the place of " + nw.Branch + "'s agent"
					default:
						line.Why = "not done from here: " + nw.Branch + " has a task already"
					}
				} else if two != "" {
					line.Why = two
				} else if !shell {
					start = u.TypedStart(sp, core.Worktree{}, both)
					if next, starts := start.Cmd.(core.NewWorktree); starts {
						nw, made = next, both
					} else {
						line.Why = cmp.Or(start.Why, start.Opens)
					}
				}
				if line.Why != "" {
					bad = true
					it.Lines = append(it.Lines, line)
					continue
				}
				if shell {
					nw.Tab = core.PaneShell
				}
				it.Steps[len(it.Steps)-1].Cmd = nw
				line.Task = part.Call.Prompt
				line.Names = []CommandName{{Before: "in", Text: nw.Branch, Kind: localcmd.SpanWorktree, Fresh: true}}
				if !shell {
					line.Names = append(line.Names, u.TypedStart(sp, core.Worktree{}, part.Call).said()...)
				}
				it.Lines = append(it.Lines, line)
				continue
			}
		}
		switch a := part.Call.Action; {
		case a == localcmd.None || a == localcmd.ListAgents || a == localcmd.Several ||
			smallActions[a] || a == localcmd.Find || a == localcmd.StartWork || a == localcmd.CreatePR || a == localcmd.NewIssue:
			bad = true
			it.Lines = append(it.Lines, CommandLine{Text: "“" + part.Q + "”", Why: "not done from here"})
		case part.Problem != "" || !ok:
			bad = true
			why := part.Problem
			if why == "" {
				why = "nothing by that name"
			}
			it.Lines = append(it.Lines, CommandLine{Text: u.CommandTitle(part.Call), Why: why})
		case p.Cmd == nil && len(p.Runs) == 0:
			bad = true
			it.Lines = append(it.Lines, CommandLine{Text: p.Title, Names: p.Names, Why: cmp.Or(p.Start.Why, p.Start.Opens)})
		default:
			if a == localcmd.NewWorktree {
				made = part.Call
			}
			it.Lines = append(it.Lines, CommandLine{Text: p.Title, Names: append(p.Names, p.Start.said()...), Task: part.Call.Prompt})
			it.Runs = append(it.Runs, p.Runs...)
			if p.Cmd != nil {
				it.Steps = append(it.Steps, core.TypedStep{Label: p.Title, Where: p.Where, Cmd: p.Cmd})
			}
		}
	}
	it.Title, it.Detail = fmt.Sprintf("Run %d commands", len(parts)), AllOf(len(parts))
	if bad {
		it.Detail = ""
		it.Id, it.Title = "command:not-run", "Not run: one of these isn't supported here"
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
	if smallActions[c.Action] {
		return smallTitle(c)
	}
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
	case localcmd.Commit:
		return "Commit"
	case localcmd.StartWork:
		return "New Worktree"
	case localcmd.CreatePR:
		return "Create Pull Request…"
	case localcmd.NewIssue:
		return "New Issue…"
	case localcmd.Find:
		if c.Number > 0 {
			return fmt.Sprintf("#%d", c.Number)
		}
		return "Find"
	}
	return c.Action
}
