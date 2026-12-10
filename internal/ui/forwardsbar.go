package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ForwardSource interface {
	PaneForwards(pane core.ID) forward.View
	ReadForwardsNow(pane core.ID)
	ForwardPort(pane core.ID, port int, address string, macPort int) forward.Row
	ChangeForwardPort(pane core.ID, port int, address string, macPort int) forward.Row
	StopForward(pane core.ID, port int)
	AddForwardRule(pane core.ID, port int)
	RemoveForwardRule(pane core.ID, port int)
	ForwardField(pane core.ID, port int, address string) forward.Suggestion
	CheckForwardPort(pane core.ID, port int, address string, macPort int) forward.FieldCheck
	ForwardAddresses() []forward.Interface
	OpenForward(pane core.ID, port int)
}

func (u *UI) SetForwardSource(s ForwardSource) { u.forwardSrc = s }

type forwardsPlace int

const (
	forwardsNowhere forwardsPlace = iota
	forwardsDocker
	forwardsMacSandbox
)

func (u *UI) forwardsOf(pane core.Pane) (forward.View, forwardsPlace) {
	if u.forwardSrc == nil {
		return forward.View{}, forwardsNowhere
	}
	v := u.forwardSrc.PaneForwards(pane.ID)
	switch {
	case v.Available:
		return v, forwardsDocker
	case pane.Kind == core.PaneAgent && pane.Sandbox.Type == core.SandboxMac && pane.Sandbox.Phase == core.PhaseRunning && u.PaneNotRunning(pane) == "":
		return v, forwardsMacSandbox
	}
	return v, forwardsNowhere
}

type forwardsBar struct {
	name, more widget.Clickable
	links      map[int]*widget.Clickable
}

func (u *UI) forwardsBarOf(pane core.ID) *forwardsBar {
	if u.forwardBars == nil {
		u.forwardBars = map[core.ID]*forwardsBar{}
	}
	b := u.forwardBars[pane]
	if b == nil {
		b = &forwardsBar{links: map[int]*widget.Clickable{}}
		u.forwardBars[pane] = b
	}
	return b
}

func forwardsBarID(pane core.ID) string { return "btn:forwarding:" + string(pane) }

func forwardLinkID(pane core.ID, port int) string {
	return "forward-link:" + string(pane) + ":" + strconv.Itoa(port)
}

const forwardsLinksShare = 0.45

func (u *UI) kindIcon(k forward.Kind) *widget.Icon {
	switch k {
	case forward.KindPage:
		return u.icons.Page
	case forward.KindDatabase:
		return u.icons.Database
	}
	return u.icons.Plug
}

func forwardReachesOthers(r forward.Row) bool {
	return r.IsForwarded() && r.State != forward.Published && !forward.IsLocal(r.Address)
}

func (u *UI) openMark(gtx layout.Context, id string, ink color.NRGBA) layout.Dimensions {
	return kit.LabelledBox("open:"+id, func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, u.icons.Open, 12, ink)
	})(gtx)
}

func (u *UI) forwardsItem(gtx layout.Context, pane core.Pane, full int) (op.CallOp, image.Point) {
	v, place := u.forwardsOf(pane)
	if place == forwardsNowhere {
		return op.CallOp{}, image.Point{}
	}
	b := u.forwardsBarOf(pane.ID)
	open := u.ForwardsShownFor(pane.ID)
	if place == forwardsDocker && (b.name.Clicked(gtx) || b.more.Clicked(gtx)) {
		if open {
			u.dismissPopup()
		} else {
			u.OpenForwards(pane.ID)
		}
		u.WakeAt(gtx.Now)
	}
	var forwarded []forward.Row
	waits := false
	for _, r := range v.Rows {
		if r.IsForwarded() {
			forwarded = append(forwarded, r)
			if c := b.links[r.Port]; c != nil && c.Clicked(gtx) && !r.Dormant() {
				u.forwardSrc.OpenForward(pane.ID, r.Port)
			}
		}
		waits = waits || r.Waits
	}
	h := gtx.Constraints.Max.Y
	gap := gtx.Dp(theme.Pad)
	type part struct {
		call op.CallOp
		size image.Point
	}
	record := func(max int, w layout.Widget) part {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(max, h)}
		dims := w(g)
		return part{m.Stop(), dims.Size}
	}
	name := record(full, func(gtx layout.Context) layout.Dimensions {
		return u.forwardsName(gtx, pane, b, place, open, waits)
	})
	var parts []part
	if place == forwardsMacSandbox {
		room := max(full*6/10-name.size.X-gap, 0)
		parts = append(parts, record(room, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, forward.NothingToForward)
			l.MaxLines = 1
			return u.TextTip(gtx, "forwarding-why:"+string(pane.ID), forward.NothingToForward, u.Area(forwardsBarID(pane.ID)+":why", l.Layout))
		}))
	}
	room := int(float32(full)*forwardsLinksShare) - name.size.X - gap
	shown := 0
	var links []part
	for _, r := range forwarded {
		p := record(full, func(gtx layout.Context) layout.Dimensions { return u.forwardLink(gtx, pane, b, r) })
		used := 0
		for _, l := range links {
			used += l.size.X + gap
		}
		if used+p.size.X > room && shown > 0 {
			break
		}
		links = append(links, p)
		shown++
	}
	parts = append(parts, links...)
	if rest := forwarded[shown:]; len(rest) > 0 {
		parts = append(parts, record(full, func(gtx layout.Context) layout.Dimensions {
			var hidden []string
			for _, r := range rest {
				hidden = append(hidden, forwardAddressWords(r))
			}
			tip := kit.Plural(len(rest), "more forwarded port", "more forwarded ports") + ": " + strings.Join(hidden, ", ")
			return u.TextTip(gtx, "forwarding-more:"+string(pane.ID), tip, func(gtx layout.Context) layout.Dimensions {
				return u.QuietControl(gtx, &b.more, "btn:forwarding-more:"+string(pane.ID),
					u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "+"+strconv.Itoa(len(rest))).Layout)
			})
		}))
	}
	parts = append(parts, name)
	m := op.Record(gtx.Ops)
	x := 0
	for i, p := range parts {
		if i > 0 {
			x += gap
		}
		st := op.Offset(image.Pt(x, (h-p.size.Y)/2)).Push(gtx.Ops)
		p.call.Add(gtx.Ops)
		st.Pop()
		x += p.size.X
	}
	return m.Stop(), image.Pt(x, h)
}

func (u *UI) forwardsName(gtx layout.Context, pane core.Pane, b *forwardsBar, place forwardsPlace, open, waits bool) layout.Dimensions {
	ink, chevron := theme.Text, theme.TextDim
	if place == forwardsMacSandbox {
		ink, chevron = theme.TextFaint, theme.TextFaint
	}
	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !waits {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 6}.Layout(gtx, kit.LabelledBox(forwardsBarID(pane.ID)+":waits", func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(6)
					kit.FillRoundRect(gtx, image.Pt(sz, sz), theme.Accent, sz/2)
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}))
			}),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, ink, forward.PanelName).Layout),
			kit.Hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.icons.Dropdown, 12, chevron)
			}),
		)
	}
	if place == forwardsMacSandbox {
		return u.Tipped(gtx, "tooltip:"+forwardsBarID(pane.ID), forward.NothingToForward, u.Area(forwardsBarID(pane.ID)+":disabled", content))
	}
	if !open {
		return u.QuietControl(gtx, &b.name, forwardsBarID(pane.ID), content)
	}
	m := op.Record(gtx.Ops)
	dims := b.name.Layout(gtx, kit.Labelled(forwardsBarID(pane.ID), content))
	call := m.Stop()
	x, y := gtx.Dp(theme.PadSmall), gtx.Dp(2)
	kit.FillRoundRectAt(gtx, image.Rect(-x, -y, dims.Size.X+x, dims.Size.Y+y), kit.ToolFill(true, false), kit.ButtonRadius(gtx))
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) forwardLink(gtx layout.Context, pane core.Pane, b *forwardsBar, r forward.Row) layout.Dimensions {
	c := b.links[r.Port]
	if c == nil {
		c = new(widget.Clickable)
		b.links[r.Port] = c
	}
	id := forwardLinkID(pane.ID, r.Port)
	down := r.Dormant()
	ink, icon := theme.Accent, theme.TextDim
	if down {
		ink, icon = theme.TextFaint, theme.TextFaint
	}
	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !forwardReachesOthers(r) {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.openMark(gtx, id, icon)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.kindIcon(r.Kind), 13, icon)
			}),
			kit.Hspace(5),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, ink, forwardAddressWords(r)).Layout),
		)
	}
	if down {
		return u.Area(id+":disabled", content)(gtx)
	}
	return u.QuietControl(gtx, c, id, content)
}

func (u *UI) PortForwardView(pane core.ID) forward.View {
	if u.forwardSrc == nil {
		return forward.View{}
	}
	return u.forwardSrc.PaneForwards(pane)
}

func (u *UI) PortForwardCheck(pane core.ID, port, macPort int) forward.FieldCheck {
	if u.forwardSrc == nil {
		return forward.FieldCheck{Free: true}
	}
	return u.forwardSrc.CheckForwardPort(pane, port, forward.Localhost, macPort)
}
