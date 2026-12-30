package shipview

import (
	"fmt"
	"gioui.org/io/semantic"
	"image"
	"image/color"
	"path"
	"slices"
	"sort"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type prFilter int

const (
	prFilterMine prFilter = iota
	prFilterReview
	prFilterAll
	prFilterMerged
)

type prRowState struct {
	links  hoverLinks
	click  widget.Clickable
	eye    widget.Clickable
	menu   menus.Menu
	tip    kit.Tooltip
	keyTip kit.Tooltip
	seen   int
}

type prTreeRow struct {
	kind                       changeRowKind
	id                         string
	Label                      string
	Depth                      int
	file                       uiview.PrFileRow
	tier                       review.Tier
	isTier                     bool
	count                      int
	folded                     bool
	dir                        string
	files                      []uiview.PrFileRow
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

type dirCursor struct{ id, file string }

type PullsView struct {
	Branch     bool
	Tab        bool
	foldDirs   bool
	openDir    string
	keyRow     keyRowPR
	keyTree    keyRowTree
	List       widget.List
	mergedList widget.List
	files      widget.List
	filesOf    string
	filesAt    map[string]layout.Position
	states     map[string]*prRowState
	Frame      int
	contents   map[string]string
	Rows       []prTreeRow
	Folds      map[string]bool

	filter                       prFilter
	keys                         listKeys
	all, mine, reviewReq, merged widget.Clickable
	Search                       widget.Editor
	login                        widget.Clickable
	refresh, web                 kit.ActionClick
	retry                        widget.Clickable
	accountMenu                  menus.Menu
	runWorkflow                  kit.ActionClick
	sortPath, sortImportance     widget.Clickable
	tree                         widget.Clickable
	reveal                       string
	hideMenu                     hideMenu
	authorise, loginBtn          widget.Clickable
	tokenBtn, glabBtn, glabStop  widget.Clickable
	submit, titleLink            widget.Clickable
	head                         prHeadLinks
	Hist                         historyView
	Files                        []uiview.PrFileRow
	insights                     review.Insights
	Src                          uiview.FileSource
	reviewed, folded, total      int
	wtID                         core.ID

	tabList, back, openInHost  widget.Clickable
	allPRs                     widget.Clickable
	createPR, openMerged       widget.Clickable
	loginLink, seeCommit       widget.Clickable
	readDisk                   widget.Clickable
	lists                      [3]widget.Clickable
	segs                       [3]kit.Segment
	segsOf                     listSwitchKey
	loose                      map[string]gitdiff.Kind
	baseSays                   baseWords
	info                       gitdiff.BranchInfo
	anchor, anchorOf           string
	branchRow, branchRowCreate widget.Clickable
	expandAll, collapseAll     kit.ActionClick
	Base                       kit.Combo
	baseFrom                   []string
	baseFor                    baseList
	baseHadFocus               bool
	Sel                        uiview.TreeSelection
	treeFrame                  int
	dirCursor                  dirCursor
	InPlace                    bool
	plan                       uiview.FoldPlan
	byPath                     map[string]uiview.PrFileRow
	marks                      uiview.TreeMarks
	guard                      uiview.HideGuard
	filterFolds                map[string]bool
	filterWords                string
	fileFilter                 *uiview.TreeFilter
	shown, shownOf             int
	hidden, hiddenMatch        uiview.HiddenFiles
	hideOf                     uiview.HiddenFiles
	hid                        [uiview.HideKinds][]uiview.PrFileRow
	hiddenPaths                map[string]bool
	under                      uiview.HiddenUnder
	searchBtn                  kit.ActionClick
	FilesFrame, ListFrame      int
	Issues                     IssuesView
	lines                      ChangedLines
	hostState                  HostStateView
}

func (v *PullsView) Area() uiview.FocusArea {
	if v.Tab {
		return uiview.AreaPane
	}
	if v.Branch {
		return uiview.AreaBranch
	}
	return uiview.AreaPulls
}

func (v *PullsView) Window() uiview.ToolWindowID {
	if v.Tab {
		return uiview.TwNone
	}
	if v.Branch {
		return uiview.TwBranch
	}
	return uiview.TwPulls
}

func (u *ShipView) Review() *PullsView {
	if u.FocusArea() == uiview.AreaBranch {
		if u.Log.Commit.Frame == u.Br.Frame && u.Br.Frame > 0 {
			return &u.Log.Commit.Tree
		}
		return &u.Br
	}
	if u.PrCommit.Frame == u.Prs.Frame && u.Prs.Frame > 0 {
		return &u.PrCommit.Tree
	}
	return &u.Prs
}

func (u *ShipView) ReviewOf(src uiview.FileSource) *PullsView {
	if src.Commit != "" && src.Window {
		if u.PrCommit.Tree.Src.Commit == src.Commit && u.Log.Commit.Tree.Src.Commit != src.Commit {
			return &u.PrCommit.Tree
		}
		return &u.Log.Commit.Tree
	}
	if src.Commit != "" {
		return &u.Cm.Tree
	}
	if src.Branch {
		return &u.Br
	}
	return &u.Prs
}

func InReview(a uiview.FocusArea) bool { return a == uiview.AreaPulls || a == uiview.AreaBranch }

func (v *PullsView) state(id string) *prRowState {
	if v.states == nil {
		v.states = map[string]*prRowState{}
	}
	s, ok := v.states[id]
	if !ok {
		s = &prRowState{}
		v.states[id] = s
	}
	s.seen = v.Frame
	return s
}

func PrColour(pr forge.PR) color.NRGBA {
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

func PrStateWord(pr forge.PR) string {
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

func (u *ShipView) checksGlyph(state string) (*widget.Icon, color.NRGBA) {
	switch state {
	case "SUCCESS":
		return u.Icons().CheckOK, theme.PROpen
	case "FAILURE", "ERROR", "BLOCKING":
		return u.Icons().CheckFail, theme.PRClosed
	case "WEAK":
		return u.Icons().CheckFail, theme.CheckWeak
	case "CANCELLED":
		return u.Icons().Hide, theme.TextDim
	case "PENDING", "EXPECTED":
		return u.Icons().CheckPending, theme.CheckPending
	}
	return nil, color.NRGBA{}
}

func ChecksLevel(pr forge.PR) string {
	s := pr.ChecksSummary
	if pr.Checks == "" || !s.Known {
		return pr.Checks
	}
	switch {
	case s.Blocking():
		return "BLOCKING"
	case s.Weak() && s.Other == 0 && s.Required == 0:
		return "CANCELLED"
	case s.Weak():
		return "WEAK"
	case s.Pending > 0:
		return "PENDING"
	}
	return "SUCCESS"
}

func ChecksSummary(s forge.ChecksSummary) string {
	rest := s.Other + s.Cancelled
	switch {
	case s.Required > 0 && rest > 0:
		return fmt.Sprintf("%s failing, %d other", kit.Plural(s.Required, "required check", "required checks"), rest)
	case s.Required > 0:
		return kit.Plural(s.Required, "required check", "required checks") + " failing"
	case s.Unprotected && s.Other > 0:
		return kit.Plural(rest, "check", "checks") + " failing"
	case s.Other > 0:
		return kit.Plural(rest, "check", "checks") + " failing, none required"
	case s.Cancelled > 0:
		return kit.Plural(s.Cancelled, "check", "checks") + " cancelled"
	case s.Pending > 0:
		return kit.Plural(s.Pending, "check", "checks") + " in progress"
	}
	return "All checks have passed"
}

func ChecksText(pr forge.PR) string {
	s := pr.ChecksSummary
	if !s.Known && s.Unread != "" {
		return strings.ToLower(pr.Checks) + "; which block the merge is unknown. " + s.Unread
	}
	if !s.Known {
		return strings.ToLower(pr.Checks)
	}
	if s.Failed() == 0 && s.Pending == 0 {
		return "passing"
	}
	return ChecksSummary(s)
}

func (v *PullsView) layoutListTab(u *ShipView, gtx layout.Context, wt core.Worktree, auth forge.AuthState, list forge.PRList, listOK bool, branchPR forge.PR, hasBranchPR bool) layout.Dimensions {
	v.ListFrame = v.Frame
	w := u.WordsOf(wt.ID)
	switch st := u.hostStateOf(wt.ID); {
	case u.Pulls() == nil:
		return u.EmptyHint(gtx, "Code host is not connected.")
	case unreadable(st):
		return v.hostState.Layout(u, gtx, "pulls", st)
	case !auth.Checked:
		return u.LoadingHint(gtx, "Checking the "+w.Site+" sign-in…", kit.Load{What: w.Site + " is checking the sign-in", Op: "load/sign-in"})
	case !auth.LoggedIn && !uiview.OnGitHub(w):
		return v.layoutHostLogin(u, gtx, wt, auth)
	case !auth.LoggedIn:
		return v.layoutLogin(u, gtx, auth)
	case !listOK:
		return u.LoadingHint(gtx, "Reading "+w.PRs+"…", kit.Load{What: w.Site + " is listing the " + w.PRs, Op: "load/prs"})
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
					return u.listError("pulls:error", msg)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !list.SAML || list.SSOURL == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &v.authorise, "pulls:authorise", "Authorise on GitHub ↗")
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !list.Unread() {
						return layout.Dimensions{}
					}
					return v.retryButton(u, list.Loading, kit.Load{What: w.Site + " is listing the " + w.PRs, Op: "load/prs"})(gtx)
				}),
			)
		})
	}
	if list.Unread() {
		v.keys.reset(0)
		return banner(gtx)
	}
	info, infoOK := gitdiff.BranchInfo{}, false
	if u.Branches() != nil {
		info, infoOK = u.Branches().BranchInfo(wt.ID)
	}
	showBranch := !(infoOK && info.IsBase) || hasBranchPR
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(banner),
		layout.Rigid(v.filters(u, w, list)),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return v.layoutList(u, gtx, wt, list, showBranch, branchPR, hasBranchPR)
		}),
	)
}

func (u *ShipView) StartLogin() {
	u.Sink().Push(core.GitHubLogin{})
	u.OpenLoginDialog()
}

func (v *PullsView) layoutLogin(u *ShipView, gtx layout.Context, auth forge.AuthState) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Pull requests need your GitHub account")
					l.MaxLines, l.Alignment = 0, text.Middle
					return u.Area("pulls:signed-out", l.Layout)(gtx)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.loginBtn, "btn:github-login", core.GitHubSignInLabel, true)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if auth.Err == "" {
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "gh's sign-in is used when it has one.").Layout(gtx)
					}
					return u.Area("github-login:error", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, auth.Err).Layout)(gtx)
				}),
			)
		})
	})
}

func (v *PullsView) filters(u *ShipView, w forge.Words, list forge.PRList) layout.Widget {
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
		v.Search.SingleLine = true
		return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return uiview.FlowRow(gtx, theme.PadSmall, theme.PadSmall,
						func(gtx layout.Context) layout.Dimensions {
							return u.Chip(gtx, &v.mine, "pulls:filter-mine", "Mine", v.filter == prFilterMine)
						},
						func(gtx layout.Context) layout.Dimensions {
							return u.Chip(gtx, &v.reviewReq, "pulls:filter-review", "Review requested", v.filter == prFilterReview)
						},
						func(gtx layout.Context) layout.Dimensions {
							return u.Chip(gtx, &v.all, "pulls:filter-open", "Open", v.filter == prFilterAll)
						},
						func(gtx layout.Context) layout.Dimensions {
							return u.Chip(gtx, &v.merged, "pulls:filter-merged", "Merged", v.filter == prFilterMerged)
						},
					)
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if gtx.Source.Focused(&v.Search) {
						border = theme.Accent
					}
					return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						u.TextField(&v.Search, v.Area())
						es := u.Editor(&v.Search, "Search title, branch, author, "+w.RefMark+"number")
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeSmall, theme.Text, theme.TextFaint, theme.TextSelection
						return u.Area("field:pulls-search", es.Layout)(gtx)
					})
				}),
			)
		})
	}
}

func (v *PullsView) visiblePRs(u *ShipView, list forge.PRList) (backed, others []forge.PR) {
	q := strings.ToLower(strings.TrimSpace(v.Search.Text()))
	branches := map[string]bool{}
	if sp, ok := u.DockSpace(); ok {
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
			if !strings.Contains(hay, strings.TrimLeft(q, "#!")) && !strings.Contains(hay, q) {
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
	header         string
	pr             forge.PR
	ofBranch, rule bool
	branch         bool
	note           string
}

func (v *PullsView) emptyNote(w forge.Words, list forge.PRList) string {
	switch {
	case len(list.PRs) == 0:
		return "No open " + w.PRs + "."
	case strings.TrimSpace(v.Search.Text()) != "":
		return "No " + w.PRs + " match."
	case v.filter == prFilterMine && len(list.PRs) == 1:
		return "The only open " + w.PR + " isn't yours."
	case v.filter == prFilterMine:
		return fmt.Sprintf("None of the %d open %s are yours.", len(list.PRs), w.PRs)
	case v.filter == prFilterReview:
		return "No open " + w.PR + " requests your review."
	}
	return "No " + w.PRs + " match."
}

func (v *PullsView) layoutList(u *ShipView, gtx layout.Context, wt core.Worktree, list forge.PRList, showBranch bool, branchPR forge.PR, hasBranchPR bool) layout.Dimensions {
	w := u.WordsOf(wt.ID)
	if v.filter == prFilterMerged {
		return v.layoutMergedList(u, gtx, wt, list.Viewer, showBranch)
	}
	backed, others := v.visiblePRs(u, list)
	var rows []prListRow
	if showBranch {
		rows = append(rows, prListRow{header: "This branch"})
		if hasBranchPR {
			rows = append(rows, prListRow{pr: branchPR, ofBranch: true})
		} else {
			rows = append(rows, prListRow{branch: true})
		}
		rows = append(rows, prListRow{rule: true})
	}
	var inWorktrees []forge.PR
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
			rows = append(rows, prListRow{header: "Other open " + w.PRs})
		}
		for _, pr := range others {
			rows = append(rows, prListRow{pr: pr})
		}
	}
	if len(backed)+len(others) == 0 {
		note := v.emptyNote(w, list)
		if !showBranch {
			return u.EmptyHint(gtx, note)
		}
		if len(inWorktrees) == 0 {
			rows = append(rows, prListRow{note: note})
		}
	}
	v.keys.reset(len(rows))
	for i, r := range rows {
		switch {
		case r.branch:
			if m, ok := u.MergedPR(wt.ID); ok {
				id := fmt.Sprintf("pr-merged:%d", m.Number)
				v.keys.add(id, i, &v.state(id).click)
			} else if _, want := u.PrWant(wt); !want {
				v.keys.add("pulls:branch-row", i, &v.branchRow)
			}
		case r.header == "" && r.note == "" && !r.rule:
			id := fmt.Sprintf("pr:%d", r.pr.Number)
			v.keys.add(id, i, &v.state(id).click)
		}
	}
	return kit.LayoutList(gtx, &v.List.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		switch {
		case r.rule:
			return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, kit.Hline(theme.Border))
		case r.header != "":
			return kit.Hbar(gtx, 22, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.header).Layout)
			})
		case r.branch:
			return v.layoutBranchRow(u, gtx, wt)
		case r.note != "":
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Top: theme.PadSmall, Right: theme.Pad}.Layout(gtx, u.Area("pulls:empty-note", u.Dim(r.note).Layout))
		}
		return v.layoutPRRow(u, gtx, wt, r.pr, list, r.ofBranch)
	})
}

func (v *PullsView) layoutBranchRow(u *ShipView, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	w := u.WordsOf(wt.ID)
	merged, isMerged := u.MergedPR(wt.ID)
	if isMerged {
		return v.layoutMergedRow(u, gtx, wt, mergedRowOf(merged, wt.Branch), "")
	}
	if v.branchRowCreate.Clicked(gtx) {
		if isMerged {
			u.OpenMergedPR(wt, merged)
		} else {
			u.OpenCreatePR(wt)
		}
	} else if v.branchRow.Clicked(gtx) {
		u.ShowToolWindow(uiview.TwBranch)
	}
	if want, ok := u.PrWant(wt); ok {
		return v.layoutWantBanner(u, gtx, want)
	}
	word := "Create…"
	if isMerged {
		word = "Open"
	}
	u.ListRowButton(PullsList, &v.branchRowCreate, word, v.keys.lights("pulls:branch-row") && u.FocusArea() == v.Area())
	return u.ClickRowInAt(gtx, &v.branchRow, "pulls:branch-row", v.keys.lights("pulls:branch-row"), u.FocusArea() == v.Area(), 30, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Branch, theme.IconToolbar, theme.TextDim)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, kit.RowInk(gtx, theme.Text), wt.Branch).Layout),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if isMerged {
						return u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.PRMerged), "merged via "+w.Ref(merged.Number)).Layout(gtx)
					}
					return u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), "no "+w.PR).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if isMerged {
						return u.Link(gtx, &v.branchRowCreate, "pulls:branch-row-open-merged", "Open")
					}
					return u.Link(gtx, &v.branchRowCreate, "pulls:branch-row-create", "Create…")
				}),
			)
		})
	})
}

func (u *ShipView) worktreeFor(head string) (core.Worktree, bool) {
	sp, ok := u.DockSpace()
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

func (u *ShipView) OpenPR(active core.Worktree, pr forge.PR) {
	if w, ok := u.worktreeFor(pr.HeadRef); ok {
		if w.ID != active.ID {
			u.Sink().Push(core.OpenWorktree{ID: w.ID})
		}
		u.Sink().Push(core.OpenPR{WorktreeID: w.ID, Number: pr.Number, Title: pr.Title, As: core.TabBranch})
		return
	}
	u.Sink().Push(core.OpenPR{WorktreeID: active.ID, Number: pr.Number, Title: pr.Title, As: core.TabPR})
}

func (v *PullsView) prRowMenu(u *ShipView, wt core.Worktree, pr forge.PR, list forge.PRList) []menus.MenuItem {
	w := u.WordsOf(wt.ID)
	backing, backed := u.worktreeFor(pr.HeadRef)
	items := []menus.MenuItem{
		{Id: "pr-open", Label: "Open", Action: func() { u.OpenPR(wt, pr) }},
	}
	if !backed {
		openIn := func(remEnv core.ID) {
			sp, _ := u.DockSpace()
			nw := core.NewWorktree{SpaceID: sp.ID, Branch: pr.HeadRef, PullRequest: pr.Number, Repo: list.Repo.String(), RemEnv: remEnv}
			if strings.EqualFold(pr.HeadOwner, list.Repo.Owner) {
				nw.Head, nw.HeadRepo = pr.HeadRef, list.Repo.String()
			}
			u.Sink().Push(nw)
		}
		checkout := menus.MenuItem{Id: "pr-checkout", Label: "Open in Worktree", Action: func() { openIn("") }}
		if places := u.prPlaces(openIn); len(places) > 0 {
			checkout.Action, checkout.Sub = nil, places
		}
		items = append(items,
			checkout,
			menus.MenuItem{Id: "pr-start-work", Label: "Start Work on This…", Action: func() { u.StartWorkFrom(pr.URL) }},
		)
	} else {
		items = append(items, u.sendPRMenuItem(backing))
	}
	if draft, ok := u.DraftItem(wt, pr); ok {
		items = append(items, draft)
	}
	if edit, ok := u.EditItem(wt, pr); ok {
		items = append(items, edit)
	}
	if closed, ok := u.CloseItem(wt, pr); ok {
		items = append(items, closed)
	}
	again := len(items)
	items = append(items,
		menus.Separator(),
		menus.MenuItem{Id: "pr-open-on-github", Label: uiview.OpenOn(w), Hint: u.Hint(keymap.OpenOnGitHub), Of: keymap.OpenOnGitHub, Action: func() { u.Pulls().OpenURL(pr.URL) }},
		menus.MenuItem{Id: "pr-copy-url", Label: "Copy URL", Action: func() { u.SetPendingCopy(pr.URL) }},
		menus.Separator(),
	)
	key := u.State().PRKeyOf(wt.ID, pr.Number)
	_, unread := u.State().NewsOf(key)
	muted := u.State().PRMuted(key)
	if muted {
		items = append(items, menus.MenuItem{Id: "pr-unmute", Label: "Unmute Notifications", Action: func() { u.Sink().Push(core.MutePR{PR: key}) }})
	} else {
		items = append(items, menus.MenuItem{Id: "pr-mute", Label: "Mute Notifications", Action: func() { u.Sink().Push(core.MutePR{PR: key, Mute: true}) }})
	}
	nothingNew := ""
	if !unread {
		nothingNew = "nothing new"
	}
	items = append(items, menus.MenuItem{Id: "pr-read", Label: "Mark as Read", Action: func() { u.Sink().Push(core.ReadPR{PR: key}) }}.Unless(nothingNew))
	if !pr.Open() {
		return items
	}
	return slices.Insert(items, again, u.ReRequestItem(wt, pr.Number), u.RerunFailedItem(wt, pr.Number))
}

func (v *PullsView) layoutPRRow(u *ShipView, gtx layout.Context, wt core.Worktree, pr forge.PR, list forge.PRList, ofBranch bool) layout.Dimensions {
	w := u.WordsOf(wt.ID)
	id := fmt.Sprintf("pr:%d", pr.Number)
	st := v.state(id)
	if st.click.Clicked(gtx) {
		u.OpenPR(wt, pr)
		u.SetFocusArea(v.Area())
	}
	backing, backed := u.worktreeFor(pr.HeadRef)
	var status core.Status
	if backed {
		status = u.State().WorktreeStatus(backing.ID)
	}
	key := u.State().PRKeyOf(wt.ID, pr.Number)
	news, unread := u.State().NewsOf(key)
	muted := u.State().PRMuted(key)
	build := func() []menus.MenuItem { return v.prRowMenu(u, wt, pr, list) }
	if v.keys.lights(id) {
		v.keyRow = keyRowPR{frame: v.Frame, wt: wt, pr: pr, menu: build}
	}
	return st.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.ClickRowInAt(gtx, &st.click, id, v.keys.lights(id), u.FocusArea() == v.Area(), 46, func(gtx layout.Context) layout.Dimensions {
			if said := strings.Trim(ChecksWords(pr)+" · "+ReviewWords(pr), " ·"); said != "" {
				semantic.DescriptionOp(said).Add(gtx.Ops)
			}
			if pr.Stack != nil && pr.Stack.Size > 1 {
				kit.FillRectAt(gtx, image.Rect(gtx.Dp(4), 0, gtx.Dp(6), gtx.Constraints.Max.Y), theme.Accent)
			}
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						icon := func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Pr, theme.IconToolbar, PrColour(pr))
						}
						if !unread {
							return icon(gtx)
						}
						return layout.Stack{Alignment: layout.NE}.Layout(gtx, layout.Stacked(icon),
							layout.Stacked(u.Area(fmt.Sprintf("pr-unread:%d", pr.Number), func(gtx layout.Context) layout.Dimensions { return u.prUnreadDot(gtx, key) })))
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										font := theme.FontUI
										if unread {
											font = theme.FontUIBold
										}
										l := u.Label(font, theme.TextSize, kit.RowInk(gtx, theme.Text), pr.Title)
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
											return u.OutlineTag(gtx, fmt.Sprintf("pr-stack:%d:%s", pr.Number, s), words, theme.Accent)
										})
									}),
									kit.Hspace(theme.PadSmall),
									layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), w.Ref(pr.Number)).Layout),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if unread {
									l := u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.Accent), news.Text())
									l.MaxLines = 1
									return u.Area(fmt.Sprintf("pr-news:%d", pr.Number), l.Layout)(gtx)
								}
								if ofBranch {
									meta := " · " + uiview.Ago(gtx.Now, pr.Updated)
									if pr.Draft {
										meta = " · Draft" + meta
									}
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return kit.SmallIconColour(gtx, u.Icons().Branch, theme.IconInline, kit.RowInk(gtx, theme.TextDim))
										}),
										kit.Hspace(2),
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
												layout.Rigid(u.Area("pr-branch:"+pr.HeadRef, u.Label(theme.FontMono, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), pr.HeadRef).Layout)),
												layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
													l := u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), meta)
													l.MaxLines = 1
													return l.Layout(gtx)
												}),
											)
										}),
									)
								}
								meta := fmt.Sprintf("%s · %s → %s · %s", pr.Author, pr.HeadRef, pr.BaseRef, uiview.Ago(gtx.Now, pr.Updated))
								if pr.Draft {
									meta = "Draft · " + meta
								}
								l := u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), meta)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !muted {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.Area(fmt.Sprintf("pr-muted:%d", pr.Number), func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().BellPaused, 12, theme.TextFaint)
						}))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.prSignals(gtx, pr, id)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !backed {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Area("pr-worktree:"+pr.HeadRef, u.DotWidget(status, false)))
					}),
				)
			})
		})
	}, build)
}

func ChecksWords(pr forge.PR) string {
	s := pr.ChecksSummary
	switch ChecksLevel(pr) {
	case "SUCCESS":
		return "Checks passed"
	case "CANCELLED":
		if s.Known && s.Cancelled > 0 {
			return kit.Plural(s.Cancelled, "check", "checks") + " cancelled"
		}
		return "Checks cancelled"
	case "BLOCKING", "WEAK", "FAILURE", "ERROR":
		if n := s.Failed(); s.Known && n > 0 {
			return kit.Plural(n, "check", "checks") + " failed"
		}
		return "Checks failed"
	case "PENDING", "EXPECTED":
		if s.Known && s.Pending > 0 {
			return kit.Plural(s.Pending, "check", "checks") + " running"
		}
		return "Checks running"
	}
	return ""
}

func ReviewWords(pr forge.PR) string {
	switch pr.ReviewDecision {
	case "APPROVED":
		return "Approved"
	case "CHANGES_REQUESTED":
		return "Changes requested"
	case "REVIEW_REQUIRED":
		return "Review required"
	}
	return ""
}

func (u *ShipView) prSignals(gtx layout.Context, pr forge.PR, id string) layout.Dimensions {
	var children []layout.FlexChild
	level := ChecksLevel(pr)
	if ic, c := u.checksGlyph(level); ic != nil {
		mark := id + ":checks:" + strings.ToLower(level)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.TextTip(gtx, mark, ChecksWords(pr), u.Area(mark, func(gtx layout.Context) layout.Dimensions {
				return u.ChecksIcon(gtx, ic, theme.IconInline, c)
			}))
		}), kit.Hspace(theme.PadSmall))
	}
	switch pr.ReviewDecision {
	case "APPROVED":
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.TextTip(gtx, id+":approved", ReviewWords(pr), u.Area(id+":approved", func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Checked, theme.IconInline, theme.PROpen)
			}))
		}), kit.Hspace(theme.PadSmall))
	case "CHANGES_REQUESTED":
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.TextTip(gtx, id+":changes-requested", ReviewWords(pr), u.Area(id+":changes-requested", func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Comment, theme.IconInline, theme.PRClosed)
			}))
		}), kit.Hspace(theme.PadSmall))
	}
	if pr.Threads > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.IconCount(gtx, id+":threads", u.Icons().Comment, pr.Threads, theme.TextDim, kit.Plural(pr.Threads, "review thread", "review threads")+" not resolved")
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (v *PullsView) buildFiles(u *ShipView, wt core.Worktree, src uiview.FileSource, threads []forge.Thread, ch gitdiff.Changes, ins review.Insights) {
	v.Files = v.Files[:0]
	v.Src, v.insights, v.wtID = src, ins, wt.ID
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
	v.plan = uiview.PlanFolds(paths, ins.Scores)
	byImportance := v.byImportance(u)
	v.fileFilter = u.PullsFilter(wt, src)
	v.FilesFrame = v.Frame
	v.InPlace = !byImportance || u.State().Settings.Review.KeepInPlace || v.fileFilter.Active()
	v.shown, v.shownOf = 0, 0
	v.hidden, v.hiddenMatch, v.hideOf = uiview.HiddenFiles{}, uiview.HiddenFiles{}, uiview.HiddenFiles{}
	for k := range v.hid {
		v.hid[k] = v.hid[k][:0]
	}
	if v.under == nil {
		v.under, v.hiddenPaths = uiview.HiddenUnder{}, map[string]bool{}
	}
	clear(v.under)
	clear(v.hiddenPaths)
	rs := u.State().Settings.Review
	hide := u.State().Settings.PRHide()
	v.guard.Begin()
	v.marks.Read(wt, src, v.loose)
	v.byPath = make(map[string]uiview.PrFileRow, len(ch.Files))
	if v.contents == nil {
		v.contents = map[string]string{}
	}
	clear(v.contents)
	for _, f := range ch.Files {
		sc := ins.Scores[f.Path]
		content := src.ContentOf(ch, f, ins.Hashes[f.Path])
		v.contents[f.Path] = content
		r := uiview.PrFileRow{Path: f.Path, File: f, Score: sc, Mark: v.marks.Mark(f.Path, ins.Hashes[f.Path], content)}
		if r.Mark == core.NotReviewed && uiview.AutoReviewed(sc, rs) {
			r.Mark, r.AutoReviewed = core.Reviewed, true
		}
		switch {
		case r.AutoReviewed:
			v.folded++
		case r.Mark == core.Reviewed:
			v.reviewed++
		}
		r.Threads, r.Open = counts[f.Path][0], counts[f.Path][1]
		v.byPath[f.Path] = r
		v.hideOf.Add(uiview.KindOf(r.Mark, r.AutoReviewed, sc))
		if k := uiview.HiddenAs(hide, r.Mark, r.AutoReviewed, sc, r.Open); k != uiview.HideNone {
			v.guard.Hid(f.Path)
			v.hidden.Add(k)
			v.under.Add(f.Path)
			v.hiddenPaths[f.Path] = true
			if v.fileFilter.Match(f.Path) {
				if v.fileFilter.Active() {
					v.hiddenMatch.Add(k)
				}
				v.hid[k] = append(v.hid[k], r)
			}
			continue
		}
		v.shownOf++
		if !v.fileFilter.Match(f.Path) {
			continue
		}
		v.shown++
		v.Files = append(v.Files, r)
	}
	if byImportance {
		sort.SliceStable(v.Files, func(i, j int) bool {
			a, b := v.Files[i], v.Files[j]
			if ta, tb := v.tierOf(a), v.tierOf(b); ta != tb {
				return ta < tb
			}
			if (a.Score.Fold != "") != (b.Score.Fold != "") {
				return b.Score.Fold != ""
			}
			if a.Score.Order() != b.Score.Order() {
				return a.Score.Order() > b.Score.Order()
			}
			return a.Path < b.Path
		})
	} else {
		sort.SliceStable(v.Files, func(i, j int) bool { return v.Files[i].Path < v.Files[j].Path })
	}
	v.BuildTree(byImportance, u.State().Settings.PRTree)
}

func (v *PullsView) tierOf(r uiview.PrFileRow) review.Tier {
	if r.Score.Tier == review.TierNoReview {
		return review.TierLow
	}
	return r.Score.ListTier()
}

func (v *PullsView) byImportance(u *ShipView) bool {
	switch u.State().Settings.PRSort {
	case core.ChangesByPath:
		return false
	case core.ChangesByImportance:
		return true
	}
	return u.State().Settings.Review.GroupsByImportance(v.total)
}

func (v *PullsView) FoldKey(id string) string { return v.foldPrefix() + id }

func (v *PullsView) foldPrefix() string { return string(v.wtID) + ":" + v.Src.Id() + ":" }

func (v *PullsView) isOpen(key string) bool {
	if v.fileFilter.Active() {
		return !v.filterFolded(key)
	}
	return v.Folds[v.FoldKey(key)]
}

func (v *PullsView) isFolded(id string) bool {
	if v.fileFilter.Active() {
		return v.filterFolded(id)
	}
	return v.Folds[v.FoldKey(id)]
}

func (v *PullsView) filterFolded(key string) bool {
	v.syncFilterFolds()
	return v.filterFolds[v.FoldKey(key)]
}

func (v *PullsView) syncFilterFolds() {
	if q := v.fileFilter.Query(); q != v.filterWords || v.filterFolds == nil {
		v.filterWords, v.filterFolds = q, map[string]bool{}
	}
}

func (u *ShipView) PullsFilter(wt core.Worktree, src uiview.FileSource) *uiview.TreeFilter {
	return u.TreeFilterFor("pulls:" + string(wt.ID) + ":" + src.Id())
}

func (v *PullsView) BuildTree(byImportance, nested bool) {
	v.Rows = v.Rows[:0]
	ordered := make([]uiview.PrFileRow, 0, len(v.Files))
	visible := v.Files
	if !v.InPlace {
		visible = nil
		for _, f := range v.Files {
			if !v.plan.Out[f.Path] {
				visible = append(visible, f)
			}
		}
	}
	var addNested func(files []uiview.PrFileRow, dir string, depth int, prefix string, hidden bool)
	addNested = func(files []uiview.PrFileRow, dir string, depth int, prefix string, hidden bool) {
		type sub struct {
			name  string
			files []uiview.PrFileRow
			best  int
		}
		var subs []*sub
		byName := map[string]*sub{}
		var leaves []uiview.PrFileRow
		for _, f := range files {
			name, _, isDir := strings.Cut(strings.TrimPrefix(f.Path, dir), "/")
			if !isDir {
				leaves = append(leaves, f)
				continue
			}
			sb := byName[name]
			if sb == nil {
				sb = &sub{name: name, best: f.Score.Order()}
				byName[name] = sb
				subs = append(subs, sb)
			}
			sb.files = append(sb.files, f)
			sb.best = max(sb.best, f.Score.Order())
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
					child, _, isDir := strings.Cut(strings.TrimPrefix(f.Path, d), "/")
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
				v.Rows = append(v.Rows, head)
				folded = head.folded
			}
			addNested(sb.files, d, depth+1, prefix, folded)
		}
		for _, f := range leaves {
			ordered = append(ordered, f)
			if hidden {
				continue
			}
			v.Rows = append(v.Rows, v.fileTreeRow(f, depth, path.Base(f.Path)))
			v.addCopyRows(f, depth)
		}
	}
	addFiles := func(files []uiview.PrFileRow, depth int, prefix string) {
		if nested {
			addNested(files, "", depth, prefix, false)
			return
		}
		paths := make([]string, len(files))
		points := make([]int, len(files))
		for i, f := range files {
			paths[i], points[i] = f.Path, f.Score.Order()
		}
		for _, g := range uiview.GroupByDir(paths, points, byImportance) {
			fileDepth := depth
			hidden := false
			if g.Dir != "" {
				group := make([]uiview.PrFileRow, 0, len(g.Files))
				for _, i := range g.Files {
					group = append(group, files[i])
				}
				head := v.dirHead(prefix, g.Dir, uiview.ShortDir(g.Dir), depth, group)
				v.Rows = append(v.Rows, head)
				fileDepth, hidden = depth+1, head.folded
			}
			for _, i := range g.Files {
				ordered = append(ordered, files[i])
				if hidden {
					continue
				}
				v.Rows = append(v.Rows, v.fileTreeRow(files[i], fileDepth, path.Base(files[i].Path)))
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
		head := prTreeRow{kind: rowDir, isTier: true, tier: tier, id: fmt.Sprintf("tier:%d:", tier), Label: tier.String(), count: len(tierFiles), files: tierFiles}
		for _, f := range tierFiles {
			head.added += max(f.File.Added, 0)
			head.deleted += max(f.File.Deleted, 0)
		}
		head.folded = v.isFolded(head.id)
		v.Rows = append(v.Rows, head)
		if head.folded {
			ordered = append(ordered, tierFiles...)
		} else {
			addFiles(tierFiles, 1, head.id)
		}
		start = end
	}
	if !v.InPlace {
		v.addNoReviewRows()
	}
	v.addHiddenRows(len(visible) == 0)
	v.Files = ordered
}

func (v *PullsView) dirHead(prefix, dir, label string, depth int, files []uiview.PrFileRow) prTreeRow {
	head := prTreeRow{kind: rowDir, id: prefix + "dir:" + dir, Label: label, Depth: depth, count: len(files), dir: dir, files: files, hiddenUnder: v.under.Of(dir)}
	for _, f := range files {
		head.added += max(f.File.Added, 0)
		head.deleted += max(f.File.Deleted, 0)
	}
	head.folded = v.isFolded(head.id)
	if tag, ok := allFoldedRows(files); ok && v.InPlace {
		head.dim, head.tag, head.openKey = true, tag, "open:"+head.id
		head.folded = !v.isOpen(head.openKey)
	} else if v.foldDirs && !strings.HasPrefix(v.openDir, dir+"/") {
		head.openKey = "open:" + head.id
		head.folded = !v.isOpen(head.openKey)
	} else if v.newFolder(dir, files) {
		head.openKey = "open:" + head.id
		head.folded = !v.isOpen(head.openKey)
	}
	return head
}

func (v *PullsView) fileTreeRow(f uiview.PrFileRow, depth int, label string) prTreeRow {
	r := prTreeRow{kind: RowFile, id: "pr-file:" + f.Path, Label: label, Depth: depth, file: f, dim: f.Score.Fold != ""}
	r.tag, r.tagAccent = uiview.FileTag(f.Score, v.InPlace)
	return r
}

func (v *PullsView) addCopyRows(first uiview.PrFileRow, depth int) {
	var copies []string
	for _, c := range v.plan.Copies[first.Path] {
		if !v.hiddenPaths[c] {
			copies = append(copies, c)
		}
	}
	if v.InPlace || len(copies) == 0 {
		return
	}
	head := prTreeRow{kind: rowDir, id: "copies:" + first.Path, Label: uiview.CopiesLabel(len(copies), first.Path), Depth: depth + 1, count: len(copies), copiesOf: first.Path}
	head.openKey = "open:" + head.id
	for _, c := range copies {
		head.files = append(head.files, v.byPath[c])
	}
	head.folded = !v.isOpen(head.openKey)
	v.Rows = append(v.Rows, head)
	if head.folded {
		return
	}
	shown := copies
	if !v.isOpen("all:"+head.id) && len(copies) > uiview.CopyRows+1 {
		shown = copies[:uiview.CopyRows]
	}
	for _, c := range shown {
		r := v.fileTreeRow(v.byPath[c], depth+2, uiview.DistinctPath(c, first.Path))
		r.copyRow = true
		v.Rows = append(v.Rows, r)
	}
	if len(shown) < len(copies) {
		v.Rows = append(v.Rows, prTreeRow{kind: rowMore, id: "more:" + first.Path, Label: fmt.Sprintf("%d more copies…", len(copies)-len(shown)), Depth: depth + 2, copiesOf: head.id})
	}
}

func (v *PullsView) addHiddenRows(alone bool) {
	var all []uiview.PrFileRow
	for _, k := range uiview.HideChipKinds {
		all = append(all, v.hid[k.Kind]...)
	}
	if len(all) == 0 {
		return
	}
	filtering := v.fileFilter.Active()
	header := func(id, label string, depth int, files []uiview.PrFileRow) prTreeRow {
		r := prTreeRow{kind: rowDir, id: id, Label: label, Depth: depth, count: len(files), files: files, openKey: "open:" + id}
		for _, f := range files {
			r.added += max(f.File.Added, 0)
			r.deleted += max(f.File.Deleted, 0)
		}
		r.folded = !v.isOpen(r.openKey)
		return r
	}
	head := header("hidden:", "Hidden", 0, all)
	head.hiddenHead = true
	head.countText = uiview.HiddenLabel(len(all), v.hidden.Total(), filtering, "file", "files")
	head.folded = head.folded && !alone
	v.Rows = append(v.Rows, head)
	if head.folded {
		return
	}
	for _, k := range uiview.HideChipKinds {
		files := v.hid[k.Kind]
		if len(files) == 0 {
			continue
		}
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		label, rule, made := uiview.HiddenReason(k.Kind, paths, v.insights.Scores)
		r := header("hidden:"+k.ID, label, 1, files)
		r.reason, r.madeOf, r.hiddenReviewed = rule, made, rule == ""
		r.countText = uiview.HiddenLabel(len(files), v.hidden[k.Kind], filtering, "file", "files")
		v.Rows = append(v.Rows, r)
		if r.folded {
			continue
		}
		for _, f := range files {
			fr := v.fileTreeRow(f, 2, path.Base(f.Path))
			fr.flat, fr.dim = true, true
			v.Rows = append(v.Rows, fr)
		}
	}
}

func (v *PullsView) addNoReviewRows() {
	var all []uiview.PrFileRow
	shown := map[string]bool{}
	for _, f := range v.Files {
		shown[f.Path] = true
	}
	for _, p := range v.plan.FoldedPaths() {
		if shown[p] {
			all = append(all, v.byPath[p])
		}
	}
	if len(all) == 0 {
		return
	}
	head := prTreeRow{kind: rowDir, isTier: true, tier: review.TierNoReview, id: "noreview:", Label: review.TierNoReview.String(), count: len(all), files: all, noReview: true}
	head.openKey = "open:" + head.id
	head.folded = !v.isOpen(head.openKey)
	v.Rows = append(v.Rows, head)
	if head.folded {
		return
	}
	for _, rule := range review.Rules {
		var files []uiview.PrFileRow
		var paths []string
		for _, p := range v.plan.Folded[rule] {
			if shown[p] {
				files, paths = append(files, v.byPath[p]), append(paths, p)
			}
		}
		if len(files) == 0 {
			continue
		}
		r := prTreeRow{kind: rowDir, id: "reason:" + string(rule), Label: rule.Label(), Depth: 1, count: len(files), files: files, reason: rule, madeOf: uiview.MadeOf(rule, paths, v.insights.Scores)}
		for _, f := range files {
			r.added += max(f.File.Added, 0)
			r.deleted += max(f.File.Deleted, 0)
		}
		r.openKey = "open:" + r.id
		r.folded = !v.isOpen(r.openKey)
		v.Rows = append(v.Rows, r)
		if r.folded {
			continue
		}
		for _, f := range files {
			fr := v.fileTreeRow(f, 2, path.Base(f.Path))
			fr.flat = true
			v.Rows = append(v.Rows, fr)
		}
	}
}

func allFoldedRows(files []uiview.PrFileRow) (string, bool) {
	if len(files) == 0 {
		return "", false
	}
	tag := ""
	for i, f := range files {
		if f.Score.Fold == "" {
			return "", false
		}
		t := f.Score.Fold.Tag()
		if i > 0 && t != tag {
			t = "no review needed"
		}
		tag = t
	}
	return tag, true
}

func (v *PullsView) toggleFold(r prTreeRow) {
	if v.Folds == nil {
		v.Folds = map[string]bool{}
	}
	k := v.FoldKey(r.id)
	if r.openKey != "" {
		k = v.FoldKey(r.openKey)
	}
	if r.folded && strings.HasPrefix(r.id, "hidden:") {
		v.reveal = r.id
	}
	if v.fileFilter.Active() {
		v.syncFilterFolds()
		v.filterFolds[k] = !r.folded
		return
	}
	if v.Folds[k] {
		delete(v.Folds, k)
	} else {
		v.Folds[k] = true
	}
}

func (v *PullsView) handleSort(u *ShipView, gtx layout.Context) {
	if v.sortPath.Clicked(gtx) {
		u.Sink().Push(core.SetPRSort{Sort: core.ChangesByPath})
	}
	if v.sortImportance.Clicked(gtx) {
		u.Sink().Push(core.SetPRSort{Sort: core.ChangesByImportance})
	}
	if v.tree.Clicked(gtx) {
		u.Sink().Push(core.SetPRTree{On: !u.State().Settings.PRTree})
	}
}

func (u *ShipView) setPRHide(k uiview.HideKind, on bool) {
	switch k {
	case uiview.HideReviewed:
		u.Sink().Push(core.SetPRHideReviewed{On: on})
	case uiview.HideGenerated:
		u.Sink().Push(core.SetPRHideGenerated{On: on})
	case uiview.HideIdentical:
		u.Sink().Push(core.SetPRHideIdentical{On: on})
	}
}

func (v *PullsView) filterInput(u *ShipView, gtx layout.Context, wt core.Worktree, src uiview.FileSource) {
	v.fileFilter = u.PullsFilter(wt, src)
	u.TreeFilterInput(gtx, v.fileFilter, uiview.TreeFilterNav{Step: u.stepPullsMatch, Open: u.openPullsMatch})
}

func (v *PullsView) filterRow(u *ShipView, gtx layout.Context) layout.Dimensions {
	if v.fileFilter == nil {
		return layout.Dimensions{}
	}
	return u.LayoutTreeFilter(gtx, v.fileFilter, v.FilterID(), v.Area(), uiview.FilterCount(v.shown, v.shownOf, "files"), v.fileFilter.Active() && v.shown == 0)
}

func (v *PullsView) filterFoot(u *ShipView, gtx layout.Context) layout.Dimensions {
	if v.fileFilter == nil {
		return layout.Dimensions{}
	}
	return u.TreeFilterFoot(gtx, v.fileFilter, v.FilterID())
}

func (u *ShipView) stepPullsMatch(step int) {
	name := key.NameDownArrow
	if step < 0 {
		name = key.NameUpArrow
	}
	u.NavigatePulls(key.Event{Name: name, State: key.Press}, false)
}

func (u *ShipView) openPullsMatch() {
	v := u.Review()
	wt, ok := u.DockWorktree()
	if !ok {
		return
	}
	p := v.Src.Selected(wt)
	first := ""
	shown := false
	for _, r := range v.Rows {
		if r.kind != RowFile {
			continue
		}
		if first == "" {
			first = r.file.Path
		}
		shown = shown || r.file.Path == p
	}
	if !shown {
		p = first
	}
	if p == "" {
		return
	}
	u.Sink().Push(v.Src.SelectCmd(wt.ID, p, true))
	u.SetFocusArea(uiview.AreaPane)
	u.SetFocusedTab("")
}

func (v *PullsView) fileList(u *ShipView, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	v.treeFrame = v.Frame
	owner := v.treeOwner(wt)
	v.guard.End(owner, gtx.Now)
	if owner != v.filesOf {
		if v.filesAt == nil {
			v.filesAt = map[string]layout.Position{}
		}
		if v.filesOf != "" {
			v.filesAt[v.filesOf] = v.files.Position
		}
		v.files.Position, v.filesOf = v.filesAt[owner], owner
	}
	v.files.Axis = layout.Vertical
	if v.reveal != "" {
		for i, r := range v.Rows {
			if r.id == v.reveal {
				v.files.List.ScrollTo(i)
			}
		}
		v.reveal = ""
	}
	if v.Src.Branch {
		v.anchorRows(owner)
		defer v.noteAnchor()
	}
	return kit.LayoutList(gtx, &v.files.List, len(v.Rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := v.Rows[i]
		if r.kind == RowFile {
			return v.layoutFileRow(u, gtx, wt, r)
		}
		return v.layoutHeaderRow(u, gtx, wt, r)
	})
}

func (v *PullsView) layoutDetail(u *ShipView, gtx layout.Context, wt core.Worktree, pr forge.PR, src uiview.FileSource) layout.Dimensions {
	n := wt.PR.Number
	d, detailOK := u.Pulls().PRDetail(wt.ID, n)
	ch, filesOK := u.Pulls().PRChanges(wt.ID, n)
	ch, filesOK = u.ScopedChanges(wt, src, ch, filesOK)
	ins, _ := u.Pulls().PRInsights(wt.ID, n)
	v.handleSort(u, gtx)
	v.filterInput(u, gtx, wt, src)
	v.buildFiles(u, wt, src, d.Threads, ch, ins)
	if pr.Number == 0 {
		pr = d.PR
	}
	v.handlePRHead(u, gtx, wt, n, prTitleOf(d, pr))
	errText := u.Pulls().PRDetailError(wt.ID, n)
	w := u.WordsOf(wt.ID)
	head := func(gtx layout.Context) layout.Dimensions { return v.prHead(u, gtx, wt, pr, d, n, errText) }
	body := func(gtx layout.Context) layout.Dimensions {
		switch {
		case !filesOK && errText != "":
			return layout.Dimensions{Size: gtx.Constraints.Max}
		case !filesOK:
			return u.LoadingHint(gtx, "Fetching the "+w.PR+"…", kit.Load{What: "git is fetching the " + w.PR + " from " + w.Site, Op: "load/pr-files"})
		case len(ch.Files) == 0:
			return u.EmptyHint(gtx, "No changed files.")
		case v.fileFilter.Active() && len(v.Rows) == 0:
			return u.TreeFilterEmpty(gtx, v.fileFilter, v.FilterID())
		}
		return v.fileList(u, gtx, wt)
	}
	foot := func(gtx layout.Context) layout.Dimensions {
		if !detailOK {
			return layout.Dimensions{}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.SubmitReviewButton(gtx, &v.submit, "pulls:submit-review", wt.ID, d)
				})
			}),
		)
	}
	return v.layoutReview(u, gtx, wt, src, d, head, body, foot)
}

func (v *PullsView) layoutHeaderRow(u *ShipView, gtx layout.Context, wt core.Worktree, r prTreeRow) layout.Dimensions {
	st := v.state("pr-head:" + r.id)
	owner := v.treeOwner(wt)
	eyed := st.eye.Clicked(gtx)
	cl, clicked := st.click.Update(gtx)
	if eyed && v.guard.Holds(gtx.Now) {
		eyed, clicked = false, false
	}
	switch {
	case clicked && r.kind == rowMore:
		v.toggleFold(prTreeRow{id: r.copiesOf, openKey: "all:" + r.copiesOf})
		u.SetFocusArea(v.Area())
	case eyed:
		v.markFiles(u, wt, r.files, headerMarks(r.files) != uiview.MarksAll)
	case clicked && cl.Modifiers.Contain(keymap.Shortcut()):
		v.Sel.Toggle(owner, v.cursorID(wt), r.id)
		v.cursorOn(wt, r.id)
		u.SetFocusArea(v.Area())
	case clicked && cl.Modifiers.Contain(key.ModShift):
		v.Sel.Extend(owner, v.cursorID(wt), v.rowIDs(), r.id)
		v.cursorOn(wt, r.id)
		u.SetFocusArea(v.Area())
	case clicked:
		v.Sel.Reset(owner, r.id)
		v.cursorOn(wt, r.id)
		v.toggleFold(r)
		u.SetFocusArea(v.Area())
	}
	multi := v.Sel.Has(owner, r.id)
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
	lead := v.cursorID(wt) == r.id
	content := func(gtx layout.Context) layout.Dimensions {
		return v.headerContent(u, gtx, st, r, lead, multi, marks, labelFont, labelColour)
	}
	if r.kind == rowMore {
		return content(gtx)
	}
	items := v.headerMenu(u, gtx, wt, r, multi, marks)
	if lead {
		v.keyTree = keyRowTree{frame: v.Frame, name: r.Label, menu: func() []menus.MenuItem { return items }}
	}
	return st.menu.Layout(u.MenusOf(), gtx, content, items)
}

func (v *PullsView) headerContent(u *ShipView, gtx layout.Context, st *prRowState, r prTreeRow, lead, multi bool, marks uiview.MarkState, labelFont font.Font, labelColour color.NRGBA) layout.Dimensions {
	return u.TreeRowFillAt(gtx, &st.click, "pr-"+r.id, lead, multi, u.FocusArea() == v.Area(), theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: gridInset(r.Depth), Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ic := u.Icons().Expanded
			if r.folded {
				ic = u.Icons().Collapsed
			}
			size := theme.TextSize
			if r.copiesOf != "" {
				size = theme.TextSizeSmall
			}
			var chevron, icon layout.Widget
			if r.kind != rowMore {
				chevron = func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, ic, theme.IconChevron) }
			}
			var glyph *widget.Icon
			switch {
			case r.hiddenHead:
				glyph = u.Icons().EyeOff
			case r.hiddenReviewed:
				glyph = u.Icons().Eye
			case r.reason != "":
				glyph = u.RuleIcon(r.reason)
			case r.isTier || r.copiesOf != "" || r.kind == rowMore:
			default:
				glyph = u.Icons().Folder
			}
			if glyph != nil {
				c := theme.TextDim
				if r.dim {
					c = theme.TextFaint
				}
				icon = func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, glyph, theme.IconInline, c)
				}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return gridLead(gtx, r.id, chevron, icon) }),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return uiview.LabelThenOnBaseline(gtx, u.Area("name:"+r.id, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(labelFont, size, kit.RowInk(gtx, labelColour), r.Label)
								l.MaxLines = 1
								if r.dir != "" {
									return uiview.DrawMarked(gtx, l, v.fileFilter.Marks(r.dir, r.Label))
								}
								return l.Layout(gtx)
							}), func(gtx layout.Context) layout.Dimensions {
								if r.copiesOf != "" || r.kind == rowMore {
									return layout.Dimensions{}
								}
								count := r.countText
								if count == "" {
									count = kit.Plural(r.count, "file", "files")
								}
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)
							}, func(gtx layout.Context) layout.Dimensions {
								return u.TreeTag(gtx, "pr-tag:"+r.id+":"+r.tag, r.tag, r.tagAccent)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if r.madeOf == "" {
								return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
							}
							return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.madeOf)
								l.MaxLines = 1
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, l.Layout)
							})
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.HiddenHint(gtx, "pr-hidden:"+r.id, r.hiddenUnder)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(r.files) == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						u.ListRowButton(PullsList, &st.eye, "Reviewed", lead && !multi && u.FocusArea() == v.Area())
						return u.HeaderEye(gtx, &st.eye, "pr-reviewed-dir:"+r.id, marks, st.click.Hovered() || st.eye.Hovered())
					})
				}),
				layout.Rigid(u.Stats(r.added, r.deleted)),
			)
		})
	})
}

func (v *PullsView) headerMenu(u *ShipView, gtx layout.Context, wt core.Worktree, r prTreeRow, multi bool, marks uiview.MarkState) []menus.MenuItem {
	if multi {
		return v.selectionMenu(u, wt)
	}
	files := r.files
	mark := func() { v.markFiles(u, wt, files, true) }
	unmark := func() { v.markFiles(u, wt, files, false) }
	if r.reason != "" {
		return u.RuleMenu(gtx, r.reason, uiview.HeaderMenu("group", "All", len(files), marks != uiview.MarksNone, mark, unmark)...)
	}
	folds := []menus.MenuItem{
		{Id: "pr-expand-all", Label: "Expand All", Hint: u.Hint(keymap.ExpandAll), Of: keymap.ExpandAll, Action: func() { v.FoldAll(false) }},
		{Id: "pr-collapse-all", Label: "Collapse All", Hint: u.Hint(keymap.CollapseAll), Of: keymap.CollapseAll, Action: func() { v.FoldAll(true) }},
	}
	if r.isTier {
		return uiview.HeaderMenu("tier", fmt.Sprintf("All in “%s”", r.Label), len(files), marks != uiview.MarksNone, mark, unmark, folds...)
	}
	extra := append(folds, menus.MenuItem{Id: "dir-copy-path", Label: "Copy Path", Action: func() { u.SetPendingCopy(strings.TrimSuffix(r.dir, "/")) }},
		u.MarkDirectoryItem(r.dir, v.markChange))
	if v.BranchFilesDeletable() {
		extra = append(extra, u.ShellHereItem(wt, r.dir), u.FinderItem(wt, r.dir), u.DeleteItem("dir-delete", keymap.DeleteBranchFiles, wt.ID, u.DeletableFiles(wt.ID, rowFiles(files)), func() { u.DeleteTreeFiles(wt, files) }))
	}
	return uiview.HeaderMenu("dir", "Directory", len(files), marks != uiview.MarksNone, mark, unmark, extra...)
}

func (v *PullsView) selectionMenu(u *ShipView, wt core.Worktree) []menus.MenuItem {
	files := v.SelectedFiles(wt)
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	items := []menus.MenuItem{
		{Id: "selection-head", Label: kit.Plural(len(files), "file", "files") + " selected", Disabled: true},
		menus.Separator(),
		{Id: "selection-mark-reviewed", Label: "Mark as Reviewed", Hint: u.Hint(keymap.MarkReviewed), Of: keymap.MarkReviewed, Action: func() { v.markFiles(u, wt, files, true) }},
		{Id: "selection-mark-not-reviewed", Label: "Mark as Not Reviewed", Action: func() { v.markFiles(u, wt, files, false) }},
		u.MarkSelectionItem(paths, v.markChange),
		menus.Separator(),
		{Id: "selection-copy-paths", Label: "Copy Paths", Action: func() { u.SetPendingCopy(uiview.JoinPaths(paths)) }},
	}
	if v.BranchFilesDeletable() {
		items = append(items, u.DeleteItem("selection-delete", keymap.DeleteBranchFiles, wt.ID, u.DeletableFiles(wt.ID, rowFiles(files)), func() { u.DeleteTreeFiles(wt, files) }))
	}
	return items
}

func rowFiles(rows []uiview.PrFileRow) []gitdiff.File {
	out := make([]gitdiff.File, len(rows))
	for i, r := range rows {
		out[i] = r.File
		out[i].Path = r.Path
	}
	return out
}

func (v *PullsView) markChange() uiview.MarkChange {
	c := uiview.MarkChange{Files: make([]gitdiff.File, 0, len(v.byPath)), Scores: make(map[string]review.Score, len(v.byPath))}
	for p, r := range v.byPath {
		c.Files = append(c.Files, r.File)
		c.Scores[p] = r.Score
	}
	return c
}

func (v *PullsView) TreeShown() bool { return v.treeFrame == v.Frame && len(v.Rows) > 0 }

func (v *PullsView) treeOwner(wt core.Worktree) string { return string(wt.ID) + ":" + v.Src.Id() }

func (v *PullsView) rowIDs() []string {
	ids := make([]string, len(v.Rows))
	for i, r := range v.Rows {
		ids[i] = r.id
	}
	return ids
}

func (v *PullsView) leadID(wt core.Worktree) string {
	if p := v.Src.Selected(wt); p != "" {
		return "pr-file:" + p
	}
	return ""
}

func (v *PullsView) cursorID(wt core.Worktree) string {
	if v.dirCursor.id != "" && v.dirCursor.file == v.Src.Selected(wt) {
		return v.dirCursor.id
	}
	return v.leadID(wt)
}

func (v *PullsView) cursorOn(wt core.Worktree, id string) {
	v.dirCursor = dirCursor{id: id, file: v.Src.Selected(wt)}
}

func (v *PullsView) headerFiles(wt core.Worktree) ([]uiview.PrFileRow, bool) {
	id := v.cursorID(wt)
	for _, r := range v.Rows {
		if r.id == id && r.kind != RowFile {
			return r.files, true
		}
	}
	return nil, false
}

func (v *PullsView) SelectedFiles(wt core.Worktree) []uiview.PrFileRow {
	seen := map[string]bool{}
	var out []uiview.PrFileRow
	add := func(f uiview.PrFileRow) {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f)
		}
	}
	if v.Sel.Active(v.treeOwner(wt)) {
		for _, r := range v.Rows {
			if !v.Sel.Rows[r.id] {
				continue
			}
			if r.kind == RowFile {
				add(r.file)
				continue
			}
			for _, f := range r.files {
				add(f)
			}
		}
		return out
	}
	if files, ok := v.headerFiles(wt); ok {
		for _, f := range files {
			add(f)
		}
		return out
	}
	if f, ok := v.byPath[v.Src.Selected(wt)]; ok {
		add(f)
	}
	return out
}

func headerMarks(files []uiview.PrFileRow) uiview.MarkState {
	n := 0
	for _, f := range files {
		if f.Mark == core.Reviewed {
			n++
		}
	}
	switch {
	case n == 0:
		return uiview.MarksNone
	case n == len(files):
		return uiview.MarksAll
	}
	return uiview.MarksSome
}

func (v *PullsView) markFiles(u *ShipView, wt core.Worktree, files []uiview.PrFileRow, on bool) {
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	var targets []uiview.MarkTarget
	for _, p := range v.plan.WithCopies(paths) {
		targets = append(targets, u.treeTarget(wt, v.Src, p, v.insights.Hashes[p], v.contents[p]))
	}
	u.MarkMany(wt, targets, on)
}

func (u *ShipView) treeTarget(wt core.Worktree, src uiview.FileSource, p, hash, content string) uiview.MarkTarget {
	t := uiview.MarkTarget{Key: src.MarkKey(p), Hash: hash, Content: content}
	if src.Branch {
		t.Key = u.BranchMarkKey(wt.ID, src.List, p)
	}
	if src.Carry {
		t.Also = []string{uiview.BranchFileKey(p)}
		if m, ok := wt.Review.MarkFor(p); ok && content != "" && m.Content == content {
			t.Also = append(t.Also, p)
		}
	}
	return t
}

func (v *PullsView) MarkSelectionAndMoveOn(u *ShipView, wt core.Worktree) {
	files := v.SelectedFiles(wt)
	if len(files) == 0 {
		return
	}
	if len(files) == 1 && files[0].AutoReviewed {
		return
	}
	on := len(files) > 1 || files[0].Mark != core.Reviewed
	v.markFiles(u, wt, files, on)
	v.Sel.Clear()
	if !on {
		return
	}
	marked := map[string]bool{}
	for _, f := range files {
		marked[f.Path] = true
	}
	last := -1
	for i, f := range v.Files {
		if marked[f.Path] {
			last = i
		}
	}
	for _, f := range v.Files[last+1:] {
		if f.Mark != core.Reviewed && !marked[f.Path] {
			u.Sink().Push(v.Src.SelectCmd(wt.ID, f.Path, true))
			return
		}
	}
}

func (v *PullsView) FoldAll(fold bool) {
	if v.Folds == nil {
		v.Folds = map[string]bool{}
	}
	if v.fileFilter.Active() {
		v.syncFilterFolds()
		clear(v.filterFolds)
		for _, r := range v.Rows {
			if fold && r.kind == rowDir {
				k := r.id
				if r.openKey != "" {
					k = r.openKey
				}
				v.filterFolds[v.FoldKey(k)] = true
			}
		}
		return
	}
	prefix := v.foldPrefix()
	for k := range v.Folds {
		if strings.HasPrefix(k, prefix) {
			delete(v.Folds, k)
		}
	}
	for _, r := range v.Rows {
		switch {
		case r.openKey != "" && !fold && !strings.HasPrefix(r.id, "hidden:"):
			v.Folds[v.FoldKey(r.openKey)] = true
		case r.kind == rowDir && r.openKey == "" && fold:
			v.Folds[v.FoldKey(r.id)] = true
		}
	}
}

func (v *PullsView) stepRows(u *ShipView, wt core.Worktree, step int, shift bool) {
	cur := uiview.IndexOfString(v.rowIDs(), v.cursorID(wt))
	next := cur + step
	if cur < 0 {
		next = 0
		if step < 0 {
			next = len(v.Rows) - 1
		}
	}
	next = min(max(next, 0), len(v.Rows)-1)
	if next == cur {
		return
	}
	v.moveTo(u, wt, next, shift)
}

func (v *PullsView) moveTo(u *ShipView, wt core.Worktree, next int, shift bool) {
	owner := v.treeOwner(wt)
	r := v.Rows[next]
	if shift {
		v.Sel.Extend(owner, v.cursorID(wt), v.rowIDs(), r.id)
	} else {
		v.Sel.Reset(owner, r.id)
	}
	if r.kind == RowFile {
		v.dirCursor = dirCursor{}
		u.Sink().Push(v.Src.BrowseCmd(wt.ID, r.file.Path))
	} else {
		v.cursorOn(wt, r.id)
	}
	v.files.List.ScrollTo(next)
}

func (v *PullsView) parentRow(i int) (int, bool) {
	for j := i - 1; j >= 0; j-- {
		if v.Rows[j].Depth < v.Rows[i].Depth {
			return j, true
		}
	}
	return 0, false
}

func (v *PullsView) foldRow(r prTreeRow, fold bool) {
	if r.kind == rowMore {
		v.toggleFold(prTreeRow{id: r.copiesOf, openKey: "all:" + r.copiesOf})
		return
	}
	if r.folded != fold {
		v.toggleFold(r)
	}
}

func (v *PullsView) foldKey(u *ShipView, wt core.Worktree, cur int, right, buttons bool) bool {
	r := v.Rows[cur]
	group := r.kind != RowFile && r.kind != rowMore
	switch {
	case right && (group && r.folded || r.kind == rowMore):
		v.foldRow(r, false)
	case right:
		return buttons && u.EnterRowButtons(PullsList)
	case group && !r.folded:
		v.foldRow(r, true)
	default:
		up, ok := v.parentRow(cur)
		if !ok {
			return false
		}
		v.moveTo(u, wt, up, false)
	}
	return true
}

func (u *ShipView) StepPulls(step int) bool {
	v := u.Review()
	wt, ok := u.DockWorktree()
	switch {
	case !ok:
		return false
	case v.ListShown():
		v.keys.step(v.ShownList(), step)
	case v.TreeShown():
		v.stepRows(u, wt, step, false)
	default:
		return false
	}
	return true
}

const PullsList = "pulls"

func (u *ShipView) NavigatePulls(e key.Event, buttons bool) bool {
	if u.FocusArea() == uiview.AreaBranch && u.NavigateHistory(e) {
		return true
	}
	v := u.Review()
	if u.NavigateCommits(v, e) {
		return true
	}
	wt, ok := u.DockWorktree()
	if ok && v.ListShown() && v.keys.key(v.ShownList(), e) {
		return true
	}
	if ok && v.ListShown() && e.Name == key.NameRightArrow && e.Modifiers == 0 {
		return buttons && u.EnterRowButtons(PullsList)
	}
	if !ok || !v.TreeShown() {
		if e.Name == key.NameReturn && e.Modifiers == 0 {
			u.SetFocusArea(uiview.AreaPane)
			u.SetFocusedTab("")
			return true
		}
		return false
	}
	owner := v.treeOwner(wt)
	if e.Name == "A" && e.Modifiers.Contain(keymap.Shortcut()) {
		v.Sel.All(owner, v.rowIDs())
		return true
	}
	shift := e.Modifiers.Contain(key.ModShift)
	if !shift && e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameUpArrow:
		v.stepRows(u, wt, -1, shift)
	case key.NameDownArrow:
		v.stepRows(u, wt, 1, shift)
	case key.NameLeftArrow, key.NameRightArrow:
		cur := uiview.IndexOfString(v.rowIDs(), v.cursorID(wt))
		if shift || cur < 0 {
			return false
		}
		return v.foldKey(u, wt, cur, e.Name == key.NameRightArrow, buttons)
	case key.NameReturn:
		if shift {
			return false
		}
		if cur := uiview.IndexOfString(v.rowIDs(), v.cursorID(wt)); cur >= 0 && v.Rows[cur].kind != RowFile {
			r := v.Rows[cur]
			v.foldRow(r, !r.folded)
			return true
		}
		if p := v.Src.Selected(wt); p != "" {
			u.Sink().Push(v.Src.SelectCmd(wt.ID, p, true))
		}
		u.SetFocusArea(uiview.AreaPane)
		u.SetFocusedTab("")
	default:
		return false
	}
	return true
}

func (v *PullsView) layoutFileRow(u *ShipView, gtx layout.Context, wt core.Worktree, tr prTreeRow) layout.Dimensions {
	r, depth, name := tr.file, tr.Depth, tr.Label
	id := "pr-file:" + r.Path
	st := v.state(id)
	src := v.Src
	owner := v.treeOwner(wt)
	toggleMark := func() {
		if r.AutoReviewed {
			return
		}
		on := r.Mark != core.Reviewed
		v.markFiles(u, wt, []uiview.PrFileRow{r}, on)
		if on && r.Path == src.Selected(wt) {
			v.moveOnFrom(u, wt, src, r.Path)
		}
	}
	eyed := st.eye.Clicked(gtx)
	cl, clicked := st.click.Update(gtx)
	if eyed && v.guard.Holds(gtx.Now) {
		eyed, clicked = false, false
	}
	scoped := !ScopeOf(wt, src).All()
	if clicked {
		v.dirCursor = dirCursor{}
	}
	switch {
	case eyed && scoped:
	case eyed:
		toggleMark()
	case clicked && cl.Modifiers.Contain(keymap.Shortcut()):
		v.Sel.Toggle(owner, v.cursorID(wt), id)
		if v.Sel.Rows[id] {
			u.Sink().Push(src.SelectCmd(wt.ID, r.Path, true))
		}
		u.SetFocusArea(v.Area())
	case clicked && cl.Modifiers.Contain(key.ModShift):
		v.Sel.Extend(owner, v.cursorID(wt), v.rowIDs(), id)
		u.Sink().Push(src.SelectCmd(wt.ID, r.Path, true))
		u.SetFocusArea(v.Area())
	case clicked:
		v.Sel.Reset(owner, id)
		u.Sink().Push(src.SelectCmd(wt.ID, r.Path, true))
		u.SetFocusArea(v.Area())
	}
	selected := v.cursorID(wt) == id
	multi := v.Sel.Has(owner, id)
	items := func() []menus.MenuItem {
		if multi {
			return v.selectionMenu(u, wt)
		}
		items := []menus.MenuItem{
			{Id: "pr-file-show-diff", Label: "Show Diff", Hint: u.Hint(keymap.ShowDiff), Of: keymap.ShowDiff, Action: func() {
				u.Sink().Push(src.SelectCmd(wt.ID, r.Path, true))
			}},
			{Id: "pr-file-mark-reviewed", Label: "Mark Reviewed", Hint: u.Hint(keymap.MarkReviewed), Of: keymap.MarkReviewed, Action: toggleMark},
			menus.Separator(),
			{Id: "pr-file-copy-path", Label: "Copy Path", Action: func() { u.SetPendingCopy(r.Path) }},
			menus.Separator(),
		}
		if v.BranchFilesDeletable() {
			items = append(items, u.DeleteItem("pr-file-delete", keymap.DeleteBranchFiles, wt.ID, u.DeletableFiles(wt.ID, []gitdiff.File{r.File}), func() { u.DeleteTreeFiles(wt, []uiview.PrFileRow{r}) }), menus.Separator())
		}
		return append(items, u.MarkItems(r.Path, r.Score, v.markChange)...)
	}
	loose := src.Branch && src.List == core.BranchAll && v.loose[r.Path] != ""
	kindColour := theme.TextDim
	switch r.File.Kind {
	case gitdiff.Unmerged:
		kindColour = theme.Danger
	case gitdiff.Added:
		kindColour = theme.PROpen
	case gitdiff.Deleted:
		kindColour = theme.PRClosed
	case gitdiff.Renamed:
		kindColour = theme.Accent
	}
	nameColour := theme.Text
	if tr.dim || tr.copyRow || r.Mark == core.Reviewed {
		nameColour = theme.TextFaint
	}
	face := func(gtx layout.Context) layout.Dimensions {
		return u.TreeRowQuietAt(gtx, &st.click, id, selected, multi, u.FocusArea() == v.Area(), RowTint(r.Score.Kind), theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gridInset(depth) + theme.IconToolbar, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						marks := func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min.X = gtx.Dp(14)
									return u.Label(theme.FontMono, theme.TextSizeSmall, kit.RowInk(gtx, kindColour), string(r.File.Kind)).Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if (r.Score.Points == 0 && r.Score.Tier == 0) || !u.RoomForBars() {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.importanceBar(gtx, r.Score)
									})
								}),
							)
						}
						return u.scoreHover(gtx, &st.tip, &st.links, r.Path, r.Score, r.Mark, v.markChange, marks)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !tr.copyRow {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.FileIcon("pr:"+r.Path, r.Path, theme.IconInline))
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Copies, theme.IconInline, theme.TextFaint)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if tr.copyRow || r.Mark == core.Reviewed || wt.Review.Seen.Has(r.Path, v.contents[r.Path]) {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.unreadDot("pr-file-unread:"+r.Path))
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						tag := uiview.ShortTag(tr.tag, !u.RoomForBars())
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return uiview.LabelThen(gtx, func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUI, theme.TextSize, kit.RowInk(gtx, nameColour), name)
									l.MaxLines = 1
									return uiview.DrawMarked(gtx, l, v.fileFilter.Marks(r.Path, name))
								}, func(gtx layout.Context) layout.Dimensions {
									return u.TreeTag(gtx, "pr-tag:file:"+r.Path+":"+tr.tag, tag, tr.tagAccent)
								})
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								dir := path.Dir(r.Path)
								if !tr.flat || dir == "." {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								dirColour := theme.TextDim
								if nameColour == theme.TextFaint {
									dirColour = theme.TextFaint
								}
								l := u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, dirColour), dir)
								l.MaxLines = 1
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, l.Layout)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						n, _ := u.ThreadCounts(wt.ID, src.Context(), r.Path)
						return u.CommentCount(gtx, "pr-file-batch:"+r.Path, n, theme.Batch)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if r.Threads == 0 {
							return layout.Dimensions{}
						}
						c := theme.TextDim
						if r.Open > 0 {
							c = theme.CheckPending
						}
						sentence := kit.Plural(r.Threads, "review thread", "review threads") + " on this file"
						if r.Open > 0 {
							sentence += ", " + uiview.Itoa(r.Open) + " not resolved"
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.IconCount(gtx, fmt.Sprintf("pr-file-threads:%s:%d", r.Path, r.Open), u.Icons().Comment, r.Threads, c, sentence)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !loose {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.TextTip(gtx, "pr-file-uncommitted:"+r.Path, "Not committed", u.Area("pr-file-uncommitted:"+r.Path, func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().Uncommitted, theme.IconInline, kit.RowInk(gtx, theme.TextDim))
							}))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							u.ListRowButton(PullsList, &st.eye, "Reviewed", id == v.cursorID(wt) && !v.Sel.Active(owner) && u.FocusArea() == v.Area())
							if scoped {
								return u.Tipped(gtx, "tip:scoped-eye", "Reviewed marks apply to all commits", func(gtx layout.Context) layout.Dimensions {
									return st.eye.Layout(gtx, kit.Labelled("pr-file-reviewed:"+r.Path+":scoped", func(gtx layout.Context) layout.Dimensions {
										return kit.SmallIconColour(gtx, u.Icons().Eye, theme.IconInline, theme.Border)
									}))
								})
							}
							return u.Ringed(gtx, &st.eye, kit.ButtonRadius(gtx)/2, func(gtx layout.Context) layout.Dimensions {
								return st.eye.Layout(gtx, kit.Labelled("pr-file-reviewed:"+r.Path+markSuffix(r.Mark), func(gtx layout.Context) layout.Dimensions {
									return kit.SmallIconColour(gtx, u.Icons().Eye, theme.IconInline, u.markColour(r.Mark, st.click.Hovered() || st.eye.Hovered()))
								}))
							})
						})
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.fileStats(r.File)),
				)
			})
		})
	}
	if selected {
		v.keyTree = keyRowTree{frame: v.Frame, name: r.Path, menu: items}
	}
	if selected && !multi && u.FocusArea() == v.Area() {
		row := face
		face = func(gtx layout.Context) layout.Dimensions {
			return u.scoreUnderKeys(gtx, &st.keyTip, &st.tip, r.Path, r.Score, r.Mark, row)
		}
	}
	return st.menu.LayoutLazy(u.MenusOf(), gtx, face, items)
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

func (u *ShipView) PrDiffActive(wt core.Worktree) bool {
	return wt.PR.InDiff && wt.PR.Number > 0 && u.Pulls() != nil
}

func (u *ShipView) TreeSourceFor(wt core.Worktree) (uiview.FileSource, string, bool) {
	switch {
	case wt.PR.Branch.History.InDiff && u.Commits() != nil:
		h := wt.PR.Branch.History
		return uiview.FileSource{Commit: h.DiffOID, Window: true}, h.DiffPath, true
	case u.BranchDiffActive(wt):
		return uiview.FileSource{Branch: true, List: u.BranchList(wt)}, wt.PR.Branch.Selected, true
	case u.PrDiffActive(wt):
		src := uiview.FileSource{Number: wt.PR.Number}
		if u.Pulls() != nil {
			if pr, ok := u.Pulls().PRForBranch(wt.ID); ok && pr.Number == wt.PR.Number {
				src.Carry = true
			}
		}
		return src, wt.PR.Selected, true
	}
	return uiview.FileSource{}, "", false
}

func (u *ShipView) TreeHashes(wt core.Worktree, src uiview.FileSource) map[string]string {
	switch {
	case src.Commit != "":
		if u.Commits() == nil {
			return nil
		}
		ins, _ := u.Commits().CommitInsights(wt.ID, src.Commit)
		return ins.Hashes
	case src.Branch && u.Branches() != nil:
		ins, _ := u.Branches().BranchInsights(wt.ID, src.List)
		return ins.Hashes
	case !src.Branch && u.Pulls() != nil:
		ins, _ := u.Pulls().PRInsights(wt.ID, src.Number)
		return ins.Hashes
	}
	return nil
}

func (u *ShipView) MarkSelectedTreeReviewed(wt core.Worktree) {
	src, sel, ok := u.TreeSourceFor(wt)
	if !ok || sel == "" {
		return
	}
	hash, content := u.TreeHashes(wt, src)[sel], u.TreeContent(wt, src, sel)
	on := u.TreeMark(wt, src, sel, hash, content) != core.Reviewed
	v := u.ReviewOf(src)
	if v.Src == src {
		if f, ok := v.byPath[sel]; ok && f.AutoReviewed {
			return
		}
		v.markFiles(u, wt, []uiview.PrFileRow{{Path: sel}}, on)
	} else {
		u.MarkMany(wt, []uiview.MarkTarget{u.treeTarget(wt, src, sel, hash, content)}, on)
	}
	if !on || v.Src != src {
		return
	}
	v.moveOnFrom(u, wt, src, sel)
}

func (v *PullsView) moveOnFrom(u *ShipView, wt core.Worktree, src uiview.FileSource, path string) {
	after := false
	for _, r := range v.Files {
		if r.Path == path {
			after = true
			continue
		}
		if after && r.Mark != core.Reviewed {
			u.Sink().Push(src.SelectCmd(wt.ID, r.Path, true))
			return
		}
	}
}

func (u *ShipView) StepTreeFile(wt core.Worktree, step int) {
	src, sel, ok := u.TreeSourceFor(wt)
	v := u.ReviewOf(src)
	files := v.Files
	if !ok || len(files) == 0 || v.Src != src {
		return
	}
	cur := -1
	for i, r := range files {
		if r.Path == sel {
			cur = i
		}
	}
	next := min(max(cur+step, 0), len(files)-1)
	if cur == -1 {
		next = 0
	}
	u.Sink().Push(src.SelectCmd(wt.ID, files[next].Path, true))
}

func (u *ShipView) PrBadgeButton(wt *core.Worktree, m *uiview.PRMarks, named bool) (*widget.Clickable, string) {
	if u.Pulls() == nil {
		return nil, ""
	}
	c, word, tail := (*widget.Clickable)(nil), "", ""
	if _, ok := u.Pulls().PRForBranch(wt.ID); ok {
		c, word = &m.Open, "Open "
	} else if _, ok := u.PrWant(*wt); ok {
		c, word, tail = &m.Suggest, "Create ", "…"
	}
	if c == nil || !named {
		return c, ""
	}
	return c, word + u.WordsOf(wt.ID).PRTitle + tail
}

func (u *ShipView) PrBadge(gtx layout.Context, spaceName string, wt core.Worktree, m *uiview.PRMarks) layout.Dimensions {
	if u.Pulls() == nil {
		return layout.Dimensions{}
	}
	pr, ok := u.Pulls().PRForBranch(wt.ID)
	if !ok {
		return u.prSuggestMark(gtx, spaceName, wt, m)
	}
	if m.Open.Clicked(gtx) {
		u.UnpinTip()
		u.openWorktreePR(wt, pr)
	}
	if m.Link.Clicked(gtx) {
		u.UnpinTip()
		u.openWorktreePR(wt, pr)
	}
	id := fmt.Sprintf("pr-badge:%s/%s:%d", spaceName, wt.Branch, pr.Number)
	ink := func(gtx layout.Context) layout.Dimensions { return u.prBadgeBody(gtx, &m.Open, id, spaceName, wt, pr) }
	if key := u.State().PRKeyOf(wt.ID, pr.Number); u.hasNews(key) {
		body := ink
		ink = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(body),
				kit.Hspace(3),
				layout.Rigid(u.Area(fmt.Sprintf("pr-badge-unread:%s/%s", spaceName, wt.Branch), func(gtx layout.Context) layout.Dimensions { return u.prUnreadDot(gtx, key) })),
			)
		}
	}
	return u.RowMark(gtx, &m.Open, &m.Tip, id, ink)
}

func (u *ShipView) PrCards(spaceName string, wt core.Worktree, m *uiview.PRMarks) (badge, want layout.Widget) {
	if u.Pulls() == nil {
		return nil, nil
	}
	if pr, ok := u.Pulls().PRForBranch(wt.ID); ok {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PrTooltip(gtx, wt.ID, pr) }),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &m.Link, fmt.Sprintf("pr-card-open:%s/%s", spaceName, wt.Branch), "Open "+u.WordsOf(wt.ID).PRTitle)
				}),
			)
		}, nil
	}
	if w, ok := u.PrWant(wt); ok {
		return nil, func(gtx layout.Context) layout.Dimensions { return u.PrWantTooltip(gtx, w, wt.PR.Draft) }
	}
	return nil, nil
}

func (u *ShipView) prBadgeBody(gtx layout.Context, open *widget.Clickable, id, spaceName string, wt core.Worktree, pr forge.PR) layout.Dimensions {
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Ringed(gtx, open, kit.ButtonRadius(gtx), u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return u.slimPRBadge(gtx, spaceName, wt, pr)
		}))
	})
}

func (u *ShipView) changesRequestedMark(spaceName string, wt core.Worktree) layout.Widget {
	return u.Area(fmt.Sprintf("pr-changes-requested:%s/%s", spaceName, wt.Branch), func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, u.Icons().Comment, 12, u.MarkInk(theme.PRClosed))
	})
}

func (u *ShipView) PrTooltip(gtx layout.Context, wt core.ID, pr forge.PR) layout.Dimensions {
	lines := []string{
		u.WordsOf(wt).Ref(pr.Number) + " " + pr.Title,
		fmt.Sprintf("%s · %s → %s", pr.Author, pr.HeadRef, pr.BaseRef),
	}
	if text := ChecksText(pr); text != "" {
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
		children = append(children, layout.Rigid(u.Label(f, theme.TextSizeSmall, c, l).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) pushMenuItem(wt core.Worktree) menus.MenuItem {
	if _, running := u.State().RunningPush(wt.ID); running {
		return menus.MenuItem{Id: "worktree-push", Label: "Push…", Hint: "pushing", Disabled: true}
	}
	return menus.MenuItem{Id: "worktree-push", Label: "Push…", Hint: u.Hint(keymap.Push), Of: keymap.Push, Action: func() { u.Sink().Push(core.RequestPush{WorktreeID: wt.ID}) }}
}

func (u *ShipView) PrMenuItems(sp core.Space, wt core.Worktree) []menus.MenuItem {
	items := []menus.MenuItem{
		{Id: "worktree-commit", Label: "Commit…", Hint: u.Hint(keymap.Commit), Of: keymap.Commit, Action: func() { u.OpenCommitWindow(wt) }},
		u.pushMenuItem(wt),
	}
	switch by := u.DrawnByHand("menu", wt); {
	case by.PR:
	default:
		items = append(items, menus.MenuItem{Id: "worktree-ship", Label: by.Label, Hint: u.Hint(keymap.ShipStart), Of: keymap.ShipStart, Disabled: by.Why != "", Line: by.Why, Action: func() { u.ShipStart(wt) }})
	}
	if ag, ok := u.shipAgentOf(wt.ID); ok {
		cant := u.AskToShipWhy(wt, ag.ID)
		items = append(items, menus.MenuItem{Id: "worktree-ask-ship", Label: u.ShipRequestOf(wt, ag).Label, Hint: u.Hint(keymap.ShipAsk), Of: keymap.ShipAsk, Disabled: cant != "", Line: cant, Action: func() { u.AskToShip(wt, ag.ID) }})
	}
	if u.Pulls() == nil {
		return items
	}
	w := u.WordsOf(wt.ID)
	if pr, ok := u.Pulls().PRForBranch(wt.ID); ok {
		items = append(items,
			menus.MenuItem{Id: "worktree-open-pr", Label: "Open " + w.PRTitle + " " + w.Ref(pr.Number), Action: func() { u.openWorktreePR(wt, pr) }},
			menus.MenuItem{Id: "worktree-pr-on-github", Label: uiview.OpenOn(w), Hint: u.Hint(keymap.OpenOnGitHub), Of: keymap.OpenOnGitHub, Action: func() { u.Pulls().OpenURL(pr.URL) }},
			u.sendPRMenuItem(wt),
			u.RunWorkflowItem(wt),
		)
		return items
	}
	items = append(items, menus.MenuItem{Id: "worktree-create-pr", Label: "Create " + w.PRTitle + "…", Hint: u.Hint(keymap.CreatePullRequest), Of: keymap.CreatePullRequest, Action: func() { u.OpenCreatePR(wt) }},
		u.sendPRMenuItem(wt), u.RunWorkflowItem(wt))
	if item, ok := u.prSuggestMenuItem(wt); ok {
		items = append(items, item)
	}
	return items
}

func (u *ShipView) openWorktreePR(wt core.Worktree, pr forge.PR) {
	u.Sink().Push(core.OpenWorktree{ID: wt.ID})
	u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: pr.Number, Title: pr.Title})
	u.ShowToolWindow(uiview.TwPulls)
}

func (u *ShipView) onGitHub(wt core.Worktree) string {
	if u.Pulls() == nil {
		return ""
	}
	if k, ok := u.keyPR(true); ok && k.pr.URL != "" {
		return k.pr.URL
	}
	if wt.PR.Number > 0 {
		if d, ok := u.Pulls().PRDetail(wt.ID, wt.PR.Number); ok && d.PR.URL != "" {
			return d.PR.URL
		}
	}
	if pr, ok := u.Pulls().PRForBranch(wt.ID); ok {
		return pr.URL
	}
	if list, ok := u.Pulls().PullRequests(wt.ID); ok && list.Repo.Name != "" {
		return list.Repo.URL() + "/tree/" + wt.Branch
	}
	return ""
}

func (u *ShipView) OpenOnGitHub() {
	if wt, ok := u.State().ActiveWorktree(); ok {
		if url := u.onGitHub(wt); url != "" {
			u.Pulls().OpenURL(url)
		}
	}
}

func (u *ShipView) OpenOnGitHubWhy(wt core.Worktree) string {
	if u.onGitHub(wt) != "" {
		return ""
	}
	return NoPRFor(wt) + ", and " + u.RepoNotRead(wt.ID)
}

func (u *ShipView) RepoNotRead(wt core.ID) string {
	return "bento hasn't read the space's repository on " + u.WordsOf(wt).Site + " yet: sign in in the Pull Requests panel, or wait for its list"
}

func (u *ShipView) slimPRBadge(gtx layout.Context, spaceName string, wt core.Worktree, pr forge.PR) layout.Dimensions {
	icon := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if !u.State().Settings.Freshness.ShowsPRNumbers() {
			return kit.SmallIconColour(gtx, u.Icons().Pr, 12, u.MarkInk(PrColour(pr)))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Pr, 12, u.MarkInk(PrColour(pr)))
			}),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, u.MarkInk(theme.TextDim), u.WordsOf(wt.ID).Ref(pr.Number)).Layout),
		)
	})
	level := ChecksLevel(pr)
	var mark layout.Widget
	switch {
	case level == "BLOCKING":
		_, colour := u.checksGlyph(level)
		mark = func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().CheckFail, 12, u.MarkInk(colour))
		}
	case pr.ReviewDecision == "CHANGES_REQUESTED":
		mark = u.changesRequestedMark(spaceName, wt)
	case level == "WEAK", level == "CANCELLED":
		ic, colour := u.checksGlyph(level)
		mark = func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, ic, 12, u.MarkInk(colour))
		}
	case pr.ReviewDecision == "APPROVED":
		mark = u.Area(fmt.Sprintf("pr-approved:%s/%s", spaceName, wt.Branch), func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().CheckOK, 12, u.MarkInk(theme.PROpen))
		})
	}
	if mark == nil {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, icon)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, icon, kit.Hspace(2), layout.Rigid(mark))
}

func (v *PullsView) layoutBranchReview(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) layout.Dimensions {
	merged, isMerged := u.MergedPR(wt.ID)
	if v.openMerged.Clicked(gtx) && isMerged {
		u.OpenMergedPR(wt, merged)
	} else if v.createPR.Clicked(gtx) && !isMerged {
		u.OpenCreatePR(wt)
	}
	v.pressLists(u, gtx, wt)
	src := uiview.FileSource{Branch: true, List: u.BranchList(wt)}
	ch, filesOK := u.Branches().BranchChanges(wt.ID, src.List)
	ins, _ := u.Branches().BranchInsights(wt.ID, src.List)
	v.loose = u.LooseFiles(wt.ID)
	v.openDir = ""
	if u.BranchDiffActive(wt) {
		v.openDir = wt.PR.Branch.Selected
	}
	ch, filesOK = u.ScopedChanges(wt, src, ch, filesOK)
	v.handleSort(u, gtx)
	v.filterInput(u, gtx, wt, src)
	v.buildFiles(u, wt, src, nil, ch, ins)
	branchPR, hasPR := forge.PR{}, false
	if u.Pulls() != nil {
		branchPR, hasPR = u.Pulls().PRForBranch(wt.ID)
	}
	if v.openInHost.Clicked(gtx) && hasPR {
		u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: branchPR.Number, Title: branchPR.Title, As: core.TabPR, Quiet: true})
		u.ShowToolWindow(uiview.TwPulls)
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.branchHeader(u, gtx, wt, info, src.List) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.branchTroubles(u, gtx, wt, info) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.changedLines(u, gtx, wt, src.List) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !hasPR {
					return layout.Dimensions{}
				}
				return v.branchPRLine(u, gtx, wt, branchPR)
			}),
		)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		switch {
		case !filesOK && src.List == core.BranchUncommitted && info.DiskErr != "":
			return layout.Dimensions{Size: gtx.Constraints.Max}
		case !filesOK:
			return u.LoadingHint(gtx, "Reading the branch…", u.readLoad(wt.ID, "git is reading", "the branch", "load/branch"))
		case len(ch.Files) == 0:
			return v.nothingListed(u, gtx, wt, info, src.List)
		case v.fileFilter.Active() && len(v.Rows) == 0:
			return u.TreeFilterEmpty(gtx, v.fileFilter, v.FilterID())
		}
		return v.fileList(u, gtx, wt)
	}
	foot := func(gtx layout.Context) layout.Dimensions {
		return v.branchFoot(u, gtx, wt, info, merged, isMerged, hasPR)
	}
	v.info = info
	return v.layoutReview(u, gtx, wt, src, forge.Detail{}, head, body, foot)
}

func (u *ShipView) prPlaces(open func(core.ID)) []menus.MenuItem {
	st := u.State()
	if len(st.Settings.RemEnvs) == 0 {
		return nil
	}
	items := []menus.MenuItem{{Id: "pr-checkout:This Mac", Label: "This Mac", Action: func() { open("") }}}
	sp, _ := u.DockSpace()
	for _, h := range st.Settings.RemEnvs {
		it := menus.MenuItem{Id: "pr-checkout:" + h.Name, Label: h.Name, Action: func() { open(h.ID) }}
		if why := st.RemEnvPlaceWhy(h, sp.ID, u.Now()); why != "" {
			w, _, _ := strings.Cut(why, ":")
			id := h.ID
			it.Faint, it.Line = true, strings.TrimSpace(w)
			it.Action = func() { u.Sink().Push(core.OpenRemEnv{ID: id}) }
		}
		items = append(items, it)
	}
	return items
}
