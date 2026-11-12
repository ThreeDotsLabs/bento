package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
)

func (u *UI) setItems(sentence string) []searchItem {
	s, ok := localcmd.ReadSet(sentence)
	if !ok || (s.Thing == localcmd.SetAgents && s.Verb == localcmd.SetShow) {
		return nil
	}
	spaces, ok := u.setSpaces(s.Space)
	if !ok {
		return []searchItem{{kind: searchCommand, id: "command:problem", title: setTitle(s, 0), detail: "no space like “" + s.Space + "”", sentence: sentence}}
	}
	var rows []searchItem
	var all []func()
	switch s.Thing {
	case localcmd.SetWorktrees:
		var sel []selected
		for _, sp := range spaces {
			for i, wt := range sp.Worktrees {
				if (s.Verb == localcmd.SetRemove && (i == 0 || wt.Removing)) || !u.worktreeIs(wt, s.State) {
					continue
				}
				sel = append(sel, selected{sp: sp, wt: wt})
				row := searchItem{kind: searchWorktree, id: "set:worktree:" + string(wt.ID), title: wt.DisplayName(), detail: sp.Name + u.worktreeNote(wt, s.State)}
				switch s.Verb {
				case localcmd.SetRemove:
					row.runs = []func(){func() { u.removeWorktree(sp, wt) }}
				default:
					row.cmd = core.OpenWorktree{ID: wt.ID}
				}
				rows = append(rows, row)
			}
		}
		if s.Verb == localcmd.SetRemove && len(sel) > 0 {
			all = []func(){func() { u.confirmRemoveWorktrees(setTitle(s, len(sel)), sel) }}
		}
	case localcmd.SetAgents:
		var picked []core.Agent
		for _, sp := range spaces {
			for _, ag := range u.state.Agents {
				if ag.SpaceID != sp.ID || !u.agentIs(&ag, s.State) {
					continue
				}
				picked = append(picked, ag)
				row := searchItem{kind: searchAgent, id: "set:agent:" + string(ag.ID), title: u.agentTitle(&ag), detail: sp.Name + " · " + u.state.AgentStatus(&ag).String()}
				switch s.Verb {
				case localcmd.SetResume:
					row.cmd = core.ResumeInterrupted{AgentID: ag.ID}
				default:
					row.cmd = core.KillAgent{ID: ag.ID}
				}
				rows = append(rows, row)
			}
		}
		if len(picked) > 0 {
			if s.Verb == localcmd.SetResume {
				all = []func(){func() {
					for _, ag := range picked {
						u.sink.Push(core.ResumeInterrupted{AgentID: ag.ID})
					}
				}}
			} else {
				all = []func(){func() { u.closeAgents(picked) }}
			}
		}
	case localcmd.SetTabs:
		var tabs []core.Tab
		for _, sp := range spaces {
			for _, wt := range sp.Worktrees {
				for _, tab := range wt.Tabs {
					if !u.tabIs(tab, s.State) {
						continue
					}
					tabs = append(tabs, tab)
					row := searchItem{kind: searchTab, id: "set:tab:" + string(tab.ID), title: tab.Title, detail: sp.Name + " · " + wt.DisplayName()}
					if s.Verb == localcmd.SetShow {
						row.cmd = core.SelectTab{ID: tab.ID}
					} else {
						row.runs = []func(){func() { u.closeTab(tab) }}
					}
					rows = append(rows, row)
				}
			}
		}
		if s.Verb != localcmd.SetShow && len(tabs) > 0 {
			all = []func(){func() {
				for _, tab := range tabs {
					u.closeTab(tab)
				}
			}}
		}
	}
	head := searchItem{kind: searchCommand, id: "command:set", title: setTitle(s, len(rows)), detail: allOf(len(rows)), sentence: sentence, runs: all}
	switch {
	case len(rows) == 0:
		head.id, head.detail = "command:problem", "none now"
	case s.Verb == localcmd.SetShow || len(rows) == 1:
		head.id, head.detail, head.runs = "command:set-list", "", nil
	}
	return append([]searchItem{head}, rows...)
}

func setTitle(s localcmd.Set, n int) string {
	thing := map[string][2]string{
		localcmd.SetWorktrees: {"Worktree", "Worktrees"},
		localcmd.SetAgents:    {"Agent", "Agents"},
		localcmd.SetTabs:      {"Tab", "Tabs"},
	}[s.Thing]
	noun := thing[1]
	if n == 1 {
		noun = thing[0]
	}
	before, after := "", ""
	switch s.State {
	case localcmd.StateMerged:
		before = "Merged "
	case localcmd.StateClean:
		after = " without Changes"
	case localcmd.StateChanged:
		after = " with Changes"
	case localcmd.StateBehind:
		after = " Behind Main"
	case localcmd.StateFailing:
		after = " with Failing Checks"
	case localcmd.StateNoPR:
		after = " without a Pull Request"
	case localcmd.StatePRClosed:
		after = " whose Pull Request Was Closed"
	case localcmd.StateWaiting:
		before = "Waiting "
	case localcmd.StateWorking:
		before = "Working "
	case localcmd.StateDone:
		before = "Finished "
	case localcmd.StateIdle:
		before = "Idle "
	case localcmd.StateInterrupted:
		before = "Interrupted "
	case localcmd.StateShell:
		noun = map[bool]string{true: "Shell", false: "Shells"}[n == 1]
	case localcmd.StateExited:
		before = "Exited "
	}
	what := fmt.Sprintf("%d %s%s%s", n, before, noun, after)
	switch s.Verb {
	case localcmd.SetRemove:
		return "Remove " + what
	case localcmd.SetClose:
		return "Close " + what
	case localcmd.SetResume:
		return "Resume " + what
	}
	return what
}

func (u *UI) setSpaces(typed string) ([]core.Space, bool) {
	if typed == "" {
		return u.state.Spaces, true
	}
	words := searchWords(typed)
	for _, sp := range u.state.Spaces {
		if _, whole, ok := looseScore(sp.Name, strings.Join(words, " "), false); ok && whole {
			return []core.Space{sp}, true
		}
		if strings.EqualFold(strings.Join(words, ""), strings.ReplaceAll(sp.Name, "-", "")) {
			return []core.Space{sp}, true
		}
	}
	return nil, false
}

func (u *UI) worktreeIs(wt core.Worktree, state string) bool {
	switch state {
	case "":
		return true
	case localcmd.StateMerged:
		return u.mergedShown(wt.ID)
	case localcmd.StateBehind:
		f, ok := u.freshnessOf(wt.ID)
		return ok && f.State() == core.FreshBehind
	case localcmd.StateChanged:
		return u.uncommitted(wt.ID) > 0
	case localcmd.StateClean:
		known := u.changes != nil
		if known {
			_, known = u.changes.Changes(wt.ID)
		}
		return known && u.uncommitted(wt.ID) == 0
	}
	if u.pulls == nil {
		return false
	}
	pr, has := u.pulls.PRForBranch(wt.ID)
	switch state {
	case localcmd.StateNoPR:
		return !has
	case localcmd.StatePRClosed:
		return has && pr.State == "CLOSED"
	case localcmd.StateFailing:
		return has && (pr.Checks == "FAILURE" || pr.Checks == "ERROR")
	}
	return false
}

func (u *UI) worktreeNote(wt core.Worktree, state string) string {
	switch state {
	case localcmd.StateChanged:
		return fmt.Sprintf(" · %d uncommitted", u.uncommitted(wt.ID))
	case localcmd.StateBehind:
		if f, ok := u.freshnessOf(wt.ID); ok {
			return fmt.Sprintf(" · %d behind %s", f.Behind, f.Base)
		}
	}
	if u.pulls != nil {
		if pr, ok := u.pulls.PRForBranch(wt.ID); ok {
			return fmt.Sprintf(" · #%d %s", pr.Number, strings.ToLower(pr.State))
		}
	}
	if state == localcmd.StateMerged {
		return " · merged"
	}
	return ""
}

func (u *UI) agentIs(ag *core.Agent, state string) bool {
	st := u.state.AgentStatus(ag)
	switch state {
	case "":
		return true
	case localcmd.StateWaiting:
		return st == core.Blocked
	case localcmd.StateWorking:
		return st == core.Working
	case localcmd.StateDone:
		return st == core.Done
	case localcmd.StateIdle:
		return st == core.Idle
	case localcmd.StateInterrupted:
		return st == core.Interrupted
	}
	return false
}

func (u *UI) tabIs(tab core.Tab, state string) bool {
	switch state {
	case "":
		return true
	case localcmd.StateShell, localcmd.StateExited:
		p := tab.Active()
		if p.Kind != core.PaneShell {
			return false
		}
		if state == localcmd.StateShell {
			return true
		}
		if u.shells == nil {
			return false
		}
		t := u.shells(p.ID)
		if t == nil {
			return false
		}
		_, exited := t.ExitCode()
		return exited
	}
	return false
}
