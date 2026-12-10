package app

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

func (a *App) sayGitHooksLeftOut(remEnv core.ID) {
	st := a.remEnvsState()
	caps, known := st.caps[remEnv]
	h, ok := a.State.RemEnv(remEnv)
	if !ok || !known || len(caps) == 0 || slices.Contains(caps, remenvapi.GitUserHooks) || st.hooksSaid[remEnv] {
		return
	}
	if st.hooksSaid == nil {
		st.hooksSaid = map[core.ID]bool{}
	}
	st.hooksSaid[remEnv] = true
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{
		Title: "Git hooks don't run on " + h.Name,
		Body: "A commit or a push there runs without the repository's hooks (pre-commit, Git LFS's pre-push): running them " +
			remenvapi.Needs(remenvapi.GitUserHooks, h.Name) + ": " + core.UpdateRemEnvWay(h.Name),
		Open: core.OpenRemEnv{ID: remEnv}, OpenLabel: "Open " + h.Name,
	}})
}
