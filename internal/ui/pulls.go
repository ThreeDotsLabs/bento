package ui

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"sort"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type PullSource interface {
	GitHubAuth() github.AuthState
	CancelLogin()
	PullRequests(worktreeID core.ID) (github.PRList, bool)
	MergedPRs(worktreeID core.ID) (prs []github.PR, err string, loaded bool)
	PRForBranch(worktreeID core.ID) (github.PR, bool)
	PRDetail(worktreeID core.ID, number int) (github.Detail, bool)
	PRDetailError(worktreeID core.ID, number int) string
	PRDetailRead(worktreeID core.ID, number int) github.DetailRead
	PRChanges(worktreeID core.ID, number int) (gitdiff.Changes, bool)
	PRDiff(worktreeID core.ID, number int, path string) (gitdiff.FileDiff, bool)
	PRInsights(worktreeID core.ID, number int) (review.Insights, bool)
	CreatePRDefaults(worktreeID core.ID) (github.CreatePRInfo, bool)
	PRWant(worktreeID core.ID) (core.PRWant, bool)
	Attachments(worktreeID core.ID, paths []string) ([]github.AttachmentFile, bool)
	CreatePRSteps(worktreeID core.ID) []core.ProgressStep
	CreatePRStoppable(worktreeID core.ID) bool
	OpenURL(url string)
}

func (u *UI) SetPullSource(s PullSource) { u.pulls = s }

type prFilter int

const (
	prFilterAll prFilter = iota
	prFilterMine
	prFilterReview
	prFilterMerged
)

type prRowState struct {
	links hoverLinks
	click widget.Clickable
	eye   widget.Clickable
	menu  menu
	tip   tooltip
	seen  int
}

type prFileRow struct {
	path          string
	file          gitdiff.File
	score         review.Score
	mark          core.MarkState
	threads, open int
	autoReviewed  bool
}

type prTreeRow struct {
	kind                       changeRowKind
	id                         string
	label                      string
	depth                      int
	file                       prFileRow
	tier                       review.Tier
	isTier                     bool
	count                      int
	folded                     bool
	dir                        string
	files                      []prFileRow
	added, deleted             int
	noReview                   bool
	reason                     review.Rule
	madeOf                     string
	copiesOf                   string
	copyRow                    bool
	flat                       bool
	dim                        bool
	tag                        string
	tagAccent                  bool
	openKey                    string
	hiddenHead, hiddenReviewed bool
	countText                  string
	hiddenUnder                int
}

type pullsView struct {
	list     widget.List
	states   map[string]*prRowState
	frame    int
	contents map[string]string
	rows     []prTreeRow
	folds    map[string]bool

	filter                                    prFilter
	all, mine, reviewReq, merged              widget.Clickable
	search                                    widget.Editor
	refresh, web, login                       widget.Clickable
	accountMenu                               menu
	sortPath, sortImportance                  widget.Clickable
	tree                                      widget.Clickable
	identicalUp                               bool
	reveal                                    string
	hide                                      hideChips
	authorise, loginBtn                       widget.Clickable
	submit, conversation, filesTab, titleLink widget.Clickable
	hist                                      historyView
	scope                                     scopeCombo
	files                                     []prFileRow
	insights                                  review.Insights
	src                                       fileSource
	reviewed, folded, total                   int

	tabList, tabBranch, tabOther, tabOtherClose widget.Clickable
	createPR, reviewBranch, closeReview         widget.Clickable
	openMerged                                  widget.Clickable
	allPRs, loginLink, seeCommit                widget.Clickable
	branchRow, branchRowCreate                  widget.Clickable
	base                                        combo
	baseFrom                                    []string
	baseFor                                     string
	baseHadFocus                                bool
	opened                                      map[core.ID]int
	sel                                         treeSelection
	treeFrame                                   int
	inPlace                                     bool
	plan                                        foldPlan
	byPath                                      map[string]prFileRow
	marks                                       treeMarks
	guard                                       hideGuard
	fileFilter                                  *treeFilter
	shown, shownOf                              int
	hidden, hiddenMatch                         hiddenFiles
	hideOf                                      hiddenFiles
	hid                                         [hideKinds][]prFileRow
	hiddenPaths                                 map[string]bool
	under                                       hiddenUnder
	searchBtn                                   widget.Clickable
	filesFrame, listFrame                       int
}

func (v *pullsView) state(id string) *prRowState {
	if v.states == nil {
		v.states = map[string]*prRowState{}
	}
	s, ok := v.states[id]
	if !ok {
		s = &prRowState{}
		v.states[id] = s
	}
	s.seen = v.frame
	return s
}

func prColour(pr github.PR) color.NRGBA {
	switch {
	case pr.State == "MERGED":
		return theme.PRMerged
	case pr.State == "CLOSED":
		return theme.PRClosed
	case pr.Draft:
		return theme.PRDraft
	}
	return theme.PROpen
}

func prStateWord(pr github.PR) string {
	switch {
	case pr.State == "MERGED":
		return "merged"
	case pr.State == "CLOSED":
		return "closed"
	case pr.Draft:
		return "draft"
	}
	return "open"
}

func (u *UI) checksGlyph(state string) (*widget.Icon, color.NRGBA) {
	switch state {
	case "SUCCESS":
		return u.icons.checkOK, theme.PROpen
	case "FAILURE", "ERROR", "BLOCKING":
		return u.icons.checkFail, theme.PRClosed
	case "WEAK", "CANCELLED":
		return u.icons.checkFail, theme.CheckWeak
	case "PENDING", "EXPECTED":
		return u.icons.checkPending, theme.CheckPending
	}
	return nil, color.NRGBA{}
}

func checksLevel(pr github.PR) string {
	s := pr.ChecksSummary
	if pr.Checks == "" || !s.Known {
		return pr.Checks
	}
	switch {
	case s.Blocking():
		return "BLOCKING"
	case s.Weak():
		return "WEAK"
	case s.Pending > 0:
		return "PENDING"
	}
	return "SUCCESS"
}

func checksSummary(s github.ChecksSummary) string {
	rest := s.Other + s.Cancelled
	switch {
	case s.Required > 0 && rest > 0:
		return fmt.Sprintf("%s failing, %d other", plural(s.Required, "required check", "required checks"), rest)
	case s.Required > 0:
		return plural(s.Required, "required check", "required checks") + " failing"
	case s.Unprotected && s.Other > 0:
		return plural(rest, "check", "checks") + " failing"
	case s.Other > 0:
		return plural(rest, "check", "checks") + " failing, none required"
	case s.Cancelled > 0:
		return plural(s.Cancelled, "check", "checks") + " cancelled"
	case s.Pending > 0:
		return plural(s.Pending, "check", "checks") + " in progress"
	}
	return "All checks have passed"
}

func checksText(pr github.PR) string {
	s := pr.ChecksSummary
	if !s.Known && s.Unread != "" {
		return strings.ToLower(pr.Checks) + "; which block the merge is unknown (" + s.Unread + ")"
	}
	if !s.Known {
		return strings.ToLower(pr.Checks)
	}
	if s.Failed() == 0 && s.Pending == 0 {
		return "passing"
	}
	return checksSummary(s)
}

func (v *pullsView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.frame++
		sweepRowStates(v.states, v.frame)
		v.accountMenu.area.Activation = pointer.ButtonPrimary
		wt, hasWT := u.dockWorktree()
		if v.refresh.Clicked(gtx) && hasWT {
			u.sink.Push(core.RefreshPRs{WorktreeID: wt.ID})
		}
		if v.loginBtn.Clicked(gtx) {
			u.startLogin()
		}
		var auth github.AuthState
		if u.pulls != nil {
			auth = u.pulls.GitHubAuth()
		}
		var list github.PRList
		listOK := false
		var branchPR github.PR
		hasBranchPR := false
		if u.pulls != nil && hasWT && auth.LoggedIn {
			list, listOK = u.pulls.PullRequests(wt.ID)
			branchPR, hasBranchPR = u.pulls.PRForBranch(wt.ID)
		}
		var info gitdiff.BranchInfo
		infoOK := false
		if hasWT && u.branches != nil {
			info, infoOK = u.branches.BranchInfo(wt.ID)
		}
		tab := v.activeTab(wt, hasBranchPR, info, infoOK)
		if hasWT {
			v.handleTabs(u, gtx, wt, tab, branchPR, hasBranchPR)
		}
		var current github.PR
		if hasWT && wt.PR.Number > 0 && u.pulls != nil {
			for _, pr := range list.PRs {
				if pr.Number == wt.PR.Number {
					current = pr
				}
			}
			if current.Number == 0 {
				if d, ok := u.pulls.PRDetail(wt.ID, wt.PR.Number); ok {
					current = d.PR
				}
			}
		}
		if v.web.Clicked(gtx) && u.pulls != nil {
			switch {
			case tab != core.TabList && current.URL != "":
				u.pulls.OpenURL(current.URL)
			case list.Repo.Name != "":
				u.pulls.OpenURL(list.Repo.URL() + "/pulls")
			}
		}
		if v.authorise.Clicked(gtx) && u.pulls != nil {
			u.pulls.OpenURL(list.SSOURL)
		}
		if v.searchBtn.Clicked(gtx) && v.fileFilter != nil {
			u.focusArea, u.lastToolWindow = areaPulls, twPulls
			v.fileFilter.show()
		}
		toolbar := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if v.filesFrame < v.frame-1 || v.fileFilter == nil {
						return layout.Dimensions{}
					}
					return u.actionTip(gtx, "pulls:filter", "Filter Files", keymap.FilterFiles, tipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.searchBtn, "pulls:filter", u.icons.search, v.fileFilter.open, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "pulls:refresh", "", keymap.RefreshPulls, tipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.refreshButton(gtx, &v.refresh, "pulls:refresh", listOK && list.Loading)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "pulls:open-on-github", "", keymap.OpenOnGitHub, tipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.web, "pulls:open-on-github", u.icons.openExternal, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					items := []menuItem{{id: "github-login", label: core.GitHubSignInLabel, action: u.startLogin}}
					if auth.LoggedIn {
						label := "Signed in"
						if auth.Login != "" {
							label = "Signed in as " + auth.Login
						}
						if auth.Source != "" {
							label += " (" + string(auth.Source) + ")"
						}
						items = []menuItem{
							{id: "github-account", label: label, disabled: true},
							separator(),
							{id: "github-logout", label: "Sign Out", action: func() { u.sink.Push(core.GitHubLogout{}) }},
						}
					}
					return v.accountMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.login, "pulls:account", u.icons.account, false, 22)
					}, items)
				}),
			)
		}
		if sp, ok := u.activeNoGit(); ok && hasWT {
			return u.toolWindow(gtx, "Pull Requests", areaPulls, toolbar, func(gtx layout.Context) layout.Dimensions {
				return u.noGitWindow(gtx, "pulls:no-git", sp)
			})
		}
		return u.toolWindow(gtx, "Pull Requests", areaPulls, toolbar, func(gtx layout.Context) layout.Dimensions {
			switch {
			case u.pulls == nil && u.branches == nil:
				return u.emptyHint(gtx, "GitHub is not connected.")
			case !hasWT:
				return u.emptyHint(gtx, "Open a worktree to see its pull requests.")
			}
			content := func(gtx layout.Context) layout.Dimensions {
				switch tab {
				case core.TabList:
					return v.layoutListTab(u, gtx, wt, auth, list, listOK, branchPR, hasBranchPR, info, infoOK)
				case core.TabPR:
					if wt.PR.Number == 0 || wt.PR.Number != wt.PR.Other {
						return u.loadingHint(gtx, "Opening the pull request…")
					}
					return v.layoutDetail(u, gtx, wt, current, fileSource{number: wt.PR.Number})
				}
				if hasBranchPR {
					if wt.PR.Number != branchPR.Number {
						return u.loadingHint(gtx, "Opening the pull request…")
					}
					return v.layoutDetail(u, gtx, wt, branchPR, fileSource{number: branchPR.Number, carry: true})
				}
				return v.layoutBranch(u, gtx, wt, auth)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.tabRow(u, gtx, wt, tab, list, listOK, branchPR, hasBranchPR)
				}),
				layout.Flexed(1, content),
			)
		})
	}
}

func (v *pullsView) activeTab(wt core.Worktree, hasBranchPR bool, info gitdiff.BranchInfo, infoOK bool) core.PRWindowTab {
	switch wt.PR.Tab {
	case core.TabList:
		return core.TabList
	case core.TabPR:
		if wt.PR.Other > 0 {
			return core.TabPR
		}
		return core.TabBranch
	case core.TabBranch:
		return core.TabBranch
	}
	if !hasBranchPR && infoOK && info.IsBase {
		return core.TabList
	}
	return core.TabBranch
}

func (v *pullsView) handleTabs(u *UI, gtx layout.Context, wt core.Worktree, tab core.PRWindowTab, branchPR github.PR, hasBranchPR bool) {
	if v.tabList.Clicked(gtx) {
		u.sink.Push(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabList})
		u.focusArea = areaPulls
	}
	if v.tabBranch.Clicked(gtx) {
		u.sink.Push(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabBranch})
		u.focusArea = areaPulls
	}
	closed := v.tabOtherClose.Clicked(gtx)
	if v.tabOther.Clicked(gtx) && wt.PR.Other > 0 && !closed {
		u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: wt.PR.Other, As: core.TabPR, Quiet: true})
		u.focusArea = areaPulls
	}
	if closed {
		u.sink.Push(core.ClosePRTab{WorktreeID: wt.ID})
	}
	if v.opened == nil {
		v.opened = map[core.ID]int{}
	}
	switch {
	case tab != core.TabBranch || !hasBranchPR:
		delete(v.opened, wt.ID)
	case wt.PR.Number == branchPR.Number:
		v.opened[wt.ID] = branchPR.Number
	case v.opened[wt.ID] != branchPR.Number:
		v.opened[wt.ID] = branchPR.Number
		u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: branchPR.Number, Title: branchPR.Title, As: core.TabBranch, Quiet: true})
	}
}

func (v *pullsView) tabRow(u *UI, gtx layout.Context, wt core.Worktree, tab core.PRWindowTab, list github.PRList, listOK bool, branchPR github.PR, hasBranchPR bool) layout.Dimensions {
	item := func(c *widget.Clickable, id string, on bool, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, content)
				call := m.Stop()
				if c.Hovered() && !on {
					fillRectAt(gtx, image.Rect(0, 0, dims.Size.X, dims.Size.Y), theme.Hover)
				}
				call.Add(gtx.Ops)
				if on {
					fillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X, dims.Size.Y), theme.Accent)
				}
				return dims
			}))
		})
	}
	text := func(s string, on bool) layout.Widget {
		f, c := theme.FontUI, theme.TextDim
		if on {
			f, c = theme.FontUIBold, theme.Text
		}
		return u.label(f, theme.TextSizeNote, c, s).Layout
	}
	children := []layout.FlexChild{
		item(&v.tabList, "pulls:tab-list", tab == core.TabList, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(text("All pull requests", tab == core.TabList)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !listOK {
						return layout.Dimensions{}
					}
					n := len(list.PRs)
					sentence := plural(n, "pull request", "pull requests") + " open in " + list.Repo.Owner + "/" + list.Repo.Name
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.textTip(gtx, "pulls:tab-list:count", sentence, u.area("pulls:tab-list:count", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, itoa(n)).Layout))
					})
				}),
			)
		}),
		item(&v.tabBranch, "pulls:tab-branch", tab == core.TabBranch, func(gtx layout.Context) layout.Dimensions {
			on := tab == core.TabBranch
			if hasBranchPR {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.pr, 13, prColour(branchPR))
					}),
					hspace(3),
					layout.Rigid(text(fmt.Sprintf("#%d", branchPR.Number), on)),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.branch, 13, theme.TextDim)
				}),
				hspace(3),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					f, c := theme.FontMono, theme.TextDim
					if on {
						c = theme.Text
					}
					return u.label(f, theme.TextSizeNote, c, truncate(wt.Branch, 24)).Layout(gtx)
				}),
			)
		}),
	}
	if other := wt.PR.Other; other > 0 && (!hasBranchPR || other != branchPR.Number) {
		children = append(children, item(&v.tabOther, "pulls:tab-other", tab == core.TabPR, func(gtx layout.Context) layout.Dimensions {
			var pr github.PR
			for _, p := range list.PRs {
				if p.Number == other {
					pr = p
				}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.pr, 13, prColour(pr))
				}),
				hspace(3),
				layout.Rigid(text(fmt.Sprintf("#%d", other), tab == core.TabPR)),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.tabOtherClose.Layout(gtx, labelled("pulls:tab-other-close", func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.close, 12, theme.TextFaint)
					}))
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		}),
		layout.Rigid(hline(theme.Border)),
	)
}

func (v *pullsView) layoutListTab(u *UI, gtx layout.Context, wt core.Worktree, auth github.AuthState, list github.PRList, listOK bool, branchPR github.PR, hasBranchPR bool, info gitdiff.BranchInfo, infoOK bool) layout.Dimensions {
	v.listFrame = v.frame
	switch {
	case u.pulls == nil:
		return u.emptyHint(gtx, "GitHub is not connected.")
	case !auth.Checked:
		return u.loadingHint(gtx, "Checking the GitHub sign-in…")
	case !auth.LoggedIn:
		return v.layoutLogin(u, gtx, auth)
	case !listOK:
		return u.loadingHint(gtx, "Reading pull requests…")
	}
	banner := func(gtx layout.Context) layout.Dimensions {
		if list.Err == "" {
			return layout.Dimensions{}
		}
		return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					msg := list.Err
					if list.SAML {
						msg = "The organization's single sign-on blocks this token."
					}
					return u.area("pulls:error", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, msg).Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !list.SAML || list.SSOURL == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &v.authorise, "pulls:authorise", "Authorise on GitHub ↗")
					})
				}),
			)
		})
	}
	showBranch := !(infoOK && info.IsBase) || hasBranchPR
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(banner),
		layout.Rigid(v.filters(u, list)),
		layout.Rigid(hline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return v.layoutList(u, gtx, wt, list, showBranch, branchPR, hasBranchPR)
		}),
	)
}

func (u *UI) startLogin() {
	u.sink.Push(core.GitHubLogin{})
	u.openLoginDialog()
}

func (v *pullsView) layoutLogin(u *UI, gtx layout.Context, auth github.AuthState) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Pull requests need your GitHub account")
					l.MaxLines, l.Alignment = 0, text.Middle
					return u.area("pulls:signed-out", l.Layout)(gtx)
				}),
				vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &v.loginBtn, "btn:github-login", core.GitHubSignInLabel, true)
				}),
				vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if auth.Err == "" {
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "gh's sign-in is used when it has one.").Layout(gtx)
					}
					return u.area("github-login:error", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, auth.Err).Layout)(gtx)
				}),
			)
		})
	})
}

func (v *pullsView) filters(u *UI, list github.PRList) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if v.all.Clicked(gtx) {
			v.filter = prFilterAll
		}
		if v.mine.Clicked(gtx) {
			v.filter = prFilterMine
		}
		if v.reviewReq.Clicked(gtx) {
			v.filter = prFilterReview
		}
		if v.merged.Clicked(gtx) {
			v.filter = prFilterMerged
		}
		v.search.SingleLine = true
		return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							n := len(list.PRs)
							return u.textTip(gtx, "pulls:filter-open", plural(n, "pull request is", "pull requests are")+" open in "+list.Repo.Owner+"/"+list.Repo.Name, func(gtx layout.Context) layout.Dimensions {
								return u.chip(gtx, &v.all, "pulls:filter-open", fmt.Sprintf("Open %d", n), v.filter == prFilterAll)
							})
						}),
						hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.chip(gtx, &v.merged, "pulls:filter-merged", "Merged", v.filter == prFilterMerged)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.chip(gtx, &v.mine, "pulls:filter-mine", "Mine", v.filter == prFilterMine)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							n := 0
							for _, pr := range list.PRs {
								if pr.ViewerReviewReq {
									n++
								}
							}
							label := "Review requested"
							if n == 0 {
								return u.chip(gtx, &v.reviewReq, "pulls:filter-review", label, v.filter == prFilterReview)
							}
							label = fmt.Sprintf("Review requested %d", n)
							return u.textTip(gtx, "pulls:filter-review", plural(n, "pull request asks", "pull requests ask")+" for your review", func(gtx layout.Context) layout.Dimensions {
								return u.chip(gtx, &v.reviewReq, "pulls:filter-review", label, v.filter == prFilterReview)
							})
						}),
					)
				}),
				vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if gtx.Source.Focused(&v.search) {
						border = theme.Accent
					}
					return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						u.textField(&v.search, areaPulls)
						es := u.editor(&v.search, "Search title, branch, author, #number")
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeSmall, theme.Text, theme.TextFaint, theme.TextSelection
						return u.area("field:pulls-search", es.Layout)(gtx)
					})
				}),
			)
		})
	}
}

func (v *pullsView) visiblePRs(u *UI, list github.PRList) (backed, others []github.PR) {
	q := strings.ToLower(strings.TrimSpace(v.search.Text()))
	branches := map[string]bool{}
	if sp, ok := u.dockSpace(); ok {
		for _, w := range sp.Worktrees {
			branches[w.Branch] = true
		}
	}
	for _, pr := range list.PRs {
		switch v.filter {
		case prFilterMine:
			if !pr.OwnedBy(list.Viewer) {
				continue
			}
		case prFilterReview:
			if !pr.ViewerReviewReq {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(fmt.Sprintf("#%d %s %s %s", pr.Number, pr.Title, pr.HeadRef, pr.Author))
			if !strings.Contains(hay, strings.TrimPrefix(q, "#")) && !strings.Contains(hay, q) {
				continue
			}
		}
		if branches[pr.HeadRef] {
			backed = append(backed, pr)
		} else {
			others = append(others, pr)
		}
	}
	return backed, others
}

type prListRow struct {
	header string
	pr     github.PR
	branch bool
}

func (v *pullsView) layoutList(u *UI, gtx layout.Context, wt core.Worktree, list github.PRList, showBranch bool, branchPR github.PR, hasBranchPR bool) layout.Dimensions {
	if v.filter == prFilterMerged {
		return v.layoutMergedList(u, gtx, wt, list.Viewer, showBranch)
	}
	backed, others := v.visiblePRs(u, list)
	var rows []prListRow
	if showBranch {
		rows = append(rows, prListRow{header: "This branch"})
		if hasBranchPR {
			rows = append(rows, prListRow{pr: branchPR})
		} else {
			rows = append(rows, prListRow{branch: true})
		}
	}
	var inWorktrees []github.PR
	for _, pr := range backed {
		if !hasBranchPR || pr.Number != branchPR.Number {
			inWorktrees = append(inWorktrees, pr)
		}
	}
	if len(inWorktrees) > 0 {
		rows = append(rows, prListRow{header: "In worktrees"})
		for _, pr := range inWorktrees {
			rows = append(rows, prListRow{pr: pr})
		}
	}
	if len(others) > 0 {
		if len(rows) > 0 {
			rows = append(rows, prListRow{header: "Other open pull requests"})
		}
		for _, pr := range others {
			rows = append(rows, prListRow{pr: pr})
		}
	}
	if len(backed)+len(others) == 0 && !showBranch {
		if len(list.PRs) == 0 {
			return u.emptyHint(gtx, "No open pull requests.")
		}
		return u.emptyHint(gtx, "No pull requests match.")
	}
	return layoutList(gtx, &v.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		switch {
		case r.header != "":
			return hbar(gtx, 22, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.header).Layout)
			})
		case r.branch:
			return v.layoutBranchRow(u, gtx, wt)
		}
		return v.layoutPRRow(u, gtx, wt, r.pr, list)
	})
}

func (v *pullsView) layoutBranchRow(u *UI, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	merged, isMerged := u.mergedPR(wt.ID)
	if isMerged {
		return v.layoutMergedRow(u, gtx, wt, mergedRowOf(merged, wt.Branch), "")
	}
	if v.branchRowCreate.Clicked(gtx) {
		if isMerged {
			u.openMergedPR(wt, merged)
		} else {
			u.openCreatePR(wt)
		}
	} else if v.branchRow.Clicked(gtx) {
		u.sink.Push(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabBranch})
		u.focusArea = areaPulls
	}
	if want, ok := u.prWant(wt); ok {
		return v.layoutWantBanner(u, gtx, want)
	}
	return u.clickRowIn(gtx, &v.branchRow, "pulls:branch-row", false, areaPulls, 30, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.branch, theme.IconToolbar, theme.TextDim)
				}),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, theme.Text, wt.Branch).Layout),
				hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if isMerged {
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.PRMerged, fmt.Sprintf("merged via #%d", merged.Number)).Layout(gtx)
					}
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "no pull request").Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if isMerged {
						return u.link(gtx, &v.branchRowCreate, "pulls:branch-row-open-merged", "Open")
					}
					return u.link(gtx, &v.branchRowCreate, "pulls:branch-row-create", "Create…")
				}),
			)
		})
	})
}

func (u *UI) worktreeFor(head string) (core.Worktree, bool) {
	sp, ok := u.dockSpace()
	if !ok {
		return core.Worktree{}, false
	}
	for _, w := range sp.Worktrees {
		if w.Branch == head {
			return w, true
		}
	}
	return core.Worktree{}, false
}

func (u *UI) openPR(active core.Worktree, pr github.PR) {
	if w, ok := u.worktreeFor(pr.HeadRef); ok {
		if w.ID != active.ID {
			u.sink.Push(core.OpenWorktree{ID: w.ID})
		}
		u.sink.Push(core.OpenPR{WorktreeID: w.ID, Number: pr.Number, Title: pr.Title, As: core.TabBranch})
		return
	}
	u.sink.Push(core.OpenPR{WorktreeID: active.ID, Number: pr.Number, Title: pr.Title, As: core.TabPR})
}

func (v *pullsView) layoutPRRow(u *UI, gtx layout.Context, wt core.Worktree, pr github.PR, list github.PRList) layout.Dimensions {
	id := fmt.Sprintf("pr:%d", pr.Number)
	st := v.state(id)
	if st.click.Clicked(gtx) {
		u.openPR(wt, pr)
		u.focusArea = areaPulls
	}
	backing, backed := u.worktreeFor(pr.HeadRef)
	items := []menuItem{
		{id: "pr-open", label: "Open", action: func() { u.openPR(wt, pr) }},
	}
	if !backed {
		items = append(items,
			menuItem{id: "pr-checkout", label: "Open in Worktree", action: func() {
				sp, _ := u.dockSpace()
				u.sink.Push(core.NewWorktree{SpaceID: sp.ID, Branch: pr.HeadRef, PullRequest: pr.Number, Repo: list.Repo.String()})
			}},
			menuItem{id: "pr-start-work", label: "Start Work on This…", action: func() { u.startWorkFrom(pr.URL) }},
		)
	}
	items = append(items,
		separator(),
		menuItem{id: "pr-open-on-github", label: "Open on GitHub", hint: u.hint(keymap.OpenOnGitHub), action: func() { u.pulls.OpenURL(pr.URL) }},
		menuItem{id: "pr-copy-url", label: "Copy URL", action: func() { u.pendingCopy = pr.URL }},
		separator(),
	)
	key := u.state.PRKeyOf(wt.ID, pr.Number)
	news, unread := u.state.NewsOf(key)
	muted := u.state.PRMuted(key)
	if muted {
		items = append(items, menuItem{id: "pr-unmute", label: "Unmute Notifications", action: func() { u.sink.Push(core.MutePR{PR: key}) }})
	} else {
		items = append(items, menuItem{id: "pr-mute", label: "Mute Notifications", action: func() { u.sink.Push(core.MutePR{PR: key, Mute: true}) }})
	}
	items = append(items, menuItem{id: "pr-read", label: "Mark as Read", disabled: !unread, action: func() { u.sink.Push(core.ReadPR{PR: key}) }})
	var status core.Status
	if backed {
		status = u.state.WorktreeStatus(backing.ID)
	}
	return st.menu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.clickRowIn(gtx, &st.click, id, false, areaPulls, 46, func(gtx layout.Context) layout.Dimensions {
			if pr.Stack != nil && pr.Stack.Size > 1 {
				fillRectAt(gtx, image.Rect(gtx.Dp(4), 0, gtx.Dp(6), gtx.Constraints.Max.Y), theme.Accent)
			}
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						icon := func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.pr, theme.IconToolbar, prColour(pr))
						}
						if !unread {
							return icon(gtx)
						}
						return layout.Stack{Alignment: layout.NE}.Layout(gtx, layout.Stacked(icon),
							layout.Stacked(u.area(fmt.Sprintf("pr-unread:%d", pr.Number), func(gtx layout.Context) layout.Dimensions { return u.prUnreadDot(gtx, key) })))
					}),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										font := theme.FontUI
										if unread {
											font = theme.FontUIBold
										}
										l := u.label(font, theme.TextSize, theme.Text, pr.Title)
										l.MaxLines = 1
										return l.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if pr.Stack == nil || pr.Stack.Size < 2 {
											return layout.Dimensions{}
										}
										s := fmt.Sprintf("%d/%d", pr.Stack.Position, pr.Stack.Size)
										words := fmt.Sprintf("%d of %d in its stack", pr.Stack.Position, pr.Stack.Size)
										return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.outlineTag(gtx, fmt.Sprintf("pr-stack:%d:%s", pr.Number, s), words, theme.Accent)
										})
									}),
									hspace(theme.PadSmall),
									layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("#%d", pr.Number)).Layout),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if unread {
									l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Accent, news.Text())
									l.MaxLines = 1
									return u.area(fmt.Sprintf("pr-news:%d", pr.Number), l.Layout)(gtx)
								}
								meta := fmt.Sprintf("%s · %s → %s · %s", pr.Author, pr.HeadRef, pr.BaseRef, ago(gtx.Now, pr.Updated))
								if pr.Draft {
									meta = "Draft · " + meta
								}
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, meta)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !muted {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.area(fmt.Sprintf("pr-muted:%d", pr.Number), func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.bellPaused, 12, theme.TextFaint)
						}))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.prSignals(gtx, pr, id)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !backed {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, u.area("pr-worktree:"+pr.HeadRef, u.dotWidget(status, false)))
					}),
				)
			})
		})
	}, items)
}

func (u *UI) prSignals(gtx layout.Context, pr github.PR, id string) layout.Dimensions {
	var children []layout.FlexChild
	level := checksLevel(pr)
	if ic, c := u.checksGlyph(level); ic != nil {
		children = append(children, layout.Rigid(u.area(id+":checks:"+strings.ToLower(level), func(gtx layout.Context) layout.Dimensions {
			return u.checksIcon(gtx, ic, theme.IconInline, c)
		})), hspace(theme.PadSmall))
	}
	switch pr.ReviewDecision {
	case "APPROVED":
		children = append(children, layout.Rigid(u.area(id+":approved", func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checked, theme.IconInline, theme.PROpen)
		})), hspace(theme.PadSmall))
	case "CHANGES_REQUESTED":
		children = append(children, layout.Rigid(u.area(id+":changes-requested", func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.comment, theme.IconInline, theme.PRClosed)
		})), hspace(theme.PadSmall))
	}
	if pr.Threads > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconCount(gtx, id+":threads", u.icons.comment, pr.Threads, theme.TextDim, plural(pr.Threads, "review thread", "review threads")+" not resolved")
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func prFileKey(number int, p string) string { return fmt.Sprintf("pr:%d:%s", number, p) }

func (v *pullsView) buildFiles(u *UI, wt core.Worktree, src fileSource, threads []github.Thread, ch gitdiff.Changes, ins review.Insights) {
	v.files = v.files[:0]
	v.src, v.insights = src, ins
	v.reviewed, v.folded, v.total = 0, 0, len(ch.Files)
	counts := map[string][2]int{}
	for _, t := range threads {
		c := counts[t.Path]
		c[0]++
		if !t.Resolved {
			c[1]++
		}
		counts[t.Path] = c
	}
	paths := make([]string, len(ch.Files))
	for i, f := range ch.Files {
		paths[i] = f.Path
	}
	v.plan = planFolds(paths, ins.Scores)
	byImportance := v.byImportance(u)
	v.fileFilter = u.pullsFilter(wt, src)
	v.filesFrame = v.frame
	v.inPlace = !byImportance || u.state.Settings.Review.KeepInPlace || v.fileFilter.active()
	v.shown, v.shownOf = 0, 0
	v.hidden, v.hiddenMatch, v.hideOf = hiddenFiles{}, hiddenFiles{}, hiddenFiles{}
	for k := range v.hid {
		v.hid[k] = v.hid[k][:0]
	}
	if v.under == nil {
		v.under, v.hiddenPaths = hiddenUnder{}, map[string]bool{}
	}
	clear(v.under)
	clear(v.hiddenPaths)
	rs := u.state.Settings.Review
	hide := u.state.Settings.PRHide()
	v.guard.begin()
	v.marks.read(wt, src)
	v.byPath = make(map[string]prFileRow, len(ch.Files))
	if v.contents == nil {
		v.contents = map[string]string{}
	}
	clear(v.contents)
	for _, f := range ch.Files {
		sc := ins.Scores[f.Path]
		content := gitdiff.ContentKey(ch.Base[f.Path], f.Blob)
		v.contents[f.Path] = content
		r := prFileRow{path: f.Path, file: f, score: sc, mark: v.marks.mark(f.Path, ins.Hashes[f.Path], content)}
		if r.mark == core.NotReviewed && autoReviewed(sc, rs) {
			r.mark, r.autoReviewed = core.Reviewed, true
		}
		switch {
		case r.autoReviewed:
			v.folded++
		case r.mark == core.Reviewed:
			v.reviewed++
		}
		r.threads, r.open = counts[f.Path][0], counts[f.Path][1]
		v.byPath[f.Path] = r
		v.hideOf.add(kindOf(r.mark, r.autoReviewed, sc))
		if k := hiddenAs(hide, r.mark, r.autoReviewed, sc, r.open); k != hideNone {
			v.guard.hid(f.Path)
			v.hidden.add(k)
			v.under.add(f.Path)
			v.hiddenPaths[f.Path] = true
			if v.fileFilter.match(f.Path) {
				if v.fileFilter.active() {
					v.hiddenMatch.add(k)
				}
				v.hid[k] = append(v.hid[k], r)
			}
			continue
		}
		v.shownOf++
		if !v.fileFilter.match(f.Path) {
			continue
		}
		v.shown++
		v.files = append(v.files, r)
	}
	if byImportance {
		sort.SliceStable(v.files, func(i, j int) bool {
			a, b := v.files[i], v.files[j]
			if ta, tb := v.tierOf(a), v.tierOf(b); ta != tb {
				return ta < tb
			}
			if (a.score.Fold != "") != (b.score.Fold != "") {
				return b.score.Fold != ""
			}
			if a.score.Points != b.score.Points {
				return a.score.Points > b.score.Points
			}
			return a.path < b.path
		})
	} else {
		sort.SliceStable(v.files, func(i, j int) bool { return v.files[i].path < v.files[j].path })
	}
	v.buildTree(byImportance, u.state.Settings.PRTree)
}

func (v *pullsView) tierOf(r prFileRow) review.Tier {
	if r.score.Tier == review.TierNoReview {
		return review.TierLow
	}
	return r.score.Tier
}

func (v *pullsView) byImportance(u *UI) bool {
	switch u.state.Settings.PRSort {
	case core.ChangesByPath:
		return false
	case core.ChangesByImportance:
		return true
	}
	return u.state.Settings.Review.GroupsByImportance(v.total)
}

func (v *pullsView) foldKey(id string) string { return v.src.id() + ":" + id }

func (v *pullsView) isOpen(key string) bool { return v.folds[v.foldKey(key)] || v.fileFilter.active() }

func (v *pullsView) isFolded(id string) bool { return v.folds[v.foldKey(id)] && !v.fileFilter.active() }

func (u *UI) pullsFilter(wt core.Worktree, src fileSource) *treeFilter {
	return u.treeFilterFor("pulls:" + string(wt.ID) + ":" + src.id())
}

func (v *pullsView) buildTree(byImportance, nested bool) {
	v.rows = v.rows[:0]
	ordered := make([]prFileRow, 0, len(v.files))
	visible := v.files
	if !v.inPlace {
		visible = nil
		for _, f := range v.files {
			if !v.plan.out[f.path] {
				visible = append(visible, f)
			}
		}
	}
	var addNested func(files []prFileRow, dir string, depth int, prefix string, hidden bool)
	addNested = func(files []prFileRow, dir string, depth int, prefix string, hidden bool) {
		type sub struct {
			name  string
			files []prFileRow
			best  int
		}
		var subs []*sub
		byName := map[string]*sub{}
		var leaves []prFileRow
		for _, f := range files {
			name, _, isDir := strings.Cut(strings.TrimPrefix(f.path, dir), "/")
			if !isDir {
				leaves = append(leaves, f)
				continue
			}
			sb := byName[name]
			if sb == nil {
				sb = &sub{name: name, best: f.score.Points}
				byName[name] = sb
				subs = append(subs, sb)
			}
			sb.files = append(sb.files, f)
			sb.best = max(sb.best, f.score.Points)
		}
		sort.SliceStable(subs, func(i, j int) bool {
			if byImportance && subs[i].best != subs[j].best {
				return subs[i].best > subs[j].best
			}
			return subs[i].name < subs[j].name
		})
		for _, sb := range subs {
			d, label := dir+sb.name+"/", sb.name
			for {
				only := ""
				for _, f := range sb.files {
					child, _, isDir := strings.Cut(strings.TrimPrefix(f.path, d), "/")
					if !isDir || (only != "" && child != only) {
						only = ""
						break
					}
					only = child
				}
				if only == "" {
					break
				}
				d, label = d+only+"/", label+"/"+only
			}
			folded := hidden
			if !hidden {
				head := v.dirHead(prefix, strings.TrimSuffix(d, "/"), label, depth, sb.files)
				v.rows = append(v.rows, head)
				folded = head.folded
			}
			addNested(sb.files, d, depth+1, prefix, folded)
		}
		for _, f := range leaves {
			ordered = append(ordered, f)
			if hidden {
				continue
			}
			v.rows = append(v.rows, v.fileTreeRow(f, depth, path.Base(f.path)))
			v.addCopyRows(f, depth)
		}
	}
	addFiles := func(files []prFileRow, depth int, prefix string) {
		if nested {
			addNested(files, "", depth, prefix, false)
			return
		}
		paths := make([]string, len(files))
		points := make([]int, len(files))
		for i, f := range files {
			paths[i], points[i] = f.path, f.score.Points
		}
		for _, g := range groupByDir(paths, points, byImportance) {
			fileDepth := depth
			hidden := false
			if g.dir != "" {
				group := make([]prFileRow, 0, len(g.files))
				for _, i := range g.files {
					group = append(group, files[i])
				}
				head := v.dirHead(prefix, g.dir, shortDir(g.dir), depth, group)
				v.rows = append(v.rows, head)
				fileDepth, hidden = depth+1, head.folded
			}
			for _, i := range g.files {
				ordered = append(ordered, files[i])
				if hidden {
					continue
				}
				v.rows = append(v.rows, v.fileTreeRow(files[i], fileDepth, path.Base(files[i].path)))
				v.addCopyRows(files[i], fileDepth)
			}
		}
	}
	if !byImportance {
		addFiles(visible, 0, "")
	}
	for start := 0; byImportance && start < len(visible); {
		tier := v.tierOf(visible[start])
		end := start
		for end < len(visible) && v.tierOf(visible[end]) == tier {
			end++
		}
		tierFiles := visible[start:end]
		head := prTreeRow{kind: rowDir, isTier: true, tier: tier, id: fmt.Sprintf("tier:%d:", tier), label: tier.String(), count: len(tierFiles), files: tierFiles}
		for _, f := range tierFiles {
			head.added += max(f.file.Added, 0)
			head.deleted += max(f.file.Deleted, 0)
		}
		head.folded = v.isFolded(head.id)
		v.rows = append(v.rows, head)
		if head.folded {
			ordered = append(ordered, tierFiles...)
		} else {
			addFiles(tierFiles, 1, head.id)
		}
		start = end
	}
	if !v.inPlace {
		v.addNoReviewRows()
	}
	v.addHiddenRows(len(visible) == 0)
	v.files = ordered
}

func (v *pullsView) dirHead(prefix, dir, label string, depth int, files []prFileRow) prTreeRow {
	head := prTreeRow{kind: rowDir, id: prefix + "dir:" + dir, label: label, depth: depth, count: len(files), dir: dir, files: files, hiddenUnder: v.under.of(dir)}
	for _, f := range files {
		head.added += max(f.file.Added, 0)
		head.deleted += max(f.file.Deleted, 0)
	}
	head.folded = v.isFolded(head.id)
	if tag, ok := allFoldedRows(files); ok && v.inPlace {
		head.dim, head.tag, head.openKey = true, tag, "open:"+head.id
		head.folded = !v.isOpen(head.openKey)
	}
	return head
}

func (v *pullsView) fileTreeRow(f prFileRow, depth int, label string) prTreeRow {
	r := prTreeRow{kind: rowFile, id: "pr-file:" + f.path, label: label, depth: depth, file: f, dim: f.score.Fold != ""}
	r.tag, r.tagAccent = fileTag(f.score, v.inPlace)
	return r
}

func (v *pullsView) addCopyRows(first prFileRow, depth int) {
	var copies []string
	for _, c := range v.plan.copies[first.path] {
		if !v.hiddenPaths[c] {
			copies = append(copies, c)
		}
	}
	if v.inPlace || len(copies) == 0 {
		return
	}
	head := prTreeRow{kind: rowDir, id: "copies:" + first.path, label: copiesLabel(len(copies), first.path), depth: depth + 1, count: len(copies), copiesOf: first.path}
	head.openKey = "open:" + head.id
	for _, c := range copies {
		head.files = append(head.files, v.byPath[c])
	}
	head.folded = !v.isOpen(head.openKey)
	v.rows = append(v.rows, head)
	if head.folded {
		return
	}
	shown := copies
	if !v.isOpen("all:"+head.id) && len(copies) > copyRows+1 {
		shown = copies[:copyRows]
	}
	for _, c := range shown {
		r := v.fileTreeRow(v.byPath[c], depth+2, distinctPath(c, first.path))
		r.copyRow = true
		v.rows = append(v.rows, r)
	}
	if len(shown) < len(copies) {
		v.rows = append(v.rows, prTreeRow{kind: rowMore, id: "more:" + first.path, label: fmt.Sprintf("%d more copies…", len(copies)-len(shown)), depth: depth + 2, copiesOf: head.id})
	}
}

func (v *pullsView) addHiddenRows(alone bool) {
	var all []prFileRow
	for _, k := range hideChipKinds {
		all = append(all, v.hid[k.kind]...)
	}
	if len(all) == 0 {
		return
	}
	filtering := v.fileFilter.active()
	header := func(id, label string, depth int, files []prFileRow) prTreeRow {
		r := prTreeRow{kind: rowDir, id: id, label: label, depth: depth, count: len(files), files: files, openKey: "open:" + id}
		for _, f := range files {
			r.added += max(f.file.Added, 0)
			r.deleted += max(f.file.Deleted, 0)
		}
		r.folded = !v.isOpen(r.openKey)
		return r
	}
	head := header("hidden:", "Hidden", 0, all)
	head.hiddenHead = true
	head.countText = hiddenLabel(len(all), v.hidden.total(), filtering, "file", "files")
	head.folded = head.folded && !alone
	v.rows = append(v.rows, head)
	if head.folded {
		return
	}
	for _, k := range hideChipKinds {
		files := v.hid[k.kind]
		if len(files) == 0 {
			continue
		}
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.path
		}
		label, rule, made := hiddenReason(k.kind, paths, v.insights.Scores)
		r := header("hidden:"+k.id, label, 1, files)
		r.reason, r.madeOf, r.hiddenReviewed = rule, made, rule == ""
		r.countText = hiddenLabel(len(files), v.hidden[k.kind], filtering, "file", "files")
		v.rows = append(v.rows, r)
		if r.folded {
			continue
		}
		for _, f := range files {
			fr := v.fileTreeRow(f, 2, path.Base(f.path))
			fr.flat, fr.dim = true, true
			v.rows = append(v.rows, fr)
		}
	}
}

func (v *pullsView) addNoReviewRows() {
	var all []prFileRow
	shown := map[string]bool{}
	for _, f := range v.files {
		shown[f.path] = true
	}
	for _, p := range v.plan.foldedPaths() {
		if shown[p] {
			all = append(all, v.byPath[p])
		}
	}
	if len(all) == 0 {
		return
	}
	head := prTreeRow{kind: rowDir, isTier: true, tier: review.TierNoReview, id: "noreview:", label: review.TierNoReview.String(), count: len(all), files: all, noReview: true}
	head.openKey = "open:" + head.id
	head.folded = !v.isOpen(head.openKey)
	v.rows = append(v.rows, head)
	if head.folded {
		return
	}
	for _, rule := range review.Rules {
		var files []prFileRow
		var paths []string
		for _, p := range v.plan.folded[rule] {
			if shown[p] {
				files, paths = append(files, v.byPath[p]), append(paths, p)
			}
		}
		if len(files) == 0 {
			continue
		}
		r := prTreeRow{kind: rowDir, id: "reason:" + string(rule), label: rule.Label(), depth: 1, count: len(files), files: files, reason: rule, madeOf: madeOf(rule, paths, v.insights.Scores)}
		for _, f := range files {
			r.added += max(f.file.Added, 0)
			r.deleted += max(f.file.Deleted, 0)
		}
		r.openKey = "open:" + r.id
		r.folded = !v.isOpen(r.openKey)
		v.rows = append(v.rows, r)
		if r.folded {
			continue
		}
		for _, f := range files {
			fr := v.fileTreeRow(f, 2, path.Base(f.path))
			fr.flat = true
			v.rows = append(v.rows, fr)
		}
	}
}

func allFoldedRows(files []prFileRow) (string, bool) {
	if len(files) == 0 {
		return "", false
	}
	tag := ""
	for i, f := range files {
		if f.score.Fold == "" {
			return "", false
		}
		t := f.score.Fold.Tag()
		if i > 0 && t != tag {
			t = "no review needed"
		}
		tag = t
	}
	return tag, true
}

func (v *pullsView) toggleFold(r prTreeRow) {
	if v.folds == nil {
		v.folds = map[string]bool{}
	}
	k := v.foldKey(r.id)
	if r.openKey != "" {
		k = v.foldKey(r.openKey)
	}
	if r.folded && strings.HasPrefix(r.id, "hidden:") {
		v.reveal = r.id
	}
	if v.folds[k] {
		delete(v.folds, k)
	} else {
		v.folds[k] = true
	}
}

func (v *pullsView) handleSort(u *UI, gtx layout.Context) {
	if v.sortPath.Clicked(gtx) {
		u.sink.Push(core.SetPRSort{Sort: core.ChangesByPath})
	}
	if v.sortImportance.Clicked(gtx) {
		u.sink.Push(core.SetPRSort{Sort: core.ChangesByImportance})
	}
	if v.tree.Clicked(gtx) {
		u.sink.Push(core.SetPRTree{On: !u.state.Settings.PRTree})
	}
}

func (u *UI) setPRHide(k hideKind, on bool) {
	switch k {
	case hideReviewed:
		u.sink.Push(core.SetPRHideReviewed{On: on})
	case hideGenerated:
		u.sink.Push(core.SetPRHideGenerated{On: on})
	case hideIdentical:
		u.sink.Push(core.SetPRHideIdentical{On: on})
	}
}

func (v *pullsView) sortChips(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		byImp := v.byImportance(u)
		hide := u.state.Settings.PRHide()
		v.hide.update(gtx, hide, u.setPRHide)
		width := gtx.Constraints.Max.X
		v.identicalUp = v.hide.spill(u, gtx, "pulls", hide, v.hideOf, width-gtx.Dp(progressRest), width-gtx.Dp(prSortChipsWidth))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.chip(gtx, &v.sortImportance, "pulls:sort-importance", "Importance", byImp)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.chip(gtx, &v.sortPath, "pulls:sort-path", "Path", !byImp)
			}),
			hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				if !v.identicalUp {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return v.hide.layout(u, gtx, "pulls", hide, v.hideOf, u.setPRHide, chipsExtra)
				})
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.chip(gtx, &v.tree, "pulls:tree", "Tree", u.state.Settings.PRTree)
			}),
		)
	}
}

const (
	prSortChipsWidth unit.Dp = 184
	progressRest     unit.Dp = 2*theme.Pad + progressBarMin + 44
)

func (v *pullsView) filterInput(u *UI, gtx layout.Context, wt core.Worktree, src fileSource) {
	v.fileFilter = u.pullsFilter(wt, src)
	u.treeFilterInput(gtx, v.fileFilter, treeFilterNav{step: u.stepPullsMatch, open: u.openPullsMatch})
}

func (v *pullsView) filterRow(u *UI, gtx layout.Context) layout.Dimensions {
	if v.fileFilter == nil {
		return layout.Dimensions{}
	}
	return u.layoutTreeFilter(gtx, v.fileFilter, "pulls", areaPulls, filterCount(v.shown, v.shownOf, "files"), v.fileFilter.active() && v.shown == 0)
}

func (v *pullsView) filterFoot(u *UI, gtx layout.Context) layout.Dimensions {
	if v.fileFilter == nil {
		return layout.Dimensions{}
	}
	return u.treeFilterFoot(gtx, v.fileFilter, "pulls")
}

func (u *UI) stepPullsMatch(step int) {
	name := key.NameDownArrow
	if step < 0 {
		name = key.NameUpArrow
	}
	u.navigatePulls(key.Event{Name: name, State: key.Press})
}

func (u *UI) openPullsMatch() {
	v := &u.prs
	wt, ok := u.dockWorktree()
	if !ok {
		return
	}
	p := v.src.selected(wt)
	first := ""
	shown := false
	for _, r := range v.rows {
		if r.kind != rowFile {
			continue
		}
		if first == "" {
			first = r.file.path
		}
		shown = shown || r.file.path == p
	}
	if !shown {
		p = first
	}
	if p == "" {
		return
	}
	u.sink.Push(v.src.selectCmd(wt.ID, p, true))
	u.focusArea, u.focusedTab = areaPane, ""
}

func (v *pullsView) fileList(u *UI, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	v.treeFrame = v.frame
	v.guard.end(v.treeOwner(wt), gtx.Now)
	if v.reveal != "" {
		for i, r := range v.rows {
			if r.id == v.reveal {
				v.list.List.ScrollTo(i)
			}
		}
		v.reveal = ""
	}
	return layoutList(gtx, &v.list.List, len(v.rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := v.rows[i]
		if r.kind == rowFile {
			return v.layoutFileRow(u, gtx, wt, r)
		}
		return v.layoutHeaderRow(u, gtx, wt, r)
	})
}

func (v *pullsView) layoutDetail(u *UI, gtx layout.Context, wt core.Worktree, pr github.PR, src fileSource) layout.Dimensions {
	n := wt.PR.Number
	d, detailOK := u.pulls.PRDetail(wt.ID, n)
	ch, filesOK := u.pulls.PRChanges(wt.ID, n)
	ch, filesOK = u.scopedChanges(wt, src, ch, filesOK)
	ins, _ := u.pulls.PRInsights(wt.ID, n)
	v.handleSort(u, gtx)
	v.filterInput(u, gtx, wt, src)
	v.buildFiles(u, wt, src, d.Threads, ch, ins)
	if pr.Number == 0 {
		pr = d.PR
	}
	if v.conversation.Clicked(gtx) || v.titleLink.Clicked(gtx) {
		u.openConversation(wt, n, prTitleOf(d, pr))
	}
	v.filesTab.Clicked(gtx)
	errText := u.pulls.PRDetailError(wt.ID, n)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						title := pr.Title
						if title == "" {
							title = "Pull request"
						}
						return v.titleLink.Layout(gtx, u.area(fmt.Sprintf("pulls:open:%d", n), u.label(theme.FontUIBold, theme.TextSize, theme.Accent, fmt.Sprintf("%s #%d", title, n)).Layout))
					}),
					vspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						meta := fmt.Sprintf("%s → %s", pr.HeadRef, pr.BaseRef)
						if filesOK {
							meta += fmt.Sprintf(" · %d files", len(ch.Files))
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, meta).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.prSignals(gtx, pr, fmt.Sprintf("pr-open:%d", n))
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if errText == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.area("pulls:detail-error", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, errText).Layout))
					}),
					vspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						pair := func(gtx layout.Context) layout.Dimensions {
							return u.prNavPair(gtx, "pulls:nav", &v.conversation, &v.filesTab, d, len(ch.Files), navFiles)
						}
						submit := func(gtx layout.Context) layout.Dimensions {
							if !detailOK {
								return layout.Dimensions{}
							}
							return u.submitReviewButton(gtx, &v.submit, "pulls:submit-review", wt.ID, d)
						}
						if gtx.Constraints.Max.X < gtx.Dp(380) {
							return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min.X = gtx.Constraints.Max.X
									return pair(gtx)
								}),
								vspace(theme.PadSmall),
								layout.Rigid(submit),
							)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(pair),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(submit),
						)
					}),
					vspace(theme.PadSmall),
					layout.Rigid(v.sortChips(u)),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.progress(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterRow(u, gtx) }),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutScopeRow(u, gtx, wt, src, d) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutCommits(u, gtx, wt, src, d) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case !filesOK && errText != "":
				return layout.Dimensions{Size: gtx.Constraints.Max}
			case !filesOK:
				return u.loadingHint(gtx, "Fetching the pull request…")
			case len(ch.Files) == 0:
				return u.emptyHint(gtx, "No changed files.")
			case v.fileFilter.active() && len(v.rows) == 0:
				return u.treeFilterEmpty(gtx, v.fileFilter, "pulls")
			}
			return v.fileList(u, gtx, wt)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterFoot(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.batchRow(gtx, wt, &u.review.batch.pullsRow, "pulls:batch")
		}),
	)
}

func (v *pullsView) layoutHeaderRow(u *UI, gtx layout.Context, wt core.Worktree, r prTreeRow) layout.Dimensions {
	st := v.state("pr-head:" + r.id)
	owner := v.treeOwner(wt)
	eyed := st.eye.Clicked(gtx)
	cl, clicked := st.click.Update(gtx)
	if eyed && v.guard.holds(gtx.Now) {
		eyed, clicked = false, false
	}
	switch {
	case clicked && r.kind == rowMore:
		v.toggleFold(prTreeRow{id: r.copiesOf, openKey: "all:" + r.copiesOf})
		u.focusArea = areaPulls
	case eyed:
		v.markFiles(u, wt, r.files, headerMarks(r.files) != marksAll)
	case clicked && cl.Modifiers.Contain(key.ModShortcut):
		v.sel.toggle(owner, v.leadID(wt), r.id)
		u.focusArea = areaPulls
	case clicked && cl.Modifiers.Contain(key.ModShift):
		v.sel.extend(owner, v.leadID(wt), v.rowIDs(), r.id)
		u.focusArea = areaPulls
	case clicked:
		v.sel.reset(owner, r.id)
		v.toggleFold(r)
		u.focusArea = areaPulls
	}
	multi := v.sel.has(owner, r.id)
	marks := headerMarks(r.files)
	labelFont, labelColour := theme.FontUI, theme.TextDim
	switch {
	case r.kind == rowMore:
		labelColour = theme.Accent
	case r.dim:
		labelColour = theme.TextFaint
	case r.hiddenHead:
		labelFont = theme.FontUIBold
	case r.isTier:
		labelFont = theme.FontUIBold
		switch r.tier {
		case review.TierFirst:
			labelColour = theme.Accent
		case review.TierLow, review.TierNoReview:
			labelFont = theme.FontUIMedium
		}
	}
	content := func(gtx layout.Context) layout.Dimensions {
		return v.headerContent(u, gtx, st, r, multi, marks, labelFont, labelColour)
	}
	if r.kind == rowMore {
		return content(gtx)
	}
	return st.menu.layout(u, gtx, content, v.headerMenu(u, gtx, wt, r, multi, marks))
}

func (v *pullsView) headerContent(u *UI, gtx layout.Context, st *prRowState, r prTreeRow, multi bool, marks markState, labelFont font.Font, labelColour color.NRGBA) layout.Dimensions {
	return u.treeRowFill(gtx, &st.click, "pr-"+r.id, false, multi, areaPulls, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		indent := theme.Pad + unit.Dp(r.depth)*theme.Indent
		return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ic := u.icons.expanded
			if r.folded {
				ic = u.icons.collapsed
			}
			size := theme.TextSize
			if r.copiesOf != "" {
				size = theme.TextSizeSmall
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.kind == rowMore {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(theme.IconChevron), 0)}
					}
					return smallIcon(gtx, ic, theme.IconChevron)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var icon *widget.Icon
					switch {
					case r.hiddenHead:
						icon = u.icons.eyeOff
					case r.hiddenReviewed:
						icon = u.icons.eye
					case r.reason != "":
						icon = u.ruleIcon(r.reason)
					case r.isTier || r.copiesOf != "" || r.kind == rowMore:
						return layout.Dimensions{}
					default:
						icon = u.icons.folder
					}
					c := theme.TextDim
					if r.dim {
						c = theme.TextFaint
					}
					return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, icon, theme.IconInline, c)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return labelThen(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.label(labelFont, size, labelColour, r.label)
								l.MaxLines = 1
								if r.dir != "" {
									return drawMarked(gtx, l, v.fileFilter.marks(r.dir, r.label))
								}
								return l.Layout(gtx)
							}, func(gtx layout.Context) layout.Dimensions {
								if r.copiesOf != "" || r.kind == rowMore {
									return layout.Dimensions{}
								}
								count := r.countText
								if count == "" {
									count = plural(r.count, "file", "files")
								}
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)
							}, func(gtx layout.Context) layout.Dimensions {
								return u.treeTag(gtx, "pr-tag:"+r.id+":"+r.tag, r.tag, r.tagAccent)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if r.madeOf == "" {
								return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
							}
							return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.madeOf)
								l.MaxLines = 1
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, l.Layout)
							})
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.hiddenHint(gtx, "pr-hidden:"+r.id, r.hiddenUnder)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(r.files) == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.headerEye(gtx, &st.eye, "pr-reviewed-dir:"+r.id, marks, st.click.Hovered() || st.eye.Hovered())
					})
				}),
				layout.Rigid(u.stats(r.added, r.deleted)),
			)
		})
	})
}

func (v *pullsView) headerMenu(u *UI, gtx layout.Context, wt core.Worktree, r prTreeRow, multi bool, marks markState) []menuItem {
	if multi {
		return v.selectionMenu(u, wt)
	}
	files := r.files
	mark := func() { v.markFiles(u, wt, files, true) }
	unmark := func() { v.markFiles(u, wt, files, false) }
	if r.reason != "" {
		return u.ruleMenu(gtx, r.reason, headerMenu("group", "All", len(files), marks != marksNone, mark, unmark)...)
	}
	folds := []menuItem{
		{id: "pr-expand-all", label: "Expand All", hint: u.hint(keymap.ExpandAll), action: func() { v.foldAll(false) }},
		{id: "pr-collapse-all", label: "Collapse All", hint: u.hint(keymap.CollapseAll), action: func() { v.foldAll(true) }},
	}
	if r.isTier {
		return headerMenu("tier", fmt.Sprintf("All in “%s”", r.label), len(files), marks != marksNone, mark, unmark, folds...)
	}
	extra := append(folds, menuItem{id: "dir-copy-path", label: "Copy Path", action: func() { u.pendingCopy = strings.TrimSuffix(r.dir, "/") }},
		u.markDirectoryItem(r.dir, v.markChange))
	if v.branchFilesDeletable() {
		extra = append(extra, u.shellHereItem(wt, r.dir), u.finderItem(wt, r.dir), u.deleteItem("dir-delete", keymap.DeleteBranchFiles, onDisk(rowFiles(files)), func() { u.deleteTreeFiles(wt, files) }))
	}
	return headerMenu("dir", "Directory", len(files), marks != marksNone, mark, unmark, extra...)
}

func (v *pullsView) selectionMenu(u *UI, wt core.Worktree) []menuItem {
	files := v.selectedFiles(wt)
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.path
	}
	items := []menuItem{
		{id: "selection-head", label: plural(len(files), "file", "files") + " selected", disabled: true},
		separator(),
		{id: "selection-mark-reviewed", label: "Mark as Reviewed", hint: u.hint(keymap.MarkReviewed), action: func() { v.markFiles(u, wt, files, true) }},
		{id: "selection-mark-not-reviewed", label: "Mark as Not Reviewed", action: func() { v.markFiles(u, wt, files, false) }},
		u.markSelectionItem(paths, v.markChange),
		separator(),
		{id: "selection-copy-paths", label: "Copy Paths", action: func() { u.pendingCopy = joinPaths(paths) }},
	}
	if v.branchFilesDeletable() {
		items = append(items, u.deleteItem("selection-delete", keymap.DeleteBranchFiles, onDisk(rowFiles(files)), func() { u.deleteTreeFiles(wt, files) }))
	}
	return items
}

func rowFiles(rows []prFileRow) []gitdiff.File {
	out := make([]gitdiff.File, len(rows))
	for i, r := range rows {
		out[i] = r.file
		out[i].Path = r.path
	}
	return out
}

func (v *pullsView) markChange() markChange {
	c := markChange{files: make([]gitdiff.File, 0, len(v.byPath)), scores: make(map[string]review.Score, len(v.byPath))}
	for p, r := range v.byPath {
		c.files = append(c.files, r.file)
		c.scores[p] = r.score
	}
	return c
}

func (v *pullsView) treeShown() bool { return v.treeFrame == v.frame && len(v.rows) > 0 }

func (v *pullsView) treeOwner(wt core.Worktree) string { return string(wt.ID) + ":" + v.src.id() }

func (v *pullsView) rowIDs() []string {
	ids := make([]string, len(v.rows))
	for i, r := range v.rows {
		ids[i] = r.id
	}
	return ids
}

func (v *pullsView) leadID(wt core.Worktree) string {
	if p := v.src.selected(wt); p != "" {
		return "pr-file:" + p
	}
	return ""
}

func (v *pullsView) selectedFiles(wt core.Worktree) []prFileRow {
	seen := map[string]bool{}
	var out []prFileRow
	add := func(f prFileRow) {
		if !seen[f.path] {
			seen[f.path] = true
			out = append(out, f)
		}
	}
	if v.sel.active(v.treeOwner(wt)) {
		for _, r := range v.rows {
			if !v.sel.rows[r.id] {
				continue
			}
			if r.kind == rowFile {
				add(r.file)
				continue
			}
			for _, f := range r.files {
				add(f)
			}
		}
		return out
	}
	if f, ok := v.byPath[v.src.selected(wt)]; ok {
		add(f)
	}
	return out
}

func headerMarks(files []prFileRow) markState {
	n := 0
	for _, f := range files {
		if f.mark == core.Reviewed {
			n++
		}
	}
	switch {
	case n == 0:
		return marksNone
	case n == len(files):
		return marksAll
	}
	return marksSome
}

func (v *pullsView) markFiles(u *UI, wt core.Worktree, files []prFileRow, on bool) {
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.path)
	}
	var targets []markTarget
	for _, p := range v.plan.withCopies(paths) {
		targets = append(targets, treeTarget(wt, v.src, p, v.insights.Hashes[p], v.contents[p]))
	}
	u.markMany(wt, targets, on)
}

func treeTarget(wt core.Worktree, src fileSource, p, hash, content string) markTarget {
	t := markTarget{key: src.markKey(p), hash: hash, content: content}
	if src.carry {
		t.also = []string{branchFileKey(p)}
		if m, ok := wt.Review.MarkFor(p); ok && content != "" && m.Content == content {
			t.also = append(t.also, p)
		}
	}
	return t
}

func (v *pullsView) markSelectionAndMoveOn(u *UI, wt core.Worktree) {
	files := v.selectedFiles(wt)
	if len(files) == 0 {
		return
	}
	if len(files) == 1 && files[0].autoReviewed {
		return
	}
	on := len(files) > 1 || files[0].mark != core.Reviewed
	v.markFiles(u, wt, files, on)
	v.sel.clear()
	if !on {
		return
	}
	marked := map[string]bool{}
	for _, f := range files {
		marked[f.path] = true
	}
	last := -1
	for i, f := range v.files {
		if marked[f.path] {
			last = i
		}
	}
	for _, f := range v.files[last+1:] {
		if f.mark != core.Reviewed && !marked[f.path] {
			u.sink.Push(v.src.selectCmd(wt.ID, f.path, true))
			return
		}
	}
}

func (v *pullsView) foldAll(fold bool) {
	if v.folds == nil {
		v.folds = map[string]bool{}
	}
	prefix := v.src.id() + ":"
	for k := range v.folds {
		if strings.HasPrefix(k, prefix) {
			delete(v.folds, k)
		}
	}
	for _, r := range v.rows {
		switch {
		case r.openKey != "" && !fold && !strings.HasPrefix(r.id, "hidden:"):
			v.folds[v.foldKey(r.openKey)] = true
		case r.kind == rowDir && r.openKey == "" && fold:
			v.folds[v.foldKey(r.id)] = true
		}
	}
}

func (u *UI) navigatePulls(e key.Event) bool {
	v := &u.prs
	wt, ok := u.dockWorktree()
	if !ok || !v.treeShown() {
		if e.Name == key.NameReturn && e.Modifiers == 0 {
			u.focusArea = areaPane
			u.focusedTab = ""
			return true
		}
		return false
	}
	owner := v.treeOwner(wt)
	if e.Name == "A" && e.Modifiers.Contain(key.ModShortcut) {
		v.sel.all(owner, v.rowIDs())
		return true
	}
	shift := e.Modifiers.Contain(key.ModShift)
	if !shift && e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameUpArrow, key.NameDownArrow:
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		lead := v.leadID(wt)
		cur := indexOfString(v.rowIDs(), lead)
		next := -1
		for i := cur + step; i >= 0 && i < len(v.rows); i += step {
			if v.rows[i].kind == rowFile {
				next = i
				break
			}
		}
		if cur < 0 {
			for i, r := range v.rows {
				if r.kind == rowFile {
					next = i
					break
				}
			}
		}
		if next < 0 {
			return true
		}
		r := v.rows[next]
		if shift {
			v.sel.extend(owner, lead, v.rowIDs(), r.id)
		} else {
			v.sel.reset(owner, r.id)
		}
		u.sink.Push(v.src.browseCmd(wt.ID, r.file.path))
	case key.NameReturn:
		if shift {
			return false
		}
		if p := v.src.selected(wt); p != "" {
			u.sink.Push(v.src.selectCmd(wt.ID, p, true))
		}
		u.focusArea = areaPane
		u.focusedTab = ""
	default:
		return false
	}
	return true
}

func (v *pullsView) layoutFileRow(u *UI, gtx layout.Context, wt core.Worktree, tr prTreeRow) layout.Dimensions {
	r, depth, name := tr.file, tr.depth, tr.label
	id := "pr-file:" + r.path
	st := v.state(id)
	src := v.src
	owner := v.treeOwner(wt)
	toggleMark := func() {
		if r.autoReviewed {
			return
		}
		on := r.mark != core.Reviewed
		v.markFiles(u, wt, []prFileRow{r}, on)
		if on && r.path == src.selected(wt) {
			v.moveOnFrom(u, wt, src, r.path)
		}
	}
	eyed := st.eye.Clicked(gtx)
	cl, clicked := st.click.Update(gtx)
	if eyed && v.guard.holds(gtx.Now) {
		eyed, clicked = false, false
	}
	scoped := !scopeOf(wt, src).All()
	switch {
	case eyed && scoped:
	case eyed:
		toggleMark()
	case clicked && cl.Modifiers.Contain(key.ModShortcut):
		v.sel.toggle(owner, v.leadID(wt), id)
		if v.sel.rows[id] {
			u.sink.Push(src.selectCmd(wt.ID, r.path, true))
		}
		u.focusArea = areaPulls
	case clicked && cl.Modifiers.Contain(key.ModShift):
		v.sel.extend(owner, v.leadID(wt), v.rowIDs(), id)
		u.sink.Push(src.selectCmd(wt.ID, r.path, true))
		u.focusArea = areaPulls
	case clicked:
		v.sel.reset(owner, id)
		u.sink.Push(src.selectCmd(wt.ID, r.path, true))
		u.focusArea = areaPulls
	}
	selected := src.selected(wt) == r.path
	multi := v.sel.has(owner, id)
	items := func() []menuItem {
		if multi {
			return v.selectionMenu(u, wt)
		}
		items := []menuItem{
			{id: "pr-file-show-diff", label: "Show Diff", hint: u.hint(keymap.ShowDiff), action: func() {
				u.sink.Push(src.selectCmd(wt.ID, r.path, true))
			}},
			{id: "pr-file-mark-reviewed", label: "Mark Reviewed", hint: u.hint(keymap.MarkReviewed), action: toggleMark},
			separator(),
			{id: "pr-file-copy-path", label: "Copy Path", action: func() { u.pendingCopy = r.path }},
			separator(),
		}
		if v.branchFilesDeletable() {
			items = append(items, u.deleteItem("pr-file-delete", keymap.DeleteBranchFiles, onDisk([]gitdiff.File{r.file}), func() { u.deleteTreeFiles(wt, []prFileRow{r}) }), separator())
		}
		return append(items, u.markItems(r.path, r.score, v.markChange)...)
	}
	kindColour := theme.TextDim
	switch r.file.Kind {
	case gitdiff.Added:
		kindColour = theme.PROpen
	case gitdiff.Deleted:
		kindColour = theme.PRClosed
	case gitdiff.Renamed:
		kindColour = theme.Accent
	}
	nameColour := theme.Text
	if tr.dim || tr.copyRow || r.mark == core.Reviewed {
		nameColour = theme.TextFaint
	}
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.treeRowQuiet(gtx, &st.click, id, selected, multi, areaPulls, rowTint(r.score.Kind), theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			indent := theme.Pad + unit.Dp(depth)*theme.Indent + theme.IconChevron + theme.PadSmall
			return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						marks := func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min.X = gtx.Dp(14)
									return u.label(theme.FontMono, theme.TextSizeSmall, kindColour, string(r.file.Kind)).Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if (r.score.Points == 0 && r.score.Tier == 0) || !u.roomForBars() {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.importanceBar(gtx, r.score)
									})
								}),
							)
						}
						return u.scoreHover(gtx, &st.tip, &st.links, r.path, r.score, r.mark, v.markChange, marks)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !tr.copyRow {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.fileIcon("pr:"+r.path, r.path, theme.IconInline))
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.copies, theme.IconInline, theme.TextFaint)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if tr.copyRow || r.mark == core.Reviewed || wt.Review.Seen.Has(r.path, v.contents[r.path]) {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.unreadDot("pr-file-unread:"+r.path))
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						tag := shortTag(tr.tag, !u.roomForBars())
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return labelThen(gtx, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUI, theme.TextSize, nameColour, name)
									l.MaxLines = 1
									return drawMarked(gtx, l, v.fileFilter.marks(r.path, name))
								}, func(gtx layout.Context) layout.Dimensions {
									return u.treeTag(gtx, "pr-tag:file:"+r.path+":"+tr.tag, tag, tr.tagAccent)
								})
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								dir := path.Dir(r.path)
								if !tr.flat || dir == "." {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								dirColour := theme.TextDim
								if nameColour == theme.TextFaint {
									dirColour = theme.TextFaint
								}
								l := u.label(theme.FontUI, theme.TextSizeSmall, dirColour, dir)
								l.MaxLines = 1
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, l.Layout)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						n, _ := u.threadCounts(wt.ID, src.context(), r.path)
						return u.commentCount(gtx, "pr-file-batch:"+r.path, n, theme.Batch)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if r.threads == 0 {
							return layout.Dimensions{}
						}
						c := theme.TextDim
						if r.open > 0 {
							c = theme.CheckPending
						}
						sentence := plural(r.threads, "review thread", "review threads") + " on this file"
						if r.open > 0 {
							sentence += ", " + itoa(r.open) + " not resolved"
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.iconCount(gtx, fmt.Sprintf("pr-file-threads:%s:%d", r.path, r.open), u.icons.comment, r.threads, c, sentence)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							if scoped {
								return u.tipped(gtx, "tip:scoped-eye", "Reviewed marks apply to all commits · Show all", func(gtx layout.Context) layout.Dimensions {
									return st.eye.Layout(gtx, labelled("pr-file-reviewed:"+r.path+":scoped", func(gtx layout.Context) layout.Dimensions {
										return smallIconColour(gtx, u.icons.eye, theme.IconInline, theme.Border)
									}))
								})
							}
							return st.eye.Layout(gtx, labelled("pr-file-reviewed:"+r.path+markSuffix(r.mark), func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, u.icons.eye, theme.IconInline, u.markColour(r.mark, st.click.Hovered() || st.eye.Hovered()))
							}))
						})
					}),
					hspace(theme.PadSmall),
					layout.Rigid(u.stats(r.file.Added, r.file.Deleted)),
				)
			})
		})
	}, items)
}

func markSuffix(m core.MarkState) string {
	switch m {
	case core.Reviewed:
		return ":reviewed"
	case core.Stale:
		return ":stale"
	}
	return ""
}

func (u *UI) prDiffActive(wt core.Worktree) bool {
	return wt.PR.InDiff && wt.PR.Number > 0 && u.pulls != nil
}

func (u *UI) treeSourceFor(wt core.Worktree) (fileSource, string, bool) {
	switch {
	case u.branchDiffActive(wt):
		return fileSource{branch: true}, wt.PR.Branch.Selected, true
	case u.prDiffActive(wt):
		src := fileSource{number: wt.PR.Number}
		if u.pulls != nil {
			if pr, ok := u.pulls.PRForBranch(wt.ID); ok && pr.Number == wt.PR.Number {
				src.carry = true
			}
		}
		return src, wt.PR.Selected, true
	}
	return fileSource{}, "", false
}

func (u *UI) treeHashes(wt core.Worktree, src fileSource) map[string]string {
	switch {
	case src.branch && u.branches != nil:
		ins, _ := u.branches.BranchInsights(wt.ID)
		return ins.Hashes
	case !src.branch && u.pulls != nil:
		ins, _ := u.pulls.PRInsights(wt.ID, src.number)
		return ins.Hashes
	}
	return nil
}

func (u *UI) markSelectedTreeReviewed(wt core.Worktree) {
	src, sel, ok := u.treeSourceFor(wt)
	if !ok || sel == "" {
		return
	}
	hash, content := u.treeHashes(wt, src)[sel], u.treeContent(wt, src, sel)
	on := u.treeMark(wt, src, sel, hash, content) != core.Reviewed
	if u.prs.src == src {
		if f, ok := u.prs.byPath[sel]; ok && f.autoReviewed {
			return
		}
		u.prs.markFiles(u, wt, []prFileRow{{path: sel}}, on)
	} else {
		u.markMany(wt, []markTarget{treeTarget(wt, src, sel, hash, content)}, on)
	}
	if !on || u.prs.src != src {
		return
	}
	u.prs.moveOnFrom(u, wt, src, sel)
}

func (v *pullsView) moveOnFrom(u *UI, wt core.Worktree, src fileSource, path string) {
	after := false
	for _, r := range v.files {
		if r.path == path {
			after = true
			continue
		}
		if after && r.mark != core.Reviewed {
			u.sink.Push(src.selectCmd(wt.ID, r.path, true))
			return
		}
	}
}

func (u *UI) stepTreeFile(wt core.Worktree, step int) {
	src, sel, ok := u.treeSourceFor(wt)
	files := u.prs.files
	if !ok || len(files) == 0 || u.prs.src != src {
		return
	}
	cur := -1
	for i, r := range files {
		if r.path == sel {
			cur = i
		}
	}
	next := min(max(cur+step, 0), len(files)-1)
	if cur == -1 {
		next = 0
	}
	u.sink.Push(src.selectCmd(wt.ID, files[next].path, true))
}

func (u *UI) prBadge(gtx layout.Context, spaceName string, wt core.Worktree, suggest, open *widget.Clickable) layout.Dimensions {
	if u.pulls == nil {
		return layout.Dimensions{}
	}
	pr, ok := u.pulls.PRForBranch(wt.ID)
	if !ok {
		return u.prSuggestMark(gtx, spaceName, wt, suggest)
	}
	if open.Clicked(gtx) {
		u.openWorktreePR(wt, pr)
	}
	id := fmt.Sprintf("pr-badge:%s/%s:%d", spaceName, wt.Branch, pr.Number)
	if key := u.state.PRKeyOf(wt.ID, pr.Number); u.hasNews(key) {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prBadgeBody(gtx, open, id, spaceName, wt, pr) }),
			hspace(3),
			layout.Rigid(u.area(fmt.Sprintf("pr-badge-unread:%s/%s", spaceName, wt.Branch), func(gtx layout.Context) layout.Dimensions { return u.prUnreadDot(gtx, key) })),
		)
	}
	return u.prBadgeBody(gtx, open, id, spaceName, wt, pr)
}

func (u *UI) prBadgeBody(gtx layout.Context, open *widget.Clickable, id, spaceName string, wt core.Worktree, pr github.PR) layout.Dimensions {
	if u.state.Settings.Freshness.PRSlim {
		return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return open.Layout(gtx, u.area(id, func(gtx layout.Context) layout.Dimensions {
				return u.slimPRBadge(gtx, spaceName, wt, pr)
			}))
		})
	}
	number := theme.TextDim
	if open.Hovered() {
		number = theme.Text
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return open.Layout(gtx, u.area(id, func(gtx layout.Context) layout.Dimensions {
			return u.fullPRBadge(gtx, spaceName, wt, pr, number)
		}))
	})
}

func (u *UI) fullPRBadge(gtx layout.Context, spaceName string, wt core.Worktree, pr github.PR, number color.NRGBA) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.pr, 12, prColour(pr))
		}),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, number, fmt.Sprintf("#%d", pr.Number)).Layout),
	}
	if level := checksLevel(pr); level == "BLOCKING" || level == "WEAK" {
		_, colour := u.checksGlyph(level)
		children = append(children, hspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkFail, 12, colour)
		}))
	}
	if pr.ReviewDecision == "CHANGES_REQUESTED" {
		children = append(children, hspace(2), layout.Rigid(u.changesRequestedMark(spaceName, wt)))
	}
	if pr.ReviewDecision == "APPROVED" {
		children = append(children, hspace(2), layout.Rigid(u.area(fmt.Sprintf("pr-approved:%s/%s", spaceName, wt.Branch), func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkOK, 12, theme.PROpen)
		})))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) changesRequestedMark(spaceName string, wt core.Worktree) layout.Widget {
	return u.area(fmt.Sprintf("pr-changes-requested:%s/%s", spaceName, wt.Branch), func(gtx layout.Context) layout.Dimensions {
		return smallIconColour(gtx, u.icons.comment, 12, theme.PRClosed)
	})
}

func (u *UI) prTooltip(gtx layout.Context, pr github.PR) layout.Dimensions {
	lines := []string{
		fmt.Sprintf("#%d %s", pr.Number, pr.Title),
		fmt.Sprintf("%s · %s → %s", pr.Author, pr.HeadRef, pr.BaseRef),
	}
	if text := checksText(pr); text != "" {
		lines = append(lines, "Checks: "+text)
	}
	if pr.ReviewDecision != "" {
		lines = append(lines, "Review: "+strings.ToLower(strings.ReplaceAll(pr.ReviewDecision, "_", " ")))
	}
	if pr.Threads > 0 {
		lines = append(lines, fmt.Sprintf("%d review threads", pr.Threads))
	}
	children := make([]layout.FlexChild, 0, len(lines))
	for i, l := range lines {
		f, c := theme.FontUI, theme.TextDim
		if i == 0 {
			f, c = theme.FontUIBold, theme.Text
		}
		children = append(children, layout.Rigid(u.label(f, theme.TextSizeSmall, c, l).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) pushMenuItem(wt core.Worktree) menuItem {
	if _, running := u.state.RunningPush(wt.ID); running {
		return menuItem{id: "worktree-push", label: "Push…", hint: "pushing", disabled: true}
	}
	return menuItem{id: "worktree-push", label: "Push…", hint: u.hint(keymap.Push), action: func() { u.sink.Push(core.RequestPush{WorktreeID: wt.ID}) }}
}

func (u *UI) prMenuItems(sp core.Space, wt core.Worktree) []menuItem {
	items := []menuItem{
		{id: "worktree-commit", label: "Commit…", hint: u.hint(keymap.Commit), action: func() { u.openCommitWindow(wt) }},
		u.pushMenuItem(wt),
		{id: "worktree-ship", label: "Ship…", hint: u.hint(keymap.ShipStart), action: func() { u.shipStart(wt) }},
	}
	if ag, ok := u.shipAgentOf(wt.ID); ok {
		if _, open := u.state.ShipCardOf(wt.ID); !open {
			items = append(items, menuItem{id: "worktree-ask-ship", label: "Ask " + ag.Name + " to Ship…", action: func() { u.askToShip(wt) }})
		}
	}
	if u.pulls == nil {
		return items
	}
	if pr, ok := u.pulls.PRForBranch(wt.ID); ok {
		items = append(items,
			menuItem{id: "worktree-open-pr", label: fmt.Sprintf("Open Pull Request #%d", pr.Number), action: func() { u.openWorktreePR(wt, pr) }},
			menuItem{id: "worktree-pr-on-github", label: "Open on GitHub", hint: u.hint(keymap.OpenOnGitHub), action: func() { u.pulls.OpenURL(pr.URL) }},
		)
		return items
	}
	items = append(items, menuItem{id: "worktree-create-pr", label: "Create Pull Request…", hint: u.hint(keymap.CreatePullRequest), action: func() { u.openCreatePR(wt) }})
	if item, ok := u.prSuggestMenuItem(wt); ok {
		items = append(items, item)
	}
	return items
}

func (u *UI) openWorktreePR(wt core.Worktree, pr github.PR) {
	u.sink.Push(core.OpenWorktree{ID: wt.ID})
	u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: pr.Number, Title: pr.Title})
	u.showToolWindow(twPulls)
}

func (u *UI) openOnGitHub() {
	wt, ok := u.state.ActiveWorktree()
	if !ok || u.pulls == nil {
		return
	}
	if wt.PR.Number > 0 {
		if d, ok := u.pulls.PRDetail(wt.ID, wt.PR.Number); ok && d.PR.URL != "" {
			u.pulls.OpenURL(d.PR.URL)
			return
		}
	}
	if pr, ok := u.pulls.PRForBranch(wt.ID); ok {
		u.pulls.OpenURL(pr.URL)
		return
	}
	if list, ok := u.pulls.PullRequests(wt.ID); ok && list.Repo.Name != "" {
		u.pulls.OpenURL(list.Repo.URL() + "/tree/" + wt.Branch)
	}
}

func (u *UI) slimPRBadge(gtx layout.Context, spaceName string, wt core.Worktree, pr github.PR) layout.Dimensions {
	icon := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return smallIconColour(gtx, u.icons.pr, 12, prColour(pr))
	})
	level := checksLevel(pr)
	var mark layout.Widget
	switch {
	case level == "BLOCKING":
		_, colour := u.checksGlyph(level)
		mark = func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.checkFail, 12, colour) }
	case pr.ReviewDecision == "CHANGES_REQUESTED":
		mark = u.changesRequestedMark(spaceName, wt)
	case level == "WEAK":
		_, colour := u.checksGlyph(level)
		mark = func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.checkFail, 12, colour) }
	case pr.ReviewDecision == "APPROVED":
		mark = u.area(fmt.Sprintf("pr-approved:%s/%s", spaceName, wt.Branch), func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkOK, 12, theme.PROpen)
		})
	}
	if mark == nil {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, icon)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, icon, hspace(2), layout.Rigid(mark))
}
