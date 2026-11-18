package ui

import (
	"maps"
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) startNeedsFill(card core.ApprovalCard, row core.ApprovalItem) {
	sp, ok := u.state.Space(core.ID(row.Param(core.ParamPRNeedsIn)))
	if !ok || card.Caller != core.CallerStart || len(sp.Worktrees) == 0 || u.pulls == nil {
		return
	}
	wt := sp.Worktrees[0]
	n, _ := strconv.Atoi(row.Param("pull_request"))
	s := u.StartState(card.ID)
	if s.Needs == nil {
		s.Needs = &uiview.PrSend{}
	}
	ps := s.Needs
	ps.Point(u.startNeedFrom(sp, wt, n))
	u.PrSendFill(wt.ID, ps)
	text := ps.Ed.Text()
	if card.Open() && text != row.Param(core.ParamPRNeeds) && text != s.NeedsSent {
		s.NeedsSent = text
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.ParamPRNeeds, Value: text})
	}
}

func (u *UI) startNeedFrom(sp core.Space, wt core.Worktree, n int) uiview.PrSendFrom {
	list, _ := u.pulls.PullRequests(wt.ID)
	for _, pr := range list.PRs {
		if pr.Number != n {
			continue
		}
		w := core.PRWait{Number: n, Title: pr.Title}
		w.Failed, w.ChecksUnread = pr.WaitFailed()
		w.Weak = pr.WaitWeak()
		need, _ := u.state.PRNeedOfKey(core.PRKey{SpaceID: sp.ID, Number: n}, w)
		return uiview.PrSendFromNeed(need)
	}
	return uiview.PrSendFrom{Number: n}
}

func (u *UI) startNeedsOf(card core.ApprovalCard, row core.ApprovalItem) (*uiview.PrSend, core.Worktree, bool) {
	if row.Param(core.ParamPRNeedsIn) == "" || card.Caller != core.CallerStart {
		return nil, core.Worktree{}, false
	}
	s, ok := u.startSheets[card.ID]
	if !ok || s.Needs == nil || !s.Needs.Made {
		return nil, core.Worktree{}, false
	}
	sp, ok := u.state.Space(core.ID(row.Param(core.ParamPRNeedsIn)))
	if !ok || len(sp.Worktrees) == 0 {
		return nil, core.Worktree{}, false
	}
	return s.Needs, sp.Worktrees[0], true
}

func (u *UI) startNeedsParams(card core.ApprovalCard, row core.ApprovalItem) map[string]string {
	ps, _, ok := u.startNeedsOf(card, row)
	if !ok {
		return row.Params
	}
	p := maps.Clone(row.Params)
	p[core.ParamPRNeeds] = ps.Ed.Text()
	return p
}

func (u *UI) startNeedsTicks(card core.ApprovalCard, row core.ApprovalItem) layout.Widget {
	ps, _, ok := u.startNeedsOf(card, row)
	if !ok || len(ps.Items) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		for i := range ps.Items {
			it := ps.Items[i]
			ink := theme.Text
			if !it.On {
				ink = theme.TextDim
			}
			name := func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, it.Label)
				l.MaxLines = 1
				return kit.LabelledBox("pr-send:item:"+it.Key, l.Layout)(gtx)
			}
			if i > 0 {
				rows = append(rows, kit.Vspace(2))
			}
			rows = append(rows, layout.Rigid(u.PrSendHead(ps, i, nil, name, true)))
		}
		return u.Area("start-needs", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	}
}

func startNeedsHint(card core.ApprovalCard, row core.ApprovalItem) string {
	agent := uiview.StartAgentName(card, row)
	if strings.TrimSpace(row.Param(core.ParamPRNeeds)) != "" || row.Param(core.ParamPRNeedsIn) != "" {
		return "Leave it empty: " + agent + " gets what #" + row.Param("pull_request") + " needs and decides"
	}
	return "Leave it empty: " + agent + " gets the issue and decides"
}
