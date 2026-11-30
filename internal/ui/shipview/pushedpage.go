package shipview

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PushedPage struct {
	main, review, close widget.Clickable
	rows                map[string]*widget.Clickable
	list                widget.List
}

const pushedListRows = 8

const pushedWidth unit.Dp = 600

func (p *PushedPage) row(oid string) *widget.Clickable {
	if p.rows == nil {
		p.rows = map[string]*widget.Clickable{}
	}
	c, ok := p.rows[oid]
	if !ok {
		c = new(widget.Clickable)
		p.rows[oid] = c
	}
	return c
}

type pushedNext int

const (
	pushedToPR pushedNext = iota
	pushedNoPR
	pushedToBase
)

func (u *ShipView) pushedNextOf(wt core.Worktree) (pushedNext, forge.PR) {
	if f, ok := u.FreshnessOf(wt.ID); ok && f.IsBase {
		return pushedToBase, forge.PR{}
	}
	if u.Pulls() != nil {
		if pr, ok := u.Pulls().PRForBranch(wt.ID); ok && pr.Number > 0 {
			return pushedToPR, pr
		}
	}
	return pushedNoPR, forge.PR{}
}

func (u *ShipView) LayoutPushed(gtx layout.Context, wt core.Worktree, tab core.Tab, pushed *core.Pushed) layout.Dimensions {
	p := &u.PushedPage
	if pushed == nil {
		return u.EmptyHint(gtx, "Nothing was pushed.")
	}
	next, pr := u.pushedNextOf(wt)
	u.pushedClicks(gtx, p, wt, tab, *pushed, next, pr)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(pushedWidth), gtx.Constraints.Max.X-2*gtx.Dp(theme.Pad*2))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, max(w, 0)
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.pushedTitle(*pushed)),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(u.Area("pushed:facts", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.pushedFacts(gtx.Now, wt, *pushed)).Layout)),
			kit.Vspace(theme.Pad*2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(pushed.Commits) == 0 {
					return layout.Dimensions{}
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.pushedCommits(gtx, p, *pushed)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if next == pushedToBase {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.Pad * 2}.Layout(gtx, u.pushedPRLine(wt, pr, next))
			}),
			kit.Vspace(theme.Pad*2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.pushedActions(gtx, p, next)
			}),
		)
	})
}

func (u *ShipView) pushedClicks(gtx layout.Context, p *PushedPage, wt core.Worktree, tab core.Tab, pushed core.Pushed, next pushedNext, pr forge.PR) {
	if p.main.Clicked(gtx) {
		switch next {
		case pushedToPR:
			u.Sink().Push(core.ShowPushedPR{TabID: tab.ID, Number: pr.Number, Title: pr.Title})
		case pushedNoPR:
			u.CountAction(keymap.CreatePullRequest, analytics.Click)
			u.OpenCreatePR(wt)
		case pushedToBase:
			u.reviewPushed(wt.ID, pushed.Upstream, pushed.Scope())
		}
	}
	if p.review.Clicked(gtx) {
		u.reviewPushed(wt.ID, "", core.CommitScope{})
	}
	if p.close.Clicked(gtx) {
		u.CountAction(keymap.CloseTab, analytics.Click)
		u.Sink().Push(core.CloseTab{ID: tab.ID})
	}
	for _, c := range pushed.Commits {
		if p.row(c.OID).Clicked(gtx) {
			u.reviewPushed(wt.ID, pushed.Upstream, core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1})
		}
	}
}

func (u *ShipView) reviewPushed(wt core.ID, base string, scope core.CommitScope) {
	u.Sink().Push(core.OpenBranchReview{WorktreeID: wt})
	u.Sink().Push(core.SetBranchBase{WorktreeID: wt, Base: base})
	u.Sink().Push(core.SetCommitScope{WorktreeID: wt, Branch: true, Scope: scope})
	u.ShowToolWindow(uiview.TwPulls)
}

func (u *ShipView) pushedTitle(p core.Pushed) layout.Widget {
	title := fmt.Sprintf("Pushed %s to %s", kit.Plural(len(p.Commits), "commit", "commits"), p.Upstream)
	if len(p.Commits) == 0 {
		title = fmt.Sprintf("Pushed %s to %s", p.Branch, p.Upstream)
	}
	return u.Area("pushed:title", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
				return kit.DrawIcon(gtx, u.Icons().CheckOK, theme.StatusColor(core.Done))
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeDisplay, theme.Text, title).Layout),
		)
	})
}

func (u *ShipView) pushedFacts(now time.Time, wt core.Worktree, p core.Pushed) string {
	s := uiview.Ago(now, p.At)
	if sp := u.SpaceOfWorktree(wt.ID); sp.Name != "" {
		s = sp.Name + " · " + s
	}
	if p.Took > 0 {
		s += " · " + pushedTook(p.Took)
	}
	return s
}

func pushedTook(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1f s", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}

func (u *ShipView) pushedCommits(gtx layout.Context, p *PushedPage, pushed core.Pushed) layout.Dimensions {
	rowH := gtx.Dp(28)
	head := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx,
			u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, kit.Plural(len(pushed.Commits), "commit", "commits")).Layout)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, rowH*pushedListRows+len(pushed.Commits))
		gtx.Constraints.Min.Y = 0
		p.list.Axis = layout.Vertical
		return u.MaterialList(gtx, &p.list, len(pushed.Commits), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Hline(theme.BorderLight)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.pushedCommitRow(gtx, p, pushed.Commits[i], pushed.Uncounted)
				}),
			)
		})
	}
	return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(head), layout.Rigid(body))
	})
}

func (u *ShipView) pushedCommitRow(gtx layout.Context, p *PushedPage, c core.PushedCommit, uncounted bool) layout.Dimensions {
	files := kit.Plural(c.Files, "file", "files")
	if uncounted {
		files = ""
	}
	return u.ClickRow(gtx, p.row(c.OID), "pushed:commit:"+c.Short, false, 28, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(64)
					return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, c.Short).Layout(gtx)
				}),
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Subject).Layout),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, files).Layout),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if uncounted {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(pushCountsWidth), 0)}
					}
					return u.pushCounts(gtx, c.Added, c.Deleted)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return uiview.SmallIcon(gtx, u.Icons().Collapsed, theme.IconChevron)
				}),
			)
		})
	})
}

func (u *ShipView) pushedPRLine(wt core.Worktree, pr forge.PR, next pushedNext) layout.Widget {
	return u.Area("pushed:pr", func(gtx layout.Context) layout.Dimensions {
		icon := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(14), gtx.Dp(14)))
			if next == pushedNoPR {
				return kit.DrawIcon(gtx, u.Icons().Pr, theme.TextFaint)
			}
			return kit.DrawIcon(gtx, u.Icons().Pr, PrColour(pr))
		}
		if next == pushedNoPR {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(icon), kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "No pull request for "+wt.Branch+" yet").Layout),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(icon), kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("#%d %s", pr.Number, pr.Title)).Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · "+pushedPRState(pr)).Layout),
		)
	})
}

func pushedPRState(pr forge.PR) string {
	s := "open"
	switch {
	case pr.State == "MERGED":
		return "merged"
	case pr.State == "CLOSED":
		return "closed"
	case pr.Draft:
		s = "draft"
	}
	switch pr.Checks {
	case "PENDING", "EXPECTED":
		s += " · checks running"
	case "FAILURE", "ERROR":
		s += " · checks failed"
	case "SUCCESS":
		s += " · checks passed"
	}
	return s
}

func (u *ShipView) pushedActions(gtx layout.Context, p *PushedPage, next pushedNext) layout.Dimensions {
	label, id, act := "Show Pull Request", "btn:pushed-show-pr", keymap.Action("")
	switch next {
	case pushedNoPR:
		label, id, act = "Create Pull Request…", "btn:pushed-create-pr", keymap.CreatePullRequest
	case pushedToBase:
		label, id = "Show Pushed Changes", "btn:pushed-changes"
	}
	main := func(gtx layout.Context) layout.Dimensions {
		return u.ButtonWith(gtx, &p.main, id, kit.ButtonPrimary, kit.ButtonRegular, u.ButtonLabel(kit.ButtonRegular, label))
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if act == "" {
			return main(gtx)
		}
		return u.ActionTip(gtx, id, label, act, kit.TipBelow, main)
	})}
	if next == pushedNoPR {
		children = append(children, kit.Hspace(theme.Pad*2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &p.review, "pushed:review-branch", "Review Branch", theme.TextSize)
		}))
	}
	children = append(children, kit.Hspace(theme.Pad*2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.ActionTip(gtx, "pushed:close", "Close Tab", keymap.CloseTab, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &p.close, "pushed:close", "Close Tab", theme.TextSize)
		})
	}))
	if hint := u.Hint(keymap.CloseTab); hint != "" {
		children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, hint).Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}
