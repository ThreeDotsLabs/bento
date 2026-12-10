package ui

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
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

const confirmSheetTop = asksheet.SheetTop

const confirmSheetWidth unit.Dp = 560

func (d *dialogState) sheetConfirm() bool {
	return d.kind == uiview.DialogConfirm && !d.confirm.Native || d.kind == uiview.DialogSandboxMove
}

func (d *dialogState) sheetSpec() uiview.ConfirmSpec {
	if d.kind == uiview.DialogSandboxMove {
		return d.move.Sheet()
	}
	c := d.confirm
	if c.Reword != nil {
		words := c.Reword(d.tickedOn())
		c.Rows = slices.Clone(c.Rows)
		for i := range c.Rows {
			if w, ok := words[c.Rows[i].Id]; ok {
				c.Rows[i].Name, c.Rows[i].What = w.Name, w.What
			}
		}
	}
	return c.Picked(d.choice)
}

func (u *UI) updateConfirmChoice(gtx layout.Context, d *dialogState) bool {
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

func (d *dialogState) confirmRed(c uiview.ConfirmSpec) bool {
	if !c.Warns() {
		return false
	}
	for _, r := range c.Rows {
		if r.Tick {
			_, loses := d.confirmTicked(c)
			return loses
		}
	}
	return true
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
	return cmp.Or(c.Count(n), c.Action), n > 0
}

func (d *dialogState) confirmTicks(c uiview.ConfirmSpec) {
	n := 0
	for _, r := range c.Rows {
		if r.Tick {
			n++
		}
	}
	if len(d.ticks) == n {
		return
	}
	d.ticks = make([]widget.Bool, n)
	i := 0
	for _, r := range c.Rows {
		if r.Tick {
			d.ticks[i].Value = r.On
			i++
		}
	}
}

func (u *UI) confirmRowStops(d *dialogState, targets []event.Tag) []event.Tag {
	if d.kind != uiview.DialogConfirm || d.confirm.Native || d.confirm.OtherBeside {
		return targets
	}
	ticks := make([]event.Tag, 0, len(d.ticks)+1)
	c := d.sheetSpec()
	tick := 0
	for _, r := range c.Rows {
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
		if !r.Left && r.Link != "" && r.LinkDo != nil {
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
	a := asksheet.Ask{ID: id, Title: c.Title, Fact: c.Message, Caution: c.Widens}
	if len(d.choices) != len(c.Choices) {
		d.choices = make([]widget.Clickable, len(c.Choices))
	}
	var choices []asksheet.Row
	for i, ch := range c.Choices {
		choices = append(choices, asksheet.Row{ID: "choice:" + ch.Id, Value: ch.Name, Sub: ch.What, SubCaution: ch.Warn,
			Radio: asksheet.Check{Click: &d.choices[i], On: i == d.choice}})
	}
	if c.ChoicesAfter == "" {
		a.Rows = append(a.Rows, choices...)
	}
	rows := append(listRows(c.List), c.Rows...)
	if c.Quoted != "" {
		rows = append(rows, uiview.ConfirmRow{Id: "quote", Kind: "Task", Name: c.Quoted, Prose: true})
	}
	if c.Branch {
		branch := uiview.ConfirmRow{Id: "branch", Kind: "Branch", Name: c.BranchName, What: "delete it too"}
		if c.BranchName == "" {
			branch = uiview.ConfirmRow{Id: "branch", Kind: "Branches", Name: "of the ticked worktrees", Prose: true, What: "delete them too"}
		}
		rows = append(rows, branch)
	}
	tick := 0
	for i := range rows {
		r := rows[i]
		if r.Left {
			if r.Tick {
				tick++
			}
			continue
		}
		row := asksheet.Row{ID: r.Id, Kind: r.Kind, KindLost: r.Lost, Value: r.Name, Mono: !r.Prose, Sub: r.What, Caution: r.Warn}
		if r.Lost {
			u.AddDangerID(id + ":row:" + r.Id + ":kind")
		}
		switch {
		case r.Tick && r.Greyed != "":
			row.Faint, row.Sub, row.TickGreyed = true, r.Greyed, r.Greyed
			tick++
		case r.Tick:
			if tick < len(d.ticks) {
				row.Tick = &d.ticks[tick]
			}
			tick++
		case r.Greyed != "":
			row.Faint, row.Sub = true, r.Greyed
		case r.Id == "branch" && c.Branch:
			row.Tick = &d.deleteBranch
			row.Option = true
			row.Aside, row.Sub = r.What, ""
			if r.Id == "branch" {
				row.Sub = c.BranchUnder
			}
		}
		if len(r.Lines) > 0 {
			row.Field = u.confirmLines(id+":row:"+r.Id, r)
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
		a.Rows = append(a.Rows, asksheet.Row{ID: "time:" + t.Id, Value: t.Name, Sub: t.What, SubCaution: t.Warn,
			Radio: asksheet.Check{Click: &d.times[i], On: i == d.time}})
	}
	return a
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
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				f, size := sheetValueFont, theme.TextSizeMono
				if r.Prose && !r.LinesMono {
					f, size = theme.FontUIMedium, theme.TextSize
				}
				l := u.Label(f, size, theme.Text, line)
				l.MaxLines = 0
				return u.Area(lid, l.Layout)(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

var sheetValueFont = font.Font{Typeface: theme.FontMono.Typeface, Weight: font.Medium}

func (u *UI) layoutConfirmSheet(gtx layout.Context, d *dialogState) {
	c := d.sheetSpec()
	d.confirmTicks(c)
	win := gtx.Constraints.Max
	w := gtx.Dp(confirmSheetWidth)
	if c.Wide || d.kind == uiview.DialogSandboxMove {
		w = gtx.Dp(asksheet.MaxWidth)
	}
	w = min(w, win.X-gtx.Dp(32))
	top := gtx.Dp(confirmSheetTop)
	room := max(win.Y-top-gtx.Dp(20), gtx.Dp(160))
	a := u.confirmAsk(d, c)
	defer op.Offset(image.Pt((win.X-w)/2, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, room)}
	asksheet.Frame(&u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.Labelled("dialog:"+d.id(), func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, &d.tag)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			m := op.Record(gtx.Ops)
			fg := gtx
			fg.Constraints.Min.Y = 0
			foot := layout.Inset{Top: theme.Pad + theme.PadSmall}.Layout(fg, func(gtx layout.Context) layout.Dimensions { return u.confirmFoot(gtx, d, c) })
			footC := m.Stop()
			rows := gtx
			rows.Constraints.Min.Y = 0
			rows.Constraints.Max.Y = max(gtx.Constraints.Max.Y-foot.Size.Y, gtx.Dp(80))
			d.bodyList.Axis = layout.Vertical
			body := u.MaterialList(rows, &d.bodyList, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				dims, _ := d.sheet.Layout(u.MenusOf(), gtx, &a)
				return dims
			})
			func() {
				defer op.Offset(image.Pt(0, body.Size.Y)).Push(gtx.Ops).Pop()
				footC.Add(gtx.Ops)
			}()
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, body.Size.Y+foot.Size.Y)}
		})(gtx)
	})
}

func (u *UI) confirmFoot(gtx layout.Context, d *dialogState, c uiview.ConfirmSpec) layout.Dimensions {
	if !c.OtherBeside || c.Other == "" {
		return u.confirmButtons(gtx, d, c)
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.confirmButtons(gtx, d, c) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.OtherLine == "" {
				return layout.Dimensions{}
			}
			right := gtx.Metric.PxToDp(d.okWidth + gtx.Dp(8))
			return layout.Inset{Top: 6, Right: right}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, c.OtherLine)
				l.MaxLines = 2
				l.Alignment = text.End
				return u.Area("confirm:other-line", l.Layout)(gtx)
			})
		}),
	)
}

func (u *UI) confirmButtons(gtx layout.Context, d *dialogState, c uiview.ConfirmSpec) layout.Dimensions {
	label, ready := d.confirmAction(c)
	destructive := d.destructive()
	okChord, cancelChord := keymap.Spell("↩"), ""
	if destructive {
		okChord, cancelChord = keymap.Spell("⌘↩"), keymap.Spell("↩")
	}
	kind := kit.ButtonPrimary
	if d.confirmRed(c) {
		kind = kit.ButtonDanger
		u.AddDangerID("btn:ok")
	}
	stack := ready && c.Link == "" && (c.FootLine != "" || d.buttonsWidth > 0 &&
		u.FootWidth(gtx, "confirm") > gtx.Constraints.Max.X-d.buttonsWidth-gtx.Dp(theme.Pad))
	buttons := 0
	measured := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			dims := w(gtx)
			buttons += dims.Size.X
			return dims
		}
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return u.confirmButtonsRow(gtx, d, c, ready, stack, label, okChord, cancelChord, kind, measured)
	}
	defer func() { d.buttonsWidth = buttons }()
	if !stack {
		return row(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.FootKeys(gtx, "confirm") }),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(row),
	)
}

func (u *UI) confirmButtonsRow(gtx layout.Context, d *dialogState, c uiview.ConfirmSpec, ready, stacked bool, label, okChord, cancelChord string, kind kit.ButtonKind, measured func(layout.Widget) layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			why := func(gtx layout.Context) layout.Dimensions {
				none := d.confirmNone(c)
				if stacked && c.FootLine == "" {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
				}
				if ready && c.FootLine != "" {
					return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, c.FootLine)
						l.MaxLines = 2
						return u.Area("confirm:foot-line", l.Layout)(gtx)
					})
				}
				if ready || none == "" {
					return u.FootRoom("confirm")(gtx)
				}
				if c.NoneWaitsForRows && c.Off {
					none = cmp.Or(core.RowsReadFoot(label, rowsRead(c.Rows)), none)
				}
				return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, none)
					l.MaxLines = 2
					return u.Area("confirm:why", l.Layout)(gtx)
				})
			}
			if c.Link == "" {
				return why(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &d.link, "confirm:link", c.Link)
					})
				}),
				layout.Flexed(1, why),
			)
		}),
		layout.Rigid(measured(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, &d.cancel, "btn:cancel", kit.ButtonPlain, kit.ButtonRegular, chordContent(u, "Cancel", cancelChord, kit.ButtonPlain))
			})
		})),
		layout.Rigid(measured(func(gtx layout.Context) layout.Dimensions {
			if !c.OtherBeside || c.Other == "" || !ready {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, &d.other, "btn:other", kit.ButtonPlain, kit.ButtonRegular, chordContent(u, c.Other, "", kit.ButtonPlain))
			})
		})),
		layout.Rigid(measured(func(gtx layout.Context) layout.Dimensions {
			var dims layout.Dimensions
			switch {
			case !ready:
				dims = u.DisabledButton(gtx, "btn:ok", label, d.confirmNone(c))
			case c.Other != "" && !c.OtherBeside:
				dims = u.splitButton(gtx, d, label, okChord, kind, []menus.MenuItem{{Id: "confirm-other", Label: c.Other, Line: c.OtherLine, Action: func() { d.pickOther = true }}})
			default:
				dims = u.ButtonWith(gtx, &d.ok, "btn:ok", kind, kit.ButtonRegular, chordContent(u, label, okChord, kind))
			}
			d.okWidth = dims.Size.X
			return dims
		})),
	)
}

func chordContent(u *UI, label, chord string, kind kit.ButtonKind) func(color.NRGBA) layout.Widget {
	return func(ink color.NRGBA) layout.Widget {
		if chord == "" {
			return u.Label(theme.FontUIMedium, theme.TextSize, ink, label).Layout
		}
		key := theme.TextDim
		if kind != kit.ButtonPlain {
			key = theme.Mix(ink, theme.Accent, 0.3)
			if kind == kit.ButtonDanger {
				key = theme.Mix(ink, theme.Danger, 0.3)
			}
		}
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, ink, label).Layout),
				kit.Hspace(7),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, key, chord).Layout),
			)
		}
	}
}

func (u *UI) splitButton(gtx layout.Context, d *dialogState, label, chord string, kind kit.ButtonKind, items []menus.MenuItem) layout.Dimensions {
	ink := kit.ButtonInk(kind)
	gtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	ld := kit.ButtonInset(kit.ButtonRegular).Layout(gtx, chordContent(u, label, chord, kind)(ink))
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
	if kind == kit.ButtonPrimary {
		u.PrimaryIDs = append(u.PrimaryIDs, "btn:ok")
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
