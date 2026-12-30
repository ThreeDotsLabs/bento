package kit

import (
	"slices"
	"strings"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
)

type Combo struct {
	Ed      widget.Editor
	Options []string

	Open       bool
	typed      bool
	Shown      []string
	Sel        int
	Clicks     []widget.Clickable
	List       widget.List
	Toggle     int
	Dismiss    int
	ToggleOver gesture.Hover
	Set        string
	Picked     bool
	Invalid    bool
	ListWidth  unit.Dp
	HintWords  bool
	Rows       int
	OfferTyped bool
	Render     func(gtx layout.Context, i int, option string, typed bool) layout.Dimensions
	Tail       string
	Value      string
	Head, Foot string
}

func (c *Combo) Typed() bool { return c.typed }

func (c *Combo) SetText(s string) {
	c.Set = s
	c.Ed.SetText(s)
	c.Ed.SetCaret(len(s), len(s))
}

func (c *Combo) Update(gtx layout.Context) (submit bool) {
	c.Picked = false
	if c.Open && !gtx.Source.Focused(&c.Ed) {
		c.Open = false
	}
	listed := c.Open && len(c.Shown) > 0
	filters := []event.Filter{
		key.Filter{Focus: &c.Ed, Name: key.NameDownArrow},
		key.Filter{Focus: &c.Ed, Name: key.NameUpArrow},
	}
	if listed {
		filters = append(filters, key.Filter{Focus: &c.Ed, Name: key.NameReturn})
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
		n := len(c.Shown)
		switch {
		case e.Name == key.NameDownArrow && !c.Open:
			c.show(false)
		case e.Name == key.NameDownArrow && n > 0:
			c.Sel = (c.Sel + 1) % n
			c.reveal()
		case e.Name == key.NameUpArrow && n > 0:
			c.Sel = (c.Sel - 1 + n) % n
			c.reveal()
		case e.Name == key.NameReturn:
			c.pick(gtx, c.Sel)
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.Toggle, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			c.show(false)
			gtx.Execute(key.FocusCmd{Tag: &c.Ed})
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.Dismiss, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			c.Open = false
		}
	}
	for {
		ev, ok := c.Ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			if c.Ed.Text() != c.Set {
				c.show(true)
			}
		case widget.SubmitEvent:
			submit = true
		}
	}
	for i := range c.Shown {
		if i < len(c.Clicks) && c.Clicks[i].Clicked(gtx) {
			c.pick(gtx, i)
		}
	}
	c.refresh()
	return submit
}

func (c *Combo) show(typed bool) {
	c.Open, c.typed, c.Sel = true, typed, 0
	c.List.Position = layout.Position{}
	if typed {
		return
	}
	c.refresh()
	for i, o := range c.Shown {
		if o == c.Ed.Text() || c.Value != "" && o == c.Value {
			c.Sel = i
		}
	}
	c.reveal()
}

func (c *Combo) pick(gtx layout.Context, i int) {
	if i >= 0 && i < len(c.Shown) {
		c.SetText(c.Shown[i])
		c.Picked = true
	}
	c.Open, c.typed = false, false
}

func (c *Combo) refresh() {
	if !c.Open {
		c.Shown = nil
		return
	}
	if c.typed {
		c.Shown = FilterOptions(c.Options, c.Ed.Text())
		if t := strings.TrimSpace(c.Ed.Text()); c.OfferTyped && t != "" && !slices.Contains(c.Shown, t) {
			c.Shown = append(c.Shown, t)
		}
	} else {
		c.Shown = c.Options
	}
	if c.Sel >= len(c.Shown) {
		c.Sel = 0
	}
	for len(c.Clicks) < len(c.Shown) {
		c.Clicks = append(c.Clicks, widget.Clickable{})
	}
}

func (c *Combo) reveal() {
	p := &c.List.Position
	switch {
	case p.Count == 0:
		p.First, p.Offset = c.Sel, 0
	case c.Sel < p.First:
		c.List.ScrollTo(c.Sel)
	case c.Sel >= p.First+p.Count:
		c.List.ScrollTo(c.Sel - p.Count + 1)
	}
}

func (c *Combo) CloseCombo() bool {
	if !c.Open {
		return false
	}
	c.Open = false
	return true
}
