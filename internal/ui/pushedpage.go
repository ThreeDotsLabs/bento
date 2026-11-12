package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type pushedPage struct {
	main, review, close widget.Clickable
	rows                map[string]*widget.Clickable
	list                widget.List
}

const pushedListRows = 8

const pushedWidth unit.Dp = 600

func (p *pushedPage) row(oid string) *widget.Clickable {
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

func (u *UI) pushedNextOf(wt core.Worktree) (pushedNext, github.PR) {
	if f, ok := u.freshnessOf(wt.ID); ok && f.IsBase {
		return pushedToBase, github.PR{}
	}
	if u.pulls != nil {
		if pr, ok := u.pulls.PRForBranch(wt.ID); ok && pr.Number > 0 {
			return pushedToPR, pr
		}
	}
	return pushedNoPR, github.PR{}
}

func (u *UI) layoutPushed(gtx layout.Context, wt core.Worktree, tab core.Tab, pushed *core.Pushed) layout.Dimensions {
	p := &u.pushedPage
	if pushed == nil {
		return u.emptyHint(gtx, "Nothing was pushed.")
	}
	next, pr := u.pushedNextOf(wt)
	u.pushedClicks(gtx, p, wt, tab, *pushed, next, pr)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(pushedWidth), gtx.Constraints.Max.X-2*gtx.Dp(theme.Pad*2))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, max(w, 0)
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.pushedTitle(*pushed)),
			vspace(theme.PadSmall),
			layout.Rigid(u.area("pushed:facts", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.pushedFacts(gtx.Now, wt, *pushed)).Layout)),
			vspace(theme.Pad*2),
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
			vspace(theme.Pad*2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.pushedActions(gtx, p, next)
			}),
		)
	})
}

func (u *UI) pushedClicks(gtx layout.Context, p *pushedPage, wt core.Worktree, tab core.Tab, pushed core.Pushed, next pushedNext, pr github.PR) {
	if p.main.Clicked(gtx) {
		switch next {
		case pushedToPR:
			u.sink.Push(core.ShowPushedPR{TabID: tab.ID, Number: pr.Number, Title: pr.Title})
		case pushedNoPR:
			u.openCreatePR(wt)
		case pushedToBase:
			u.reviewPushed(wt.ID, pushed.Upstream, pushed.Scope())
		}
	}
	if p.review.Clicked(gtx) {
		u.reviewPushed(wt.ID, "", core.CommitScope{})
	}
	if p.close.Clicked(gtx) {
		u.sink.Push(core.CloseTab{ID: tab.ID})
	}
	for _, c := range pushed.Commits {
		if p.row(c.OID).Clicked(gtx) {
			u.reviewPushed(wt.ID, pushed.Upstream, core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1})
		}
	}
}

func (u *UI) reviewPushed(wt core.ID, base string, scope core.CommitScope) {
	u.sink.Push(core.OpenBranchReview{WorktreeID: wt})
	u.sink.Push(core.SetBranchBase{WorktreeID: wt, Base: base})
	u.sink.Push(core.SetCommitScope{WorktreeID: wt, Branch: true, Scope: scope})
	u.showToolWindow(twPulls)
}

func (u *UI) pushedTitle(p core.Pushed) layout.Widget {
	title := fmt.Sprintf("Pushed %s to %s", plural(len(p.Commits), "commit", "commits"), p.Upstream)
	if len(p.Commits) == 0 {
		title = fmt.Sprintf("Pushed %s to %s", p.Branch, p.Upstream)
	}
	return u.area("pushed:title", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
				return drawIcon(gtx, u.icons.checkOK, theme.StatusColor(core.Done))
			}),
			hspace(theme.Pad),
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeDisplay, theme.Text, title).Layout),
		)
	})
}

func (u *UI) pushedFacts(now time.Time, wt core.Worktree, p core.Pushed) string {
	s := ago(now, p.At)
	if sp := u.spaceOfWorktree(wt.ID); sp.Name != "" {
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

func (u *UI) pushedCommits(gtx layout.Context, p *pushedPage, pushed core.Pushed) layout.Dimensions {
	rowH := gtx.Dp(28)
	head := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx,
			u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, plural(len(pushed.Commits), "commit", "commits")).Layout)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, rowH*pushedListRows+len(pushed.Commits))
		gtx.Constraints.Min.Y = 0
		p.list.Axis = layout.Vertical
		return u.materialList(gtx, &p.list, len(pushed.Commits), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(hline(theme.BorderLight)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.pushedCommitRow(gtx, p, pushed.Commits[i], pushed.Uncounted)
				}),
			)
		})
	}
	return u.framedBox(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(head), layout.Rigid(body))
	})
}

func (u *UI) pushedCommitRow(gtx layout.Context, p *pushedPage, c core.PushedCommit, uncounted bool) layout.Dimensions {
	files := plural(c.Files, "file", "files")
	if uncounted {
		files = ""
	}
	return u.clickRow(gtx, p.row(c.OID), "pushed:commit:"+c.Short, false, 28, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(64)
					return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, c.Short).Layout(gtx)
				}),
				layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, c.Subject).Layout),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, files).Layout),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if uncounted {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(pushCountsWidth), 0)}
					}
					return u.pushCounts(gtx, c.Added, c.Deleted)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIcon(gtx, u.icons.collapsed, theme.IconChevron)
				}),
			)
		})
	})
}

func (u *UI) pushedPRLine(wt core.Worktree, pr github.PR, next pushedNext) layout.Widget {
	return u.area("pushed:pr", func(gtx layout.Context) layout.Dimensions {
		icon := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(14), gtx.Dp(14)))
			if next == pushedNoPR {
				return drawIcon(gtx, u.icons.pr, theme.TextFaint)
			}
			return drawIcon(gtx, u.icons.pr, prColour(pr))
		}
		if next == pushedNoPR {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(icon), hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "No pull request for "+wt.Branch+" yet").Layout),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(icon), hspace(theme.PadSmall),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("#%d %s", pr.Number, pr.Title)).Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · "+pushedPRState(pr)).Layout),
		)
	})
}

func pushedPRState(pr github.PR) string {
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

func (u *UI) pushedActions(gtx layout.Context, p *pushedPage, next pushedNext) layout.Dimensions {
	label, id, act := "Show Pull Request", "btn:pushed-show-pr", keymap.Action("")
	switch next {
	case pushedNoPR:
		label, id, act = "Create Pull Request…", "btn:pushed-create-pr", keymap.CreatePullRequest
	case pushedToBase:
		label, id = "Show Pushed Changes", "btn:pushed-changes"
	}
	main := func(gtx layout.Context) layout.Dimensions {
		return u.buttonWith(gtx, &p.main, id, buttonPrimary, buttonRegular, u.buttonLabel(buttonRegular, label))
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if act == "" {
			return main(gtx)
		}
		return u.actionTip(gtx, id, label, act, tipBelow, main)
	})}
	if next == pushedNoPR {
		children = append(children, hspace(theme.Pad*2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.linkSized(gtx, &p.review, "pushed:review-branch", "Review Branch", theme.TextSize)
		}))
	}
	children = append(children, hspace(theme.Pad*2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.actionTip(gtx, "pushed:close", "Close Tab", keymap.CloseTab, tipBelow, func(gtx layout.Context) layout.Dimensions {
			return u.linkSized(gtx, &p.close, "pushed:close", "Close Tab", theme.TextSize)
		})
	}))
	if hint := u.hint(keymap.CloseTab); hint != "" {
		children = append(children, hspace(theme.PadSmall), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, hint).Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}
