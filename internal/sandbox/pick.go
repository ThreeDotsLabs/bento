package sandbox

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func ForPane(sp core.Space, p core.Pane, usual core.NetworkMode) core.Sandbox {
	if p.SandboxPick == nil {
		return sp.Sandbox
	}
	return Pick(sp.Sandbox, *p.SandboxPick, usual)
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
	}
	sb.Type = t
	if !canDo(t, sb.Network) {
		sb.Network = core.NetOpen
		if canDo(t, usual) {
			sb.Network = usual
		}
	}
	return sb
}

func canDo(t core.SandboxType, m core.NetworkMode) bool {
	if m == core.NetUnset {
		return false
	}
	for _, x := range NetworkModes(t) {
		if x == m {
			return true
		}
	}
	return false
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

func NetworkRefused(sb core.Sandbox) string {
	if !sb.On() || sb.Network == core.NetUnset || canDo(sb.Type, sb.Network) {
		return ""
	}
	var names []string
	for _, w := range NetworkWords(sb.Type) {
		names = append(names, "“"+w.Name+"”")
	}
	var has []string
	for _, t := range core.SandboxTypes {
		if t != sb.Type && canDo(t, sb.Network) {
			has = append(has, t.Name())
		}
	}
	s := "The " + sb.Type.Name() + " can't do the network “" + NetworkName(sb.Network) + "”: the agent would run with the network open. " +
		"Its choices are " + strings.Join(names, " and ") + ": pick one in the space's Settings › Sandbox › Network"
	if len(has) > 0 {
		s += ", or run the space in " + strings.Join(has, " or ")
	}
	return s + "."
}
