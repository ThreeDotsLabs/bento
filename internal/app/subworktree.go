package app

import (
	"cmp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) subWorktreeParams(sc toolScope, sp core.Space, p map[string]string) {
	delete(p, core.ParamParent)
	delete(p, core.ParamFromWords)
	home, own, _, ok := a.State.Pane(sc.pane)
	if !ok || home.ID != sp.ID || len(sp.Worktrees) == 0 || own.ID == sp.Worktrees[0].ID {
		return
	}
	p[core.ParamParent] = string(own.ID)
	if p["pull_request"] != "" || p[core.ParamExisting] != "" || p[core.ParamInWorktree] != "" || own.Branch == "" || own.Branch == "HEAD" {
		return
	}
	if p["base"] == "" || p["base"] == own.Branch {
		p["base"] = own.Branch
		p[core.ParamFromWords] = a.fromHereWords(own)
	}
}

func (a *App) fromHereWords(wt core.Worktree) string {
	words := "from " + wt.DisplayName() + ", its branch"
	if fr, ok := a.Freshness(wt.ID); ok && fr.Ahead > 0 {
		words += " · on top of its " + plural(fr.Ahead, "commit", "commits")
	} else {
		words += " · at its last commit"
	}
	if ch, loaded := a.Changes(wt.ID); loaded && len(ch.Files) > 0 {
		words += " · its " + plural(len(ch.Files), "uncommitted file stays", "uncommitted files stay") + " there"
	}
	return words
}

func (a *App) liveParent(sp core.Space, p map[string]string) core.ID {
	id := core.ID(strings.TrimSpace(p[core.ParamParent]))
	if id == "" {
		return ""
	}
	if psp, _, ok := a.worktreeOf(id); ok && psp.ID == sp.ID {
		return id
	}
	return ""
}

type parentOut struct {
	ID     core.ID `json:"id"`
	Branch string  `json:"branch"`
	PR     int     `json:"pull_request,omitempty"`
}

func (a *App) parentOf(wt core.Worktree) *parentOut {
	if wt.Parent == "" {
		return nil
	}
	_, parent, ok := a.worktreeOf(wt.Parent)
	if !ok {
		return nil
	}
	out := &parentOut{ID: parent.ID, Branch: cmp.Or(parent.Branch, parent.DisplayName())}
	if pr, ok := a.PRForBranch(parent.ID); ok && pr.Open() {
		out.PR = pr.Number
	}
	return out
}
