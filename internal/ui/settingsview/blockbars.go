package settingsview

import "github.com/ThreeDotsLabs/bento/internal/core"

func ToldWords(pane core.Pane, b core.PaneBlock, ag core.Agent, hasAgent bool) string {
	if !b.Told || !hasAgent {
		return ""
	}
	who := ag.Name
	if who == "" {
		who = "the agent"
	}
	return who + " was told"
}
