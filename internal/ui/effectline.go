package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (w *settingsWin) noteSpaceBase(id core.ID, s *spacesettings.Space) {
	if w.base == nil {
		w.base = map[core.ID]*spacesettings.Space{}
	}
	if _, ok := w.base[id]; !ok {
		w.base[id] = s
	}
}

func settingRowText(s *spacesettings.Space, keys []string) string {
	var b strings.Builder
	for _, v := range s.Values {
		for _, k := range keys {
			if k != "" && (v.Key == k || spacefile.MatchPath(k, v.Key)) {
				b.WriteString(v.Key + "=" + v.Text + "\n")
				break
			}
		}
	}
	return b.String()
}

func (u *UI) rowEffect(p *spacePage, keys []string) (spacesettings.Effect, bool) {
	base := u.settings.win.base[p.sp.ID]
	if live := u.liveSettingsOf(p.sp); live != nil {
		base = live
	}
	if base == nil || len(keys) == 0 {
		return spacesettings.NoEffect, false
	}
	if settingRowText(base, keys) == settingRowText(p.s, keys) {
		return spacesettings.NoEffect, false
	}
	row, ok := spacesettings.Find(keys[0])
	if !ok {
		return spacesettings.NoEffect, false
	}
	was, _ := base.Value(keys[0])
	now, _ := p.s.Value(keys[0])
	return row.EffectOf(was.Text, now.Text), true
}

func (u *UI) effectWords(sp core.Space, eff spacesettings.Effect, keys []string) (string, colour) {
	lacking := func(fresh bool) int {
		n := 0
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				for _, pn := range t.Panes {
					if pn.Kind != core.PaneAgent {
						continue
					}
					lacks := u.paneLacks(pn)
					if !fresh {
						lacks = restart.Restartable(lacks)
					}
					for _, k := range keys {
						if restart.Holds(lacks, k) {
							n++
							break
						}
					}
				}
			}
		}
		return n
	}
	switch eff {
	case spacesettings.NextCall:
		return "From each agent's next call: no restart", sbGreen()
	case spacesettings.NewWorktrees:
		return "New worktrees only: the ones there keep theirs", theme.Accent
	case spacesettings.NewConversation:
		if n := lacking(true); n > 0 {
			return "Needs a new conversation: " + plural(n, "running agent keeps", "running agents keep") + " the old one", sbAmber()
		}
		return "New conversations get it", theme.TextDim
	case spacesettings.NewAgents:
		if n := lacking(false); n > 0 {
			return "New agents get it · " + plural(n, "running agent keeps", "running agents keep") + " the old until they restart", sbAmber()
		}
		return "New agents get it", theme.TextDim
	}
	return "", theme.TextDim
}

func (u *UI) effectLine(p *spacePage, keys []string, id string) layout.Widget {
	if p.sp.ID == core.DraftSpaceID {
		return nil
	}
	eff, changed := u.rowEffect(p, keys)
	if !changed {
		return nil
	}
	text, ink := u.effectWords(p.sp, eff, keys)
	if text == "" {
		return nil
	}
	if p.d.saveFor.project && u.teamUncommitted(p.sp) {
		text += " · teammates once you commit"
	}
	return u.area("setting-effect:"+id, u.noteColour(text, ink))
}
