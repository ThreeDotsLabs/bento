package intercept

import "github.com/ThreeDotsLabs/bento/internal/core"

func For(kind core.AgentKind) Provider {
	switch kind.Name() {
	case string(core.AgentClaude):
		return Claude{}
	case string(core.AgentCodex):
		return Responses{}
	}
	return nil
}
