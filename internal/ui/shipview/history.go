package shipview

import (
	"fmt"
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type historyView struct {
	Folded        bool
	fold          widget.Clickable
	rows          map[string]*widget.Clickable
	swaps         map[string]*widget.Clickable
	menus         map[string]*menus.Menu
	since         widget.Clickable
	showAll       widget.Clickable
	compare       widget.Clickable
	list          widget.List
	Anchor        string
	Comparing     bool
	CompareBranch bool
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

func (h *historyView) menu(oid string) *menus.Menu {
	if h.menus == nil {
		h.menus = map[string]*menus.Menu{}
	}
	m, ok := h.menus[oid]
	if !ok {
		m = &menus.Menu{}
		h.menus[oid] = m
	}
	return m
}

func (h *historyView) StopCompare() {
	h.Comparing = false
}

func ScopeOf(wt core.Worktree, src uiview.FileSource) core.CommitScope {
	if src.Branch {
		return wt.PR.Branch.Scope
	}
	return wt.PR.Scope
}

func rangeScope(commits []gitdiff.Commit, i, j int) core.CommitScope {
	if i > j {
		i, j = j, i
	}
	return core.CommitScope{From: commits[j].OID + "^", To: commits[i].OID, Count: j - i + 1}
}

func InScope(commits []gitdiff.Commit, s core.CommitScope, i int) bool {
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

func SinceReview(commits []gitdiff.Commit, d forge.Detail, pr int) (core.CommitScope, string) {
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
	return core.CommitScope{}, uiview.ShortOID(last) + ", your last reviewed commit, was force-pushed away"
}

func (v *PullsView) layoutCommits(u *ShipView, gtx layout.Context, wt core.Worktree, src uiview.FileSource, d forge.Detail) layout.Dimensions {
	if u.History() == nil {
		return layout.Dimensions{}
	}
	h := &v.Hist
	commits, ok := u.History().ReviewCommits(wt.ID, src.Number)
	scope := ScopeOf(wt, src)
	set := func(s core.CommitScope) {
		u.Sink().Push(core.SetCommitScope{WorktreeID: wt.ID, Branch: src.Branch, Scope: s})
	}
	if h.fold.Clicked(gtx) {
		h.Folded = !h.Folded
		if h.Folded {
			h.StopCompare()
		}
	}
	if h.compare.Clicked(gtx) {
		if h.Comparing {
			h.StopCompare()
		} else {
			h.Anchor = ""
			u.StartCompare(src)
		}
	}
	since, why := SinceReview(commits, d, src.Number)
	if h.since.Clicked(gtx) && why == "" {
		set(since)
		h.StopCompare()
	}
	swapped := ""
	for _, c := range commits {
		if h.swap(c.OID).Clicked(gtx) {
			swapped = c.OID
			h.Anchor, h.Comparing, h.CompareBranch = c.OID, true, src.Branch
			h.Folded = false
		}
	}
	for i, c := range commits {
		cl, clicked := h.row(c.OID).Update(gtx)
		if !clicked || c.OID == swapped {
			continue
		}
		anchor := OidIndex(commits, h.Anchor)
		switch {
		case h.Comparing && anchor < 0:
			h.Anchor = c.OID
		case h.Comparing:
			u.CountUse(func(c *reportpb.Usage) { c.Diffs.CommitsCompared++ })
			set(rangeScope(commits, anchor, i))
			h.StopCompare()
		case cl.Modifiers.Contain(key.ModShift) && anchor >= 0:
			u.CountUse(func(c *reportpb.Usage) { c.Diffs.CommitsCompared++ })
			set(rangeScope(commits, anchor, i))
		case scope.Count == 1 && scope.To == c.OID:
			set(core.CommitScope{})
			h.Anchor = ""
		default:
			set(rangeScope(commits, i, i))
			h.Anchor = c.OID
		}
	}
	title := "Commits"
	if ok {
		title = fmt.Sprintf("Commits (%d)", len(commits))
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.Comparing {
				return v.layoutCompareBar(u, gtx)
			}
			ic := u.Icons().Expanded
			if h.Folded {
				ic = u.Icons().Collapsed
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return h.fold.Layout(gtx, kit.Labelled("commits:fold", func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Inset{Left: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, ic, theme.IconChevron) }),
								kit.Hspace(theme.PadSmall),
								layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout),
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
						return u.Tipped(gtx, "tip:commits-compare", "Pick two commits and see only what changed between them", func(gtx layout.Context) layout.Dimensions {
							return u.QuietControl(gtx, &h.compare, "commits:compare", func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return kit.SmallIconColour(gtx, u.Icons().Compare, theme.IconInline, colourOf(h.compare.Hovered(), theme.Accent, theme.TextDim))
									}),
									kit.Hspace(2),
									layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Compare").Layout),
								)
							})
						})
					})
				}),
			)
		}),
	}
	if h.Folded {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if h.Comparing || len(commits) < 2 {
			return layout.Dimensions{}
		}
		return layout.Inset{Left: theme.Pad * 2, Bottom: theme.PadSmall}.Layout(gtx,
			u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keymap.Spell("Click a commit, ⇧-click a second for a range")).Layout)
	}))
	if !ok {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad * 2, Bottom: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading the commits…").Layout)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	type item struct {
		day    string
		commit int
		since  bool
	}
	var items []item
	if src.Number > 0 {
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
		return kit.LayoutList(gtx, &h.list.List, len(items), func(gtx layout.Context, k int) layout.Dimensions {
			it := items[k]
			switch {
			case it.since:
				on := why == "" && scope == since
				return u.ClickRow(gtx, &h.since, "commits:since", on, 24, func(gtx layout.Context) layout.Dimensions {
					colour, meta := theme.Text, ""
					if why != "" {
						colour, meta = theme.TextFaint, why
					} else {
						meta = fmt.Sprintf("%s · %s → head", kit.Plural(since.Count, "commit", "commits"), uiview.ShortOID(since.From))
					}
					return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().History, theme.IconInline, colour)
							}),
							kit.Hspace(theme.PadSmall),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, colour, "Since my last review").Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, meta)
								l.MaxLines = 1
								return u.Area("commits:since-meta:"+meta, l.Layout)(gtx)
							}),
						)
					})
				})
			case it.day != "":
				return layout.Inset{Left: theme.Pad * 2, Top: 4, Bottom: 2}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, it.day).Layout)
			}
			c := commits[it.commit]
			on := InScope(commits, scope, it.commit)
			anchored := h.Comparing && h.Anchor == c.OID
			row := func(gtx layout.Context) layout.Dimensions {
				return u.ClickRow(gtx, h.row(c.OID), "commit:"+c.Short, on, 24, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						short := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Short).Layout
						if on {
							short = kit.LabelledBox("commit-in-scope:"+c.Short, short)
						}
						if anchored {
							short = kit.LabelledBox("commit-anchor:"+c.Short, short)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(short),
							kit.Hspace(theme.PadSmall),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Subject)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							kit.Hspace(theme.PadSmall),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return v.compareFromHere(u, gtx, c)
							}),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.Author+" · "+c.When.Format("15:04")).Layout),
						)
					})
				})
			}
			return h.menu(c.OID).LayoutLazy(u.MenusOf(), gtx, row, func() []menus.MenuItem { return u.CommitMenuItems(gtx, wt, src, commits, it.commit) })
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (v *PullsView) compareFromHere(u *ShipView, gtx layout.Context, c gitdiff.Commit) layout.Dimensions {
	h := &v.Hist
	sw := h.swap(c.OID)
	show := h.row(c.OID).Hovered() || sw.Hovered() || (h.Comparing && h.Anchor == c.OID)
	if !show {
		return layout.Dimensions{}
	}
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, "tip:compare-from:"+c.Short, "Compare from Here", func(gtx layout.Context) layout.Dimensions {
			return sw.Layout(gtx, kit.Labelled("commit:compare-from:"+c.Short, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Compare, theme.IconInline, colourOf(sw.Hovered(), theme.Accent, theme.TextDim))
			}))
		})
	})
}

func (v *PullsView) layoutCompareBar(u *ShipView, gtx layout.Context) layout.Dimensions {
	h := &v.Hist
	text := "Click the first commit of the range"
	if h.Anchor != "" {
		text = "Comparing from " + uiview.ShortOID(h.Anchor) + " — click another commit"
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Min}, theme.Selected)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Compare, theme.IconInline, theme.Accent)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
						l.MaxLines = 2
						return u.Area("compare-bar:"+text, l.Layout)(gtx)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc to cancel").Layout),
				)
			})
		},
	)
}

func OidIndex(commits []gitdiff.Commit, oid string) int {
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

func colourOf(on bool, yes, no kit.Colour) kit.Colour {
	if on {
		return yes
	}
	return no
}
