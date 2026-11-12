package app

import (
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type toolScope struct {
	space     core.ID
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

func (a *App) scopeOf(caller core.ID) toolScope {
	if caller == core.CallerConcierge {
		return allSpaces
	}
	sc, ok := a.conc.scopes[caller]
	if !ok {
		sc = allSpaces
	}
	sc.pane = caller
	return sc
}

func (a *App) canWrite(sc toolScope, wt core.Worktree) error {
	_, own, _, _ := a.State.Pane(sc.pane)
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
	p := it.Params
	space := func(id string) (core.Space, error) {
		sp, ok := a.State.Space(core.ID(id))
		if !ok || !sc.allows(sp.ID) {
			return core.Space{}, errors.New("the space is gone")
		}
		return sp, nil
	}
	switch it.Kind {
	case core.KindCreateWorktree:
		sp, err := space(p["space"])
		if err != nil {
			return err
		}
		return a.noWriteUp(sc, a.spaceRank(sp), sp.Name+"'s agents")
	case core.KindSendPrompt, core.KindKillAgent, core.KindRestartAgent, core.KindMoveAccount:
		ag, ok := a.State.Agent(core.ID(p["agent"]))
		if !ok || !sc.allows(ag.SpaceID) {
			return errors.New("the agent is gone")
		}
		if it.Kind != core.KindKillAgent && ag.PaneID != sc.pane {
			return a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID))
		}
	case core.KindPermission, core.KindTool:
		_, err := space(p["space"])
		return err
	case core.KindRename, core.KindCloseTab:
		if p["tab"] != "" {
			if _, _, _, ok := a.tabWhere(sc, core.ID(p["tab"])); !ok {
				return errors.New("the tab is gone")
			}
			return nil
		}
		_, err := space(p["space"])
		return err
	case core.KindRemoveWorktree:
		sp, _, ok := a.worktreeOf(core.ID(p["worktree"]))
		if !ok || !sc.allows(sp.ID) {
			return errors.New("the worktree is gone")
		}
	case core.KindMoveChanges:
		sp, wt, ok := a.worktreeOf(core.ID(p["worktree"]))
		if !ok || !sc.allows(sp.ID) {
			return errors.New("the worktree is gone")
		}
		return a.canWrite(sc, wt)
	case core.KindReply, core.KindComment, core.KindReview, core.KindMergePR, core.KindRequestReview:
		_, err := space(p["space"])
		return err
	case core.KindSpaceFile:
		_, err := space(p["space"])
		return err
	case core.KindChangeSetting:
		if p[core.ChangeParamSpace] == "" {
			return nil
		}
		_, err := space(p[core.ChangeParamSpace])
		return err
	case core.KindReviewRule:
		if p["space"] != "" {
			_, err := a.findSpace(sc, p["space"])
			return err
		}
	}
	return nil
}
