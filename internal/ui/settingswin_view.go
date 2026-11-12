package ui

import (
	"fmt"
	"image"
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

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var spacePageOrder = [...]struct {
	tab      spaceTab
	id, name string
}{
	{spaceTabOverview, "overview", "Overview"},
	{spaceTabAgent, "agent", "Agent"},
	{spaceTabSandbox, "sandbox", "Sandbox"},
	{spaceTabImage, "image", "Image and tools"},
	{spaceTabMCP, "permissions", "Tools and permissions"},
	{spaceTabScripts, "runs-on-mac", "Runs on your Mac"},
	{spaceTabGitHub, "github", "GitHub"},
	{spaceTabReview, "review", "Review"},
	{spaceTabWorktrees, "worktrees", "Worktrees"},
}

func draftNote(t spaceTab, name string) string {
	switch t {
	case spaceTabMCP, spaceTabScripts, spaceTabGitHub, spaceTabReview, spaceTabWorktrees:
		return spaceTabName(t) + " reads " + name + "'s own files: what you change here and Start like's copy are written at Create, and show here once " + name + " exists."
	}
	return "Tags say where " + name + "'s own files set a value: what you change here is written at Create."
}

func spaceTabName(t spaceTab) string {
	for _, p := range spacePageOrder {
		if p.tab == t {
			return p.name
		}
	}
	return ""
}

func spaceTabID(t spaceTab) string {
	for _, p := range spacePageOrder {
		if p.tab == t {
			return p.id
		}
	}
	return ""
}

func tabOfKey(key string) spaceTab {
	switch {
	case key == "mac.script-consent", strings.HasPrefix(key, spacesettings.ScriptKeyPrefix):
		return spaceTabScripts
	case strings.HasPrefix(key, "agent."), key == "run", key == "account", strings.HasPrefix(key, "accounts."), key == "mac.agent-tools",
		strings.HasPrefix(key, "sandbox.env."), key == "sandbox.agent":
		return spaceTabAgent
	case strings.HasPrefix(key, "sandbox.image."), strings.HasPrefix(key, "tools."), key == "packages":
		return spaceTabImage
	case strings.HasPrefix(key, "sandbox."):
		return spaceTabSandbox
	case strings.HasPrefix(key, "mcp."), key == "mac.server-reviews", key == "mac.github-reads":
		return spaceTabMCP
	case strings.HasPrefix(key, "review."):
		return spaceTabReview
	case strings.HasPrefix(key, "worktree."):
		return spaceTabWorktrees
	}
	return spaceTabOverview
}

var settingsChips = [...]struct{ id, name string }{
	{"changed", "Changed"},
	{"team", "Team"},
	{"you", "Only me"},
	{"mac", "This Mac"},
}

var settingsDefaultSize = [2]int{1200, 760}

type settingsGrip struct {
	size     [2]int
	tag      int
	from     image.Point
	at       [2]int
	dragging bool
}

func (g *settingsGrip) windowSize(gtx layout.Context) image.Point {
	if g.size == [2]int{} {
		g.size = settingsDefaultSize
	}
	maxW, maxH := gtx.Constraints.Max.X-gtx.Dp(40), gtx.Constraints.Max.Y-gtx.Dp(40)
	w := min(gtx.Dp(unit.Dp(g.size[0])), maxW)
	h := min(gtx.Dp(unit.Dp(g.size[1])), maxH)
	return image.Pt(max(w, min(gtx.Dp(640), maxW)), max(h, min(gtx.Dp(420), maxH)))
}

func (g *settingsGrip) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &g.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.Round()
		switch e.Kind {
		case pointer.Press:
			g.dragging, g.from, g.at = true, at, g.size
		case pointer.Drag:
			if !g.dragging {
				continue
			}
			d := at.Sub(g.from)
			scale := gtx.Metric.PxPerDp
			if scale <= 0 {
				scale = 1
			}
			g.size = [2]int{max(640, g.at[0]+int(float32(2*d.X)/scale)), max(420, g.at[1]+int(float32(2*d.Y)/scale))}
		default:
			g.dragging = false
		}
	}
}

func (u *UI) settingsGripArea(gtx layout.Context, g *settingsGrip, size image.Point) {
	n := gtx.Dp(14)
	r := image.Rect(size.X-n, size.Y-n, size.X, size.Y)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	pointer.CursorNorthWestResize.Add(gtx.Ops)
	event.Op(gtx.Ops, &g.tag)
	semantic.LabelOp("settings:resize").Add(gtx.Ops)
	for i := 1; i <= 3; i++ {
		o := gtx.Dp(unit.Dp(4 * i))
		fillRectAt(gtx, image.Rect(size.X-o, size.Y-gtx.Dp(3), size.X-o+gtx.Dp(2), size.Y-gtx.Dp(1)), theme.TextFaint)
	}
}

func (u *UI) settingsWindowInput(gtx layout.Context) {
	s := &u.settings
	w := &s.win
	for {
		ev, ok := gtx.Event(key.Filter{Name: "Z", Required: key.ModShortcut}, key.Filter{Focus: &s.find.ed, Name: "Z", Required: key.ModShortcut})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.undoSettings()
		}
	}
	if w.undoBtn.Clicked(gtx) {
		u.undoSettings()
	}
	if w.close.Clicked(gtx) {
		u.closeDialog()
		return
	}
	for i, c := range settingsChips {
		if w.chips[i].Clicked(gtx) {
			if w.chip == c.id {
				w.chip = ""
			} else {
				w.chip = c.id
			}
			s.find.query = "\x00"
		}
	}
	for _, sp := range u.state.Spaces {
		if c := w.spaceBtns[sp.ID]; c != nil && c.Clicked(gtx) {
			if d := u.dialog; d.kind != dialogSpaceSettings || d.target != sp.ID {
				u.showSpacePage(sp, spaceTabOverview)
			}
		}
	}
	if sp, ok := u.state.Space(u.unfoldedSpace()); ok {
		for i, p := range spacePageOrder {
			if w.pageBtns[i].Clicked(gtx) {
				u.showSpacePage(sp, p.tab)
			}
		}
	}
	d := u.dialog
	if d.kind != dialogSpaceSettings {
		return
	}
	for i := range d.saveFor.options {
		if !d.saveFor.options[i].Clicked(gtx) {
			continue
		}
		team := i == 0
		if sp, _ := u.state.Space(d.target); team && sp.NoGit {
			continue
		}
		if team != w.team {
			u.flushSettings()
			w.team = team
			d.saveFor.project = team
			d.followSaveFor()
		}
	}
	if w.commit.Clicked(gtx) {
		if sp, ok := u.state.Space(d.target); ok {
			if wt, ok := spaceMainCheckout(sp); ok {
				u.closeDialog()
				u.openCommitWindow(wt)
				return
			}
		}
	}
}

func (u *UI) unfoldedSpace() core.ID {
	if d := u.dialog; d.kind == dialogSpaceSettings {
		return d.target
	}
	return u.state.ActiveSpaceID
}

func spaceMainCheckout(sp core.Space) (core.Worktree, bool) {
	for _, wt := range sp.Worktrees {
		if wt.Path == sp.Path {
			return wt, true
		}
	}
	if len(sp.Worktrees) > 0 {
		return sp.Worktrees[0], true
	}
	return core.Worktree{}, false
}

func (u *UI) settingsTitle() string {
	d := u.dialog
	if _, ok := u.shownProposal(); ok {
		return "Settings — the Concierge's proposal"
	}
	if d.kind != dialogSpaceSettings {
		return "Settings"
	}
	sp, _ := u.state.Space(d.target)
	if d.isDraft() {
		return "New Space — " + cmpOr(sp.Name, "a new space")
	}
	side := "Only me"
	if d.saveFor.project {
		side = "The team"
	}
	return "Settings — " + sp.Name + " · " + side
}

func (u *UI) settingsTitleBar(gtx layout.Context) layout.Dimensions {
	w := &u.settings.win
	return hbar(gtx, theme.TitleBarHeight, colour{}, func(gtx layout.Context) layout.Dimensions {
		return layout.Stack{}.Layout(gtx,
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Center.Layout(gtx, u.area("settings:title", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, u.settingsTitle()).Layout))
			}),
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				if u.dialog.isDraft() {
					return layout.Dimensions{}
				}
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.quietControl(gtx, &w.close, "btn:settings-close", func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Close").Layout)
						})
					})
				})
			}),
		)
	})
}

func (u *UI) settingsNav(gtx layout.Context) layout.Dimensions {
	if u.dialog.isDraft() {
		return u.draftNav(gtx)
	}
	s := &u.settings
	w := &s.win
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 12, Bottom: 6}.Layout(gtx, u.findField)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				items := make([]layout.FlexChild, 0, 2*len(settingsChips))
				for i, c := range settingsChips {
					if i > 0 {
						items = append(items, hspace(4))
					}
					items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.settingsChip(gtx, &w.chips[i], c.id, c.name, w.chip == c.id)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, items...)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			if s.find.active() || w.chip != "" {
				return u.findHits(gtx)
			}
			gtx.Constraints.Min = gtx.Constraints.Max
			return u.area("settings-nav-list", u.settingsPageList)(gtx)
		}),
	)
}

func (u *UI) settingsChip(gtx layout.Context, c *widget.Clickable, id, name string, on bool) layout.Dimensions {
	return u.filterChip(gtx, c, "settings-chip:"+id, name, on)
}

type navItem struct {
	group      string
	page       int
	space      core.ID
	tab        spaceTab
	sub        bool
	prop, head int
}

func (u *UI) settingsPageList(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	w := &s.win
	if w.spaceBtns == nil {
		w.spaceBtns, w.spaceTips = map[core.ID]*widget.Clickable{}, map[core.ID]*tooltip{}
	}
	items := w.navItems[:0]
	var pages []proposalPage
	if card, ok := u.shownProposal(); ok {
		pages = u.proposalPages(card)
		items = append(items, navItem{group: proposalGroup, page: -1})
		for i, p := range pages {
			if p.under() && (i == 0 || pages[i-1].space != p.space || !pages[i-1].under()) {
				items = append(items, navItem{page: -1, head: i + 1})
			}
			items = append(items, navItem{page: -1, prop: i + 1})
		}
		items = append(items, navItem{group: "Everything else", page: -1})
	}
	items = append(items, navItem{group: "This Mac", page: -1})
	for i := range settingsPages {
		items = append(items, navItem{page: i})
	}
	items = append(items, navItem{group: "Spaces", page: -1})
	open := u.unfoldedSpace()
	for _, sp := range u.state.Spaces {
		if isProposedSpace(sp.ID) {
			continue
		}
		items = append(items, navItem{page: -1, space: sp.ID})
		if sp.ID == open {
			for _, p := range spacePageOrder {
				items = append(items, navItem{page: -1, space: sp.ID, tab: p.tab, sub: true})
			}
		}
	}
	d := u.dialog
	sel := -1
	for i, it := range items {
		switch {
		case it.prop > 0:
			if sel < 0 && pages[it.prop-1].key() == u.shownPageKey() {
				sel = i
			}
		case sel >= 0:
		case it.page >= 0 && d.kind == dialogSettings && settingsPages[it.page].page == s.page,
			it.sub && d.kind == dialogSpaceSettings && d.target == it.space && d.spaceTab == it.tab:
			sel = i
		}
	}
	w.navItems = items
	if sel != w.navSel {
		w.navSel = sel
		if p := &s.list.Position; sel >= 0 && (sel < p.First+1 || p.Count > 0 && sel >= p.First+p.Count-1 || p.Count == 0) {
			first, pad := u.navLanding(gtx, items, max(sel-9, 0))
			*p = layout.Position{First: first}
			w.navPad = pad
		}
	}
	s.list.Axis = layout.Vertical
	return layoutList(gtx, &s.list.List, len(items)+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i == len(items) {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, w.navPad)}
		}
		if it := items[i]; it.prop > 0 {
			return u.proposalNavRow(gtx, pages[it.prop-1], it.prop-1)
		} else if it.head > 0 {
			return u.proposalNavHead(gtx, pages[it.head-1])
		}
		return u.settingsNavRow(gtx, items[i], open)
	})
}

func (u *UI) navLanding(gtx layout.Context, items []navItem, first int) (int, int) {
	row := gtx.Dp(theme.MenuRowHeight)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	group := u.settingsNavRow(g, navItem{group: "Spaces", page: -1}, "").Size.Y
	m.Stop()
	height := func(i int) int {
		if items[i].group != "" {
			return group
		}
		return row
	}
	view, tail := gtx.Constraints.Max.Y, 0
	for i := first; i < len(items); i++ {
		tail += height(i)
	}
	if tail >= view {
		return first, 0
	}
	for first > 0 && tail+height(first-1) <= view {
		first--
		tail += height(first)
	}
	return first, view - tail
}

func (w *settingsWin) navLabel(it navItem, name string) string {
	k := navLabelKey{it, name}
	if l, ok := w.navLabels[k]; ok {
		return l
	}
	var l string
	switch {
	case it.group != "":
		l = "settings-group:" + strings.ToLower(strings.ReplaceAll(it.group, " ", "-"))
	case it.page >= 0:
		l = "settings-page:" + settingsPages[it.page].id
	case it.sub:
		l = "space-tab:" + spaceTabID(it.tab)
	default:
		l = "settings-space:" + name
	}
	if w.navLabels == nil {
		w.navLabels = map[navLabelKey]string{}
	}
	w.navLabels[k] = l
	return l
}

type navLabelKey struct {
	it   navItem
	name string
}

func (u *UI) settingsNavRow(gtx layout.Context, it navItem, open core.ID) layout.Dimensions {
	s := &u.settings
	w := &s.win
	d := u.dialog
	switch {
	case it.group == proposalGroup:
		return layout.Inset{Left: 14, Right: 12, Top: 10, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area(w.navLabel(it, ""), u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextFaint, it.group).Layout)),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.area("proposal-next-chord", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "⌃⌘↓ next").Layout)),
			)
		})
	case it.group != "":
		return layout.Inset{Left: 14, Right: 12, Top: 10, Bottom: 3}.Layout(gtx, u.area(w.navLabel(it, ""), u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextFaint, it.group).Layout))
	case it.page >= 0:
		p := settingsPages[it.page]
		on := d.kind == dialogSettings && s.page == p.page
		return u.clickRow(gtx, &s.pageBtns[it.page], w.navLabel(it, ""), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				name := u.label(theme.FontUI, theme.TextSize, theme.Text, p.name).Layout
				if f, ok := pageFeature(p.page); ok {
					name = u.withBetaMark(f, name)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(name),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.pageMark(gtx, p.page, p.id)
					}),
				)
			})
		})
	case it.sub:
		sp, _ := u.state.Space(it.space)
		idx := 0
		for j, p := range spacePageOrder {
			if p.tab == it.tab {
				idx = j
			}
		}
		on := d.kind == dialogSpaceSettings && d.target == sp.ID && d.spaceTab == it.tab
		return u.clickRow(gtx, &w.pageBtns[idx], w.navLabel(it, ""), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 38, Right: 12}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.Text, spaceTabName(it.tab)).Layout)
		})
	}
	sp, _ := u.state.Space(it.space)
	c := w.spaceBtns[sp.ID]
	if c == nil {
		c = &widget.Clickable{}
		w.spaceBtns[sp.ID] = c
	}
	unfolded := sp.ID == open
	return u.clickRow(gtx, c, w.navLabel(it, sp.Name), false, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			glyph, ink := "▸", theme.TextDim
			if unfolded {
				glyph, ink = "▾", theme.Text
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, glyph).Layout(gtx)
				}),
				hspace(4),
				layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSize, ink, sp.Name).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.onlyYours(gtx, sp) }),
			)
		})
	})
}

func (u *UI) onlyYours(gtx layout.Context, sp core.Space) layout.Dimensions {
	var names []string
	for _, v := range u.spaceSettingsOf(sp).Values {
		if v.Source == spacesettings.You {
			names = append(names, v.Row.Label+" "+v.Text)
		}
	}
	if len(names) == 0 {
		return layout.Dimensions{}
	}
	text := fmt.Sprintf("%d only yours", len(names))
	tip := "Only yours in " + sp.Name + ": " + strings.Join(names, " · ")
	t := u.tip("settings-only-yours:" + sp.Name)
	dims := u.hoverArea(gtx, t, u.area("settings-only-yours:"+sp.Name, u.label(theme.FontUIMedium, theme.TextSizeSmall, sourceInk(spacesettings.You), text).Layout))
	if t.showing(gtx.Now) {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, tip)
		l.MaxLines = 0
		u.tooltipBox(gtx, "tooltip:settings-only-yours:"+sp.Name, dims.Size, tipRight, 320, l.Layout)
	}
	return dims
}

func sourceInk(s spacesettings.Source) colour {
	switch s {
	case spacesettings.Team:
		return theme.Accent
	case spacesettings.You:
		return theme.PRMerged
	case spacesettings.ThisMac:
		return theme.TextDim
	}
	return theme.TextFaint
}

func sourceID(s spacesettings.Source) string {
	switch s {
	case spacesettings.Team:
		return "team"
	case spacesettings.You:
		return "you"
	case spacesettings.ThisMac:
		return "mac"
	}
	return "default"
}

func (u *UI) sourceTag(gtx layout.Context, id string, s spacesettings.Source) layout.Dimensions {
	ink := sourceInk(s)
	return labelledBox(id+":"+sourceID(s), func(gtx layout.Context) layout.Dimensions {
		r := gtx.Dp(9)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				border := ink
				if s == spacesettings.Default || s == spacesettings.ThisMac {
					border = theme.BorderLight
				}
				u.strokeRoundRect(gtx, gtx.Constraints.Min, border, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 7, Right: 7, Top: 1, Bottom: 1}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, s.Tag()).Layout)
			},
		)
	})(gtx)
}

func (u *UI) settingsPageBody(gtx layout.Context) layout.Dimensions {
	if card, ok := u.shownProposal(); ok && u.settings.win.proposal.commit != "" {
		if it, ok := card.Item(u.settings.win.proposal.commit); ok && it.TeamCommit() {
			return u.area("proposal-commit", func(gtx layout.Context) layout.Dimensions {
				return u.proposalCommitPage(gtx, card, it)
			})(gtx)
		}
		u.settings.win.proposal.commit = ""
	}
	if card, ok := u.shownProposal(); ok && u.settings.win.proposal.compare && u.pageInProposal(card) && !isProposedSpace(u.dialog.target) {
		return u.compareView(gtx, card)
	}
	if d := u.dialog; d.kind == dialogSpaceSettings {
		return u.area("dialog:space-settings", func(gtx layout.Context) layout.Dimensions {
			return u.spacePageView(gtx, d)
		})(gtx)
	}
	return layout.UniformInset(20).Layout(gtx, u.appPage)
}

func (u *UI) spacePageView(gtx layout.Context, d *dialogState) layout.Dimensions {
	sp, ok := u.state.Space(d.target)
	if !ok {
		w := &u.settings.win
		if w.closedBack.Clicked(gtx) {
			u.goToAppPage(pageSpaces)
		}
		return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.area("settings:space-closed", u.noteColour("This space was closed: nothing of it is written from here.", theme.TextDim))),
				vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &w.closedBack, "btn:settings-closed-back", "Back", false)
				}),
			)
		})
	}
	children := []layout.FlexChild{}
	if d.spaceTab != spaceTabGitHub && !isProposedSpace(sp.ID) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.changeForRow(gtx, d, sp) }), layout.Rigid(hline(theme.Border)))
	}
	if d.isDraft() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Right: 20, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, draftNote(d.spaceTab, sp.Name))
				l.MaxLines = 0
				return u.area("settings-draft-note", l.Layout)(gtx)
			})
		}))
	}
	if d.isDraft() && d.draft.like != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Right: 20, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.likeNote(gtx, d) })
		}))
	}
	if rebuiltPage(d.spaceTab) {
		u.refreshSpaceForms(gtx, d, sp)
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Right: 10, Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.spacePageHead(gtx, d, sp) })
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.notCommittedLine(gtx, sp) })
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.teamWaitLine(gtx, d, sp) })
					}),
					vspace(6),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						p := u.buildSpacePage(gtx, d, sp)
						if d.spaceTab == spaceTabImage && u.toolsOn() && u.settings.win.sp.tools.panel != nil {
							return layout.Stack{}.Layout(gtx,
								layout.Stacked(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min = gtx.Constraints.Max
									return u.layoutSpacePage(gtx, p)
								}),
								layout.Expanded(func(gtx layout.Context) layout.Dimensions { return u.toolsPanelView(gtx, p) }),
							)
						}
						return u.layoutSpacePage(gtx, p)
					}),
				)
			})
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 24, Right: 20, Top: 14, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.spacePageHead(gtx, d, sp) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.notCommittedLine(gtx, sp) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.teamWaitLine(gtx, d, sp) }),
				vspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.spaceTabBody(gtx, d)
					})
				}),
			)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) changeForRow(gtx layout.Context, d *dialogState, sp core.Space) layout.Dimensions {
	if d.spaceTab == spaceTabMCP && d.mcp.perms.chosen == permChosenGitHub {
		return layout.Inset{Left: 24, Right: 20, Top: 12, Bottom: 12}.Layout(gtx, u.area("space-settings:kept-by-bento", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Kept by bento on this Mac: not in the space's files").Layout))
	}
	return layout.Inset{Left: 24, Right: 20, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "Change for").Layout),
			hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.changeForSide(gtx, &d.saveFor.options[1], "savefor:mine", "Only me", spacefile.LocalName, !d.saveFor.project, spacesettings.You, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.changeForSide(gtx, &d.saveFor.options[0], "savefor:project", "The team", spacefile.SharedName, d.saveFor.project, spacesettings.Team, sp.NoGit)
			}),
			hspace(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if _, ok := u.shownProposal(); ok && !sp.NoGit {
					return u.area("settings-change-for:proposal", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "picked by the proposal").Layout)(gtx)
				}
				if !sp.NoGit {
					return layout.Dimensions{}
				}
				return u.area("settings-change-for:why", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sp.Name+" isn't a git repository: nothing is shared").Layout)(gtx)
			}),
		)
	})
}

func (u *UI) changeForSide(gtx layout.Context, c *widget.Clickable, id, name, file string, on bool, src spacesettings.Source, off bool) layout.Dimensions {
	return c.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(on).Add(gtx.Ops)
		semantic.EnabledOp(!off).Add(gtx.Ops)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(theme.Radius)
				switch held := u.held(c, id); {
				case on:
					fillRoundRect(gtx, gtx.Constraints.Min, sourceInk(src), r)
				case off:
					u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.BorderLight, r)
				default:
					if held || c.Hovered() {
						fillRoundRect(gtx, gtx.Constraints.Min, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, true), r)
					}
					u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.BorderLight, r)
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				ink, fileInk := theme.Text, theme.TextDim
				switch {
				case on:
					ink, fileInk = theme.TextOnAccent, theme.TextOnAccent
				case off:
					ink, fileInk = theme.TextFaint, theme.TextFaint
				}
				return layout.Inset{Left: 14, Right: 14, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, ink, name).Layout),
						layout.Rigid(u.label(theme.FontUI, theme.TextSize, fileInk, " · ").Layout),
						layout.Rigid(u.label(theme.FontMono, theme.TextSizeNote, fileInk, file).Layout),
					)
				})
			},
		)
	}))
}

func (u *UI) spacePageHead(gtx layout.Context, d *dialogState, sp core.Space) layout.Dimensions {
	if isProposedSpace(sp.ID) {
		return u.proposedSpaceHead(gtx, sp)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			title := spaceTabName(d.spaceTab)
			if d.spaceTab == spaceTabOverview {
				title = sp.Name
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area("settings-space-title:"+sp.Name+":"+spaceTabID(d.spaceTab), u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
				hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if d.isDraft() {
						return u.area("settings-space-path:draft", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sp.Name+" › nothing exists until Create").Layout)(gtx)
					}
					return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, sp.Name+" · "+sp.Path).Layout(gtx)
				}),
			)
		}),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.sandbox.ready() {
				return layout.Dimensions{}
			}
			l := u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), "Choose a network to continue: nothing of "+sp.Name+" is saved until "+d.sandbox.sb.Type.Name()+" has one, on the Sandbox page.")
			l.MaxLines = 0
			return layout.Inset{Bottom: 4}.Layout(gtx, u.area("sandbox-needs-network", l.Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !d.unsaved {
				return layout.Dimensions{}
			}
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, "Not saved: "+sp.Name+" has something to finish first, marked below.")
			l.MaxLines = 0
			return layout.Inset{Bottom: 4}.Layout(gtx, u.area("space-settings:unsaved", l.Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case d.spaceTab == spaceTabGitHub:
				return u.noteColour("What bento read from GitHub for this space, read again on Check Again. Nothing here is saved.", theme.TextDim)(gtx)
			case d.spaceTab == spaceTabMCP && d.mcp.perms.chosen == permChosenGitHub:
				return u.noteColour("Not in the space's files: yours on this Mac, whatever the switch says for the other servers.", theme.TextDim)(gtx)
			}
			return u.saveForAbout(gtx, d)
		}),
	)
}

func (u *UI) notCommittedLine(gtx layout.Context, sp core.Space) layout.Dimensions {
	if sp.ID == core.DraftSpaceID || !u.teamUncommitted(sp) {
		return layout.Dimensions{}
	}
	text := spacefile.SharedName + " changed in " + sp.Name + "'s main checkout, not committed: teammates get it once you commit"
	if wt, ok := spaceMainCheckout(sp); ok && wt.Branch != "" && wt.Branch != "main" && wt.Branch != "master" {
		text += " · on " + wt.Branch
	}
	return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.area("settings:not-committed", func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), text)
				l.MaxLines = 0
				return l.Layout(gtx)
			})),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &u.settings.win.commit, "btn:settings-commit", "Commit…")
			}),
		)
	})
}

func (u *UI) teamUncommitted(sp core.Space) bool {
	wrote, ok := u.settings.win.teamWrote[sp.ID]
	wt, has := spaceMainCheckout(sp)
	if u.changes == nil || !has || sp.NoGit {
		return ok
	}
	ch, read := u.changes.Changes(wt.ID)
	if !read {
		return ok
	}
	for _, f := range ch.Files {
		if f.Path == spacefile.Project.Rel() {
			return true
		}
	}
	return ok && u.now.Sub(wrote) < 5*time.Second
}

func (u *UI) spaceTabBody(gtx layout.Context, d *dialogState) layout.Dimensions {
	if sp, ok := u.state.Space(d.target); ok {
		if block := u.proposalPageChanges(d, sp); block != nil {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(block),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.spaceTabTable(gtx, d) }),
			)
		}
	}
	return u.spaceTabTable(gtx, d)
}

func (u *UI) spaceTabTable(gtx layout.Context, d *dialogState) layout.Dimensions {
	switch d.spaceTab {
	case spaceTabReview:
		return u.spaceReviewBody(gtx, d)
	case spaceTabWorktrees:
		return u.spaceWorktreesBody(gtx, d)
	case spaceTabMCP:
		return u.spaceMCPTab(gtx, d)
	case spaceTabGitHub:
		return u.spaceGitHubTab(gtx, d)
	}
	return layout.Dimensions{}
}

func (u *UI) settingsFoot(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	d := u.dialog
	w := &s.win
	if w.held != "" && u.settingsWrong() == "" {
		w.held, w.closeAnyway = "", false
	}
	if d.isDraft() {
		return layout.Inset{Left: 16, Right: 24, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.draftFoot(gtx, d)
		})
	}
	return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(settingsFootRow)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.settingsFootLine),
			layout.Rigid(u.settingsBalloonView),
		)
	})
}

const settingsFootRow = 24

func (u *UI) settingsFootLine(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	d := u.dialog
	w := &s.win
	if w.held != "" {
		return u.area("settings:held", u.label(theme.FontUI, theme.TextSizeNote, theme.Danger, "Not closed: "+w.held+". Fix it, or Close again to leave without it.").Layout)(gtx)
	}
	if d.kind != dialogSpaceSettings && s.page == pageHistory {
		return u.area("settings:foot", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Undo This makes the change back, as a change of its own, listed here").Layout)(gtx)
	}
	if d.kind != dialogSpaceSettings {
		if why := s.problemCount(); why != "" {
			return u.area("settings:foot", u.label(theme.FontUI, theme.TextSizeNote, theme.Danger, why).Layout)(gtx)
		}
		return u.area("settings:foot", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Changes apply at once · ⌘Z undoes them while this window is open").Layout)(gtx)
	}
	text, src, ink := "Changes go to "+spacefile.LocalName+", only you", spacesettings.You, theme.TextDim
	if d.saveFor.project {
		text, src = "Changes go to "+spacefile.SharedName+", for the team", spacesettings.Team
	}
	if d.spaceTab == spaceTabMCP {
		text += " · " + permsFoot
		if u.permsForProject(d) {
			text, ink = text+" "+permsProjectFoot, sbAmber()
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			n := gtx.Dp(9)
			fillEllipse(gtx, image.Rectangle{Max: image.Pt(n, n)}, sourceInk(src))
			return layout.Dimensions{Size: image.Pt(n, n)}
		}),
		hspace(8),
		layout.Flexed(1, u.area("settings:foot", u.label(theme.FontUI, theme.TextSizeNote, ink, text).Layout)),
	)
}

func (u *UI) settingsBalloonView(gtx layout.Context) layout.Dimensions {
	w := &u.settings.win
	if w.balloon.text == "" || !u.now.Before(w.balloon.until) {
		return layout.Dimensions{}
	}
	u.wakeAt(w.balloon.until)
	gtx.Constraints.Min.X = 0
	gtx.Constraints.Max.X = gtx.Constraints.Max.X * 3 / 5
	return u.surface(gtx, 6, u.area("settings:balloon", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 10, Right: 3, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-gtx.Dp(72))
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, w.balloon.text)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(w.steps) == 0 {
						return layout.Dimensions{}
					}
					return u.smallButton(gtx, &w.undoBtn, "btn:settings-undo", "Undo", false)
				}),
			)
		})
	}))
}
