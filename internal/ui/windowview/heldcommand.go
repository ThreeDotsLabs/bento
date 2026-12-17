package windowview

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type heldState struct {
	sheet               asksheet.Sheet
	once, plain         widget.Clickable
	onceMore, plainMore widget.Clickable
	onceMenu, plainMenu menus.Menu
	dots                widget.Clickable
	dotsMenu            menus.Menu
	picked              core.ScriptAnswer
	hasPicked           bool
	file                string
	hasFile             bool
}

func heldAsk(space, command, why, from, in string) asksheet.Ask {
	if from == "" {
		from = spacefile.Project.Rel() + " › agent.command"
	}
	where := "on your Mac, as you"
	if in != "" {
		where = in
	}
	a := asksheet.Ask{ID: "held-command", Title: space + "'s agent command wants to run " + where, Caution: true,
		Rows: []asksheet.Row{
			{ID: "runs", Kind: "Runs", Value: command, Mono: true},
			{ID: "from", Kind: "From", Value: from, Mono: true},
			{ID: "for", Kind: "For", Value: "claude in this tab: nothing has run"},
		}}
	if why != "" {
		a.Fact = "Held here because " + why + "."
	}
	return a
}

func heldOnceItems(st *heldState, space, in string) []menus.MenuItem {
	where := "as you, on your Mac"
	if in != "" {
		where = in
	}
	return []menus.MenuItem{{Id: "held-always", Label: "Always Allow in " + space, Caution: true,
		Line:   "Every agent tab in " + space + " runs this exact text " + where + ", until you revoke it in Settings › " + space + " › Runs on your Mac. A changed text asks again.",
		Action: func() { st.picked, st.hasPicked = core.RunAlways, true }}}
}

func heldPlainItems(st *heldState, space string) []menus.MenuItem {
	return []menus.MenuItem{{Id: "held-plain-space", Label: "Always Plain claude in " + space,
		Line:   "Your agent tabs in " + space + " start plain claude from now on, for you alone (" + spacefile.Mine.Rel() + " gets agent: command: claude), until you change it in Settings › " + space + " › Agent.",
		Action: func() { st.picked, st.hasPicked = core.DontAskAgain, true }}}
}

func heldFileItems(st *heldState, files []string) []menus.MenuItem {
	out := make([]menus.MenuItem, 0, len(files))
	for _, f := range files {
		out = append(out, menus.MenuItem{Id: "held-command:file:" + f, Label: "Open " + PathBase(f), Action: func() { st.file, st.hasFile = f, true }})
	}
	return out
}

func (u *WindowView) plainSplit(gtx layout.Context, main, arrow *widget.Clickable, m *menus.Menu, id, label string, items []menus.MenuItem) layout.Dimensions {
	m.Area.Activation = pointer.ButtonPrimary
	m.Leftward = true
	half := func(c *widget.Clickable, hid string, left bool, content layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.Ringed(gtx, c, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, kit.Labelled(hid, func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							if held, over := u.Held(c, hid), c.Hovered(); held || over {
								r := kit.ControlCorner(gtx, gtx.Constraints.Min.Y)
								rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}}
								if left {
									rr.NW, rr.SW = r, r
								} else {
									rr.NE, rr.SE = r, r
								}
								veil := theme.Text
								veil.A = 0x0a
								if held {
									veil.A = 0x14
								}
								paint.FillShape(gtx.Ops, veil, rr.Op(gtx.Ops))
							}
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						content,
					)
				}))
			})
		}
	}
	in := kit.ButtonInset(kit.ButtonRegular)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.PlainFace(gtx, gtx.Constraints.Min, false, false)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(half(main, id, true, func(gtx layout.Context) layout.Dimensions {
					return in.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, label).Layout)
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					h := gtx.Dp(26)
					kit.FillRect(gtx, image.Pt(1, h), theme.BorderLight)
					return layout.Dimensions{Size: image.Pt(1, h)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return m.Layout(u.MenusOf(), gtx, half(arrow, id+":more", false, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: in.Top, Bottom: in.Bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
						})
					}), items)
				}),
			)
		},
	)
}
