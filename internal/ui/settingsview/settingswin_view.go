package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/unit"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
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
		return uiview.SpaceTabName(t) + " shows " + name + "'s own files. What you change here and Start like's copy are written at Create, and show here once " + name + " exists."
	}
	return "What you change here is written at Create. A word after a value says who set it in " + name + "'s own files."
}

var settingsChips = [...]struct{ id, name, menu, where string }{
	{"changed", "Changed", "Changed from the default", ""},
	{"team", "Set by the team", "Set by the team", "space.yml"},
	{"you", "Local", "Local, only yours", "space.local.yml or bento"},
	{"mac", "Kept by bento", "Kept by bento", "in no file"},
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
		u.setChangeFor(d, team)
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

func (u *SettingsView) chosenInProposal() bool {
	card, ok := u.ShownProposal()
	return ok && u.PageInProposal(card)
}

func (u *SettingsView) setChangeFor(d SettingsDialog, team bool) {
	w := &u.Settings.Win
	if team == w.Team {
		return
	}
	u.FlushSettings()
	w.Team = team
	d.SaveFor().Project = team
	FollowSaveForOf(d)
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
		return "The Concierge's proposal"
	}
	if d.Kind() != uiview.DialogSpaceSettings {
		return "Settings"
	}
	sp, _ := u.State().Space(d.Target())
	if d.IsDraft() {
		return "New Space: " + kit.CmpOr(sp.Name, "a new space")
	}
	return sp.Name
}

func (u *SettingsView) settingsTitleBar(gtx layout.Context) layout.Dimensions {
	return kit.Hbar(gtx, theme.TitleBarHeight, kit.Colour{}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Center.Layout(gtx, u.Area("settings:title", u.Label(theme.FontUIBold, theme.TextSize, theme.TextDim, u.settingsTitle()).Layout))
	})
}

func (u *SettingsView) settingsNav(gtx layout.Context) layout.Dimensions {
	if u.ShownDialog().IsDraft() {
		return u.draftNav(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.findTop),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			return u.TabListLast(gtx, sidebarList, u.settingsNavList)
		}),
	)
}

const sidebarList = "settings-sidebar"

func (u *SettingsView) settingsNavList(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	if s.Find.active() || s.Win.chip != "" {
		return u.findHits(gtx)
	}
	gtx.Constraints.Min = gtx.Constraints.Max
	return u.Area("settings-nav-list", u.settingsPageList)(gtx)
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
		if !u.PageOffered(p.Page) {
			continue
		}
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
		if p := &w.navList.Position; sel >= 0 && (sel < p.First+1 || p.Count > 0 && sel >= p.First+p.Count-1 || p.Count == 0) {
			first, pad := u.navLanding(gtx, items, sel)
			*p = layout.Position{First: first}
			w.navPad = pad
		}
	}
	w.navList.Axis = layout.Vertical
	defer func() {
		if p := w.navList.Position; p.First+p.Count >= len(items) && p.OffsetLast >= 0 {
			return
		}
		u.goesOn(gtx, "settings-nav:goes-on", &w.navList.List, gtx.Constraints.Max, theme.Surface)
	}()
	return kit.LayoutList(gtx, &w.navList.List, len(items)+1, func(gtx layout.Context, i int) layout.Dimensions {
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
	row := gtx.Dp(navRowH)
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
	for upTo := func() (h int) {
		for i := first; i <= min(sel+1, len(items)-1); i++ {
			h += height(i)
		}
		return h
	}; first < sel && upTo() > view; {
		first++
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
	return layout.Inset{Left: navLeft, Right: 12, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
		return layout.Inset{Left: navLabelLeft, Right: 12, Top: navGroupTop, Bottom: navGroupUnder}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area(w.navLabel(it, ""), u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, it.group).Layout)),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.Area("proposal-next-chord", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.Hint(keymap.ShipNextStep)+" next").Layout)),
			)
		})
	case it.group != "":
		return layout.Inset{Left: navLabelLeft, Right: 12, Top: navGroupTop, Bottom: navGroupUnder}.Layout(gtx, u.Area(w.navLabel(it, ""), u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, it.group).Layout))
	case it.heading:
		return u.navHeadingRow(gtx, it)
	case it.page >= 0:
		p := uiview.SettingsPages[it.page]
		on := d.Kind() == uiview.DialogSettings && uiview.ParentPage(s.Page) == p.Page && !u.chosenInProposal()
		c := &s.pageBtns[it.page]
		return u.ClickRowFillIn(gtx, c, w.navLabel(it, ""), on, navRowFill(gtx, c), navRowH, navFillIn, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: navLeft, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				name := u.Label(navFont(on), theme.TextSize, theme.Text, p.Name).Layout
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return navPageIcon(gtx, p.ID, on) }),
					layout.Rigid(name),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if f, ok := pageBeta(p.Page); ok {
							return layout.Inset{Left: BetaMarkGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.navBetaMark(gtx, f) })
						}
						return layout.Dimensions{}
					}),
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
		on := d.Kind() == uiview.DialogSpaceSettings && d.Target() == sp.ID && d.SpaceTab() == it.tab && !u.chosenInProposal()
		c := &w.pageBtns[idx]
		return u.ClickRowFillIn(gtx, c, w.navLabel(it, ""), on, navRowFill(gtx, c), navRowH, navFillIn, func(gtx layout.Context) layout.Dimensions {
			label := u.Label(navFont(on), theme.TextSize, theme.Text, uiview.SpaceTabName(it.tab)).Layout
			icon := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return navPageIcon(gtx, "space-"+uiview.SpacePageOrder[idx].ID, on)
			})
			name := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, icon, layout.Rigid(label))
			}
			if it.tab != uiview.SpaceTabImage {
				return layout.Inset{Left: navSubLeft, Right: 12}.Layout(gtx, name)
			}
			return layout.Inset{Left: navSubLeft, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
	return u.ClickRowFillIn(gtx, c, w.navLabel(it, sp.Name), false, color.NRGBA{}, navRowH, navFillIn, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: navLeft, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ink := theme.TextDim
			if unfolded {
				ink = theme.Text
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic := u.Icons().Collapsed
					if unfolded {
						ic = u.Icons().Expanded
					}
					gtx.Constraints.Min.X = gtx.Dp(16)
					return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return uiview.SmallIcon(gtx, ic, theme.IconChevron)
					})
				}),
				kit.Hspace(navIconGap),
				layout.Rigid(kit.LabelledBox("settings-space-tile:"+sp.Name, func(gtx layout.Context) layout.Dimensions { return u.SpaceTile(gtx, sp.Name) })),
				kit.Hspace(navIconGap),
				layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, ink, sp.Name).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.onlyYours(gtx, sp) }),
			)
		})
	})
}

func (u *SettingsView) navHeadingRow(gtx layout.Context, it navItem) layout.Dimensions {
	s := &u.Settings
	p := uiview.SettingsPages[it.page]
	on := u.ShownDialog().Kind() == uiview.DialogSettings && uiview.ParentPage(s.Page) == p.Page
	c := &s.pageBtns[it.page]
	id := s.Win.navLabel(it, "")
	if on {
		u.NoteChosenRow(c)
	}
	return u.RingedRow(gtx, c, on, func(gtx layout.Context) layout.Dimensions {
		return u.navHeadingFace(gtx, c, id, it.page, on)
	})
}

func (u *SettingsView) navHeadingFace(gtx layout.Context, c *widget.Clickable, id string, page int, on bool) layout.Dimensions {
	p := uiview.SettingsPages[page]
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(on).Add(gtx.Ops)
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: navLabelLeft, Right: 12, Top: navGroupTop, Bottom: navGroupUnder}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			ink := theme.TextDim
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
		in := gtx.Dp(navFillIn)
		fill := image.Rect(in, gtx.Dp(navGroupTop-navGroupUnder), gtx.Constraints.Max.X-in, dims.Size.Y)
		switch {
		case on:
			kit.FillRoundRectAt(gtx, fill, navRowFill(gtx, c), gtx.Dp(theme.Radius))
		case u.Held(c, id):
			kit.FillRoundRectAt(gtx, fill, theme.Pressed, gtx.Dp(theme.Radius))
		case c.Hovered():
			kit.FillRoundRectAt(gtx, fill, theme.Hover, gtx.Dp(theme.Radius))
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
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.TagFace(gtx, gtx.Constraints.Min, ink)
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
	return layout.Inset{Left: pageSide, Right: pageWall, Top: pageTop}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: pageSide - pageWall, Bottom: pageUnder}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					crumbs, title := u.AppPageCrumbs()
					help := appPageHelp(u.Settings.Page)
					if u.Settings.Page == uiview.PageRemEnvs && (len(crumbs) > 0 || len(u.State().Settings.RemEnvs) == 0) {
						help = nil
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.pageHeadLine(gtx, "settings-page-title:"+settingsPageID(u.Settings.Page), crumbs, title, "", false, help, u.appPageAct())
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							words, ink := u.appPageLead()
							return u.pageLead(gtx, words, ink)
						}),
					)
				})
			}),
			layout.Flexed(1, u.Area("settings:app-page", u.appPage)),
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
			return layout.Inset{Left: pageSide, Right: pageSide, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Area("settings-draft-note", u.NoteColour(draftNote(d.SpaceTab(), sp.Name), theme.TextDim))(gtx)
			})
		}))
	}
	if d.IsDraft() && d.Draft().like != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: pageSide, Right: pageSide, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.likeNote(gtx, d) })
		}))
	}
	if rebuiltPage(d.SpaceTab()) {
		u.refreshSpaceForms(gtx, d, sp)
		var under *SpacePage
		page := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: pageSide, Right: pageWall, Top: pageTop}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: pageSide - pageWall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.spacePageHead(gtx, d, sp) })
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: pageSide - pageWall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.SpaceTeamWaitLine(gtx, d, sp) })
					}),
					kit.Vspace(pageUnder),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						p := u.BuildSpacePage(gtx, d, sp)
						if d.SpaceTab() == uiview.SpaceTabImage && u.toolsOn() && u.Settings.Win.Sp.tools.panel != nil {
							under = p
						}
						return u.layoutSpacePage(gtx, p)
					}),
				)
			})
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			dims := page(gtx)
			if under != nil {
				u.toolsPanelView(gtx, under)
			}
			return dims
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		inMargin := func(w layout.Widget) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: pageSide - pageWall}.Layout(gtx, w)
			}
		}
		table := func(gtx layout.Context) layout.Dimensions { return u.spaceTabTable(gtx, d) }
		if d.SpaceTab() != uiview.SpaceTabGitHub && d.SpaceTab() != uiview.SpaceTabReview {
			table = inMargin(table)
		}
		return layout.Inset{Left: pageSide, Right: pageWall, Top: pageTop}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(inMargin(func(gtx layout.Context) layout.Dimensions { return u.spacePageHead(gtx, d, sp) })),
				layout.Rigid(inMargin(func(gtx layout.Context) layout.Dimensions { return u.SpaceTeamWaitLine(gtx, d, sp) })),
				kit.Vspace(pageUnder),
				layout.Flexed(1, table),
			)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) changeForRow(gtx layout.Context, d SettingsDialog, sp core.Space) layout.Dimensions {
	if PermsKeptByBento(d) {
		return u.Area("space-settings:kept-by-bento", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Kept by bento on this Mac, not in the space's files.").Layout)(gtx)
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
				return u.Area("settings-change-for:why", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, noGitWhy(sp.Name)).Layout)(gtx)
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
	on := 0
	if team {
		on = 1
	}
	u.Choices(gtx, []*widget.Clickable{&opts[1], &opts[0]}, on, kit.ArrowMoves)
	mineW := 0
	dims := u.SegTrackOf(gtx, look, "savefor", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := u.levelSegment(gtx, look, segH, &opts[1], "savefor:mine", "Only me", !team)
				mineW = d.Size.X
				return d
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sp.NoGit {
					return u.levelSegmentGreyed(gtx, look, segH, &opts[0], "savefor:project", "The team", noGitWhy(sp.Name), team, false)
				}
				return u.levelSegment(gtx, look, segH, &opts[0], "savefor:project", "The team", team)
			}),
		)
	})
	goes := keymap.Spell("Space to switch · changes go to ")
	switch {
	case kit.Moved(gtx, &opts[1], !team):
		u.MoveHint(gtx, dims.Size, image.Point{}, "move-hint:savefor:mine", goes+spacefile.Mine.Rel()+", only you")
	case sp.NoGit:
	case kit.Moved(gtx, &opts[0], team):
		u.MoveHint(gtx, dims.Size, image.Pt(mineW, 0), "move-hint:savefor:project", goes+spacefile.Project.Rel()+", the team")
	}
	return dims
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
				sub, mono = "Nothing is made until Create.", false
				if d.SpaceTab() != uiview.SpaceTabOverview {
					crumb = kit.CmpOr(sp.Name, "a new space")
				}
			}
			var crumbs []CrumbPart
			if crumb != "" {
				crumbs = []CrumbPart{{Words: crumb}}
			}
			return u.pageHeadLine(gtx, "settings-space-title:"+sp.Name+":"+uiview.SpaceTabID(d.SpaceTab()), crumbs, title, sub, mono, spacePageHelp(d.SpaceTab()), nil)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			words, ink := u.spacePageLead(d, sp)
			return u.pageLead(gtx, words, ink)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.SpaceTab() == uiview.SpaceTabGitHub {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.changeForRow(gtx, d, sp) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h, held := u.spaceHeld(d)
			if !d.Unsaved() || !held {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, "Not saved: "+h.place(sp.Name)+": "+strings.TrimSuffix(h.why, ".")+". Fix it to leave "+sp.Name+".")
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
				site := uiview.HostOfSpace(u.Pulls(), u.State(), sp.ID).Words.Site
				return layout.Inset{Top: 4}.Layout(gtx, u.NoteColour("What bento read from "+site+" for this space.", theme.TextDim))
			}
			return layout.Dimensions{}
		}),
	)
}

func (u *SettingsView) spacePageLead(d SettingsDialog, sp core.Space) (string, kit.Colour) {
	switch d.SpaceTab() {
	case uiview.SpaceTabMCP:
		return u.permsLead(d, sp)
	case uiview.SpaceTabGitHub:
		return u.githubLeadWords(d.GitHub(), sp)
	}
	return "", theme.TextDim
}

func PermsKeptByBento(d SettingsDialog) bool {
	if d.SpaceTab() != uiview.SpaceTabMCP {
		return false
	}
	c := d.MCP().Perms.Chosen
	return c == PermChosenGitHub || c == PermChosenBento
}

func (u *SettingsView) pageHeadLine(gtx layout.Context, id string, crumbs []CrumbPart, title, sub string, mono bool, help []string, act layout.Widget) layout.Dimensions {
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
			gtx.Constraints.Min.Y = gtx.Dp(pageNameH)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if len(crumbs) == 0 {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 6}.Layout(gtx, u.Area("settings-crumb:"+strings.TrimPrefix(id, "settings-space-title:"), func(gtx layout.Context) layout.Dimensions {
								return u.crumbParts(gtx, crumbs)
							}))
						}),
						layout.Rigid(u.Area(id, u.Label(theme.FontUIBold, theme.TextSizePage, theme.Text, title).Layout)),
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
					if act == nil {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min = image.Point{}
					return act(gtx)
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

func (u *SettingsView) appPageAct() layout.Widget {
	if u.Settings.Page == uiview.PageUsage {
		return u.usageTabButton
	}
	return nil
}

type CrumbPart struct {
	ID, Words string
	Click     *widget.Clickable
	Go        func()
}

func (u *SettingsView) AppPageCrumbs() ([]CrumbPart, string) {
	p := u.Settings.Page
	if p == uiview.PageRemEnvs {
		if parts := u.RemEnvsCrumbs(); len(parts) > 0 {
			return parts[:len(parts)-1], parts[len(parts)-1].Words
		}
	}
	for _, sp := range uiview.SubPages {
		if sp.Page == p {
			parent := sp.Parent
			return []CrumbPart{{ID: settingsPageID(parent), Words: uiview.PageName(parent), Click: &u.Settings.Win.crumbParent,
				Go: func() { u.GoToAppPage(parent) }}}, sp.Crumbed
		}
	}
	return nil, uiview.PageName(p)
}

func (u *SettingsView) SubPageBack() bool {
	if !u.SettingsOpen() || u.ShownDialog().Kind() != uiview.DialogSettings {
		return false
	}
	for _, sp := range uiview.SubPages {
		if sp.Page == u.Settings.Page {
			u.GoToAppPage(sp.Parent)
			return true
		}
	}
	return false
}

func (u *SettingsView) SubPageBackWord() string {
	if !u.SettingsOpen() || u.ShownDialog().Kind() != uiview.DialogSettings {
		return ""
	}
	for _, sp := range uiview.SubPages {
		if sp.Page == u.Settings.Page {
			return "Back to " + uiview.PageName(sp.Parent)
		}
	}
	return ""
}

func (u *SettingsView) crumbParts(gtx layout.Context, parts []CrumbPart) layout.Dimensions {
	for _, p := range parts {
		if p.Click != nil && p.Click.Clicked(gtx) && p.Go != nil {
			p.Go()
		}
	}
	children := make([]layout.FlexChild, 0, 2*len(parts))
	for i, p := range parts {
		if i > 0 {
			children = append(children, kit.Hspace(6))
		}
		if p.Click == nil {
			children = append(children, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizePage, theme.TextDim, p.Words+" ›").Layout))
			continue
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.crumbLink(gtx, p.Click, "settings-crumb-link:"+p.ID, p.Words)
			}),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizePage, theme.TextDim, "›").Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (u *SettingsView) crumbLink(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	dims := c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		held, over := u.Held(c, id), c.Hovered()
		ink := theme.TextDim
		if held || over {
			ink = theme.Text
		}
		d := u.Label(theme.FontUIMedium, theme.TextSizePage, ink, text).Layout(gtx)
		if held || over {
			y := d.Size.Y - d.Baseline + gtx.Dp(2)
			kit.FillRectAt(gtx, image.Rect(0, y, d.Size.X, y+max(gtx.Dp(1), 1)), ink)
		}
		return d
	}))
	u.RingLine(gtx, c, dims.Size)
	return dims
}

func (u *SettingsView) helpButton(gtx layout.Context, c *widget.Clickable, id string, open bool) layout.Dimensions {
	return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
		return u.helpButtonFace(gtx, c, id, open)
	})
}

func (u *SettingsView) helpButtonFace(gtx layout.Context, c *widget.Clickable, id string, open bool) layout.Dimensions {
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
		return u.Button(gtx, &u.Settings.Win.commit, "btn:settings-commit", "Commit…", false)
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
	if w.Held != "" {
		if why := u.SettingsWrong(); why == "" {
			w.Held, w.CloseAnyway = "", false
		} else {
			w.Held = why
		}
	}
	if d.IsDraft() {
		return layout.Inset{Left: footLeft(), Right: 24, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.draftFoot(gtx, d)
		})
	}
	return layout.Inset{Left: footLeft(), Right: 12, Top: footPadY(), Bottom: footPadY()}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(settingsFootRow)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.Area("settings:foot", func(gtx layout.Context) layout.Dimensions {
				least := gtx.Constraints.Min.Y
				m := op.Record(gtx.Ops)
				g := gtx
				g.Constraints.Min = image.Point{}
				d := u.settingsFootLine(g)
				line := m.Stop()
				defer op.Offset(image.Pt(0, max(least-d.Size.Y, 0)/2)).Push(gtx.Ops).Pop()
				line.Add(gtx.Ops)
				d.Size = image.Pt(gtx.Constraints.Max.X, max(d.Size.Y, least))
				return d
			})),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return u.Button(gtx, &w.Close, "btn:settings-close", "Close", false)
			}),
		)
	})
}

const settingsFootRow = 28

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
	if d.Kind() == uiview.DialogSpaceSettings {
		if why := u.SettingsWrong(); why != "" {
			return u.Area("settings:held-value", u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, "Not saved: "+why+".").Layout)(gtx)
		}
	}
	if sp, ok := u.State().Space(u.footSpace()); ok {
		if d := u.notCommittedLine(gtx, sp); d.Size.X > 0 {
			return d
		}
	}
	return u.FootKeys(gtx, "settings")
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

const (
	navLeft      unit.Dp = 12
	navLabelLeft unit.Dp = 16
	navFillIn    unit.Dp = 8
	navIconGap   unit.Dp = 8
	navSubLeft           = navLeft + 16 + navIconGap
)

var navPageIcons = map[string]string{
	"accounts": "user-circle", "agents": "robot", "permissions": "shield-check",
	"sandboxing": "cube", "remote-environments": "cloud", "mcp": "plugs-connected",
	"usage": "gauge", "history": "clock-counter-clockwise", "github": "github-logo",
	"gitlab": "gitlab-logo", "pull-requests": "git-pull-request", "review": "list-checks",
	"worktrees": "git-fork", "general": "gear-six", "notifications": "bell",
	"keymap": "keyboard", "search": "magnifying-glass", "analytics": "chart-line-up",
	"terminal": "terminal-window", "editor": "pencil-simple", "diff": "git-diff", "beta": "flask", "debug": "bug",
	"space-overview": "squares-four", "space-agent": "robot", "space-sandbox": "cube",
	"space-permissions": "shield-check", "space-worktrees": "git-fork", "space-review": "list-checks",
	"space-github": "github-logo", "space-image": "package", "space-runs-on-mac": "laptop",
}

func navPageIcon(gtx layout.Context, id string, on bool) layout.Dimensions {
	ink := theme.TextDim
	if on {
		ink = theme.Accent
	}
	px := gtx.Dp(16)
	return layout.Inset{Right: navIconGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		if id == "concierge" {
			return kit.ConciergeMark(gtx, px, ink)
		}
		var ic *widget.Icon
		if kit.NamedIcon != nil {
			ic = kit.NamedIcon(navPageIcons[id])
		}
		if ic == nil {
			return layout.Dimensions{Size: image.Pt(px, px)}
		}
		return kit.DrawIcon(gtx, ic, ink)
	})
}

func footLeft() unit.Dp {
	return 12
}

func footPadY() unit.Dp {
	return 10
}

func navFont(on bool) font.Font {
	if on {
		return theme.FontUIMedium
	}
	return theme.FontUI
}

const (
	navGroupTop   unit.Dp = 14
	navGroupUnder unit.Dp = 4
)

const navRowH unit.Dp = 28

func navRowFill(gtx layout.Context, c *widget.Clickable) color.NRGBA {
	return kit.ListChosenFill(gtx.Focused(c))
}
