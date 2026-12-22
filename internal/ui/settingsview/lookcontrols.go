package settingsview

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *SettingsView) Switch(gtx layout.Context, id string, b *widget.Bool) layout.Dimensions {
	w, h := gtx.Dp(30), gtx.Dp(18)
	lineH := max(gtx.Dp(LookLine), h)
	top := (lineH - h) / 2
	r := image.Rect(0, top, w, top+h)
	dims := b.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(b.Value).Add(gtx.Ops)
		track := SwitchOffTrack()
		if b.Value {
			track = theme.Accent
		}
		if !gtx.Enabled() {
			track = theme.Mix(track, theme.Well, 0.5)
		}
		kit.FillRoundRectAt(gtx, r, track, h/2)
		pad := gtx.Dp(2)
		k := h - 2*pad
		x := r.Min.X + pad
		if b.Value {
			x = r.Max.X - pad - k
		}
		knob := theme.Popup
		switch {
		case b.Value:
			knob = switchKnobOn
		case theme.Current() != theme.Light:
			knob = theme.Text
		}
		kit.FillEllipse(gtx, image.Rect(x, top+pad, x+k, top+pad+k), knob)
		return layout.Dimensions{Size: image.Pt(w, lineH), Baseline: top + h - pad}
	}))
	if gtx.Source.Focused(b) {
		u.Ring(gtx, b, r, h/2)
	}
	return dims
}

func SwitchOffTrack() color.NRGBA { return theme.Mix(theme.Popup, theme.Text, 0.2) }

var switchKnobOn = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

func (u *SettingsView) switchOf(gtx layout.Context, id string, on bool, set func(bool)) layout.Dimensions {
	w := &u.Settings.Win.Sp
	if w.bools == nil {
		w.bools = map[string]*widget.Bool{}
	}
	b := w.bools[id]
	if b == nil {
		b = &widget.Bool{}
		w.bools[id] = b
	}
	if b.Update(gtx) && gtx.Enabled() {
		set(b.Value)
	}
	b.Value = on
	return u.Switch(gtx, id, b)
}

func (u *SettingsView) LookTrack(gtx layout.Context, id string, ids, words []string, on int, arrows kit.Arrows, pick func(i int)) layout.Dimensions {
	return u.lookTrackGreyed(gtx, id, ids, words, nil, on, arrows, pick)
}

func (u *SettingsView) lookTrackGreyed(gtx layout.Context, id string, ids, words, whys []string, on int, arrows kit.Arrows, pick func(i int)) layout.Dimensions {
	w := &u.Settings.Win.Sp
	segs := w.segs(id, len(words))
	for i := range segs {
		if segs[i].Clicked(gtx) && i != on && gtx.Enabled() && (i >= len(whys) || whys[i] == "") {
			pick(i)
			on = i
		}
	}
	labels := w.segLabels(id, ids)
	return u.levelTrackIn(gtx, segs, nil, labels, words, on, arrows, "", nil, whys)
}

func (u *SettingsView) LookTrackOrPopUp(gtx layout.Context, id string, ids, words, whys []string, on int, arrows kit.Arrows, pick func(i int)) layout.Dimensions {
	m := op.Record(gtx.Ops)
	g := gtx.Disabled()
	g.Constraints.Min = image.Point{}
	d := u.lookTrackGreyed(g, id, ids, words, whys, on, arrows, func(int) {})
	m.Stop()
	if d.Size.X <= gtx.Constraints.Max.X {
		return u.lookTrackGreyed(gtx, id, ids, words, whys, on, arrows, pick)
	}
	items := make([]popItem, len(ids))
	for i := range ids {
		items[i] = popItem{id: ids[i], words: words[i]}
		if i < len(whys) {
			items[i].why = whys[i]
		}
	}
	return u.choicePopUp(id, items, on, pick)(gtx)
}

func (w *spaceWidgets) segs(id string, n int) []widget.Clickable {
	if w.tracks == nil {
		w.tracks = map[string][]widget.Clickable{}
	}
	s := w.tracks[id]
	if len(s) < n {
		s = append(s, make([]widget.Clickable, n-len(s))...)
		w.tracks[id] = s
	}
	return s[:n]
}

func (w *spaceWidgets) segLabels(id string, ids []string) []string {
	if w.trackIDs == nil {
		w.trackIDs = map[string][]string{}
	}
	l := w.trackIDs[id]
	if len(l) == len(ids) {
		same := true
		for i := range ids {
			if !strings.HasSuffix(l[i], ":"+ids[i]) {
				same = false
				break
			}
		}
		if same {
			return l
		}
	}
	l = make([]string, len(ids))
	for i, s := range ids {
		l[i] = id + ":" + s
	}
	w.trackIDs[id] = l
	return l
}

func (w *spaceWidgets) Menu(id string) *menus.Menu {
	if w.menus == nil {
		w.menus = map[string]*menus.Menu{}
	}
	m := w.menus[id]
	if m == nil {
		m = &menus.Menu{}
		m.Area.Activation = pointer.ButtonPrimary
		m.Area.AbsolutePosition = true
		w.menus[id] = m
	}
	return m
}

func (u *SettingsView) PopUp(gtx layout.Context, id, value, state string, items func() []menus.MenuItem) layout.Dimensions {
	m := u.Settings.Win.Sp.Menu(id)
	m.Corner = lookFieldRadius
	enabled := gtx.Enabled()
	button := func(gtx layout.Context) layout.Dimensions {
		w := kit.LabelledBox(id+":more", func(gtx layout.Context) layout.Dimensions {
			ink := theme.Text
			if !enabled {
				ink = theme.TextFaint
			}
			hover := u.Settings.Win.Sp.Hover(id)
			over := enabled && hover.Update(gtx.Source)
			dims := u.lookFieldIn(gtx, theme.BorderLight, over, enabled && m.Area.Active(), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, ink, value).Layout),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
					}),
				)
			})
			pass := pointer.PassOp{}.Push(gtx.Ops)
			area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
			hover.Add(gtx.Ops)
			area.Pop()
			pass.Pop()
			return dims
		})
		if state != "" {
			w = kit.LabelledBox(id+":is:"+state, w)
		}
		return w(gtx)
	}
	return m.LayoutLazy(u.MenusOf(), gtx, button, func() []menus.MenuItem {
		if !enabled {
			return nil
		}
		return items()
	})
}

const lookFieldRadius unit.Dp = 6

func (u *SettingsView) lookField(gtx layout.Context, border kit.Colour, content layout.Widget) layout.Dimensions {
	return u.lookFieldIn(gtx, border, false, false, content)
}

func (u *SettingsView) lookFieldIn(gtx layout.Context, border kit.Colour, over, held bool, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(LookLine)
	gtx.Constraints.Min = image.Point{}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.PopFace(gtx, gtx.Constraints.Min, over, held)
			u.ControlEdge(gtx, gtx.Constraints.Min, kit.ControlCorner(gtx, gtx.Constraints.Min.Y), border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = h
			return layout.Inset{Left: 9, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return inMiddle(gtx, h, content)
			})
		},
	)
}

func (u *SettingsView) widePopUpFace(gtx layout.Context, border kit.Colour, words string) layout.Dimensions {
	return u.widePopUpFaceIn(gtx, border, words, false, false)
}

func (u *SettingsView) widePopUpFaceIn(gtx layout.Context, border kit.Colour, words string, over, held bool) layout.Dimensions {
	return u.lookFieldIn(gtx, border, over, held, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.Text, words).Layout),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
			}),
		)
	})
}

func (u *SettingsView) Stepper(gtx layout.Context, id string, ed *widget.Editor, placeholder string, step, lo, hi float64, unitWords string) layout.Dimensions {
	w := &u.Settings.Win.Sp
	minus, plus := w.Click(id+":minus"), w.Click(id+":plus")
	cur := func() float64 {
		v, err := strconv.ParseFloat(strings.TrimSpace(kit.CmpOr(ed.Text(), placeholder)), 64)
		if err != nil {
			return lo
		}
		return v
	}
	set := func(v float64) {
		v = min(max(v, lo), hi)
		s := strconv.FormatFloat(v, 'f', -1, 64)
		ed.SetText(s)
		ed.SetCaret(len(s), len(s))
	}
	if minus.Clicked(gtx) {
		set(cur() - step)
	}
	if plus.Clicked(gtx) {
		set(cur() + step)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.stepperBox(gtx, minus, plus, id+":minus", id+":plus", u.stepperField(id, ed, placeholder))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if unitWords == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, unitWords).Layout)
		}),
	)
}

func (u *SettingsView) stepperField(id string, ed *widget.Editor, placeholder string) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		e := u.Editor(ed, placeholder)
		e.TextSize = theme.TextSize
		e.Font = theme.FontUI
		e.Color = theme.Text
		e.HintColor = theme.TextFaint
		ed.Alignment = text.Middle
		gtx.Constraints.Min.X = gtx.Constraints.Max.X - gtx.Dp(8)
		return e.Layout(gtx)
	})
}

const stepValueW unit.Dp = 52

func (u *SettingsView) stepperBox(gtx layout.Context, less, more *widget.Clickable, lessID, moreID string, value layout.Widget) layout.Dimensions {
	h, vw := gtx.Dp(LookLine), gtx.Dp(stepValueW)
	r := kit.ControlCorner(gtx, h)
	size := image.Pt(2*h+vw, h)
	kit.WellFace(gtx, size)
	btn := func(c *widget.Clickable, id string, glyph *widget.Icon, x int, left bool) {
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		defer st.Pop()
		g := gtx
		g.Constraints = layout.Exact(image.Pt(h, h))
		u.RingedInside(g, c, r, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
				if held := u.Held(c, id); c.Hovered() || held {
					rr := clip.RRect{Rect: image.Rectangle{Max: image.Pt(h, h)}}
					if left {
						rr.NW, rr.SW = r, r
					} else {
						rr.NE, rr.SE = r, r
					}
					paint.FillShape(gtx.Ops, kit.PartOver(gtx, held), rr.Op(gtx.Ops))
				}
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, glyph, 14, theme.TextDim)
				})
			}))
		})
	}
	btn(less, lessID, u.Icons().Minus, 0, true)
	btn(more, moreID, u.Icons().Add, h+vw, false)
	st := op.Offset(image.Pt(h, 0)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(vw, h))
	layout.Center.Layout(g, value)
	st.Pop()
	hair := max(gtx.Dp(1), 1)
	kit.FillRectAt(gtx, image.Rect(h, 0, h+hair, h), theme.BorderLight)
	kit.FillRectAt(gtx, image.Rect(h+vw-hair, 0, h+vw, h), theme.BorderLight)
	return layout.Dimensions{Size: size}
}

func (u *SettingsView) sourceWord(gtx layout.Context, menuID, label, word string, items func() []menus.MenuItem) layout.Dimensions {
	m := u.Settings.Win.Sp.Menu(menuID)
	m.Width = 300
	if word == "" {
		return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			tip := "Changed from the default"
			if m.Area.Active() {
				tip = ""
			}
			return u.winTip(gtx, menuID+":tip", tip, kit.LabelledBox(label+":more", kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Undo, 14, theme.TextFaint)
				})
			})))
		}, items)
	}
	return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox(label+":more", kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 2, Right: 2, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, word).Layout),
					kit.Hspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Dropdown, 12, theme.TextFaint)
					}),
				)
			})
		}))(gtx)
	}, items)
}

func menuHead(id, text string) menus.MenuItem {
	return menus.MenuItem{Id: id, Label: text, Disabled: true}
}

func (u *SettingsView) enumTrack(id string, e *widget.Enum, ids, words []string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, v := range ids {
			if e.Value == v {
				on = i
			}
		}
		return u.LookTrack(gtx, id, ids, words, on, kit.ArrowChooses, func(i int) { e.Value = ids[i] })
	}
}

func (u *SettingsView) boolSwitch(id string, b *widget.Bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, id, b) }
}

type popItem struct {
	id, words string
	caution   bool
	why       string
}

func (u *SettingsView) choicePopUp(id string, items []popItem, on int, pick func(i int)) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		value, state := "", ""
		if on >= 0 && on < len(items) {
			value, state = items[on].words, items[on].id
		}
		return u.PopUp(gtx, id, value, state, func() []menus.MenuItem {
			out := make([]menus.MenuItem, len(items))
			for i, it := range items {
				out[i] = menus.MenuItem{Id: id + ":" + it.id, Label: it.words, Radio: true, Ticked: i == on, Caution: it.caution, Disabled: it.why != "", Line: it.why, Action: func() { pick(i) }}
			}
			return out
		})
	}
}

func (u *SettingsView) enumPopUp(id string, e *widget.Enum, items []popItem) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, it := range items {
			if e.Value == it.id {
				on = i
			}
		}
		return u.choicePopUp(id, items, on, func(i int) { e.Value = items[i].id })(gtx)
	}
}

func (u *SettingsView) lookEditor(gtx layout.Context, id string, ed *widget.Editor, placeholder string, mono bool) layout.Dimensions {
	border := u.fieldBorder(gtx, id, ed)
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
					es := u.Editor(ed, placeholder)
					es.Font, es.TextSize = theme.FontUI, theme.TextSize
					if mono {
						es.Font, es.TextSize = theme.FontMono, theme.TextSizeMono
					}
					es.Color, es.HintColor, es.SelectionColor = theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area(id, es.Layout)(gtx)
				})
			})
		},
	)
}

func (u *SettingsView) proposalWord(gtx layout.Context, ch core.SettingChange, yours bool) layout.Dimensions {
	word, head := "proposed", "Proposed by the Concierge"
	if yours {
		word, head = "yours", "Yours, in the proposal"
	}
	return u.sourceWord(gtx, "word:proposal:"+ch.Key, "proposal-tag:"+ch.Key+":"+word, word, func() []menus.MenuItem {
		h := menuHead("proposal-word-head:"+ch.Key, head)
		if why := u.ProposalWhy(ch); why != "" {
			h.Line = why
		}
		return []menus.MenuItem{h, {Id: "btn:ask-about:" + ch.Key, Label: "Ask About This…", Line: "in the Concierge's column", Action: func() { u.ProposalAskAbout(ch) }}}
	})
}
