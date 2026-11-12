package ui

import (
	"fmt"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type prAfter struct {
	merged         *core.MergedPR
	base           string
	need           core.PRNeed
	answered, sent bool
}

func (p prAfter) needs() bool { return p.merged == nil && p.need.Number > 0 }

func (u *UI) prAfterOf(wt core.ID) (prAfter, bool) {
	if f, ok := u.freshnessOf(wt); ok && !f.IsBase && f.State() == core.FreshMerged && f.PR != nil {
		return prAfter{merged: f.PR, base: f.Base}, true
	}
	n, ok := u.state.PRNeedAsIs(wt)
	if !ok {
		return prAfter{}, false
	}
	p := prAfter{need: n}
	if _, open := u.state.PRNeedOf(wt); !open {
		p.answered = true
		p.sent = u.state.PRHandled[wt].Sent
	}
	return p, true
}

func (p prAfter) words() string {
	if p.merged != nil && p.base != "" {
		return fmt.Sprintf("#%d merged into %s", p.merged.Number, p.base)
	}
	if p.merged != nil {
		return fmt.Sprintf("#%d merged", p.merged.Number)
	}
	return p.need.Words()
}

func (u *UI) prAfterBar(pane core.Pane, ag core.Agent, p prAfter) slotView {
	id := "pr-after:" + string(pane.ID)
	v := slotView{strip: id, textID: id, ink: theme.Text, icon: u.icons.pr, text: p.words()}
	wt := ag.WorktreeID
	if p.merged != nil {
		v.accent, v.iconInk = theme.PRMerged, theme.PRMerged
		if p.merged.Title != "" {
			v.note = p.merged.Title
		}
		v.actions = []stripAction{{id: id + ":remove", label: "Remove Worktree…", do: func() {
			sp := u.spaceOfWorktree(wt)
			if w, ok := u.worktreeByID(wt); ok {
				u.removeWorktree(sp, w)
			}
		}}}
		return v
	}
	v.accent, v.iconInk = theme.Danger, theme.Danger
	v.note = p.need.Title
	number, title := p.need.Number, p.need.Title
	if u.pulls != nil && len(p.need.Failed) > 0 {
		if d, ok := u.pulls.PRDetail(wt, number); ok && d.PR.Number == number && d.AutoMerge != nil {
			v.text += " · auto-merge waits on it"
		}
	}
	v.actions = []stripAction{{id: id + ":show", label: "Show Pull Request", do: func() {
		u.sink.Push(core.OpenPR{WorktreeID: wt, Number: number, Title: title, As: core.TabBranch})
	}}}
	switch {
	case p.answered && p.sent:
		v.tag, v.tagID = "sent to "+ag.Name, id+":sent"
		return v
	case p.answered:
		v.tag, v.tagID = "dismissed", id+":sent"
		return v
	}
	v.actions = append(v.actions, stripAction{id: id + ":dismiss", label: "Dismiss", do: func() {
		u.sink.Push(core.HandlePR{WorktreeID: wt})
	}})
	open := u.prSendShown(wt, ag.ID)
	need := p.need
	v.actions = append(v.actions, stripAction{id: id + ":send", label: "Send to Agent…", primary: !open, do: func() {
		if u.prSendShown(wt, ag.ID) {
			u.prSendOf(wt).open = false
			return
		}
		u.openPRSend(wt, ag.ID, prSendFromNeed(need))
	}})
	return v
}

func (u *UI) prSendShown(wt, agent core.ID) bool {
	ps, ok := u.prSends[wt]
	return ok && ps.open && !ps.start && !ps.from.one && ps.agent == agent
}

func (u *UI) prSendUnder(gtx layout.Context, ag core.Agent) layout.Dimensions {
	if !u.prSendShown(ag.WorktreeID, ag.ID) {
		return layout.Dimensions{}
	}
	wt, ok := u.worktreeByID(ag.WorktreeID)
	if !ok {
		return layout.Dimensions{}
	}
	ps := u.prSendOf(wt.ID)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: theme.Pad + 4, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.prSendBody(gtx, wt, ps, true)
					})
				})
		}),
		layout.Rigid(hline(theme.Border)),
	)
}
