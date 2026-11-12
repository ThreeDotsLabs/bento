package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
)

type commitPlace struct {
	note  string
	amber bool
}

func (a *App) commitWhere(sp core.Space, dir string) commitPlace {
	if !sp.Sandbox.On() {
		return commitPlace{}
	}
	g, err := a.gitFactsOf(sp, dir)
	if err != nil {
		return commitPlace{}
	}
	var place commitPlace
	var lines []string
	if hooks := inspect.Hooks(a.Files, g, inspect.CommitHooks...); len(hooks) > 0 {
		list := strings.Join(hooks, ", ")
		place.amber = true
		lines = append(lines, "Commit runs this repository's hooks ("+list+") on your Mac, outside the sandbox: an agent can change what they run.")
	}
	if len(inspect.Hooks(a.Files, g, inspect.PushHooks...)) > 0 {
		place.amber = true
		lines = append(lines, "Push runs the pre-push hook on your Mac, outside the sandbox.")
	}
	place.note = strings.Join(lines, " ")
	return place
}

func (a *App) CommitNote(wt core.ID) (string, bool) {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	w := a.changes.get(wt)
	return w.place.note, w.place.amber
}
