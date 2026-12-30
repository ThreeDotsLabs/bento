package settingsview

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type pageUI interface {
	ThingView(gtx layout.Context, t Thing) layout.Dimensions
	TableHead(gtx layout.Context, cols []Col) layout.Dimensions
	TableRowView(gtx layout.Context, cols []Col, r TableRow) layout.Dimensions
	HeroView(gtx layout.Context, h Hero) layout.Dimensions
	NoticeView(gtx layout.Context, n kit.Notice) layout.Dimensions
	FoldRowView(gtx layout.Context, c *widget.Clickable, open bool, r LookRow) layout.Dimensions
	Label(f font.Font, size unit.Sp, c color.NRGBA, s string) material.LabelStyle
	Area(id string, w layout.Widget) layout.Widget
	NoteColour(text string, c kit.Colour) layout.Widget
	rowCheckbox(id string, b *widget.Bool, label string) layout.Widget
	rowRadio(id string, g *kit.RadioGroup, key, label string) layout.Widget
	checkedField(id, label string, ed *widget.Editor, placeholder string) layout.Widget
	problemLine(id string) layout.Widget
	lookRow(gtx layout.Context, r LookRow) layout.Dimensions
	PressRowView(gtx layout.Context, r PressRow) layout.Dimensions
	lookHeading(id, title string, right layout.Widget) layout.Widget
	stressedHeading(id, title string, right layout.Widget) layout.Widget
	ledHeading(id, title, lead string, right layout.Widget) layout.Widget
}

func (u *SettingsView) lookRow(gtx layout.Context, r LookRow) layout.Dimensions {
	return u.LookRowView(gtx, r)
}

func (u *SettingsView) rowCheckbox(id string, b *widget.Bool, label string) layout.Widget {
	return u.Checkbox(id, b, label)
}

func (u *SettingsView) rowRadio(id string, g *kit.RadioGroup, key, label string) layout.Widget {
	return u.Radio(id, g, key, label)
}

type PageRows struct {
	u           pageUI
	Page        uiview.SettingsPage
	rows        []pageRow
	sections    []pageSection
	Entries     []SettingEntry
	in          string
	well, wells int
	next        unit.Dp
}

type pageRow struct {
	top   unit.Dp
	w     layout.Widget
	well  int
	look  *LookRow
	close closeKind
}

type closeKind uint8

const (
	notClose closeKind = iota
	closeFact
	closeTable
)

func hairOver(before, now closeKind) bool { return now != closeFact || now != before }

const closeEnd unit.Dp = 6

func closeRow(now closeKind, first, last bool, w layout.Widget) layout.Widget {
	if now != closeFact || !first && !last {
		return w
	}
	return func(gtx layout.Context) layout.Dimensions {
		in := layout.Inset{}
		if first {
			in.Top = closeEnd
		}
		if last {
			in.Bottom = closeEnd
		}
		return in.Layout(gtx, w)
	}
}

type pageSection struct {
	id, title string
	row       int
}

type SettingEntry struct {
	page        uiview.SettingsPage
	section     string
	id          string
	Label, hint string
	Row         int
	Heading     bool
	then        func(*SettingsState)
	inFold      bool
	space       core.ID
	spaceAs     string
	tab         uiview.SpaceTab
	Setting     string
	value       string
	says        string
	source      spacesettings.Source
}

func (e *SettingEntry) Then(f func()) { e.then = func(*SettingsState) { f() } }

func (e *SettingEntry) InFold(open func()) {
	e.Then(open)
	e.inFold = true
}

func (e SettingEntry) Key() string {
	if e.space != "" {
		return e.spaceAs + ":" + e.Setting
	}
	if e.id != "" {
		return e.id
	}
	return e.section + "#" + e.Label
}

func (u *SettingsView) NewRows(p uiview.SettingsPage) *PageRows { return &PageRows{u: u, Page: p} }

func (b *PageRows) Widget(top unit.Dp, w layout.Widget) {
	b.rows = append(b.rows, pageRow{top: top, w: w})
}

func (b *PageRows) Group(id, title string, right layout.Widget) {
	b.group(id, title, right, b.u.lookHeading)
}

func (b *PageRows) StressedGroup(id, title string, right layout.Widget) {
	b.group(id, title, right, b.u.stressedHeading)
}

func (b *PageRows) GroupWithLead(id, title, lead string, right layout.Widget) {
	b.group(id, title, right, func(id, title string, right layout.Widget) layout.Widget {
		return b.u.ledHeading(id, title, lead, right)
	})
	b.Entries[len(b.Entries)-1].hint = oswords.Say(lead)
}

func (b *PageRows) Place(id string) {
	b.sections = append(b.sections, pageSection{id: id, row: len(b.rows)})
}

func (b *PageRows) Foot(id, text string) {
	b.InGroup(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Top: lookRowPadY, Bottom: lookRowPadY, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, b.u.Area(id, b.u.NoteColour(text, theme.TextDim)))
	})
}

const sectionGap unit.Dp = 28

func (b *PageRows) group(id, title string, right layout.Widget, heading func(id, title string, right layout.Widget) layout.Widget) {
	top := sectionGap
	if len(b.rows) == 0 {
		top = 0
	}
	b.in = id
	b.sections = append(b.sections, pageSection{id: id, title: title, row: len(b.rows)})
	b.well = 0
	if title != "" {
		b.Widget(top, heading("settings-section:"+id, title, right))
		b.Entry("", title)
		b.Entries[len(b.Entries)-1].Heading = true
		top = 0
	}
	b.wells++
	b.well = b.wells
	b.next = top
}

func (b *PageRows) Row(r LookRow, help string) {
	b.InGroup(func(gtx layout.Context) layout.Dimensions { return b.u.lookRow(gtx, r) })
	b.rows[len(b.rows)-1].look = &r
	if r.Fact {
		b.rows[len(b.rows)-1].close = closeFact
	}
	label := r.Label
	if r.Named != "" {
		label = r.Named
	}
	b.found(r.ID, label, strings.TrimSpace(r.Says+" "+strings.TrimSpace(r.Line+" "+help)))
}

func (b *PageRows) Thing(t Thing, named, help string) {
	b.InGroup(func(gtx layout.Context) layout.Dimensions { return b.u.ThingView(gtx, t) })
	b.found(t.ID, kit.CmpOr(named, t.Name), strings.TrimSpace(strings.Join([]string{t.Beside, t.State, t.Line, help}, " ")))
}

func (b *PageRows) Table(cols []Col, rows []TableRow, help string) {
	add := func(w layout.Widget) {
		b.InGroup(w)
		b.rows[len(b.rows)-1].close = closeTable
	}
	add(func(gtx layout.Context) layout.Dimensions { return b.u.TableHead(gtx, cols) })
	for _, r := range rows {
		add(func(gtx layout.Context) layout.Dimensions { return b.u.TableRowView(gtx, cols, r) })
		b.found(kit.CmpOr(r.Find, r.ID), kit.CmpOr(r.Named, r.Cells[0]), strings.TrimSpace(strings.Join(r.Cells[1:], " ")+" "+r.Line+" "+help))
	}
}

func (b *PageRows) Hero(h Hero) {
	b.wells++
	b.well = b.wells
	b.InGroup(func(gtx layout.Context) layout.Dimensions { return b.u.HeroView(gtx, h) })
	b.wells++
	b.well = b.wells
}

const noticeGap unit.Dp = 12

func (b *PageRows) Notice(n kit.Notice) {
	top := noticeGap
	if len(b.rows) == 0 {
		top = 0
	}
	b.OnPage(top, func(gtx layout.Context) layout.Dimensions { return b.u.NoticeView(gtx, n) })
	b.found(n.ID, n.Title, strings.TrimSpace(n.Text+" "+n.Raw))
	b.next = noticeGap
}

func (b *PageRows) Fold(c *widget.Clickable, open bool, id, name, says, help string) {
	r := LookRow{ID: id, Label: name}
	if says != "" {
		r.Control = b.u.Area(id+":says", b.u.NoteColour(says, theme.TextDim))
	}
	b.InGroup(func(gtx layout.Context) layout.Dimensions { return b.u.FoldRowView(gtx, c, open, r) })
	b.found("press-row:"+id, name, strings.TrimSpace(says+" "+help))
}

func (b *PageRows) Press(r PressRow, help string) {
	b.InGroup(func(gtx layout.Context) layout.Dimensions { return b.u.PressRowView(gtx, r) })
	label := r.Name
	if r.Named != "" {
		label = r.Named
	}
	b.found("press-row:"+r.ID, label, strings.TrimSpace(r.Words+" "+strings.Join(r.Tail, " ")+" "+help))
}

func (b *PageRows) Len() int { return len(b.rows) }

func (u *SettingsView) ShowPageRow(p uiview.SettingsPage, row int) {
	l := u.Settings.pageList(p)
	switch {
	case row < l.Position.First:
		l.Position.First, l.Position.Offset = row, 0
	case l.Position.Count > 0 && row >= l.Position.First+l.Position.Count-1:
		l.Position.First, l.Position.Offset = max(0, row-l.Position.Count+2), 0
	}
}

func (b *PageRows) InGroup(w layout.Widget) {
	b.rows = append(b.rows, pageRow{top: b.next, w: w, well: b.well})
	b.next = 0
}

func (b *PageRows) OnPage(top unit.Dp, w layout.Widget) {
	b.Widget(top, w)
	b.wells++
	b.well = b.wells
	b.next = 8
}

func (b *PageRows) Entry(id, label string) { b.found(id, label, "") }

func (b *PageRows) Found(id, label, hint string) { b.found(id, label, hint) }

func (b *PageRows) Gap(top unit.Dp) { b.next = top }

func (b *PageRows) found(id, label, hint string) {
	b.Entries = append(b.Entries, SettingEntry{page: b.Page, section: b.in, id: id, Label: label, hint: oswords.Say(hint), Row: len(b.rows) - 1})
}

func (b *PageRows) Section(id, title string) {
	top := unit.Dp(20)
	if len(b.rows) == 0 {
		top = 0
	}
	b.in = id
	b.well = 0
	b.sections = append(b.sections, pageSection{id: id, title: title, row: len(b.rows)})
	l := b.u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title)
	l.MaxLines = 0
	b.Widget(top, b.u.Area("settings-section:"+id, l.Layout))
	b.Entry("", title)
	b.Entries[len(b.Entries)-1].Heading = true
}

func (b *PageRows) sub(title string) {
	b.Widget(12, b.u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, title).Layout)
	b.Entry("", title)
}

func (b *PageRows) lead(text string) {
	b.Widget(10, b.u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)
	b.Entry("", text)
}

func (b *PageRows) check(id string, v *widget.Bool, label string) {
	b.Widget(6, b.u.rowCheckbox(id, v, label))
	b.Entry(id, label)
}

func (b *PageRows) radio(id string, g *kit.RadioGroup, key, label string) {
	b.Widget(4, b.u.rowRadio(id, g, key, label))
	b.Entry(id, label)
}

func (b *PageRows) field(id, label string, ed *widget.Editor, placeholder string) {
	b.Widget(12, b.u.checkedField(id, label, ed, placeholder))
	b.Entry(id, label)
}

func (b *PageRows) problem(id string) {
	b.Widget(0, b.u.problemLine(id))
}

func (b *PageRows) Note(text string) { b.noteIn(0, text) }

func (b *PageRows) Hint(text string) { b.noteIn(UnderLabel, text) }

func (b *PageRows) aside(text string) {
	b.Widget(8, b.u.NoteColour(text, theme.TextDim))
}

const UnderLabel = unit.Dp(36)

func (b *PageRows) noteIn(left unit.Dp, text string) {
	b.Widget(4, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: left}.Layout(gtx, b.u.NoteColour(text, theme.TextDim))
	})
	if n := len(b.Entries); n > 0 && b.Entries[n-1].section == b.in {
		e := &b.Entries[n-1]
		if e.hint != "" {
			e.hint += " "
		}
		e.hint += text
	}
}

func (b *PageRows) sectionRow(id string) (int, bool) {
	for _, s := range b.sections {
		if s.id == id {
			return s.row, true
		}
	}
	return 0, false
}

type settingsJump struct {
	pending bool
	page    uiview.SettingsPage
	section string
	entry   string
	again   bool
}

type landing struct {
	page uiview.SettingsPage
	row  int
	mark uiview.LiveRow
}

func (u *SettingsView) DropLanding(p uiview.SettingsPage) {
	if u.Settings.landed.page == p {
		u.Settings.landed = landing{}
	}
}

const landingLead = 4

func (u *SettingsView) ScrollPageTop(p uiview.SettingsPage) {
	u.Settings.pageList(p).Position = layout.Position{}
}

func (s *SettingsState) pageList(p uiview.SettingsPage) *widget.List {
	if s.lists == nil {
		s.lists = map[uiview.SettingsPage]*widget.List{}
	}
	l, ok := s.lists[p]
	if !ok {
		l = &widget.List{}
		l.Axis = layout.Vertical
		s.lists[p] = l
	}
	return l
}

func (u *SettingsView) LayoutRows(gtx layout.Context, b *PageRows) layout.Dimensions {
	s := &u.Settings
	l := s.pageList(b.Page)
	if j := &s.jump; j.pending && j.page == b.Page {
		j.pending = false
		first, mark, found := 0, 0, false
		if row, ok := b.sectionRow(j.section); ok {
			first, mark, found = row, row, true
		}
		for _, e := range b.Entries {
			if j.entry == "" || e.Key() != j.entry {
				continue
			}
			top, _ := b.sectionRow(e.section)
			first, mark, found = max(top, e.Row-landingLead), e.Row, true
			if e.inFold && !j.again {
				j.pending, j.again = true, true
			}
			break
		}
		if found {
			l.Position = layout.Position{BeforeEnd: true, First: first}
			s.landed = landing{page: b.Page, row: mark, mark: uiview.LiveRow{Lit: true}}
		}
	}
	marked := -1
	alpha := float32(0)
	if s.landed.page == b.Page && s.landed.mark.Lit {
		alpha = u.AgeLit(gtx, &s.landed.mark, true, uiview.CardLiveMode(u.ReduceMotion()))
		if s.landed.mark.Lit {
			marked = s.landed.row
		}
	}
	if s.landed.page == b.Page && s.Find.holdsMark() {
		marked, alpha = s.landed.row, 1
	}
	marks := u.AppProposalMarks(b)
	card, _ := u.ShownProposal()
	if pv := &u.Settings.Win.Proposal; pv.LandApp != "" {
		for i, it := range marks {
			if it.Param(core.ChangeParamKey) == pv.LandApp {
				l.Position = layout.Position{BeforeEnd: true, First: max(0, i-2)}
				pv.LandApp = ""
			}
		}
	}
	rows := make([]int, 0, len(b.rows))
	wells := make([]int, 0, len(b.rows))
	for i := range b.rows {
		if _, ok := marks[i]; ok || !u.Settings.Win.Proposal.Only || card.ID == "" {
			rows = append(rows, i)
			wells = append(wells, b.rows[i].well)
		}
	}
	defer u.scrollEdge(gtx, &l.List, pageWall)
	return u.PageList(gtx, l, len(rows), func(gtx layout.Context, k int) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X - gtx.Dp(pageGutter)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		i := rows[k]
		r := b.rows[i]
		w := r.w
		if it, ok := marks[i]; ok {
			if r.look != nil {
				look := *r.look
				w = func(gtx layout.Context) layout.Dimensions { return u.proposalLookRow(gtx, card, it, look) }
			} else {
				w = func(gtx layout.Context) layout.Dimensions { return u.AppProposalRow(gtx, card, it, r.w) }
			}
		}
		part := wellOf(wells, k)
		end := unit.Dp(0)
		if k == len(rows)-1 {
			end = pageEnd
		}
		return layout.Inset{Top: r.top, Bottom: end}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			at := func(k int) closeKind {
				if k < 0 || k >= len(rows) || wells[k] != wells[min(max(0, k), len(rows)-1)] {
					return notClose
				}
				return b.rows[rows[k]].close
			}
			first, last := part == wellFirst || part == wellAlone, part == wellLast || part == wellAlone
			w = closeRow(r.close, first || at(k-1) != r.close, last || at(k+1) != r.close, w)
			haired := first || hairOver(at(k-1), r.close)
			row := func(gtx layout.Context) layout.Dimensions {
				if i != marked {
					return inWell(gtx, part, haired, w)
				}
				return u.landedRow(gtx, part, w, alpha)
			}
			if s.landed.page == b.Page && i == s.landed.row {
				return u.TabRegion(gtx, landedRegion, row)
			}
			return row(gtx)
		})
	})
}

func (u *SettingsView) proposalLookRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r LookRow) layout.Dimensions {
	ch, _ := core.SettingChangeOf(it)
	_, yours := uiview.ValueYours(it)
	lines := u.ProposalRowLines(gtx, card, it, ch, false)
	r.Word = func(gtx layout.Context) layout.Dimensions { return u.proposalWord(gtx, ch, yours) }
	r.Caution = r.Caution || ch.Looser()
	r.LineW = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
	return u.Area("proposal-row:"+ch.Key, func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, r) })(gtx)
}

const (
	landedPadX unit.Dp = 6
	landedPadY unit.Dp = 4
)

func (u *SettingsView) landedRow(gtx layout.Context, part wellPart, w layout.Widget, alpha float32) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := InWell(gtx, part, w)
	call := m.Stop()
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	semantic.LabelOp("settings:landed").Add(gtx.Ops)
	call.Add(gtx.Ops)
	area.Pop()
	ink := kit.RingInk()
	ink.A = uint8(float32(ink.A) * alpha)
	at := image.Rectangle{Max: dims.Size}
	if part == notInWell {
		at.Min = image.Pt(-gtx.Dp(landedPadX), -gtx.Dp(landedPadY))
		at.Max.X += gtx.Dp(landedPadX)
		if on, _ := gtx.Values[kit.PictureKey].(bool); !on {
			m := op.Record(gtx.Ops)
			defer func() { op.Defer(gtx.Ops, m.Stop()) }()
		}
	}
	ring := clip.Rect(at).Push(gtx.Ops)
	semantic.LabelOp("settings:landed-ring").Add(gtx.Ops)
	ring.Pop()
	u.Strokes.Band(gtx, at, gtx.Dp(8), max(1, gtx.Dp(kit.RingWidth)), ink)
	return dims
}
