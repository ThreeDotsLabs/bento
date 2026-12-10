package windowview

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) askedTarget(card core.ApprovalCard, it core.ApprovalItem) (name string, sb core.Sandbox, known bool) {
	if sp, ok := u.State().Space(core.ID(it.Param("space"))); ok {
		return sp.Name, sp.Sandbox, true
	}
	repo := kit.CmpOr(it.Param(core.ParamSpaceRepo), it.Param(core.ParamAskedFor))
	if i := lastSlash(repo); i >= 0 {
		repo = repo[i+1:]
	}
	return repo, core.Sandbox{Type: u.State().Sandboxing.DefaultType}, false
}

func lastSlash(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '/' {
			return i
		}
	}
	return -1
}

func (u *WindowView) askerSpace(card core.ApprovalCard) string {
	if sp, _, _, ok := u.State().Pane(card.Caller); ok {
		return sp.Name
	}
	return "its space"
}

func AskedLines(u *WindowView, x *uiview.RowView) []uiview.MergeLine {
	name, sb, _ := u.askedTarget(x.Card, x.It)
	home := u.askerSpace(x.Card)
	agent := uiview.FirstMessageAgent(x.Card, x.It)
	runs := core.RunsWords(sb)
	lines := []uiview.MergeLine{uiview.FactLine("asked", "Its own", fmt.Sprintf("A new %s starts in %s, %s, on %s sign-ins. It gets this prompt and nothing else of %s: no conversation, no files, no permissions.", agent, name, runs, uiview.PossessiveOf(name), home))}
	if x.It.Param(core.ParamAskedHidden) != "" {
		lines = append(lines, uiview.FactLine("hidden", "Hidden", fmt.Sprintf("%s agents don't know %s exists, and %s was told nothing back. Approving tells it only that the work started.", uiview.PossessiveOf(home), name, kit.CmpOr(x.Card.CallerName, "the agent"))))
	}
	return lines
}

func ByHandLines(u *WindowView, x *uiview.RowView) []uiview.MergeLine {
	return []uiview.MergeLine{uiview.WarnLine("byhand", "You start it", kit.CmpOr(x.It.Param(core.ParamByHandWhy), x.It.Error))}
}

func (u *WindowView) ByHandFull(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	c := u.askOpenClick(x.It.ID)
	if c.Clicked(gtx) {
		u.OpenAskedWorktree(x.Card, x.It)
	}
	why := kit.CmpOr(x.It.Param(core.ParamByHandWhy), x.It.Error)
	if _, ok := uiview.HandInFoot(x.Card); ok {
		return u.Area(x.Id+":byhand-why", u.NoteColour(why, theme.Batch))(gtx)
	}
	if _, ok := u.State().Space(AskedSpace(x.Card, x.It)); !ok {
		return u.Area(x.Id+":byhand-why", u.NoteColour(why+" Open New Worktree… is here once the clone added the space.", theme.Batch))(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Area(x.Id+":byhand-why", u.NoteColour(why, theme.Batch))),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.Button(gtx, c, "btn:ask-open-worktree:"+string(x.It.ID), "Open New Worktree…", true)
		}),
	)
}

func (u *WindowView) ByHandOpen(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	if _, ok := uiview.HandInFoot(x.Card); ok {
		return layout.Dimensions{}
	}
	c := u.askOpenClick(x.It.ID)
	if c.Clicked(gtx) {
		u.OpenAskedWorktree(x.Card, x.It)
	}
	if _, ok := u.State().Space(AskedSpace(x.Card, x.It)); !ok {
		return u.Area(x.Id+":byhand-why", u.NoteColour("Open New Worktree… is here once the clone added the space.", theme.TextDim))(gtx)
	}
	gtx.Constraints.Min.X = 0
	return u.Button(gtx, c, "btn:ask-open-worktree:"+string(x.It.ID), "Open New Worktree…", false)
}

func (u *WindowView) askOpenClick(id core.ID) *widget.Clickable {
	if u.AskOpen == nil {
		u.AskOpen = map[core.ID]*widget.Clickable{}
	}
	c := u.AskOpen[id]
	if c == nil {
		c = &widget.Clickable{}
		u.AskOpen[id] = c
	}
	return c
}

func AskedSpace(card core.ApprovalCard, it core.ApprovalItem) core.ID {
	if sp := it.Param("space"); sp != "" {
		return core.ID(sp)
	}
	for _, n := range it.Needs {
		if use, ok := card.ItemByRef(n.Ref); ok && use.Result == core.ResultDone {
			return core.ID(use.Out["space"])
		}
	}
	return ""
}

func (u *WindowView) AskRequestTitle(card core.ApprovalCard, name string) string {
	who := u.askWho(card, name)
	var starts, byHand []core.ApprovalItem
	clone := false
	for _, it := range card.Items {
		switch {
		case it.Kind == core.KindCreateWorktree && core.ByHand(it):
			byHand = append(byHand, it)
		case it.Kind == core.KindCreateWorktree:
			starts = append(starts, it)
		case it.Kind == core.KindUseSpace:
			clone = true
		}
	}
	title := who + " asks"
	switch {
	case len(starts) == 0 && len(byHand) == 1 && clone:
		target, _, _ := u.askedTarget(card, byHand[0])
		title = who + " asks to clone " + target + "; you start its agent"
	case len(starts) == 0 && len(byHand) == 1:
		target, _, _ := u.askedTarget(card, byHand[0])
		title = who + " asks for an agent in " + target
	case len(starts) == 0:
		title = fmt.Sprintf("%s asks for %d agents", who, len(byHand))
	case len(starts) == 1 && len(byHand) == 0 && clone:
		target, _, _ := u.askedTarget(card, starts[0])
		title = who + " asks to clone " + target + " and start an agent in it"
	case len(starts) == 1 && len(byHand) == 0:
		target, _, _ := u.askedTarget(card, starts[0])
		title = who + " asks to start an agent in " + target
	default:
		title = fmt.Sprintf("%s asks to start %d %s", who, len(starts), uiview.Plural3(len(starts), "agent", "agents"))
		if len(byHand) > 0 {
			title += fmt.Sprintf(" · %d for you to start", len(byHand))
		}
	}
	if card.AskedMore > 0 {
		title += fmt.Sprintf(" · and asked for %d more %s while these wait: not shown", card.AskedMore, uiview.Plural3(card.AskedMore, "space", "spaces"))
	}
	return title
}

func (u *WindowView) askWho(card core.ApprovalCard, name string) string {
	if ag, ok := u.State().AgentForPane(card.Caller); ok && ag.Name != "" {
		name = ag.Name
	}
	if sp, wt, _, ok := u.State().Pane(card.Caller); ok {
		return name + " in " + sp.Name + " / " + uiview.AgentBranch(wt)
	}
	return name
}
