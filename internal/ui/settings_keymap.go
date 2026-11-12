package ui

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type presetUndo struct {
	preset    string
	overrides map[keymap.Action]*string
	lost      []string
}

func (u *UI) stagedOverrides() map[keymap.Action]*string {
	s := &u.settings
	out := map[keymap.Action]*string{}
	if s.preset == u.km().Preset {
		for a, c := range u.state.Settings.Keybindings {
			out[keymap.Action(a)] = &c
		}
	}
	for a, c := range s.pending {
		out[a] = c
	}
	return out
}

func (u *UI) pickPreset(name string) {
	s := &u.settings
	if name == s.preset {
		return
	}
	if was := s.presetWas; was != nil && was.preset == name {
		u.undoPreset()
		return
	}
	km := u.stagedKeymap()
	var lost []string
	for _, info := range keymap.Actions {
		if !km.IsDefault(info.ID) {
			lost = append(lost, info.Label)
		}
	}
	if len(lost) > 0 {
		s.presetWas = &presetUndo{preset: s.preset, overrides: u.stagedOverrides(), lost: lost}
	}
	s.preset = name
	s.pending = map[keymap.Action]*string{}
}

func (u *UI) undoPreset() {
	s := &u.settings
	if s.presetWas == nil {
		return
	}
	s.preset, s.pending = s.presetWas.preset, s.presetWas.overrides
	s.presetWas = nil
}

func presetLost(preset string, lost []string) string {
	const shown = 3
	names := lost
	more := ""
	if len(names) > shown {
		names, more = names[:shown], " and "+plural(len(lost)-shown, "other", "others")
	}
	if len(lost) == 1 {
		return preset + " starts without your custom shortcut for " + names[0] + ": picking it drops it, ⌘Z brings it back."
	}
	return preset + " starts without your " + plural(len(lost), "custom shortcut", "custom shortcuts") + " (" + strings.Join(names, ", ") + more + "): picking it drops them, ⌘Z brings them back."
}

func (u *UI) keymapPage(gtx layout.Context, km keymap.Keymap) layout.Dimensions {
	s := &u.settings
	s.presetMenu.area.Activation = pointer.ButtonPrimary
	s.presetMenu.area.AbsolutePosition = true
	s.presetBtn.Clicked(gtx)
	if s.presetBack.Clicked(gtx) {
		u.undoPreset()
		km = u.stagedKeymap()
	}
	var presetItems []menuItem
	for _, name := range keymap.PresetNames() {
		presetItems = append(presetItems, menuItem{id: "preset:" + strings.ToLower(strings.ReplaceAll(name, " ", "-")), label: name, action: func() { u.pickPreset(name) }})
	}
	for {
		if _, ok := s.search.Update(gtx); !ok {
			break
		}
	}
	query := strings.ToLower(strings.TrimSpace(s.search.Text()))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Keymap").Layout),
		vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Keymap:").Layout),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(220)
					return s.presetMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
						return s.presetBtn.Layout(gtx, labelled("settings:preset", func(gtx layout.Context) layout.Dimensions {
							return u.inputBox(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, s.preset).Layout),
									layout.Flexed(1, layout.Spacer{}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, u.icons.dropdown, theme.IconChevron) }),
								)
							})
						}))
					}, presetItems)
				}),
				hspace(16),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &s.resetAll, "settings:reset-all", "Reset All to Default", theme.TextSize)
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Press the prefix key first for a prefix shortcut").Layout),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			was := s.presetWas
			if was == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.area("keymap:preset-lost", u.noteColour(presetLost(s.preset, was.lost), theme.StatusColor(core.Working)))),
					hspace(12),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &s.presetBack, "keymap:preset-undo", "Undo")
					}),
				)
			})
		}),
		vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.inputBox(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := u.editor(&s.search, "Search actions")
				es.Font = theme.FontUI
				es.TextSize = theme.TextSize
				es.Color = theme.Text
				es.HintColor = theme.TextFaint
				return u.area("settings:search", es.Layout)(gtx)
			})
		}),
		vspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.keymapRows(gtx, km, query)
		}),
	)
}

func (u *UI) keymapRows(gtx layout.Context, km keymap.Keymap, query string) layout.Dimensions {
	s := &u.settings
	type line struct {
		group string
		info  keymap.Info
	}
	var lines []line
	for _, group := range keymap.Groups() {
		var matched []keymap.Info
		for _, info := range keymap.InGroup(group) {
			if query == "" || strings.Contains(strings.ToLower(info.Label), query) || strings.Contains(strings.ToLower(km.Hint(info.ID)), query) {
				matched = append(matched, info)
			}
		}
		if len(matched) == 0 {
			continue
		}
		lines = append(lines, line{group: group})
		for _, info := range matched {
			lines = append(lines, line{info: info})
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
			fillRoundRect(gtx, gtx.Constraints.Min, theme.Bg, gtx.Dp(theme.Radius))
			u.strokes.rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, theme.BorderLight)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			height := gtx.Constraints.Max.Y
			next, y := s.list.Position.First, -s.list.Position.Offset
			return layoutList(gtx, &s.list.List, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				l := lines[i]
				var dims layout.Dimensions
				if l.group != "" {
					dims = layout.Inset{Left: 12, Top: 8, Bottom: 2}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, l.group).Layout)
				} else {
					over := i == next && y+gtx.Dp(theme.MenuRowHeight)+gtx.Dp(captureHeight) > height
					dims = u.keymapRow(gtx, km, l.info, over)
				}
				if i == next {
					next, y = next+1, y+dims.Size.Y
				}
				return dims
			})
		},
	)
}

const captureHeight = 230

func (u *UI) keymapRow(gtx layout.Context, km keymap.Keymap, info keymap.Info, over bool) layout.Dimensions {
	s := &u.settings
	r := u.settingsRow(info.ID)
	modified := !km.IsDefault(info.ID)
	f := theme.FontUI
	if modified {
		f = theme.FontUIMedium
	}
	chord := km.Hint(info.ID)
	if info.ID == keymap.SearchEverywhere {
		chord = "⇧⇧"
	}
	orphan := chord == "" && km.Chord(info.ID).Prefix
	capturing := s.capturing && s.capture.action == info.ID
	dims := u.clickRow(gtx, &r.cell, "keymap-row:"+string(info.ID), capturing, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 24, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(f, theme.TextSize, theme.Text, info.Label).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !modified {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.dotSized(gtx, core.Working, false, 6)
					})
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !modified || !r.cell.Hovered() {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &r.reset, "keymap-reset:"+string(info.ID), "Reset", theme.TextSizeSmall)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(70)
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, info.Scope.String()).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(80)
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if orphan {
							return u.area("keymap-orphan:"+string(info.ID), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "needs Prefix Key").Layout)(gtx)
						}
						if chord == "" {
							return u.label(theme.FontUI, theme.TextSize, theme.TextFaint, "—").Layout(gtx)
						}
						return u.keycap(gtx, chord)
					})
				}),
			)
		})
	})
	if capturing {
		u.captureAtRow(gtx, dims.Size, over)
	}
	return dims
}

func (u *UI) keycap(gtx layout.Context, s string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
			fillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(theme.Radius))
			u.strokes.rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, theme.BorderLight)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, s).Layout)
		},
	)
}

func (u *UI) captureInput(gtx layout.Context) {
	s := &u.settings
	if !s.capturing {
		return
	}
	c := &s.capture
	km := u.stagedKeymap()
	if !gtx.Source.Focused(&s.captTag) {
		gtx.Execute(key.FocusCmd{Tag: &s.captTag})
	}
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand | key.ModSuper
	_, conflict := c.conflict(km)
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &s.captTag}, key.Filter{Focus: &s.captTag, Optional: mods}, key.Filter{Focus: &s.captTag, Name: key.NameTab, Optional: mods}, key.Filter{Focus: &s.captTag, Name: key.NameEscape, Optional: mods})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok {
			continue
		}
		switch c.handle(e) {
		case captureCancel:
			s.capturing = false
			return
		case captureAssign:
			if _, has := c.conflict(km); has {
				break
			}
			u.commitCapture(false)
			return
		}
	}
	if s.captureNo.Clicked(gtx) {
		s.capturing = false
		return
	}
	if s.captureRm.Clicked(gtx) {
		c.chord, c.cleared = keymap.Chord{}, true
		u.commitCapture(false)
		return
	}
	if s.captureOK.Clicked(gtx) && (!c.chord.IsZero() || c.cleared) && !conflict {
		u.commitCapture(false)
		return
	}
	if s.leave.Clicked(gtx) {
		s.capturing = false
		return
	}
	if s.reassign.Clicked(gtx) {
		u.commitCapture(true)
		return
	}
}

func (u *UI) captureAtRow(gtx layout.Context, row image.Point, over bool) {
	s := &u.settings
	s.captureAt = gtx.Now
	width := min(gtx.Dp(420), row.X)
	measure := op.Record(gtx.Ops)
	pgtx := gtx
	pgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Dp(600))}
	dims := u.surface(pgtx, 6, u.area("capture", u.captureBody))
	box := measure.Stop()

	at := op.Record(gtx.Ops)
	far := gtx.Dp(8000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.area("capture:scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(2*far, 2*far)}
	})(gtx)
	scrim.Pop()
	gap := gtx.Dp(4)
	y := row.Y + gap
	if over {
		y = -dims.Size.Y - gap
	}
	op.Offset(image.Pt(row.X-dims.Size.X-gtx.Dp(12), y)).Add(gtx.Ops)
	box.Add(gtx.Ops)
	op.Defer(gtx.Ops, at.Stop())
}

func (u *UI) layoutCapture(gtx layout.Context) {
	s := &u.settings
	if !s.capturing || s.captureAt.Equal(gtx.Now) {
		return
	}
	u.overlay(gtx, layout.Center, 0, 420, "capture", u.captureBody)
}

func (u *UI) captureBody(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	c := &s.capture
	km := u.stagedKeymap()
	conflictAction, conflict := c.conflict(km)
	info, _ := keymap.Lookup(c.action)
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &s.captTag)
	return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Keyboard Shortcut").Layout),
			vspace(10),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Press the shortcut for "+info.Label).Layout),
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h := gtx.Dp(44)
				gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, h)
				return u.box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						switch {
						case c.awaiting:
							return u.area("capture:chord", func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, c.prefix.String()+" …") })(gtx)
						case c.cleared && c.chord.IsZero():
							return u.label(theme.FontUI, theme.TextSize, theme.TextDim, "no shortcut").Layout(gtx)
						case c.chord.IsZero():
							return u.label(theme.FontUI, theme.TextSize, theme.TextFaint, "waiting for keys…").Layout(gtx)
						}
						return u.area("capture:chord", func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, km.Format(c.chord)) })(gtx)
					})
				})
			}),
			vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !conflict {
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↩ assign · ⌫ remove current · Esc cancel").Layout(gtx)
				}
				other, _ := keymap.Lookup(conflictAction)
				return u.area("capture:conflict", u.noteColour(km.Format(c.chord)+" is already assigned to "+other.Label+". Reassign it to "+info.Label+" and leave "+other.Label+" without a shortcut?", theme.StatusColor(core.Working)))(gtx)
			}),
			vspace(14),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if conflict {
							return u.button(gtx, &s.leave, "capture:leave", "Leave", false)
						}
						return u.button(gtx, &s.captureNo, "capture:cancel", "Cancel", false)
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if conflict {
							return u.button(gtx, &s.reassign, "capture:reassign", "Reassign", true)
						}
						return u.button(gtx, &s.captureRm, "capture:remove", "Remove", false)
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if conflict {
							return layout.Dimensions{}
						}
						return u.button(gtx, &s.captureOK, "capture:ok", "OK", true)
					}),
				)
			}),
		)
	})
}

func (u *UI) commitCapture(reassign bool) {
	s := &u.settings
	c := &s.capture
	km := u.stagedKeymap()
	if reassign {
		if other, ok := c.conflict(km); ok {
			empty := ""
			s.pending[other] = &empty
		}
	}
	enc := c.chord.Encode()
	s.pending[c.action] = &enc
	if keymap.Presets[s.preset][c.action] == c.chord {
		s.pending[c.action] = nil
	}
	s.capturing = false
}
