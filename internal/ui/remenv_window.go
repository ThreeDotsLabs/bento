package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) LayoutLinkPick(gtx layout.Context, pane core.ID, size image.Point, anchor func(link term.Link, panel image.Point) image.Point) {
	p := &u.popup
	c := p.pick
	if p.Kind != uiview.PopupLinkPick || c == nil || c.pane != pane {
		return
	}
	c.fresh, c.drawn = false, gtx.Now
	if u.clickedOutside(gtx, uiview.PopupIDs[uiview.PopupLinkPick]) {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	total := len(c.found.Targets)
	more := total > linkPickRows
	rows := func() int {
		if more {
			return len(c.shown) + 1
		}
		return len(c.shown)
	}
	pick := func() {
		switch {
		case p.Selected >= 0 && p.Selected < len(c.shown):
			found, t, system := c.found, c.found.Targets[c.shown[p.Selected]], c.system
			u.ClosePopup()
			u.OpenLinkTarget(c.pane, found, t, system)
		case more && p.Selected == len(c.shown):
			text := c.found.Text
			u.ClosePopup()
			u.goToFileFor(text)
		}
	}
	if p.PickNow {
		p.PickNow = false
		pick()
		return
	}
	for {
		ev, ok := gtx.Event(codeview.DigitFilters(&p.Query,
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameReturn},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := p.digitRow(uiview.FieldDigit(e, p.Query.Text())); i >= 0 {
			p.Selected = i
			pick()
			return
		}
		n := rows()
		switch {
		case e.Name == key.NameEscape:
			u.Escape()
			return
		case n == 0:
		case e.Name == key.NameDownArrow:
			p.Selected = (p.Selected + 1) % n
		case e.Name == key.NameUpArrow:
			p.Selected = (p.Selected - 1 + n) % n
		case e.Name == key.NameReturn:
			pick()
			return
		}
	}
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			c.filter(p.Query.Text())
			p.Selected, p.Scroll = 0, 0
		case widget.SubmitEvent:
			pick()
			return
		}
	}
	for len(p.Clicks) < total {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for k := range c.shown {
		if p.Clicks[k].Clicked(gtx) {
			p.Selected = k
			pick()
			return
		}
	}
	if more && c.more.Clicked(gtx) {
		p.Selected = len(c.shown)
		pick()
		return
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, min(p.Selected, max(len(c.shown)-1, 0)), linkPickRows, len(c.shown))

	pad := gtx.Dp(theme.PadSmall)
	width := min(gtx.Dp(560), size.X-2*pad)
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(size.Y, gtx.Dp(400)))}
	macro := op.Record(gtx.Ops)
	dims := u.TabScoped(g, "popup:link-pick", func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, surfaceList(), u.Area("popup:link-pick", func(gtx layout.Context) layout.Dimensions {
			return u.linkPickPanel(gtx, c, more)
		}))
	})
	panel := macro.Stop()

	deferred := op.Record(gtx.Ops)
	far := gtx.Dp(20000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.Area("popup:link-pick:scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(2*far, 2*far)}
	})(gtx)
	scrim.Pop()
	at := op.Offset(anchor(c.link, dims.Size)).Push(gtx.Ops)
	panel.Add(gtx.Ops)
	at.Pop()
	kit.Defer(gtx, deferred.Stop())
}

func (u *UI) linkPickPanel(gtx layout.Context, c *linkPick, more bool) layout.Dimensions {
	p := &u.popup
	total := len(c.found.Targets)
	what := "files"
	if total > 0 && c.found.Targets[0].Dir {
		what = "folders"
	}
	count := fmt.Sprintf("%d %s", total, what)
	if _, wt, _, ok := u.state.Pane(c.pane); ok {
		count += " in " + wt.DisplayName()
	}
	if len(c.shown) != total {
		count = fmt.Sprintf("%d of %d %s", len(c.shown), total, what)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.LabelledBox("link-pick:title", u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, c.found.Text).Layout)),
					kit.Hspace(theme.Pad),
					layout.Rigid(kit.LabelledBox("link-pick:count:"+countIDOf(count, len(c.shown) != total), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, u.Area("field:link-pick", func(gtx layout.Context) layout.Dimensions {
						return u.Editor(&p.Query, "type to filter").Layout(gtx)
					})),
				)
			})
		}),
		layout.Rigid(kit.Hline(theme.BorderLight)),
		kit.Vspace(4),
	}
	if len(c.shown) == 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Top: 6, Bottom: 6}.Layout(gtx,
				kit.Labelled("link-pick:empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "nothing matches").Layout))
		}))
	}
	for k := p.Scroll; k < min(p.Scroll+linkPickRows, len(c.shown)); k++ {
		children = append(children, layout.Rigid(u.linkPickRow(c, k)))
	}
	children = append(children, kit.Vspace(4))
	if more {
		children = append(children,
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ClickRow(gtx, &c.more, "link-pick:more", p.Selected == len(c.shown), theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Accent, fmt.Sprintf("All %d in Go to File…", total)).Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.Hint(keymap.GotoFile)).Layout),
						)
					})
				})
			}),
		)
	}
	verb := "open"
	if what == "folders" {
		verb = "show in Files"
	}
	children = append(children,
		layout.Rigid(kit.Hline(theme.BorderLight)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx,
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keymap.Spell("↑↓ move · ↩ ")+verb+" · type to filter · Esc close").Layout)
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) linkPickRow(c *linkPick, k int) layout.Widget {
	p := &u.popup
	t := c.found.Targets[c.shown[k]]
	name, in := linkTargetName(t)
	id := in + "/" + name
	if in == "" {
		id = name
	}
	mark, markColour := "", theme.TextDim
	switch {
	case t.Changed:
		mark, markColour = "changed", theme.StatusColor(core.Working)
	case t.Open:
		mark = "open in a tab"
	}
	return func(gtx layout.Context) layout.Dimensions {
		return u.ClickRow(gtx, &p.Clicks[k], "link-pick:"+id, k == p.Selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(k == p.Selected).Add(gtx.Ops)
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					u.RowNumber("link-pick:"+id, p.rowKey(k)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if t.Dir {
							return kit.SmallIconColour(gtx, u.icons.Folder, theme.IconInline, theme.TextDim)
						}
						return u.FileIcon("link-pick:"+id, name, theme.IconInline)(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, in)
						l.MaxLines, l.Truncator = 1, "…"
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if mark == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx,
							kit.LabelledBox("link-pick:mark:"+id+":"+mark, u.Label(theme.FontUI, theme.TextSizeSmall, markColour, mark).Layout))
					}),
				)
			})
		})
	}
}

func (u *UI) LinkPickPane() (pane core.ID, ok bool) {
	if c := u.popup.pick; u.popup.Kind == uiview.PopupLinkPick && c != nil {
		return c.pane, true
	}
	return "", false
}

func (u *UI) OpenLinkPick(pane core.ID, link term.Link, found core.LinkTargets, system bool) {
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupLinkPick}, pick: &linkPick{pane: pane, link: link, found: found, system: system, fresh: true}}
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
	u.popup.pick.filter("")
}

func (u *UI) HasLinkSource() bool { return u.links != nil }

func (u *UI) SplitDragging() bool { return u.main.pane.dragging() || u.terminal.pane.dragging() }

func (u *UI) OpenOverviewNewTab() {
	u.LookForAgents()
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupOverviewNew}})
	p := &u.popup
	p.Query.SingleLine, p.Query.Submit = true, true
	p.Entries = u.OverviewNewEntries("")
}

func (u *UI) backToOverviewNew() bool {
	p := &u.popup
	if p.Kind != uiview.PopupNewTab || p.at == nil || !p.at.Card {
		return false
	}
	q, origin := p.backQuery, p.Origin
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupOverviewNew, Origin: origin}}
	p.Query.SingleLine, p.Query.Submit = true, true
	p.Query.SetText(q)
	p.Query.SetCaret(len(q), len(q))
	p.Entries = u.OverviewNewEntries(q)
	return true
}

func (u *UI) activateOverviewNew() {
	p := &u.popup
	if p.Selected < 0 || p.Selected >= len(p.Entries) {
		return
	}
	id := p.Entries[p.Selected].Id
	if link, ok := strings.CutPrefix(id, "link:"); ok {
		u.ClosePopup()
		u.StartWorkFrom(link)
		return
	}
	wtID := core.ID(strings.TrimPrefix(id, "where:"))
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			if wt := &sp.Worktrees[j]; wt.ID == wtID {
				at := windowview.NewTabPlace{Sp: *sp, Wt: *wt, Card: true}
				q, origin := p.Query.Text(), p.Origin
				u.popup = popupState{newTabPopup: newTabPopup{at: &at, backQuery: q}, PopupList: uiview.PopupList{Kind: uiview.PopupNewTab, Origin: origin}}
				u.popup.Entries = u.newTabEntriesAt(at)
				return
			}
		}
	}
}

func (u *UI) layoutOverviewNew(gtx layout.Context) {
	p := &u.popup
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	n := len(p.Entries)
	for {
		ev, ok := p.numberedEvent(gtx, &p.Query, []key.Modifiers{0, uiview.RecentNumberMods()},
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &p.Query, Name: key.NameReturn},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case p.selectNumber(e, uiview.RecentNumberMods()), p.Query.Text() == "" && p.selectNumber(e, 0):
			u.activateOverviewNew()
			return
		case e.Name == key.NameEscape:
			u.Escape()
			return
		case n == 0:
		case e.Name == key.NameDownArrow, e.Name == key.NameTab && !e.Modifiers.Contain(key.ModShift):
			p.Selected = (p.Selected + 1) % n
		case e.Name == key.NameUpArrow, e.Name == key.NameTab:
			p.Selected = (p.Selected - 1 + n) % n
		case e.Name == key.NameReturn:
			u.activateOverviewNew()
			return
		}
	}
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			p.Entries = u.OverviewNewEntries(p.Query.Text())
			p.Selected, p.Scroll = 0, 0
			n = len(p.Entries)
		case widget.SubmitEvent:
			u.activateOverviewNew()
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range p.Entries {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			u.activateOverviewNew()
			return
		}
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, p.Selected, recentVisibleRows, n)
	u.Overlay(gtx, layout.N, 120, 560, "popup:ovnew", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		var idx []int
		for i := p.Scroll; i < min(p.Scroll+recentVisibleRows, n); i++ {
			idx = append(idx, i)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, u.Area("field:ovnew", func(gtx layout.Context) layout.Dimensions {
					return u.Editor(&p.Query, "New tab in… (type a space, a worktree, or paste an issue link)").Layout(gtx)
				}))
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n == 0 {
					return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx,
						kit.Labelled("ovnew:empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "no worktree matches").Layout))
				}
				return u.PopupColumn(gtx, "ovnew:", "New tab in…", idx)
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "type finds a worktree · "+p.recentNumberHint()+keymap.Spell(" picks · ↑↓ move · ↩ picks · Esc closes")).Layout)
			}),
		)
	})
}

func (u *UI) OpenOverviewRecent() {
	entries := u.PlaceEntries()
	selected := 0
	if len(entries) > 1 && entries[0].Current {
		selected = 1
	}
	u.CountUse(func(c *reportpb.Usage) { c.NavigationOpened.RecentTabs++ })
	u.openPopup(popupState{recentPopup: recentPopup{places: true, recentAll: entries}, PopupList: uiview.PopupList{Kind: uiview.PopupRecent, Entries: entries, Selected: selected}})
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
}

func (u *UI) OverviewRecentOpen() bool { return u.popup.Kind == uiview.PopupRecent && u.popup.places }

func (u *UI) OpenAskedWorktree(card core.ApprovalCard, it core.ApprovalItem) {
	sp, ok := u.state.Space(windowview.AskedSpace(card, it))
	if !ok {
		return
	}
	u.openNewWorktree(sp.ID)
	f := u.popup.task
	if f == nil {
		return
	}
	u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: false})
	f.handOver = &core.HandOverRow{CardID: card.ID, ItemID: it.ID}
	{
		f.text.SetText(it.Param("prompt"))
		f.text.SetCaret(f.text.Len(), f.text.Len())
		if b := it.Param("branch"); b != "" {
			f.branch.SetText(b)
			f.named, f.edited = b, true
		}
	}
}

func (u *UI) DockHasKeys() bool {
	if !u.OverviewOpen() {
		return false
	}
	id := windowOfArea(u.focusArea)
	return id != uiview.TwNone && u.columnOf(id) != nil
}

func (u *UI) overviewRailButton(id uiview.ToolWindowID) {
	s := u.sideOf(id)
	if !s.folded || u.inRowDock(id) {
		u.toggleToolWindow(id)
		return
	}
	if s.peek && u.docks.shown(id) {
		u.ClosePeek()
		return
	}
	if !u.docks.shown(id) {
		if sp, ok := u.ActiveNoGit(); ok && uiview.GitWindow(id) {
			u.sayNoGit(sp)
			return
		}
		u.ShowToolWindow(id)
	}
	if !u.docks.shown(id) {
		return
	}
	s.peek = true
	u.focusWindow(id)
}

func (u *UI) focusWindow(id uiview.ToolWindowID) {
	u.focusArea, u.lastToolWindow = toolWindows[id].area, id
	if id == uiview.TwConcierge {
		u.Term.Refocus = core.CallerConcierge
	}
}

func (u *UI) Peeking() bool {
	for i := range u.sides {
		if s := &u.sides[i]; s.folded && s.peek {
			return true
		}
	}
	return false
}

func (u *UI) ClosePeek() {
	for i := range u.sides {
		s := &u.sides[i]
		if !s.peek {
			continue
		}
		s.peek = false
		if id := windowOfArea(u.focusArea); id != uiview.TwNone && u.sideOf(id) == s {
			u.focusArea = uiview.AreaOverview
			u.leaveField = u.inField
			u.Overview.Deck.FocusFor = ""
			u.Overview.Deck.RootFocus = !u.OverviewInside()
		}
	}
}

func (u *UI) layoutPeek(gtx layout.Context) {
	box := image.Rectangle{Max: gtx.Constraints.Max}
	for i := range u.sides {
		s := &u.sides[i]
		if !s.folded || !s.peek {
			continue
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &s.peekTag, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
				u.ClosePeek()
			}
		}
		if !s.peek {
			continue
		}
		size := box.Size()
		beside := clip.Rect(box).Push(gtx.Ops)
		event.Op(gtx.Ops, &s.peekTag)
		beside.Pop()
		w := min(gtx.Dp(s.width(u)), size.X)
		x, edge := box.Min.X, box.Min.X+w
		if s.right {
			x, edge = box.Max.X-w, box.Max.X-w-1
		}
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(w, size.Y))
		t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		name := "peek:left"
		if s.right {
			name = "peek:right"
		}
		kit.LabelledBox(name, func(gtx layout.Context) layout.Dimensions {
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, &s.peekBlock)
			area.Pop()
			return u.layoutSide(gtx, s)
		})(cgtx)
		t.Pop()
		kit.FillRectAt(gtx, image.Rect(edge, 0, edge+1, size.Y), theme.Border)
	}
}

func (u *UI) foldedAway(id uiview.ToolWindowID) bool {
	s := u.sideOf(id)
	return u.docks.shown(id) && s.folded && !s.peek && !u.inRowDock(id)
}

func (u *UI) FocusedToolWindow() uiview.ToolWindowID { return windowOfArea(u.focusArea) }

func (u *UI) ToolWindowShown(id uiview.ToolWindowID) bool { return u.docks.shown(id) }

func (u *UI) ConciergePeeking() bool { return u.sideOf(uiview.TwConcierge).peek }

func (u *UI) OverviewPanelShown() bool { return u.overviewPanel() != nil }

func (u *UI) OverviewPanelRight() bool {
	s := u.overviewPanel()
	return s != nil && s.right && !u.inRowDock(uiview.TwAgents)
}

func (u *UI) RenameAgent(ag core.Agent) {
	tab, ok := u.TabOf(&ag)
	if !ok {
		return
	}
	front, _ := u.state.ActiveTab()
	u.StartRename(uiview.RenameTab, tab.ID, u.AgentTitle(&ag))
	if front.ID != tab.ID || u.state.Overview.Open {
		u.sink.Push(core.FocusAgent{ID: ag.ID})
		u.rename.age = -windowview.RenameBringForward
	}
}

func (u *UI) Renaming(kind uiview.RenameKind, id core.ID) bool { return u.rename.active(kind, id) }

func (u *UI) RenameEditor(gtx layout.Context, id string) layout.Dimensions {
	return u.rename.editor(u, gtx, id)
}

var askedSections = []rowSection{
	{name: "asked", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine { return windowview.AskedLines(&u.WindowView, x) }, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Param(core.ParamAskedFor) != "" && !core.ByHand(it)
	}},
	{name: "byhand", whole: true, lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine { return windowview.ByHandLines(&u.WindowView, x) }, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.ByHandFull(gtx, x)
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return core.ByHand(it)
	}},
}

func (u *UI) NoteComposer() (open bool, card core.ID) {
	c := &u.review.Composer
	return c.Open, c.Card
}

func (u *UI) SetModelSource(s windowview.ModelSource) { u.modelSrc = s }

func (u *UI) SetAgentSource(s windowview.AgentSource) { u.agentSrc = s }

func (u *UI) LookForAgents() {
	if u.agentSrc == nil || !u.agentsLooked.IsZero() && u.now.Sub(u.agentsLooked) < windowview.AgentsLookEvery {
		return
	}
	u.agentsLooked = u.now
	u.agentSrc.RefreshInstalledAgents()
}

func (u *UI) SpaceConfigOf(sp core.Space, now time.Time) spaceconfig.Config {
	if u.spaceConfig == nil || sp.Path == "" {
		return spaceconfig.Config{}
	}
	if u.spaceCfgCache == nil {
		u.spaceCfgCache = map[string]cachedSpaceConfig{}
	}
	c, ok := u.spaceCfgCache[sp.Path]
	if c.read == nil && (!ok || now.Sub(c.at) > spaceConfigTTL) {
		c.read = u.readSpaceConfig(sp.Path)
		if !ok {
			c = takeSpaceConfig(c, now, time.After(spaceConfigFirstWait))
		}
	}
	if c.read != nil {
		c = takeSpaceConfig(c, now, nil)
	}
	if c.read != nil {
		u.WakeAt(now.Add(40 * time.Millisecond))
	}
	u.spaceCfgCache[sp.Path] = c
	return c.cfg
}

const spaceConfigFirstWait = 2 * time.Millisecond

func (u *UI) readSpaceConfig(root string) chan spaceconfig.Config {
	ch := make(chan spaceconfig.Config, 1)
	src := u.spaceConfig
	read := func() {
		cfg, _ := src.SpaceConfig(root)
		ch <- cfg
	}
	if u.spaceCfgReads == nil {
		read()
	} else {
		u.spaceCfgReads(read)
	}
	return ch
}

func takeSpaceConfig(c cachedSpaceConfig, now time.Time, wait <-chan time.Time) cachedSpaceConfig {
	if wait == nil {
		select {
		case cfg := <-c.read:
			return cachedSpaceConfig{cfg: cfg, at: now}
		default:
			return c
		}
	}
	select {
	case cfg := <-c.read:
		return cachedSpaceConfig{cfg: cfg, at: now}
	case <-wait:
		return c
	}
}

func (u *UI) SetSpaceConfigReads(run func(read func())) { u.spaceCfgReads = run }

func (u *UI) SetAskHead(h *uiview.AskHeadParts) { u.askHead = h }

func (u *UI) HoldSpacesTop(gtx layout.Context, l *layout.List, rows []uiview.TreeRow) bool {
	held := u.keep.spacesTop != nil
	u.holdTop(gtx, l, &u.keep.spacesTop, rows)
	return held
}

func (u *UI) SpacesCursor(rows []uiview.TreeRow) int { return u.spacesCursor(rows) }

func (u *UI) HasSandboxSource() bool { return u.sandbox != nil }

func (u *UI) SandboxPaste(pane core.ID, text string, ctrlV bool, ask func(core.PictureAsk, func(int)), typeText func()) {
	u.sandbox.PasteInTab(pane, text, ctrlV, ask, typeText)
}

func (u *UI) HasFreshnessSource() bool { return u.fresh != nil }

func (u *UI) NestedWorktrees(sp *core.Space, kept []*core.Worktree, wts []*core.Worktree, depths []int8) ([]*core.Worktree, []int8) {
	for _, n := range u.nested(sp, kept) {
		wts, depths = append(wts, n.wt), append(depths, n.depth)
	}
	return wts, depths
}

func (u *UI) overviewShipCtx(gtx layout.Context, f *windowview.OvShipFrame, wt core.Worktree, card core.ApprovalCard) *shipview.ShipCtx {
	c, _ := f.Ctx.(*shipview.ShipCtx)
	if c == nil {
		c = &shipview.ShipCtx{}
		f.Ctx = c
	} else if f.Frame == u.frameN && c.Card.ID == card.ID && c.Card.Proposal == card.Proposal && c.Wt.ID == wt.ID {
		return c
	}
	u.FillShipCtx(c, gtx, wt, card, "")
	f.Frame = u.frameN
	return c
}

func (u *UI) OverviewShipViewName(gtx layout.Context, f *windowview.OvShipFrame, wt core.Worktree, card core.ApprovalCard, view string) (label, id, tip string) {
	return u.ShipViewName(u.overviewShipCtx(gtx, f, wt, card), view)
}

func (u *UI) OverviewShipSee(gtx layout.Context, f *windowview.OvShipFrame, wt core.Worktree, front core.ApprovalCard, behind bool) (core.Worktree, core.ApprovalCard) {
	h := u.CardWidgets(front.ID).Home(uiview.HomeOverviewShip)
	card, _ := u.See(gtx, h, uiview.HomeOverviewShip, front, false)
	c := u.overviewShipCtx(gtx, f, wt, card)
	c.Behind, c.Home = behind, h
	u.ShipClicks(gtx, c)
	return c.Wt, c.Card
}

func (u *UI) ShowShipFileLater(k uiview.HomeKind, key string) {
	u.ShipChangesOf(k).ShowLater(key, "")
}

func (u *UI) OverviewShipLayout(gtx layout.Context, f *windowview.OvShipFrame, view string, pr, prFoot layout.Widget) layout.Dimensions {
	c := f.Ctx.(*shipview.ShipCtx)
	head := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28, Right: 28, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.ShipHeadLines(c)...)
		})
	})
	notes := layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.ShipNotesBar(gtx, c) })
	body := layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		if c.Behind {
			gtx = gtx.Disabled()
		}
		return u.ShipViewBody(gtx, c, view)
	})
	if pr != nil {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, head, notes, layout.Rigid(kit.Hline(theme.Border)), body,
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(pr),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(prFoot),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, head, notes, layout.Rigid(kit.Hline(theme.Border)), body,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SendBackBox(gtx, c) }),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.ShipFooter(gtx, c) }),
	)
}

func (u *UI) shipAskFootButtons(card core.ApprovalCard, now time.Time) []uiview.FootButton {
	return u.ShipFootButtons(u.shipAskCtx(card, now), "")
}

func (u *UI) ApprovalAskView(gtx layout.Context, card core.ApprovalCard, where string) uiview.SlotView {
	var v uiview.SlotView
	var newer core.ApprovalCard
	if card.Open() && !card.IsShip() {
		h := u.CardWidgets(card.ID).Home(uiview.HomeAsk)
		card, newer = u.See(gtx, h, uiview.HomeAsk, card, false)
	}
	v = u.ApprovalBar(card)
	v.Bold = true
	if card.State == core.CardWithdrawn {
		v.Text, v.Note, v.Actions = u.CardTitle(card), uiview.JoinNonEmpty(" · ", where, u.WithdrawnWords(card)), nil
		v.Icon, v.IconInk, v.Accent = u.icons.Info, theme.TextDim, theme.TextDim
		return v
	}
	if newer.ID != "" {
		v.Text = u.CardTitle(card)
		v.Note = uiview.JoinNonEmpty(" · ", where, uiview.ShowFirst(newer))
		h := u.CardWidgets(card.ID).Home(uiview.HomeAsk)
		show := uiview.StripAction{Id: "card:" + string(card.Caller) + ":show-newer", Label: "Show Proposal " + strconv.Itoa(newer.Proposal), Primary: true, Keeps: true, Do: func() {
			h.Held, h.Shown, h.Landed = core.ApprovalCard{}, newer.Proposal, u.now
			u.WakeAt(u.now)
		}}
		_, batch := u.CardBatch(card)
		v.Actions = u.askFootActions(card, u.CardFootButtons(card, u.CardWidgets(card.ID), batch, newer, gtx.Now), show)
		return v
	}
	switch {
	case card.Open():
		if !card.IsShip() {
			v.Text = u.CardTitle(card)
			titles := make([]string, 0, len(card.Items))
			for _, x := range card.Items {
				titles = append(titles, x.Title)
			}
			v.Note = uiview.JoinNonEmpty(" · ", strings.Join(titles, ", "), v.Note)
		}
		v.Note = uiview.JoinNonEmpty(" · ", where, u.AskedAgo(card.Created), v.Note)
		var review uiview.StripAction
		for _, a := range v.Actions {
			if a.Id == "card:"+string(card.Caller)+":large" {
				review = a
			}
		}
		review.Chord = u.BarChord()
		var foot []uiview.FootButton
		if card.IsShip() {
			foot = u.shipAskFootButtons(card, gtx.Now)
		} else {
			_, batch := u.CardBatch(card)
			foot = u.CardFootButtons(card, u.CardWidgets(card.ID), batch, core.ApprovalCard{}, gtx.Now)
		}
		v.Actions = u.askFootActions(card, foot, review)
		v.Foot = "Nothing runs until you approve."
		if slices.ContainsFunc(card.Items, func(x core.ApprovalItem) bool { return !x.Off && x.Kind.LeavesMac() }) {
			v.Foot = "What leaves the Mac always asks."
		}
	default:
		words, answers := u.cardEnd(card, gtx.Now)
		id := "card:" + string(card.Caller)
		_, stopped := u.StopOf(card, cardStepNumber(card))
		switch {
		case card.State == core.CardInterrupted, stopped && card.IsShip():
			v.Note = words
		default:
			if it, ok := uiview.FirstUndone(card); ok {
				v.Note = uiview.JoinNonEmpty(" · ", it.Title+": "+it.Error, u.ToldOfFailure(card))
			}
		}
		w := u.CardWidgets(card.ID)
		details := func() { w.Open = true }
		if wt := card.ShipFor(); wt != "" {
			details = func() { u.sink.Push(core.OpenShip{WorktreeID: wt}) }
		}
		v.Actions = []uiview.StripAction{{Id: id + ":details", Label: "Details", Do: details}}
		for _, a := range answers {
			act := uiview.StripAction{Id: id + ":" + a.name, Label: a.label, Primary: a.primary, Do: func() { a.do(u.now) }}
			if a.name == "continue" {
				act.Chord = u.BarChord()
			}
			v.Actions = append(v.Actions, act)
		}
	}
	return v
}

func (u *UI) AskHeldProposal(card core.ID) int {
	return u.CardWidgets(card).Home(uiview.HomeAsk).Held.Proposal
}

func (u *UI) CardFootKeys(card core.ID) (n, main int) {
	cw := u.CardWidgets(card)
	main = slices.Index(cw.Order, "send")
	if main < 0 {
		main = slices.Index(cw.Order, "approve")
	}
	return len(cw.Order), main
}

func (u *UI) SetCardFootKeys(card core.ID, pressed, lit int) {
	cw := u.CardWidgets(card)
	cw.Lit = ""
	if lit >= 0 {
		cw.Lit = cw.Order[lit]
	}
	if pressed >= 0 {
		cw.Press = cw.Order[pressed]
	}
}

func (u *UI) CardFootLit(card core.ID) bool { return u.CardWidgets(card).Lit != "" }

func (u *UI) CardAskReview(card core.ID) *widget.Clickable { return &u.CardWidgets(card).AskReview }

func (u *UI) See(gtx layout.Context, h *uiview.CardHome, k uiview.HomeKind, card core.ApprovalCard, auto bool) (shown, newer core.ApprovalCard) {
	onScreen := h.Frame != 0 && (h.Frame+1 == u.frameN || h.Frame == u.frameN) && h.Last.ID == card.ID
	if h.Show.Clicked(gtx) && h.Held.ID != "" && card.Open() {
		from := h.Held
		h.Held, h.Shown, h.Landed = core.ApprovalCard{}, card.Proposal, gtx.Now
		h.Morph.Land(u, gtx, from, card)
		u.WakeAt(gtx.Now)
	}
	switch {
	case !card.Open() || !onScreen || h.Shown == 0:
		h.Held, h.Shown = core.ApprovalCard{}, card.Proposal
		if !onScreen || !card.Open() {
			h.Morph.Reset()
		}
	case card.Proposal > h.Shown && h.Held.ID == "":
		holds := k.Holds() && card.Caller != core.CallerStart && !core.IsShipCaller(card.Caller)
		if !holds || auto && card.AfterUser != "" {
			from := h.Last
			h.Shown, h.Landed = card.Proposal, gtx.Now
			h.Morph.Land(u, gtx, from, card)
		} else {
			h.Held = h.Last
			h.Held.RevisingSince, h.Held.Next = time.Time{}, nil
		}
	case card.Proposal < h.Shown:
		h.Shown = card.Proposal
	}
	h.Frame = u.frameN
	u.CardDrawn(card.ID)
	if h.Held.ID != "" {
		h.Last = h.Held
		return h.Held, card
	}
	h.Last = card
	return card, core.ApprovalCard{}
}

func (u *UI) Guarded(h *uiview.CardHome, now time.Time) bool {
	if h.Landed.IsZero() {
		return false
	}
	left := uiview.ProposalGuard - now.Sub(h.Landed)
	if left <= 0 {
		return false
	}
	u.WakeAt(now.Add(left))
	return true
}

func (u *UI) CardDeaf(card core.ApprovalCard, now time.Time) bool {
	w := u.cards[card.ID]
	if w == nil {
		return false
	}
	for k := range w.Homes {
		h := &w.Homes[k]
		if h.Frame == 0 || h.Frame+1 < u.frameN {
			continue
		}
		if h.Held.ID != "" || u.Guarded(h, now) {
			return true
		}
	}
	return false
}

type cardEndAnswer struct {
	name, label string
	primary     bool
	click       func(w *shipview.CardWidgets) *widget.Clickable
	do          func(now time.Time)
}

func (u *UI) cardEnd(card core.ApprovalCard, now time.Time) (string, []cardEndAnswer) {
	dismiss := cardEndAnswer{name: "dismiss", label: "Not Now", click: func(w *shipview.CardWidgets) *widget.Clickable { return &w.Dismiss }, do: func(time.Time) {
		u.CardWidgets(card.ID).Open = false
		u.sink.Push(core.DismissCard{CardID: card.ID})
	}}
	retry := cardEndAnswer{name: "retry", label: "Retry From Here", primary: true, click: func(w *shipview.CardWidgets) *widget.Clickable { return &w.Retry }, do: func(now time.Time) {
		if it, ok := uiview.FirstUndone(card); ok {
			u.sink.Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: now})
		}
	}}
	if card.State == core.CardInterrupted {
		return "bento quit while this ran. Continue checks first what already happened, so nothing runs twice.", []cardEndAnswer{
			{name: "reject", label: "Discard", click: func(w *shipview.CardWidgets) *widget.Clickable { return &w.Reject }, do: func(now time.Time) {
				u.sink.Push(core.RejectCard{CardID: card.ID, At: now})
			}},
			{name: "continue", label: "Continue", primary: true, click: func(w *shipview.CardWidgets) *widget.Clickable { return &w.Cont }, do: func(now time.Time) {
				u.sink.Push(core.ContinueCard{CardID: card.ID, At: now})
			}},
		}
	}
	it, failed := uiview.FirstUndone(card)
	if !failed {
		return "", nil
	}
	num := cardStepNumber(card)
	if card.IsShip() {
		num = uiview.ShipStepNumbers(card)
	}
	if stop, ok := u.StopOf(card, num); ok {
		words := stop.Words
		if stop.Why != "" {
			words += ". " + stop.Why
		}
		out := []cardEndAnswer{dismiss}
		if stop.Skip {
			out = append(out, cardEndAnswer{name: "skip", label: stop.SkipLabel, primary: !stop.Retry, click: func(w *shipview.CardWidgets) *widget.Clickable { return &w.Skip }, do: func(now time.Time) {
				if f, ok := card.Failed(); ok {
					u.sink.Push(core.SkipAndGoOn{CardID: card.ID, ItemID: f.Item.ID, At: now})
				}
			}})
		}
		if stop.Retry {
			out = append(out, retry)
		}
		return words, out
	}
	words := uiview.UpperFirst(core.RowNoun(it)) + " did not happen; the rows before it stay done."
	if stopped, _, _, ok := card.Stopped(); ok {
		words = "You cancelled " + core.RowNoun(stopped) + "; the rows after it did not run."
		if stopped.Result == core.ResultDone {
			words = "You cancelled after " + core.RowNoun(stopped) + "; the rows after it did not run."
		}
	}
	if it.NoRetry {
		return words, []cardEndAnswer{dismiss}
	}
	return words, []cardEndAnswer{dismiss, retry}
}

func (u *UI) ToggleScratches() { u.scratchesOpen = !u.scratchesOpen }

func (u *UI) CountFindShown(current bool) {
	if current {
		u.FindShown.Current++
	} else {
		u.FindShown.Matches++
	}
}

func (u *UI) WindowHandsAt() time.Time { return u.handsAt }

func (u *UI) TerminalHeat(pane string) (perf.HeatMark, bool) {
	return u.HeatOf(perf.HeatTerminal(pane))
}

func (u *UI) CardAsk(gtx layout.Context, card core.ApprovalCard, id string, head *uiview.AskHeadParts, deaf bool, lit string, inCard bool) layout.Dimensions {
	cw := u.CardWidgets(card.ID)
	o := shipview.CardSheetOpts{ID: id, Home: uiview.HomeAsk, Head: head, Deaf: deaf, Lit: lit, InCard: inCard, Keys: func(gtx layout.Context) { u.TakeAskKeys(gtx, card.Caller) }}
	return u.CardSheet(gtx, card, core.ApprovalCard{}, o, func(gtx layout.Context) layout.Dimensions {
		cw.NoFoot, cw.InCard = true, inCard
		defer func() { cw.NoFoot, cw.InCard = false, false }()
		return u.ApprovalCardIn(gtx, card, true, true)
	})
}

func (u *UI) SetCardPress(card core.ID, name string) {
	u.CardWidgets(card).Press = name
	u.WakeAt(u.now)
}
