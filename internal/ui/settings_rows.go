package ui

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type pageRows struct {
	u        *UI
	page     settingsPage
	rows     []pageRow
	sections []pageSection
	entries  []settingEntry
	in       string
}

type pageRow struct {
	top unit.Dp
	w   layout.Widget
}

type pageSection struct {
	id, title string
	row       int
}

type settingEntry struct {
	page        settingsPage
	section     string
	id          string
	label, hint string
	row         int
	heading     bool
	then        func(*settingsState)
	space       core.ID
	spaceAs     string
	tab         spaceTab
	setting     string
	value       string
	source      spacesettings.Source
}

func (e settingEntry) key() string {
	if e.space != "" {
		return e.spaceAs + ":" + e.setting
	}
	if e.id != "" {
		return e.id
	}
	return e.section + "#" + e.label
}

func (u *UI) newRows(p settingsPage) *pageRows { return &pageRows{u: u, page: p} }

func (b *pageRows) widget(top unit.Dp, w layout.Widget) {
	b.rows = append(b.rows, pageRow{top: top, w: w})
}

func (b *pageRows) entry(id, label string) { b.found(id, label, "") }

func (b *pageRows) found(id, label, hint string) {
	b.entries = append(b.entries, settingEntry{page: b.page, section: b.in, id: id, label: label, hint: hint, row: len(b.rows) - 1})
}

func (b *pageRows) section(id, title string) {
	top := unit.Dp(20)
	if len(b.rows) == 0 {
		top = 0
	}
	b.in = id
	b.sections = append(b.sections, pageSection{id: id, title: title, row: len(b.rows)})
	l := b.u.label(theme.FontUIBold, theme.TextSize, theme.Text, title)
	l.MaxLines = 0
	b.widget(top, b.u.area("settings-section:"+id, l.Layout))
	b.entry("", title)
	b.entries[len(b.entries)-1].heading = true
}

func (b *pageRows) sub(title string) {
	b.widget(12, b.u.label(theme.FontUIMedium, theme.TextSize, theme.Text, title).Layout)
	b.entry("", title)
}

func (b *pageRows) lead(text string) {
	b.widget(10, b.u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)
	b.entry("", text)
}

func (b *pageRows) check(id string, v *widget.Bool, label string) {
	b.widget(6, b.u.checkbox(id, v, label))
	b.entry(id, label)
}

func (b *pageRows) radio(id string, e *widget.Enum, key, label string) {
	b.widget(4, b.u.radio(id, e, key, label))
	b.entry(id, label)
}

func (b *pageRows) field(id, label string, ed *widget.Editor, placeholder string) {
	b.widget(12, b.u.checkedField(id, label, ed, placeholder))
	b.entry(id, label)
}

func (b *pageRows) problem(id string) {
	b.widget(0, b.u.problemLine(id))
}

func (b *pageRows) note(text string) { b.noteIn(0, text) }

func (b *pageRows) hint(text string) { b.noteIn(underLabel, text) }

func (b *pageRows) aside(text string) {
	b.widget(8, b.u.noteColour(text, theme.TextDim))
}

const underLabel = unit.Dp(36)

func (b *pageRows) noteIn(left unit.Dp, text string) {
	b.widget(4, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: left}.Layout(gtx, b.u.noteColour(text, theme.TextDim))
	})
	if n := len(b.entries); n > 0 && b.entries[n-1].section == b.in {
		e := &b.entries[n-1]
		if e.hint != "" {
			e.hint += " "
		}
		e.hint += text
	}
}

func (b *pageRows) sectionRow(id string) (int, bool) {
	for _, s := range b.sections {
		if s.id == id {
			return s.row, true
		}
	}
	return 0, false
}

type settingsJump struct {
	pending bool
	page    settingsPage
	section string
	entry   string
}

type landing struct {
	page settingsPage
	row  int
	mark liveRow
}

const landingLead = 4

func (s *settingsState) pageList(p settingsPage) *widget.List {
	if s.lists == nil {
		s.lists = map[settingsPage]*widget.List{}
	}
	l, ok := s.lists[p]
	if !ok {
		l = &widget.List{}
		l.Axis = layout.Vertical
		s.lists[p] = l
	}
	return l
}

func (u *UI) layoutRows(gtx layout.Context, b *pageRows) layout.Dimensions {
	s := &u.settings
	l := s.pageList(b.page)
	if j := &s.jump; j.pending && j.page == b.page {
		j.pending = false
		first, mark, found := 0, 0, false
		if row, ok := b.sectionRow(j.section); ok {
			first, mark, found = row, row, true
		}
		for _, e := range b.entries {
			if j.entry == "" || e.key() != j.entry {
				continue
			}
			top, _ := b.sectionRow(e.section)
			first, mark, found = max(top, e.row-landingLead), e.row, true
			break
		}
		if found {
			l.Position = layout.Position{BeforeEnd: true, First: first}
			s.landed = landing{page: b.page, row: mark, mark: liveRow{lit: true}}
		}
	}
	marked := -1
	alpha := float32(0)
	if s.landed.page == b.page && s.landed.mark.lit {
		alpha = u.ageLit(gtx, &s.landed.mark, true, cardLiveMode(u))
		if s.landed.mark.lit {
			marked = s.landed.row
		}
	}
	marks := u.appProposalMarks(b)
	card, _ := u.shownProposal()
	if pv := &u.settings.win.proposal; pv.landApp != "" {
		for i, it := range marks {
			if it.Param(core.ChangeParamKey) == pv.landApp {
				l.Position = layout.Position{BeforeEnd: true, First: max(0, i-2)}
				pv.landApp = ""
			}
		}
	}
	notes := u.appHistoryNotes(b)
	rows := make([]int, 0, len(b.rows))
	for i := range b.rows {
		if _, ok := marks[i]; ok || !u.settings.win.proposal.only || card.ID == "" {
			rows = append(rows, i)
		}
	}
	return u.materialList(gtx, l, len(rows), func(gtx layout.Context, k int) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X - gtx.Dp(12)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		i := rows[k]
		r := b.rows[i]
		w := r.w
		if c, ok := notes[i]; ok {
			w = u.withHistoryNote(w, c)
		}
		if it, ok := marks[i]; ok {
			w = func(gtx layout.Context) layout.Dimensions { return u.appProposalRow(gtx, card, it, r.w) }
		}
		return layout.Inset{Top: r.top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if i != marked {
				return w(gtx)
			}
			return u.landedRow(gtx, w, alpha)
		})
	})
}

func (u *UI) landedRow(gtx layout.Context, w layout.Widget, alpha float32) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	pad := gtx.Dp(6)
	c := theme.Accent
	c.A = uint8(0xff * alpha)
	u.strokes.rrect(gtx, image.Rect(-pad, -gtx.Dp(2), dims.Size.X, dims.Size.Y+gtx.Dp(2)), gtx.Dp(theme.Radius), float32(gtx.Dp(2)), c)
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp("settings:landed").Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims
}
