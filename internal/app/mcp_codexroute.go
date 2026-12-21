package app

import "github.com/ThreeDotsLabs/bento/internal/core"

type codexRoute int

const (
	codexNoRoute codexRoute = iota
	codexInBento
	codexAsks
	codexNoAsk
)

type codexWhere struct {
	remote     bool
	sandboxed  bool
	controlled bool
	helper     bool
	typed      bool
}

func codexRouteOf(kind core.AgentKind, w codexWhere) codexRoute {
	switch {
	case kind != core.AgentCodex:
		return codexNoRoute
	case w.remote:
		return codexNoAsk
	case w.typed && !w.controlled:
		return codexNoAsk
	case w.sandboxed:
		return codexAsks
	case w.controlled && !w.helper:
		return codexInBento
	}
	return codexAsks
}
