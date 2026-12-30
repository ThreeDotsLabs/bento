package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
)

const RemEnvNoKeysWords = "Never send files that hold keys or tokens here"

func RemEnvNoKeysLine(name string) string {
	return "A move to " + name + " leaves them where they are and says so on its sheet. Files committed to git and the agent's sign-in still go."
}

func (u *UI) remEnvNoKeysEvents(gtx layout.Context, h core.RemEnv, s *remEnvSettings) {
	if s.noKeys.Update(gtx) {
		u.sink.Push(core.SetRemEnvNoKeys{ID: h.ID, On: s.noKeys.Value})
		return
	}
	s.noKeys.Value = h.NoKeys
}

func (u *UI) remEnvFilesRows(b *settingsview.PageRows, h core.RemEnv, s *remEnvSettings) {
	b.Group("remenv-files", "Files", nil)
	b.Row(settingsview.LookRow{ID: "remenv-page:no-keys", Label: "Keys and tokens", Line: RemEnvNoKeysLine(h.Name),
		Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Switch(gtx, "remenv-page:no-keys-switch", &s.noKeys)
				}),
				kit.Hspace(8),
				layout.Flexed(1, u.words("remenv-page:no-keys-words", RemEnvNoKeysWords)),
			)
		}}, "Whether a move or any copy of a worktree's files to "+h.Name+" leaves files with keys or tokens where they are.")
}
