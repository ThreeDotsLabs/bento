package app

import (
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type toolScope struct {
	space     core.ID
	reach     map[core.ID]core.Reach
	mounted   map[core.ID]bool
	asked     bool
	rank      int
	sandboxed bool
	others    core.WorktreesMode
	pane      core.ID
}

func (sc toolScope) access(own bool) string {
	switch {
	case !sc.sandboxed:
		return ""
	case own || sc.others == core.WorktreesWrite:
		return "write"
	case sc.others == core.WorktreesRead:
		return "read"
	}
	return "none"
}

var allSpaces = toolScope{}

func (sc toolScope) allows(spaceID core.ID) bool {
	return sc.space == "" || sc.space == spaceID
}

func (sc toolScope) knows(spaceID core.ID) bool {
	return sc.allows(spaceID) || sc.reach[spaceID].Know
}

func (sc toolScope) sees(spaceID core.ID) bool {
	return sc.allows(spaceID) || sc.reach[spaceID].See
}

func (a *App) scopeOf(caller core.ID) toolScope {
	if caller == core.CallerConcierge {
		return allSpaces
	}
	sc, ok := a.conc.scopes[caller]
	if !ok {
		sc = allSpaces
	}
	sc.pane = caller
	if sc.space != "" {
		sc.reach = a.reachOf(sc.space)
	}
	return sc
}

func (a *App) reachOf(home core.ID) map[core.ID]core.Reach {
	sp, ok := a.State.Space(home)
	if !ok {
		return nil
	}
	out := map[core.ID]core.Reach{}
	for _, other := range a.State.Spaces {
		if other.ID == home {
			continue
		}
		if r := a.State.ReachFrom(sp, other); !r.Hidden() {
			out[other.ID] = r
		}
	}
	return out
}

func (a *App) canWrite(sc toolScope, wt core.Worktree) error {
	ownSp, own, _, _ := a.State.Pane(sc.pane)
	if sp, _, ok := a.worktreeOf(wt.ID); ok && sc.space != "" && sp.ID != ownSp.ID {
		return fmt.Errorf("refused: your sandbox cannot write to %s", wt.DisplayName())
	}
	if access := sc.access(wt.ID == own.ID); access != "" && access != "write" {
		return fmt.Errorf("refused: your sandbox cannot write to %s", wt.DisplayName())
	}
	return nil
}

func (a *App) setToolScope(paneID core.ID, sc toolScope) {
	if a.conc.scopes == nil {
		a.conc.scopes = map[core.ID]toolScope{}
	}
	a.conc.scopes[paneID] = sc
}

func (a *App) forgetToolScope(paneID core.ID) {
	delete(a.conc.scopes, paneID)
}

func (a *App) rankOf(paneID core.ID) int {
	return a.conc.scopes[paneID].rank
}

func (a *App) spaceRank(sp core.Space) int {
	return sandbox.Rank(sp.Sandbox)
}

func (a *App) knownSpaces(sc toolScope) []core.Space {
	if sc.space == "" {
		return a.State.Spaces
	}
	var out []core.Space
	for _, sp := range a.State.Spaces {
		if sc.knows(sp.ID) {
			out = append(out, sp)
		}
	}
	return out
}

func (a *App) seenSpaces(sc toolScope) []core.Space {
	if sc.space == "" {
		return a.State.Spaces
	}
	var out []core.Space
	for i := range a.State.Spaces {
		if sp := &a.State.Spaces[i]; sc.sees(sp.ID) {
			out = append(out, *sp)
		}
	}
	return out
}

func (a *App) seenAgents(sc toolScope) []core.Agent {
	if sc.space == "" {
		return a.State.Agents
	}
	var out []core.Agent
	for _, ag := range a.State.Agents {
		if sc.sees(ag.SpaceID) {
			out = append(out, ag)
		}
	}
	return out
}

func (a *App) spacesIn(sc toolScope) []core.Space {
	if sc.space == "" {
		return a.State.Spaces
	}
	var out []core.Space
	for _, sp := range a.State.Spaces {
		if sc.allows(sp.ID) {
			out = append(out, sp)
		}
	}
	return out
}

func (a *App) agentsIn(sc toolScope) []core.Agent {
	if sc.space == "" {
		return a.State.Agents
	}
	var out []core.Agent
	for _, ag := range a.State.Agents {
		if sc.allows(ag.SpaceID) {
			out = append(out, ag)
		}
	}
	return out
}

func (a *App) noWriteUp(sc toolScope, targetRank int, target string) error {
	if targetRank < sc.rank {
		return fmt.Errorf("refused: %s runs less sandboxed than this agent", target)
	}
	return nil
}

func (a *App) stillInScope(sc toolScope, it core.ApprovalItem) error {
	if w := a.rowWaits(it); w != nil {
		return fmt.Errorf("Not started: %w", w)
	}
	p := it.Params
	space := func(id string) (core.Space, error) {
		sp, ok := a.State.Space(core.ID(id))
		if !ok || !sc.sees(sp.ID) {
			return core.Space{}, errors.New("the space is gone")
		}
		return sp, nil
	}
	if core.HandToolKind(it.Kind) {
		return a.handStillInScope(sc, it)
	}
	switch it.Kind {
	case core.KindCreateWorktree:
		sp, ok := a.State.Space(core.ID(p["space"]))
		if !ok || !sc.knows(sp.ID) && !sc.asked {
			return errors.New("the space is gone")
		}
		if a.spaceRank(sp) < sc.rank && p[core.ParamAskedBy] != "" {
			_, wt, _, _ := a.State.Pane(sc.pane)
			home, _, _ := a.worktreeOf(wt.ID)
			return errors.New(a.looserWords(home, sp) + " " + core.ByHandTail)
		}
		return a.noWriteUp(sc, a.spaceRank(sp), sp.Name+"'s agents")
	case core.KindSendPrompt, core.KindKillAgent, core.KindRestartAgent, core.KindMoveAccount, core.KindMoveAgent:
		if it.Kind == core.KindMoveAgent && p["worktree"] != "" {
			sp, wt, ok := a.worktreeOf(core.ID(p["worktree"]))
			if !ok || !sc.sees(sp.ID) {
				return errors.New("the worktree is gone")
			}
			return a.noWriteUp(sc, a.spaceRank(sp), wt.DisplayName())
		}
		if it.Kind == core.KindRestartAgent && (helperAction(p["action"]) || engineAction(p["action"]) || p["action"] == reachTryAction || p["action"] == rollingNowAction && p["agent"] == "") {
			return nil
		}
		ag, ok := a.State.Agent(core.ID(p["agent"]))
		if !ok || !sc.sees(ag.SpaceID) {
			return errors.New("the agent is gone")
		}
		if ag.PaneID != sc.pane && (it.Kind != core.KindKillAgent || a.outsideItsSpace(sc, ag.SpaceID)) {
			return a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID))
		}
	case core.KindPermission, core.KindTool:
		_, err := space(p["space"])
		return err
	case core.KindSetBudget:
		return a.budgetStillInScope(sc, it)
	case core.KindFormatFile:
		sp, wt, err := a.findWorktree(sc, p["worktree"])
		if err == nil && a.outsideItsSpace(sc, sp.ID) {
			err = a.canWrite(sc, wt)
		}
		return err
	case core.KindRename, core.KindCloseTab:
		if p["tab"] != "" {
			if _, ok := a.windowTab(core.ID(p["tab"])); ok {
				return a.windowRefused(sc)
			}
			if _, _, _, ok := a.tabWhere(sc, core.ID(p["tab"])); !ok {
				return errors.New("the tab is gone")
			}
			return nil
		}
		if p["worktree"] != "" {
			_, _, err := a.findSeenWorktree(sc, p["worktree"])
			return err
		}
		_, err := space(p["space"])
		return err
	case core.KindRemoveWorktree:
		sp, _, ok := a.worktreeOf(core.ID(p["worktree"]))
		if !ok || !sc.sees(sp.ID) {
			return errors.New("the worktree is gone")
		}
	case core.KindMoveChanges:
		sp, wt, ok := a.worktreeOf(core.ID(p["worktree"]))
		if !ok || !sc.sees(sp.ID) {
			return errors.New("the worktree is gone")
		}
		return a.canWrite(sc, wt)
	case core.KindReply, core.KindComment, core.KindReview, core.KindMergePR, core.KindRequestReview, core.KindUpdatePR, core.KindRunCI, core.KindUpdateIssue, core.KindOpenIssue:
		if p["space"] == "" && p[core.ParamRepo] != "" {
			return nil
		}
		_, err := space(p["space"])
		return err
	case core.KindRollback, core.KindTrackFiles, core.KindUpdateWorktree, core.KindRewriteCommits:
		sp, wt, ok := a.worktreeOf(core.ID(p[core.GitParamWorktree]))
		if !ok || !sc.sees(sp.ID) {
			return errors.New("the worktree is gone")
		}
		if a.outsideItsSpace(sc, sp.ID) {
			return a.canWrite(sc, wt)
		}
	case core.KindNewBranch, core.KindCommit, core.KindPush, core.KindOpenPR:
		if id := p[core.GitParamWorktree]; id != "" {
			sp, wt, ok := a.worktreeOf(core.ID(id))
			if !ok || !sc.sees(sp.ID) {
				return errors.New("the worktree is gone")
			}
			if a.outsideItsSpace(sc, sp.ID) {
				return a.canWrite(sc, wt)
			}
		}
	case core.KindSpaceFile:
		_, err := space(p["space"])
		return err
	case core.KindChangeSetting:
		if p[core.ChangeParamSpace] == "" {
			return nil
		}
		sp, ok := a.State.Space(core.ID(p[core.ChangeParamSpace]))
		if !ok || !sc.sees(sp.ID) {
			return errors.New("the space is gone")
		}
	case core.KindReviewRule:
		if p["space"] != "" {
			_, err := a.findSpace(sc, p["space"])
			return err
		}
	}
	return nil
}
