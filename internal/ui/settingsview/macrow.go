package settingsview

import (
	"strings"
	"sync"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var defaultsOf sync.Map

func appDefaults() map[string]string {
	p := keymap.Current()
	if m, ok := defaultsOf.Load(p); ok {
		return m.(map[string]string)
	}
	m := appsettings.Values(core.NewState())
	defaultsOf.Store(p, m)
	return m
}

func (u *SettingsView) macRow(key string, r LookRow) LookRow {
	row, ok := appsettings.Find(key)
	if !ok {
		return r
	}
	def := appDefaults()[key]
	now := row.Get(u.State(), key)
	if strings.TrimSpace(now) == strings.TrimSpace(def) {
		return r
	}
	if row.Direction(def, now) == spacesettings.Looser {
		if lets := appsettings.LetsOf(key, def, now, spacesettings.Looser).String(); lets != "" {
			r.Caution = true
			r.Line = uiview.UpperFirst(strings.TrimSuffix(lets, ".")) + "."
		}
	}
	r.Word = func(gtx layout.Context) layout.Dimensions {
		return u.sourceWord(gtx, "word:"+key, "setting-tag:"+key+":you", "", func() []menus.MenuItem {
			return u.macWordItems(key, row, def)
		})
	}
	return r
}

func (u *SettingsView) macWordItems(key string, row appsettings.Row, def string) []menus.MenuItem {
	head := menuHead("word-head:"+key, "Changed from bento's default")
	last, known := core.SettingsChange{}, false
	if c, ok := u.lastChange("", "", key); ok && c.Kind == core.ChangeOfSetting {
		last, known = c, true
		head.Line = HistoryNoteWords(c, u.Now())
	}
	items := []menus.MenuItem{
		head,
		{Id: "btn:reset-default:" + key, Label: "Reset to Default", Line: "bento's: " + kitOr(row.ValueLabel(def), "empty"), Action: func() { u.resetAppRow(key, def) }},
	}
	if known {
		items = append(items, menus.Separator(), menus.MenuItem{Id: "btn:history-note:" + key, Label: "Show in History", Action: func() { u.OpenSettingsHistory("mac", last.ID) }})
	}
	return items
}

func (u *SettingsView) resetAppRow(key, def string) {
	row, ok := appsettings.Find(key)
	if !ok {
		return
	}
	snap := uiview.SettingsSnapshot(u.State())
	cmd, err := row.Set(snap, key, def)
	if err != nil {
		return
	}
	if _, err := core.Apply(snap, cmd); err != nil {
		return
	}
	u.RestoreSettingsForm(snap)
}

func kitOr(s, empty string) string {
	if strings.TrimSpace(s) == "" {
		return empty
	}
	return s
}
