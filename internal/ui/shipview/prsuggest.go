package shipview

import (
	"fmt"
	"net/url"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) PrWant(wt core.Worktree) (core.PRWant, bool) {
	if u.Pulls() == nil {
		return core.PRWant{}, false
	}
	return u.Pulls().PRWant(wt.ID)
}

func (u *ShipView) prSuggestMark(gtx layout.Context, spaceName string, wt core.Worktree, m *uiview.PRMarks) layout.Dimensions {
	if _, ok := u.PrWant(wt); !ok {
		return layout.Dimensions{}
	}
	if m.Suggest.Clicked(gtx) {
		u.OpenCreatePR(wt)
	}
	id := fmt.Sprintf("pr-suggest:%s/%s", spaceName, wt.Branch)
	return u.RowMark(gtx, &m.Suggest, &m.WantTip, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Ringed(gtx, &m.Suggest, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions { return u.prSuggestFace(gtx, id, wt, &m.Suggest) })
		})
	})
}

func (u *ShipView) prSuggestFace(gtx layout.Context, id string, wt core.Worktree, click *widget.Clickable) layout.Dimensions {
	return kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions {
		m := layout.Inset{Left: 3, Right: 3, Top: 1, Bottom: 1}
		rec := op.Record(gtx.Ops)
		dims := m.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Pr, 12, theme.Accent)
				}),
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Accent, "+").Layout),
			)
		})
		call := rec.Stop()
		kit.PlainFace(gtx, dims.Size, click.Hovered(), u.Held(click, id))
		call.Add(gtx.Ops)
		if wt.PR.Draft != nil {
			r := float32(gtx.Dp(3))
			kit.LabelledBox(id+":written", func(gtx layout.Context) layout.Dimensions {
				circle(gtx, f32.Pt(float32(dims.Size.X)-r/2, r/2), r, theme.PROpen)
				return layout.Dimensions{}
			})(gtx)
		}
		return dims
	})
}

func (u *ShipView) PrWantTooltip(gtx layout.Context, w core.PRWant, written *core.PRDraft) layout.Dimensions {
	where := "On origin"
	if s := uiview.Ago(gtx.Now, w.PushedAt); s != "" {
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
		layout.Rigid(u.Area("pr-suggest-tip:"+w.Branch, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, "No pull request yet").Layout)),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where).Layout),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ahead).Layout),
	}
	hint := "Create pull request"
	if written != nil {
		lines = append(lines, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Description written by "+written.By+" "+uiview.Ago(gtx.Now, written.At)).Layout))
		hint = "Review and create pull request"
	}
	lines = append(lines, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *ShipView) prSuggestMenuItem(wt core.Worktree) (menus.MenuItem, bool) {
	if !u.State().Settings.Freshness.PRSuggest.Mark() {
		return menus.MenuItem{}, false
	}
	if wt.PR.NoSuggest {
		return menus.MenuItem{Id: "worktree-pr-suggest-on", Label: "Suggest a PR for This Branch", Action: func() {
			u.Sink().Push(core.SetPRSuggestOff{WorktreeID: wt.ID, Off: false})
		}}, true
	}
	return menus.MenuItem{Id: "worktree-pr-suggest-off", Label: "Don't Suggest a PR for This Branch", Action: func() {
		u.Sink().Push(core.SetPRSuggestOff{WorktreeID: wt.ID, Off: true})
	}}, true
}

func (u *ShipView) RunCommand(cmd core.Command) {
	switch c := cmd.(type) {
	case core.CopyText:
		u.SetPendingCopy(c.Text)
		u.WakeAt(u.Now())
		return
	case core.ShowCrashLog:
		if u.Crash().ShowLog != nil {
			u.Crash().ShowLog()
		}
		return
	case core.RestoreDraft:
		u.RestoreDraft(c.Draft)
		return
	case core.CloseUnsaved:
		u.CloseUnsaved()
		return
	case core.OpenAccountsSettings:
		u.OpenSettingsAt(uiview.PageAccounts)
		return
	case core.OpenGitLabSettings:
		u.OpenSettingsAt(uiview.PageGitLab)
		return
	case core.OpenRemEnvsSettings:
		u.OpenSettingsAt(uiview.PageRemEnvs)
		return
	case core.OpenSettingsHistory:
		u.OpenSettingsHistory(string(c.Space), c.Change)
		return
	case core.EditAccount:
		u.OpenAccountEdit(c.AccountID)
		return
	case core.TestAccountAgain:
		if acc, ok := u.State().Account(c.AccountID); ok && u.AccountsSrc() != nil {
			u.AccountsSrc().TestAccount(acc, "")
		}
		u.OpenSettingsAt(uiview.PageAccounts)
		return
	case core.OpenUsagePopup:
		u.OpenUsagePopup()
		return
	case core.OpenAgentInfo:
		if ag, ok := u.State().AgentForPane(c.PaneID); ok {
			u.Sink().Push(core.FocusAgent{ID: ag.ID})
			u.OpenAgentInfo(c.PaneID)
		}
		return
	case core.NotNow:
		return
	case core.GitHubLogin:
		u.StartLogin()
		return
	case core.OpenBudgetSheet:
		u.OpenBudgetSheet(core.BudgetOwner{Kind: core.BudgetOfAgent, ID: c.AgentID})
		return
	case core.OpenConciergeSettings:
		u.OpenSettingsOn(uiview.PageConcierge, "agents")
		return
	case core.RunKeyAction:
		u.Host.RunKeyAction(keymap.Action(c.Action))
		return
	case core.OpenNewWorktree:
		u.Host.OpenNewWorktree(c.SpaceID)
		return
	case core.OpenSandboxSettings:
		if sp, ok := u.State().Space(c.SpaceID); ok {
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox)
		}
		return
	case core.OpenUsageSettings:
		u.OpenSettingsOn(uiview.PageUsage, "rules")
		return
	case core.OpenPermissions:
		u.OpenPermissions(c)
		return
	case core.AskRemoveRemEnvServer:
		u.AskRemoveRemEnvServer(c.ID)
		return
	}
	if c, ok := cmd.(core.OpenCreatePR); ok {
		wt, found := u.WorktreeByID(c.WorktreeID)
		if !found {
			return
		}
		u.Sink().Push(core.OpenWorktree{ID: wt.ID})
		u.OpenCreatePR(wt)
		return
	}
	if c, ok := cmd.(core.AskRemoveWorktree); ok {
		if wt, found := u.WorktreeByID(c.WorktreeID); found {
			if sp, ok := u.State().SpaceOfWorktree(wt.ID); ok {
				u.RemoveWorktree(sp, wt)
				return
			}
		}
		u.Sink().Push(cmd)
		return
	}
	if c, ok := cmd.(core.ShowChanges); ok {
		if wt, found := u.WorktreeByID(c.WorktreeID); found {
			u.OpenCommitWindow(wt)
		}
		return
	}
	if c, ok := cmd.(core.SendToAgent); ok {
		wt, found := u.WorktreeByID(c.WorktreeID)
		if !found {
			return
		}
		agent := u.TargetFor(wt, "").Agent
		if _, live := u.State().Agent(agent); !live {
			ag, has := u.WorktreeAgent(wt.ID)
			if !has {
				return
			}
			agent = ag.ID
		}
		u.Sink().Push(core.QueuePrompt{AgentID: agent, Text: c.Text, At: u.Now(), Bentos: true})
		return
	}
	u.Sink().Push(cmd)
}

func (v *PullsView) layoutWantBanner(u *ShipView, gtx layout.Context, w core.PRWant) layout.Dimensions {
	pushed := "On origin"
	if s := uiview.Ago(gtx.Now, w.PushedAt); s != "" {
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
	return inset.Layout(gtx, kit.Labelled("pulls:branch-banner", func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Branch, theme.IconToolbar, theme.StatusColor(core.Working))
						}),
						kit.Hspace(theme.PadSmall),
						layout.Flexed(1, u.Label(theme.FontMonoBold, theme.TextSizeMono, theme.Text, w.Branch).Layout),
					)
				}),
				kit.Vspace(3),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, pushed).Layout),
				layout.Rigid(u.Area("pulls:branch-banner-ahead", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ahead).Layout)),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.branchRowCreate, "pulls:branch-banner-create", "Create Pull Request…", true)
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &v.branchRow, "pulls:branch-banner-review", "Review Branch")
				}),
			)
		})
		call := m.Stop()
		kit.NoticeFace(gtx, dims.Size, theme.StatusColor(core.Working))
		call.Add(gtx.Ops)
		return dims
	}))
}

func PullNewBranch(link string) (owner, repo, branch string, ok bool) {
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

func (u *ShipView) PullNewWorktree(pane core.ID, link string) (core.Worktree, bool) {
	owner, repo, branch, ok := PullNewBranch(link)
	if !ok || u.Pulls() == nil {
		return core.Worktree{}, false
	}
	sp, _, _, found := u.State().Pane(pane)
	if !found {
		return core.Worktree{}, false
	}
	for _, wt := range sp.Worktrees {
		if wt.Branch != branch {
			continue
		}
		if list, loaded := u.Pulls().PullRequests(wt.ID); loaded && list.Repo.Name != "" &&
			(!strings.EqualFold(list.Repo.Owner, owner) || !strings.EqualFold(list.Repo.Name, repo)) {
			return core.Worktree{}, false
		}
		return wt, true
	}
	return core.Worktree{}, false
}
