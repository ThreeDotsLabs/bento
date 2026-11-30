package settingsview

import (
	"fmt"
	"image"
	"slices"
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
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func draftNote(t uiview.SpaceTab, name string) string {
	switch t {
	case uiview.SpaceTabMCP, uiview.SpaceTabScripts, uiview.SpaceTabGitHub, uiview.SpaceTabReview, uiview.SpaceTabWorktrees:
		return uiview.SpaceTabName(t) + " reads " + name + "'s own files: what you change here and Start like's copy are written at Create, and show here once " + name + " exists."
	}
	return "Tags say where " + name + "'s own files set a value: what you change here is written at Create."
}

var settingsChips = [...]struct{ id, name, menu, where string }{
	{"changed", "Changed", "Changed from the default", ""},
	{"team", "Set by the team", "Set by the team", "space.yml"},
	{"you", "Local", "Local, only yours", "space.local.yml or bento"},
	{"mac", "Kept by bento", "Kept by bento", "in no file"},
}

var settingsDefaultSize = [2]int{1200, 760}

type settingsGrip struct {
	size           [2]int
	tag            int
	from           image.Point
	at             [2]int
	dragging       bool
	drawn, drawnAt image.Point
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
		scale := gtx.Metric.PxPerDp
		if scale <= 0 {
			scale = 1
		}
		switch e.Kind {
		case pointer.Press:
			g.dragging, g.from, g.drawnAt = true, at, g.drawn
			g.at = [2]int{int(float32(g.drawn.X) / scale), int(float32(g.drawn.Y) / scale)}
		case pointer.Drag:
			if !g.dragging {
				continue
			}
			d := at.Sub(g.from).Sub(g.drawn.Sub(g.drawnAt).Div(2))
			g.size = [2]int{max(640, g.at[0]+int(float32(2*d.X)/scale)), max(420, g.at[1]+int(float32(2*d.Y)/scale))}
		default:
			g.dragging = false
		}
	}
}

func (u *SettingsView) settingsGripArea(gtx layout.Context, g *settingsGrip, size image.Point) {
	n := gtx.Dp(14)
	r := image.Rect(size.X-n, size.Y-n, size.X, size.Y)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	pointer.CursorNorthWestResize.Add(gtx.Ops)
	event.Op(gtx.Ops, &g.tag)
	semantic.LabelOp("settings:resize").Add(gtx.Ops)
	dot, step, in := gtx.Dp(2), gtx.Dp(4), gtx.Dp(4)
	for i := range 3 {
		for j := range 3 - i {
			x, y := size.X-in-i*step, size.Y-in-j*step
			kit.FillRectAt(gtx, image.Rect(x-dot, y-dot, x, y), theme.TextFaint)
		}
	}
}

func (u *SettingsView) settingsWindowInput(gtx layout.Context) {
	s := &u.Settings
	w := &s.Win
	for {
		ev, ok := gtx.Event(key.Filter{Name: "Z", Required: keymap.Shortcut()}, key.Filter{Focus: &s.Find.Ed, Name: "Z", Required: keymap.Shortcut()})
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
	if w.Close.Clicked(gtx) {
		u.CloseDialog()
		return
	}

	for _, sp := range u.State().Spaces {
		if c := w.spaceBtns[sp.ID]; c != nil && c.Clicked(gtx) {
			if d := u.ShownDialog(); d.Kind() != uiview.DialogSpaceSettings || d.Target() != sp.ID {
				u.ShowSpacePage(sp, uiview.SpaceTabOverview)
			}
		}
	}
	if sp, ok := u.State().Space(u.unfoldedSpace()); ok {
		for i, p := range uiview.SpacePageOrder {
			if w.pageBtns[i].Clicked(gtx) {
				u.ShowSpacePage(sp, p.Tab)
			}
		}
	}
	d := u.ShownDialog()
	if d.Kind() != uiview.DialogSpaceSettings {
		return
	}
	for i := range d.SaveFor().Options {
		if !d.SaveFor().Options[i].Clicked(gtx) {
			continue
		}
		team := i == 0
		if sp, _ := u.State().Space(d.Target()); team && sp.NoGit {
			continue
		}
		if team != w.Team {
			u.FlushSettings()
			w.Team = team
			d.SaveFor().Project = team
			FollowSaveForOf(d)
		}
	}
	if w.commit.Clicked(gtx) {
		if sp, ok := u.State().Space(u.footSpace()); ok {
			if wt, ok := spaceMainCheckout(sp); ok {
				u.CloseDialog()
				u.OpenCommitWindow(wt)
				return
			}
		}
	}
}

func (u *SettingsView) unfoldedSpace() core.ID {
	if d := u.ShownDialog(); d.Kind() == uiview.DialogSpaceSettings {
		return d.Target()
	}
	return u.State().ActiveSpaceID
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

func (u *SettingsView) settingsTitle() string {
	d := u.ShownDialog()
	if _, ok := u.ShownProposal(); ok {
		return "Settings — the Concierge's proposal"
	}
	if d.Kind() != uiview.DialogSpaceSettings {
		return "Settings"
	}
	sp, _ := u.State().Space(d.Target())
	if d.IsDraft() {
		return "New Space — " + kit.CmpOr(sp.Name, "a new space")
	}
	return sp.Name
}

func (u *SettingsView) settingsTitleBar(gtx layout.Context) layout.Dimensions {
	return kit.Hbar(gtx, theme.TitleBarHeight, kit.Colour{}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Center.Layout(gtx, u.Area("settings:title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, u.settingsTitle()).Layout))
	})
}

func (u *SettingsView) settingsNav(gtx layout.Context) layout.Dimensions {
	if u.ShownDialog().IsDraft() {
		return u.draftNav(gtx)
	}
	s := &u.Settings
	w := &s.Win
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.findTop),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			if s.Find.active() || w.chip != "" {
				return u.findHits(gtx)
			}
			gtx.Constraints.Min = gtx.Constraints.Max
			return u.Area("settings-nav-list", u.settingsPageList)(gtx)
		}),
	)
}

func (u *SettingsView) SettingsChip(gtx layout.Context, c *widget.Clickable, id, name string, on bool) layout.Dimensions {
	return u.filterChip(gtx, c, "settings-chip:"+id, name, on)
}

type navItem struct {
	group      string
	page       int
	space      core.ID
	tab        uiview.SpaceTab
	sub        bool
	heading    bool
	none       bool
	prop, head int
}

func (u *SettingsView) settingsPageList(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	w := &s.Win
	if w.spaceBtns == nil {
		w.spaceBtns, w.spaceTips = map[core.ID]*widget.Clickable{}, map[core.ID]*kit.Tooltip{}
	}
	items := w.navItems[:0]
	var pages []uiview.ProposalPage
	if card, ok := u.ShownProposal(); ok {
		pages = u.ProposalPages(card)
		items = append(items, navItem{group: uiview.ProposalGroup, page: -1})
		for i, p := range pages {
			if p.Under() && (i == 0 || pages[i-1].Space != p.Space || !pages[i-1].Under()) {
				items = append(items, navItem{page: -1, head: i + 1})
			}
			items = append(items, navItem{page: -1, prop: i + 1})
		}
		items = append(items, navItem{group: "Everything else", page: -1})
	}
	group := ""
	for i, p := range uiview.SettingsPages {
		if p.Group == uiview.GroupSpaces {
			items = append(items, navItem{page: i, heading: true})
			continue
		}
		if p.Group != group {
			group = p.Group
			items = append(items, navItem{group: group, page: -1})
		}
		items = append(items, navItem{page: i})
	}
	open := u.unfoldedSpace()
	spaces := 0
	for _, sp := range u.State().Spaces {
		if uiview.IsProposedSpace(sp.ID) {
			continue
		}
		spaces++
		items = append(items, navItem{page: -1, space: sp.ID})
		if sp.ID == open {
			for _, p := range uiview.SpacePageOrder {
				items = append(items, navItem{page: -1, space: sp.ID, tab: p.Tab, sub: true})
			}
		}
	}
	if spaces == 0 {
		items = append(items, navItem{page: -1, none: true})
	}
	d := u.ShownDialog()
	sel := -1
	for i, it := range items {
		switch {
		case it.prop > 0:
			if sel < 0 && pages[it.prop-1].Key() == u.ShownPageKey() {
				sel = i
			}
		case sel >= 0:
		case it.page >= 0 && d.Kind() == uiview.DialogSettings && uiview.SettingsPages[it.page].Page == s.Page,
			it.sub && d.Kind() == uiview.DialogSpaceSettings && d.Target() == it.space && d.SpaceTab() == it.tab:
			sel = i
		}
	}
	w.navItems = items
	if sel != w.navSel {
		w.navSel = sel
		if p := &s.list.Position; sel >= 0 && (sel < p.First+1 || p.Count > 0 && sel >= p.First+p.Count-1 || p.Count == 0) {
			first, pad := u.navLanding(gtx, items, sel)
			*p = layout.Position{First: first}
			w.navPad = pad
		}
	}
	s.list.Axis = layout.Vertical
	return kit.LayoutList(gtx, &s.list.List, len(items)+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i == len(items) {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, w.navPad)}
		}
		if it := items[i]; it.prop > 0 {
			return u.ProposalNavRow(gtx, pages[it.prop-1], it.prop-1)
		} else if it.head > 0 {
			return u.ProposalNavHead(gtx, pages[it.head-1])
		}
		return u.settingsNavRow(gtx, items[i], open)
	})
}

func (u *SettingsView) navLanding(gtx layout.Context, items []navItem, sel int) (int, int) {
	row := gtx.Dp(theme.MenuRowHeight)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	group := u.settingsNavRow(g, navItem{group: uiview.GroupAgents, page: -1}, "").Size.Y
	none := row
	if slices.ContainsFunc(items, func(it navItem) bool { return it.none }) {
		none = u.noSpacesRow(g, new(widget.Clickable)).Size.Y
	}
	m.Stop()
	height := func(i int) int {
		switch {
		case items[i].none:
			return none
		case items[i].group != "" || items[i].heading:
			return group
		}
		return row
	}
	view, tail := gtx.Constraints.Max.Y, 0
	first, top := max(sel-9, 0), 0
	for i := 0; i <= min(sel+1, len(items)-1); i++ {
		top += height(i)
	}
	if top <= view {
		first = 0
	}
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

func (u *SettingsView) noSpacesRow(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	return layout.Inset{Left: 16, Right: 12, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Area(u.Settings.Win.navLabel(navItem{page: -1, none: true}, ""), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No spaces yet").Layout),
				kit.Vspace(6),
				layout.Rigid(u.smallButton(c, "btn:settings-new-space", "New Space…")),
			)
		})(gtx)
	})
}

func (w *settingsWin) navLabel(it navItem, name string) string {
	k := navLabelKey{it, name}
	if l, ok := w.navLabels[k]; ok {
		return l
	}
	var l string
	switch {
	case it.none:
		l = "settings-spaces:none"
	case it.group != "":
		l = "settings-group:" + strings.ToLower(strings.ReplaceAll(it.group, " ", "-"))
	case it.page >= 0:
		l = "settings-page:" + uiview.SettingsPages[it.page].ID
	case it.sub:
		l = "space-tab:" + uiview.SpaceTabID(it.tab)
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

func (u *SettingsView) settingsNavRow(gtx layout.Context, it navItem, open core.ID) layout.Dimensions {
	s := &u.Settings
	w := &s.Win
	d := u.ShownDialog()
	switch {
	case it.none:
		if w.newSpace.Clicked(gtx) {
			defer u.OpenNewSpace()
		}
		return u.noSpacesRow(gtx, &w.newSpace)
	case it.group == uiview.ProposalGroup:
		return layout.Inset{Left: 14, Right: 12, Top: 10, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area(w.navLabel(it, ""), u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextFaint, it.group).Layout)),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.Area("proposal-next-chord", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "⌃⌘↓ next").Layout)),
			)
		})
	case it.group != "":
		return layout.Inset{Left: 14, Right: 12, Top: 10, Bottom: 3}.Layout(gtx, u.Area(w.navLabel(it, ""), u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextFaint, it.group).Layout))
	case it.heading:
		return u.navHeadingRow(gtx, it)
	case it.page >= 0:
		p := uiview.SettingsPages[it.page]
		on := d.Kind() == uiview.DialogSettings && s.Page == p.Page
		return u.ClickRow(gtx, &s.pageBtns[it.page], w.navLabel(it, ""), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				name := u.Label(theme.FontUI, theme.TextSize, theme.Text, p.Name).Layout
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(name),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.pageMark(gtx, p.Page, p.ID)
					}),
				)
			})
		})
	case it.sub:
		sp, _ := u.State().Space(it.space)
		idx := 0
		for j, p := range uiview.SpacePageOrder {
			if p.Tab == it.tab {
				idx = j
			}
		}
		on := d.Kind() == uiview.DialogSpaceSettings && d.Target() == sp.ID && d.SpaceTab() == it.tab
		return u.ClickRow(gtx, &w.pageBtns[idx], w.navLabel(it, ""), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			name := u.Label(theme.FontUI, theme.TextSize, theme.Text, uiview.SpaceTabName(it.tab)).Layout
			if it.tab != uiview.SpaceTabImage {
				return layout.Inset{Left: 38, Right: 12}.Layout(gtx, name)
			}
			return layout.Inset{Left: 38, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(name),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.toolsWaiting(gtx, sp) }),
				)
			})
		})
	}
	sp, _ := u.State().Space(it.space)
	c := w.spaceBtns[sp.ID]
	if c == nil {
		c = &widget.Clickable{}
		w.spaceBtns[sp.ID] = c
	}
	unfolded := sp.ID == open
	return u.ClickRow(gtx, c, w.navLabel(it, sp.Name), false, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			glyph, ink := "▸", theme.TextDim
			if unfolded {
				glyph, ink = "▾", theme.Text
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, glyph).Layout(gtx)
				}),
				kit.Hspace(4),
				layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, ink, sp.Name).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.onlyYours(gtx, sp) }),
			)
		})
	})
}

func (u *SettingsView) navHeadingRow(gtx layout.Context, it navItem) layout.Dimensions {
	s := &u.Settings
	p := uiview.SettingsPages[it.page]
	on := u.ShownDialog().Kind() == uiview.DialogSettings && s.Page == p.Page
	c := &s.pageBtns[it.page]
	id := s.Win.navLabel(it, "")
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(on).Add(gtx.Ops)
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 14, Right: 12, Top: 10, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			ink := theme.TextFaint
			if on {
				ink = theme.Text
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, ink, p.Group).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pageMark(gtx, p.Page, p.ID) }),
			)
		})
		call := m.Stop()
		fill := image.Rect(0, gtx.Dp(7), gtx.Constraints.Max.X, dims.Size.Y)
		switch {
		case on:
			kit.FillRectAt(gtx, fill, theme.Selected)
		case u.Held(c, id):
			kit.FillRectAt(gtx, fill, theme.Pressed)
		case c.Hovered():
			kit.FillRectAt(gtx, fill, theme.Hover)
		}
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y)}
	}))
}

func (u *SettingsView) toolsWaiting(gtx layout.Context, sp core.Space) layout.Dimensions {
	if u.Sandbox() == nil {
		return layout.Dimensions{}
	}
	lock := u.Sandbox().SpaceTools(sp.ID).Lock
	var names []string
	for _, name := range toolchainNames(sp.Sandbox.Toolchains) {
		if e, ok := lock[name]; ok && e.Newer != "" && e.Spec == sp.Sandbox.Toolchains[name] {
			names = append(names, toolTitle(name))
		}
	}
	if len(names) == 0 {
		return layout.Dimensions{}
	}
	what := "newer versions waiting"
	if len(names) == 1 {
		what = "newer version waiting"
	}
	id := "settings-tools-waiting:" + sp.Name
	tip := fmt.Sprintf("%d %s: %s", len(names), what, strings.Join(names, ", "))
	return u.winTip(gtx, id, tip, u.Area(id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprint(len(names))).Layout))
}

func (u *SettingsView) onlyYours(gtx layout.Context, sp core.Space) layout.Dimensions {
	n := 0
	for _, v := range u.SpaceSettingsOf(sp).Values {
		if v.Source == spacesettings.You {
			n++
		}
	}
	if n == 0 {
		return layout.Dimensions{}
	}
	return u.Area("settings-only-yours:"+sp.Name, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d yours", n)).Layout)(gtx)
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

func (u *SettingsView) SourceTag(gtx layout.Context, id string, s spacesettings.Source) layout.Dimensions {
	ink := uiview.SourceInk(s)
	pill := kit.LabelledBox(id+":"+sourceID(s), func(gtx layout.Context) layout.Dimensions {
		r := gtx.Dp(9)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				border := ink
				if s == spacesettings.Default || s == spacesettings.ThisMac {
					border = theme.BorderLight
				}
				u.StrokeRoundRect(gtx, gtx.Constraints.Min, border, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 7, Right: 7, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, s.Pill()).Layout)
			},
		)
	})
	if s != spacesettings.ThisMac {
		return pill(gtx)
	}
	return u.winTip(gtx, id+":tip", spacesettings.BentoPillTip, pill)
}

func (u *SettingsView) settingsPageBody(gtx layout.Context) layout.Dimensions {
	if card, ok := u.ShownProposal(); ok && u.Settings.Win.Proposal.Commit != "" {
		if it, ok := card.Item(u.Settings.Win.Proposal.Commit); ok && it.TeamCommit() {
			return u.Area("proposal-commit", func(gtx layout.Context) layout.Dimensions {
				return u.ProposalCommitPage(gtx, card, it)
			})(gtx)
		}
		u.Settings.Win.Proposal.Commit = ""
	}
	if card, ok := u.ShownProposal(); ok && u.Settings.Win.Proposal.Compare && u.PageInProposal(card) && !uiview.IsProposedSpace(u.ShownDialog().Target()) {
		return u.CompareView(gtx, card)
	}
	if d := u.ShownDialog(); d.Kind() == uiview.DialogSpaceSettings {
		return u.Area("dialog:space-settings", func(gtx layout.Context) layout.Dimensions {
			return u.spacePageView(gtx, d)
		})(gtx)
	}
	return layout.Inset{Left: 26, Right: 14, Top: 18, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.pageHeadLine(gtx, "settings-page-title:"+settingsPageID(u.Settings.Page), "", uiview.PageName(u.Settings.Page), "", false, appPageHelp(u.Settings.Page))
				})
			}),
			layout.Flexed(1, u.appPage),
		)
	})
}

func (u *SettingsView) spacePageView(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	return u.spacePageBody(gtx, d)
}

func (u *SettingsView) spacePageBody(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	sp, ok := u.State().Space(d.Target())
	if !ok {
		w := &u.Settings.Win
		if w.closedBack.Clicked(gtx) {
			u.GoToAppPage(uiview.PageSpaces)
		}
		return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("settings:space-closed", u.NoteColour("This space was closed: nothing of it is written from here.", theme.TextDim))),
				kit.Vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &w.closedBack, "btn:settings-closed-back", "Back", false)
				}),
			)
		})
	}
	children := []layout.FlexChild{}
	if d.IsDraft() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Right: 20, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, draftNote(d.SpaceTab(), sp.Name))
				l.MaxLines = 0
				return u.Area("settings-draft-note", l.Layout)(gtx)
			})
		}))
	}
	if d.IsDraft() && d.Draft().like != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Right: 20, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.likeNote(gtx, d) })
		}))
	}
	if rebuiltPage(d.SpaceTab()) {
		u.refreshSpaceForms(gtx, d, sp)
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Right: 10, Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.spacePageHead(gtx, d, sp) })
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.SpaceTeamWaitLine(gtx, d, sp) })
					}),
					kit.Vspace(6),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						p := u.BuildSpacePage(gtx, d, sp)
						if d.SpaceTab() == uiview.SpaceTabImage && u.toolsOn() && u.Settings.Win.Sp.tools.panel != nil {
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
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SpaceTeamWaitLine(gtx, d, sp) }),
				kit.Vspace(8),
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

func (u *SettingsView) changeForRow(gtx layout.Context, d SettingsDialog, sp core.Space) layout.Dimensions {
	if d.SpaceTab() == uiview.SpaceTabMCP && d.MCP().Perms.Chosen == PermChosenGitHub {
		return u.Area("space-settings:kept-by-bento", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Kept by bento on this Mac: not in the space's files").Layout)(gtx)
	}
	path, _ := saveForFileOf(d)
	if d.SaveFor().Open.Clicked(gtx) && path != "" {
		u.OpenInBento(path, 0)
	}
	file := spacefile.Mine.Rel()
	if d.SaveFor().Project {
		file = spacefile.Project.Rel()
	}
	return flowMiddle(gtx, 10, 4,
		u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Change for").Layout,
		func(gtx layout.Context) layout.Dimensions { return u.changeForTrack(gtx, d, sp) },
		func(gtx layout.Context) layout.Dimensions {
			if _, ok := u.ShownProposal(); ok && !sp.NoGit {
				return u.Area("settings-change-for:proposal", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "picked by the proposal").Layout)(gtx)
			}
			if sp.NoGit {
				return u.Area("settings-change-for:why", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sp.Name+" isn't a git repository: nothing is shared").Layout)(gtx)
			}
			if path == "" {
				return u.Area("settings-change-for:file", u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, file).Layout)(gtx)
			}
			return u.LinkWith(gtx, &d.SaveFor().Open, "btn:space-file-open", file, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
		},
	)
}

func (u *SettingsView) changeForTrack(gtx layout.Context, d SettingsDialog, sp core.Space) layout.Dimensions {
	look := uiview.SegLookOf(kit.ButtonSmall)
	segH := u.SegHeight(gtx, look)
	gtx.Constraints.Min = image.Point{}
	opts := &d.SaveFor().Options
	team := d.SaveFor().Project
	return u.SegTrackOf(gtx, look, "savefor", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.levelSegment(gtx, look, segH, &opts[1], "savefor:mine", "Only me", !team)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sp.NoGit {
					gtx = gtx.Disabled()
				}
				return u.levelSegment(gtx, look, segH, &opts[0], "savefor:project", "The team", team)
			}),
		)
	})
}

func (u *SettingsView) spacePageHead(gtx layout.Context, d SettingsDialog, sp core.Space) layout.Dimensions {
	if uiview.IsProposedSpace(sp.ID) {
		return u.ProposedSpaceHead(gtx, sp)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			crumb, title, sub, mono := sp.Name, uiview.SpaceTabName(d.SpaceTab()), "", false
			if d.SpaceTab() == uiview.SpaceTabOverview {
				crumb, title, sub, mono = "", sp.Name, sp.Path, true
			}
			if d.IsDraft() {
				sub, mono = "nothing exists until Create", false
				if d.SpaceTab() == uiview.SpaceTabOverview {
					sub = kit.CmpOr(sp.Name, "a new space") + " › " + sub
				} else {
					crumb = kit.CmpOr(sp.Name, "a new space")
				}
			}
			return u.pageHeadLine(gtx, "settings-space-title:"+sp.Name+":"+uiview.SpaceTabID(d.SpaceTab()), crumb, title, sub, mono, spacePageHelp(d.SpaceTab()))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.SpaceTab() == uiview.SpaceTabGitHub {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.changeForRow(gtx, d, sp) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.Sandbox().Ready() {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, "Choose a network to continue: nothing of "+sp.Name+" is saved until "+d.Sandbox().Sb.Type.Name()+" has one, on the Sandbox page.")
			l.MaxLines = 0
			return layout.Inset{Top: 8}.Layout(gtx, u.Area("sandbox-needs-network", l.Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !d.Unsaved() {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, "Not saved: "+sp.Name+" has something to finish first, marked below.")
			l.MaxLines = 0
			return layout.Inset{Top: 8}.Layout(gtx, u.Area("space-settings:unsaved", l.Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if err := unreadOf(d); err != nil {
				return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.spaceFileError(gtx, spacefile.ProblemOf(err), d.Agent().root, &d.Agent().openErr)
				})
			}
			switch {
			case d.SpaceTab() == uiview.SpaceTabGitHub:
				return layout.Inset{Top: 4}.Layout(gtx, u.NoteColour("What bento read from GitHub for this space. Nothing here is saved.", theme.TextDim))
			case d.SpaceTab() == uiview.SpaceTabMCP && d.MCP().Perms.Chosen == PermChosenGitHub:
				return layout.Inset{Top: 4}.Layout(gtx, u.NoteColour("Not in the space's files: yours on this Mac, whatever Change for says for the other servers.", theme.TextDim))
			}
			return layout.Dimensions{}
		}),
	)
}

func (u *SettingsView) pageHeadLine(gtx layout.Context, id, crumb, title, sub string, mono bool, help []string) layout.Dimensions {
	w := &u.Settings.Win
	key := id
	c := w.Sp.Click("settings-help:" + key)
	if c.Clicked(gtx) {
		if w.helpOpen == nil {
			w.helpOpen = map[string]bool{}
		}
		w.helpOpen[key] = !w.helpOpen[key]
	}
	open := len(help) > 0 && w.helpOpen[key]
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if crumb == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 6}.Layout(gtx, u.Area("settings-crumb:"+strings.TrimPrefix(id, "settings-space-title:"), u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.TextDim, crumb+" ›").Layout))
						}),
						layout.Rigid(u.Area(id, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
						kit.Hspace(10),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							f := theme.FontUI
							if mono {
								f = theme.FontMono
							}
							l := u.Label(f, theme.TextSizeNote, theme.TextDim, sub)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(help) == 0 {
						return layout.Dimensions{}
					}
					return u.helpButton(gtx, c, "btn:settings-help", open)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !open {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.helpPanel(gtx, help)
			})
		}),
	)
}

func (u *SettingsView) helpButton(gtx layout.Context, c *widget.Clickable, id string, open bool) layout.Dimensions {
	return c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(open).Add(gtx.Ops)
		n := gtx.Dp(22)
		fill := theme.Bg
		if open || c.Hovered() || u.Held(c, id) {
			fill = theme.Hover
		}
		kit.FillEllipse(gtx, image.Rect(0, 0, n, n), theme.BorderLight)
		kit.FillEllipse(gtx, image.Rect(1, 1, n-1, n-1), fill)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(n, n))
		layout.Center.Layout(g, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, "?").Layout)
		return layout.Dimensions{Size: image.Pt(n, n)}
	}))
}

func (u *SettingsView) helpPanel(gtx layout.Context, help []string) layout.Dimensions {
	return u.Area("settings-help-panel", func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.Border, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 2*len(help))
			for i, p := range help {
				if i > 0 {
					children = append(children, kit.Vspace(6))
				}
				children = append(children, layout.Rigid(u.NoteColour(p, theme.TextDim)))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})(gtx)
}

func (u *SettingsView) notCommittedLine(gtx layout.Context, sp core.Space) layout.Dimensions {
	if sp.ID == core.DraftSpaceID || !u.teamUncommitted(sp) {
		return layout.Dimensions{}
	}
	line := "Teammates get it when you commit and push"
	head := spacefile.SharedName + " changed, not committed"
	if d := u.ShownDialog(); d.Kind() != uiview.DialogSpaceSettings {
		head = sp.Name + "'s " + head
	}
	if wt, ok := spaceMainCheckout(sp); ok && wt.Branch != "" && wt.Branch != "main" && wt.Branch != "master" {
		line += " · on " + wt.Branch
	}
	return kit.WordsThen(gtx, 10, u.Area("settings:not-committed", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, head).Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, line+".").Layout),
		)
	}), func(gtx layout.Context) layout.Dimensions {
		return u.SmallButton(gtx, &u.Settings.Win.commit, "btn:settings-commit", "Commit…", false)
	})
}

func (u *SettingsView) teamUncommitted(sp core.Space) bool {
	wrote, ok := u.Settings.Win.teamWrote[sp.ID]
	wt, has := spaceMainCheckout(sp)
	if u.Changes() == nil || !has || sp.NoGit {
		return ok
	}
	ch, read := u.Changes().Changes(wt.ID)
	if !read {
		return ok
	}
	for _, f := range ch.Files {
		if f.Path == spacefile.Project.Rel() {
			return true
		}
	}
	return ok && u.Now().Sub(wrote) < 5*time.Second
}

func (u *SettingsView) spaceTabBody(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	if sp, ok := u.State().Space(d.Target()); ok {
		if block := u.SpaceProposalChanges(d, sp); block != nil {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(block),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.spaceTabTable(gtx, d) }),
			)
		}
	}
	return u.spaceTabTable(gtx, d)
}

func (u *SettingsView) spaceTabTable(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	switch d.SpaceTab() {
	case uiview.SpaceTabReview:
		return u.spaceReviewBody(gtx, d)
	case uiview.SpaceTabWorktrees:
		return u.spaceWorktreesBody(gtx, d)
	case uiview.SpaceTabMCP:
		return u.spaceMCPTab(gtx, d)
	case uiview.SpaceTabGitHub:
		return u.spaceGitHubTab(gtx, d)
	}
	return layout.Dimensions{}
}

func (u *SettingsView) settingsFoot(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	d := u.ShownDialog()
	w := &s.Win
	if w.Held != "" && u.SettingsWrong() == "" {
		w.Held, w.CloseAnyway = "", false
	}
	if d.IsDraft() {
		return layout.Inset{Left: 16, Right: 24, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.draftFoot(gtx, d)
		})
	}
	return layout.Inset{Left: 16, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(settingsFootRow)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.Area("settings:foot", func(gtx layout.Context) layout.Dimensions {
				d := u.settingsFootLine(gtx)
				d.Size.X = gtx.Constraints.Max.X
				d.Size.Y = max(d.Size.Y, gtx.Constraints.Min.Y)
				return d
			})),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return u.SmallButton(gtx, &w.Close, "btn:settings-close", "Close", false)
			}),
		)
	})
}

const settingsFootRow = 24

func (u *SettingsView) settingsFootLine(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	d := u.ShownDialog()
	w := &s.Win
	if w.Held != "" {
		return u.Area("settings:held", u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, "Not closed: "+w.Held+". Fix it, or Close again to leave without it.").Layout)(gtx)
	}
	if d.Kind() != uiview.DialogSpaceSettings {
		if why := s.problemCount(); why != "" {
			return u.Area("settings:problems", u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, why).Layout)(gtx)
		}
	}
	if _, ok := u.footResult(); ok {
		return u.settingsFootLineView(gtx)
	}
	if sp, ok := u.State().Space(u.footSpace()); ok {
		return u.notCommittedLine(gtx, sp)
	}
	return layout.Dimensions{}
}

func (u *SettingsView) footSpace() core.ID {
	d := u.ShownDialog()
	if d.Kind() == uiview.DialogSpaceSettings {
		return d.Target()
	}
	if d.Kind() == uiview.DialogSettings && u.Settings.Page == uiview.PageAccounts {
		return u.Settings.Win.accountsTeam
	}
	return ""
}
