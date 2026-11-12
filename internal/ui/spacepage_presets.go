package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type presetChange struct {
	sandbox.Change
	src  spacesettings.Source
	vals []spacesettings.Value
}

func presetChangesOf(p *spacePage) []presetChange {
	var out []presetChange
	for _, c := range sandbox.PresetChanges(p.d.sandbox.sb) {
		pc := presetChange{Change: c}
		for _, v := range p.s.Values {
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
	name := presetName(sb.Type)
	if len(cs) == 0 {
		return name + " as bento sets it up: nothing changed"
	}
	var a []string
	for _, c := range cs {
		a = append(a, c.Label)
	}
	return name + " · " + plural(len(cs), "change", "changes") + ": " + strings.Join(a, ", ")
}

func (u *UI) presetChangesSection(gtx layout.Context, p *spacePage, cs []presetChange) {
	if len(cs) == 0 {
		return
	}
	team := p.d.saveFor.project
	name := presetName(p.d.sandbox.sb.Type)
	p.heading("preset-changes", "Changed from "+name, plural(len(cs), "change", "changes")+" · each with who set it")
	var all []presetChange
	for _, c := range cs {
		if c.resettable(team) {
			all = append(all, c)
		}
		p.add(0, func(gtx layout.Context) layout.Dimensions { return u.presetChangeRow(gtx, p, c, name) }, c.Keys...)
	}
	if len(all) < 2 {
		return
	}
	w := &u.settings.win.sp
	resetAll := w.click("btn:preset-reset-all")
	if resetAll.Clicked(gtx) {
		u.resetPresetChanges(p, all, "Reset "+plural(len(all), "change", "changes")+": back to "+name)
	}
	p.add(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.noteColour("Reset All takes back "+plural(len(all), "change", "changes")+" from "+sideFile(team)+": the rest is "+otherSide(team)+".", theme.TextDim)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, resetAll, "btn:preset-reset-all", "Reset All")
			}),
		)
	})
}

func sideFile(team bool) string {
	if team {
		return spacefile.SharedName
	}
	return spacefile.LocalName
}

func otherSide(team bool) string {
	if team {
		return "yours"
	}
	return "the team's"
}

func (u *UI) presetChangeRow(gtx layout.Context, p *spacePage, c presetChange, preset string) layout.Dimensions {
	team := p.d.saveFor.project
	id := c.Keys[0]
	help := preset + " starts at " + c.Before + "."
	switch {
	case c.src == spacesettings.Team && !team:
		help += " Set by the team in " + spacefile.SharedName + ": change for The team to reset it."
	case c.src == spacesettings.Default:
		help += " No file sets it."
	}
	reset := u.settings.win.sp.click("btn:preset-reset:" + id)
	if c.resettable(team) && reset.Clicked(gtx) {
		u.resetPresetChanges(p, []presetChange{c}, "Reset "+c.Label+": back to "+preset+"'s "+c.Before)
	}
	return u.area("preset-change:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
							return layout.Inset{Right: 12}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSize, theme.Text, c.Label).Layout)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.area("preset-change-value:"+id, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUI, theme.TextSize, theme.Text, c.After)
									l.MaxLines = 2
									return l.Layout(gtx)
								})),
								vspace(3),
								layout.Rigid(u.area("preset-change-help:"+id, u.noteColour(help, theme.TextDim))),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !c.resettable(team) {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.quietLink(gtx, reset, "btn:preset-reset:"+id, "Reset")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.sourceTag(gtx, "preset-change-tag:"+id, c.src)
							})
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})(gtx)
}

func (u *UI) resetPresetChanges(p *spacePage, cs []presetChange, what string) {
	team := p.d.saveFor.project
	st := settingsStep{what: what + ", for " + whoOf(team), at: u.now, space: p.sp.ID, tab: p.d.spaceTab, team: team}
	for _, c := range cs {
		st.kinds = append(st.kinds, "reset:"+c.Keys[0])
		for _, v := range c.vals {
			if v.Source != c.src || strings.Contains(v.Key, "*") {
				continue
			}
			fromTeam := v.Source == spacesettings.Team
			u.sink.Push(core.RemoveSpaceSetting{SpaceID: p.sp.ID, Key: v.Key, Team: fromTeam})
			st.writes = append(st.writes, core.WriteSpaceSetting{SpaceID: p.sp.ID, Key: v.Key, Text: v.Text, Team: fromTeam})
		}
	}
	u.forgetSpaceRead(p.sp.ID)
	u.keepStep(st)
}

func whoOf(team bool) string {
	if team {
		return "the team"
	}
	return "only you"
}
