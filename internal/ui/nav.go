package ui

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/widget"

	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) navWindow(p core.NavPlace) {
	show := func(on, off toolWindowID) {
		u.docks.hide(off)
		u.docks.show(on)
	}
	switch {
	case p.Kind == core.PanePR, p.Kind == core.PaneDiff && (p.PR > 0 || p.Branch):
		show(twPulls, twCommit)
	case p.Kind == core.PaneDiff:
		show(twCommit, twPulls)
	}
}

func (u *UI) syncNav() {
	p, ok := u.state.Nav.Current()
	if !ok {
		u.navCursor, u.navLen = -1, 0
		return
	}
	moved := u.navSeen && (u.navCursor != u.state.Nav.Cursor || u.navLen != len(u.state.Nav.Places))
	quiet := moved && u.navQuiet != u.state.Nav.Quiet
	u.navCursor, u.navLen, u.navQuiet, u.navSeen = u.state.Nav.Cursor, len(u.state.Nav.Places), u.state.Nav.Quiet, true
	asked := u.navAsked
	u.navAsked = false
	if !moved {
		return
	}
	if !quiet {
		u.navWindow(p)
	}
	if asked && navTakesKeyboard(p) {
		u.focusArea = areaPane
		u.refocus = true
	}
	switch p.Kind {
	case core.PaneDiff:
		if p.Anchor != "" {
			u.diff.scrollTo = p.Anchor
		}
		if p.InView.Line > 0 {
			side := core.SideNew
			if p.InView.Old {
				side = core.SideOld
			}
			u.diff.backTo = diffBack{path: p.Path, pr: p.PR, branch: p.Branch, at: lineAnchor{ok: true, side: side, no: p.InView.Line}}
		}
	case core.PanePR:
		u.prTab.backTo, u.prTab.backPending = p.Anchor, true
	case core.PaneShip:
		if quiet && p.Path != "" {
			u.shipChangesOf(homeShip).restoreTo(p.TabID, p.Path)
		}
	}
	if o := p.Overview; quiet && o != nil && o.File != "" {
		u.shipChangesOf(homeOverviewShip).restoreTo(o.Card, o.File)
	}
}

type navInSent struct {
	cursor, n int
	in        core.NoteNavIn
}

func (u *UI) reportPlace() {
	u.reportCaret()
	tab, ok := u.state.ActiveTab()
	if !ok || u.overviewOpen() {
		return
	}
	cur, ok := u.state.Nav.Current()
	if !ok || cur.TabID != tab.ID || cur.Kind != tab.Kind() {
		return
	}
	in := core.NoteNavIn{TabID: tab.ID, Anchor: cur.Anchor, InView: cur.InView}
	switch tab.Kind() {
	case core.PaneDiff:
		if in.InView, ok = u.diff.inView(cur); !ok {
			return
		}
	case core.PanePR:
		if in.Anchor, ok = u.prTab.inView(cur); !ok {
			return
		}
	default:
		return
	}
	sent := navInSent{cursor: u.state.Nav.Cursor, n: len(u.state.Nav.Places), in: in}
	if in.Anchor == cur.Anchor && in.InView == cur.InView || sent == u.navInSent {
		return
	}
	u.navInSent = sent
	u.sink.cmds = append(u.sink.cmds, in)
}

func (u *UI) jumpIn(anchor core.ID) {
	if tab, ok := u.state.ActiveTab(); ok {
		u.sink.Push(core.NavJump{TabID: tab.ID, Anchor: anchor})
	}
}

func (u *UI) navGo(cmd core.Command) {
	u.navAsked = true
	u.overview.cards.byHistory = true
	u.sink.Push(cmd)
}

func navTakesKeyboard(p core.NavPlace) bool { return p.Kind == core.PaneEditor }

func (u *UI) navLine(p core.NavPlace) (string, string) {
	if p.Overview != nil {
		return u.overviewPlaceLine(*p.Overview)
	}
	sp, ok := u.state.Space(p.SpaceID)
	if !ok {
		return p.Title, ""
	}
	var wt core.Worktree
	for _, w := range sp.Worktrees {
		if w.ID == p.WorktreeID {
			wt = w
		}
	}
	switch p.Kind {
	case core.PaneDiff:
		kind := "diff"
		if p.Branch {
			kind = "branch diff"
		}
		return p.Title, kind + " · " + sp.Name + " / " + wt.DisplayName()
	case core.PanePR:
		pr, _ := u.knownPR(wt.ID, p.PR)
		return p.Title, "pull request · " + prStateWord(pr) + " · " + sp.Name + " / " + wt.DisplayName()
	case core.PaneEditor:
		title := p.Title
		if p.Line > 0 {
			title = fmt.Sprintf("%s:%d", p.Title, p.Line)
		}
		return title, "editor · " + p.Path + " · " + sp.Name + " / " + wt.DisplayName()
	}
	detail := recentDetail(p.Kind, sp, wt, false)
	title := p.Title
	if _, t, open := u.tabByID(p.TabID); !open {
		detail = navReopens + " · " + detail
	} else if t.Title != "" {
		title = t.Title
	}
	return title, detail
}

const navReopens = "closed · reopens"

func (u *UI) navMenu(dir int) []menuItem {
	places := u.state.Nav.Behind(navMenuRows)
	if dir > 0 {
		places = u.state.Nav.Ahead(navMenuRows)
	}
	items := make([]menuItem, 0, len(places))
	steps := 0
	for i, p := range places {
		title, detail := u.navLine(p)
		if !u.state.Reachable(p) {
			items = append(items, menuItem{id: fmt.Sprintf("nav-passed:%d", i), label: title, hint: u.navPassed(p) + " · " + detail, disabled: true})
			continue
		}
		steps++
		delta := steps * dir
		items = append(items, menuItem{
			id:     fmt.Sprintf("nav-step:%d", delta),
			label:  title,
			hint:   detail,
			action: func() { u.navGo(core.NavigateSteps{Delta: delta}) },
		})
	}
	return items
}

func (u *UI) navPassed(p core.NavPlace) string {
	if wt, ok := u.state.Worktree(p.WorktreeID); !ok || wt.Removing {
		return "removed"
	}
	if _, gone := u.state.FileDeleted(p.WorktreeID, p.Path); gone && p.Kind == core.PaneEditor {
		return "deleted"
	}
	return "closed"
}

const (
	navMenuRows          = 10
	navMenuWidth unit.Dp = 360
)

func (u *UI) navButton(gtx layout.Context, c *widget.Clickable, t *tooltip, m *menu, dir int, id string, ic *widget.Icon, enabled bool, act keymap.Action, place core.NavPlace) layout.Dimensions {
	const size = 26
	if !enabled {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return u.area(id+":off", func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(theme.IconToolbar)
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				return drawIcon(gtx, ic, theme.TextFaint)
			})
		})(gtx)
	}
	m.area.AbsolutePosition = true
	m.width = navMenuWidth
	chevron := func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(size)
			gtx.Constraints = layout.Exact(image.Pt(px, px))
			if c.Hovered() || m.area.Active() {
				bg := theme.SurfaceRaised
				if m.area.Active() {
					bg = theme.Selected
				}
				fillRoundRect(gtx, gtx.Constraints.Max, bg, gtx.Dp(theme.Radius))
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(theme.IconToolbar)
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				return drawIcon(gtx, ic, theme.Text)
			})
		}))
	}
	trigger := func(gtx layout.Context) layout.Dimensions {
		return u.hoverArea(gtx, t, func(gtx layout.Context) layout.Dimensions {
			dims := chevron(gtx)
			if !t.showing(gtx.Now) || m.area.Active() {
				return dims
			}
			title, detail := u.navLine(place)
			tip := string(act)
			if info, ok := keymap.Lookup(act); ok {
				tip = info.Label
			}
			u.tooltipBox(gtx, "tooltip:"+id, dims.Size, tipBelow, 300, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, tip).Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
							}),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.hint(act)).Layout),
						)
					}),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, title).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if detail == "" {
							return layout.Dimensions{}
						}
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout(gtx)
					}),
				)
			})
			return dims
		})
	}
	return m.layoutLazy(u, gtx, trigger, func() []menuItem { return u.navMenu(dir) })
}

func (v *titleBarView) navButtons(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if v.navBack.Clicked(gtx) {
			u.navGo(core.NavigateBack{})
		}
		if v.navForward.Clicked(gtx) {
			u.navGo(core.NavigateForward{})
		}
		back, forward := u.state.CanNavigate(-1), u.state.CanNavigate(1)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.navButton(gtx, &v.navBack, &v.navBackTip, &v.navBackMenu, -1, "btn:nav-back", u.icons.navBack, back, keymap.NavigateBack, u.navStep(-1))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.navButton(gtx, &v.navForward, &v.navForwardTip, &v.navForwardMenu, 1, "btn:nav-forward", u.icons.navForward, forward, keymap.NavigateForward, u.navStep(1))
			}),
		)
	}
}

func (u *UI) navFrom() string {
	behind := u.state.Nav.Behind(1)
	if len(behind) == 0 {
		return ""
	}
	src := behind[0]
	if src.Kind != core.PanePR || src.Anchor == "" || u.pulls == nil {
		return ""
	}
	who := "a comment"
	if d, ok := u.pulls.PRDetail(src.WorktreeID, src.PR); ok {
		for _, t := range d.Threads {
			if core.ID(t.ID) == src.Anchor && len(t.Comments) > 0 {
				who = t.Comments[0].Author + "'s comment"
				break
			}
		}
	}
	return fmt.Sprintf("from #%d · %s", src.PR, who)
}

func (u *UI) navStep(dir int) core.NavPlace {
	p, _ := u.state.NavNext(dir)
	return p
}
