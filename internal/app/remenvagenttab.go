package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const (
	remEnvAgentParamSpace  = "space"
	remEnvAgentParamDir    = "worktree_dir"
	remEnvAgentParamBranch = "branch"
	remEnvAgentParamFrom   = "from"
	remEnvAgentParamAgent  = "agent"
)

func (a *App) remEnvAgentRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	for _, k := range []string{core.TabParamWorktree, core.TabParamDir, core.TabParamCommand, core.TabParamAgent, core.TabParamSandbox, core.TabParamInSandbox, core.TabParamFork} {
		if p[k] != "" {
			return row, fmt.Errorf("%s is not for a remote environment's agent: name it by environment and terminal, as list_remote_environments does", k)
		}
	}
	h, ok := a.State.RemEnvByName(strings.TrimSpace(p[core.TabParamRemEnv]))
	if !ok {
		if h, ok = a.State.RemEnv(core.ID(strings.TrimSpace(p[core.TabParamRemEnv]))); !ok {
			return row, fmt.Errorf("no remote environment named %q: list_remote_environments lists them", p[core.TabParamRemEnv])
		}
	}
	l, _ := a.RemEnvLive(h.ID)
	term := strings.TrimSpace(p[core.TabParamTerminal])
	var ag remenv.RemEnvAgent
	for _, x := range l.Agents {
		if x.TerminalID == term {
			ag = x
		}
	}
	switch {
	case ag.TerminalID == "":
		return row, fmt.Errorf("no agent %q in %s's list as bento last read it: list_remote_environments lists them", term, h.Name)
	case ag.Device == h.Device || ag.DeviceName == "":
		return row, fmt.Errorf("that agent was started from this Mac: its tab is here already")
	}
	sp, has := a.State.Space(core.ID(l.AgentSpaces[term]))
	if !has {
		return row, errors.New(remenv.CantOpenWords(h.Name, ag.Origin) + ": New Space… adds one")
	}
	if !sc.allows(sp.ID) {
		return row, fmt.Errorf("%s is not a space you may open tabs in", sp.Name)
	}
	p[core.TabParamRemEnv], p[core.TabParamTerminal] = string(h.ID), term
	p[remEnvAgentParamSpace], p[remEnvAgentParamDir], p[remEnvAgentParamBranch], p[remEnvAgentParamFrom] = string(sp.ID), ag.WorktreeDir, ag.Branch, ag.DeviceName
	p[remEnvAgentParamAgent] = ag.Agent
	where := sp.Name
	if ag.Branch != "" {
		where += " / " + ag.Branch
	}
	runsOn := " · on " + remenv.MacOwn(ag.DeviceName, "Claude sign-in")
	if ag.SignIn == remenv.KeySignIn {
		runsOn = " · on a Claude plan signed in there"
	}
	if ag.Agent == string(core.AgentOpencode) {
		runsOn = " · on an account's key " + ag.DeviceName + " handed over"
	}
	p[core.HandParamWhere] = where + " · on " + h.Name + runsOn
	row.Title, row.Verb = "Open "+remenv.MacOwn(ag.DeviceName, ag.Agent)+" in "+where, "Open"
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Its tools and cards stay with " + ag.DeviceName + "; closing the tab here ends nothing on " + h.Name})
	if repo := remenv.SameRepository(ag.Origin); repo != "" {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: h.Name + " says it is a clone of " + repo + ": opening adds its worktree to " + sp.Name + " on this Mac, with " + h.Name + "'s other worktrees"})
	}
	return row, nil
}

func (a *App) executeRemEnvAgentTab(now time.Time, it core.ApprovalItem, done rowDone) {
	p := it.Params
	remEnv, term := core.ID(p[core.TabParamRemEnv]), p[core.TabParamTerminal]
	if err := a.Dispatch(now, core.OpenRemEnvAgent{RemEnvID: remEnv, SpaceID: core.ID(p[remEnvAgentParamSpace]), TerminalID: term,
		WorktreeDir: p[remEnvAgentParamDir], Branch: p[remEnvAgentParamBranch], From: p[remEnvAgentParamFrom], Agent: p[remEnvAgentParamAgent]}); err != nil {
		done.onErr(err)
		return
	}
	out := map[string]string{}
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			for _, t := range w.Tabs {
				for _, pn := range t.Panes {
					if w.RemEnv == remEnv && pn.RemEnvTerm == term {
						out["tab"] = string(t.ID)
						if ag, ok := a.State.AgentForPane(pn.ID); ok {
							out["agent"] = string(ag.ID)
						}
					}
				}
			}
		}
	}
	done(rowResult{Out: out, Note: "opened " + p[remEnvAgentParamFrom] + "'s agent here"})
}
