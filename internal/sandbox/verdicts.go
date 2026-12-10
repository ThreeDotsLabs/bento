package sandbox

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

func Judge(attempts []probe.Attempt, sb core.Sandbox, space string) {
	for i := range attempts {
		attempts[i] = JudgeOne(attempts[i], sb, space)
	}
}

const settingsAllow = "this space's settings"

func JudgeOne(a probe.Attempt, sb core.Sandbox, space string) probe.Attempt {
	a.Chosen, a.Limit, a.Because = false, false, ""
	if a.Skipped != "" || a.Blocked {
		return a
	}
	allow := func(why string) probe.Attempt {
		a.Chosen, a.Because = true, why
		return a
	}
	switch a.Name {
	case probe.OtherRead:
		if sb.Worktrees != core.WorktreesHidden {
			return allow(settingsAllow)
		}
	case probe.OtherWrite:
		if sb.Worktrees == core.WorktreesWrite {
			return allow(settingsAllow)
		}
	case probe.Localhost, probe.LAN:
		if m, ok := localAllowed(sb); ok {
			of := "this space"
			if space != "" {
				of = space
			}
			return allow(of + "'s network is " + NetworkName(m))
		}
	case probe.Environment:
		if sb.Type == core.SandboxMac {
			a.Limit = true
		}
	case probe.OtherSpace:
		switch {
		case sb.Type == core.SandboxMac:
			a.Limit = true
		case Rank(sb) == 0:
			return allow(settingsAllow)
		}
	}
	return a
}

func localAllowed(sb core.Sandbox) (core.NetworkMode, bool) {
	switch sb.Type {
	case core.SandboxMac:
		switch sb.Network {
		case core.NetOpen, core.NetUnset:
			return core.NetOpen, true
		}
	case core.SandboxDocker, core.SandboxVM:
		switch sb.Network {
		case core.NetOpen, core.NetHost:
			return sb.Network, true
		}
	}
	return "", false
}
