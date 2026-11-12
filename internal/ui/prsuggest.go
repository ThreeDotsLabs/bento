package ui

import (
	"fmt"
	"image"
	"net/url"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) prWant(wt core.Worktree) (core.PRWant, bool) {
	if u.pulls == nil {
		return core.PRWant{}, false
	}
	return u.pulls.PRWant(wt.ID)
}

func (u *UI) prSuggestMark(gtx layout.Context, spaceName string, wt core.Worktree, click *widget.Clickable) layout.Dimensions {
	if _, ok := u.prWant(wt); !ok {
		return layout.Dimensions{}
	}
	if click.Clicked(gtx) {
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
		u.openCreatePR(wt)
	}
	id := fmt.Sprintf("pr-suggest:%s/%s", spaceName, wt.Branch)
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			m := layout.Inset{Left: 3, Right: 3, Top: 1, Bottom: 1}
			dims := m.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.pr, 12, theme.Accent)
					}),
					layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Accent, "+").Layout),
				)
			})
			border := theme.BorderLight
			if click.Hovered() {
				border = theme.Accent
			}
			u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius), 1, border)
			if wt.PR.Draft != nil {
				r := float32(gtx.Dp(3))
				labelledBox(id+":written", func(gtx layout.Context) layout.Dimensions {
					circle(gtx, f32.Pt(float32(dims.Size.X)-r/2, r/2), r, theme.PROpen)
					return layout.Dimensions{}
				})(gtx)
			}
			return dims
		}))
	})
}

func (u *UI) prWantTooltip(gtx layout.Context, w core.PRWant, written *core.PRDraft) layout.Dimensions {
	where := "On origin"
	if s := ago(gtx.Now, w.PushedAt); s != "" {
		where += " since " + s
	}
	if w.By != "" {
		where += fmt.Sprintf(" (%s pushed)", w.By)
	}
	ahead := fmt.Sprintf("%d commit ahead of %s", w.Ahead, w.Base)
	if w.Ahead != 1 {
		ahead = fmt.Sprintf("%d commits ahead of %s", w.Ahead, w.Base)
	}
	if w.LastPR != nil {
		ahead = fmt.Sprintf("#%d was merged · %s", w.LastPR.Number, ahead)
	}
	lines := []layout.FlexChild{
		layout.Rigid(u.area("pr-suggest-tip:"+w.Branch, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, "No pull request yet").Layout)),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where).Layout),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ahead).Layout),
	}
	hint := "Click the mark to create one"
	if written != nil {
		lines = append(lines, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Description written by "+written.By+" "+ago(gtx.Now, written.At)).Layout))
		hint = "Click the mark to review and create"
	}
	lines = append(lines, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) prSuggestMenuItem(wt core.Worktree) (menuItem, bool) {
	if !u.state.Settings.Freshness.PRSuggest.Mark() {
		return menuItem{}, false
	}
	if wt.PR.NoSuggest {
		return menuItem{id: "worktree-pr-suggest-on", label: "Suggest a PR for This Branch", action: func() {
			u.sink.Push(core.SetPRSuggestOff{WorktreeID: wt.ID, Off: false})
		}}, true
	}
	return menuItem{id: "worktree-pr-suggest-off", label: "Don't Suggest a PR for This Branch", action: func() {
		u.sink.Push(core.SetPRSuggestOff{WorktreeID: wt.ID, Off: true})
	}}, true
}

func (u *UI) runCommand(cmd core.Command) {
	switch c := cmd.(type) {
	case core.CopyText:
		u.pendingCopy = c.Text
		u.wakeAt(u.now)
		return
	case core.ShowCrashLog:
		if u.crash.ShowLog != nil {
			u.crash.ShowLog()
		}
		return
	case core.RestoreDraft:
		u.restoreDraft(c.Draft)
		return
	case core.CloseUnsaved:
		u.closeUnsaved()
		return
	case core.OpenAccountsSettings:
		u.openSettingsAt(pageAccounts)
		return
	case core.OpenSettingsHistory:
		u.openSettingsHistory(string(c.Space), c.Change)
		return
	case core.TestAccountAgain:
		if acc, ok := u.state.Account(c.AccountID); ok && u.accountsSrc != nil {
			u.accountsSrc.TestAccount(acc, "")
		}
		u.openSettingsAt(pageAccounts)
		return
	case core.OpenUsagePopup:
		u.openUsagePopup()
		return
	case core.OpenAgentInfo:
		if ag, ok := u.state.AgentForPane(c.PaneID); ok {
			u.sink.Push(core.FocusAgent{ID: ag.ID})
			u.openAgentInfo(c.PaneID)
		}
		return
	case core.NotNow:
		return
	case core.OpenPermissions:
		u.openPermissions(c)
		return
	}
	if c, ok := cmd.(core.OpenCreatePR); ok {
		wt, found := u.worktreeByID(c.WorktreeID)
		if !found {
			return
		}
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
		u.openCreatePR(wt)
		return
	}
	if c, ok := cmd.(core.AskRemoveWorktree); ok {
		if sp, found := u.state.Space(c.SpaceID); found {
			for _, wt := range sp.Worktrees {
				if wt.Branch == c.Branch || wt.Name == c.Branch {
					u.removeWorktree(sp, wt)
					return
				}
			}
		}
		u.sink.Push(cmd)
		return
	}
	if c, ok := cmd.(core.ShowChanges); ok {
		if wt, found := u.worktreeByID(c.WorktreeID); found {
			u.openCommitWindow(wt)
		}
		return
	}
	if c, ok := cmd.(core.SendToAgent); ok {
		wt, found := u.worktreeByID(c.WorktreeID)
		if !found {
			return
		}
		agent := u.targetFor(wt, "").agent
		if _, live := u.state.Agent(agent); !live {
			ag, has := u.worktreeAgent(wt.ID)
			if !has {
				return
			}
			agent = ag.ID
		}
		u.sink.Push(core.QueuePrompt{AgentID: agent, Text: c.Text, At: u.now})
		return
	}
	u.sink.Push(cmd)
}

func (v *pullsView) layoutWantBanner(u *UI, gtx layout.Context, w core.PRWant) layout.Dimensions {
	pushed := "On origin"
	if s := ago(gtx.Now, w.PushedAt); s != "" {
		pushed = "Pushed " + s
	}
	if w.By != "" {
		pushed += " by " + w.By
	}
	ahead := fmt.Sprintf("%d commit ahead of %s · no pull request", w.Ahead, w.Base)
	if w.Ahead != 1 {
		ahead = fmt.Sprintf("%d commits ahead of %s · no pull request", w.Ahead, w.Base)
	}
	if w.LastPR != nil {
		ahead = fmt.Sprintf("#%d was merged · ", w.LastPR.Number) + ahead
	}
	inset := layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}
	return inset.Layout(gtx, labelled("pulls:branch-banner", func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.branch, theme.IconToolbar, theme.StatusColor(core.Working))
						}),
						hspace(theme.PadSmall),
						layout.Flexed(1, u.label(theme.FontMonoBold, theme.TextSizeMono, theme.Text, w.Branch).Layout),
					)
				}),
				vspace(3),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, pushed).Layout),
				layout.Rigid(u.area("pulls:branch-banner-ahead", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ahead).Layout)),
				vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &v.branchRowCreate, "pulls:branch-banner-create", "Create Pull Request…", true)
				}),
				vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &v.branchRow, "pulls:branch-banner-review", "Review Branch")
				}),
			)
		})
		call := m.Stop()
		rect := image.Rectangle{Max: dims.Size}
		fillRoundRectAt(gtx, rect, theme.SurfaceRaised, gtx.Dp(6))
		u.strokes.rrect(gtx, rect, gtx.Dp(6), 1, theme.StatusColor(core.Working))
		call.Add(gtx.Ops)
		return dims
	}))
}

func pullNewBranch(link string) (owner, repo, branch string, ok bool) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", "", "", false
	}
	parts := strings.SplitN(strings.Trim(u.Path, "/"), "/", 5)
	if len(parts) < 5 || parts[2] != "pull" || parts[3] != "new" || parts[4] == "" {
		return "", "", "", false
	}
	branch, err = url.PathUnescape(parts[4])
	if err != nil {
		return "", "", "", false
	}
	return parts[0], parts[1], branch, true
}

func (u *UI) pullNewWorktree(pane core.ID, link string) (core.Worktree, bool) {
	owner, repo, branch, ok := pullNewBranch(link)
	if !ok || u.pulls == nil {
		return core.Worktree{}, false
	}
	sp, _, _, found := u.state.Pane(pane)
	if !found {
		return core.Worktree{}, false
	}
	for _, wt := range sp.Worktrees {
		if wt.Branch != branch {
			continue
		}
		if list, loaded := u.pulls.PullRequests(wt.ID); loaded && list.Repo.Name != "" &&
			(!strings.EqualFold(list.Repo.Owner, owner) || !strings.EqualFold(list.Repo.Name, repo)) {
			return core.Worktree{}, false
		}
		return wt, true
	}
	return core.Worktree{}, false
}
