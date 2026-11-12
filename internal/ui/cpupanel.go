package ui

import (
	"fmt"
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	cpuPanelWidth unit.Dp = 440
	cpuPanelRows          = 8
)

func (u *UI) macBusyStatus(gtx layout.Context, click *widget.Clickable) layout.Dimensions {
	if u.perf == nil {
		return layout.Dimensions{}
	}
	load, busy := u.perf.Store().MacBusy()
	if !busy {
		return layout.Dimensions{}
	}
	if click.Clicked(gtx) {
		u.openCPUPanel()
	}
	return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.quietControl(gtx, click, "status:mac-busy", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(badgeGlyph)
					u.cpuChip(gtx, px)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				hspace(4),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Mac busy").Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · "+macPercent(load.OfMac())).Layout),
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

func (u *UI) cpuPanelRows() []cpuRow {
	ranked := u.heatRanked()
	rows := make([]cpuRow, 0, min(len(ranked), cpuPanelRows))
	for _, r := range ranked {
		if len(rows) == cpuPanelRows {
			break
		}
		title, kind := u.terminalTitle(r.ID)
		row := cpuRow{id: r.ID, title: title, cpu: r.CPU, sandboxed: r.Sandboxed}
		if ag, ok := u.state.AgentForPane(core.ID(r.ID)); ok {
			row.agent = &ag
		}
		where := kind
		if _, wt, _, ok := u.state.Pane(core.ID(r.ID)); ok && row.agent != nil {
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

func (u *UI) busiestProgram(terminal string) string {
	ps := u.cpuPrograms(terminal, 1)
	if len(ps) == 0 {
		return ""
	}
	text := cutMiddle(ps[0].text, cpuTipLetters)
	if ps[0].n > 1 {
		text += fmt.Sprintf(" ×%d processes", ps[0].n)
	}
	return text
}

func (u *UI) openCPUPanel() {
	if u.perf == nil {
		return
	}
	u.popup = popupState{kind: popupCPU}
}

func (u *UI) layoutCPUPanel(gtx layout.Context) {
	p := &u.popup
	if u.perf == nil {
		u.closePopup()
		return
	}
	rows := u.cpuPanelRows()
	p.entries = p.entries[:0]
	for _, r := range rows {
		p.entries = append(p.entries, switcherEntry{id: r.id, label: r.title})
	}
	for len(p.clicks) < len(rows)+1 {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	n := len(rows)
	if p.selected >= n {
		p.selected = max(n-1, 0)
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.tag},
			key.Filter{Focus: &p.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.tag, Name: key.NameReturn},
			key.Filter{Focus: &p.tag, Name: key.NameEscape},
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
			u.escape()
			return
		case key.NameDownArrow:
			if n > 0 {
				p.selected = (p.selected + 1) % n
			}
		case key.NameUpArrow:
			if n > 0 {
				p.selected = (p.selected - 1 + n) % n
			}
		case key.NameReturn:
			if n > 0 {
				u.goToCPURow(rows[p.selected])
			}
			return
		}
	}
	for i := range rows {
		if p.clicks[i].Clicked(gtx) {
			u.goToCPURow(rows[i])
			return
		}
	}
	openPerf := &p.clicks[n]
	if openPerf.Clicked(gtx) {
		u.closePopup()
		u.sink.Push(core.OpenPerformance{})
		return
	}
	load, _ := u.perf.Store().MacLoad()
	inset := layout.Inset{Bottom: theme.StatusBarHeight + 6, Right: 160}
	u.overlayAt(gtx, layout.SE, inset, int(cpuPanelWidth), "popup:cpu", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		return u.cpuPanelBody(gtx, load, rows, openPerf)
	})
}

func (u *UI) goToCPURow(r cpuRow) {
	u.closePopup()
	if r.agent != nil {
		u.sink.Push(core.FocusAgent{ID: r.agent.ID})
		return
	}
	tab, ok := u.state.TabOfPane(core.ID(r.id))
	if !ok {
		return
	}
	u.sink.Push(core.SelectTab{ID: tab.ID})
	if len(tab.Panes) > 1 {
		u.sink.Push(core.FocusPane{PaneID: core.ID(r.id)})
	}
}

func (u *UI) cpuPanelBody(gtx layout.Context, load perf.MacLoad, rows []cpuRow, openPerf *widget.Clickable) layout.Dimensions {
	p := &u.popup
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
					layout.Rigid(labelledBox("cpu-panel:head", u.label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout)),
					layout.Rigid(layout.Spacer{Height: 2}.Layout),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub).Layout),
				)
			})
		}),
		u.cpuSection("In bento"),
	}
	inBento := 0.0
	for i, r := range rows {
		if !r.sandboxed {
			inBento += r.cpu
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.clickRow(gtx, &p.clicks[i], "cpu-panel:"+r.id, i == p.selected, unit.Dp(38), func(gtx layout.Context) layout.Dimensions {
				return u.cpuPanelRow(gtx, r, load.Share(r.cpu))
			})
		}))
	}
	if len(rows) == 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 2, Bottom: 4}.Layout(gtx, labelledBox("cpu-panel:none",
				u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "No terminal uses more than 1% of a core.").Layout))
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
	rest := max(load.CPU-inBento-load.Engine-load.Bento, 0)
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.cpuPlainRow(gtx, "cpu-panel:rest", "Everything else on the Mac", "not bento's: Activity Monitor names it", load.Share(rest))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, hline(theme.BorderLight))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, openPerf, "cpu-panel:open-performance", "Open Performance")
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↑↓ ↩ go to it · esc close").Layout),
				)
			})
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) cpuSection(title string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 2}.Layout(gtx,
			u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout)
	})
}

func (u *UI) cpuPanelRow(gtx layout.Context, r cpuRow, share float64) layout.Dimensions {
	return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				slot := gtx.Dp(14)
				gtx.Constraints = layout.Exact(image.Pt(slot, slot))
				if r.agent != nil {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.dotSized(gtx, u.state.AgentStatus(r.agent), false, theme.DotSmall)
					})
				}
				px := gtx.Dp(badgeGlyph)
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					u.strokes.glyph(gtx, strokePrompt, px, badgeStrokeWidth(px), theme.TextDim)
					return layout.Dimensions{Size: image.Pt(px, px)}
				})
			}),
			hspace(theme.Pad),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				title := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, r.title)
				title.MaxLines = 1
				detail := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.detail)
				detail.MaxLines = 1
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title.Layout), layout.Rigid(detail.Layout))
			}),
			hspace(12),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.Text, macPercent(share)).Layout),
		)
	})
}

func (u *UI) cpuPlainRow(gtx layout.Context, id, title, detail string, share float64) layout.Dimensions {
	return layout.Inset{Left: 14 + 14 + theme.Pad, Right: 14, Top: 3, Bottom: 3}.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				t := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, title)
				t.MaxLines = 1
				d := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
				d.MaxLines = 1
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(t.Layout), layout.Rigid(d.Layout))
			}),
			hspace(12),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, macPercent(share)).Layout),
		)
	}))
}
