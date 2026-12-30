package settingsview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func controls(ws ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return flowOnLine(gtx, 8, 6, ws...)
	}
}

func flowMiddle(gtx layout.Context, gap, rowGap unit.Dp, ws ...layout.Widget) layout.Dimensions {
	return flowLines(gtx, gap, rowGap, 0, ws)
}

func flowOnLine(gtx layout.Context, gap, rowGap unit.Dp, ws ...layout.Widget) layout.Dimensions {
	return flowLines(gtx, gap, rowGap, gtx.Dp(LookLine), ws)
}

func flowLines(gtx layout.Context, gap, rowGap unit.Dp, minLine int, ws []layout.Widget) layout.Dimensions {
	g := gtx
	g.Constraints.Min = image.Point{}
	type item struct {
		call op.CallOp
		size image.Point
	}
	items := make([]item, 0, len(ws))
	for _, w := range ws {
		if w == nil {
			continue
		}
		m := op.Record(gtx.Ops)
		d := w(g)
		items = append(items, item{m.Stop(), d.Size})
	}
	maxW, gx, gy := gtx.Constraints.Max.X, gtx.Dp(gap), gtx.Dp(rowGap)
	y, width := 0, 0
	for start := 0; start < len(items); {
		end, x, h := start, 0, minLine
		for end < len(items) && (end == start || x+gx+items[end].size.X <= maxW) {
			if end > start {
				x += gx
			}
			x += items[end].size.X
			h = max(h, items[end].size.Y)
			end++
		}
		x = 0
		for _, it := range items[start:end] {
			st := op.Offset(image.Pt(x, y+(h-it.size.Y)/2)).Push(gtx.Ops)
			it.call.Add(gtx.Ops)
			st.Pop()
			x += it.size.X + gx
		}
		width = max(width, x-gx)
		y += h + gy
		start = end
	}
	if len(items) > 0 {
		y -= gy
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

func (u *SettingsView) smallButton(c *widget.Clickable, id, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.rowButton(gtx, c, id, label)
	}
}

func (u *SettingsView) rowButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, kit.ButtonPlain, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		return onRowLine(u.ButtonLabel(kit.ButtonRegular, label)(ink))
	})
}

func onLine(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := w(gtx)
		call := m.Stop()
		over := dims.Size.Y - gtx.Dp(LookLine)
		if over <= 0 {
			call.Add(gtx.Ops)
			return dims
		}
		defer op.Offset(image.Pt(0, -over/2)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		dims.Size.Y -= over
		return dims
	}
}

func onRowLine(word layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		in := kit.ButtonInset(kit.ButtonRegular)
		m := op.Record(gtx.Ops)
		dims := word(gtx)
		call := m.Stop()
		over := max(gtx.Dp(LookLine)-gtx.Dp(in.Top)-gtx.Dp(in.Bottom)-dims.Size.Y, 0)
		defer op.Offset(image.Pt(0, over)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		dims.Size.Y += over
		return dims
	}
}

func (u *SettingsView) rowButtonLabel(label string, ink color.NRGBA) layout.Widget {
	return u.Label(theme.FontUIMedium, kit.ControlSmall.Words(), ink, label).Layout
}

func (u *SettingsView) disabledRowButton(gtx layout.Context, id, label string) layout.Dimensions {
	return u.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, u.DisabledButtonFace, func(gtx layout.Context) layout.Dimensions {
			return kit.ButtonInset(kit.ButtonRegular).Layout(gtx, onRowLine(u.ButtonLabel(kit.ButtonRegular, label)(theme.TextFaint)))
		})
	})(gtx)
}

func rowButtonWord(word layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return inMiddle(gtx, gtx.Dp(LookLine)-2*gtx.Dp(kit.ButtonSmallPadY), word)
	}
}

func (u *SettingsView) sizedEditor(id string, ed *widget.Editor, placeholder string, width unit.Dp, holds kit.FieldText) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Constraints.Max.X, gtx.Dp(width))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return u.lookEditor(gtx, id, ed, placeholder, holds)
	}
}

func (u *SettingsView) SizedEditor(id string, ed *widget.Editor, placeholder string, width unit.Dp, holds kit.FieldText) layout.Widget {
	return u.sizedEditor(id, ed, placeholder, width, holds)
}

func (u *SettingsView) unitAfter(w layout.Widget, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(w),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout),
		)
	}
}

const resultFor = 10 * time.Second

type rowResult struct {
	text string
	at   time.Time
}

func (u *SettingsView) resultText(r rowResult) string {
	if r.text == "" || !u.Now().Before(r.at.Add(resultFor)) {
		return ""
	}
	u.WakeAt(r.at.Add(resultFor))
	return r.text
}

func (u *SettingsView) labelTrack(gtx layout.Context, key string, labels, words []string, on int, pick func(i int)) layout.Dimensions {
	segs := u.Settings.Win.Sp.segs(key, len(words))
	for i := range segs {
		if segs[i].Clicked(gtx) && i != on && gtx.Enabled() {
			pick(i)
			on = i
		}
	}
	return u.LevelTrack(gtx, segs, nil, labels, words, on, kit.ArrowChooses, "", nil)
}

func (u *SettingsView) sharedEditor(id, problemID string, ed *widget.Editor, width unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Constraints.Max.X, gtx.Dp(width))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		border := u.fieldBorder(gtx, problemID, ed)
		if border != theme.Danger && gtx.Source.Focused(ed) {
			border = theme.Accent
		}
		h := gtx.Dp(LookLine)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.FieldFace(gtx, gtx.Constraints.Min, border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						gtx.Constraints.Min.Y = 0
						es := u.Editor(ed, "")
						es.TextSize = theme.TextSize
						es.Color, es.HintColor, es.SelectionColor = theme.Text, theme.TextFaint, theme.TextSelection
						return u.Area(id, u.FieldEditor(es, kit.FieldNumber))(gtx)
					})
				})
			},
		)
	}
}

func InWellAt(gtx layout.Context, wells []int, i int, w layout.Widget) layout.Dimensions {
	return InWell(gtx, wellOf(wells, i), w)
}

func (u *SettingsView) RowButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.rowButton(gtx, c, id, label)
}

func (u *SettingsView) RowPrimaryButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, kit.ButtonPrimary, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		return onRowLine(u.ButtonLabel(kit.ButtonRegular, label)(ink))
	})
}

func (u *SettingsView) RowRemoveButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	u.AddDangerID(id)
	return u.ButtonWith(gtx, c, id, kit.ButtonPlain, kit.ButtonRegular, func(color.NRGBA) layout.Widget {
		return onRowLine(u.ButtonLabel(kit.ButtonRegular, label)(kit.NoticeBadInk()))
	})
}

func (u *SettingsView) RowDangerButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	u.AddDangerID(id)
	return u.ButtonWith(gtx, c, id, kit.ButtonDanger, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
		return rowButtonWord(u.rowButtonLabel(label, ink))
	})
}

func (u *SettingsView) DisabledRowButton(gtx layout.Context, id, label, why string) layout.Dimensions {
	return u.winTip(gtx, id+":why", why, func(gtx layout.Context) layout.Dimensions {
		return u.GreyedStop(gtx, id, func(gtx layout.Context) layout.Dimensions { return u.disabledRowButton(gtx, id, label) })
	})
}
