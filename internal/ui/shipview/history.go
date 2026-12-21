package shipview

import (
	"fmt"
	"image"
	"strings"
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
	fold          widget.Clickable
	clear         widget.Clickable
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
	Lit           string
	litSel        string
	beforePress   core.CommitScope
	commits       []gitdiff.Commit
	litSrc        uiview.FileSource
	litWT         core.ID
}

func ScopeFileOf(wt core.Worktree, src uiview.FileSource) string { return src.Selected(wt) }

func (u *ShipView) NavigateCommits(v *PullsView, e key.Event) bool {
	h := &v.Hist
	wt, ok := u.DockWorktree()
	if !ok || h.Lit == "" || wt.ID != h.litWT || e.Modifiers != 0 {
		return false
	}
	if ScopeFileOf(wt, h.litSrc) != h.litSel {
		h.Lit = ""
		return false
	}
	at := OidIndex(h.commits, h.Lit)
	if at < 0 {
		h.Lit = ""
		return false
	}
	step := 0
	switch e.Name {
	case key.NameUpArrow:
		step = -1
	case key.NameDownArrow:
		step = 1
	case key.NameReturn, key.NameEnter:
		u.OpenReviewCommit(wt, h.litSrc, h.commits[at])
		return true
	case key.NameEscape:
		h.Lit = ""
		return true
	default:
		return false
	}
	next := min(max(at+step, 0), len(h.commits)-1)
	h.Lit = h.commits[next].OID
	u.Sink().Push(core.SetCommitScope{WorktreeID: wt.ID, Branch: h.litSrc.Branch, Scope: rangeScope(h.commits, next, next)})
	h.Anchor = h.Lit
	return true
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
	if src.Commit != "" {
		return core.CommitScope{}
	}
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
	newest, oldest := scopeBounds(commits, s)
	return newest >= 0 && i >= newest && i <= oldest
}

func ScopedCommits(commits []gitdiff.Commit, s core.CommitScope) []gitdiff.Commit {
	newest, oldest := scopeBounds(commits, s)
	if newest < 0 || oldest < newest {
		return nil
	}
	if oldest >= len(commits) {
		oldest = len(commits) - 1
	}
	return commits[newest : oldest+1]
}

func scopeBounds(commits []gitdiff.Commit, s core.CommitScope) (newest, oldest int) {
	newest, oldest = -1, len(commits)
	if s.All() {
		return
	}
	for k, c := range commits {
		if c.OID == s.To {
			newest = k
		}
		switch {
		case c.OID == s.From:
			oldest = k - 1
		case len(s.From) == len(c.OID)+1 && s.From[len(c.OID)] == '^' && s.From[:len(c.OID)] == c.OID:
			oldest = k
		}
	}
	return
}

func DayOf(now, t time.Time) string {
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
	shown := u.State().Settings.CommitsShown
	if h.clear.Clicked(gtx) {
		set(core.CommitScope{})
		h.Anchor = ""
		h.fold.Clicked(gtx)
	}
	if h.fold.Clicked(gtx) {
		u.Sink().Push(core.SetCommitsShown{Shown: !shown})
		if shown {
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
		}
	}
	for i, c := range commits {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: h.row(c.OID), Name: key.NameReturn})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				u.OpenReviewCommit(wt, src, c)
			}
		}
		cl, clicked := h.row(c.OID).Update(gtx)
		if !clicked || c.OID == swapped {
			continue
		}
		if !h.Comparing && u.PressCount(gtx, "commits-row:"+c.OID) >= 2 {
			if h.beforePress != scope {
				set(h.beforePress)
			}
			u.OpenReviewCommit(wt, src, c)
			continue
		}
		h.beforePress = scope
		if cl.Modifiers == 0 && !h.Comparing {
			h.Lit, h.litSel = c.OID, ScopeFileOf(wt, src)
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
	h.commits, h.litSrc, h.litWT = commits, src, wt.ID
	folded := !shown && !h.Comparing
	newest, oldest := scopeBounds(commits, scope)
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.Comparing {
				return v.layoutCompareBar(u, gtx)
			}
			return v.commitsRow(u, gtx, commits, ok, scope, folded)
		}),
	}
	if folded {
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
		if dd := DayOf(gtx.Now, c.When); dd != lastDay {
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
				return u.CommitDay(gtx, it.day)
			}
			c := commits[it.commit]
			on := newest >= 0 && it.commit >= newest && it.commit <= oldest
			anchored := h.Comparing && h.Anchor == c.OID
			row := func(gtx layout.Context) layout.Dimensions {
				return u.ClickRow(gtx, h.row(c.OID), "commit:"+c.Short, on, 24, func(gtx layout.Context) layout.Dimensions {
					short := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Short).Layout
					if on {
						short = kit.LabelledBox("commit-in-scope:"+c.Short, short)
					}
					if anchored {
						short = kit.LabelledBox("commit-anchor:"+c.Short, short)
					}
					if h.Lit == c.OID && u.FocusArea() == v.Area() {
						short = kit.LabelledBox("commit-keyed:"+c.Short, short)
					}
					return u.CommitRowLine(gtx, c, short, nil, func(gtx layout.Context) layout.Dimensions {
						return v.compareFromHere(u, gtx, c)
					}, true)
				})
			}
			return h.menu(c.OID).LayoutLazy(u.MenusOf(), gtx, row, func() []menus.MenuItem { return u.CommitMenuItems(gtx, wt, src, commits, it.commit) })
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (v *PullsView) commitsRow(u *ShipView, gtx layout.Context, commits []gitdiff.Commit, read bool, scope core.CommitScope, folded bool) layout.Dimensions {
	h := &v.Hist
	ic := u.Icons().Expanded
	if folded {
		ic = u.Icons().Collapsed
	}
	count, picked := "", ""
	if read {
		count = uiview.Itoa(len(commits))
	}
	if !scope.All() {
		in := ScopedCommits(commits, scope)
		switch {
		case len(in) == 1:
			count, picked = fmt.Sprintf("%d of %d", 1, len(commits)), in[0].Short
		case len(in) > 1:
			count, picked = fmt.Sprintf("%d of %d", len(in), len(commits)), in[len(in)-1].Short+" – "+in[0].Short
		default:
			count, picked = kit.Plural(scope.Count, "commit", "commits"), scope.Range()
		}
	}
	return u.ClickRow(gtx, &h.fold, "commits:fold", false, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: gridInset(0), Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return gridLead(gtx, "commits",
						func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, ic, theme.IconChevron) },
						func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Commit, theme.IconInline, theme.TextDim)
						})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Area("name:commits", u.Label(theme.FontUIMedium, theme.TextSize, kit.RowInk(gtx, theme.Text), "Commits").Layout)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if count == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area("commits:count:"+count, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout))
						}),
					)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					if picked == "" {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
					}
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, picked)
							l.MaxLines = 1
							return u.Area("commits:picked:"+picked, l.Layout)(gtx)
						})
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if picked == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.TextTip(gtx, "commits:clear", "Show every commit again", func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &h.clear, "commits:clear", u.Icons().Close, false, theme.ControlBarH)
						})
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if folded || len(commits) < 2 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
				}),
			)
		})
	})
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

func (u *ShipView) CommitDay(gtx layout.Context, day string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad * 2, Top: 4, Bottom: 2}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, day).Layout)
}

func (u *ShipView) CommitRowLine(gtx layout.Context, c gitdiff.Commit, short, lead, mid layout.Widget, who bool) layout.Dimensions {
	return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 8)
		if lead != nil {
			children = append(children, layout.Rigid(lead), kit.Hspace(4))
		}
		children = append(children,
			layout.Rigid(short),
			kit.Hspace(theme.PadSmall),
		)
		if c.Merge {
			children = append(children, layout.Rigid(kit.LabelledBox("commit-merge:"+c.Short, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Merge, theme.IconInline, theme.TextDim)
			})), kit.Hspace(4))
		}
		children = append(children,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Subject)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			kit.Hspace(theme.PadSmall),
		)
		if mid != nil {
			children = append(children, layout.Rigid(mid))
		}
		if who {
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, CommitWho(c)).Layout))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func CommitWho(c gitdiff.Commit) string {
	name, _, _ := strings.Cut(strings.TrimSpace(c.Author), " ")
	return name + " · " + c.When.Format("15:04")
}

func (u *ShipView) OpenReviewCommit(wt core.Worktree, src uiview.FileSource, c gitdiff.Commit) {
	from := core.SidePR
	if src.Branch {
		from = core.SideChanges
	}
	u.Sink().Push(core.OpenWindowCommit{WorktreeID: wt.ID, OID: c.OID, From: from})
}
