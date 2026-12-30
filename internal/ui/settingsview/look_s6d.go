package settingsview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *SettingsView) sbTrack(gtx layout.Context, id string, words, ids []string, on int, grey bool, pick func(i int)) layout.Dimensions {
	if grey {
		gtx = gtx.Disabled()
	}
	return u.LookTrack(gtx, id, ids, words, on, kit.ArrowMoves, pick)
}

func (u *SettingsView) sbTrackOrPopUp(gtx layout.Context, id string, words, ids, whys []string, wide []bool, on int, grey bool, pick func(i int)) layout.Dimensions {
	if grey {
		gtx = gtx.Disabled()
	}
	return u.LookTrackOrPopUp(gtx, id, ids, words, whys, wide, on, kit.ArrowMoves, pick)
}

func (u *SettingsView) valueWithButton(valueID, value, btnID, btn string, grey bool) layout.Widget {
	c := u.Settings.Win.Sp.Click(btnID)
	return func(gtx layout.Context) layout.Dimensions {
		return flowOnLine(gtx, 10, 4,
			u.Area(valueID, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, value)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
			func(gtx layout.Context) layout.Dimensions {
				if grey || btn == "" {
					return layout.Dimensions{}
				}
				return u.rowButton(gtx, c, btnID, btn)
			},
		)
	}
}

func presetSandbox(t core.SandboxType) core.Sandbox {
	return sandbox.PresetOf(t).Sandbox
}

var (
	gitRank       = map[core.GitLevel]int{core.GitHidden: 0, core.GitReadOnly: 1, core.GitCommit: 2}
	worktreesRank = map[core.WorktreesMode]int{core.WorktreesHidden: 0, core.WorktreesRead: 1, core.WorktreesWrite: 2}
	skillsRank    = map[core.SkillsMode]int{core.SkillsOff: 0, core.SkillsRead: 1, core.SkillsWrite: 2}
)
