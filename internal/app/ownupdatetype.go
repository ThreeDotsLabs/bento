package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type typedUpdates interface{ UpdateCommand() string }

func (a *App) updateCommand() string {
	if u, ok := a.Updates.(typedUpdates); ok {
		return u.UpdateCommand()
	}
	return ""
}

func (a *App) TypeUpdate(command string) {
	a.post(func() { a.typeUpdate(a.now(), command) })
}

func (a *App) typeUpdate(now time.Time, command string) {
	if _, ok := a.anyPane(a.updatePane); ok {
		s, up := a.sessions.lookup(a.updatePane)
		_, waiting := a.toType[a.updatePane]
		if waiting || up && !s.exited {
			if h, t, _, ok := a.State.PaneHome(a.updatePane); ok && h.IsWindow() {
				a.apply(now, core.ShowTerminalTab{ID: t.ID})
			}
			if up && s.term != nil && s.password.typing == "" && s.term.PromptEmpty() && !a.atPassword(a.updatePane) {
				a.typeAtPrompt(now, a.updatePane, command)
			}
			return
		}
	}
	events, err := core.ApplyAt(a.State, core.NewTab{Home: core.TerminalHome, Kind: core.PaneShell}, now)
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not open a terminal for the update", Body: fullStop(upperFirst(said.Of(err))) + " To update bento, run: " + command, Line: core.NoticeLineFailed}})
		return
	}
	a.handle(now, events)
	for _, ev := range events {
		if o, ok := ev.(core.TabOpened); ok {
			a.updatePane = o.PaneID
		}
	}
	a.typeAtPrompt(now, a.updatePane, command)
}
