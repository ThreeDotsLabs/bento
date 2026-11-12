package ui

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/settingsreader"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type settingRead struct {
	key   settingReadKey
	items []searchItem
}

type settingReadKey struct {
	query   string
	changes int
	last    core.ID
}

type settingWidgets struct {
	apply, show widget.Clickable
}

func (u *UI) settingsInSearch() bool {
	return settingsreader.InSearch && u.beta(core.BetaConfigure) && !u.state.Settings.NoLocalCommands
}

func (u *UI) settingItems(query string) []searchItem {
	q := strings.TrimSpace(query)
	if q == "" || !u.settingsInSearch() {
		u.setting = settingRead{}
		return nil
	}
	key := settingReadKey{query: q, changes: len(u.state.SettingsHistory)}
	if n := len(u.state.SettingsHistory); n > 0 {
		key.last = u.state.SettingsHistory[n-1].ID
	}
	if u.setting.key == key {
		return u.setting.items
	}
	if u.settingsReader == nil {
		u.settingsReader = settingsreader.New()
	}
	var items []searchItem
	if r, ok := u.settingsReader.Read(u.settingsWorld(), q); ok {
		if ch, ok := u.typedChange(q, r); ok {
			items = []searchItem{{kind: searchSetting, id: "setting:" + settingItemID(ch), title: settingWhere(ch), sentence: q, setting: &ch}}
		}
	}
	u.setting = settingRead{key: key, items: items}
	return items
}

func settingItemID(ch core.SettingChange) string {
	if ch.SpaceName != "" {
		return ch.SpaceName + ":" + ch.Key
	}
	return ch.Key
}

func settingWhere(ch core.SettingChange) string {
	place, label := changePlace(ch)
	return place + " › " + label
}

func (u *UI) typedChange(sentence string, r settingsreader.Reading) (core.SettingChange, bool) {
	ch := core.SettingChange{Key: r.Key, Value: r.Value, Old: r.Old, Direction: r.Direction.String(), Why: sentence}
	if r.Space == "" {
		row, ok := appsettings.Find(r.Key)
		if !ok {
			return ch, false
		}
		ch.Label, ch.Effect = appsettings.Name(r.Key), row.Effect.Line()
		ch.OldLabel, ch.ValueLabel = cmpOr(row.ValueLabel(r.Old), "default"), cmpOr(row.ValueLabel(r.Value), "default")
		return ch, true
	}
	sp, ok := u.state.SpaceByName(r.Space)
	row, found := spacesettings.Find(r.Key)
	if !ok || !found {
		return ch, false
	}
	ch.SpaceID, ch.SpaceName, ch.Side = sp.ID, sp.Name, core.SideYou
	ch.Label, ch.Effect = spacesettings.Name(r.Key), row.EffectOf(r.Old, r.Value).Line()
	ch.OldLabel, ch.ValueLabel = listWords(row.ValueLabel(r.Old)), listWords(row.ValueLabel(r.Value))
	return ch, true
}

func (u *UI) settingsWorld() settingsreader.World {
	w := settingsreader.World{}
	for _, sp := range u.state.Spaces {
		w.Spaces = append(w.Spaces, sp.Name)
	}
	if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
		w.Current = sp.Name
	}
	read := map[string]*spacesettings.Space{}
	spaceOf := func(name string) *spacesettings.Space {
		if s, ok := read[name]; ok {
			return s
		}
		var s *spacesettings.Space
		if sp, ok := u.state.SpaceByName(name); ok && sp.Path != "" && u.spaceSettings != nil {
			s = u.spaceSettings.SpaceSettings(sp.Path)
		}
		read[name] = s
		return s
	}
	w.Now = func(space, key string) string {
		if space == "" {
			return u.appValueNow(key)
		}
		if s := spaceOf(space); s != nil {
			if v, ok := s.Value(key); ok {
				return v.Text
			}
		}
		if r, ok := spacesettings.Find(key); ok && r.Key == key {
			return r.Default
		}
		return ""
	}
	w.RunsIn = func(space string) string {
		if s := spaceOf(space); s != nil {
			if v, ok := s.Value("sandbox.runs-in"); ok && v.Source != spacesettings.Default {
				return strings.Trim(v.Text, `"' `)
			}
		}
		if sp, ok := u.state.SpaceByName(space); ok {
			return sp.Sandbox.Type.Key()
		}
		return ""
	}
	return w
}

func (u *UI) appValueNow(key string) string {
	r, ok := appsettings.Find(key)
	if !ok {
		return ""
	}
	v := r.Get(u.state, key)
	if v != "" {
		return v
	}
	switch key {
	case "terminal.font_size":
		return strconv.Itoa(int(u.terminalFontSize()))
	case "diff.font_size":
		return strconv.Itoa(int(u.diffFontSize()))
	case "editor.font_size":
		return strconv.Itoa(int(u.editorFontSize()))
	}
	return v
}

func (u *UI) applySetting(it searchItem) {
	if it.setting == nil || it.setting.Old == it.setting.Value {
		return
	}
	u.sink.Push(core.ApplyTypedSetting{Sentence: it.sentence, Change: *it.setting})
}

func (u *UI) settingClicks(gtx layout.Context) bool {
	p := &u.popup
	apply, show := p.setting.apply.Clicked(gtx), p.setting.show.Clicked(gtx)
	if !apply && !show {
		return false
	}
	for _, it := range p.results {
		if it.kind != searchSetting || it.setting == nil {
			continue
		}
		u.closePopup()
		if apply {
			u.applySetting(it)
			u.focusArea = areaPane
		} else {
			u.showSettingRow(*it.setting)
		}
		return true
	}
	return false
}

func (u *UI) searchSettingRow(gtx layout.Context, it searchItem, selected bool) layout.Dimensions {
	p := &u.popup
	ch := *it.setting
	id := "search:" + it.id
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			indent := theme.IconInline + searchRowIcon
			line := func(w layout.Widget) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: indent}.Layout(gtx, w)
				})
			}
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.settingRowHead(gtx, id, ch) }),
				vspace(4),
				line(func(gtx layout.Context) layout.Dimensions { return u.settingRowValue(gtx, id, ch) }),
				vspace(3),
			}
			if ch.Looser() {
				rows = append(rows, line(u.area(id+":loosens", u.noteColour(loosensLine(ch), theme.Batch))), vspace(2))
			}
			rows = append(rows,
				line(u.area(id+":reach", u.noteColour(settingReach(ch), theme.TextDim))),
				vspace(6),
				line(func(gtx layout.Context) layout.Dimensions {
					var buttons []layout.FlexChild
					if ch.Old != ch.Value {
						buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.smallButton(gtx, &p.setting.apply, id+":apply", "Apply", true)
						}), hspace(theme.Pad))
					}
					buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.smallButton(gtx, &p.setting.show, id+":show-in-settings", "Show in Settings", false)
					}))
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
				}),
			)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
		call := m.Stop()
		if selected {
			fillRect(gtx, dims.Size, theme.Selected)
		}
		call.Add(gtx.Ops)
		return dims
	})(gtx)
}

func (u *UI) settingRowHead(gtx layout.Context, id string, ch core.SettingChange) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		rowIcon(u.icons.settings, theme.TextDim), hspace(searchRowIcon),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.area(id+":where", func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, settingWhere(ch))
					l.MaxLines = 1
					return l.Layout(gtx)
				})),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "read on this Mac").Layout),
			)
		}),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sourceTag(gtx, id, changeSource(ch)) }),
	)
}

func (u *UI) settingRowValue(gtx layout.Context, id string, ch core.SettingChange) layout.Dimensions {
	if ch.Old == ch.Value {
		return u.area(id+":same", u.noteColour("It is "+ch.ValueLabel+" already: nothing to apply", theme.TextDim))(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.area(id+":old", u.struck(ch.OldLabel, theme.TextDim))),
		hspace(theme.PadSmall),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "→").Layout),
		hspace(theme.PadSmall),
		layout.Rigid(u.area(id+":new", u.label(theme.FontUIBold, theme.TextSize, theme.Text, ch.ValueLabel).Layout)),
	)
}

func settingReach(ch core.SettingChange) string {
	return cmpOr(ch.Effect, "At once") + " · Undo on the balloon"
}
