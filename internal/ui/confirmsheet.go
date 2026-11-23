package ui

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const confirmSheetTop = asksheet.SheetTop

const confirmSheetWidth unit.Dp = 520

func (d *dialogState) sheetConfirm() bool {
	return d.kind == uiview.DialogConfirm && !d.confirm.Native || d.kind == uiview.DialogSandboxMove
}

func (d *dialogState) sheetSpec() uiview.ConfirmSpec {
	if d.kind == uiview.DialogSandboxMove {
		return d.move.Sheet()
	}
	return d.confirm
}

func (d *dialogState) confirmTicked(c uiview.ConfirmSpec) (n int, loses bool) {
	i := 0
	for _, r := range c.Rows {
		if !r.Tick {
			continue
		}
		if i < len(d.ticks) && d.ticks[i].Value {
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

func (d *dialogState) confirmAction(c uiview.ConfirmSpec) (string, bool) {
	if c.Count == nil {
		return c.Action, true
	}
	n, _ := d.confirmTicked(c)
	return c.Count(n), n > 0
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

func (u *UI) confirmAsk(d *dialogState, c uiview.ConfirmSpec) asksheet.Ask {
	id := d.id()
	a := asksheet.Ask{ID: id, Title: c.Title, Fact: c.Message, Caution: c.Widens}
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
		row := asksheet.Row{ID: r.Id, Kind: r.Kind, KindLost: r.Lost, Value: r.Name, Mono: !r.Prose, Sub: r.What}
		if r.Lost {
			u.AddDangerID(id + ":row:" + r.Id + ":kind")
		}
		switch {
		case r.Tick:
			if tick < len(d.ticks) {
				row.Tick = &d.ticks[tick]
			}
			tick++
		case r.Id == "branch" && c.Branch:
			row.Tick = &d.deleteBranch
			row.Aside, row.Sub = r.What, ""
		}
		if len(r.Lines) > 0 {
			row.Field = u.confirmLines(id+":row:"+r.Id, r)
		}
		a.Rows = append(a.Rows, row)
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
				if r.Prose {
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
			foot := u.confirmFoot(fg, d, c)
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
	label, ready := d.confirmAction(c)
	destructive := d.destructive()
	okChord, cancelChord := "↩", ""
	if destructive {
		okChord, cancelChord = keymap.Spell("⌘↩"), "↩"
	}
	kind := kit.ButtonPrimary
	if d.confirmRed(c) {
		kind = kit.ButtonDanger
		u.AddDangerID("btn:ok")
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			if ready || c.None == "" {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, c.None)
				l.MaxLines = 2
				return u.Area("confirm:why", l.Layout)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, &d.cancel, "btn:cancel", kit.ButtonPlain, kit.ButtonRegular, chordContent(u, "Cancel", cancelChord, kit.ButtonPlain))
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case !ready:
				return u.DisabledButton(gtx, "btn:ok", label, c.None)
			case c.Other != "":
				return u.splitButton(gtx, d, label, okChord, kind, []menus.MenuItem{{Id: "confirm-other", Label: c.Other, Line: c.OtherLine, Action: func() { d.pickOther = true }}})
			}
			return u.ButtonWith(gtx, &d.ok, "btn:ok", kind, kit.ButtonRegular, chordContent(u, label, okChord, kind))
		}),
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
	r := kit.ButtonRadius(gtx)
	fill := func(c *widget.Clickable, id string) color.NRGBA {
		held, over := u.Held(c, id), c.Hovered()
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
