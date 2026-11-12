package ui

import (
	"fmt"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const scopeMenuCommits = 10

const scopeComboWidth unit.Dp = 320

type scopeCombo struct {
	menu menu
	btn  widget.Clickable
}

func inScopeCommits(commits []gitdiff.Commit, s core.CommitScope) []gitdiff.Commit {
	var in []gitdiff.Commit
	for i, c := range commits {
		if inScope(commits, s, i) {
			in = append(in, c)
		}
	}
	return in
}

func scopeLabel(commits []gitdiff.Commit, s core.CommitScope) string {
	if s.All() {
		if len(commits) == 0 {
			return "All commits"
		}
		return "All " + plural(len(commits), "commit", "commits")
	}
	in := inScopeCommits(commits, s)
	switch {
	case len(in) == 1:
		return fmt.Sprintf("1 of %d · %s", len(commits), in[0].Short)
	case len(in) > 1:
		return fmt.Sprintf("%d of %d commits", len(in), len(commits))
	}
	return plural(s.Count, "commit", "commits")
}

func scopeTip(commits []gitdiff.Commit, s core.CommitScope) string {
	if !s.All() {
		return scopeText(commits, s)
	}
	if len(commits) < 2 {
		return "Every commit in this review"
	}
	oldest, newest := commits[len(commits)-1], commits[0]
	return fmt.Sprintf("Every commit in this review · %s → %s", oldest.Short, newest.Short)
}

func (u *UI) scopeCommits(wt core.Worktree, src fileSource) ([]gitdiff.Commit, bool) {
	if u.history == nil {
		return nil, false
	}
	return u.history.ReviewCommits(wt.ID, src.number)
}

func (u *UI) reviewCommitAt(wt core.Worktree, src fileSource, oid string) ([]gitdiff.Commit, int) {
	commits, _ := u.scopeCommits(wt, src)
	return commits, oidIndex(commits, oid)
}

func (u *UI) setScope(wt core.Worktree, src fileSource, s core.CommitScope) {
	u.sink.Push(core.SetCommitScope{WorktreeID: wt.ID, Branch: src.branch, Scope: s})
}

func (u *UI) hasScopeCombo(wt core.Worktree, src fileSource) bool {
	if u.history == nil || (src.number == 0 && !src.branch) {
		return false
	}
	commits, ok := u.scopeCommits(wt, src)
	return ok && len(commits) > 1
}

func (u *UI) layoutScopeChip(gtx layout.Context, c *scopeCombo, id string, wt core.Worktree, src fileSource, d github.Detail) layout.Dimensions {
	commits, _ := u.scopeCommits(wt, src)
	scope := scopeOf(wt, src)
	on := !scope.All()
	c.menu.area.Activation = pointer.ButtonPrimary
	c.menu.width = scopeComboWidth
	items := u.scopeMenuItems(gtx, wt, src, d)
	return c.menu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.tipped(gtx, "tip:"+id, scopeTip(commits, scope), func(gtx layout.Context) layout.Dimensions {
			return c.btn.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
				text, icon := theme.TextDim, theme.TextDim
				if on {
					text, icon = theme.Text, theme.Accent
				}
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						r := buttonRadius(gtx)
						held, over := u.held(&c.btn, id), c.btn.Hovered()
						switch {
						case held:
							fillRoundRect(gtx, gtx.Constraints.Min, theme.Pressed, r)
						case on:
							fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, r)
						case over:
							fillRoundRect(gtx, gtx.Constraints.Min, theme.Hover, r)
						}
						u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.BorderLight, r)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 6, Right: 2, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return smallIconColour(gtx, u.icons.compare, theme.IconInline, icon)
								}),
								hspace(theme.PadSmall),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									label := scopeLabel(commits, scope)
									return u.area("scope-label:"+label, u.label(theme.FontUI, theme.TextSizeSmall, text, label).Layout)(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return smallIcon(gtx, u.icons.dropdown, theme.IconChevron)
								}),
							)
						})
					},
				)
			}))
		})
	}, items)
}

func (u *UI) scopeMenuItems(gtx layout.Context, wt core.Worktree, src fileSource, d github.Detail) []menuItem {
	commits, _ := u.scopeCommits(wt, src)
	scope := scopeOf(wt, src)
	set := func(s core.CommitScope) {
		u.setScope(wt, src, s)
		u.prs.hist.stopCompare()
	}
	items := []menuItem{{
		id:       "scope-all",
		label:    "All commits",
		hint:     plural(len(commits), "commit", "commits"),
		ticked:   scope.All(),
		disabled: scope.All(),
		action:   func() { set(core.CommitScope{}) },
	}}
	if src.number > 0 {
		since, why := sinceReview(commits, d, src.number)
		it := menuItem{id: "scope-since", label: "Since my last review"}
		if why == "" {
			it.hint = fmt.Sprintf("%s · %s → head", plural(since.Count, "commit", "commits"), shortOID(since.From))
			it.ticked = scope == since
			it.action = func() { set(since) }
		} else {
			it.disabled, it.hint = true, why
		}
		items = append(items, it)
	}
	if len(commits) > 0 {
		latest := core.CommitScope{From: commits[0].OID + "^", To: commits[0].OID, Count: 1}
		items = append(items, menuItem{
			id:     "scope-latest",
			label:  "Latest commit",
			hint:   commits[0].Short + " · " + ago(gtx.Now, commits[0].When),
			ticked: scope == latest,
			action: func() { set(latest) },
		})
	}
	items = append(items, separator(), menuItem{
		id:     "scope-compare",
		label:  "Compare Two Commits…",
		action: func() { u.startCompare(src) },
	})
	if len(commits) == 0 {
		return items
	}
	items = append(items, separator())
	for i, c := range commits {
		if i >= scopeMenuCommits {
			break
		}
		one := core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}
		items = append(items, menuItem{
			id:     "scope-commit:" + c.Short,
			label:  c.Short + " · " + c.Subject,
			hint:   c.When.Format("15:04"),
			ticked: inScope(commits, scope, i),
			action: func() { set(one) },
		})
	}
	if rest := len(commits) - scopeMenuCommits; rest > 0 {
		items = append(items, menuItem{
			id:     "scope-older",
			label:  fmt.Sprintf("… %d older commits", rest),
			hint:   "Show All Commits",
			action: func() { u.showAllCommits() },
		})
	}
	return items
}

func (v *pullsView) layoutScopeRow(u *UI, gtx layout.Context, wt core.Worktree, src fileSource, d github.Detail) layout.Dimensions {
	if !u.hasScopeCombo(wt, src) {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutScopeChip(gtx, &v.scope, "scope-chip", wt, src, d)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
		)
	})
}

func (u *UI) startCompare(src fileSource) {
	h := &u.prs.hist
	h.folded = false
	h.comparing = true
	h.compareBranch = src.branch
	u.dismissMenus()
}

func (u *UI) showAllCommits() {
	u.prs.hist.folded = false
	u.dismissMenus()
}

func (u *UI) cancelCompare() bool {
	if !u.prs.hist.comparing {
		return false
	}
	u.prs.hist.stopCompare()
	return true
}
