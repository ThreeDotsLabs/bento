package search

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *Search) SetItems(sentence string) []SearchItem {
	s, ok := localcmd.ReadSet(sentence)
	if !ok || (s.Thing == localcmd.SetAgents && s.Verb == localcmd.SetShow) {
		return nil
	}
	switch s.Verb {
	case localcmd.SetRestart, localcmd.SetSleep, localcmd.SetWake, localcmd.SetInterrupt:
		return u.agentSetItems(sentence, s)
	case localcmd.SetStop:
		return []SearchItem{setCant(sentence, "Stop", "not done from here: press Esc in the agent's tab to interrupt it, or type close to close its tab")}
	}
	spaces, ok := u.SetSpaces(s.Space)
	if !ok {
		return []SearchItem{{Kind: SearchCommand, Id: "command:problem", Title: SetTitle(s, 0), Detail: "no space matching “" + s.Space + "”", Sentence: sentence}}
	}
	var rows []SearchItem
	var all []func()
	switch s.Thing {
	case localcmd.SetWorktrees:
		var sel []uiview.Selected
		for _, sp := range spaces {
			for i, wt := range sp.Worktrees {
				if (s.Verb == localcmd.SetRemove && (i == 0 || wt.Removing)) || !u.WorktreeIs(wt, s.State) {
					continue
				}
				sel = append(sel, uiview.Selected{Sp: sp, Wt: wt})
				row := SearchItem{Kind: SearchWorktree, Id: "set:worktree:" + string(wt.ID), Title: wt.DisplayName(), Detail: sp.Name + u.WorktreeNote(wt, s.State)}
				switch s.Verb {
				case localcmd.SetRemove:
					row.Runs = []func(){func() { u.RemoveWorktree(sp, wt) }}
				default:
					row.Cmd = core.OpenWorktree{ID: wt.ID}
				}
				rows = append(rows, row)
			}
		}
		if s.Verb == localcmd.SetRemove && len(sel) > 0 {
			all = []func(){func() { u.ConfirmRemoveWorktrees(SetTitle(s, len(sel)), sel) }}
		}
	case localcmd.SetAgents:
		var picked, resumes []core.Agent
		for _, sp := range spaces {
			for _, ag := range u.State().Agents {
				if ag.SpaceID != sp.ID || !u.AgentIs(&ag, s.State) {
					continue
				}
				picked = append(picked, ag)
				row := SearchItem{Kind: SearchAgent, Id: "set:agent:" + string(ag.ID), Title: u.AgentTitle(&ag), Detail: sp.Name + " · " + u.State().AgentStatus(&ag).String()}
				switch s.Verb {
				case localcmd.SetResume:
					row.Cmd = core.ResumeInterrupted{AgentID: ag.ID}
					if why := u.State().ResumeOff(&ag); why != "" {
						row.Cmd, row.Detail = core.FocusAgent{ID: ag.ID}, sp.Name+" · "+why
					} else {
						resumes = append(resumes, ag)
					}
				default:
					row.Cmd = core.KillAgent{ID: ag.ID}
				}
				rows = append(rows, row)
			}
		}
		if len(picked) > 0 {
			if s.Verb == localcmd.SetResume {
				all = []func(){func() {
					for _, ag := range resumes {
						u.PushCmd(core.ResumeInterrupted{AgentID: ag.ID})
					}
				}}
			} else {
				all = []func(){func() { u.CloseAgents(picked) }}
			}
		}
	case localcmd.SetTabs:
		var tabs []core.Tab
		for _, sp := range spaces {
			for _, wt := range sp.Worktrees {
				for _, tab := range wt.Tabs {
					if !u.TabIs(tab, s.State) {
						continue
					}
					tabs = append(tabs, tab)
					row := SearchItem{Kind: SearchTab, Id: "set:tab:" + string(tab.ID), Title: tab.Title, Detail: sp.Name + " · " + wt.DisplayName()}
					if s.Verb == localcmd.SetShow {
						row.Cmd = core.SelectTab{ID: tab.ID}
					} else {
						row.Runs = []func(){func() { u.CloseTab(tab) }}
					}
					rows = append(rows, row)
				}
			}
		}
		if s.Verb != localcmd.SetShow && len(tabs) > 0 {
			all = []func(){func() {
				for _, tab := range tabs {
					u.CloseTab(tab)
				}
			}}
		}
	}
	head := SearchItem{Kind: SearchCommand, Id: "command:set", Title: SetTitle(s, len(rows)), Detail: AllOf(len(rows)), Sentence: sentence, Runs: all}
	switch {
	case len(rows) == 0:
		head.Id, head.Detail = "command:problem", "none now"
	case s.Verb == localcmd.SetShow || len(rows) == 1:
		head.Id, head.Detail, head.Runs = "command:set-list", "", nil
	}
	return append([]SearchItem{head}, rows...)
}

func SetTitle(s localcmd.Set, n int) string {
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

func (u *Search) SetSpaces(typed string) ([]core.Space, bool) {
	if typed == "" {
		return u.State().Spaces, true
	}
	words := SearchWords(typed)
	for _, sp := range u.State().Spaces {
		if _, whole, ok := LooseScore(sp.Name, strings.Join(words, " "), false); ok && whole {
			return []core.Space{sp}, true
		}
		if strings.EqualFold(strings.Join(words, ""), strings.ReplaceAll(sp.Name, "-", "")) {
			return []core.Space{sp}, true
		}
	}
	return nil, false
}

func (u *Search) WorktreeIs(wt core.Worktree, state string) bool {
	switch state {
	case "":
		return true
	case localcmd.StateMerged:
		return u.MergedShown(wt.ID)
	case localcmd.StateBehind:
		f, ok := u.FreshnessOf(wt.ID)
		return ok && f.State() == core.FreshBehind
	case localcmd.StateChanged:
		return u.Uncommitted(wt.ID) > 0
	case localcmd.StateClean:
		known := u.Changes() != nil
		if known {
			_, known = u.Changes().Changes(wt.ID)
		}
		return known && u.Uncommitted(wt.ID) == 0
	}
	if u.Pulls() == nil {
		return false
	}
	pr, has := u.Pulls().PRForBranch(wt.ID)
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

func (u *Search) WorktreeNote(wt core.Worktree, state string) string {
	switch state {
	case localcmd.StateChanged:
		return fmt.Sprintf(" · %d uncommitted", u.Uncommitted(wt.ID))
	case localcmd.StateBehind:
		if f, ok := u.FreshnessOf(wt.ID); ok {
			return fmt.Sprintf(" · %d behind %s", f.Behind, f.Base)
		}
	}
	if u.Pulls() != nil {
		if pr, ok := u.Pulls().PRForBranch(wt.ID); ok {
			return fmt.Sprintf(" · #%d %s", pr.Number, strings.ToLower(pr.State))
		}
	}
	if state == localcmd.StateMerged {
		return " · merged"
	}
	return ""
}

func (u *Search) AgentIs(ag *core.Agent, state string) bool {
	st := u.State().AgentStatus(ag)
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

func (u *Search) TabIs(tab core.Tab, state string) bool {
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
		if u.Shells() == nil {
			return false
		}
		t := u.Shells()(p.ID)
		if t == nil {
			return false
		}
		_, exited := t.ExitCode()
		return exited
	}
	return false
}
