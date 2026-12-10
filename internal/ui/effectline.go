package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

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

func (u *UI) RowEffect(p *settingsview.SpacePage, keys []string) (spacesettings.Effect, bool) {
	base := u.Settings.Win.Base[p.Sp.ID]
	if live := u.LiveSettingsOf(p.Sp); live != nil {
		base = live
	}
	if base == nil || len(keys) == 0 {
		return spacesettings.NoEffect, false
	}
	if settingRowText(base, keys) == settingRowText(p.S, keys) {
		return spacesettings.NoEffect, false
	}
	row, ok := spacesettings.Find(keys[0])
	if !ok {
		return spacesettings.NoEffect, false
	}
	was, _ := base.Value(keys[0])
	now, _ := p.S.Value(keys[0])
	return row.EffectOf(was.Text, now.Text), true
}

func (u *UI) EffectWords(sp core.Space, eff spacesettings.Effect, keys []string) (string, kit.Colour) {
	lacking := func(fresh bool) int {
		n := 0
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				for _, pn := range t.Panes {
					if pn.Kind != core.PaneAgent {
						continue
					}
					lacks := u.PaneLacks(pn)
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
		return "From each agent's next call: no restart", uiview.SbGreen()
	case spacesettings.NewWorktrees:
		return "New worktrees only: the ones there keep theirs", theme.Accent
	case spacesettings.WhenItListens:
		return "Forwarded when the port listens: no restart", uiview.SbGreen()
	case spacesettings.AtOnce:
		return "Shows at once", uiview.SbGreen()
	case spacesettings.NewConversation:
		if n := lacking(true); n > 0 {
			return "Needs a new conversation: " + kit.Plural(n, "running agent keeps", "running agents keep") + " the old one", uiview.SbAmber()
		}
		return "New conversations get it", theme.TextDim
	case spacesettings.NewAgents:
		if n := lacking(false); n > 0 {
			return "New agents get it · " + kit.Plural(n, "running agent keeps", "running agents keep") + " the old until they restart", uiview.SbAmber()
		}
		return "New agents get it", theme.TextDim
	}
	return "", theme.TextDim
}
