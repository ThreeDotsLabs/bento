package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/widget"

	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) navWindow(p core.NavPlace) {
	show := func(on, off uiview.ToolWindowID) {
		if !u.keptInSidebar(on) && !u.docks.shown(on) {
			return
		}
		u.docks.hide(off)
		u.docks.show(on)
	}
	switch {
	case p.Kind == core.PanePR, p.Kind == core.PaneDiff && p.PR > 0:
		show(uiview.TwPulls, uiview.TwCommit)
	case p.Kind == core.PaneDiff && p.Commit != "" && u.prCommitOf(p.WorktreeID) == p.Commit:
		show(uiview.TwPulls, uiview.TwCommit)
	case p.Kind == core.PaneDiff && (p.Branch || p.Commit != ""):
		show(uiview.TwBranch, uiview.TwCommit)
	case p.Kind == core.PaneDiff:
		show(uiview.TwCommit, uiview.TwPulls)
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
	if p.WorktreeID == core.TerminalHome {
		if asked {
			u.terminalWin.goTo = p.TabID
		}
		return
	}
	if !quiet {
		u.navWindow(p)
	}
	if asked && u.focusArea == uiview.AreaTerminal {
		u.focusArea = uiview.AreaPane
		u.askRefocus()
	}
	if asked && navTakesKeyboard(p) {
		u.focusArea = uiview.AreaPane
		u.askRefocus()
	}
	switch p.Kind {
	case core.PaneDiff:
		if p.Anchor != "" {
			u.diff.ScrollTo = p.Anchor
		}
		if p.InView.Line > 0 {
			side := core.SideNew
			if p.InView.Old {
				side = core.SideOld
			}
			u.diff.BackTo = codeview.DiffBack{Path: p.Path, Pr: p.PR, Branch: p.Branch, At: codeview.LineAnchor{Ok: true, Side: side, No: p.InView.Line}}
		}
	case core.PanePR:
		u.PrTab.BackTo, u.PrTab.BackPending = p.Anchor, true
	case core.PaneShip:
		if quiet && p.Path != "" {
			u.ShipChangesOf(uiview.HomeShip).RestoreTo(p.TabID, p.Path)
		}
	}
	if o := p.Overview; quiet && o != nil && o.File != "" {
		u.ShipChangesOf(uiview.HomeOverviewShip).RestoreTo(o.Card, o.File)
	}
}

type navInSent struct {
	cursor, n int
	in        core.NoteNavIn
}

func (u *UI) reportPlace() {
	u.ReportCaret()
	tab, ok := u.state.ActiveTab()
	if !ok || u.OverviewOpen() {
		return
	}
	cur, ok := u.state.Nav.Current()
	if !ok || cur.TabID != tab.ID || cur.Kind != tab.Kind() {
		return
	}
	in := core.NoteNavIn{TabID: tab.ID, Anchor: cur.Anchor, InView: cur.InView}
	switch tab.Kind() {
	case core.PaneDiff:
		if in.InView, ok = u.diff.InView(cur); !ok {
			return
		}
	case core.PanePR:
		if in.Anchor, ok = u.PrTab.InView(cur); !ok {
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
	u.sink.Cmds = append(u.sink.Cmds, in)
}

func (u *UI) JumpIn(anchor core.ID) {
	if tab, ok := u.state.ActiveTab(); ok {
		u.sink.Push(core.NavJump{TabID: tab.ID, Anchor: anchor})
	}
}

func (u *UI) NavGo(cmd core.Command) {
	u.navAsked = true
	u.Overview.Cards.ByHistory = true
	u.sink.Push(cmd)
}

func navTakesKeyboard(p core.NavPlace) bool { return p.Kind == core.PaneEditor }

func (u *UI) NavLine(p core.NavPlace) (string, string) {
	if p.Overview != nil {
		return u.OverviewPlaceLine(*p.Overview)
	}
	if p.WorktreeID == core.TerminalHome {
		detail := recentDetail(p.Kind, core.Space{}, core.Worktree{ID: core.TerminalHome}, false)
		if _, _, open := u.state.TabHomeOf(p.TabID); !open {
			detail = navReopens + " · " + detail
		}
		return p.Title, detail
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
		switch {
		case p.Branch:
			kind = "branch diff"
		case p.Commit != "":
			kind = "commit diff"
		}
		return p.Title, kind + " · " + sp.Name + " / " + wt.DisplayName()
	case core.PanePR:
		pr, _ := u.KnownPR(wt.ID, p.PR)
		return p.Title, "pull request · " + shipview.PrStateWord(pr) + " · " + sp.Name + " / " + wt.DisplayName()
	case core.PaneEditor:
		title := p.Title
		if p.Line > 0 {
			title = fmt.Sprintf("%s:%d", p.Title, p.Line)
		}
		return title, "editor · " + p.Path + " · " + sp.Name + " / " + wt.DisplayName()
	}
	detail := recentDetail(p.Kind, sp, wt, false)
	title := p.Title
	if _, t, open := u.TabByID(p.TabID); !open {
		detail = navReopens + " · " + detail
	} else if t.Title != "" {
		title = t.Title
	}
	return title, detail
}

const navReopens = "closed · reopens"

func (u *UI) navMenu(dir int) []menus.MenuItem {
	places := u.state.Nav.Behind(navMenuRows)
	if dir > 0 {
		places = u.state.Nav.Ahead(navMenuRows)
	}
	items := make([]menus.MenuItem, 0, len(places))
	steps := 0
	for i, p := range places {
		title, detail := u.NavLine(p)
		if !u.state.Reachable(p) {
			items = append(items, menus.MenuItem{Id: fmt.Sprintf("nav-passed:%d", i), Label: title, Hint: u.navPassed(p) + " · " + detail, Disabled: true})
			continue
		}
		steps++
		delta := steps * dir
		items = append(items, menus.MenuItem{
			Id:     fmt.Sprintf("nav-step:%d", delta),
			Label:  title,
			Hint:   detail,
			Action: func() { u.NavGo(core.NavigateSteps{Delta: delta}) },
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

func (u *UI) navButton(gtx layout.Context, c *widget.Clickable, t *kit.Tooltip, m *menus.Menu, dir int, id string, ic *widget.Icon, enabled bool, act keymap.Action, place core.NavPlace) layout.Dimensions {
	const size = 28
	if !enabled {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return u.Area(id+":off", func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(theme.IconToolbar)
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				return kit.DrawIcon(gtx, ic, theme.TextFaint)
			})
		})(gtx)
	}
	m.Area.AbsolutePosition = true
	m.Width = navMenuWidth
	chevron := func(gtx layout.Context) layout.Dimensions {
		dims := c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(size)
			gtx.Constraints = layout.Exact(image.Pt(px, px))
			if c.Hovered() || m.Area.Active() {
				bg := theme.SurfaceRaised
				if m.Area.Active() {
					bg = theme.Selected
				}
				kit.FillRoundRect(gtx, gtx.Constraints.Max, bg, kit.ButtonRadius(gtx))
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(theme.IconToolbar)
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				return kit.DrawIcon(gtx, ic, theme.Text)
			})
		}))
		u.RingAround(gtx, c, dims.Size, kit.ButtonRadius(gtx))
		return dims
	}
	trigger := func(gtx layout.Context) layout.Dimensions {
		return u.HoverArea(gtx, t, func(gtx layout.Context) layout.Dimensions {
			dims := chevron(gtx)
			if u.KeysHeld {
				u.HeldKey(gtx, id, act, dims.Size, kit.KeyOnCorner)
			}
			if !t.Showing(gtx.Now) || m.Area.Active() {
				return dims
			}
			title, detail := u.NavLine(place)
			tip := string(act)
			if info, ok := keymap.Lookup(act); ok {
				tip = info.Label
			}
			u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipBelow, 300, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, tip).Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
							}),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.Hint(act)).Layout),
						)
					}),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, title).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if detail == "" {
							return layout.Dimensions{}
						}
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout(gtx)
					}),
				)
			})
			return dims
		})
	}
	return m.LayoutLazy(&u.Menus, gtx, trigger, func() []menus.MenuItem { return u.navMenu(dir) })
}

func (v *titleBarView) navButtons(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if v.navBack.Clicked(gtx) {
			u.CountByHand(keymap.NavigateBack)
			u.NavGo(core.NavigateBack{})
		}
		if v.navForward.Clicked(gtx) {
			u.CountByHand(keymap.NavigateForward)
			u.NavGo(core.NavigateForward{})
		}
		back, forward := u.state.CanNavigate(-1), u.state.CanNavigate(1)
		return capsuleGround(gtx, capsulePad, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.navButton(gtx, &v.navBack, &v.navBackTip, &v.navBackMenu, -1, "btn:nav-back", u.icons.NavBack, back, keymap.NavigateBack, u.navStep(-1))
				}),
				kit.Hspace(capsulePad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.navButton(gtx, &v.navForward, &v.navForwardTip, &v.navForwardMenu, 1, "btn:nav-forward", u.icons.NavForward, forward, keymap.NavigateForward, u.navStep(1))
				}),
			)
		})
	}
}

func (u *UI) NavFrom() string {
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

func capsuleGround(gtx layout.Context, padX unit.Dp, content layout.Widget) layout.Dimensions {
	return capsuleGroundFill(gtx, padX, kit.BarCapsuleFill(), content)
}

func capsuleGroundFill(gtx layout.Context, padX unit.Dp, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	return capsuleGroundAt(gtx, gtx.Dp(padX), gtx.Dp(padX), fill, content)
}

func capsuleGroundAt(gtx layout.Context, left, right int, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	return kit.CapsuleAt(gtx, capsuleHeight, capsulePad, left, right, fill, content)
}

const (
	capsuleHeight unit.Dp = 36
	capsulePad    unit.Dp = 4
	barGap                = kit.BarGap
)
