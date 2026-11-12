package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type mergedRow struct {
	number               int
	title, head, by, url string
	at                   time.Time
}

func mergedRowOf(pr core.MergedPR, head string) mergedRow {
	return mergedRow{number: pr.Number, title: pr.Title, head: head, by: pr.By, url: pr.URL, at: pr.MergedAt}
}

func (v *pullsView) layoutMergedList(u *UI, gtx layout.Context, wt core.Worktree, viewer string, showBranch bool) layout.Dimensions {
	var prs []github.PR
	errText, loaded := "", false
	if u.pulls != nil {
		prs, errText, loaded = u.pulls.MergedPRs(wt.ID)
	}
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(v.search.Text()), "#"))
	type row struct {
		header string
		pr     github.PR
	}
	var rows []row
	if branch, ok := u.mergedPR(wt.ID); ok && showBranch {
		rows = append(rows, row{header: "This branch · " + wt.Branch}, row{pr: github.PR{Number: branch.Number, Title: branch.Title, HeadRef: wt.Branch, MergedAt: branch.MergedAt, MergedBy: branch.By, URL: branch.URL}})
	}
	var listed []github.PR
	for _, pr := range prs {
		if len(rows) > 0 && pr.Number == rows[1].pr.Number {
			continue
		}
		hay := strings.ToLower(fmt.Sprintf("#%d %s %s %s %s", pr.Number, pr.Title, pr.HeadRef, pr.Author, pr.MergedBy))
		if q != "" && !strings.Contains(hay, q) {
			continue
		}
		listed = append(listed, pr)
	}
	if len(listed) > 0 {
		rows = append(rows, row{header: "Merged · last 30 days"})
		for _, pr := range listed {
			rows = append(rows, row{pr: pr})
		}
	}
	if len(rows) == 0 {
		switch {
		case !loaded:
			return u.loadingHint(gtx, "Reading what merged in the last 30 days…")
		case errText != "":
			return u.emptyHint(gtx, "The merged pull requests could not be read: "+errText)
		case q != "":
			return u.emptyHint(gtx, "No merged pull requests match.")
		}
		return u.emptyHint(gtx, "Nothing merged in the last 30 days.")
	}
	return layoutList(gtx, &v.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.header != "" {
			return hbar(gtx, 22, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.header).Layout)
			})
		}
		m := mergedRow{number: r.pr.Number, title: r.pr.Title, head: r.pr.HeadRef, by: r.pr.MergedBy, url: r.pr.URL, at: r.pr.MergedAt}
		return v.layoutMergedRow(u, gtx, wt, m, viewer)
	})
}

func (v *pullsView) layoutMergedRow(u *UI, gtx layout.Context, active core.Worktree, m mergedRow, viewer string) layout.Dimensions {
	id := fmt.Sprintf("pr-merged:%d", m.number)
	st := v.state(id)
	open := func() {
		u.sink.Push(core.OpenPR{WorktreeID: active.ID, Number: m.number, Title: m.title, As: core.TabPR})
		u.focusArea = areaPulls
	}
	if st.click.Clicked(gtx) {
		open()
	}
	backing, backed := u.worktreeFor(m.head)
	if m.head == active.Branch {
		backing, backed = active, true
	}
	items := []menuItem{{id: "pr-open", label: "Open in PR Tab", action: open}}
	if m.url != "" && u.pulls != nil {
		url := m.url
		items = append(items, menuItem{id: "pr-open-on-github", label: "Open on GitHub", action: func() { u.pulls.OpenURL(url) }},
			menuItem{id: "pr-copy-url", label: "Copy URL", action: func() { u.pendingCopy = url }})
	}
	if backed {
		items = append(items, separator(), menuItem{id: "pr-remove-worktree", label: "Remove Worktree…", action: func() {
			u.removeWorktree(u.spaceOfWorktree(backing.ID), backing)
		}})
	}
	by := m.by
	if by != "" && by == viewer {
		by = "you"
	}
	return st.menu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.clickRowIn(gtx, &st.click, id, false, areaPulls, 46, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.pr, theme.IconToolbar, theme.PRMerged)
					}),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSize, theme.Text, m.title)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								meta := fmt.Sprintf("#%d · merged", m.number)
								if s := mergedAgo(gtx.Now, m.at); s != "" {
									meta += " " + s
								}
								if by != "" {
									meta += " by " + by
								}
								if backed && backing.ID != active.ID {
									meta += " · " + backing.Branch
								}
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, meta)
								l.MaxLines = 1
								return u.area(id+":meta", l.Layout)(gtx)
							}),
						)
					}),
				)
			})
		})
	}, items)
}

func mergedAgo(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	if d := now.Sub(t); d >= 24*time.Hour {
		return fmt.Sprintf("%d d ago", int(d.Hours()/24))
	}
	return ago(now, t)
}
