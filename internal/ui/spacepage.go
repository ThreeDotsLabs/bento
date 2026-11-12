package ui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type spaceWidgets struct {
	clicks   map[string]*widget.Clickable
	bools    map[string]*widget.Bool
	eds      map[string]*widget.Editor
	open     map[string]bool
	lists    map[spaceTab]*widget.List
	seeded   map[sandbox.Option]string
	hash     map[core.ID]string
	image    imagePageState
	tools    toolsState
	repoDone map[string]repoDone
}

type repoDone struct {
	finding   repocheck.Finding
	dismissed bool
	repo      string
	prev      core.Sandbox
}

func (w *spaceWidgets) click(id string) *widget.Clickable {
	if w.clicks == nil {
		w.clicks = map[string]*widget.Clickable{}
	}
	c := w.clicks[id]
	if c == nil {
		c = &widget.Clickable{}
		w.clicks[id] = c
	}
	return c
}

func (w *spaceWidgets) editor(id string) *widget.Editor {
	if w.eds == nil {
		w.eds = map[string]*widget.Editor{}
	}
	e := w.eds[id]
	if e == nil {
		e = &widget.Editor{SingleLine: true, Submit: true}
		w.eds[id] = e
	}
	return e
}

func (w *spaceWidgets) list(t spaceTab) *widget.List {
	if w.lists == nil {
		w.lists = map[spaceTab]*widget.List{}
	}
	l := w.lists[t]
	if l == nil {
		l = &widget.List{}
		l.Axis = layout.Vertical
		w.lists[t] = l
	}
	return l
}

func (w *spaceWidgets) toggle(gtx layout.Context, id string) bool {
	if w.open == nil {
		w.open = map[string]bool{}
	}
	if w.click(id).Clicked(gtx) {
		w.open[id] = !w.open[id]
	}
	return w.open[id]
}

type spacePage struct {
	u     *UI
	d     *dialogState
	sp    core.Space
	s     *spacesettings.Space
	items []spaceItem
}

type spaceItem struct {
	keys []string
	top  unit.Dp
	w    layout.Widget
}

func (u *UI) newSpacePage(d *dialogState, sp core.Space) *spacePage {
	return &spacePage{u: u, d: d, sp: sp, s: u.spaceSettingsOf(sp)}
}

func (p *spacePage) add(top unit.Dp, w layout.Widget, keys ...string) {
	p.items = append(p.items, spaceItem{keys: keys, top: top, w: w})
}

func (p *spacePage) heading(id, title, sub string) {
	top := unit.Dp(22)
	if len(p.items) == 0 {
		top = 4
	}
	u := p.u
	p.add(top, u.area("space-section:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout),
			hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
		)
	}))
}

func (p *spacePage) text(id, s string) {
	p.add(8, p.u.area(id, p.u.noteColour(s, theme.TextDim)))
}

type setRow struct {
	key     string
	keys    []string
	id      string
	label   string
	control layout.Widget
	help    string
	more    layout.Widget
	grey    string
	greyW   layout.Widget
	noTag   bool
	tag     layout.Widget
}

const labelWidth = unit.Dp(176)

func (p *spacePage) row(r setRow) {
	keys := append([]string{r.key}, r.keys...)
	p.add(0, func(gtx layout.Context) layout.Dimensions { return p.u.setRowView(gtx, p, r) }, keys...)
}

func (u *UI) setRowView(gtx layout.Context, p *spacePage, r setRow) layout.Dimensions {
	id := r.id
	if id == "" {
		id = r.key
	}
	v, known := p.s.Value(r.key)
	if !known {
		if row, ok := spacesettings.Find(r.key); ok {
			v = spacesettings.Value{Key: r.key, Row: row, Text: row.Default}
		}
	}
	nameInk := theme.Text
	if r.grey != "" || r.greyW != nil {
		nameInk = theme.TextFaint
	}
	var items []core.ApprovalItem
	card, changed := u.shownProposal()
	if changed {
		items = u.proposalChangesAt(card, p.sp.ID, append([]string{r.key}, r.keys...))
		changed = len(items) > 0
	}
	var change core.SettingChange
	var yoursKey, proposedKey string
	for _, it := range items {
		ch, _ := core.SettingChangeOf(it)
		if change.Key == "" {
			change = ch
		}
		if _, y := valueYours(it); y && yoursKey == "" {
			yoursKey = ch.Key
		} else if !y && proposedKey == "" {
			proposedKey = ch.Key
		}
	}
	yours := changed && proposedKey == ""
	body := func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		if r.control != nil {
			children = append(children, layout.Rigid(r.control))
		}
		for _, it := range items {
			ch, _ := core.SettingChangeOf(it)
			if len(items) > 1 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 6}.Layout(gtx, u.area("proposal-part:"+ch.Key, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, ch.Label).Layout))
				}))
			}
			children = append(children, u.proposalRowLines(gtx, card, it, ch, false)...)
		}
		if r.help != "" {
			children = append(children, vspace(4), layout.Rigid(u.area("setting-help:"+id, u.noteColour(r.help, theme.TextDim))))
		}
		if r.grey != "" {
			children = append(children, vspace(4), layout.Rigid(u.area("setting-grey:"+id, u.noteColour(r.grey, theme.TextDim))))
		}
		if r.greyW != nil {
			children = append(children, layout.Rigid(r.greyW))
		}
		if side := u.sideLine(p, v, id); side != nil {
			children = append(children, vspace(4), layout.Rigid(side))
		}
		if eff := u.effectLine(p, append([]string{r.key}, r.keys...), id); eff != nil {
			children = append(children, vspace(4), layout.Rigid(eff))
		}
		if note := u.spaceHistoryNote(p, v, append([]string{r.key}, r.keys...), id); note != nil {
			children = append(children, vspace(4), layout.Rigid(note))
		}
		if r.more != nil {
			children = append(children, vspace(8), layout.Rigid(r.more))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	return u.area("setting-row:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if changed {
					return u.area("proposal-row:"+change.Key, func(gtx layout.Context) layout.Dimensions {
						return u.changedRowBar(gtx, yours, func(gtx layout.Context) layout.Dimensions {
							return u.setRowInner(gtx, p, r, v, id, nameInk, body, func(gtx layout.Context) layout.Dimensions {
								if yoursKey == "" || proposedKey == "" {
									return u.proposalTag(gtx, "proposal-tag:"+change.Key, yours)
								}
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.proposalTag(gtx, "proposal-tag:"+proposedKey, false)
									}),
									vspace(4),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.proposalTag(gtx, "proposal-tag:"+yoursKey, true) }),
								)
							})
						})
					})(gtx)
				}
				return u.setRowInner(gtx, p, r, v, id, nameInk, body, r.tag)
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})(gtx)
}

func (u *UI) setRowInner(gtx layout.Context, p *spacePage, r setRow, v spacesettings.Value, id string, nameInk colour, body layout.Widget, tag layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
						return layout.Inset{Top: 3, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSize, nameInk, r.label)
							l.MaxLines = 2
							return l.Layout(gtx)
						})
					}),
					layout.Flexed(1, body),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if tag != nil {
							return layout.Inset{Left: 12, Top: 3}.Layout(gtx, tag)
						}
						if r.noTag || r.key == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 12, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.sourceTag(gtx, "setting-tag:"+id, v.Source)
						})
					}),
				)
			})
		}),
	)
}

func (u *UI) sideLine(p *spacePage, v spacesettings.Value, id string) layout.Widget {
	w := &u.settings.win.sp
	team := p.d.saveFor.project
	var text string
	var src spacesettings.Source
	link, linkID := "", ""
	switch {
	case v.Source == spacesettings.You && v.Team != "":
		text, src = "the team's: "+v.Team, spacesettings.Team
		if spacefile.SameValue(v.Team, v.Text) {
			text = "same as the team's"
		}
		link, linkID = "Remove Mine", "btn:remove-mine:"+id
	case v.Source == spacesettings.You:
		text, src = "yours, in "+spacefile.LocalName, spacesettings.You
		link, linkID = "Remove Mine", "btn:remove-mine:"+id
	case v.Source == spacesettings.Team && !team:
		text, src = "set by the team in "+spacefile.SharedName, spacesettings.Team
	case v.Source == spacesettings.Team && team:
		text, src = "the team's, in "+spacefile.SharedName, spacesettings.Team
		link, linkID = "Reset", "btn:reset-team:"+id
	default:
		return nil
	}
	if link != "" && (strings.Contains(v.Key, "*") || u.inProposal) {
		link = ""
	}
	c := w.click(linkID)
	fromTeam := v.Source == spacesettings.Team
	sideID := "setting-side:"
	if src == spacesettings.Team {
		sideID = "setting-team:"
	}
	return func(gtx layout.Context) layout.Dimensions {
		if link != "" && c.Clicked(gtx) {
			u.sink.Push(core.RemoveSpaceSetting{SpaceID: p.sp.ID, Key: v.Key, Team: fromTeam})
			u.forgetSpaceRead(p.sp.ID)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.area(sideID+id, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X -= gtx.Dp(110)
				l := u.label(theme.FontUI, theme.TextSizeSmall, sourceInk(src), text)
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if link == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, c, linkID, link)
				})
			}),
		)
	}
}

func (u *UI) layoutSpacePage(gtx layout.Context, p *spacePage) layout.Dimensions {
	w := &u.settings.win
	l := w.sp.list(p.d.spaceTab)
	if j := &w.jump; j.pending && j.space == p.sp.ID && j.tab == p.d.spaceTab {
		j.pending = false
		if i := itemOf(p.items, j.key); i >= 0 {
			l.Position = layout.Position{BeforeEnd: true, First: max(i-1, 0)}
			w.landed = spaceLanding{space: p.sp.ID, key: j.key, mark: liveRow{lit: true}}
		}
	}
	marked := -1
	alpha := float32(0)
	if w.landed.space == p.sp.ID && w.landed.mark.lit {
		alpha = u.ageLit(gtx, &w.landed.mark, true, cardLiveMode(u))
		if w.landed.mark.lit {
			marked = itemOf(p.items, w.landed.key)
		}
	}
	return u.materialList(gtx, l, len(p.items), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X - gtx.Dp(14)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		it := p.items[i]
		return layout.Inset{Top: it.top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if i == marked {
				return u.landedRow(gtx, it.w, alpha)
			}
			return it.w(gtx)
		})
	})
}

func itemOf(items []spaceItem, key string) int {
	if key == "" {
		return -1
	}
	for i, it := range items {
		for _, k := range it.keys {
			if k == key || k != "" && spacefile.MatchPath(k, key) || spacefile.MatchPath(key, k) && k != "" {
				return i
			}
		}
	}
	return -1
}

func (p *spacePage) pageKeys() []string {
	var out []string
	for _, it := range p.items {
		out = append(out, it.keys...)
	}
	return out
}

func (u *UI) winTip(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.tip(id)
	dims := u.hoverArea(gtx, t, w)
	if t.showing(gtx.Now) && text != "" {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
		l.MaxLines = 0
		u.tooltipBox(gtx, "tooltip:"+id, dims.Size, tipBelow, 340, l.Layout)
	}
	return dims
}

func (u *UI) segRow(gtx layout.Context, id string, labels, ids, tips []string, on int, grey bool, pick func(i int)) layout.Dimensions {
	w := &u.settings.win.sp
	btns := make([]*widget.Clickable, len(labels))
	for i := range labels {
		btns[i] = w.click(id + ":" + ids[i])
		if btns[i].Clicked(gtx) && !grey && i != on {
			pick(i)
			on = i
		}
	}
	if grey {
		gtx = gtx.Disabled()
	}
	return u.segmentedTipsWin(gtx, id, btns, labels, ids, tips, on)
}

func (u *UI) segmentedTipsWin(gtx layout.Context, id string, btns []*widget.Clickable, labels, ids, tips []string, on int) layout.Dimensions {
	look := segRegular
	segH := u.segHeight(gtx, look)
	children := make([]layout.FlexChild, len(btns))
	for i := range btns {
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			seg := func(gtx layout.Context) layout.Dimensions {
				return u.segment(gtx, look, segH, id, btns, labels, ids, i, on)
			}
			if i < len(tips) && tips[i] != "" {
				return u.winTip(gtx, id+":"+ids[i], tips[i], seg)
			}
			return seg(gtx)
		})
	}
	return u.segTrackOf(gtx, look, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *UI) checkRow(gtx layout.Context, id string, on bool, words string, grey bool, set func(bool)) layout.Dimensions {
	w := &u.settings.win.sp
	if w.bools == nil {
		w.bools = map[string]*widget.Bool{}
	}
	b := w.bools[id]
	if b == nil {
		b = &widget.Bool{}
		w.bools[id] = b
	}
	if b.Update(gtx) && !grey {
		set(b.Value)
	}
	b.Value = on
	if grey {
		gtx = gtx.Disabled()
	}
	return u.checkbox(id, b, words)(gtx)
}

func (u *UI) dimMono(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, s)
		l.MaxLines = 2
		return l.Layout(gtx)
	}
}

func (u *UI) plainValue(s string, dim bool) layout.Widget {
	ink := theme.Text
	if dim {
		ink = theme.TextDim
	}
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSize, ink, s)
		l.MaxLines = 2
		return l.Layout(gtx)
	}
}

func (u *UI) foldLink(gtx layout.Context, id, closed string, open bool) layout.Dimensions {
	text := closed + " ▸"
	if open {
		text = "Hide ▾"
	}
	return u.link(gtx, u.settings.win.sp.click(id), id, text)
}

func (u *UI) rowBox(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.Border, theme.Popup, w)
	}
}

func rebuiltPage(t spaceTab) bool {
	switch t {
	case spaceTabSandbox, spaceTabAgent, spaceTabOverview, spaceTabWorktrees, spaceTabScripts, spaceTabImage:
		return true
	}
	return false
}

func (u *UI) buildSpacePage(gtx layout.Context, d *dialogState, sp core.Space) *spacePage {
	p := u.newSpacePage(d, sp)
	switch {
	case isProposedSpace(sp.ID):
		u.newSpaceProposalItems(gtx, p)
	case d.spaceTab == spaceTabSandbox:
		u.sandboxPage(gtx, p)
	case d.spaceTab == spaceTabAgent:
		u.agentPage(gtx, p)
	case d.spaceTab == spaceTabOverview:
		u.overviewPage(gtx, p)
	case d.spaceTab == spaceTabWorktrees:
		u.spaceWorktreesPage(gtx, p)
	case d.spaceTab == spaceTabScripts:
		u.scriptsPage(gtx, p)
	case d.spaceTab == spaceTabImage:
		u.imagePage(gtx, p)
	}
	u.proposalSpacePage(p)
	return p
}

func (u *UI) refreshSpaceForms(gtx layout.Context, d *dialogState, sp core.Space) {
	w := &u.settings.win.sp
	s := u.spaceSettingsOf(sp)
	if w.hash == nil {
		w.hash = map[core.ID]string{}
	}
	was, seen := w.hash[sp.ID]
	now := s.File.Hash
	if seen && was == now {
		return
	}
	w.hash[sp.ID] = now
	if !seen || u.spaceFormsChanged(d) || d.sandbox.confirm != nil || u.typingInSettings(gtx) {
		return
	}
	tab, team := d.spaceTab, d.saveFor.project
	u.loadSpaceForms(d, sp)
	d.spaceTab, d.saveFor.project = tab, team
	d.followSaveFor()
	w.seeded = nil
}
