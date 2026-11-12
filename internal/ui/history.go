package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type HistorySource interface {
	ReviewCommits(wt core.ID, pr int) ([]gitdiff.Commit, bool)
	ScopeChanges(wt core.ID, pr int, s core.CommitScope) (gitdiff.Changes, bool)
	ScopeDiff(wt core.ID, pr int, s core.CommitScope, path string) (gitdiff.FileDiff, bool)
}

func (u *UI) SetHistorySource(s HistorySource) { u.history = s }

type historyView struct {
	folded        bool
	fold          widget.Clickable
	rows          map[string]*widget.Clickable
	swaps         map[string]*widget.Clickable
	menus         map[string]*menu
	since         widget.Clickable
	showAll       widget.Clickable
	compare       widget.Clickable
	list          widget.List
	anchor        string
	comparing     bool
	compareBranch bool
}

func (h *historyView) row(oid string) *widget.Clickable {
	if h.rows == nil {
		h.rows = map[string]*widget.Clickable{}
	}
	c, ok := h.rows[oid]
	if !ok {
		c = &widget.Clickable{}
		h.rows[oid] = c
	}
	return c
}

func (h *historyView) swap(oid string) *widget.Clickable {
	if h.swaps == nil {
		h.swaps = map[string]*widget.Clickable{}
	}
	c, ok := h.swaps[oid]
	if !ok {
		c = &widget.Clickable{}
		h.swaps[oid] = c
	}
	return c
}

func (h *historyView) menu(oid string) *menu {
	if h.menus == nil {
		h.menus = map[string]*menu{}
	}
	m, ok := h.menus[oid]
	if !ok {
		m = &menu{}
		h.menus[oid] = m
	}
	return m
}

func (h *historyView) stopCompare() {
	h.comparing = false
}

func scopeOf(wt core.Worktree, src fileSource) core.CommitScope {
	if src.branch {
		return wt.PR.Branch.Scope
	}
	return wt.PR.Scope
}

func (u *UI) scopedChanges(wt core.Worktree, src fileSource, all gitdiff.Changes, allOK bool) (gitdiff.Changes, bool) {
	s := scopeOf(wt, src)
	if s.All() || u.history == nil {
		return all, allOK
	}
	return u.history.ScopeChanges(wt.ID, src.number, s)
}

func rangeScope(commits []gitdiff.Commit, i, j int) core.CommitScope {
	if i > j {
		i, j = j, i
	}
	return core.CommitScope{From: commits[j].OID + "^", To: commits[i].OID, Count: j - i + 1}
}

func inScope(commits []gitdiff.Commit, s core.CommitScope, i int) bool {
	if s.All() {
		return false
	}
	newest, oldest := -1, len(commits)
	for k, c := range commits {
		if c.OID == s.To {
			newest = k
		}
		if c.OID+"^" == s.From || c.OID == s.From {
			oldest = k
			if c.OID == s.From {
				oldest = k - 1
			}
		}
	}
	return newest >= 0 && i >= newest && i <= oldest
}

func dayOf(now, t time.Time) string {
	y, m, d := now.Date()
	ty, tm, td := t.Date()
	switch {
	case y == ty && m == tm && d == td:
		return "Today"
	case now.AddDate(0, 0, -1).Format("2006-01-02") == t.Format("2006-01-02"):
		return "Yesterday"
	}
	return t.Format("Jan 2")
}

func sinceReview(commits []gitdiff.Commit, d github.Detail, pr int) (core.CommitScope, string) {
	if pr == 0 {
		return core.CommitScope{}, "no-pr"
	}
	last := d.LastReviewCommit()
	if last == "" {
		return core.CommitScope{}, "You have not submitted a review on this pull request"
	}
	for k, c := range commits {
		if c.OID == last {
			if k == 0 {
				return core.CommitScope{}, "Nothing new since your last review"
			}
			return core.CommitScope{From: last, To: commits[0].OID, Count: k}, ""
		}
	}
	return core.CommitScope{}, shortOID(last) + ", your last reviewed commit, was force-pushed away"
}

func (v *pullsView) layoutCommits(u *UI, gtx layout.Context, wt core.Worktree, src fileSource, d github.Detail) layout.Dimensions {
	if u.history == nil {
		return layout.Dimensions{}
	}
	h := &v.hist
	commits, ok := u.history.ReviewCommits(wt.ID, src.number)
	scope := scopeOf(wt, src)
	set := func(s core.CommitScope) {
		u.sink.Push(core.SetCommitScope{WorktreeID: wt.ID, Branch: src.branch, Scope: s})
	}
	if h.fold.Clicked(gtx) {
		h.folded = !h.folded
		if h.folded {
			h.stopCompare()
		}
	}
	if h.compare.Clicked(gtx) {
		if h.comparing {
			h.stopCompare()
		} else {
			h.anchor = ""
			u.startCompare(src)
		}
	}
	since, why := sinceReview(commits, d, src.number)
	if h.since.Clicked(gtx) && why == "" {
		set(since)
		h.stopCompare()
	}
	swapped := ""
	for _, c := range commits {
		if h.swap(c.OID).Clicked(gtx) {
			swapped = c.OID
			h.anchor, h.comparing, h.compareBranch = c.OID, true, src.branch
			h.folded = false
		}
	}
	for i, c := range commits {
		cl, clicked := h.row(c.OID).Update(gtx)
		if !clicked || c.OID == swapped {
			continue
		}
		anchor := oidIndex(commits, h.anchor)
		switch {
		case h.comparing && anchor < 0:
			h.anchor = c.OID
		case h.comparing:
			set(rangeScope(commits, anchor, i))
			h.stopCompare()
		case cl.Modifiers.Contain(key.ModShift) && anchor >= 0:
			set(rangeScope(commits, anchor, i))
		case scope.Count == 1 && scope.To == c.OID:
			set(core.CommitScope{})
			h.anchor = ""
		default:
			set(rangeScope(commits, i, i))
			h.anchor = c.OID
		}
	}
	title := "Commits"
	if ok {
		title = fmt.Sprintf("Commits (%d)", len(commits))
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.comparing {
				return v.layoutCompareBar(u, gtx)
			}
			ic := u.icons.expanded
			if h.folded {
				ic = u.icons.collapsed
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return h.fold.Layout(gtx, labelled("commits:fold", func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Inset{Left: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, ic, theme.IconChevron) }),
								hspace(theme.PadSmall),
								layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout),
								layout.Flexed(1, layout.Spacer{}.Layout),
							)
						})
					}))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(commits) < 2 {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.tipped(gtx, "tip:commits-compare", "Pick two commits and see only what changed between them", func(gtx layout.Context) layout.Dimensions {
							return u.quietControl(gtx, &h.compare, "commits:compare", func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return smallIconColour(gtx, u.icons.compare, theme.IconInline, colourOf(h.compare.Hovered(), theme.Accent, theme.TextDim))
									}),
									hspace(2),
									layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Compare").Layout),
								)
							})
						})
					})
				}),
			)
		}),
	}
	if h.folded {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if h.comparing || len(commits) < 2 {
			return layout.Dimensions{}
		}
		return layout.Inset{Left: theme.Pad * 2, Bottom: theme.PadSmall}.Layout(gtx,
			u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Click a commit, ⇧-click a second for a range").Layout)
	}))
	if !ok {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad * 2, Bottom: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading the commits…").Layout)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	type item struct {
		day    string
		commit int
		since  bool
	}
	var items []item
	if src.number > 0 {
		items = append(items, item{since: true, commit: -1})
	}
	lastDay := ""
	for i, c := range commits {
		if dd := dayOf(gtx.Now, c.When); dd != lastDay {
			items = append(items, item{day: dd, commit: -1})
			lastDay = dd
		}
		items = append(items, item{commit: i})
	}
	h.list.Axis = layout.Vertical
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(unit.Dp(26*min(len(items), 9))))
		return layoutList(gtx, &h.list.List, len(items), func(gtx layout.Context, k int) layout.Dimensions {
			it := items[k]
			switch {
			case it.since:
				on := why == "" && scope == since
				return u.clickRow(gtx, &h.since, "commits:since", on, 24, func(gtx layout.Context) layout.Dimensions {
					colour, meta := theme.Text, ""
					if why != "" {
						colour, meta = theme.TextFaint, why
					} else {
						meta = fmt.Sprintf("%s · %s → head", plural(since.Count, "commit", "commits"), shortOID(since.From))
					}
					return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, u.icons.history, theme.IconInline, colour)
							}),
							hspace(theme.PadSmall),
							layout.Rigid(u.label(theme.FontUI, theme.TextSize, colour, "Since my last review").Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, meta)
								l.MaxLines = 1
								return u.area("commits:since-meta:"+meta, l.Layout)(gtx)
							}),
						)
					})
				})
			case it.day != "":
				return layout.Inset{Left: theme.Pad * 2, Top: 4, Bottom: 2}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, it.day).Layout)
			}
			c := commits[it.commit]
			on := inScope(commits, scope, it.commit)
			anchored := h.comparing && h.anchor == c.OID
			row := func(gtx layout.Context) layout.Dimensions {
				return u.clickRow(gtx, h.row(c.OID), "commit:"+c.Short, on, 24, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						short := u.label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Short).Layout
						if on {
							short = labelledBox("commit-in-scope:"+c.Short, short)
						}
						if anchored {
							short = labelledBox("commit-anchor:"+c.Short, short)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(short),
							hspace(theme.PadSmall),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSize, theme.Text, c.Subject)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							hspace(theme.PadSmall),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return v.compareFromHere(u, gtx, c)
							}),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.Author+" · "+c.When.Format("15:04")).Layout),
						)
					})
				})
			}
			return h.menu(c.OID).layoutLazy(u, gtx, row, func() []menuItem { return u.commitMenuItems(gtx, wt, src, commits, it.commit) })
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (v *pullsView) compareFromHere(u *UI, gtx layout.Context, c gitdiff.Commit) layout.Dimensions {
	h := &v.hist
	sw := h.swap(c.OID)
	show := h.row(c.OID).Hovered() || sw.Hovered() || (h.comparing && h.anchor == c.OID)
	if !show {
		return layout.Dimensions{}
	}
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.tipped(gtx, "tip:compare-from:"+c.Short, "Compare from Here", func(gtx layout.Context) layout.Dimensions {
			return sw.Layout(gtx, labelled("commit:compare-from:"+c.Short, func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.compare, theme.IconInline, colourOf(sw.Hovered(), theme.Accent, theme.TextDim))
			}))
		})
	})
}

func (v *pullsView) layoutCompareBar(u *UI, gtx layout.Context) layout.Dimensions {
	h := &v.hist
	text := "Click the first commit of the range"
	if h.anchor != "" {
		text = "Comparing from " + shortOID(h.anchor) + " — click another commit"
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Min}, theme.Selected)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.compare, theme.IconInline, theme.Accent)
					}),
					hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
						l.MaxLines = 2
						return u.area("compare-bar:"+text, l.Layout)(gtx)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc to cancel").Layout),
				)
			})
		},
	)
}

func (u *UI) commitMenuItems(gtx layout.Context, wt core.Worktree, src fileSource, commits []gitdiff.Commit, i int) []menuItem {
	if i < 0 || i >= len(commits) {
		return nil
	}
	c := commits[i]
	one := core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}
	items := []menuItem{{
		id:     "commit-only",
		label:  "Show Only This Commit",
		action: func() { u.setScope(wt, src, one); u.prs.hist.stopCompare() },
	}}
	head := menuItem{id: "commit-with-head", label: "Compare with Head"}
	if i == 0 {
		head.disabled, head.hint = true, "this is head"
	} else {
		after := core.CommitScope{From: c.OID, To: commits[0].OID, Count: i}
		head.action = func() { u.setScope(wt, src, after); u.prs.hist.stopCompare() }
	}
	items = append(items, head, menuItem{
		id:    "commit-compare-from",
		label: "Compare from Here",
		action: func() {
			u.prs.hist.anchor = c.OID
			u.startCompare(src)
		},
	}, separator(), menuItem{
		id:     "commit-copy-sha",
		label:  "Copy SHA",
		hint:   u.hint(keymap.EditCopy),
		action: func() { copyText(gtx, c.OID) },
	})
	return items
}

func oidIndex(commits []gitdiff.Commit, oid string) int {
	if oid == "" {
		return -1
	}
	for i, c := range commits {
		if c.OID == oid {
			return i
		}
	}
	return -1
}

func colourOf(on bool, yes, no colour) colour {
	if on {
		return yes
	}
	return no
}

func scopeText(commits []gitdiff.Commit, s core.CommitScope) string {
	var in []gitdiff.Commit
	for i, c := range commits {
		if inScope(commits, s, i) {
			in = append(in, c)
		}
	}
	if len(in) == 0 {
		return fmt.Sprintf("%s · %s", plural(s.Count, "commit", "commits"), s.Range())
	}
	newest, oldest := in[0], in[len(in)-1]
	const when = "Jan 2 15:04"
	of := fmt.Sprintf("%d of %s", len(in), plural(len(commits), "commit", "commits"))
	if len(in) == 1 {
		return strings.Join([]string{of, newest.Short, newest.When.Format(when)}, " · ")
	}
	return strings.Join([]string{of, oldest.Short + " → " + newest.Short, oldest.When.Format(when) + " – " + newest.When.Format(when)}, " · ")
}

func shortOID(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}
