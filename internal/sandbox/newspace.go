package sandbox

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func NewSpaceSandbox(st core.SandboxSettings, runs func(core.SandboxType) bool) core.Sandbox {
	t := st.DefaultType
	if t == core.SandboxNone || !runs(t) {
		return core.Sandbox{}
	}
	sb := Balanced(t)
	sb.Type = t
	modes := NetworkModes(t)
	if sb.Network != core.NetUnset && !slices.Contains(modes, sb.Network) {
		sb.Network = core.NetUnset
	}
	if sb.Network == core.NetUnset && st.UsualNetwork != core.NetUnset && slices.Contains(modes, st.UsualNetwork) {
		sb.Network = st.UsualNetwork
	}
	return sb
}

func WithNetwork(sb core.Sandbox, usual core.NetworkMode) core.Sandbox {
	if !sb.Type.Containers() || sb.Network != core.NetUnset {
		return sb
	}
	sb.Network = core.NetNoLocal
	if canDo(sb.Type, usual) {
		sb.Network = usual
	}
	return sb
}
