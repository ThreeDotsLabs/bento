package windowview

import (
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *AgentsView) engineLines(u *WindowView, gtx layout.Context) layout.Dimensions {
	lines := append(u.State().EngineLines(gtx.Now), u.State().ReachLines(u.Now())...)
	if len(lines) == 0 {
		return layout.Dimensions{}
	}
	if v.engines == nil {
		v.engines = map[string]*engineLineState{}
	}
	children := make([]layout.FlexChild, 0, len(lines))
	for _, l := range lines {
		st := v.engines[l.Key]
		if st == nil {
			st = &engineLineState{}
			v.engines[l.Key] = st
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return engineLine(u, gtx, st, l)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

type engineLineState struct {
	buttons [2]widget.Clickable
	dismiss widget.Clickable
	menu    menus.Menu
	tip     kit.Tooltip
}

func EngineLineMenu(push func(core.Command), l core.EngineLine) []menus.MenuItem {
	var out []menus.MenuItem
	for _, a := range l.Actions {
		cmd := a.Cmd
		out = append(out, menus.MenuItem{Id: a.ID, Label: a.Label, Action: func() { push(cmd) }})
	}
	return out
}

func (u *WindowView) RunLineCommand(cmd core.Command) { lineCmd(u, cmd) }

func lineCmd(u *WindowView, cmd core.Command) {
	if _, view := cmd.(core.OpenRemEnvsSettings); view {
		u.RunCommand(cmd)
		return
	}
	u.Sink().Push(cmd)
}

func engineLine(u *WindowView, gtx layout.Context, st *engineLineState, l core.EngineLine) layout.Dimensions {
	for i, a := range l.Actions {
		if i < len(st.buttons) && st.buttons[i].Clicked(gtx) {
			lineCmd(u, a.Cmd)
		}
	}
	if l.WentOn && st.dismiss.Clicked(gtx) {
		u.Sink().Push(core.DismissEngineLine{Key: l.Key})
	}
	if l.Busy || l.Ticks {
		kit.Tick(gtx, time.Second, 60)
	}
	ink := theme.Text
	if l.Amber {
		ink = uiview.SbAmber()
	}
	title := u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, l.Title)
	title.MaxLines = 2
	indent := theme.Dot + theme.Pad
	icon := func(gtx layout.Context) layout.Dimensions {
		switch {
		case l.Busy:
			return u.Spinner(theme.TextDim)(gtx)
		case l.Amber:
			return u.WarningTriangle(gtx, gtx.Dp(theme.Dot))
		case l.WentOn:
			return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.StatusColor(core.Done), "✓").Layout(gtx)
		case l.Silent:
			return u.DotWidget(core.Interrupted, false)(gtx)
		}
		return u.DotWidget(core.Idle, true)(gtx)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		for i, line := range l.Lines {
			lbl := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line)
			lbl.MaxLines = 3
			if i == 0 && l.Hover != "" {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dims := u.HoverArea(gtx, &st.tip, u.Area("agents:engine-why:"+l.Key, lbl.Layout))
					if st.tip.Showing(gtx.Now) && u.Modal() == "" {
						u.TooltipBox(gtx, "tooltip:engine-why:"+l.Key, dims.Size, kit.TipBelow, 360,
							u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, l.Hover).Layout)
					}
					return dims
				}))
				continue
			}
			rows = append(rows, layout.Rigid(lbl.Layout))
		}
		if l.Error != "" {
			lbl := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, l.Error)
			lbl.MaxLines = 4
			rows = append(rows, kit.Vspace(2), layout.Rigid(lbl.Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	buttons := func(gtx layout.Context) layout.Dimensions {
		var row []layout.FlexChild
		for i, a := range l.Actions {
			if i >= len(st.buttons) {
				break
			}
			if i > 0 {
				row = append(row, kit.Hspace(theme.PadSmall))
			}
			c, a := &st.buttons[i], a
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, c, "agents:"+a.ID, a.Label, a.Primary)
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	}
	line := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					rows := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							head := []layout.FlexChild{
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.LabelledBox("agents:engine-mark:"+l.Key, icon)(gtx)
								}),
								kit.Hspace(theme.Pad),
								layout.Flexed(1, title.Layout),
							}
							if l.WentOn {
								head = append(head, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.IconButton(gtx, &st.dismiss, "agents:engine-dismiss", u.Icons().Close, false, 18)
								}))
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, head...)
						}),
					}
					if len(l.Lines) > 0 || l.Error != "" {
						rows = append(rows, kit.Vspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: indent}.Layout(gtx, body)
						}))
					}
					if len(l.Actions) > 0 {
						rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: indent}.Layout(gtx, buttons)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			},
		)
	}
	return st.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Area("agents:engine:"+l.Key, line)(gtx)
	}, func() []menus.MenuItem {
		return EngineLineMenu(func(cmd core.Command) { lineCmd(u, cmd) }, l)
	})
}
