package cpu

import (
	"cmp"
	"fmt"
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	cpuPanelWidth unit.Dp = 440
	cpuPanelRows          = 8
	cpuListFrom           = 0.1
	cpuRowHeight  unit.Dp = 38
	cpuMoreHeight unit.Dp = 26
)

func (u *CPU) MacBusyStatus(gtx layout.Context, click *widget.Clickable) layout.Dimensions {
	if u.Perf() == nil {
		return layout.Dimensions{}
	}
	load, busy := u.Perf().Store().MacBusy()
	if !busy {
		return layout.Dimensions{}
	}
	if click.Clicked(gtx) {
		u.OpenCPUPanel()
	}
	return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.QuietControl(gtx, click, "status:mac-busy", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(kit.BadgeGlyphSmall)
					u.cpuChip(gtx, px)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				layout.Rigid(layout.Spacer{Width: 3}.Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Mac busy").Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · "+macPercent(load.OfMac())).Layout),
			)
		})
	})
}

type cpuRow struct {
	id, title, detail string
	cpu               float64
	agent             *core.Agent
	sandboxed         bool
}

func (u *CPU) cpuPanelRows(load perf.MacLoad) []cpuRow {
	ranked := u.heatRanked()
	rows := make([]cpuRow, 0, len(ranked))
	for _, r := range ranked {
		if load.Share(r.CPU) < cpuListFrom {
			break
		}
		title, kind := u.terminalTitle(r.ID)
		row := cpuRow{id: r.ID, title: title, cpu: r.CPU, sandboxed: r.Sandboxed}
		if ag, ok := u.State().AgentForPane(core.ID(r.ID)); ok {
			row.agent = &ag
		}
		where := kind
		if _, wt, _, ok := u.State().Pane(core.ID(r.ID)); ok && row.agent != nil {
			where = wt.DisplayName()
		}
		if prog := u.busiestProgram(r.ID); prog != "" {
			if where != "" {
				where += " · "
			}
			where += prog
		}
		row.detail = where
		rows = append(rows, row)
	}
	return rows
}

func (u *CPU) busiestProgram(terminal string) string {
	ps := u.cpuPrograms(terminal, 1)
	if len(ps) == 0 {
		return ""
	}
	text := CutMiddle(ps[0].Text, cpuTipLetters)
	if ps[0].N > 1 {
		text += fmt.Sprintf(" ×%d processes", ps[0].N)
	}
	return text
}

func (u *CPU) OpenCPUPanel() {
	if u.Perf() == nil {
		return
	}
	u.cpuScrollRest, u.cpuOver, u.cpuOrder = 0, false, u.cpuOrder[:0]
	u.CountUse(func(c *reportpb.Usage) { c.NavigationOpened.CpuUse++ })
	u.SetPopupList(uiview.PopupList{Kind: uiview.PopupCPU})
}

func (u *CPU) LayoutCPUPanel(gtx layout.Context) {
	p := u.PopupList()
	if u.Perf() == nil {
		u.ClosePopup()
		return
	}
	load, _ := u.Perf().Store().MacLoad()
	rows := u.holdCPUOrder(u.cpuPanelRows(load), p.Scroll > 0 || u.cpuOver)
	p.Entries = p.Entries[:0]
	for _, r := range rows {
		p.Entries = append(p.Entries, uiview.SwitcherEntry{Id: r.id, Label: r.title})
	}
	for len(p.Clicks) < len(rows)+2 {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	n := len(rows)
	if p.Selected >= n {
		p.Selected = max(n-1, 0)
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			u.Escape()
			return
		case key.NameDownArrow:
			if n > 0 {
				p.Selected = (p.Selected + 1) % n
			}
		case key.NameUpArrow:
			if n > 0 {
				p.Selected = (p.Selected - 1 + n) % n
			}
		case key.NameReturn:
			if n > 0 {
				u.goToCPURow(rows[p.Selected])
			}
			return
		}
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, p.Selected, cpuPanelRows, n)
	u.cpuWheel(gtx, p, n)
	for i := range rows {
		if p.Clicks[i].Clicked(gtx) {
			u.goToCPURow(rows[i])
			return
		}
	}
	openPerf, more := &p.Clicks[n], &p.Clicks[n+1]
	if openPerf.Clicked(gtx) {
		u.ClosePopup()
		u.PushCmd(core.OpenPerformance{})
		return
	}
	if more.Clicked(gtx) {
		p.Scroll = min(p.Scroll+cpuPanelRows-1, max(n-cpuPanelRows, 0))
		p.Selected = min(max(p.Selected, p.Scroll), p.Scroll+cpuPanelRows-1)
	}
	inset := layout.Inset{Bottom: theme.StatusBarHeight + 6, Right: 160}
	u.OverlayAt(gtx, layout.SE, inset, int(cpuPanelWidth), "popup:cpu", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		return u.cpuPanelBody(gtx, load, rows, openPerf, more)
	})
}

func (u *CPU) cpuWheel(gtx layout.Context, p *uiview.PopupList, n int) {
	rowH := float32(gtx.Dp(cpuRowHeight))
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.cpuRowsTag, Kinds: pointer.Scroll | pointer.Enter | pointer.Leave,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			u.cpuOver = true
		case pointer.Leave:
			u.cpuOver = false
		case pointer.Scroll:
			if n == 0 {
				continue
			}
			u.cpuScrollRest += e.Scroll.Y / rowH
			k := int(u.cpuScrollRest)
			u.cpuScrollRest -= float32(k)
			p.Scroll = min(max(p.Scroll+k, 0), max(n-cpuPanelRows, 0))
			p.Selected = min(max(p.Selected, p.Scroll), p.Scroll+cpuPanelRows-1)
		}
	}
}

func (u *CPU) holdCPUOrder(rows []cpuRow, hold bool) []cpuRow {
	if hold && len(u.cpuOrder) > 0 {
		at := make(map[string]int, len(u.cpuOrder))
		for i, id := range u.cpuOrder {
			at[id] = i
		}
		slices.SortStableFunc(rows, func(a, b cpuRow) int {
			ia, oka := at[a.id]
			ib, okb := at[b.id]
			switch {
			case oka && okb:
				return cmp.Compare(ia, ib)
			case oka:
				return -1
			case okb:
				return 1
			}
			return 0
		})
	}
	u.cpuOrder = u.cpuOrder[:0]
	for _, r := range rows {
		u.cpuOrder = append(u.cpuOrder, r.id)
	}
	return rows
}

func (u *CPU) goToCPURow(r cpuRow) {
	u.ClosePopup()
	if r.agent != nil {
		u.PushCmd(core.FocusAgent{ID: r.agent.ID})
		return
	}
	tab, ok := u.State().TabOfPane(core.ID(r.id))
	if !ok {
		return
	}
	u.PushCmd(core.SelectTab{ID: tab.ID})
	if len(tab.Panes) > 1 {
		u.PushCmd(core.FocusPane{PaneID: core.ID(r.id)})
	}
}

func (u *CPU) cpuPanelBody(gtx layout.Context, load perf.MacLoad, rows []cpuRow, openPerf, more *widget.Clickable) layout.Dimensions {
	used := macPercent(load.OfMacNow()) + " · " + coresOf(load.CPU, load.Cores)
	head, sub := "The Mac: "+used, "none of it is short of cores now"
	if load.Busy {
		head = "The Mac is busy: " + used
		sub = "for " + sinceText(load.Since, gtx.Now) + " · the window may answer late while it lasts"
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.LabelledBox("cpu-panel:head", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout)),
					layout.Rigid(layout.Spacer{Height: 2}.Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub).Layout),
				)
			})
		}),
		u.cpuSection("In bento"),
	}
	if len(rows) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.cpuPanelList(gtx, load, rows, more)
		}))
	}
	if len(rows) == 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 2, Bottom: 4}.Layout(gtx, kit.LabelledBox("cpu-panel:none",
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "No terminal uses 0.1% of the Mac or more.").Layout))
		}))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.cpuPlainRow(gtx, "cpu-panel:bento", "bento itself", "drawing, terminals, git", load.Share(load.Bento))
		}),
		u.cpuSection("Outside bento"),
	)
	if load.EngineName != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.cpuPlainRow(gtx, "cpu-panel:engine", load.EngineName+" (the sandboxes' VM)",
				"bento's containers "+macPercent(load.Share(load.EngineBento))+" of the Mac", load.Share(load.Engine))
		}))
	}
	rest := max(load.CPU-load.Terminals-load.Engine-load.Bento, 0)
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.cpuPlainRow(gtx, "cpu-panel:rest", "Everything else on the Mac", "not bento's: Activity Monitor names it", load.Share(rest))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, kit.Hline(theme.BorderLight))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, openPerf, "cpu-panel:open-performance", "Open Performance")
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keymap.Spell("↑↓ ↩ go to it · Esc closes")).Layout),
				)
			})
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *CPU) cpuSection(title string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 2}.Layout(gtx,
			u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout)
	})
}

func (u *CPU) cpuPanelList(gtx layout.Context, load perf.MacLoad, rows []cpuRow, more *widget.Clickable) layout.Dimensions {
	p := u.PopupList()
	first := min(p.Scroll, len(rows))
	last := min(first+cpuPanelRows, len(rows))
	m := op.Record(gtx.Ops)
	kids := make([]layout.FlexChild, 0, last-first)
	for i := first; i < last; i++ {
		r := rows[i]
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ClickRow(gtx, &p.Clicks[i], "cpu-panel:"+r.id, i == p.Selected, cpuRowHeight, func(gtx layout.Context) layout.Dimensions {
				return u.cpuPanelRow(gtx, r, load.Share(r.cpu))
			})
		}))
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	call := m.Stop()
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.cpuRowsTag)
	call.Add(gtx.Ops)
	area.Pop()
	below := rows[last:]
	if len(below) == 0 {
		return dims
	}
	func() {
		defer op.Offset(image.Pt(0, dims.Size.Y)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(dims.Size.X, gtx.Dp(cpuMoreHeight)))
		u.cpuPanelMore(gtx, load, below, more)
	}()
	return layout.Dimensions{Size: image.Pt(dims.Size.X, dims.Size.Y+gtx.Dp(cpuMoreHeight))}
}

func (u *CPU) cpuPanelMore(gtx layout.Context, load perf.MacLoad, below []cpuRow, more *widget.Clickable) layout.Dimensions {
	var sum float64
	for _, r := range below {
		sum += r.cpu
	}
	what, verb := fmt.Sprintf("%d more agents and tabs", len(below)), " use "
	if len(below) == 1 {
		what, verb = "1 more agent or tab", " uses "
	}
	use := verb + macPercent(load.Share(sum)) + " of the Mac"
	return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.QuietControl(gtx, more, "cpu-panel:more", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(14)
								return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↓").Layout(gtx)
							}),
							kit.Hspace(theme.Pad),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, what).Layout),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, use).Layout),
						)
					})
				})
			})
		})
	})
}

func (u *CPU) cpuPanelRow(gtx layout.Context, r cpuRow, share float64) layout.Dimensions {
	return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				slot := gtx.Dp(14)
				gtx.Constraints = layout.Exact(image.Pt(slot, slot))
				if r.agent != nil {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.DotSized(gtx, u.State().AgentStatus(r.agent), false, theme.DotSmall)
					})
				}
				px := gtx.Dp(kit.BadgeGlyph)
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					u.Strokes.Glyph(gtx, kit.StrokePrompt, px, kit.BadgeStrokeWidth(px), theme.TextDim)
					return layout.Dimensions{Size: image.Pt(px, px)}
				})
			}),
			kit.Hspace(theme.Pad),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				title := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, r.title)
				title.MaxLines = 1
				detail := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.detail)
				detail.MaxLines = 1
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title.Layout), layout.Rigid(detail.Layout))
			}),
			kit.Hspace(12),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, macPercent(share)).Layout),
		)
	})
}

func (u *CPU) cpuPlainRow(gtx layout.Context, id, title, detail string, share float64) layout.Dimensions {
	return layout.Inset{Left: 14 + 14 + theme.Pad, Right: 14, Top: 3, Bottom: 3}.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				t := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, title)
				t.MaxLines = 1
				d := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
				d.MaxLines = 1
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(t.Layout), layout.Rigid(d.Layout))
			}),
			kit.Hspace(12),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, macPercent(share)).Layout),
		)
	}))
}
