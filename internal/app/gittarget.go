package app

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type gitPlace struct {
	sp      core.Space
	wt      core.Worktree
	notIts  bool
	working []string
}

func (a *App) gitPlaceOf(sc toolScope, ref string) (gitPlace, error) {
	ref = strings.TrimSpace(ref)
	agent := agentCaller(sc)
	var ownSp core.Space
	var own core.Worktree
	if agent {
		sp, wt, p, ok := a.State.Pane(sc.pane)
		if !ok || p.Kind != core.PaneAgent {
			return gitPlace{}, errors.New("this session is not an agent tab of the app")
		}
		ownSp, own = sp, wt
		if ref == "" {
			return gitPlace{sp: sp, wt: wt}, nil
		}
	} else if ref == "" {
		return gitPlace{}, errors.New("worktree is required: name the worktree (list_worktrees), as \"space/branch\" or its id; you have none of your own")
	}
	sp, wt, err := a.findWorktree(sc, ref)
	if err != nil {
		return gitPlace{}, err
	}
	if agent && sp.ID != ownSp.ID {
		return gitPlace{}, fmt.Errorf("%s is in %s, another of the user's spaces: code there is made by an agent there. Send its agent what you need (send_prompts), or start one there with create_worktrees with that space", wt.DisplayName(), sp.Name)
	}
	place := gitPlace{sp: sp, wt: wt, notIts: agent && wt.ID != own.ID}
	if agent && wt.ID == own.ID {
		return place, nil
	}
	for _, ag := range a.State.Agents {
		if ag.WorktreeID != wt.ID || ag.PaneID == sc.pane {
			continue
		}
		name := cmp.Or(ag.Name, string(core.AgentClaude)) + " in " + wt.DisplayName()
		if c, ok := a.State.ProposalOf(ag.PaneID); ok && (c.Open() || c.Running() || c.State == core.CardRevising) {
			return gitPlace{}, fmt.Errorf("%s has a card open for this worktree: send it what you need (send_prompts) or wait", name)
		}
		if ag.Status == core.Working {
			place.working = append(place.working, name)
		}
	}
	return place, nil
}

func (p gitPlace) pin(rows []core.ApprovalItem, noun string) {
	for i := range rows {
		if !p.notIts {
			break
		}
		if rows[i].Params == nil {
			rows[i].Params = map[string]string{}
		}
		rows[i].Params[core.ParamReach], rows[i].Params[core.ParamReachName] = core.ReachWorktree, p.wt.DisplayName()
	}
	if len(rows) == 0 {
		return
	}
	for _, who := range p.working {
		rows[0].Facts = append(rows[0].Facts, core.RowFact{Kind: core.FactAgentWorks, Warn: true, Text: who + " is working: its next edit may land after " + noun})
	}
}

func stepNoun(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindCommit:
		return "this commit"
	case core.KindPush:
		return "this push"
	case core.KindPull:
		return "this pull"
	case core.KindOpenPR:
		return "this " + it.PRWords().PR() + " opens"
	}
	return "this step"
}

func shipsOn(card core.ApprovalCard) core.ID {
	if wt := card.ShipFor(); wt != "" {
		return wt
	}
	for _, it := range card.Next {
		if it.Kind.Ships() && it.Step != nil && it.Step.Worktree != "" && it.Step.Team == nil {
			return it.Step.Worktree
		}
	}
	return ""
}

func (a *App) prPlace(sc toolScope, sp core.Space, n int) (gitPlace, error) {
	if !agentCaller(sc) || len(sp.Worktrees) == 0 {
		return gitPlace{}, nil
	}
	ownSp, _, _, ok := a.State.Pane(sc.pane)
	if !ok || ownSp.ID != sp.ID {
		return gitPlace{}, nil
	}
	list, ok := a.PullRequests(sp.Worktrees[0].ID)
	if !ok {
		return gitPlace{}, nil
	}
	for _, pr := range list.PRs {
		if pr.Number != n {
			continue
		}
		for _, wt := range sp.Worktrees {
			if wt.Branch == pr.HeadRef {
				return a.gitPlaceOf(sc, string(wt.ID))
			}
		}
	}
	return gitPlace{}, nil
}
