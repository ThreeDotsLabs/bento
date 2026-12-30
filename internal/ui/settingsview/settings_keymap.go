package settingsview

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type presetUndo struct {
	preset    string
	overrides map[keymap.Action]*string
	lost      []string
}

func (u *SettingsView) stagedOverrides() map[keymap.Action]*string {
	s := &u.Settings
	out := map[keymap.Action]*string{}
	if s.preset == u.Km().Preset {
		for a, c := range u.State().Settings.Keybindings {
			out[keymap.Action(a)] = &c
		}
	}
	for a, c := range s.pending {
		out[a] = c
	}
	return out
}

func (u *SettingsView) pickPreset(name string) {
	s := &u.Settings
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

func (u *SettingsView) undoPreset() {
	s := &u.Settings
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
		names, more = names[:shown], " and "+kit.Plural(len(lost)-shown, "other", "others")
	}
	if len(lost) == 1 {
		return preset + " starts without your custom shortcut for " + names[0] + keymap.Spell(": picking it drops it, ⌘Z brings it back.")
	}
	return preset + " starts without your " + kit.Plural(len(lost), "custom shortcut", "custom shortcuts") + " (" + strings.Join(names, ", ") + more + keymap.Spell("): picking it drops them, ⌘Z brings them back.")
}

func (u *SettingsView) keymapPage(gtx layout.Context, km keymap.Keymap) layout.Dimensions {
	s := &u.Settings
	s.presetMenu.Area.Activation = pointer.ButtonPrimary
	s.presetMenu.Area.AbsolutePosition = true
	s.presetBtn.Clicked(gtx)
	if s.presetBack.Clicked(gtx) {
		u.undoPreset()
		km = u.stagedKeymap()
	}
	var presetItems []menus.MenuItem
	for _, name := range keymap.PresetNames() {
		presetItems = append(presetItems, menus.MenuItem{Id: "preset:" + strings.ToLower(strings.ReplaceAll(name, " ", "-")), Label: name, Action: func() { u.pickPreset(name) }})
	}
	for {
		if _, ok := s.search.Update(gtx); !ok {
			break
		}
	}
	if s.keysList.Clicked(gtx) {
		u.ShowKeyboardShortcuts()
		return layout.Dimensions{}
	}
	query := strings.ToLower(strings.TrimSpace(s.search.Text()))
	return u.keymapRows(gtx, km, query, presetItems)
}

func (u *SettingsView) keymapHead(gtx layout.Context, km keymap.Keymap, presetItems []menus.MenuItem) layout.Dimensions {
	s := &u.Settings
	preset := func(gtx layout.Context) layout.Dimensions {
		return s.presetMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Ringed(gtx, &s.presetBtn, gtx.Dp(theme.Radius), u.presetFace)
		}, presetItems)
	}
	reset := u.smallButton(&s.resetAll, "settings:reset-all", "Reset All to Default")
	row := LookRow{ID: "settings:preset", Label: "Keymap", Control: besides(preset, reset)}
	if was := s.presetWas; was != nil {
		row.LineW = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("keymap:preset-lost", u.NoteColour(presetLost(s.preset, was.lost), theme.Text))),
				kit.Hspace(8),
				layout.Rigid(u.smallButton(&s.presetBack, "keymap:preset-undo", "Undo")),
			)
		}
	}
	rows := []LookRow{
		row,
		u.macRow("keymap.key_tips", LookRow{ID: "settings:key-tips", Label: "Key tips", Line: keymap.KeyTipsLine,
			Control: u.boolSwitch("settings:key-tips", &s.views.keyTips)}),
		u.macRow("keymap.held_keys", LookRow{ID: "settings:held-keys", Label: keymap.HeldKeysLabel(), Line: keymap.HeldKeysLine(),
			Control: u.boolSwitch("settings:held-keys", &s.views.heldKeys)}),
		u.keysAsRow(),
	}
	children := make([]layout.FlexChild, 0, len(rows)+2)
	wells := []int{1, 1, 1, 1}
	for i, r := range rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return InWellAt(gtx, wells, i, func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, r) })
		}))
	}
	children = append(children, kit.Vspace(16), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.lookEditor(gtx, "settings:search", &s.search, "Search actions", kit.FieldWords)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &s.keysList, "keymap:keys-list", keysListLink(km), theme.TextSizeNote)
			}),
		)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func keysListLink(km keymap.Keymap) string {
	info, _ := keymap.Lookup(keymap.KeyboardShortcuts)
	if k := km.Hint(keymap.KeyboardShortcuts); k != "" {
		return info.Label + " " + k
	}
	return info.Label
}

func (u *SettingsView) OpenKeymapOn(find string) {
	u.OpenSettingsAt(uiview.PageKeymap)
	u.Settings.search.SetText(find)
	u.Settings.search.SetCaret(len(find), len(find))
}

func (u *SettingsView) keymapRows(gtx layout.Context, km keymap.Keymap, query string, presetItems []menus.MenuItem) layout.Dimensions {
	s := &u.Settings
	type line struct {
		group string
		info  keymap.Info
	}
	lines, wells := []line{{}}, []int{0}
	for i, group := range keymap.Groups() {
		var matched []keymap.Info
		for _, info := range keymap.InGroup(group) {
			if query == "" || strings.Contains(strings.ToLower(info.Label), query) || strings.Contains(strings.ToLower(km.Hint(info.ID)), query) {
				matched = append(matched, info)
			}
		}
		if len(matched) == 0 {
			continue
		}
		lines, wells = append(lines, line{group: group}), append(wells, 0)
		for _, info := range matched {
			lines, wells = append(lines, line{info: info}), append(wells, i+1)
		}
	}
	gtx.Constraints.Min = gtx.Constraints.Max
	height := gtx.Constraints.Max.Y
	next, y := s.list.Position.First, -s.list.Position.Offset
	defer u.scrollEdge(gtx, &s.list.List, pageWall)
	return u.PageList(gtx, &s.list, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Max.X -= gtx.Dp(pageGutter)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		l := lines[i]
		var dims layout.Dimensions
		switch {
		case i == 0:
			dims = u.keymapHead(gtx, km, presetItems)
		case l.group != "":
			dims = layout.Inset{Top: 20}.Layout(gtx, u.lookHeading("keymap-group:"+l.group, l.group, nil))
		default:
			over := i == next && y+gtx.Dp(keymapRowH)+gtx.Dp(captureHeight) > height
			end := unit.Dp(0)
			if i == len(lines)-1 {
				end = pageEnd
			}
			dims = layout.Inset{Bottom: end}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return InWellAt(gtx, wells, i, func(gtx layout.Context) layout.Dimensions { return u.keymapRow(gtx, km, l.info, over) })
			})
		}
		if i == next {
			next, y = next+1, y+dims.Size.Y
		}
		return dims
	})
}

const keymapRowH = tableRowH

const keymapScopeW unit.Dp = 128

const captureHeight = 230

func (u *SettingsView) keymapRow(gtx layout.Context, km keymap.Keymap, info keymap.Info, over bool) layout.Dimensions {
	s := &u.Settings
	r := u.settingsRow(info.ID)
	modified := !km.IsDefault(info.ID)
	chord := km.Hint(info.ID)
	if info.ID == keymap.SearchEverywhere {
		chord = keymap.Spell("⇧⇧")
	}
	orphan := chord == "" && km.Chord(info.ID).Prefix
	capturing := s.Capturing && s.capture.Action == info.ID
	measure := func(w layout.Widget) (op.CallOp, layout.Dimensions) {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Min = image.Point{}
		d := w(g)
		return m.Stop(), d
	}
	chordCall, chordDims := measure(func(gtx layout.Context) layout.Dimensions {
		if orphan {
			return u.Area("keymap-orphan:"+string(info.ID), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Needs Prefix Key").Layout)(gtx)
		}
		if chord == "" {
			ink := theme.TextFaint
			if r.cell.Hovered() {
				ink = theme.Accent
			}
			return u.Area("keymap-set:"+string(info.ID), u.Label(theme.FontUI, theme.TextSizeNote, ink, "Set…").Layout)(gtx)
		}
		return u.Keycap(gtx, chord)
	})
	var wordCall op.CallOp
	var word layout.Dimensions
	if modified {
		wordCall, word = measure(u.Area("keymap-word:"+string(info.ID), func(gtx layout.Context) layout.Dimensions {
			return u.sourceWord(gtx, "word:keymap:"+string(info.ID), "setting-tag:keymap.shortcuts."+string(info.ID)+":you", "", func() []menus.MenuItem {
				return u.keymapWordItems(info)
			})
		}))
	}
	pad := gtx.Dp(lookRowPadX)
	at := pad + (gtx.Constraints.Max.X-2*pad)*58/100
	gap := gtx.Dp(8)
	dims := u.ClickRow(gtx, &r.cell, "keymap-row:"+string(info.ID), capturing, keymapRowH, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := at - gap
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				return layout.Inset{Left: lookRowPadX - theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, info.Label)
					l.MaxLines = 1
					return l.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gap, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				chordCall.Add(gtx.Ops)
				return chordDims
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !modified {
					return layout.Dimensions{}
				}
				return layout.Dimensions{Size: image.Pt(gap+word.Size.X, 0)}
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := min(gtx.Dp(keymapScopeW), gtx.Constraints.Max.X)
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				if info.Scope == keymap.Global {
					return layout.Dimensions{Size: image.Pt(w, 0)}
				}
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "In "+info.Scope.String())
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
		)
	})
	if modified {
		st := op.Offset(image.Pt(at+chordDims.Size.X+gap, (dims.Size.Y-word.Size.Y)/2)).Push(gtx.Ops)
		wordCall.Add(gtx.Ops)
		st.Pop()
	}
	if capturing {
		u.captureAtRow(gtx, dims.Size, over)
	}
	return dims
}

func (u *SettingsView) keymapWordItems(info keymap.Info) []menus.MenuItem {
	s := &u.Settings
	def := keymap.Presets[s.preset][info.ID]
	words := "none"
	if !def.IsZero() {
		words = u.stagedKeymap().Format(def)
	}
	return []menus.MenuItem{
		menuHead("word-head:keymap."+string(info.ID), "Changed from "+s.preset+"'s shortcut"),
		{Id: "keymap-reset:" + string(info.ID), Label: "Reset to Default", Line: s.preset + "'s: " + words, Action: func() { s.pending[info.ID] = nil }},
	}
}

func (u *SettingsView) Keycap(gtx layout.Context, s string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.KeyFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 5, Right: 5, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s).Layout)
		},
	)
}

func (u *SettingsView) CaptureInput(gtx layout.Context) {
	s := &u.Settings
	if !s.Capturing {
		return
	}
	c := &s.capture
	km := u.stagedKeymap()
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand | key.ModSuper
	_, conflict := c.Conflict(km)
	if conflict && !c.Awaiting {
		if u.conflictKeys(gtx) {
			return
		}
	} else if !gtx.Source.Focused(&s.captTag) {
		gtx.Execute(key.FocusCmd{Tag: &s.captTag})
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &s.captTag}, key.Filter{Focus: &s.captTag, Optional: mods}, key.Filter{Focus: &s.captTag, Name: key.NameTab, Optional: mods}, key.Filter{Focus: &s.captTag, Name: key.NameEscape, Optional: mods})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok {
			continue
		}
		switch c.Handle(e) {
		case CaptureCancel:
			s.Capturing = false
			return
		case CaptureAssign:
			if _, has := c.Conflict(km); has {
				break
			}
			u.commitCapture(false)
			return
		}
	}
	if s.captureNo.Clicked(gtx) {
		s.Capturing = false
		return
	}
	if s.captureRm.Clicked(gtx) {
		c.Chord, c.Cleared = keymap.Chord{}, true
		u.commitCapture(false)
		return
	}
	if s.captureOK.Clicked(gtx) && (!c.Chord.IsZero() || c.Cleared) && !conflict {
		u.commitCapture(false)
		return
	}
	if s.leave.Clicked(gtx) {
		s.Capturing = false
		return
	}
	if s.reassign.Clicked(gtx) {
		u.commitCapture(true)
		return
	}
}

func (u *SettingsView) conflictKeys(gtx layout.Context) bool {
	s := &u.Settings
	if !gtx.Source.Focused(&s.leave) && !gtx.Source.Focused(&s.reassign) {
		gtx.Execute(key.FocusCmd{Tag: &s.reassign})
	}
	for _, b := range []*widget.Clickable{&s.leave, &s.reassign} {
		for {
			ev, ok := gtx.Event(
				key.Filter{Focus: b, Name: key.NameLeftArrow},
				key.Filter{Focus: b, Name: key.NameRightArrow},
				key.Filter{Focus: b, Name: key.NameTab, Optional: key.ModShift},
				key.Filter{Focus: b, Name: key.NameEscape},
			)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			if e.Name == key.NameEscape {
				s.Capturing = false
				return true
			}
			other := &s.leave
			if b == &s.leave {
				other = &s.reassign
			}
			gtx.Execute(key.FocusCmd{Tag: other})
		}
	}
	return false
}

func (u *SettingsView) captureAtRow(gtx layout.Context, row image.Point, over bool) {
	s := &u.Settings
	s.captureAt = gtx.Now
	width := min(gtx.Dp(420), row.X)
	measure := op.Record(gtx.Ops)
	pgtx := gtx
	pgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Dp(600))}
	dims := u.Surface(pgtx, 6, u.Area("capture", u.captureBody))
	box := measure.Stop()

	at := op.Record(gtx.Ops)
	far := gtx.Dp(8000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.Area("capture:scrim", func(gtx layout.Context) layout.Dimensions {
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
	kit.Defer(gtx, at.Stop())
}

func (u *SettingsView) LayoutCapture(gtx layout.Context) {
	s := &u.Settings
	if !s.Capturing || s.captureAt.Equal(gtx.Now) {
		return
	}
	if at := s.Win.ShownAt; !at.Empty() {
		defer op.Offset(at.Min).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(at.Size())
	}
	u.Overlay(gtx, layout.Center, 0, 420, "capture", u.captureBody)
}

func (u *SettingsView) captureBody(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	c := &s.capture
	km := u.stagedKeymap()
	conflictAction, conflict := c.Conflict(km)
	info, _ := keymap.Lookup(c.Action)
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &s.captTag)
	return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Keyboard Shortcut").Layout),
			kit.Vspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Press the shortcut for "+info.Label).Layout),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h := gtx.Dp(44)
				gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, h)
				return u.Box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						switch {
						case c.Awaiting:
							return u.Area("capture:chord", func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, c.Prefix.String()+" …") })(gtx)
						case c.Cleared && c.Chord.IsZero():
							return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "no shortcut").Layout(gtx)
						case c.Chord.IsZero():
							return u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "waiting for keys…").Layout(gtx)
						}
						return u.Area("capture:chord", func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, km.Format(c.Chord)) })(gtx)
					})
				})
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !conflict {
					keys := []kit.FootKey{{ID: "remove", Keys: keymap.KeyWord(key.NameDeleteBackward), Word: "Remove"}}
					if prefix := km.Hint(keymap.Prefix); prefix != "" {
						keys = append(keys, kit.FootKey{ID: "prefix", Keys: prefix, Word: "First for a Prefix Shortcut"})
					}
					return u.Area("capture:keys-line", func(gtx layout.Context) layout.Dimensions {
						return u.FootKeysOf(gtx, "capture", keys)
					})(gtx)
				}
				other, _ := keymap.Lookup(conflictAction)
				return u.Area("capture:conflict", u.NoteColour(km.Format(c.Chord)+" is already assigned to "+other.Label+". Reassign it to "+info.Label+" and leave "+other.Label+" without a shortcut?", theme.StatusColor(core.Working)))(gtx)
			}),
			kit.Vspace(14),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if conflict {
							return u.Button(gtx, &s.leave, "capture:leave", "Leave", false)
						}
						return u.Button(gtx, &s.captureNo, "capture:cancel", "Cancel", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if conflict {
							return u.Button(gtx, &s.reassign, "capture:reassign", "Reassign", true)
						}
						return u.Button(gtx, &s.captureRm, "capture:remove", "Remove", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if conflict {
							return layout.Dimensions{}
						}
						return u.Button(gtx, &s.captureOK, "capture:ok", "OK", true)
					}),
				)
			}),
		)
	})
}

func (u *SettingsView) commitCapture(reassign bool) {
	s := &u.Settings
	c := &s.capture
	km := u.stagedKeymap()
	if reassign {
		if other, ok := c.Conflict(km); ok {
			empty := ""
			s.pending[other] = &empty
		}
	}
	enc := c.Chord.Encode()
	s.pending[c.Action] = &enc
	if keymap.Presets[s.preset][c.Action] == c.Chord {
		s.pending[c.Action] = nil
	}
	s.Capturing = false
}

func (u *SettingsView) presetFace(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	return s.presetBtn.Layout(gtx, kit.Labelled("settings:preset", func(gtx layout.Context) layout.Dimensions {

		return u.lookField(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, s.preset).Layout),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
				}),
			)
		})
	}))
}

func (u *SettingsView) keysAsRow() LookRow {
	if keymap.Current() == keymap.PC {
		return LookRow{ID: "settings:keys-as", Label: "Show keys as", Grey: "Linux and Windows write keys as words."}
	}
	v := &u.Settings.views
	on := 0
	if v.keysSymbols {
		on = 1
	}
	return u.macRow("keymap.keys_as", LookRow{ID: "settings:keys-as", Label: "Show keys as", Line: keysAsLine(),
		Control: func(gtx layout.Context) layout.Dimensions {
			return u.labelTrack(gtx, "settings:keys-as", []string{"settings:keys-as:words", "settings:keys-as:symbols"},
				[]string{"Words", "Symbols"}, on, func(i int) { v.keysSymbols = i == 1 })
		}})
}

func (u *SettingsView) StagedKeysAsSymbols() bool { return u.Settings.views.keysSymbols }

func keysAsLine() string {
	c := keymap.Chord{Mods: key.ModShift | key.ModCommand, Name: "T"}
	return "Words: " + c.AsMacWords() + ". Symbols: " + c.AsMacGlyphs() + "."
}

func keycapRadius(gtx layout.Context) int {
	return gtx.Dp(100)
}
