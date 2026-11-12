package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type combo struct {
	ed      widget.Editor
	options []string

	open      bool
	typed     bool
	shown     []string
	sel       int
	clicks    []widget.Clickable
	list      widget.List
	toggle    int
	dismiss   int
	set       string
	picked    bool
	invalid   bool
	listWidth unit.Dp
}

func (c *combo) setText(s string) {
	c.set = s
	c.ed.SetText(s)
	c.ed.SetCaret(len(s), len(s))
}

const comboRows = 8

func (c *combo) update(gtx layout.Context) (submit bool) {
	c.picked = false
	if c.open && !gtx.Source.Focused(&c.ed) {
		c.open = false
	}
	listed := c.open && len(c.shown) > 0
	filters := []event.Filter{
		key.Filter{Focus: &c.ed, Name: key.NameDownArrow},
		key.Filter{Focus: &c.ed, Name: key.NameUpArrow},
	}
	if listed {
		filters = append(filters, key.Filter{Focus: &c.ed, Name: key.NameReturn})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		n := len(c.shown)
		switch {
		case e.Name == key.NameDownArrow && !c.open:
			c.show(false)
		case e.Name == key.NameDownArrow && n > 0:
			c.sel = (c.sel + 1) % n
			c.reveal()
		case e.Name == key.NameUpArrow && n > 0:
			c.sel = (c.sel - 1 + n) % n
			c.reveal()
		case e.Name == key.NameReturn:
			c.pick(gtx, c.sel)
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.toggle, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			c.show(false)
			gtx.Execute(key.FocusCmd{Tag: &c.ed})
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.dismiss, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			c.open = false
		}
	}
	for {
		ev, ok := c.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			if c.ed.Text() != c.set {
				c.show(true)
			}
		case widget.SubmitEvent:
			submit = true
		}
	}
	for i := range c.shown {
		if i < len(c.clicks) && c.clicks[i].Clicked(gtx) {
			c.pick(gtx, i)
		}
	}
	c.refresh()
	return submit
}

func (c *combo) show(typed bool) {
	c.open, c.typed, c.sel = true, typed, 0
	c.list.Position = layout.Position{}
	if typed {
		return
	}
	c.refresh()
	for i, o := range c.shown {
		if o == c.ed.Text() {
			c.sel = i
		}
	}
	c.reveal()
}

func (c *combo) pick(gtx layout.Context, i int) {
	if i >= 0 && i < len(c.shown) {
		c.setText(c.shown[i])
		c.picked = true
	}
	c.open, c.typed = false, false
}

func (c *combo) refresh() {
	if !c.open {
		c.shown = nil
		return
	}
	if c.typed {
		c.shown = filterOptions(c.options, c.ed.Text())
	} else {
		c.shown = c.options
	}
	if c.sel >= len(c.shown) {
		c.sel = 0
	}
	for len(c.clicks) < len(c.shown) {
		c.clicks = append(c.clicks, widget.Clickable{})
	}
}

func (c *combo) reveal() {
	p := &c.list.Position
	switch {
	case p.Count == 0:
		p.First, p.Offset = c.sel, 0
	case c.sel < p.First:
		c.list.ScrollTo(c.sel)
	case c.sel >= p.First+p.Count:
		c.list.ScrollTo(c.sel - p.Count + 1)
	}
}

func (c *combo) closeCombo() bool {
	if !c.open {
		return false
	}
	c.open = false
	return true
}

func (u *UI) comboField(id, label string, c *combo, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if label == "" {
			return u.comboBox(id, c, hint)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout),
			vspace(4),
			layout.Rigid(u.comboBox(id, c, hint)),
		)
	}
}

func (u *UI) comboBox(id string, c *combo, hint string) layout.Widget {
	return u.comboBoxSized(id, c, hint, false)
}

func (u *UI) comboSmall(id string, c *combo, hint string) layout.Widget {
	return u.comboBoxSized(id, c, hint, true)
}

func (u *UI) comboBoxSized(id string, c *combo, hint string, small bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		switch {
		case c.invalid:
			border = theme.Danger
		case gtx.Source.Focused(&c.ed):
			border = theme.Accent
		}
		frame, size, chevron := u.inputBox, theme.TextSize, 20
		if small {
			frame = func(gtx layout.Context, border, fill colour, content layout.Widget) layout.Dimensions {
				return u.boxPadded(gtx, border, fill, 2, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 3}.Layout(gtx, content)
				})
			}
			size, chevron = theme.TextSizeSmall, 16
		}
		dims := frame(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.editor(&c.ed, hint)
					es.Font = theme.FontMono
					es.TextSize = size
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.area("field:"+id, es.Layout)(gtx)
				}),
				hspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Dp(unit.Dp(chevron)), gtx.Constraints.Max.Y)
					if small {
						size.Y = gtx.Dp(unit.Dp(chevron))
					}
					if len(c.options) == 0 {
						return layout.Dimensions{Size: size}
					}
					defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
					event.Op(gtx.Ops, &c.toggle)
					pointer.CursorPointer.Add(gtx.Ops)
					gtx.Constraints = layout.Exact(size)
					return labelled("combo-toggle:"+id, func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return smallIcon(gtx, u.icons.dropdown, theme.IconChevron)
						})
					})(gtx)
				}),
			)
		})
		if c.open && len(c.shown) > 0 {
			u.comboList(gtx, id, c, dims.Size)
		}
		return dims
	}
}

func (u *UI) comboList(gtx layout.Context, id string, c *combo, field image.Point) {
	m := op.Record(gtx.Ops)
	far := 1 << 20
	st := clip.Rect{Min: image.Pt(-far, -far), Max: image.Pt(far, far)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.dismiss)
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())

	m = op.Record(gtx.Ops)
	op.Offset(image.Pt(0, field.Y+gtx.Dp(2))).Add(gtx.Ops)
	rowH := gtx.Dp(theme.MenuRowHeight)
	gtx.Constraints.Min = image.Point{}
	width := max(field.X, gtx.Dp(c.listWidth))
	gtx.Constraints.Max = image.Pt(width, min(len(c.shown), comboRows)*rowH+2*gtx.Dp(theme.PadSmall))
	gtx.Constraints.Min.X = width
	u.surface(gtx, 6, u.area("combo:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			c.list.Axis = layout.Vertical
			return layoutList(gtx, &c.list.List, len(c.shown), func(gtx layout.Context, i int) layout.Dimensions {
				o := c.shown[i]
				return u.clickRow(gtx, &c.clicks[i], "combo:"+id+":"+o, i == c.sel, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8}.Layout(gtx, u.label(theme.FontMono, theme.TextSize, theme.Text, o).Layout)
				})
			})
		})
	}))
	op.Defer(gtx.Ops, m.Stop())
}
