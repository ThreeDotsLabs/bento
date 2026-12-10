package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type sheetState struct {
	btn     [16]widget.Clickable
	seg     [8]widget.Clickable
	on, off widget.Bool
	step    widget.Editor
}

var compSheet = func() *sheetState {
	s := &sheetState{}
	s.on.Value = true
	s.step.SetText("16")
	return s
}()

func (u *UI) LayoutComponentSheet(gtx layout.Context) {
	size := gtx.Constraints.Max
	half := size.X / 2
	kit.FillRect(gtx, size, theme.Popup)
	kit.FillRectAt(gtx, image.Rect(half, 0, size.X, size.Y), theme.Bg)
	for i, name := range []string{"On a surface (sheet, card, Settings)", "On a pane"} {
		func() {
			gtx := gtx
			gtx.Constraints = layout.Exact(image.Pt(half, size.Y))
			if i == 1 {
				gtx = kit.OnPane(gtx)
			}
			defer opOffset(gtx, image.Pt(i*half, 0))()
			layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.compRows(name, i)...)
			})
		}()
	}
}

func (u *UI) sheetWords(s string, size unit.Sp, c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, size, c, s)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
}

func (u *UI) sheetFace(w, h unit.Dp, words string, ink color.NRGBA, face func(gtx layout.Context, size image.Point)) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(w), gtx.Dp(h))
		face(gtx, size)
		gtx.Constraints = layout.Exact(size)
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return u.sheetWords(words, theme.TextSizeSmall, ink)(gtx)
		})
		return layout.Dimensions{Size: size}
	}
}

func (u *UI) compRow(name string, cells ...layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(120)
				gtx.Constraints.Max.X = gtx.Dp(120)
				return u.sheetWords(name, theme.TextSizeSmall, theme.TextDim)(gtx)
			})}
			for _, c := range cells {
				children = append(children, layout.Rigid(c), kit.Hspace(10))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *UI) compRows(name string, col int) []layout.FlexChild {
	s := compSheet
	id := func(n string) string { return "sheet:" + n + ":" + name }
	b := func(i int) *widget.Clickable { return &s.btn[col*8+i] }
	button := func(i int, label string, kind kit.ButtonKind, size kit.ButtonSize) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.ButtonWith(gtx, b(i), id(label), kind, size, u.ButtonLabel(size, label))
		}
	}
	field := func(h unit.Dp, words string, edge color.NRGBA) layout.Widget {
		ink := theme.Text
		if words == "placeholder" {
			ink = theme.TextFaint
		}
		return u.sheetFace(120, h, words, ink, func(gtx layout.Context, size image.Point) { u.FieldFace(gtx, size, edge) })
	}
	segs := func(small bool, base int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			btns := []*widget.Clickable{&s.seg[col*4+base], &s.seg[col*4+base+1]}
			labels, ids := []string{"Only me", "The team"}, []string{id("s1"), id("s2")}
			if small {
				return u.SegmentedSmall(gtx, id("segs"), btns, labels, ids, 0)
			}
			return u.Segmented(gtx, id("seg"), btns, labels, ids, 0)
		}
	}
	rowH := theme.ControlRowH
	return []layout.FlexChild{
		layout.Rigid(u.sheetWords(name, theme.TextSize, theme.Text)),
		kit.Vspace(14),
		u.compRow("Button, sheet", button(0, "Cancel", kit.ButtonPlain, kit.ButtonRegular), button(1, "Save All", kit.ButtonPrimary, kit.ButtonRegular), button(2, "Delete", kit.ButtonDanger, kit.ButtonRegular),
			func(gtx layout.Context) layout.Dimensions { return u.DisabledButton(gtx, id("off"), "Run 5 Steps", "") }),
		u.compRow("Button, bar and row", button(3, "Close", kit.ButtonPlain, kit.ButtonSmall), button(4, "Resume All", kit.ButtonPrimary, kit.ButtonSmall)),
		u.compRow("Field, sheet", field(theme.ControlSheetH, "value", theme.BorderLight), field(theme.ControlSheetH, "placeholder", theme.BorderLight), field(theme.ControlSheetH, "keyboard", theme.Accent), field(theme.ControlSheetH, "problem", theme.Danger)),
		u.compRow("Field, page row", field(rowH, "value", theme.BorderLight), field(rowH, "keyboard", theme.Accent)),
		u.compRow("Field, several lines",
			u.sheetFace(220, 72, "at rest", theme.Text, func(gtx layout.Context, size image.Point) { u.AreaFace(gtx, size, theme.BorderLight) }),
			u.sheetFace(220, 72, "keyboard", theme.Text, func(gtx layout.Context, size image.Point) { u.AreaFace(gtx, size, theme.Accent) })),
		u.compRow("Pop-up",
			u.sheetFace(150, rowH, "All sources  ⌄", theme.Text, func(gtx layout.Context, size image.Point) { kit.PopFace(gtx, size, false, false) }),
			u.sheetFace(150, rowH, "under the pointer", theme.Text, func(gtx layout.Context, size image.Point) { kit.PopFace(gtx, size, true, false) }),
			u.sheetFace(150, rowH, "pressed", theme.Text, func(gtx layout.Context, size image.Point) { kit.PopFace(gtx, size, true, true) })),
		u.compRow("Pop-up, bar", func(gtx layout.Context) layout.Dimensions {
			gtx = kit.OnBar(gtx)
			pop := func(words string, over, held bool) layout.FlexChild {
				return layout.Rigid(u.sheetFace(130, theme.ControlBarH, words, theme.Text, func(gtx layout.Context, size image.Point) { kit.PopFace(gtx, size, over, held) }))
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							pop("All Spaces  ⌄", false, false), kit.Hspace(8), pop("under the pointer", true, false), kit.Hspace(8), pop("pressed", true, true))
					})
				})
		}),
		u.compRow("Segments", segs(false, 0), segs(true, 2)),
		u.compRow("Stepper", func(gtx layout.Context) layout.Dimensions {
			return u.Stepper(gtx, id("step"), &s.step, "", 1, 1, 64, "")
		}),
		u.compRow("Switch",
			func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, id("sw-on"), &s.on) },
			func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, id("sw-off"), &s.off) }),
		u.compRow("Check box",
			func(gtx layout.Context) layout.Dimensions { return u.CheckFace(gtx, nil, false, false, false) },
			func(gtx layout.Context) layout.Dimensions { return u.CheckFace(gtx, nil, false, true, false) },
			func(gtx layout.Context) layout.Dimensions { return u.CheckFace(gtx, nil, true, false, false) },
			func(gtx layout.Context) layout.Dimensions { return u.CheckFace(gtx, nil, false, false, true) },
			func(gtx layout.Context) layout.Dimensions { return u.CheckFace(gtx, nil, true, false, true) }),
		u.compRow("One of several",
			func(gtx layout.Context) layout.Dimensions { return u.RadioFace(gtx, false, false) },
			func(gtx layout.Context) layout.Dimensions { return u.RadioFace(gtx, true, false) },
			func(gtx layout.Context) layout.Dimensions { return u.RadioFace(gtx, false, true) },
			func(gtx layout.Context) layout.Dimensions { return u.RadioFace(gtx, true, true) }),
		u.compRow("Choice",
			u.sheetFace(140, 40, "at rest", theme.Text, func(gtx layout.Context, size image.Point) { kit.ChoiceFace(gtx, size, false, false) }),
			u.sheetFace(140, 40, "pointer", theme.Text, func(gtx layout.Context, size image.Point) { kit.ChoiceFace(gtx, size, false, true) }),
			u.sheetFace(140, 40, "chosen", theme.Text, func(gtx layout.Context, size image.Point) { kit.ChoiceFace(gtx, size, true, false) })),
		u.compRow("Chip",
			u.sheetFace(70, 20, "Path", theme.TextDim, func(gtx layout.Context, size image.Point) { kit.ChipFace(gtx, size, false, false, false) }),
			u.sheetFace(70, 20, "pointer", theme.TextDim, func(gtx layout.Context, size image.Point) { kit.ChipFace(gtx, size, false, true, false) }),
			u.sheetFace(70, 20, "chosen", theme.Text, func(gtx layout.Context, size image.Point) { kit.ChipFace(gtx, size, true, false, false) })),
		u.compRow("Tag, key",
			u.sheetFace(48, 16, "local", theme.Accent, func(gtx layout.Context, size image.Point) { kit.TagFace(gtx, size, theme.Accent) }),
			u.sheetFace(48, 16, "Beta", theme.BetaInk, func(gtx layout.Context, size image.Point) { kit.TagFace(gtx, size, theme.BetaInk) }),
			u.sheetFace(48, 16, "failed", theme.Danger, func(gtx layout.Context, size image.Point) { kit.TagFace(gtx, size, theme.Danger) }),
			u.sheetFace(40, 16, "Esc", theme.TextDim, func(gtx layout.Context, size image.Point) { kit.KeyFace(gtx, size) }),
			u.sheetFace(28, 16, keymap.Spell("⌘↩"), theme.TextDim, func(gtx layout.Context, size image.Point) { kit.KeyFace(gtx, size) })),
		u.compRow("Notice",
			u.sheetFace(200, 28, "one line", theme.Text, func(gtx layout.Context, size image.Point) { kit.NoticeFace(gtx, size, theme.Caution) }),
			u.sheetFace(200, 52, "two lines", theme.Text, func(gtx layout.Context, size image.Point) { kit.NoticeFace(gtx, size, theme.Danger) })),
		u.compRow("Box",
			u.sheetFace(200, 32, "at rest", theme.Text, func(gtx layout.Context, size image.Point) { u.BoxFace(gtx, size, theme.BorderLight, color.NRGBA{}) }),
			u.sheetFace(200, 52, "keyboard", theme.Text, func(gtx layout.Context, size image.Point) { u.BoxFace(gtx, size, theme.Accent, color.NRGBA{}) })),
		u.compRow("Group, rows",
			func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(300), gtx.Dp(92))
				kit.GroupFace(gtx, size)
				for i, c := range []color.NRGBA{{}, kit.GroupChosenFill(true), kit.GroupChosenFill(false)} {
					func() {
						defer opOffset(gtx, image.Pt(gtx.Dp(4), gtx.Dp(6+unit.Dp(i)*28)))()
						row := image.Pt(size.X-gtx.Dp(8), gtx.Dp(24))
						if c.A != 0 {
							kit.RowFace(gtx, row, c)
						}
						gtx := gtx
						gtx.Constraints = layout.Exact(row)
						layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 8}.Layout(gtx, u.sheetWords([]string{"a row", "chosen, with the keyboard", "chosen, without"}[i], theme.TextSize, theme.Text))
						})
					}()
				}
				return layout.Dimensions{Size: size}
			}),
		u.compRow("Meter",
			func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(160), gtx.Dp(4))
				kit.MeterFace(gtx, size, 0.35, theme.Accent)
				return layout.Dimensions{Size: size}
			},
			func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(160), gtx.Dp(4))
				kit.MeterFace(gtx, size, 0.9, theme.Danger)
				return layout.Dimensions{Size: size}
			}),
	}
}

func opOffset(gtx layout.Context, at image.Point) func() {
	return op.Offset(at).Push(gtx.Ops).Pop
}
