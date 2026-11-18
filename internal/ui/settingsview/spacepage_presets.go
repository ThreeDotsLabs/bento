package settingsview

import (
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type presetChange struct {
	sandbox.Change
	src  spacesettings.Source
	vals []spacesettings.Value
}

func presetChangesOf(p *SpacePage) []presetChange {
	var out []presetChange
	for _, c := range sandbox.PresetChanges(p.D.Sandbox().Sb) {
		pc := presetChange{Change: c}
		for _, v := range p.S.Values {
			if v.Source == spacesettings.Default || v.Source == spacesettings.ThisMac || !keyOf(c.Keys, v.Key) {
				continue
			}
			if v.Source == spacesettings.You || pc.src == spacesettings.Default {
				pc.src = v.Source
			}
			pc.vals = append(pc.vals, v)
		}
		out = append(out, pc)
	}
	return out
}

func keyOf(keys []string, key string) bool {
	for _, k := range keys {
		if k == key || strings.HasSuffix(k, "*") && strings.HasPrefix(key, strings.TrimSuffix(k, "*")) {
			return true
		}
	}
	return false
}

func (c presetChange) resettable(team bool) bool {
	return c.src == spacesettings.You || c.src == spacesettings.Team && team
}

func presetChangesLine(sb core.Sandbox, cs []presetChange) string {
	name := uiview.PresetName(sb.Type)
	if len(cs) == 0 {
		return name + " as bento sets it up: nothing changed"
	}
	var a []string
	for _, c := range cs {
		a = append(a, c.Label)
	}
	return name + " · " + kit.Plural(len(cs), "change", "changes") + ": " + strings.Join(a, ", ")
}

func (u *SettingsView) presetChangesSection(gtx layout.Context, p *SpacePage, cs []presetChange) {
	if len(cs) == 0 {
		return
	}
	team := p.D.SaveFor().Project
	name := uiview.PresetName(p.D.Sandbox().Sb.Type)
	var all []presetChange
	for _, c := range cs {
		if c.resettable(team) {
			all = append(all, c)
		}
	}
	w := &u.Settings.Win.Sp
	resetAll := w.Click("btn:preset-reset-all")
	if len(all) >= 2 && resetAll.Clicked(gtx) {
		u.resetPresetChanges(p, all, "Reset "+kit.Plural(len(all), "change", "changes")+": back to "+name)
	}
	p.HeadingWith("preset-changes", "Changed from "+name, func(gtx layout.Context) layout.Dimensions {
		if len(all) < 2 {
			return layout.Dimensions{}
		}
		return u.SmallButton(gtx, resetAll, "btn:preset-reset-all", "Reset All", false)
	})
	for _, c := range cs {
		p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.presetChangeRow(gtx, p, c, name) }, c.Keys...)
	}
}

func sideFile(team bool) string {
	if team {
		return spacefile.SharedName
	}
	return spacefile.LocalName
}

func (u *SettingsView) presetChangeRow(gtx layout.Context, p *SpacePage, c presetChange, preset string) layout.Dimensions {
	team := p.D.SaveFor().Project
	id := c.Keys[0]
	reset := func() {
		u.resetPresetChanges(p, []presetChange{c}, "Reset "+c.Label+": back to "+preset+"'s "+c.Before)
	}
	row := LookRow{ID: "preset-change:" + id, Label: c.Label,
		Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, u.Area("preset-change-value:"+id, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.After)
				l.MaxLines = 2
				return l.Layout(gtx)
			}))
		},
	}
	if c.src != spacesettings.Default {
		word := map[spacesettings.Source]string{spacesettings.Team: "space.yml", spacesettings.You: "space.local.yml", spacesettings.ThisMac: "this Mac"}[c.src]
		row.Word = func(gtx layout.Context) layout.Dimensions {
			return u.sourceWord(gtx, "word:preset:"+string(p.Sp.ID)+":"+id, "preset-change-tag:"+id+":"+sourceID(c.src), word, func() []menus.MenuItem {
				head := "Yours, in " + spacefile.LocalName
				if c.src == spacesettings.Team {
					head = "The team's, in " + spacefile.SharedName
				}
				it := menus.MenuItem{Id: "btn:preset-reset:" + id, Label: "Reset to " + preset + "'s", Line: preset + " starts at " + c.Before, Action: reset}
				if !c.resettable(team) {
					it.Disabled, it.Line = true, preset+" starts at "+c.Before+" · change for The team to reset the team's"
				}
				return []menus.MenuItem{menuHead("preset-word-head:"+id, head), it}
			})
		}
	}
	return u.LookRowView(gtx, row)
}

func (u *SettingsView) resetPresetChanges(p *SpacePage, cs []presetChange, what string) {
	team := p.D.SaveFor().Project
	st := settingsStep{what: what + ", for " + whoOf(team) + ".", told: true, at: u.Now(), space: p.Sp.ID, tab: p.D.SpaceTab(), team: team}
	for _, c := range cs {
		st.kinds = append(st.kinds, "reset:"+c.Keys[0])
		for _, v := range c.vals {
			if v.Source != c.src || strings.Contains(v.Key, "*") {
				continue
			}
			fromTeam := v.Source == spacesettings.Team
			u.Sink().Push(core.RemoveSpaceSetting{SpaceID: p.Sp.ID, Key: v.Key, Team: fromTeam})
			st.writes = append(st.writes, core.WriteSpaceSetting{SpaceID: p.Sp.ID, Key: v.Key, Text: v.Text, Team: fromTeam})
		}
	}
	u.ForgetSpaceRead(p.Sp.ID)
	u.keepStep(st)
}

func whoOf(team bool) string {
	if team {
		return "the team"
	}
	return "only you"
}
