package shipview

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) HostSite(wt core.ID) string {
	if _, folder := u.ActiveNoGit(); u.Pulls() == nil || folder {
		return uiview.GitHubSite
	}
	st := u.hostStateOf(wt)
	switch {
	case st.Kind == forge.KindGitLab:
		return uiview.GitLabSite
	case st.Kind == forge.KindGitHubEnterprise:
		return uiview.GitHubSite
	case unreadable(st):
		return ""
	}
	if w := u.WordsOf(wt); w.Site == uiview.GitLabSite {
		return uiview.GitLabSite
	}
	return uiview.GitHubSite
}

func (u *ShipView) HostTitle(wt core.ID) string {
	if s := u.HostSite(wt); s != "" {
		return s
	}
	return u.WordsOf(wt).PRsTitle
}

func (v *PullsView) Layout(u *ShipView) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.Frame++
		uiview.SweepRowStates(v.states, v.Frame)
		v.accountMenu.Area.Activation = pointer.ButtonPrimary
		wt, hasWT := u.DockWorktree()
		if v.refresh.Clicked(gtx) && hasWT {
			u.ShareClick(keymap.RefreshPulls)
			u.refreshLists(wt.ID)
		}
		if v.retry.Clicked(gtx) && hasWT {
			u.refreshLists(wt.ID)
		}
		if v.loginBtn.Clicked(gtx) {
			if hasWT {
				u.StartSignIn(wt.ID)
			} else {
				u.StartLogin()
			}
		}
		var w forge.Words
		var auth forge.AuthState
		var wtID core.ID
		if hasWT {
			wtID = wt.ID
		}
		w, auth = u.WordsOf(wtID), u.HostAuthOf(wtID)
		var list forge.PRList
		listOK := false
		var branchPR forge.PR
		hasBranchPR := false
		if u.Pulls() != nil && hasWT && auth.LoggedIn {
			list, listOK = u.Pulls().PullRequests(wt.ID)
			branchPR, hasBranchPR = u.Pulls().PRForBranch(wt.ID)
		}
		tab := wt.PR.Shows()
		if hasWT {
			v.handleLists(u, gtx, wt)
		}
		var current forge.PR
		if hasWT && tab == core.TabPR && u.Pulls() != nil {
			for _, pr := range list.PRs {
				if pr.Number == wt.PR.Number {
					current = pr
				}
			}
			if current.Number == 0 {
				if d, ok := u.Pulls().PRDetail(wt.ID, wt.PR.Number); ok {
					current = d.PR
				}
			}
		}
		if v.web.Clicked(gtx) && u.Pulls() != nil {
			u.ShareClick(keymap.OpenOnGitHub)
			switch {
			case tab == core.TabPR && current.URL != "":
				u.Pulls().OpenURL(current.URL)
			case list.Repo.Name != "":
				u.Pulls().OpenURL(list.Repo.URL() + "/pulls")
			}
		}
		if v.authorise.Clicked(gtx) && u.Pulls() != nil {
			u.Pulls().OpenURL(list.SSOURL)
		}
		tools := v
		if hasWT && tab == core.TabPR && wt.PR.Commit != "" {
			tools = &u.PrCommit.Tree
		}
		tools.handleTreeTools(u, gtx)
		inPR := hasWT && tab == core.TabPR
		toolbar := func(gtx layout.Context) layout.Dimensions {
			var children []layout.FlexChild
			if inPR {
				children = append(children, tools.treeTools(u)...)
			}
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "pulls:refresh", "", keymap.RefreshPulls, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.RefreshButton(gtx, u.For(&v.refresh, keymap.RefreshPulls), "pulls:refresh", listOK && list.Loading)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.newIssueButton(u, gtx, wt, hasWT)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if v.runWorkflow.Clicked(gtx) && hasWT {
						u.ShareClick(keymap.RunWorkflow)
						u.OpenRunWorkflow(wt, "", "")
					}
					return u.ActionTip(gtx, "pulls:run-workflow", "", keymap.RunWorkflow, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, u.For(&v.runWorkflow, keymap.RunWorkflow), "pulls:run-workflow", u.Icons().Play, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "pulls:open-on-github", openOnTitle(w), keymap.OpenOnGitHub, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, u.For(&v.web, keymap.OpenOnGitHub), "pulls:open-on-github", u.Icons().OpenExternal, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.accountButton(u, gtx, wt, hasWT, w, auth)
				}),
			)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}
		title := u.HostTitle(wtID)
		if sp, ok := u.ActiveNoGit(); ok && hasWT {
			return u.ToolWindow(gtx, title, v.Area(), toolbar, func(gtx layout.Context) layout.Dimensions {
				return u.NoGitWindow(gtx, "pulls:no-git", sp)
			})
		}
		return u.ToolWindow(gtx, title, v.Area(), toolbar, func(gtx layout.Context) layout.Dimensions {
			switch {
			case u.Pulls() == nil:
				return u.EmptyHint(gtx, "Code host is not connected.")
			case !hasWT:
				return u.EmptyHint(gtx, "Open a worktree to see its pull requests.")
			}
			if tab == core.TabPR && wt.PR.Commit != "" {
				return v.layoutWindowCommit(u, gtx, wt, core.SidePR)
			}
			if tab == core.TabPR {
				u.PrCommit.SeenList(wt.ID, core.SidePR)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.backRow(u, gtx, wt, w) }),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						src := uiview.FileSource{Number: wt.PR.Number, Carry: hasBranchPR && branchPR.Number == wt.PR.Number}
						return v.layoutDetail(u, gtx, wt, current, src)
					}),
				)
			}
			content := func(gtx layout.Context) layout.Dimensions {
				if tab == core.TabIssues {
					return v.layoutIssues(u, gtx, wt, auth, list)
				}
				return v.layoutListTab(u, gtx, wt, auth, list, listOK, branchPR, hasBranchPR)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.listsSwitch(u, gtx, wt, w, tab, list, listOK)
				}),
				layout.Flexed(1, content),
			)
		})
	}
}

func (u *ShipView) refreshLists(wt core.ID) {
	u.Sink().Push(core.RefreshPRs{WorktreeID: wt})
	if u.Pulls() != nil {
		u.Pulls().RefreshIssues(wt)
	}
}

const listErrorLines = 6

func (u *ShipView) listError(id, msg string) layout.Widget {
	return u.Area(id, u.Said(theme.TextSizeSmall, theme.Danger, msg, id+"-said", listErrorLines))
}

func (v *PullsView) retryButton(u *ShipView, reading bool, load kit.Load) layout.Widget {
	if !reading {
		load = kit.Load{}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.UnderLoad(gtx, "pulls:retry-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return u.BusyButton(gtx, &v.retry, "pulls:retry", "Retry", true, reading)
			})
		})
	}
}

func (v *PullsView) accountButton(u *ShipView, gtx layout.Context, wt core.Worktree, hasWT bool, w forge.Words, auth forge.AuthState) layout.Dimensions {
	items := []menus.MenuItem{{Id: "github-login", Label: core.GitHubSignInLabel, Action: u.StartLogin}}
	if hasWT && unreadable(u.hostStateOf(wt.ID)) {
		items = u.hostAccountOff()
	} else if !uiview.OnGitHub(w) {
		items = u.hostAccountItems(wt.ID, auth)
	} else if auth.LoggedIn {
		label := "Signed in"
		if auth.Login != "" {
			label = "Signed in as " + auth.Login
		}
		if auth.Source != "" {
			label += " (" + string(auth.Source) + ")"
		}
		items = []menus.MenuItem{
			{Id: "github-account", Label: label, Disabled: true},
			menus.Separator(),
			{Id: "github-logout", Label: "Sign Out", Action: func() { u.Sink().Push(core.GitHubLogout{}) }},
		}
	}
	return v.accountMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &v.login, "pulls:account", u.Icons().Account, false, 22)
	}, items)
}

func (v *PullsView) handleLists(u *ShipView, gtx layout.Context, wt core.Worktree) {
	if v.tabList.Clicked(gtx) {
		u.Sink().Push(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabList})
		u.SetFocusArea(v.Area())
	}
	if v.Issues.tab.Clicked(gtx) {
		u.Sink().Push(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabIssues})
		u.SetFocusArea(v.Area())
	}
	if v.back.Clicked(gtx) {
		u.Sink().Push(core.LeavePR{WorktreeID: wt.ID})
		u.SetFocusArea(v.Area())
	}
}

func (v *PullsView) backRow(u *ShipView, gtx layout.Context, wt core.Worktree, w forge.Words) layout.Dimensions {
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.BackLink(gtx, &v.back, "pulls:back", uiview.UpperFirst(w.PRs), u.Icons().NavBack)
	})
}

func (v *PullsView) listsSwitch(u *ShipView, gtx layout.Context, wt core.Worktree, w forge.Words, tab core.PRWindowTab, list forge.PRList, listOK bool) layout.Dimensions {
	prs := kit.Segment{Click: &v.tabList, ID: "pulls:tab-list", On: tab == core.TabList, Name: uiview.UpperFirst(w.PRs)}
	if listOK && !list.Unread() {
		n := len(list.PRs)
		prs.Count = uiview.Itoa(n)
		prs.CountSays = kit.Plural(n, w.PR, w.PRs) + " open in " + list.Repo.Owner + "/" + list.Repo.Name
	}
	issues := kit.Segment{Click: &v.Issues.tab, ID: "pulls:tab-issues", On: tab == core.TabIssues, Name: "Issues"}
	var il forge.IssueList
	state := "not signed in to " + w.Site
	if u.Pulls() != nil {
		il, state = u.Pulls().Issues(wt.ID, forge.IssuesOpen)
	}
	issues.Why = issuesTabWhy(il, state, list.Repo, w)
	if state == "" && issues.Why == "" {
		issues.Count = uiview.Itoa(il.Total)
		issues.CountSays = kit.Plural(il.Total, "issue is", "issues are") + " open in " + list.Repo.String()
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.SegmentedAcross(gtx, kit.ControlRegular, prs, issues)
	})
}
