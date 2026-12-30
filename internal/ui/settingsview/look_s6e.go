package settingsview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) toolWord(p *SpacePage, key string, extra func() []menus.MenuItem) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v, ok := p.S.Value(key)
		if !ok {
			if row, found := spacesettings.Find(key); found {
				v = spacesettings.Value{Key: key, Row: row}
			} else {
				v = spacesettings.Value{Key: key}
			}
		}
		src := v.Source
		if src == spacesettings.Default {
			src = spacesettings.You
			if p.D.SaveFor().Project {
				src = spacesettings.Team
			}
		}
		word := src.Pill()
		return u.sourceWord(gtx, "word:tool:"+string(p.Sp.ID)+":"+key, "setting-tag:"+key+":"+sourceID(src), word, func() []menus.MenuItem {
			var base []menus.MenuItem
			if v.Source != spacesettings.Default {
				base = u.spaceWordItems(p, v, key, nil)
			} else {
				head := "In " + p.Sp.Name + "'s space.local.yml"
				if src == spacesettings.Team {
					head = "In " + p.Sp.Name + "'s space.yml"
				}
				base = []menus.MenuItem{menuHead("word-head:"+key, head)}
			}
			more := extra()
			out := make([]menus.MenuItem, 0, len(base)+len(more)+1)
			out = append(out, base[0])
			out = append(out, more...)
			if len(base) > 1 {
				out = append(out, base[1:]...)
			}
			return out
		})
	}
}

func (u *SettingsView) toolControl(name, id string, ed *widget.Editor, beside, newer string, update *widget.Clickable, own bool, ownSpec string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(toolSpecWidth), gtx.Dp(toolSpecWidth)
				if own {
					return u.Area("field:"+id+":own", func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, ownSpec).Layout)
					})(gtx)
				}
				return u.plainField(gtx, "field:"+id, ed, "latest", true)
			}),
			kit.Hspace(10),
			layout.Rigid(u.Area("tool-version:"+name, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, beside)
				l.MaxLines = 1
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if newer == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.rowButton(gtx, update, "btn:tool-update:"+name, "Update to "+newer)
				})
			}),
		)
	}
}

func problemLine(id, why string, u *SettingsView) layout.Widget {
	if why == "" {
		return nil
	}
	return u.Area(id, u.NoteColour(why, theme.Danger))
}

func (u *SettingsView) packageChip(gtx layout.Context, c *widget.Clickable, id, name string) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := u.Chip(gtx, c, id, name+"  ×", false)
	call := m.Stop()
	kit.ThingChipFace(gtx, d.Size, name == u.Settings.Win.Sp.image.notFound)
	call.Add(gtx.Ops)
	return d
}

func (u *SettingsView) toolControlToday(gtx layout.Context, name, id string, ed *widget.Editor, today, newer string, update *widget.Clickable, own bool, ownSpec string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(toolSpecWidth), gtx.Dp(toolSpecWidth)
			if own {
				return u.Area("field:"+id+":own", func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, ownSpec).Layout)
				})(gtx)
			}
			return u.plainField(gtx, "field:"+id, ed, "latest", true)
		}),
		kit.Hspace(10),
		layout.Rigid(u.Area("tool-today:"+name, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, today)
			l.MaxLines = 1
			return l.Layout(gtx)
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if newer == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.rowButton(gtx, update, "btn:tool-update:"+name, "Update to "+newer)
			})
		}),
	)
}

func lowerAfterYour(s string) string {
	if len(s) > 0 && s[0] == 'Y' {
		return "y" + s[1:]
	}
	return s
}

func (u *SettingsView) packageChips(gtx layout.Context, cs []pkgControls) layout.Dimensions {
	maxW, gap := gtx.Constraints.Max.X, gtx.Dp(6)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	x, y, rowH, width := 0, 0, 0, 0
	for i := range cs {
		c := &cs[i]
		m := op.Record(gtx.Ops)
		d := u.Chip(cgtx, c.remove, c.removeID, c.chip, false)
		call := m.Stop()
		if x > 0 && x+d.Size.X > maxW {
			x, y, rowH = 0, y+rowH+gap, 0
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		kit.ThingChipFace(gtx, d.Size, c.name == u.Settings.Win.Sp.image.notFound)
		call.Add(gtx.Ops)
		st.Pop()
		rowH, width = max(rowH, d.Size.Y), max(width, x+d.Size.X)
		x += d.Size.X + gap
	}
	return layout.Dimensions{Size: image.Pt(width, y+rowH)}
}

func (u *SettingsView) plainField(gtx layout.Context, id string, ed *widget.Editor, placeholder string, mono bool) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	u.TextField(ed, uiview.AreaPane)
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
					es := material.Editor(u.Th.Theme, ed, placeholder)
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
