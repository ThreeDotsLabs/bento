package app

import (
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type agentsFound struct {
	list    []core.FoundAgent
	known   bool
	looking bool
	again   bool
}

func (a *App) InstalledAgents() ([]core.FoundAgent, bool) {
	if !a.agents.known && !a.agents.looking {
		a.RefreshInstalledAgents()
	}
	return a.agents.list, a.agents.known
}

func (a *App) RefreshInstalledAgents() {
	if a.agents.looking {
		a.agents.again = true
		return
	}
	a.agents.looking = true
	candidates := a.State.AgentCandidates()
	find := a.FindProgram
	if find == nil {
		find = a.findProgram
	}
	a.background(func() {
		for i := range candidates {
			candidates[i].Path = find(candidates[i].Word)
		}
		a.post(func() {
			a.agents.list, a.agents.known, a.agents.looking = candidates, true, false
			if a.agents.again {
				a.agents.again = false
				a.RefreshInstalledAgents()
			}
		})
	})
}

func (a *App) findProgram(word string) string {
	if home, err := a.Files.UserHomeDir(); err == nil {
		if p := filepath.Join(home, ".local", "bin", word); isProgram(a.Files, p) {
			return p
		}
	}
	path := a.Files.Getenv("PATH")
	for _, kv := range a.userShellEnv() {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		if p := filepath.Join(dir, word); isProgram(a.Files, p) {
			return p
		}
	}
	return ""
}

func isProgram(fsys files.FS, path string) bool {
	st, err := fsys.Stat(path)
	return err == nil && !st.IsDir() && st.Mode().Perm()&0o111 != 0
}
