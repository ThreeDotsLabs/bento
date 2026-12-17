package shipview

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type mergedRow struct {
	number               int
	title, head, by, url string
	at                   time.Time
}

func mergedRowOf(pr core.MergedPR, head string) mergedRow {
	return mergedRow{number: pr.Number, title: pr.Title, head: head, by: pr.By, url: pr.URL, at: pr.MergedAt}
}

func (v *PullsView) layoutMergedList(u *ShipView, gtx layout.Context, wt core.Worktree, viewer string, showBranch bool) layout.Dimensions {
	var prs []forge.PR
	errText, loaded := "", false
	if u.Pulls() != nil {
		prs, errText, loaded = u.Pulls().MergedPRs(wt.ID)
	}
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(v.Search.Text()), "#"))
	type row struct {
		header string
		pr     forge.PR
	}
	var rows []row
	if branch, ok := u.MergedPR(wt.ID); ok && showBranch {
		rows = append(rows, row{header: "This branch · " + wt.Branch}, row{pr: forge.PR{Number: branch.Number, Title: branch.Title, HeadRef: wt.Branch, MergedAt: branch.MergedAt, MergedBy: branch.By, URL: branch.URL}})
	}
	var listed []forge.PR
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
			return u.LoadingHint(gtx, "Reading what merged in the last 30 days…", kit.Load{What: u.WordsOf(wt.ID).Site + " is listing what merged in the last 30 days", Op: "load/merged"})
		case errText != "":
			return u.EmptyHint(gtx, errText)
		case q != "":
			return u.EmptyHint(gtx, "No merged pull requests match.")
		}
		return u.EmptyHint(gtx, "Nothing merged in the last 30 days.")
	}
	v.keys.reset(len(rows))
	for i, r := range rows {
		if r.header == "" {
			id := fmt.Sprintf("pr-merged:%d", r.pr.Number)
			v.keys.add(id, i, &v.state(id).click)
		}
	}
	v.mergedList.Axis = layout.Vertical
	return kit.LayoutList(gtx, &v.mergedList.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.header != "" {
			return kit.Hbar(gtx, 22, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.header).Layout)
			})
		}
		m := mergedRow{number: r.pr.Number, title: r.pr.Title, head: r.pr.HeadRef, by: r.pr.MergedBy, url: r.pr.URL, at: r.pr.MergedAt}
		return v.layoutMergedRow(u, gtx, wt, m, viewer)
	})
}

func (v *PullsView) layoutMergedRow(u *ShipView, gtx layout.Context, active core.Worktree, m mergedRow, viewer string) layout.Dimensions {
	id := fmt.Sprintf("pr-merged:%d", m.number)
	st := v.state(id)
	open := func() {
		u.Sink().Push(core.OpenPR{WorktreeID: active.ID, Number: m.number, Title: m.title, As: core.TabPR})
		u.SetFocusArea(v.Area())
	}
	if st.click.Clicked(gtx) {
		open()
	}
	backing, backed := u.worktreeFor(m.head)
	if m.head == active.Branch {
		backing, backed = active, true
	}
	w := u.WordsOf(active.ID)
	items := []menus.MenuItem{{Id: "pr-open", Label: "Open in " + w.Short + " Tab", Action: open}}
	if m.url != "" && u.Pulls() != nil {
		url := m.url
		items = append(items, menus.MenuItem{Id: "pr-open-on-github", Label: uiview.OpenOn(w), Of: keymap.OpenOnGitHub, Local: true, Action: func() { u.Pulls().OpenURL(url) }},
			menus.MenuItem{Id: "pr-copy-url", Label: "Copy URL", Action: func() { u.SetPendingCopy(url) }})
	}
	if backed {
		items = append(items, menus.Separator(), menus.MenuItem{Id: "pr-remove-worktree", Label: "Remove Worktree…", Of: keymap.RemoveWorktree, Local: true, Action: func() {
			u.RemoveWorktree(u.SpaceOfWorktree(backing.ID), backing)
		}})
	}
	if v.keys.lights(id) {
		v.keyRow = keyRowPR{frame: v.Frame, wt: active, pr: forge.PR{Number: m.number, Title: m.title, HeadRef: m.head, URL: m.url}, merged: true, menu: func() []menus.MenuItem { return items }}
	}
	by := m.by
	if by != "" && by == viewer {
		by = "you"
	}
	return st.menu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.ClickRowInAt(gtx, &st.click, id, v.keys.lights(id), u.FocusArea() == v.Area(), 46, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Pr, theme.IconToolbar, theme.PRMerged)
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSize, kit.RowInk(gtx, theme.Text), m.title)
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
								l := u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), meta)
								l.MaxLines = 1
								return u.Area(id+":meta", l.Layout)(gtx)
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
	return uiview.Ago(now, t)
}
