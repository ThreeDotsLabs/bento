package shipview

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type issueFilter int

const (
	issuesOpen issueFilter = iota
	issuesClosed
	issuesMine
)

type IssuesView struct {
	tab, newIssue      widget.Clickable
	open, closed, mine widget.Clickable
	filter             issueFilter
	List               widget.List
	rows               map[int]*issueRow
	Frame              int
}

type issueRow struct {
	click widget.Clickable
	menu  menus.Menu
}

func (v *IssuesView) row(n int) *issueRow {
	if v.rows == nil {
		v.rows = map[int]*issueRow{}
	}
	r, ok := v.rows[n]
	if !ok {
		r = &issueRow{}
		r.menu.Area.Activation = pointer.ButtonSecondary
		v.rows[n] = r
	}
	return r
}

func issuesTabWhy(list forge.IssueList, state string, repo forge.Repo, w forge.Words) string {
	if state == "" && !list.Enabled && repo.Owner != "" {
		return "Issues are turned off for " + repo.String() + " on " + w.Site
	}
	return ""
}

func (v *PullsView) issuesTabItem(u *ShipView, gtx layout.Context, wt core.Worktree, on bool, repo forge.Repo) layout.Dimensions {
	var list forge.IssueList
	w := u.WordsOf(wt.ID)
	state := "not signed in to " + w.Site
	if u.Pulls() != nil {
		list, state = u.Pulls().Issues(wt.ID, forge.IssuesOpen)
	}
	why := issuesTabWhy(list, state, repo, w)
	content := func(gtx layout.Context) layout.Dimensions {
		f, c := theme.FontUI, theme.TextDim
		switch {
		case why != "":
			c = theme.TextFaint
		case on:
			f, c = theme.FontUIBold, theme.Text
		}
		return layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(f, theme.TextSizeNote, c, "Issues").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if state != "" || why != "" {
						return layout.Dimensions{}
					}
					sentence := kit.Plural(list.Total, "issue is", "issues are") + " open in " + repo.String()
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.TextTip(gtx, "pulls:tab-issues:count", sentence, u.Area("pulls:tab-issues:count", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.Itoa(list.Total)).Layout))
					})
				}),
			)
		})
	}
	if why != "" {
		return u.Tipped(gtx, "pulls:tab-issues:disabled", why, u.Area("pulls:tab-issues:disabled", content))
	}
	return v.Issues.tab.Layout(gtx, kit.Labelled("pulls:tab-issues", func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := content(gtx)
		call := m.Stop()
		if v.Issues.tab.Hovered() && !on {
			kit.FillRectAt(gtx, image.Rect(0, 0, dims.Size.X, dims.Size.Y), theme.Hover)
		}
		call.Add(gtx.Ops)
		if on {
			kit.FillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X, dims.Size.Y), theme.Accent)
		}
		return dims
	}))
}

func (v *PullsView) newIssueButton(u *ShipView, gtx layout.Context, wt core.Worktree, hasWT bool) layout.Dimensions {
	if v.Issues.newIssue.Clicked(gtx) && hasWT {
		u.CountAction(keymap.NewIssue, analytics.Click)
		u.OpenNewIssue(wt)
	}
	return u.ActionTip(gtx, "pulls:new-issue", "New Issue…", keymap.NewIssue, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &v.Issues.newIssue, "pulls:new-issue", u.Icons().Add, false, 22)
	})
}

func (v *PullsView) layoutIssues(u *ShipView, gtx layout.Context, wt core.Worktree, auth forge.AuthState, repo forge.Repo, viewer string) layout.Dimensions {
	iv := &v.Issues
	iv.Frame = v.Frame
	iv.List.Axis = layout.Vertical
	switch {
	case u.Pulls() == nil:
		return u.EmptyHint(gtx, u.WordsOf(wt.ID).Site+" is not connected.")
	case !auth.Checked:
		return u.LoadingHint(gtx, "Checking the "+u.WordsOf(wt.ID).Site+" sign-in…")
	case !auth.LoggedIn:
		return v.layoutLogin(u, gtx, auth)
	}
	if iv.open.Clicked(gtx) {
		iv.filter = issuesOpen
	}
	if iv.closed.Clicked(gtx) {
		iv.filter = issuesClosed
	}
	if iv.mine.Clicked(gtx) {
		iv.filter = issuesMine
	}
	open, openState := u.Pulls().Issues(wt.ID, forge.IssuesOpen)
	list, state := open, openState
	if iv.filter == issuesClosed {
		list, state = u.Pulls().Issues(wt.ID, forge.IssuesClosed)
	}
	chips := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := "Open"
					if openState == "" {
						label = fmt.Sprintf("Open %d", open.Total)
					}
					return u.TextTip(gtx, "issues:filter-open", kit.Plural(open.Total, "issue is", "issues are")+" open in "+repo.String(), func(gtx layout.Context) layout.Dimensions {
						return u.Chip(gtx, &iv.open, "issues:filter-open", label, iv.filter == issuesOpen)
					})
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Chip(gtx, &iv.closed, "issues:filter-closed", "Closed", iv.filter == issuesClosed)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.TextTip(gtx, "issues:filter-mine", "Open issues assigned to you or opened by you", func(gtx layout.Context) layout.Dimensions {
						return u.Chip(gtx, &iv.mine, "issues:filter-mine", "Mine", iv.filter == issuesMine)
					})
				}),
			)
		})
	}
	body := func(gtx layout.Context) layout.Dimensions {
		switch {
		case state == "reading":
			return u.LoadingHint(gtx, "Reading issues…")
		case state != "" && len(list.Issues) == 0:
			return u.Area("issues:error", func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Pad).Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, uiview.UpperFirst(state)).Layout)
			})(gtx)
		}
		issues := list.Issues
		if iv.filter == issuesMine {
			issues = slices.DeleteFunc(slices.Clone(issues), func(i forge.IssueSummary) bool {
				return !(strings.EqualFold(i.Author, viewer) || slices.ContainsFunc(i.Assignees, func(a string) bool { return strings.EqualFold(a, viewer) }))
			})
		}
		if len(issues) == 0 {
			switch iv.filter {
			case issuesClosed:
				return u.EmptyHint(gtx, "No closed issues in "+repo.String()+".")
			case issuesMine:
				return u.EmptyHint(gtx, "No open issues of yours in "+repo.String()+".")
			}
			return u.EmptyHint(gtx, "No open issues in "+repo.String()+".")
		}
		return kit.LayoutList(gtx, &iv.List.List, len(issues), func(gtx layout.Context, i int) layout.Dimensions {
			return v.issueRow(u, gtx, wt, repo.String(), issues[i])
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(chips),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if state == "" || len(list.Issues) == 0 || state == "reading" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, u.Area("issues:error", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, uiview.UpperFirst(state)).Layout))
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Flexed(1, body),
	)
}

func issueMeta(gtxNow func() string, i forge.IssueSummary) string {
	parts := []string{i.Author}
	if i.State == "CLOSED" {
		parts = append(parts, closedWords(i.StateReason))
	}
	if len(i.Labels) > 0 {
		names := make([]string, len(i.Labels))
		for j, l := range i.Labels {
			names[j] = l.Name
		}
		parts = append(parts, strings.Join(names, ", "))
	}
	if i.Milestone != "" {
		parts = append(parts, i.Milestone)
	}
	if len(i.Assignees) > 0 {
		parts = append(parts, "→ "+strings.Join(i.Assignees, ", "))
	}
	if ago := gtxNow(); ago != "" {
		parts = append(parts, ago)
	}
	return strings.Join(parts, " · ")
}

func closedWords(reason string) string {
	switch reason {
	case "NOT_PLANNED":
		return "closed as not planned"
	case "DUPLICATE":
		return "closed as a duplicate"
	}
	return "closed"
}

func IssueLink(repo string, n int) string {
	return fmt.Sprintf("https://github.com/%s/issues/%d", repo, n)
}

func (u *ShipView) issueInFrontIs(repo string, n int) bool {
	tab, ok := u.State().ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return false
	}
	p := tab.Active()
	if p.Kind != core.PaneGitHub || p.PR > 0 {
		return false
	}
	link := strings.ToLower(strings.TrimSuffix(p.Link, "/"))
	repo = strings.ToLower(repo)
	return link == fmt.Sprintf("%s#%d", repo, n) || strings.HasSuffix(link, fmt.Sprintf("/%s/issues/%d", repo, n))
}

func (v *PullsView) issueRow(u *ShipView, gtx layout.Context, wt core.Worktree, repo string, i forge.IssueSummary) layout.Dimensions {
	r := v.Issues.row(i.Number)
	link := i.URL
	if link == "" {
		link = IssueLink(repo, i.Number)
	}
	if r.click.Clicked(gtx) {
		u.Sink().Push(core.OpenGitHubLink{Link: link})
		u.SetFocusArea(uiview.AreaPulls)
	}
	id := fmt.Sprintf("issue:%d", i.Number)
	build := func() []menus.MenuItem { return u.IssueMenuItems(wt, repo, i) }
	return r.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.ClickRowInAt(gtx, &r.click, id, u.issueInFrontIs(repo, i.Number), u.FocusArea() == uiview.AreaPulls, 40, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						c := theme.Accent
						if i.State == "CLOSED" {
							c = theme.TextDim
						}
						return u.Label(theme.FontUIMedium, theme.TextSize, c, fmt.Sprintf("%s #%d", i.Title, i.Number)).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						meta := issueMeta(func() string {
							if i.Updated.IsZero() {
								return ""
							}
							return uiview.Ago(gtx.Now, i.Updated)
						}, i)
						return u.Area(id+":meta", u.Label(theme.FontMono, theme.TextSizeMono, theme.TextFaint, meta).Layout)(gtx)
					}),
				)
			})
		})
	}, build)
}

func (u *ShipView) IssueMenuItems(wt core.Worktree, repo string, i forge.IssueSummary) []menus.MenuItem {
	link := i.URL
	if link == "" {
		link = IssueLink(repo, i.Number)
	}
	w := u.WordsOf(wt.ID)
	sp, _ := u.DockSpace()
	items := []menus.MenuItem{
		{Id: "issue-open", Label: "Open", Action: func() { u.Sink().Push(core.OpenGitHubLink{Link: link}) }},
		{Id: "issue-start-work", Label: "Start Work on This…", Action: func() { u.StartWorkFrom(link) }},
		menus.Separator(),
		{Id: "issue-edit", Label: "Edit Issue", Hint: u.Hint(keymap.IssueEdit), Of: keymap.IssueEdit, Action: func() {
			u.PendingIssueEdit = fmt.Sprintf("%s#%d", repo, i.Number)
			u.Sink().Push(core.OpenGitHubLink{Link: link})
		}},
	}
	if i.State == "CLOSED" {
		items = append(items, menus.MenuItem{Id: "issue-reopen", Label: "Reopen Issue", Hint: u.Hint(keymap.IssueReopen), Of: keymap.IssueReopen, Action: func() {
			u.Sink().Push(core.IssueAction{SpaceID: sp.ID, Repo: repo, Number: i.Number, Kind: core.IssueReopen})
		}})
	} else {
		items = append(items, menus.MenuItem{Id: "issue-close", Label: "Close Issue", Hint: u.Hint(keymap.IssueClose), Of: keymap.IssueClose, Sub: closeIssueItems(func(reason string) {
			u.Sink().Push(core.IssueAction{SpaceID: sp.ID, Repo: repo, Number: i.Number, Kind: core.IssueClose, Reason: reason})
		}, func() {
			u.PendingIssueDuplicate = fmt.Sprintf("%s#%d", repo, i.Number)
			u.Sink().Push(core.OpenGitHubLink{Link: link})
		})})
	}
	return append(items,
		menus.Separator(),
		menus.MenuItem{Id: "issue-open-on-github", Label: uiview.OpenOn(w), Action: func() { u.OpenPage(link) }},
		menus.MenuItem{Id: "issue-copy-url", Label: "Copy URL", Action: func() { u.SetPendingCopy(link) }},
	)
}

func closeIssueItems(close func(reason string), dup func()) []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "issue-close-completed", Label: "Close as Completed", Action: func() { close(core.IssueReasonCompleted) }},
		{Id: "issue-close-not-planned", Label: "Close as Not Planned", Action: func() { close(core.IssueReasonNotPlanned) }},
		{Id: "issue-close-duplicate", Label: "Close as Duplicate of…", Action: dup},
	}
}
