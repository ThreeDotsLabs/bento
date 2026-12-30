package sandbox

import "github.com/ThreeDotsLabs/bento/internal/core"

func ForPane(sp core.Space, p core.Pane, usual core.NetworkMode) core.Sandbox {
	sb := sp.Sandbox
	if p.SandboxPick != nil {
		sb = Pick(sp.Sandbox, *p.SandboxPick, usual)
	}
	if p.OpenNetwork && sb.Type.Containers() && sb.Net() != core.NetHost {
		sb.Network = core.NetOpen
	}
	if (p.SandboxPick != nil || p.OpenNetwork) && !WithoutAsking(sp.Sandbox, PlaceOf(sb)) {
		sb.Edits = core.EditsAsk
	}
	return sb
}

func PickedByPane(sp core.Space, p core.Pane) bool {
	return p.SandboxPick != nil && *p.SandboxPick != sp.Sandbox.Type
}

func Pick(sb core.Sandbox, t core.SandboxType, usual core.NetworkMode) core.Sandbox {
	if t == core.SandboxNone {
		return core.Sandbox{}
	}
	if sb.Type == t {
		return sb
	}
	if !sb.On() {
		sb = Balanced(t)
		if NetworkOffered(t, usual) {
			sb.Network = usual
		}
	}
	sb.Type = t
	return sb
}

func Rank(sb core.Sandbox) int {
	switch sb.Type {
	case core.SandboxDocker:
		if sb.Docker == core.DockerSocket {
			return 0
		}
		return 1
	case core.SandboxVM:
		return 2
	}
	return 0
}

func LooserPick(space core.Sandbox, t core.SandboxType) bool {
	if t == space.Type {
		return false
	}
	if t == core.SandboxNone {
		return space.On()
	}
	return Rank(Pick(space, t, core.NetOpen)) < Rank(space)
}
