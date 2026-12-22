package app

import (
	"maps"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type agentsFound struct {
	list     []core.FoundAgent
	known    bool
	looking  bool
	again    bool
	versions map[string]string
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
	began := a.now()
	candidates := a.State.AgentCandidates()
	find := a.FindProgram
	if find == nil {
		find = a.findProgram
	}
	known := maps.Clone(a.agents.versions)
	a.background(func() {
		asked := map[string]string{}
		for i := range candidates {
			c := &candidates[i]
			c.Path = find(c.Word)
			if !c.BuiltIn || c.Path == "" {
				continue
			}
			v, ok := known[c.Path]
			if !ok {
				v = a.programVersion(core.AgentKind(c.Word), c.Path)
				asked[c.Path] = v
			}
			c.Version = v
		}
		a.post(func() {
			if a.agents.versions == nil {
				a.agents.versions = map[string]string{}
			}
			maps.Copy(a.agents.versions, asked)
			a.agents.list, a.agents.known, a.agents.looking = candidates, true, false
			a.apply(a.now(), core.SetAgentsFound{Found: candidates})
			a.settleAgentInstalls(began)
			if a.conc.startAfterAgents {
				a.conc.startAfterAgents = false
				a.ensureConcierge(a.now())
			}
			if a.agents.again {
				a.agents.again = false
				a.RefreshInstalledAgents()
			}
		})
	})
}

func (a *App) findProgram(word string) string {
	return a.findProgramOn(word, a.userShellEnv())
}

func programDirs(home, word string) []string {
	if word == string(core.AgentOpencode) {
		return agent.OpencodeInstallDirs(home)
	}
	return []string{filepath.Join(home, ".local", "bin")}
}

func (a *App) findProgramOn(word string, shellEnv []string) string {
	if home, err := a.Files.UserHomeDir(); err == nil {
		for _, dir := range programDirs(home, word) {
			if p := filepath.Join(dir, word); isProgram(a.Files, p) {
				return p
			}
		}
	}
	path := a.Files.Getenv("PATH")
	for _, kv := range shellEnv {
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
