package ui

import (
	"cmp"
	"image"
	"image/color"
	"path"
	"slices"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const confirmSheetWidth unit.Dp = 560

func (d *dialogState) sheetConfirm() bool {
	return d.kind == uiview.DialogConfirm && !d.confirm.Native || d.kind == uiview.DialogSandboxMove
}

func (d *dialogState) sheetSpec() uiview.ConfirmSpec {
	if d.kind == uiview.DialogSandboxMove {
		return d.move.Sheet()
	}
	c := d.confirm
	if c.Live != nil {
		c.Rows = c.Live()
	}
	if c.Reword != nil {
		words := c.Reword(d.tickedOn())
		if w, ok := words[uiview.ConfirmMessageRow]; ok {
			c.Message = w.What
		}
		c.Rows = slices.Clone(c.Rows)
		for i := range c.Rows {
			if w, ok := words[c.Rows[i].Id]; ok {
				c.Rows[i].Name, c.Rows[i].What = w.Name, w.What
				if w.Kind != "" {
					c.Rows[i].Kind = w.Kind
				}
				if w.Cells != nil {
					c.Rows[i].Cells = w.Cells
				}
			}
		}
	}
	return c.Picked(d.choice)
}

func (u *UI) updateConfirmChoice(gtx layout.Context, d *dialogState) bool {
	if d.more.Clicked(gtx) {
		d.details = !d.details
	}
	if d.confirm.LinkDo != nil && d.link.Clicked(gtx) {
		do := d.confirm.LinkDo
		u.CloseDialog()
		do()
		return true
	}
	if len(d.times) != len(d.confirm.Times) {
		d.times = make([]widget.Clickable, len(d.confirm.Times))
	}
	for i := range d.times {
		if d.times[i].Clicked(gtx) {
			d.time = i
			if !gtx.Focused(&d.times[i]) {
				gtx.Execute(key.FocusCmd{Tag: &d.tag})
			}
		}
	}
	if t := d.time; t >= 0 && t < len(d.times) {
		if to, moved := radioArrows(gtx, &d.times[t], t, len(d.times)); moved {
			d.time = to
			gtx.Execute(key.FocusCmd{Tag: &d.times[to]})
		}
	}
	u.updateConfirmSegments(gtx, d)
	u.updateConfirmRowLinks(gtx, d)
	n := len(d.confirm.Choices)
	if n == 0 {
		return false
	}
	if len(d.choices) != n {
		d.choices = make([]widget.Clickable, n)
	}
	for i := range d.choices {
		if d.choices[i].Clicked(gtx) {
			d.choice = i
			if !gtx.Focused(&d.choices[i]) {
				gtx.Execute(key.FocusCmd{Tag: &d.tag})
			}
		}
	}
	if c := d.choice; c >= 0 && c < n {
		if to, moved := radioArrows(gtx, &d.choices[c], c, n); moved {
			d.choice = to
			gtx.Execute(key.FocusCmd{Tag: &d.choices[to]})
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &d.tag, Name: key.NameUpArrow}, key.Filter{Focus: &d.tag, Name: key.NameDownArrow})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameUpArrow:
			d.choice = max(d.choice-1, 0)
		case key.NameDownArrow:
			d.choice = min(d.choice+1, n-1)
		}
	}
	return false
}

func radioArrows(gtx layout.Context, tag event.Tag, at, n int) (to int, moved bool) {
	to = at
	for {
		ev, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameUpArrow {
			to = max(to-1, 0)
		} else {
			to = min(to+1, n-1)
		}
	}
	return to, to != at
}

func (d *dialogState) confirmTicked(c uiview.ConfirmSpec) (n int, loses bool) {
	i := 0
	for _, r := range c.Rows {
		if !r.Tick {
			continue
		}
		if i < len(d.ticks) && d.ticks[i].Value && !r.Left && r.Greyed == "" {
			n++
			loses = loses || r.Lost
		}
		i++
	}
	return n, loses
}

type loss uint8

const (
	losesNothing loss = iota
	losesForNow
	losesForGood
)

func (d *dialogState) confirmLoses(c uiview.ConfirmSpec) loss {
	if c.Restores {
		return losesForNow
	}
	if !c.Warns() {
		return losesNothing
	}
	for _, r := range c.Rows {
		if r.Tick {
			if _, loses := d.confirmTicked(c); !loses {
				return losesNothing
			}
			break
		}
	}
	return losesForGood
}

func (d *dialogState) confirmNeeds(c uiview.ConfirmSpec) string {
	i := 0
	for _, r := range c.Rows {
		if !r.Tick {
			continue
		}
		if r.Needed != "" && !r.Left && (i >= len(d.ticks) || !d.ticks[i].Value) {
			return r.Needed
		}
		i++
	}
	return ""
}

func (d *dialogState) confirmNone(c uiview.ConfirmSpec) string {
	if c.Off {
		return c.None
	}
	return cmp.Or(d.confirmNeeds(c), c.None)
}

func (d *dialogState) confirmAction(c uiview.ConfirmSpec) (string, bool) {
	if c.Off || d.confirmNeeds(c) != "" {
		return c.Action, false
	}
	if c.Count == nil {
		return c.Action, true
	}
	n, _ := d.confirmTicked(c)
	if n == 0 {
		return c.Action, false
	}
	return cmp.Or(c.Count(n), c.Action), true
}

func (d *dialogState) confirmTicks(c uiview.ConfirmSpec) {
	n := 0
	for _, r := range c.Rows {
		if r.Tick {
			n++
		}
	}
	fresh := len(d.ticks) != n
	if fresh {
		d.ticks, d.ticksSet = make([]widget.Bool, n), make([]bool, n)
	}
	i := 0
	for _, r := range c.Rows {
		if !r.Tick {
			continue
		}
		if fresh || c.Live != nil && r.On && !d.ticksSet[i] && !d.ticks[i].Value {
			d.ticks[i].Value, d.ticksSet[i] = r.On, r.On
		}
		i++
	}
}

func (u *UI) confirmRowStops(d *dialogState, targets []event.Tag) []event.Tag {
	if d.kind != uiview.DialogConfirm || d.confirm.Native {
		return targets
	}
	if d.confirm.OtherBeside && !slices.ContainsFunc(d.confirm.Rows, func(r uiview.ConfirmRow) bool { return len(r.Names) > 1 }) {
		return targets
	}
	ticks := make([]event.Tag, 0, len(d.ticks)+1)
	c := d.sheetSpec()
	tick, blocked := 0, false
	for _, r := range c.Rows {
		if r.Block != nil && !r.Left && !blocked {
			if blocked = true; r.Block.Do != nil {
				ticks = append(ticks, d.rowLink(r.Id))
			}
			continue
		}
		switch {
		case r.Left:
		case len(r.Segments) > 0:
			if segs := d.segsOf(r.Id, len(r.Segments)); r.Segment >= 0 && r.Segment < len(segs) {
				ticks = append(ticks, &segs[r.Segment])
			}
		case r.Tick && r.Greyed != "":
			ticks = append(ticks, u.GreyedTag(d.id()+":row:"+r.Id+":tick"))
		case r.Tick && tick < len(d.ticks):
			ticks = append(ticks, &d.ticks[tick])
		}
		if r.Tick {
			tick++
		}
		if !r.Left && (r.Link != "" && r.LinkDo != nil || len(r.Names) > 0) {
			ticks = append(ticks, d.rowLink(r.Id))
		}
	}
	out := make([]event.Tag, 0, len(targets)+len(ticks))
	isTick := func(t event.Tag) bool {
		for i := range d.ticks {
			if t == event.Tag(&d.ticks[i]) {
				return true
			}
		}
		return false
	}
	at := 0
	if d.choice >= 0 && d.choice < len(d.choices) && d.choice < len(c.Choices) {
		at = 1
	}
	out = append(out, targets[:min(at, len(targets))]...)
	out = append(out, ticks...)
	for _, t := range targets[min(at, len(targets)):] {
		if t == event.Tag(&d.cancel) && c.Link != "" && c.LinkDo != nil {
			out = append(out, &d.link)
		}
		if !isTick(t) {
			out = append(out, t)
		}
	}
	return out
}

func (u *UI) confirmAsk(d *dialogState, c uiview.ConfirmSpec) asksheet.Ask {
	id := d.id()
	a := asksheet.Ask{ID: id, Title: c.Title, Fact: c.Message, Caution: c.Widens, Cols: c.Cols}
	said := c.Sentences
	if said == nil {
		said = func(s string) string { return s }
	}
	if len(d.choices) != len(c.Choices) {
		d.choices = make([]widget.Clickable, len(c.Choices))
	}
	var choices []asksheet.Row
	for i, ch := range c.Choices {
		choices = append(choices, asksheet.Row{ID: "choice:" + ch.Id, Value: ch.Name, Sub: said(ch.What), SubCaution: ch.Warn,
			Radio: asksheet.Check{Click: &d.choices[i], On: i == d.choice}})
	}
	if c.ChoicesAfter == "" {
		a.Rows = append(a.Rows, choices...)
	}
	rows := append(listRows(c.List), c.Rows...)
	if c.Quoted != "" {
		rows = append(rows, uiview.ConfirmRow{Id: "quote", Kind: "Task", Name: c.Quoted, Prose: true})
	}
	if d.details {
		rows = append(rows, c.Details...)
	}
	if c.Branch {
		branch := uiview.ConfirmRow{Id: "branch", Name: "Delete the branch " + c.BranchName + " too", Prose: true}
		if c.BranchName == "" {
			branch.Name = "Delete their branches too"
		}
		rows = append(rows, branch)
	}
	tick := 0
	group := ""
	under := false
	for i := range rows {
		r := rows[i]
		if r.Block != nil && a.Band == nil && !r.Left {
			a.Band = u.confirmBand(d, id, r)
			group = cmp.Or(r.Group, group)
			continue
		}
		if r.Left {
			if r.Tick {
				tick++
			}
			continue
		}
		row := asksheet.Row{ID: r.Id, Kind: r.Kind, KindLost: r.Lost, KindAccent: r.KindAccent, Value: r.Name, Mono: !r.Prose, Sub: said(r.What), Caution: r.Warn, Cells: r.Cells, Count: r.Count, Undecided: true,
			Head: cmp.Or(r.Group, group), Apart: r.Apart}
		group = ""
		if r.Lost {
			u.AddDangerID(id + ":row:" + r.Id + ":kind")
		}
		switch {
		case r.Stays:
			row.Faint = true
		case r.Tick && r.Greyed != "":
			row.Faint, row.Sub, row.TickGreyed, row.Option = true, said(r.Greyed), said(r.Greyed), r.Option
			if r.WhyAbove {
				row.Sub = ""
			}
			tick++
		case r.Tick:
			if tick < len(d.ticks) {
				row.Tick, row.Option = &d.ticks[tick], r.Option
			}
			tick++
		case r.Greyed != "":
			row.Faint, row.Sub = true, said(r.Greyed)
		case r.Id == "branch" && c.Branch:
			row.Tick = &d.deleteBranch
			row.Option = true
			row.Sub = c.BranchUnder
		}
		if len(r.Lines) > 0 {
			row.Field = u.confirmLines(id+":row:"+r.Id, r)
		}
		if r.Files || r.Commits {
			row.HeadLost, row.Apart = r.Lost, true
			under = true
		} else if under {
			row.Apart, under = true, false
		}
		if len(r.Segments) > 0 {
			row.Field = u.confirmSegments(d, id+":row:"+r.Id, r)
		}
		u.confirmRowReading(d, &row, id+":row:"+r.Id, r)
		a.Rows = append(a.Rows, row)
		if c.ChoicesAfter != "" && r.Id == c.ChoicesAfter {
			a.Rows = append(a.Rows, choices...)
		}
	}
	if len(d.times) != len(c.Times) {
		d.times = make([]widget.Clickable, len(c.Times))
	}
	for i, t := range c.Times {
		a.Rows = append(a.Rows, asksheet.Row{ID: "time:" + t.Id, Value: t.Name, Sub: said(t.What), SubCaution: t.Warn,
			Head:  map[bool]string{true: "When"}[i == 0],
			Radio: asksheet.Check{Click: &d.times[i], On: i == d.time}})
	}
	return a
}

func (u *UI) confirmBand(d *dialogState, id string, r uiview.ConfirmRow) *kit.Notice {
	b := r.Block
	n := kit.Notice{ID: id + ":block:" + r.Id, Kind: kit.NoticeBad, Title: b.Title, Text: b.Text, Raw: b.Raw}
	if b.Action != "" && b.Do != nil {
		n.Actions = u.boxAnswer(asksheet.Button{Click: d.rowLink(r.Id), ID: "btn:confirm-mend", Label: b.Action})
	}
	return &n
}

func listRows(list []uiview.ConfirmRow) []uiview.ConfirmRow {
	var rows []uiview.ConfirmRow
	head := -1
	for _, r := range list {
		switch {
		case r.Head:
			rows = append(rows, uiview.ConfirmRow{Id: r.Id, Kind: r.Name})
			head = len(rows) - 1
		case head >= 0:
			line := r.Name
			if r.What != "" {
				line += " · " + r.What
			}
			rows[head].Lines = append(rows[head].Lines, line)
			rows[head].LineIds = append(rows[head].LineIds, r.Id)
		default:
			rows = append(rows, r)
		}
	}
	return rows
}

func (u *UI) confirmLines(id string, r uiview.ConfirmRow) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(r.Lines))
		for i, line := range r.Lines {
			lid := id + ":" + strconv.Itoa(i)
			if i < len(r.LineIds) && r.LineIds[i] != "" {
				lid = id + ":" + r.LineIds[i]
			}
			if (r.Files || r.Commits) && !strings.HasSuffix(lid, ":more") {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.Area(lid, func(gtx layout.Context) layout.Dimensions {
						if r.Commits {
							return u.commitLine(gtx, line)
						}
						end := ""
						if i < len(r.LineEnds) {
							end = r.LineEnds[i]
						}
						return u.fileLine(gtx, lid, line, end)
					}))
				}))
				continue
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				f, size, ink := sheetValueFont, theme.TextSizeMono, theme.Text
				switch {
				case strings.HasSuffix(lid, ":more"):
					f, size, ink = theme.FontUI, theme.TextSizeNote, theme.TextDim
				case r.Prose && !r.LinesMono:
					f, size = theme.FontUIMedium, theme.TextSize
				}
				l := u.Label(f, size, ink, line)
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				if r.Files {
					return layout.Inset{Left: theme.IconInline + 8, Top: 3}.Layout(gtx, u.Area(lid, l.Layout))
				}
				return u.Area(lid, l.Layout)(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) fileLine(gtx layout.Context, id, p, end string) layout.Dimensions {
	dir, name := path.Split(strings.TrimSuffix(p, "/"))
	if strings.HasSuffix(p, "/") {
		name += "/"
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.FileIcon(id, p, theme.IconInline)),
		kit.Hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if dir == "" {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.TrimSuffix(dir, "/"))
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		}),
		kit.Hspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if end == "" {
				return layout.Dimensions{}
			}
			return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, end).Layout(gtx)
		}),
	)
}

func (u *UI) commitLine(gtx layout.Context, line string) layout.Dimensions {
	hash, subject, ok := strings.Cut(line, " ")
	if !ok {
		hash, subject = "", line
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.Text, subject)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		kit.Hspace(12),
		layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, hash).Layout),
	)
}

var sheetValueFont = font.Font{Typeface: theme.FontMono.Typeface, Weight: font.Medium}

func (u *UI) layoutConfirmSheet(gtx layout.Context, d *dialogState) {
	c := d.sheetSpec()
	d.confirmTicks(c)
	w := confirmSheetWidth
	if c.Wide || d.kind == uiview.DialogSandboxMove {
		w = asksheet.MaxWidth
	}
	a := u.confirmAsk(d, c)
	a.Answers = func(gtx layout.Context) layout.Dimensions { return u.confirmButtons(gtx, d, c) }
	u.layoutBox(gtx, asksheet.Box{ID: "dialog:" + d.id(), Width: w, Place: asksheet.Hung, Tag: &d.tag}, &d.sheet, &a)
}

func (u *UI) confirmButtons(gtx layout.Context, d *dialogState, c uiview.ConfirmSpec) layout.Dimensions {
	label, ready := d.confirmAction(c)
	okChord, cancelChord := keymap.Spell("↩"), keymap.Spell("Esc")
	if d.destructive() {
		okChord, cancelChord = keymap.Spell("⌘↩"), keymap.Spell("↩")
	}
	kind, lost := kit.ButtonPrimary, false
	switch d.confirmLoses(c) {
	case losesForGood:
		kind = kit.ButtonDanger
	case losesForNow:
		kind, lost = kit.ButtonPlain, true
	}
	ok := asksheet.Button{Click: &d.ok, ID: "btn:ok", Label: label, Chord: okChord, Kind: kind, Lost: lost}
	if !ready {
		ok.Off = cmp.Or(d.confirmNone(c), c.Title)
	}
	var left, other layout.Widget
	switch {
	case c.Link != "":
		left = func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, &d.link, "confirm:link", c.Link) }
	case len(c.Details) > 0:
		more := asksheet.Button{Click: &d.more, ID: "btn:confirm-details", Label: "Details"}
		if d.details {
			more.Label = "Hide Details"
		}
		left = u.boxAnswer(more)
	}
	if c.OtherBeside && c.Other != "" && ready {
		other = u.boxAnswer(asksheet.Button{Click: &d.other, ID: "btn:other", Label: c.Other})
	}
	named := u.boxAnswer(ok)
	if ready && c.Other != "" && !c.OtherBeside {
		named = func(gtx layout.Context) layout.Dimensions {
			return u.splitButton(gtx, d, ok, []menus.MenuItem{{Id: "confirm-other", Label: c.Other, Line: c.OtherLine, Action: func() { d.pickOther = true }}})
		}
	}
	return asksheet.FootRow(gtx, left, u.confirmFootWords(d, c, label, ready),
		u.boxAnswer(asksheet.Button{Click: &d.cancel, ID: "btn:cancel", Label: "Cancel", Chord: cancelChord}), other, named)
}

func (u *UI) confirmFootWords(d *dialogState, c uiview.ConfirmSpec, label string, ready bool) layout.Widget {
	id, words := "confirm:foot-line", c.FootLine
	switch {
	case !ready && slices.ContainsFunc(c.Rows, func(r uiview.ConfirmRow) bool { return r.Block != nil && !r.Left }):
		return nil
	case !ready:
		id, words = "confirm:why", d.confirmNone(c)
		if words != "" && c.NoneWaitsForRows && c.Off {
			words = cmp.Or(core.RowsReadFoot(label, rowsRead(c.Rows)), words)
		}
	default:
	}
	if words == "" && c.OtherBeside && c.Other != "" {
		id, words = "confirm:other-line", c.OtherLine
	}
	if words == "" {
		return nil
	}
	return u.Area(id, u.NoteColour(words, theme.TextDim))
}

func (u *UI) splitButton(gtx layout.Context, d *dialogState, b asksheet.Button, items []menus.MenuItem) layout.Dimensions {
	kind := b.Kind
	ink := kit.ButtonInk(kind)
	gtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	ld := kit.ButtonInset(kit.ButtonRegular).Layout(gtx, asksheet.ButtonWords(u.MenusOf(), b)(ink))
	lcall := rec.Stop()
	h := ld.Size.Y
	aw := gtx.Dp(26)
	r := kit.ButtonCorner(gtx, h)
	plainVeil := func(held, over bool) color.NRGBA {
		c := theme.Text
		c.A = 0x0e
		switch {
		case held:
			c.A = 0x22
		case over:
			c.A = 0x18
		}
		return c
	}
	fill := func(c *widget.Clickable, id string) color.NRGBA {
		held, over := u.Held(c, id), c.Hovered()
		if kind == kit.ButtonPlain {
			return plainVeil(held, over)
		}
		if kind == kit.ButtonDanger {
			return kit.StateFill(theme.Danger, theme.DangerHover, theme.DangerPressed, held, over)
		}
		return kit.StateFill(theme.Accent, theme.AccentHover, theme.AccentPressed, held, over)
	}
	paintRRect := func(gtx layout.Context, rr clip.RRect, c color.NRGBA) {
		defer rr.Push(gtx.Ops).Pop()
		paint.ColorOp{Color: c}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
	switch kind {
	case kit.ButtonPrimary:
		u.PrimaryIDs = append(u.PrimaryIDs, "btn:ok")
	case kit.ButtonDanger:
		u.AddDangerID("btn:ok")
	}
	u.Ringed(gtx, &d.ok, r, func(gtx layout.Context) layout.Dimensions {
		return d.ok.Layout(gtx, kit.Labelled("btn:ok", func(gtx layout.Context) layout.Dimensions {
			paintRRect(gtx, clip.RRect{Rect: image.Rect(0, 0, ld.Size.X, h), NW: r, SW: r}, fill(&d.ok, "btn:ok"))
			lcall.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(ld.Size.X, h), Baseline: ld.Baseline}
		}))
	})
	func() {
		defer op.Offset(image.Pt(ld.Size.X, 0)).Push(gtx.Ops).Pop()
		d.okMenu.Area.Activation = pointer.ButtonPrimary
		d.okMenu.Leftward = true
		d.okMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Ringed(gtx, &d.okMore, r, func(gtx layout.Context) layout.Dimensions {
				return d.okMore.Layout(gtx, kit.Labelled("btn:ok-more", func(gtx layout.Context) layout.Dimensions {
					f := fill(&d.okMore, "btn:ok-more")
					if d.okMenu.Area.Active() {
						f = theme.AccentPressed
						if kind == kit.ButtonDanger {
							f = theme.DangerPressed
						}
						if kind == kit.ButtonPlain {
							f = plainVeil(true, false)
						}
					}
					paintRRect(gtx, clip.RRect{Rect: image.Rect(0, 0, aw, h), NE: r, SE: r}, f)
					line := ink
					line.A = 70
					kit.FillRectAt(gtx, image.Rect(0, gtx.Dp(5), max(gtx.Dp(1), 1), h-gtx.Dp(5)), line)
					g := gtx
					g.Constraints = layout.Exact(image.Pt(aw, h))
					layout.Center.Layout(g, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Dropdown, 14, ink)
					})
					return layout.Dimensions{Size: image.Pt(aw, h)}
				}))
			})
		}, items)
	}()
	return layout.Dimensions{Size: image.Pt(ld.Size.X+aw, h), Baseline: ld.Baseline}
}

func rowsRead(rows []uiview.ConfirmRow) []string {
	kinds := map[string]int{}
	for _, r := range rows {
		if !r.Left {
			kinds[r.Kind]++
		}
	}
	var names []string
	for _, r := range rows {
		if !r.Reading || r.Left {
			continue
		}
		name := r.Kind
		if name == "" || kinds[r.Kind] > 1 {
			name = cmp.Or(r.Called, r.Name)
		}
		names = append(names, name)
	}
	return names
}
