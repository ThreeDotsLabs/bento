package settingsview

import "github.com/ThreeDotsLabs/bento/internal/core"

func AllowedScripts(st core.SandboxSettings, repo string) int {
	n := 0
	for _, c := range st.Scripts {
		if c.Repo == repo {
			n++
		}
	}
	return n
}
