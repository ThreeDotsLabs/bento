package settingsview

import (
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type spaceWidgets struct {
	clicks         map[string]*widget.Clickable
	hovers         map[string]*gesture.Hover
	bools          map[string]*widget.Bool
	eds            map[string]*widget.Editor
	tracks         map[string][]widget.Clickable
	trackIDs       map[string][]string
	menus          map[string]*menus.Menu
	Open           map[string]bool
	lists          map[uiview.SpaceTab]*widget.List
	Seeded         map[sandbox.Option]string
	Hash           map[core.ID]string
	image          imagePageState
	tools          toolsState
	others         otherSpacesState
	repoDone       map[string]repoDone
	repoAddingNow  map[string]repoDone
	repoAddFailed  map[string]string
	repoNotesShown map[core.ID]bool
	pinned         int
	pressedPreset  *widget.Clickable
}

type repoDone struct {
	finding   repocheck.Finding
	dismissed bool
	repo      string
	prev      core.Sandbox
}

func (w *spaceWidgets) Hover(id string) *gesture.Hover {
	if w.hovers == nil {
		w.hovers = map[string]*gesture.Hover{}
	}
	h := w.hovers[id]
	if h == nil {
		h = &gesture.Hover{}
		w.hovers[id] = h
	}
	return h
}

func (w *spaceWidgets) Click(id string) *widget.Clickable {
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

func (w *spaceWidgets) List(t uiview.SpaceTab) *widget.List {
	if w.lists == nil {
		w.lists = map[uiview.SpaceTab]*widget.List{}
	}
	l := w.lists[t]
	if l == nil {
		l = &widget.List{}
		l.Axis = layout.Vertical
		w.lists[t] = l
	}
	return l
}

func (w *spaceWidgets) Toggle(gtx layout.Context, id string) bool {
	if w.Open == nil {
		w.Open = map[string]bool{}
	}
	if w.Click(id).Clicked(gtx) {
		w.Open[id] = !w.Open[id]
	}
	return w.Open[id]
}

type spaceUI interface {
	LookRowView(gtx layout.Context, r LookRow) layout.Dimensions
	TableHead(gtx layout.Context, cols []Col) layout.Dimensions
	TableRowView(gtx layout.Context, cols []Col, r TableRow) layout.Dimensions
	Label(f font.Font, size unit.Sp, c color.NRGBA, s string) material.LabelStyle
	Area(id string, w layout.Widget) layout.Widget
	NoteColour(text string, c kit.Colour) layout.Widget
	spaceRowView(gtx layout.Context, p *SpacePage, r uiview.SetRow) layout.Dimensions
	lookHeading(id, title string, right layout.Widget) layout.Widget
}

type SpacePage struct {
	u           spaceUI
	D           SettingsDialog
	Sp          core.Space
	S           *spacesettings.Space
	Items       []uiview.SpaceItem
	well, wells int
	remEnvs     []string
	pin         *pinnedFoot
	look        bool
}

type pinnedFoot struct {
	item int
	asksheet.Foot
}

func (u *SettingsView) NewSpacePage(d SettingsDialog, sp core.Space) *SpacePage {
	return &SpacePage{u: u, D: d, Sp: sp, S: u.SpaceSettingsOf(sp), remEnvs: spaceRemEnvNames(u.State(), sp)}
}

func spaceRemEnvNames(s *core.State, sp core.Space) []string {
	var out []string
	add := func(id core.ID) {
		if h, ok := s.RemEnv(id); ok && !slices.Contains(out, h.Name) {
			out = append(out, h.Name)
		}
	}
	for _, wt := range sp.Worktrees {
		if wt.RemEnv != "" {
			add(wt.RemEnv)
		}
	}
	if sp.NewWorktreesOn != "" {
		add(sp.NewWorktreesOn)
	}
	return out
}

func (p *SpacePage) remEnvNote(keys []string) string {
	if len(p.remEnvs) == 0 || p.D == nil || !strings.HasPrefix(keys[0], "sandbox.") {
		return ""
	}
	f := p.D.Sandbox()
	if f == nil {
		return ""
	}
	return remEnvNoteFor(p.remEnvs, f.Sb, keys)
}

func remEnvNoteFor(remEnvs []string, sb core.Sandbox, keys []string) string {
	var said []string
	for _, k := range keys {
		for _, n := range sandbox.RemEnvNotes(k, sb) {
			if len(said) > 0 {
				n = strings.ToUpper(n[:1]) + n[1:]
			}
			said = append(said, n)
		}
	}
	if len(remEnvs) == 0 || len(said) == 0 {
		return ""
	}
	return "On " + joinAnd(remEnvs) + " " + strings.Join(said, " ")
}

func (p *SpacePage) Add(top unit.Dp, w layout.Widget, keys ...string) {
	p.Items = append(p.Items, uiview.SpaceItem{Keys: keys, Top: top, W: w})
	if p.well != 0 {
		p.NewGroup()
	}
}

func (p *SpacePage) Heading(id, title, sub string) { p.HeadingWith(id, title, nil) }

func (p *SpacePage) HeadingWith(id, title string, right layout.Widget) {
	top := sectionGap
	if len(p.Items) == 0 {
		top = 0
	}
	p.Add(top, p.u.lookHeading("space-section:"+id, title, right))
	p.NewGroup()
}

func (p *SpacePage) NewGroup() {
	p.wells++
	p.well = p.wells
}

func (p *SpacePage) Text(id, s string) {
	p.Add(8, p.u.Area(id, p.u.NoteColour(s, theme.TextDim)))
}

func (p *SpacePage) Row(r uiview.SetRow) {
	keys := append([]string{r.Key}, r.Keys...)
	if note := p.remEnvNote(keys); note != "" {
		r.Help = strings.TrimSpace(r.Help + " " + note)
	}
	if p.well == 0 {
		p.NewGroup()
	}
	p.InGroup(func(gtx layout.Context) layout.Dimensions { return p.u.spaceRowView(gtx, p, r) }, keys...)
}

func (p *SpacePage) InGroup(w layout.Widget, keys ...string) {
	p.Items = append(p.Items, uiview.SpaceItem{Keys: keys, W: w, Well: p.well})
}

func (p *SpacePage) Fact(r LookRow, keys ...string) {
	r.Fact = true
	if p.well == 0 {
		p.NewGroup()
	}
	p.InGroup(func(gtx layout.Context) layout.Dimensions { return p.u.LookRowView(gtx, r) }, keys...)
	p.Items[len(p.Items)-1].Close = uint8(closeFact)
}

func (p *SpacePage) Table(cols []Col, rows []TableRow, keys ...string) {
	if p.well == 0 {
		p.NewGroup()
	}
	add := func(w layout.Widget, keys ...string) {
		p.InGroup(w, keys...)
		p.Items[len(p.Items)-1].Close = uint8(closeTable)
	}
	add(func(gtx layout.Context) layout.Dimensions { return p.u.TableHead(gtx, cols) }, keys...)
	for _, r := range rows {
		add(func(gtx layout.Context) layout.Dimensions { return p.u.TableRowView(gtx, cols, r) })
	}
}

func (u *SettingsView) spaceRowView(gtx layout.Context, p *SpacePage, r uiview.SetRow) layout.Dimensions {
	return u.SetRowView(gtx, p, r)
}

func (u *SettingsView) SetRowView(gtx layout.Context, p *SpacePage, r uiview.SetRow) layout.Dimensions {
	id := r.Id
	if id == "" {
		id = r.Key
	}
	v, known := p.S.Value(r.Key)
	if !known {
		if row, ok := spacesettings.Find(r.Key); ok {
			v = spacesettings.Value{Key: r.Key, Row: row, Text: row.Default}
		}
	}
	var items []core.ApprovalItem
	card, changed := u.ShownProposal()
	changed = changed && !r.ProposalAbove
	if changed {
		items = u.ProposalChangesAt(card, p.Sp.ID, append([]string{r.Key}, r.Keys...))
		changed = len(items) > 0
	}
	row := LookRow{ID: id, Label: r.Label, Control: r.Control, Line: r.Help, LineW: r.LineW, Caution: r.Caution, Grey: r.Grey, More: r.More, Indent: r.Indent}
	if r.GreyW != nil {
		row.Grey, row.LineW = kit.CmpOr(r.Grey, " "), r.GreyW
	}
	switch {
	case changed:
		var yoursKey, proposedKey string
		var yoursCh, proposedCh core.SettingChange
		var lines []layout.FlexChild
		for _, it := range items {
			ch, _ := core.SettingChangeOf(it)
			if _, y := uiview.ValueYours(it); y && yoursKey == "" {
				yoursKey, yoursCh = ch.Key, ch
			} else if !y && proposedKey == "" {
				proposedKey, proposedCh = ch.Key, ch
			}
			if ch.Looser() {
				row.Caution = true
			}
			if len(items) > 1 {
				lines = append(lines, layout.Rigid(u.Area("proposal-part:"+ch.Key, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, ch.Label).Layout)))
			}
			lines = append(lines, u.ProposalRowLines(gtx, card, it, ch, false)...)
		}
		if r.KeepLine && r.LineW != nil && r.GreyW == nil {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, r.LineW)
			}))
		}
		row.Word = func(gtx layout.Context) layout.Dimensions {
			switch {
			case yoursKey == "":
				return u.proposalWord(gtx, proposedCh, false)
			case proposedKey == "":
				return u.proposalWord(gtx, yoursCh, true)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.proposalWord(gtx, proposedCh, false) }),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.proposalWord(gtx, yoursCh, true) }),
			)
		}
		if r.GreyW != nil && row.Control == nil {
			row.Control = r.GreyW
		}
		row.LineW = nil
		if len(lines) > 0 {
			row.LineW = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}
		}
		return u.Area("proposal-row:"+kit.CmpOr(proposedKey, yoursKey), func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, row)
		})(gtx)
	case r.Tag != nil:
		row.Word = r.Tag
	case !r.NoTag && r.Key != "" && v.Source != spacesettings.Default:
		row.Word = func(gtx layout.Context) layout.Dimensions { return u.spaceWord(gtx, p, v, id, r.Keys) }
	}
	return u.LookRowView(gtx, row)
}

func (u *SettingsView) spaceWord(gtx layout.Context, p *SpacePage, v spacesettings.Value, id string, more []string) layout.Dimensions {
	word := v.Source.Pill()
	return u.sourceWord(gtx, "word:"+string(p.Sp.ID)+":"+id, "setting-tag:"+id+":"+sourceID(v.Source), word, func() []menus.MenuItem {
		return u.spaceWordItems(p, v, id, more)
	})
}

func (u *SettingsView) spaceWordItems(p *SpacePage, v spacesettings.Value, id string, more []string) []menus.MenuItem {
	sp := p.Sp
	team := p.D.SaveFor().Project
	head := map[spacesettings.Source]string{
		spacesettings.Team:    "The team's, in " + spacefile.SharedName,
		spacesettings.You:     "Yours, in " + spacefile.LocalName,
		spacesettings.ThisMac: "Kept by bento on this Mac, in no file",
	}[v.Source]
	side := map[spacesettings.Source]core.ChangeSide{spacesettings.Team: core.SideTeam, spacesettings.You: core.SideYou, spacesettings.ThisMac: core.SideMac}[v.Source]
	var last core.SettingsChange
	var hasLast bool
	if !p.D.IsDraft() && !uiview.IsProposedSpace(sp.ID) {
		last, hasLast = u.lastChange(sp.ID, side, append([]string{v.Key}, more...)...)
	}
	items := []menus.MenuItem{menuHead("word-head:"+id, head)}
	if hasLast {
		items[0].Line = HistoryNoteWords(last, u.Now())
	}
	writes := !strings.Contains(v.Key, "*") && !u.InProposal()
	remove := func(fromTeam bool) func() {
		return func() {
			u.Sink().Push(core.RemoveSpaceSetting{SpaceID: sp.ID, Key: v.Key, Team: fromTeam})
			u.ForgetSpaceRead(sp.ID)
		}
	}
	bentos := v.Row.ValueLabel(v.Row.Default)
	switch {
	case !writes:
	case v.Source == spacesettings.You && v.Team != "":
		line := "back to the team's: " + v.Row.ValueLabel(v.Team)
		if spacefile.SameValue(v.Team, v.Text) {
			line = "same as the team's: " + v.Row.ValueLabel(v.Team)
		}
		items = append(items, menus.MenuItem{Id: "btn:remove-mine:" + id, Label: "Remove Mine", Line: line, Action: remove(false)})
	case v.Source == spacesettings.You:
		items = append(items, menus.MenuItem{Id: "btn:remove-mine:" + id, Label: "Remove Mine", Line: "back to bento's: " + bentos, Action: remove(false)})
	case v.Source == spacesettings.Team && team:
		items = append(items, menus.MenuItem{Id: "btn:reset-team:" + id, Label: "Reset to Default", Line: "bento's: " + bentos + " · for the team", Action: remove(true)})
	case v.Source == spacesettings.Team:
		items = append(items, menus.MenuItem{Id: "btn:reset-team:" + id, Label: "Reset to Default", Line: "Change for The team to reset the team's", Disabled: true})
	}
	items = append(items, menus.Separator())
	if hasLast {
		items = append(items, menus.MenuItem{Id: "btn:history-note:" + id, Label: "Show in History", Action: func() { u.OpenSettingsHistory(string(sp.ID), last.ID) }})
	}
	if sp.Path != "" && !p.D.IsDraft() && v.Source != spacesettings.ThisMac {
		layer := spacefile.Mine
		if v.Source == spacesettings.Team {
			layer = spacefile.Project
		}
		path := filepath.Join(sp.Path, layer.Rel())
		items = append(items, menus.MenuItem{Id: "btn:open-file:" + id, Label: "Open " + filepath.Base(path), Action: func() { u.OpenInBento(path, 0) }})
	}
	if items[len(items)-1].Label == "" {
		items = items[:len(items)-1]
	}
	return items
}

func (u *SettingsView) layoutSpacePage(gtx layout.Context, p *SpacePage) layout.Dimensions {
	w := &u.Settings.Win
	l := w.Sp.List(p.D.SpaceTab())
	if j := &w.Jump; j.Pending && j.Space == p.Sp.ID && j.Tab == p.D.SpaceTab() {
		j.Pending = false
		if i := uiview.ItemOf(p.Items, j.Key); i >= 0 {
			first := max(i-1, 0)
			if u.InProposal() {
				first = i
			}
			l.Position = layout.Position{BeforeEnd: true, First: first}
			w.landed = spaceLanding{space: p.Sp.ID, key: j.Key, mark: uiview.LiveRow{Lit: true}, fit: true}
		}
	}
	marked := -1
	alpha := float32(0)
	if w.landed.space == p.Sp.ID && w.landed.mark.Lit {
		alpha = u.AgeLit(gtx, &w.landed.mark, true, uiview.CardLiveMode(u.ReduceMotion()))
		if w.landed.mark.Lit {
			marked = uiview.ItemOf(p.Items, w.landed.key)
		}
	}
	if w.landed.space == p.Sp.ID && u.Settings.Find.holdsMark() {
		marked, alpha = uiview.ItemOf(p.Items, w.landed.key), 1
	}
	landedAt := -1
	if w.landed.space == p.Sp.ID {
		landedAt = uiview.ItemOf(p.Items, w.landed.key)
	}
	wells := make([]int, len(p.Items))
	for i, it := range p.Items {
		wells[i] = it.Well
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &w.Sp.pinned, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			l.Position.Offset += int(e.Scroll.Y)
			l.Position.BeforeEnd = true
		}
	}
	heights, tops := make([]int, len(p.Items)), make([]int, len(p.Items))
	dims := u.Area("settings:page-list", func(gtx layout.Context) layout.Dimensions {
		return u.PageList(gtx, l, len(p.Items), func(gtx layout.Context, i int) layout.Dimensions {
			d := u.spacePageRow(gtx, p, i, wells, marked, landedAt, alpha, &tops[i])
			heights[i] = d.Size.Y
			return d
		})
	})(gtx)
	if w.landed.fit && w.landed.space == p.Sp.ID {
		u.fitLanded(gtx, l, heights, landedAt, dims.Size.Y)
	}
	pinFoot(gtx, p.pin, &l.Position, heights, tops, dims.Size, &w.Sp.pinned)
	u.scrollEdge(gtx, &l.List, pageWall)
	return dims
}

func pinFoot(gtx layout.Context, pin *pinnedFoot, pos *layout.Position, heights, tops []int, view image.Point, tag event.Tag) {
	if pin == nil || pin.item < pos.First || pin.item >= pos.First+pos.Count {
		return
	}
	top := -pos.Offset
	for i := pos.First; i < pin.item; i++ {
		top += heights[i]
	}
	top += tops[pin.item]
	y := top + pin.At.Y
	if y+pin.H > view.Y {
		y = max(view.Y-pin.H, top)
	}
	defer clip.Rect{Max: view}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(pin.At.X, y)).Push(gtx.Ops).Pop()
	defer clip.Rect(pin.Ground).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
	pin.Call.Add(gtx.Ops)
}

func (u *SettingsView) fitLanded(gtx layout.Context, l *widget.List, heights []int, at, page int) {
	w := &u.Settings.Win
	p := &l.Position
	if at < p.First {
		w.landed.fit = false
		return
	}
	if at >= p.First+p.Count {
		*p = layout.Position{BeforeEnd: true, First: p.First + 1}
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	bottom := -p.Offset
	for i := p.First; i <= at; i++ {
		bottom += heights[i]
	}
	if bottom <= page || p.First >= at || heights[at] > page {
		w.landed.fit = false
		return
	}
	*p = layout.Position{BeforeEnd: true, First: p.First + 1}
	gtx.Execute(op.InvalidateCmd{})
}

func (u *SettingsView) spacePageRow(gtx layout.Context, p *SpacePage, i int, wells []int, marked, landedAt int, alpha float32, topPx *int) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X - gtx.Dp(pageGutter)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	it := p.Items[i]
	part := wellOf(wells, i)
	top := it.Top
	if part == wellFirst || part == wellAlone {
		if i > 0 && wells[i-1] == 0 {
			top = max(top, 0)
		} else if i > 0 {
			top = max(top, 12)
		}
	}
	if topPx != nil {
		*topPx = gtx.Dp(top)
	}
	end := unit.Dp(0)
	if i == len(p.Items)-1 {
		end = pageEnd
	}
	return layout.Inset{Top: top, Bottom: end}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		first, last := part == wellFirst || part == wellAlone, part == wellLast || part == wellAlone
		at := func(i int) closeKind {
			if i < 0 || i >= len(p.Items) {
				return notClose
			}
			return closeKind(p.Items[i].Close)
		}
		now := closeKind(it.Close)
		w := closeRow(now, first || at(i-1) != now, last || at(i+1) != now, it.W)
		haired := first || hairOver(at(i-1), now)
		row := func(gtx layout.Context) layout.Dimensions { return inWell(gtx, part, haired, w) }
		if i == marked {
			row = func(gtx layout.Context) layout.Dimensions { return u.landedRow(gtx, part, w, alpha) }
		}
		if i == landedAt {
			return u.TabRegion(gtx, landedRegion, row)
		}
		return row(gtx)
	})
}

func (p *SpacePage) PageKeys() []string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.Keys...)
	}
	return out
}

func (u *SettingsView) winTip(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, w)
	if t.Showing(gtx.Now) && text != "" {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
		l.MaxLines = 0
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipBelow, 340, l.Layout)
	}
	return dims
}

func (u *SettingsView) segRow(gtx layout.Context, id string, labels, ids, tips []string, on int, grey bool, pick func(i int)) layout.Dimensions {
	w := &u.Settings.Win.Sp
	btns := make([]*widget.Clickable, len(labels))
	for i := range labels {
		btns[i] = w.Click(id + ":" + ids[i])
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

func (u *SettingsView) segmentedTipsWin(gtx layout.Context, id string, btns []*widget.Clickable, labels, ids, tips []string, on int) layout.Dimensions {
	look := uiview.SegRegular
	segH := u.SegHeight(gtx, look)
	children := make([]layout.FlexChild, len(btns))
	for i := range btns {
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			seg := func(gtx layout.Context) layout.Dimensions {
				return u.Segment(gtx, look, segH, id, btns, labels, ids, i, on)
			}
			if i < len(tips) && tips[i] != "" {
				return u.winTip(gtx, id+":"+ids[i], tips[i], seg)
			}
			return seg(gtx)
		})
	}
	return u.SegTrackOf(gtx, look, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *SettingsView) checkRow(gtx layout.Context, id string, on bool, words string, grey bool, set func(bool)) layout.Dimensions {
	w := &u.Settings.Win.Sp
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
	return u.Checkbox(id, b, words)(gtx)
}

func (u *SettingsView) DimMono(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, s)
		l.MaxLines = 2
		return l.Layout(gtx)
	}
}

func (u *SettingsView) PlainValue(s string, dim bool) layout.Widget {
	ink := theme.Text
	if dim {
		ink = theme.TextDim
	}
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, ink, s)
		l.MaxLines = 2
		return l.Layout(gtx)
	}
}

func (u *SettingsView) foldLink(gtx layout.Context, id, closed string, open bool) layout.Dimensions {
	text := closed + " ▸"
	if open {
		text = "Hide ▾"
	}
	return u.Link(gtx, u.Settings.Win.Sp.Click(id), id, text)
}

func (u *SettingsView) rowBox(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.Border, theme.Popup, w)
	}
}

func rebuiltPage(t uiview.SpaceTab) bool {
	switch t {
	case uiview.SpaceTabSandbox, uiview.SpaceTabAgent, uiview.SpaceTabOverview, uiview.SpaceTabWorktrees, uiview.SpaceTabScripts, uiview.SpaceTabImage:
		return true
	}
	return false
}

func (u *SettingsView) BuildSpacePage(gtx layout.Context, d SettingsDialog, sp core.Space) *SpacePage {
	p := u.NewSpacePage(d, sp)
	switch {
	case uiview.IsProposedSpace(sp.ID):
		u.NewSpaceProposalItems(gtx, p)
	case d.SpaceTab() == uiview.SpaceTabSandbox:
		u.SandboxPage(gtx, p)
	case d.SpaceTab() == uiview.SpaceTabAgent:
		u.AgentPage(gtx, p)
	case d.SpaceTab() == uiview.SpaceTabOverview:
		u.overviewPage(gtx, p)
	case d.SpaceTab() == uiview.SpaceTabWorktrees:
		u.spaceWorktreesPage(gtx, p)
	case d.SpaceTab() == uiview.SpaceTabScripts:
		u.scriptsPage(gtx, p)
	case d.SpaceTab() == uiview.SpaceTabImage:
		u.ImagePage(gtx, p)
	}
	u.ProposalSpacePage(p)
	return p
}

func (u *SettingsView) refreshSpaceForms(gtx layout.Context, d SettingsDialog, sp core.Space) {
	w := &u.Settings.Win.Sp
	s := u.SpaceSettingsOf(sp)
	if w.Hash == nil {
		w.Hash = map[core.ID]string{}
	}
	was, seen := w.Hash[sp.ID]
	now := s.File.Hash
	if seen && was == now {
		return
	}
	w.Hash[sp.ID] = now
	if !seen || u.spaceFormsChanged(d) || d.Sandbox().Confirm != nil || u.TypingInSettings(gtx) {
		return
	}
	tab, team := d.SpaceTab(), d.SaveFor().Project
	u.LoadSpaceForms(d, sp)
	d.SetSpaceTab(tab)
	d.SaveFor().Project = team
	FollowSaveForOf(d)
	w.Seeded = nil
}
