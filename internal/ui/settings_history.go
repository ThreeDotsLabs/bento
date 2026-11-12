package ui

import (
	"cmp"
	"slices"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type historyPage struct {
	filter string
	land   core.ID
	chips  map[string]*widget.Clickable
	undo   map[core.ID]*widget.Clickable
	notes  map[string]*widget.Clickable
	idx    historyIndex
	fresh  *core.State
}

type historyIndex struct {
	n    int
	rev  int
	last core.ID
	rows map[historyRow]core.SettingsChange
	mac  []string
}

type historyRow struct {
	space core.ID
	key   string
	side  core.ChangeSide
}

func (u *UI) historyIndex() *historyIndex {
	h := u.state.SettingsHistory
	ix := &u.settings.history.idx
	last := core.ID("")
	if len(h) > 0 {
		last = h[len(h)-1].ID
	}
	rev := u.state.SettingsHistoryRev
	if ix.rows != nil && ix.n == len(h) && ix.last == last && ix.rev == rev {
		return ix
	}
	*ix = historyIndex{n: len(h), rev: rev, last: last, rows: map[historyRow]core.SettingsChange{}}
	for _, c := range h {
		k := historyRow{c.SpaceID, c.Key, c.Side}
		old, ok := ix.rows[k]
		if !ok && c.ThisMac() {
			ix.mac = append(ix.mac, c.Key)
		}
		if !ok || !c.At.Before(old.At) {
			ix.rows[k] = c
		}
	}
	return ix
}

func (u *UI) lastChange(space core.ID, side core.ChangeSide, keys ...string) (core.SettingsChange, bool) {
	ix := u.historyIndex()
	var out core.SettingsChange
	found := false
	for _, k := range keys {
		if c, ok := ix.rows[historyRow{space, k, side}]; ok && (!found || c.At.After(out.At)) {
			out, found = c, true
		}
	}
	return out, found
}

func historyWhen(now, t time.Time) string {
	t = t.Local()
	switch days := int(dayStart(now).Sub(dayStart(t)).Hours()/24 + 0.5); {
	case days == 0:
		return "today " + t.Format("15:04")
	case days == 1:
		return "yesterday " + t.Format("15:04")
	case t.Year() == now.Local().Year():
		return t.Format("Mon 2 Jan 15:04")
	}
	return t.Format("2 Jan 2006")
}

func historyWho(c core.SettingsChange) string {
	var w string
	quote := true
	switch c.By {
	case core.SetByHand:
		w = "you, in Settings"
	case core.SetByYou:
		w = "you"
		if c.On != "" {
			w += ", " + c.On
		}
	case core.SetByTyping:
		w = "you, typed in Search"
	case core.SetByConcierge:
		w = "the Concierge, approved by you"
	case core.SetByConciergeAtOnce:
		w = "the Concierge at once"
	case core.SetByAgent:
		w = cmp.Or(c.Agent, "an agent") + ", approved by you"
	case core.SetByTeam:
		w, quote = "the team", false
		switch {
		case c.From.By != "" && c.From.Hash != "":
			w += " · " + c.From.By + ", commit " + shortOID(c.From.Hash)
		case c.From.By != "":
			w += " · " + c.From.By
		case c.From.Hash != "":
			w += " · commit " + shortOID(c.From.Hash)
		}
	case core.SetByUndo:
		w = "you, with Undo This"
	case core.SetByYouInProposal:
		w = "you, in the Concierge's proposal · it proposed " + cmp.Or(c.ProposedLabel, c.Proposed, "not set")
		if c.Added {
			w = "you, in the Concierge's proposal · a row you added"
		}
	default:
		w = string(c.By)
	}
	if c.By != core.SetByTeam && c.From.Hash != "" {
		w += " · committed as " + shortOID(c.From.Hash)
	}
	switch {
	case c.Why == "":
	case quote:
		w += " · “" + c.Why + "”"
	default:
		w += " · " + c.Why
	}
	return w
}

func historyNoteWords(c core.SettingsChange, now time.Time) string {
	return "set " + historyWhen(now, c.At) + " by " + historyWho(c)
}

func historyWhere(c core.SettingsChange) string {
	if c.ThisMac() {
		return "This Mac › " + c.Label
	}
	if c.Kind != core.ChangeOfSpace {
		if r, ok := spacesettings.Find(c.Key); ok {
			return c.SpaceName + " › " + r.Page() + " › " + c.Label
		}
	}
	return c.SpaceName + " › " + c.Label
}

func historyWhat(c core.SettingsChange) string {
	if c.Kind == core.ChangeOfSpace && c.Key == core.SpaceKeyFolder {
		if c.After == "" {
			return "closed · was at " + c.Before
		}
		return "added · at " + c.After
	}
	return c.BeforeWords() + " → " + c.AfterWords()
}

const historyPageNote = "Every change of a setting, a space or a permission, what you allow for one tab, one task or until bento quits too: who made it, why, and the way back. Kept 90 days; a row's last change stays whatever its age. Not listed: such a grant ending by itself, with its tab, its task or bento's quit; its entry says until when."

func (u *UI) historyRows(b *pageRows) {
	hp := &u.settings.history
	b.section("history", "History")
	b.found("settings:history", "History", "Every change of a setting, a space or a permission: who made it, why, and the way back with Undo This. Kept 90 days.")
	b.widget(4, u.noteColour(historyPageNote, theme.TextDim))
	if !u.beta(core.BetaConfigure) {
		b.widget(8, u.area("settings:history-beta-off", u.noteColour("History comes with Configure with the Concierge, off in Settings › Beta: changes are still kept, and the rows of other pages don't say who set them.", theme.TextDim)))
	}
	b.widget(12, u.historyFilters)
	q := core.HistoryQuery{}
	switch hp.filter {
	case "":
	case "mac":
		q.ThisMac = true
	default:
		q.Space = core.ID(hp.filter)
	}
	changes := u.state.SettingsChanges(q)
	if len(changes) == 0 {
		b.widget(16, u.area("history-empty", u.noteColour("No changes here yet.", theme.TextDim)))
		return
	}
	now := u.now
	first := len(b.rows)
	for _, c := range changes {
		b.widget(0, func(gtx layout.Context) layout.Dimensions { return u.historyEntry(gtx, c, now) })
	}
	if hp.land != "" {
		if i := slices.IndexFunc(changes, func(c core.SettingsChange) bool { return c.ID == hp.land }); i >= 0 {
			l := u.settings.pageList(pageHistory)
			l.Position = layout.Position{BeforeEnd: true, First: max(0, first+i-2)}
			u.settings.landed = landing{page: pageHistory, row: first + i, mark: liveRow{lit: true}}
		}
		hp.land = ""
	}
}

type historyFilter struct{ id, name, label string }

func (u *UI) historyFilterList() []historyFilter {
	out := []historyFilter{{"", "Everywhere", "all"}, {"mac", "This Mac", "mac"}}
	seen := map[core.ID]bool{}
	for _, c := range slices.Backward(u.state.SettingsHistory) {
		if c.SpaceID == "" || seen[c.SpaceID] {
			continue
		}
		seen[c.SpaceID] = true
		name := c.SpaceName
		if sp, ok := u.state.Space(c.SpaceID); ok {
			name = sp.Name
		}
		out = append(out, historyFilter{string(c.SpaceID), name, name})
	}
	return out
}

func (u *UI) historyFilters(gtx layout.Context) layout.Dimensions {
	hp := &u.settings.history
	if hp.chips == nil {
		hp.chips = map[string]*widget.Clickable{}
	}
	var items []layout.FlexChild
	for i, f := range u.historyFilterList() {
		c := hp.chips[f.id]
		if c == nil {
			c = &widget.Clickable{}
			hp.chips[f.id] = c
		}
		if c.Clicked(gtx) {
			hp.filter = f.id
			u.settings.pageList(pageHistory).Position = layout.Position{}
		}
		if i > 0 {
			items = append(items, hspace(6))
		}
		items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.filterChip(gtx, c, "history-filter:"+f.label, f.name, hp.filter == f.id)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, items...)
}

const historyWhenWidth = 120

func (u *UI) historyEntry(gtx layout.Context, c core.SettingsChange, now time.Time) layout.Dimensions {
	hp := &u.settings.history
	if hp.undo == nil {
		hp.undo = map[core.ID]*widget.Clickable{}
	}
	undo := hp.undo[c.ID]
	if undo == nil {
		undo = &widget.Clickable{}
		hp.undo[c.ID] = undo
	}
	why := u.state.SettingsUndoWhy(c)
	if why == "" && undo.Clicked(gtx) {
		u.sink.Push(core.UndoSettingsChange{ID: c.ID})
	}
	src := spacesettings.Default
	switch c.Side {
	case core.SideTeam:
		src = spacesettings.Team
	case core.SideYou:
		src = spacesettings.You
	}
	id := string(c.ID)
	return u.area("history-row:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(historyWhenWidth), gtx.Dp(historyWhenWidth)
							return layout.Inset{Top: 1}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, historyWhen(now, c.At)).Layout)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							children := []layout.FlexChild{
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, historyWhere(c))
											l.MaxLines = 2
											return l.Layout(gtx)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if src == spacesettings.Default {
												return layout.Dimensions{}
											}
											return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return u.sourceTag(gtx, "history-side:"+id, src)
											})
										}),
									)
								}),
								vspace(2),
								layout.Rigid(u.noteColour(historyWhat(c), theme.Text)),
								vspace(2),
								layout.Rigid(u.area("history-who:"+id, u.noteColour(historyWho(c), theme.TextDim))),
							}
							if why != "" {
								children = append(children, vspace(2), layout.Rigid(u.area("history-cant:"+id, u.noteColour("Undo This can't: "+why, theme.TextFaint))))
							} else if later, ok := u.state.LaterChange(c); ok {
								children = append(children, vspace(2), layout.Rigid(u.area("history-later:"+id,
									u.noteColour("Undo This writes "+c.BeforeWords()+" over the later change: "+later.AfterWords()+", by "+historyWho(later), theme.Batch))))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								if why != "" {
									return u.disabledSmallButton(gtx, "btn:undo-this:"+id, "Undo This")
								}
								return u.smallButton(gtx, undo, "btn:undo-this:"+id, "Undo This", false)
							})
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})(gtx)
}

func (u *UI) openSettingsHistory(filter string, change core.ID) {
	u.openSettingsAt(pageHistory)
	if u.dialog.kind != dialogSettings || u.settings.page != pageHistory {
		return
	}
	u.settings.history.filter, u.settings.history.land = filter, change
}

func (u *UI) historyNote(at, filter string, c core.SettingsChange) layout.Widget {
	hp := &u.settings.history
	if hp.notes == nil {
		hp.notes = map[string]*widget.Clickable{}
	}
	link := hp.notes[at]
	if link == nil {
		link = &widget.Clickable{}
		hp.notes[at] = link
	}
	return func(gtx layout.Context) layout.Dimensions {
		if !u.beta(core.BetaConfigure) {
			return layout.Dimensions{}
		}
		if link.Clicked(gtx) {
			u.openSettingsHistory(filter, c.ID)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.area("setting-history:"+at, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, historyNoteWords(c, u.now))
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, link, "btn:history-note:"+at, "History ›")
				})
			}),
		)
	}
}

func (u *UI) freshSettings() *core.State {
	if u.settings.history.fresh == nil {
		u.settings.history.fresh = core.NewState()
	}
	return u.settings.history.fresh
}

func (u *UI) appHistoryNotes(b *pageRows) map[int]core.SettingsChange {
	if u.inProposal || b.page == pageHistory {
		return nil
	}
	ix := u.historyIndex()
	page := pageName(b.page)
	var out map[int]core.SettingsChange
	for _, k := range ix.mac {
		r, ok := appsettings.Find(k)
		if !ok || r.Page != page {
			continue
		}
		c := ix.rows[historyRow{"", k, ""}]
		if c.Kind != core.ChangeOfSetting || r.Get(u.state, k) == r.Get(u.freshSettings(), k) {
			continue
		}
		row := -1
		for _, want := range []string{r.Label, r.Group} {
			for _, e := range b.entries {
				if want != "" && e.label == want && row < 0 {
					row = e.row
				}
			}
		}
		if row < 0 {
			continue
		}
		if out == nil {
			out = map[int]core.SettingsChange{}
		}
		if old, ok := out[row]; !ok || c.At.After(old.At) {
			out[row] = c
		}
	}
	return out
}

func (u *UI) withHistoryNote(w layout.Widget, c core.SettingsChange) layout.Widget {
	note := u.historyNote(c.Key, "mac", c)
	return func(gtx layout.Context) layout.Dimensions {
		if !u.beta(core.BetaConfigure) {
			return w(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(w),
			vspace(4),
			layout.Rigid(note),
		)
	}
}

func (u *UI) spaceHistoryNote(p *spacePage, v spacesettings.Value, keys []string, id string) layout.Widget {
	var side core.ChangeSide
	switch v.Source {
	case spacesettings.Team:
		side = core.SideTeam
	case spacesettings.You:
		side = core.SideYou
	case spacesettings.ThisMac:
		side = core.SideMac
	}
	if u.inProposal || p.d.isDraft() || isProposedSpace(p.sp.ID) || side == "" {
		return nil
	}
	c, ok := u.lastChange(p.sp.ID, side, keys...)
	if !ok {
		return nil
	}
	return u.historyNote(id, string(p.sp.ID), c)
}

func (u *UI) filterChip(gtx layout.Context, c *widget.Clickable, label, name string, on bool) layout.Dimensions {
	return c.Layout(gtx, labelledBox(label, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(on).Add(gtx.Ops)
		r := gtx.Dp(10)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				held := u.held(c, label)
				switch {
				case on:
					fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, r)
					u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Accent, r)
				default:
					if held || c.Hovered() {
						fillRoundRect(gtx, gtx.Constraints.Min, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, true), r)
					}
					u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.BorderLight, r)
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if on {
					ink = theme.Text
				}
				return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, name).Layout)
			},
		)
	}))
}
