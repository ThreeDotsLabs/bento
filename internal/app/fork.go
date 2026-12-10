package app

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) forkRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	for _, k := range []string{core.TabParamDir, core.TabParamCommand, core.TabParamAgent, core.TabParamSandbox, core.TabParamInSandbox} {
		if p[k] != "" {
			return row, fmt.Errorf("%s is for a new agent or a shell, not a fork: a fork runs the agent it copies", k)
		}
	}
	ag, err := a.forkedAgent(sc, p[core.TabParamFork])
	if err != nil {
		return row, err
	}
	sp, wt, pane, _ := a.State.Pane(ag.PaneID)
	if w := strings.TrimSpace(p[core.TabParamWorktree]); w != "" && w != string(wt.ID) && w != wt.Branch && w != wt.DisplayName() {
		return row, fmt.Errorf("a fork opens in its agent's worktree, %s: leave worktree out", wt.DisplayName())
	}
	if why := a.State.ForkRefused(ag.PaneID, a.now()); why != "" {
		return row, errors.New(why)
	}
	kind := cmp.Or(pane.AgentRan, core.AgentKindOfName(ag.Name))
	if cfg, err := a.SpaceConfig(sp.Path); err == nil {
		command := cmp.Or(strings.TrimSpace(forkCommand(cfg.Agent, pane, kind, a.State.AgentTypeOf)), kind.Name())
		if why := forkLaunchWhy(sp.Name, kind, command, sp.Sandbox); why != "" {
			return row, errors.New(why)
		}
	}
	name := a.tabTitle(ag.TabID)
	p[core.TabParamFork], p[core.TabParamWorktree] = string(ag.PaneID), string(wt.ID)
	p[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName() + " · a copy of its conversation, right after its tab"
	row.Title, row.Verb = "Fork "+name+" in "+wt.DisplayName()+" into a new tab", "Fork"
	row.Detail = "a copy of its whole conversation, as its turn leaves it; " + name + " stays as it is"
	if ag.InTurn() {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Starts once " + name + "'s turn ends"})
	}
	return row, nil
}

func (a *App) forkedAgent(sc toolScope, ref string) (core.Agent, error) {
	if strings.EqualFold(strings.TrimSpace(ref), "me") {
		if ag, ok := a.State.AgentForPane(sc.pane); ok {
			return ag, nil
		}
		return core.Agent{}, errors.New("you aren't an agent tab: name the agent to fork")
	}
	return a.findAgent(sc, ref)
}

func (a *App) executeFork(now time.Time, it core.ApprovalItem, done rowDone) {
	pane := core.ID(it.Param(core.TabParamFork))
	_, own, _, ok := a.State.Pane(pane)
	if !ok {
		done.onErr(errors.New("the agent is gone"))
		return
	}
	card, ok := a.cardOfItem(it.ID)
	if !ok {
		done.onErr(errors.New("the card is gone"))
		return
	}
	if _, waits := a.continues[pane]; waits {
		done.onErr(errors.New(cmp.Or(a.State.ForkRefusedFor(pane, card.ID, it.ID, a.now()), "one already waits for this turn")))
		return
	}
	pc := core.PendingContinue{Fork: true, Open: it.Param("open") == "true", CardID: card.ID, RowID: it.ID}
	run := &continueRun{caller: pane, done: done, cardID: card.ID, rowID: it.ID, ask: continueAsk{caller: pane, pc: pc},
		target: own.ID, existing: true, name: own.DisplayName(), agent: a.callerAgentName(pane)}
	if a.continues == nil {
		a.continues = map[core.ID]*continueRun{}
	}
	a.continues[pane] = run
	a.continueWait(now, run)
}
