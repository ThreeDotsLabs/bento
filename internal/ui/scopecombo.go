package ui

import (
	"fmt"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const scopeMenuCommits = 10

const scopeComboWidth unit.Dp = 320

func inScopeCommits(commits []gitdiff.Commit, s core.CommitScope) []gitdiff.Commit {
	return shipview.ScopedCommits(commits, s)
}

func scopeLabel(commits []gitdiff.Commit, s core.CommitScope) string {
	if s.All() {
		if len(commits) == 0 {
			return "All commits"
		}
		return "All " + kit.Plural(len(commits), "commit", "commits")
	}
	in := inScopeCommits(commits, s)
	switch {
	case len(in) == 1:
		return fmt.Sprintf("1 of %d · %s", len(commits), in[0].Short)
	case len(in) > 1:
		return fmt.Sprintf("%d of %d commits", len(in), len(commits))
	}
	return kit.Plural(s.Count, "commit", "commits")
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

func (u *UI) scopeCommits(wt core.Worktree, src uiview.FileSource) ([]gitdiff.Commit, bool) {
	if u.history == nil {
		return nil, false
	}
	return u.history.ReviewCommits(wt.ID, src.Number)
}

func (u *UI) ReviewCommitAt(wt core.Worktree, src uiview.FileSource, oid string) ([]gitdiff.Commit, int) {
	commits, _ := u.scopeCommits(wt, src)
	return commits, shipview.OidIndex(commits, oid)
}

func (u *UI) setScope(wt core.Worktree, src uiview.FileSource, s core.CommitScope) {
	u.sink.Push(core.SetCommitScope{WorktreeID: wt.ID, Branch: src.Branch, Scope: s})
}

func (u *UI) HasScopeCombo(wt core.Worktree, src uiview.FileSource) bool {
	if u.history == nil || (src.Number == 0 && !src.Branch) {
		return false
	}
	if src.Branch && src.List == core.BranchUncommitted {
		return false
	}
	commits, ok := u.scopeCommits(wt, src)
	return ok && len(commits) > 1
}

func (u *UI) LayoutScopeChip(gtx layout.Context, c *uiview.ScopeCombo, id string, wt core.Worktree, src uiview.FileSource, d forge.Detail) layout.Dimensions {
	commits, _ := u.scopeCommits(wt, src)
	scope := shipview.ScopeOf(wt, src)
	on := !scope.All()
	c.Menu.Area.Activation = pointer.ButtonPrimary
	c.Menu.Width = scopeComboWidth
	items := u.scopeMenuItems(gtx, wt, src, d)
	label, tip := scopeLabel(commits, scope), scopeTip(commits, scope)
	if !on && src.Branch && src.List == core.BranchAll && u.Uncommitted(wt.ID) > 0 {
		label, tip = "All changes", "Everything the branch changed, committed or not"
	}
	return c.Menu.Layout(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, "tip:"+id, tip, func(gtx layout.Context) layout.Dimensions {
			return c.Btn.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
				text, icon := theme.TextDim, theme.TextDim
				if on {
					text, icon = theme.Text, theme.Accent
				}
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						held, over := u.Held(&c.Btn, id), c.Btn.Hovered()
						kit.ChipFace(gtx, gtx.Constraints.Min, on || c.Menu.Area.Active(), over, held)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 6, Right: 2, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.SmallIconColour(gtx, u.icons.Compare, theme.IconInline, icon)
								}),
								kit.Hspace(theme.PadSmall),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Area("scope-label:"+label, u.Label(theme.FontUI, theme.TextSizeSmall, text, label).Layout)(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return uiview.SmallIcon(gtx, u.icons.Dropdown, theme.IconChevron)
								}),
							)
						})
					},
				)
			}))
		})
	}, items)
}

func (u *UI) scopeMenuItems(gtx layout.Context, wt core.Worktree, src uiview.FileSource, d forge.Detail) []menus.MenuItem {
	commits, _ := u.scopeCommits(wt, src)
	scope := shipview.ScopeOf(wt, src)
	set := func(s core.CommitScope) {
		u.setScope(wt, src, s)
		u.ReviewOf(src).Hist.StopCompare()
	}
	items := []menus.MenuItem{{
		Id:       "scope-all",
		Label:    "All commits",
		Hint:     kit.Plural(len(commits), "commit", "commits"),
		Radio:    true,
		Ticked:   scope.All(),
		Disabled: scope.All(),
		Action:   func() { set(core.CommitScope{}) },
	}}
	if src.Number > 0 {
		since, why := shipview.SinceReview(commits, d, src.Number)
		it := menus.MenuItem{Id: "scope-since", Label: "Since my last review", Radio: true}
		if why == "" {
			it.Hint = fmt.Sprintf("%s · %s → head", kit.Plural(since.Count, "commit", "commits"), uiview.ShortOID(since.From))
			it.Ticked = scope == since
			it.Action = func() { set(since) }
		} else {
			it.Disabled, it.Hint = true, why
		}
		items = append(items, it)
	}
	if len(commits) > 0 {
		latest := core.CommitScope{From: commits[0].OID + "^", To: commits[0].OID, Count: 1}
		items = append(items, menus.MenuItem{
			Id:     "scope-latest",
			Label:  "Latest commit",
			Radio:  true,
			Hint:   commits[0].Short + " · " + uiview.Ago(gtx.Now, commits[0].When),
			Ticked: scope == latest,
			Action: func() { set(latest) },
		})
	}
	items = append(items, menus.Separator(), menus.MenuItem{
		Id:     "scope-compare",
		Label:  "Compare Two Commits…",
		Action: func() { u.StartCompare(src) },
	})
	if len(commits) == 0 {
		return items
	}
	items = append(items, menus.Separator())
	for i, c := range commits {
		if i >= scopeMenuCommits {
			break
		}
		one := core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}
		items = append(items, menus.MenuItem{
			Id:     "scope-commit:" + c.Short,
			Label:  c.Short + " · " + c.Subject,
			Hint:   c.When.Format("15:04"),
			Ticked: shipview.InScope(commits, scope, i),
			Action: func() { set(one) },
		})
	}
	if rest := len(commits) - scopeMenuCommits; rest > 0 {
		items = append(items, menus.MenuItem{
			Id:     "scope-older",
			Label:  fmt.Sprintf("… %d older commits", rest),
			Hint:   "Show All Commits",
			Of:     keymap.ShowAllCommits,
			Action: func() { u.showAllCommits() },
		})
	}
	return items
}

func (u *UI) StartCompare(src uiview.FileSource) {
	h := &u.ReviewOf(src).Hist
	u.unfoldCommits()
	h.Comparing = true
	h.CompareBranch = src.Branch
	u.dismissMenus()
}

func (u *UI) showAllCommits() {
	u.unfoldCommits()
	u.dismissMenus()
}

func (u *UI) unfoldCommits() {
	if !u.state.Settings.CommitsShown {
		u.sink.Push(core.SetCommitsShown{Shown: true})
	}
}

func (u *UI) cancelCompare() bool {
	stopped := false
	for _, h := range []*shipview.PullsView{&u.Prs, &u.Br} {
		if h.Hist.Comparing {
			h.Hist.StopCompare()
			stopped = true
		}
	}
	return stopped
}
