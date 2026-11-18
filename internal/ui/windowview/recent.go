package windowview

import "github.com/ThreeDotsLabs/bento/internal/core"

func TabKind(t core.Tab) core.PaneKind {
	p, _ := t.TitlePane()
	if p.AgentID != "" {
		return core.PaneAgent
	}
	return p.Kind
}
