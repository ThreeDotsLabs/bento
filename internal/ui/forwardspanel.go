package ui

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type forwardsPanel struct {
	pane        core.ID
	fresh       bool
	seen, drawn time.Time
	focused     bool
	sel         int
	keyed       bool
	rows        map[int]*forwardRowWidgets
	field       *forwardField
	another     widget.Clickable
	list        widget.List
	probe       widget.Clickable
}

func (u *UI) forwardsLineHeight(gtx layout.Context, c *forwardsPanel) int {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(400), gtx.Dp(100))}
	dims := u.forwardButton(g, &c.probe, "forwarding-probe", "Forward")
	m.Stop()
	return dims.Size.Y
}

type forwardRowWidgets struct {
	forward, arrow, link, copy, stop, more, offer, remove widget.Clickable
	menu, moreMenu                                        menus.Menu
}

type forwardField struct {
	port                 int
	another              bool
	change               bool
	address              string
	sandboxPort, macPort widget.Editor
	touched              bool
	s                    forward.Suggestion
	addr                 widget.Clickable
	addrMenu             menus.Menu
	do, cancel, use      widget.Clickable
	focus                bool
}

const forwardsPanelWidth = 720

const (
	forwardsNameCol unit.Dp = 168
	forwardsPortCol unit.Dp = 58
	forwardsSide    unit.Dp = 16
)

func (u *UI) OpenForwards(pane core.ID) {
	if u.forwardSrc == nil {
		return
	}
	if u.ForwardsShownFor(pane) {
		return
	}
	c := &forwardsPanel{pane: pane, fresh: true, rows: map[int]*forwardRowWidgets{}}
	c.list.Axis = layout.Vertical
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupForwards}, fwd: c})
	u.forwardSrc.ReadForwardsNow(pane)
}

func (u *UI) ForwardsShownFor(pane core.ID) bool {
	return u.popup.Kind == uiview.PopupForwards && u.popup.fwd != nil && u.popup.fwd.pane == pane
}

func (u *UI) ForwardsOff(pane core.ID) string {
	_, _, p, ok := u.state.Pane(pane)
	if !ok {
		return forward.NoDockerSandbox
	}
	switch _, place := u.forwardsOf(p); place {
	case forwardsDocker:
		return ""
	case forwardsMacSandbox:
		return forward.NothingToForward
	}
	return forward.NoDockerSandbox
}

func (u *UI) forwardingAction() {
	if u.popup.Kind == uiview.PopupForwards {
		u.dismissPopup()
		return
	}
	tab, ok := u.state.ActiveTab()
	if !ok {
		return
	}
	pane := tab.Active().ID
	if u.ForwardsOff(pane) != "" {
		return
	}
	u.OpenForwards(pane)
	if c := u.popup.fwd; c != nil {
		c.keyed = true
	}
}

func (c *forwardsPanel) owns(m *menus.Menu) bool {
	if c == nil {
		return false
	}
	if c.field != nil && m == &c.field.addrMenu {
		return true
	}
	for _, w := range c.rows {
		if m == &w.menu || m == &w.moreMenu {
			return true
		}
	}
	return false
}

func (u *UI) leaveForwardField() bool {
	c := u.popup.fwd
	if u.popup.Kind != uiview.PopupForwards || c == nil || c.field == nil {
		return false
	}
	c.field, c.focused = nil, false
	return true
}

func (c *forwardsPanel) row(port int) *forwardRowWidgets {
	w := c.rows[port]
	if w == nil {
		w = &forwardRowWidgets{}
		for _, m := range []*menus.Menu{&w.menu, &w.moreMenu} {
			m.Area.Activation = pointer.ButtonPrimary
			m.Area.AbsolutePosition = true
			m.Leftward = true
		}
		w.menu.Width = 380
		w.moreMenu.Width = 200
		c.rows[port] = w
	}
	return w
}

func (u *UI) forwardsPlaceWords(pane core.ID, v forward.View) string {
	where := "Docker on this Mac"
	if v.Remote {
		where = "Docker on " + u.forwardsMachine(pane)
	}
	return u.state.PaneAgentName(pane) + "'s sandbox · " + where
}

func (u *UI) forwardsMachine(pane core.ID) string {
	_, wt, _, ok := u.state.Pane(pane)
	if !ok {
		return "its remote environment"
	}
	if h, ok := u.state.RemEnv(wt.RemEnv); ok {
		return h.Name
	}
	return "its remote environment"
}

func (u *UI) layoutForwards(gtx layout.Context, c *forwardsPanel, size image.Point, top int) {
	c.fresh, c.drawn = false, gtx.Now
	id := uiview.PopupIDs[uiview.PopupForwards]
	if u.clickedOutside(gtx, id) {
		u.dismissPopup()
		return
	}
	sp, _, pane, ok := u.state.Pane(c.pane)
	if !ok || u.forwardSrc == nil {
		u.ClosePopup()
		return
	}
	v, place := u.forwardsOf(pane)
	if place != forwardsDocker {
		u.ClosePopup()
		return
	}
	c.sel = min(max(c.sel, 0), len(v.Rows))
	if u.forwardsKeys(gtx, c, sp, v) {
		return
	}
	u.forwardsClicks(gtx, c, sp, v)
	if u.popup.Kind != uiview.PopupForwards {
		return
	}
	pad := gtx.Dp(theme.Pad)
	width := min(gtx.Dp(forwardsPanelWidth), size.X-2*pad)
	if width <= 0 {
		return
	}
	height := max((size.Y-top)*8/10, gtx.Dp(160))
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	macro := op.Record(gtx.Ops)
	u.TabScoped(g, id, func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, gtx.Dp(8), u.Area(id, func(gtx layout.Context) layout.Dimensions {
			m := op.Record(gtx.Ops)
			dims := u.forwardsBody(gtx, c, sp, pane, v)
			call := m.Stop()
			defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, &u.popup.Tag)
			call.Add(gtx.Ops)
			return dims
		}))
	})
	panel := macro.Stop()

	deferred := op.Record(gtx.Ops)
	far := gtx.Dp(20000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.Area(id+":scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(2*far, 2*far)}
	})(gtx)
	scrim.Pop()
	at := op.Offset(image.Pt(size.X-width-pad, top+gtx.Dp(theme.PadSmall))).Push(gtx.Ops)
	panel.Add(gtx.Ops)
	at.Pop()
	kit.Defer(gtx, deferred.Stop())
}

func (u *UI) forwardsKeys(gtx layout.Context, c *forwardsPanel, sp core.Space, v forward.View) bool {
	p := &u.popup
	if f := c.field; f != nil {
		return u.forwardFieldKeys(gtx, c, f, v)
	}
	if !c.focused {
		c.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	n := len(v.Rows) + 1
	u.popupRowButtonKeys(gtx, forwardsList, &p.Tag, func(dir int) {
		c.sel, c.keyed = (c.sel+dir+n)%n, true
	})
	own := u.Km().Chord(keymap.ForwardingPanel)
	filters := []event.Filter{
		key.FocusFilter{Target: &p.Tag},
		key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
		key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
		key.Filter{Focus: &p.Tag, Name: key.NameRightArrow},
		key.Filter{Focus: &p.Tag, Name: key.NameReturn},
		key.Filter{Focus: &p.Tag, Name: key.NameEnter},
		key.Filter{Focus: &p.Tag, Name: key.NameEscape},
	}
	for _, f := range own.Filters() {
		f.Focus = &p.Tag
		filters = append(filters, f)
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return false
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case own.Matches(e):
			u.dismissPopup()
			return true
		case e.Name == key.NameEscape:
			u.Escape()
			return true
		case e.Name == key.NameDownArrow:
			c.sel, c.keyed = (c.sel+1)%n, true
		case e.Name == key.NameUpArrow:
			c.sel, c.keyed = (c.sel-1+n)%n, true
		case e.Name == key.NameRightArrow:
			c.keyed = true
			u.EnterRowButtons(forwardsList)
		case e.Name == key.NameReturn || e.Name == key.NameEnter:
			if c.sel == len(v.Rows) {
				u.openAnotherField(c)
				continue
			}
			u.forwardsReturn(c, sp, v, v.Rows[c.sel])
		}
		u.WakeAt(gtx.Now)
	}
}

func (u *UI) forwardsReturn(c *forwardsPanel, sp core.Space, v forward.View, r forward.Row) {
	switch {
	case r.IsForwarded() && !r.Dormant():
		u.forwardSrc.OpenForward(c.pane, r.Port)
	case r.IsForwarded():
	case forwardsWhyOff(v, r, u.forwardsMachine(c.pane)) == "":
		u.openForwardField(c, r, false)
	}
}

func (u *UI) forwardFieldKeys(gtx layout.Context, c *forwardsPanel, f *forwardField, v forward.View) bool {
	eds := []*widget.Editor{&f.macPort}
	if f.another {
		eds = append(eds, &f.sandboxPort)
	}
	for _, ed := range eds {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: ed, Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				u.Escape()
				return false
			}
		}
	}
	for {
		ev, ok := f.sandboxPort.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			f.port, _ = strconv.Atoi(strings.TrimSpace(f.sandboxPort.Text()))
			if !f.touched && f.port > 0 {
				f.s = u.forwardSrc.ForwardField(c.pane, f.port, f.address)
				f.macPort.SetText(strconv.Itoa(f.s.MacPort))
			}
		case widget.SubmitEvent:
			u.submitForwardField(c, f, v)
			return false
		}
	}
	for {
		ev, ok := f.macPort.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			f.touched = true
		case widget.SubmitEvent:
			u.submitForwardField(c, f, v)
			return false
		}
	}
	return false
}

func (u *UI) openForwardField(c *forwardsPanel, r forward.Row, change bool) {
	f := &forwardField{port: r.Port, change: change, address: forward.Localhost, focus: true}
	if change {
		f.address = r.Address
		f.s = forward.Suggestion{MacPort: r.MacPort}
	} else {
		f.s = u.forwardSrc.ForwardField(c.pane, r.Port, f.address)
	}
	u.readyForwardField(f)
	f.macPort.SetText(strconv.Itoa(f.s.MacPort))
	f.macPort.SetCaret(f.macPort.Len(), f.macPort.Len())
	c.field = f
}

func (u *UI) openAnotherField(c *forwardsPanel) {
	f := &forwardField{another: true, address: forward.Localhost, focus: true}
	u.readyForwardField(f)
	c.field = f
}

func (u *UI) readyForwardField(f *forwardField) {
	for _, ed := range []*widget.Editor{&f.sandboxPort, &f.macPort} {
		ed.SingleLine, ed.Submit = true, true
	}
	f.addrMenu.Area.Activation = pointer.ButtonPrimary
	f.addrMenu.Area.AbsolutePosition = true
	f.addrMenu.Width = 340
}

func (u *UI) forwardFieldHint(c *forwardsPanel, f *forwardField, v forward.View) forward.FieldHint {
	if f.another && f.port == 0 {
		if strings.TrimSpace(f.sandboxPort.Text()) == "" {
			return forward.FieldHint{Words: "The port in the sandbox, as its server will listen on it", Refused: true}
		}
		return forward.FieldHint{Words: "Not a port number", Refused: true}
	}
	listens := false
	if r, ok := v.Row(f.port); ok {
		listens = r.Listens
	}
	if f.another {
		if n, why, _, ok := forward.CheckMacPort(f.sandboxPort.Text()); !ok && why == forward.BadPort || n == 0 {
			return forward.FieldHint{Words: "Not a port number", Refused: true}
		}
	}
	return forward.HintOf(f.macPort.Text(), f.port, f.address, f.s, listens, func(mac int) forward.FieldCheck {
		return u.forwardSrc.CheckForwardPort(c.pane, f.port, f.address, mac)
	})
}

func (u *UI) submitForwardField(c *forwardsPanel, f *forwardField, v forward.View) {
	if u.forwardFieldHint(c, f, v).Refused {
		return
	}
	mac, _ := strconv.Atoi(strings.TrimSpace(f.macPort.Text()))
	if f.change {
		u.forwardSrc.ChangeForwardPort(c.pane, f.port, f.address, mac)
	} else {
		u.forwardSrc.ForwardPort(c.pane, f.port, f.address, mac)
	}
	c.field, c.focused = nil, false
}

func forwardsWhyOff(v forward.View, r forward.Row, machine string) string {
	switch {
	case v.Down():
		return v.DownWords(machine)
	case r.Cant != nil && (r.Cant.Why == forward.OldSandbox || r.Cant.Why == forward.NoSandbox):
		return forward.CantWords(*r.Cant, "")
	}
	return ""
}

func (u *UI) forwardsClicks(gtx layout.Context, c *forwardsPanel, sp core.Space, v forward.View) {
	machine := u.forwardsMachine(c.pane)
	for i, r := range v.Rows {
		w := c.row(r.Port)
		if w.forward.Clicked(gtx) && forwardsWhyOff(v, r, machine) == "" {
			c.sel = i
			u.openForwardField(c, r, false)
		}
		if w.offer.Clicked(gtx) && r.Cant != nil && r.Cant.Offer > 0 {
			c.sel = i
			u.forwardSrc.ForwardPort(c.pane, r.Port, r.Cant.Address, r.Cant.Offer)
		}
		if w.link.Clicked(gtx) && r.IsForwarded() && !r.Dormant() {
			u.forwardSrc.OpenForward(c.pane, r.Port)
		}
		if w.copy.Clicked(gtx) && r.IsForwarded() {
			u.SetPendingCopy(forward.URL(r.Address, r.MacPort))
			u.WakeAt(gtx.Now)
		}
		if w.stop.Clicked(gtx) && r.IsForwarded() && r.State != forward.Published {
			u.forwardSrc.StopForward(c.pane, r.Port)
			u.FocusAtFramesEnd(&u.popup.Tag)
		}
		if w.remove.Clicked(gtx) && r.Rule {
			u.forwardSrc.RemoveForwardRule(c.pane, r.Port)
		}
	}
	if c.another.Clicked(gtx) {
		c.sel = len(v.Rows)
		u.openAnotherField(c)
	}
	if f := c.field; f != nil {
		if f.do.Clicked(gtx) {
			u.submitForwardField(c, f, v)
		}
		if f.cancel.Clicked(gtx) {
			c.field, c.focused = nil, false
		}
		if f.use.Clicked(gtx) {
			if h := u.forwardFieldHint(c, f, v); h.Offer > 0 {
				f.macPort.SetText(strconv.Itoa(h.Offer))
				f.macPort.SetCaret(f.macPort.Len(), f.macPort.Len())
				f.touched, f.focus = true, true
			}
		}
	}
}

func (u *UI) forwardsBody(gtx layout.Context, c *forwardsPanel, sp core.Space, pane core.Pane, v forward.View) layout.Dimensions {
	side := forwardsSide
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: side, Right: side, Top: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Area("forwarding-title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, forward.PanelName).Layout)),
					kit.Hspace(theme.Pad+2),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.forwardsPlaceWords(pane.ID, v))
						l.MaxLines = 1
						return u.Area("forwarding-place", l.Layout)(gtx)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: side, Right: side, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(forwardsNameCol + forwardsPortCol)
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Listening in the sandbox").Layout(gtx)
					}),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "On this Mac").Layout),
				)
			})
		}),
		layout.Rigid(kit.Hline(theme.BorderLight)),
	}
	switch {
	case len(v.Rows) == 0:
		words := "Nothing listens in " + u.state.PaneAgentName(pane.ID) + "'s sandbox yet."
		switch {
		case v.Down():
			words = v.DownWords(u.forwardsMachine(pane.ID))
		case !v.Read:
			words = "Reading what listens in " + u.state.PaneAgentName(pane.ID) + "'s sandbox…"
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: side, Right: side, Top: 14, Bottom: 14}.Layout(gtx,
				u.Area("forwarding-empty", wrapped(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, words))))
		}), layout.Rigid(kit.Hline(theme.BorderLight)))
	default:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(120), gtx.Dp(80))
			return u.MaterialList(gtx, &c.list, len(v.Rows), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.forwardRow(gtx, c, sp, pane, v, i) }),
					layout.Rigid(kit.Hline(theme.BorderLight)),
				)
			})
		}))
	}
	if f := c.field; f != nil && f.another {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.forwardAnotherRow(gtx, c, v)
		}), layout.Rigid(kit.Hline(theme.BorderLight)))
	}
	other := false
	for _, r := range v.Rows {
		other = other || r.IsForwarded() && !forward.IsLocal(r.Address) && r.State != forward.Published
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: side, Right: side, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("forwarding-standing", wrapped(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, forward.StandingLine(other))))),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if c.field != nil && c.field.another {
						return layout.Dimensions{}
					}
					return u.forwardsSelected(gtx, c.keyed && c.sel == len(v.Rows), func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &c.another, "btn:forwarding-another", "Forward Another Port…")
					})
				}),
			)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) forwardsSelected(gtx layout.Context, on bool, w layout.Widget) layout.Dimensions {
	if !on {
		return w(gtx)
	}
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	x, y := gtx.Dp(theme.PadSmall), gtx.Dp(2)
	at := op.Offset(image.Pt(-2*x, -y)).Push(gtx.Ops)
	kit.RowFace(gtx, image.Pt(dims.Size.X+4*x, dims.Size.Y+2*y), theme.Hover)
	at.Pop()
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) forwardRow(gtx layout.Context, c *forwardsPanel, sp core.Space, pane core.Pane, v forward.View, i int) layout.Dimensions {
	r := v.Rows[i]
	w := c.row(r.Port)
	n := strconv.Itoa(r.Port)
	machine := u.forwardsMachine(pane.ID)
	editing := c.field != nil && !c.field.another && c.field.port == r.Port
	down := v.Down()
	nameInk := theme.Text
	if down {
		nameInk = theme.TextFaint
	}
	under, warn := forwardRowUnder(v, r, machine, u.forwardHolder)
	tag := forwardTag(sp, r)
	side := forwardsSide
	lineH := u.forwardsLineHeight(gtx, c)
	line := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = lineH
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return w(gtx)
			})
		}
	}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: side, Right: side - 4, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Area("forwarding-row:"+n, func(gtx layout.Context) layout.Dimensions {
			nameCol := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(forwardsNameCol)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(line(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.kindIcon(r.Kind), 13, theme.TextDim)
							}),
							kit.Hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if r.Program == "" {
									return u.Area("forwarding-program:"+n, u.Label(theme.FontMono, theme.TextSizeMono, nameInk, n).Layout)(gtx)
								}
								l := u.Label(theme.FontUIMedium, theme.TextSize, nameInk, r.Program)
								l.MaxLines = 1
								return u.Area("forwarding-program:"+n, l.Layout)(gtx)
							}),
						)
					})),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if tag == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 13 + 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.forwardTagLine(gtx, w, r, tag)
						})
					}),
				)
			}
			portCol := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(forwardsPortCol)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				if r.Program == "" {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				return line(u.Area("forwarding-port:"+n, u.Label(theme.FontMono, theme.TextSizeMono, theme.TextDim, n).Layout))(gtx)
			}
			if editing {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(nameCol),
					layout.Rigid(portCol),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.forwardFieldCell(gtx, c, c.field, v)
					}),
				)
			}
			ink := theme.TextDim
			if warn {
				ink = theme.StatusColor(core.Working)
			}
			why := u.Area("forwarding-why:"+n, wrapped(u.Label(theme.FontUI, theme.TextSizeSmall, ink, under)))
			inCell := under != "" && !r.IsForwarded()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(nameCol),
				layout.Rigid(portCol),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, line(func(gtx layout.Context) layout.Dimensions {
									if inCell {
										return u.Area("forwarding-mac:"+n, func(gtx layout.Context) layout.Dimensions {
											return layout.Inset{Right: 8}.Layout(gtx, why)
										})(gtx)
									}
									return u.forwardMacCell(gtx, w, v, r)
								})),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.forwardActions(gtx, c, w, sp, pane, v, r, i == c.sel && c.field == nil)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if under == "" || inCell {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 4, Right: 8}.Layout(gtx, why)
						}),
					)
				}),
			)
		})(gtx)
	})
	call := m.Stop()
	if i == c.sel && c.keyed && c.field == nil {
		kit.FillRect(gtx, dims.Size, theme.Hover)
	}
	call.Add(gtx.Ops)
	return dims
}

func forwardTag(sp core.Space, r forward.Row) string {
	var parts []string
	if r.Listed {
		parts = append(parts, uiview.JoinNonEmpty(" · ", r.Name, "listed in space.yml"))
	}
	if r.Rule {
		parts = append(parts, "Always in "+sp.Name)
	}
	return strings.Join(parts, " · ")
}

func (u *UI) forwardTagLine(gtx layout.Context, w *forwardRowWidgets, r forward.Row, tag string) layout.Dimensions {
	n := strconv.Itoa(r.Port)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.Area("forwarding-tag:"+n, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, tag).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !r.Rule {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &w.remove, "btn:forwarding-remove-rule:"+n, "Remove")
				}),
			)
		}),
	)
}

func (u *UI) forwardHolder(pane string) string {
	return u.state.PaneAgentWords(core.ID(pane))
}

func forwardRowUnder(v forward.View, r forward.Row, machine string, holder func(string) string) (string, bool) {
	if v.Down() {
		if len(v.Rows) > 0 && v.Rows[0].Port == r.Port {
			return v.DownWords(machine), false
		}
		return "", false
	}
	cant := func() string {
		s := forward.CantWords(*r.Cant, holder(r.Cant.ByPane))
		if r.Restore {
			s += " · " + forward.RestoredWords
		}
		return s
	}
	switch {
	case r.State == forward.Cant && r.Cant != nil:
		return cant(), true
	case r.State == forward.Stopped:
		return forward.StoppedWords(r.Listed), false
	case r.State == forward.Published:
		return forward.PublishedWords, false
	case r.IsForwarded() && r.Cant != nil:
		return cant(), true
	case r.State == forward.NothingListens:
		return forward.NothingListensWords(r.Port), false
	case r.IsForwarded() && !forward.IsLocal(r.Address):
		return forward.ReachWords(r.Address), true
	}
	return "", false
}

func (u *UI) forwardMacCell(gtx layout.Context, w *forwardRowWidgets, v forward.View, r forward.Row) layout.Dimensions {
	n := strconv.Itoa(r.Port)
	if !r.IsForwarded() {
		return u.Area("forwarding-mac:"+n, layout.Spacer{}.Layout)(gtx)
	}
	addr := forwardAddressWords(r)
	down := r.Dormant()
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !forwardReachesOthers(r) {
				return layout.Dimensions{}
			}
			ink := theme.TextDim
			if down {
				ink = theme.TextFaint
			}
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.openMark(gtx, "forwarding:"+n, ink)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if down {
				return u.Area("forwarding-mac:"+n, u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, addr).Layout)(gtx)
			}
			return u.LinkSized(gtx, &w.link, "forwarding-mac:"+n, addr, theme.TextSize)
		}),
	)
}

const forwardsList = "forwards"

func (u *UI) forwardActions(gtx layout.Context, c *forwardsPanel, w *forwardRowWidgets, sp core.Space, pane core.Pane, v forward.View, r forward.Row, cursor bool) layout.Dimensions {
	n := strconv.Itoa(r.Port)
	gap := kit.Hspace(6)
	switch {
	case !r.IsForwarded() && r.Cant != nil && r.Cant.Offer > 0 && r.State == forward.Cant && !v.Down():
		u.ListRowButton(forwardsList, &w.offer, "Forward to "+strconv.Itoa(r.Cant.Offer), cursor)
	case !r.IsForwarded():
	case r.State == forward.Published:
		u.ListRowButton(forwardsList, &w.copy, "Copy Address", cursor)
	default:
		u.ListRowButton(forwardsList, &w.copy, "Copy Address", cursor)
		u.ListRowButton(forwardsList, &w.stop, "Stop Forwarding", cursor)
	}
	if !r.IsForwarded() {
		if r.Cant != nil && r.Cant.Offer > 0 && r.State == forward.Cant && !v.Down() {
			if forward.IsLocal(r.Cant.Address) {
				return u.forwardButton(gtx, &w.offer, "btn:forwarding-offer:"+n, "Forward to "+strconv.Itoa(r.Cant.Offer))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.openMark(gtx, "forwarding-offer:"+n, theme.TextDim)
				}),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.forwardButton(gtx, &w.offer, "btn:forwarding-offer:"+n, "Forward to "+forward.AddressWords(r.Cant.Address, r.Cant.Offer))
				}),
			)
		}
		if why := forwardsWhyOff(v, r, u.forwardsMachine(pane.ID)); why != "" {
			return u.DisabledButton(gtx, "btn:forwarding-forward:"+n, "Forward", why)
		}
		return u.SplitButton(gtx, &w.forward, &w.arrow, &w.menu, "btn:forwarding-forward:"+n, nil, "Forward", u.forwardMenuItems(c, sp, pane, r))
	}
	copyBtn := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.forwardButton(gtx, &w.copy, "btn:forwarding-copy:"+n, "Copy Address")
	})
	if r.State == forward.Published {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, copyBtn)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		copyBtn,
		gap,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.forwardButton(gtx, &w.stop, "btn:forwarding-stop:"+n, "Stop Forwarding")
		}),
		kit.Hspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return w.moreMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.QuietControl(gtx, &w.more, "btn:forwarding-row-menu:"+n, u.Label(theme.FontUIBold, theme.TextSize, theme.TextDim, "•••").Layout)
			}, func() []menus.MenuItem { return u.forwardRowMenu(c, v, r) })
		}),
	)
}

func (u *UI) forwardButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, kit.ButtonPlain, kit.ButtonRegular, u.ButtonLabel(kit.ButtonRegular, label))
}

func (u *UI) forwardMenuItems(c *forwardsPanel, sp core.Space, pane core.Pane, r forward.Row) []menus.MenuItem {
	n := strconv.Itoa(r.Port)
	_, wt, _, _ := u.state.Pane(pane.ID)
	return []menus.MenuItem{
		{Id: "forwarding-until-close:" + n, Label: "Forward Until You Close This Tab", Hint: keymap.KeyWord(key.NameReturn),
			Line:   "Port " + n + " of " + u.state.PaneAgentName(pane.ID) + "'s sandbox in " + wt.DisplayName() + ", on this Mac's localhost",
			Action: func() { u.openForwardField(c, r, false) }},
		{Id: "forwarding-always:" + n, Label: "Always Forward in " + sp.Name,
			Line:   "Every agent's sandbox in " + sp.Name + ", on this Mac, now and later, until you remove it in Settings › " + sp.Name + " › Sandbox",
			Action: func() { u.forwardSrc.AddForwardRule(c.pane, r.Port) }},
	}
}

func (u *UI) forwardRowMenu(c *forwardsPanel, v forward.View, r forward.Row) []menus.MenuItem {
	n := strconv.Itoa(r.Port)
	open := menus.MenuItem{Id: "forwarding-open:" + n, Label: "Open in Browser", Hint: keymap.KeyWord(key.NameReturn), Action: func() { u.forwardSrc.OpenForward(c.pane, r.Port) }}
	switch r.State {
	case forward.LinkDown:
		open.Disabled, open.Hint, open.Action = true, "can't reach "+u.forwardsMachine(c.pane), nil
	case forward.Asleep:
		open.Disabled, open.Hint, open.Action = true, "the sandbox is asleep", nil
	}
	return []menus.MenuItem{
		open,
		{Id: "forwarding-copy-address:" + n, Label: "Copy Address", Action: func() { u.SetPendingCopy(forward.URL(r.Address, r.MacPort)) }},
		{Id: "forwarding-change:" + n, Label: "Change Port…", Action: func() { u.openForwardField(c, r, true) }},
		menus.Separator(),
		{Id: "forwarding-stop-item:" + n, Label: "Stop Forwarding", Action: func() { u.forwardSrc.StopForward(c.pane, r.Port) }},
	}
}

func (u *UI) forwardFieldCell(gtx layout.Context, c *forwardsPanel, f *forwardField, v forward.View) layout.Dimensions {
	h := u.forwardFieldHint(c, f, v)
	label := "Forward"
	if f.change {
		label = "Change"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.forwardAddressAndPort(gtx, c, f)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskButton(gtx, &f.cancel, "btn:forwarding-cancel", "Cancel", "Esc", false, "")
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					why := ""
					if h.Refused {
						why = h.Words
					}
					return u.taskButton(gtx, &f.do, "btn:forwarding-do", label, keymap.KeyWord(key.NameReturn), true, why)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.forwardHintLine(gtx, f, h)
			})
		}),
	)
}

func (u *UI) forwardHintLine(gtx layout.Context, f *forwardField, h forward.FieldHint) layout.Dimensions {
	ink := theme.TextDim
	if h.Refused || !forward.IsLocal(f.address) {
		ink = theme.StatusColor(core.Working)
	}
	words := layout.Flexed(1, u.Area("forwarding-hint", wrapped(u.Label(theme.FontUI, theme.TextSizeSmall, ink, h.Words))))
	if h.Offer != 0 {
		words = layout.Rigid(u.Area("forwarding-hint", u.Label(theme.FontUI, theme.TextSizeSmall, ink, h.Words).Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				words,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if h.Offer == 0 {
						return layout.Dimensions{}
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, ink, " · ").Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &f.use, "btn:forwarding-use-offer", "Use "+strconv.Itoa(h.Offer))
						}),
					)
				}),
			)
		}),
	)
}

func (u *UI) forwardAddressAndPort(gtx layout.Context, c *forwardsPanel, f *forwardField) layout.Dimensions {
	known := u.forwardSrc.ForwardAddresses()
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if forward.IsLocal(f.address) {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.openMark(gtx, "forwarding-field", theme.TextDim)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return f.addrMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.forwardAddressButton(gtx, f, forward.AddressName(f.address, known))
			}, func() []menus.MenuItem { return u.forwardAddressItems(c, f, known) })
		}),
		kit.Hspace(4),
		layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.TextDim, ":").Layout),
		kit.Hspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.forwardPortEditor(gtx, &f.macPort, "field:forwarding-port", f.focus && !f.another)
		}),
	)
}

func (u *UI) forwardAddressButton(gtx layout.Context, f *forwardField, name string) layout.Dimensions {
	open := f.addrMenu.Area.Active()
	return u.Ringed(gtx, &f.addr, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return f.addr.Layout(gtx, kit.Labelled("btn:forwarding-address", func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if open {
				border = theme.Accent
			}
			return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, name).Layout),
					kit.Hspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Dropdown, theme.IconChevron, theme.TextDim)
					}),
				)
			})
		}))
	})
}

func (u *UI) forwardAddressItems(c *forwardsPanel, f *forwardField, known []forward.Interface) []menus.MenuItem {
	pick := func(address string) func() {
		return func() {
			f.address = address
			if !f.change && !f.touched && f.port > 0 {
				f.s = u.forwardSrc.ForwardField(c.pane, f.port, address)
				f.macPort.SetText(strconv.Itoa(f.s.MacPort))
			}
			f.focus = true
		}
	}
	lock := func(id string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.openMark(gtx, "menu:"+id, theme.TextDim) }
	}
	items := []menus.MenuItem{{Id: "forwarding-address:localhost", Label: forward.Localhost, Line: forward.ReachWords(forward.Localhost),
		Ticked: forward.IsLocal(f.address), TickSlot: true, Action: pick(forward.Localhost)}}
	for _, i := range known {
		items = append(items, menus.MenuItem{Id: "forwarding-address:" + i.Address, Label: forward.AddressName(i.Address, known), Lead: lock("forwarding-address:" + i.Address),
			Line: forward.ReachWords(i.Address), Ticked: f.address == i.Address, TickSlot: true, Action: pick(i.Address)})
	}
	return append(items, menus.MenuItem{Id: "forwarding-address:every", Label: forward.AddressName(forward.Every, known), Lead: lock("forwarding-address:every"),
		Line: forward.ReachWords(forward.Every), Ticked: f.address == forward.Every, TickSlot: true, Action: pick(forward.Every)})
}

func (u *UI) forwardPortEditor(gtx layout.Context, ed *widget.Editor, id string, focus bool) layout.Dimensions {
	u.TextField(ed, uiview.AreaPane)
	if focus {
		gtx.Execute(key.FocusCmd{Tag: ed})
		if c := u.popup.fwd; c != nil && c.field != nil {
			c.field.focus = false
		}
	}
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	gtx.Constraints.Min.X = gtx.Dp(64)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.Editor(ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeMono, theme.Text, theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	})
}

func (u *UI) forwardAnotherRow(gtx layout.Context, c *forwardsPanel, v forward.View) layout.Dimensions {
	f := c.field
	side := forwardsSide
	return layout.Inset{Left: side, Right: side - 4, Top: 9, Bottom: 9}.Layout(gtx, u.Area("forwarding-row:another", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(forwardsNameCol + forwardsPortCol)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.kindIcon(forward.KindOf("", f.port)), 13, theme.TextDim)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.forwardPortEditor(gtx, &f.sandboxPort, "field:forwarding-sandbox-port", f.focus)
					}),
				)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.forwardFieldCell(gtx, c, f, v)
			}),
		)
	}))
}

func wrapped(l material.LabelStyle) layout.Widget {
	l.MaxLines = 0
	return l.Layout
}

func forwardAddressWords(r forward.Row) string {
	if r.State == forward.Published {
		return forward.AddressWords(forward.Localhost, r.MacPort)
	}
	return forward.AddressWords(r.Address, r.MacPort)
}
