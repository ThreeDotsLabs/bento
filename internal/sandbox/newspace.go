package sandbox

import "github.com/ThreeDotsLabs/bento/internal/core"

func NewSpaceSandbox(st core.SandboxSettings, runs func(core.SandboxType) bool) core.Sandbox {
	t := st.DefaultType
	if t == core.SandboxNone || !runs(t) {
		return core.Sandbox{}
	}
	sb := Balanced(t)
	sb.Type = t
	if NetworkOffered(t, st.UsualNetwork) {
		sb.Network = st.UsualNetwork
	}
	return sb
}

func WithNetwork(sb core.Sandbox, usual core.NetworkMode) core.Sandbox {
	if !sb.Type.Containers() || sb.Network != core.NetUnset {
		return sb
	}
	sb.Network = sb.Type.PresetNetwork()
	if NetworkOffered(sb.Type, usual) {
		sb.Network = usual
	}
	return sb
}
