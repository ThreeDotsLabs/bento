package search

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

const AsksFirst = "asks first"

const setNamesShown = 3

var setWords = map[string]struct{ before, after, none, cant string }{
	localcmd.SetRestart: {"Restart ", "", "Restart Agents", "restart"},
	localcmd.SetSleep:   {"Put ", " to Sleep", "Put Agents to Sleep", "sleep"},
	localcmd.SetWake:    {"Wake Up ", "", "Wake Up Agents", "wake"},
}

type setAgent struct {
	ag              *core.Agent
	space, worktree string
}

func setCant(sentence, title, why string) SearchItem {
	return SearchItem{Kind: SearchCommand, Id: "command:problem", Title: title, Detail: why, Sentence: sentence, Off: true}
}

func (u *Search) agentSetItems(sentence string, s localcmd.Set) []SearchItem {
	if u.State().Settings.NoLocalCommands {
		return nil
	}
	u.Command = CommandRead{Query: strings.TrimSpace(sentence), Spans: localcmd.SetSpans(strings.TrimSpace(sentence))}
	off := func(title, why string) []SearchItem {
		return []SearchItem{setCant(sentence, title, why)}
	}
	if s.Verb == localcmd.SetInterrupt {
		return off("Interrupt", "not done from here: press Esc in the agent's tab")
	}
	words := setWords[s.Verb]
	spaces, where := u.State().Spaces, "every space"
	if !s.Everywhere {
		sp, ok := u.State().Space(u.State().ActiveSpaceID)
		spaces = []core.Space{sp}
		if s.Space != "" {
			spaces, ok = u.SetSpaces(s.Space)
		}
		if !ok {
			it := off(words.none, "no space matching “"+s.Space+"”")
			it[0].Off = false
			return it
		}
		where = spaces[0].Name
	}
	can, all := u.agentSet(s, spaces)
	state := agentSetState(s.State)
	if len(all) == 0 {
		return off(words.none, "no "+state+"agents in "+where+" now")
	}
	cant := fmt.Sprintf("%d of %d can't %s now", len(all)-len(can), len(all), words.cant)
	if len(can) == 0 {
		return off(words.none, cant)
	}

	head := u.agentSetRow(sentence, s.Verb, can)
	head.Kind, head.Id, head.Title = SearchCommand, "command:set", words.before+kit.Plural(len(can), "Agent", "Agents")+words.after
	head.Names = u.agentSetNames(can)
	if n := len(can) - setNamesShown; n > 0 {
		head.Files = fmt.Sprintf("and %d more, ", n)
	}
	if state != "" {
		head.Files += state[:len(state)-1] + ", "
	}
	head.Files += "in " + where
	if len(can) < len(all) {
		head.Uses = []CommandName{{Text: cant, Kind: ChipUnread}}
	}
	items := []SearchItem{head}
	if len(can) == 1 {
		return items
	}
	for _, one := range can {
		row := u.agentSetRow(sentence, s.Verb, []setAgent{one})
		row.Kind, row.Id, row.Title = SearchAgent, "set:agent:"+string(one.ag.ID), u.AgentTitle(one.ag)
		row.Detail = one.space + " › " + one.worktree + " · " + u.agentSetNow(one.ag)
		items = append(items, row)
	}
	return items
}

func (u *Search) agentSetRow(sentence, verb string, agents []setAgent) SearchItem {
	it := SearchItem{Sentence: sentence, Does: Set(verb)}
	panes := make([]core.ID, len(agents))
	where, busy := agents[0].space, false
	for i, a := range agents {
		panes[i] = a.ag.PaneID
		busy = busy || a.ag.InTurn()
		if a.space != where {
			where = ""
		}
	}
	words := setWords[verb]
	step := core.TypedStep{Label: words.before + kit.Plural(len(agents), "Agent", "Agents") + words.after, Where: where}
	switch verb {
	case localcmd.SetSleep:
		step.Cmd = core.SleepAgents{PaneIDs: panes}
	case localcmd.SetWake:
		step.Cmd = core.WakeAgents{PaneIDs: panes}
	default:
		if busy {
			it.Right = AsksFirst
			it.Runs = []func(){func() { u.Restart(panes, core.PendingRestart{}) }}
			return it
		}
		step.Cmd = core.RestartAgents{PaneIDs: panes, From: core.RestartFromAgentMenu}
	}
	it.Steps = []core.TypedStep{step}
	return it
}

func (u *Search) agentSet(s localcmd.Set, spaces []core.Space) (can, all []setAgent) {
	for _, sp := range spaces {
		for i := range u.State().Agents {
			ag := &u.State().Agents[i]
			if ag.SpaceID != sp.ID || !u.inAgentSet(ag, s) {
				continue
			}
			one := setAgent{ag: ag, space: sp.Name}
			_, wt, pane, ok := u.State().Pane(ag.PaneID)
			if ok {
				one.worktree = wt.DisplayName()
			}
			all = append(all, one)
			switch {
			case !ok:
			case s.Verb == localcmd.SetSleep:
				if u.State().SleepBlocker(ag.PaneID) == "" {
					can = append(can, one)
				}
			case pane.Kind == core.PaneAgent && !pane.StartUnderway() && u.State().MoveRefusesRestart(ag.PaneID, u.Now()) == "":
				can = append(can, one)
			}
		}
	}
	return can, all
}

func (u *Search) inAgentSet(ag *core.Agent, s localcmd.Set) bool {
	switch {
	case s.State == localcmd.StateAsleep:
		return ag.Asleep
	case s.Verb == localcmd.SetWake:
		return ag.Asleep && u.AgentIs(ag, s.State)
	case s.State == "" && s.Verb == localcmd.SetRestart:
		return true
	}
	return !ag.Asleep && u.AgentIs(ag, s.State)
}

func (u *Search) agentSetNames(agents []setAgent) []CommandName {
	var out []CommandName
	for _, a := range agents[:min(len(agents), setNamesShown)] {
		name := a.worktree
		if name == "" || slices.ContainsFunc(agents, func(o setAgent) bool { return o.ag != a.ag && o.worktree == a.worktree && o.space == a.space }) {
			name = u.AgentTitle(a.ag)
		}
		out = append(out, CommandName{Text: name, Kind: localcmd.SpanWorktree, Said: true, Gives: true})
	}
	return out
}

func agentSetState(state string) string {
	switch state {
	case "":
		return ""
	case localcmd.StateDone:
		return "finished "
	}
	return state + " "
}

func (u *Search) agentSetNow(ag *core.Agent) string {
	if ag.Asleep {
		return localcmd.StateAsleep
	}
	return u.State().AgentStatus(ag).String()
}
