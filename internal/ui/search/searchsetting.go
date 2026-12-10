package search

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SettingRead struct {
	Key   SettingReadKey
	Items []SearchItem
}

type SettingReadKey struct {
	Query   string
	Changes int
	Last    core.ID
}

type SettingWidgets struct {
	Apply, Show widget.Clickable
}

func (u *Search) SettingsInSearch() bool {
	return settingsreader.InSearch && !u.State().Settings.NoLocalCommands
}

func (u *Search) SettingItems(query string) []SearchItem {
	q := strings.TrimSpace(query)
	if q == "" || !u.SettingsInSearch() {
		u.Setting = SettingRead{}
		return nil
	}
	key := SettingReadKey{Query: q, Changes: len(u.State().SettingsHistory)}
	if n := len(u.State().SettingsHistory); n > 0 {
		key.Last = u.State().SettingsHistory[n-1].ID
	}
	if u.Setting.Key == key {
		return u.Setting.Items
	}
	if u.SettingsReader == nil {
		u.SettingsReader = settingsreader.New()
	}
	var items []SearchItem
	if r, ok := u.SettingsReader.Read(u.SettingsWorld(), q); ok {
		if ch, ok := u.TypedChange(q, r); ok {
			items = []SearchItem{{Kind: SearchSetting, Id: "setting:" + SettingItemID(ch), Title: SettingWhere(ch), Sentence: q, Setting: &ch}}
		}
	}
	u.Setting = SettingRead{Key: key, Items: items}
	return items
}

func SettingItemID(ch core.SettingChange) string {
	if ch.SpaceName != "" {
		return ch.SpaceName + ":" + ch.Key
	}
	return ch.Key
}

func SettingWhere(ch core.SettingChange) string {
	place, label := uiview.ChangePlace(ch)
	if place == "" {
		return label
	}
	return place + " › " + label
}

func (u *Search) TypedChange(sentence string, r settingsreader.Reading) (core.SettingChange, bool) {
	ch := core.SettingChange{Key: r.Key, Value: r.Value, Old: r.Old, Direction: r.Direction.String(), Why: sentence}
	if r.Space == "" {
		row, ok := appsettings.Find(r.Key)
		if !ok {
			return ch, false
		}
		ch.Label, ch.Effect = appsettings.Name(r.Key), row.Effect.Line()
		ch.OldLabel, ch.ValueLabel = kit.CmpOr(row.ValueLabel(r.Old), "default"), kit.CmpOr(row.ValueLabel(r.Value), "default")
		return ch, true
	}
	sp, ok := u.State().SpaceByName(r.Space)
	row, found := spacesettings.Find(r.Key)
	if !ok || !found {
		return ch, false
	}
	ch.SpaceID, ch.SpaceName, ch.Side = sp.ID, sp.Name, core.SideYou
	ch.Label, ch.Effect = spacesettings.Name(r.Key), row.EffectOf(r.Old, r.Value).Line()
	ch.OldLabel, ch.ValueLabel = uiview.ListWords(row.ValueLabel(r.Old)), uiview.ListWords(row.ValueLabel(r.Value))
	return ch, true
}

func (u *Search) SettingsWorld() settingsreader.World {
	w := settingsreader.World{}
	for _, sp := range u.State().Spaces {
		w.Spaces = append(w.Spaces, sp.Name)
	}
	if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
		w.Current = sp.Name
	}
	read := map[string]*spacesettings.Space{}
	spaceOf := func(name string) *spacesettings.Space {
		if s, ok := read[name]; ok {
			return s
		}
		var s *spacesettings.Space
		if sp, ok := u.State().SpaceByName(name); ok && sp.Path != "" && u.SpaceSettings() != nil {
			s = u.SpaceSettings().SpaceSettings(sp.Path)
		}
		read[name] = s
		return s
	}
	w.Now = func(space, key string) string {
		if space == "" {
			return u.AppValueNow(key)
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
		if sp, ok := u.State().SpaceByName(space); ok {
			return sp.Sandbox.Type.Key()
		}
		return ""
	}
	return w
}

func (u *Search) AppValueNow(key string) string {
	r, ok := appsettings.Find(key)
	if !ok {
		return ""
	}
	v := r.Get(u.State(), key)
	if v != "" {
		return v
	}
	switch key {
	case "terminal.font_size":
		return strconv.Itoa(int(u.TerminalFontSize()))
	case "diff.font_size":
		return strconv.Itoa(int(u.DiffFontSize()))
	case "editor.font_size":
		return strconv.Itoa(int(u.EditorFontSize()))
	}
	return v
}

func (u *Search) ApplySetting(it SearchItem) {
	if it.Setting == nil || it.Setting.Old == it.Setting.Value {
		return
	}
	u.PushCmd(core.ApplyTypedSetting{Sentence: it.Sentence, Change: *it.Setting})
}

func (u *Search) SettingClicks(gtx layout.Context) bool {
	p := u.SearchRef()
	apply, show := p.Setting.Apply.Clicked(gtx), p.Setting.Show.Clicked(gtx)
	if !apply && !show {
		return false
	}
	for _, it := range p.Results {
		if it.Kind != SearchSetting || it.Setting == nil {
			continue
		}
		u.ClosePopup()
		if apply {
			u.ApplySetting(it)
			u.SetFocusArea(uiview.AreaPane)
		} else {
			u.ShowSettingRow(*it.Setting)
		}
		return true
	}
	return false
}

func (u *Search) SearchSettingRow(gtx layout.Context, it SearchItem, selected bool, keyCol layout.FlexChild) layout.Dimensions {
	p := u.SearchRef()
	ch := *it.Setting
	id := "search:" + it.Id
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			indent := theme.IconInline + SearchRowIcon
			line := func(w layout.Widget) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: indent}.Layout(gtx, w)
				})
			}
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SettingRowHead(gtx, id, ch) }),
				kit.Vspace(4),
				line(func(gtx layout.Context) layout.Dimensions { return u.SettingRowValue(gtx, id, ch) }),
				kit.Vspace(3),
			}
			if ch.Looser() {
				rows = append(rows, line(u.Area(id+":loosens", u.NoteColour(uiview.LoosensLine(ch), theme.Batch))), kit.Vspace(2))
			}
			rows = append(rows,
				line(u.Area(id+":reach", u.NoteColour(SettingReach(ch), theme.TextDim))),
				kit.Vspace(6),
				line(func(gtx layout.Context) layout.Dimensions {
					var buttons []layout.FlexChild
					if ch.Old != ch.Value {
						buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &p.Setting.Apply, id+":apply", "Apply", true)
						}), kit.Hspace(theme.Pad))
					}
					buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &p.Setting.Show, id+":show-in-settings", "Show in Settings", false)
					}))
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
				}),
			)
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, keyCol, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			}))
		})
		call := m.Stop()
		if selected {
			kit.FillRect(gtx, dims.Size, kit.ChosenFill(theme.Popup, true))
		}
		call.Add(gtx.Ops)
		return dims
	})(gtx)
}

func (u *Search) SettingRowHead(gtx layout.Context, id string, ch core.SettingChange) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		RowIcon(u.Icons().Settings, theme.TextDim), kit.Hspace(SearchRowIcon),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Area(id+":where", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, SettingWhere(ch))
					l.MaxLines = 1
					return l.Layout(gtx)
				})),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "read on this Mac").Layout),
			)
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SourceTag(gtx, id, uiview.ChangeSource(ch)) }),
	)
}

func (u *Search) SettingRowValue(gtx layout.Context, id string, ch core.SettingChange) layout.Dimensions {
	if ch.Old == ch.Value {
		return u.Area(id+":same", u.NoteColour("It is "+ch.ValueLabel+" already: nothing to apply", theme.TextDim))(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.Area(id+":old", u.Struck(ch.OldLabel, theme.TextDim))),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "→").Layout),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(u.Area(id+":new", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, ch.ValueLabel).Layout)),
	)
}

func SettingReach(ch core.SettingChange) string {
	return kit.CmpOr(ch.Effect, "At once") + " · Undo on the balloon"
}
