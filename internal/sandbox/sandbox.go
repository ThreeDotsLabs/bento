package sandbox

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Option string

const (
	OptFiles     Option = "files"
	OptGit       Option = "git"
	OptWorktrees Option = "worktrees"
	OptHome      Option = "home"
	OptSkills    Option = "skills"
	OptCaches    Option = "caches"
	OptNetwork   Option = "network"
	OptSecrets   Option = "secrets"
	OptDocker    Option = "docker"
	OptTools     Option = "tools"
	OptPorts     Option = "ports"
	OptLimits    Option = "limits"
	OptImage     Option = "image"
	OptAgent     Option = "agent"
	OptSetup     Option = "setup"
	OptExtras    Option = "extras"
	OptSudo      Option = "sudo"
	OptEdits     Option = "edits"
	OptGPU       Option = "gpu"
)

var Options = []Option{OptFiles, OptGit, OptWorktrees, OptHome, OptSkills, OptCaches, OptNetwork, OptSecrets, OptDocker, OptTools, OptPorts, OptLimits}

var SettingsRows = []Option{OptEdits, OptGit, OptWorktrees, OptHome, OptSkills, OptCaches, OptNetwork, OptSecrets, OptDocker, OptSudo, OptTools, OptImage, OptAgent, OptSetup, OptLimits, OptGPU, OptExtras}

func (o Option) Name() string {
	switch o {
	case OptFiles:
		return "Files outside the worktree"
	case OptGit:
		return "Git"
	case OptWorktrees:
		return "Other worktrees"
	case OptHome:
		return "Home config"
	case OptSkills:
		return "Skills from your home folder"
	case OptCaches:
		return "Caches"
	case OptNetwork:
		return "Network"
	case OptSecrets:
		return "Secrets"
	case OptDocker:
		return "Docker"
	case OptTools:
		return "bento's tools"
	case OptPorts:
		return "Ports of dev servers"
	case OptLimits:
		return "Limits"
	case OptImage:
		return "Image"
	case OptAgent:
		return "Agent"
	case OptSetup:
		return "Setup and services"
	case OptExtras:
		return "Allowed extras"
	case OptSudo:
		return "Sudo"
	case OptEdits:
		return "Edits and commands"
	case OptGPU:
		return "GPU"
	}
	return string(o)
}

type Avail int

const (
	Works Avail = iota
	SafeByDefault
	NotAvailable
)

type Cell struct {
	Avail Avail
	Text  string
}

func works(text string) Cell { return Cell{Works, text} }
func safe(text string) Cell  { return Cell{SafeByDefault, text} }
func na(text string) Cell    { return Cell{NotAvailable, text} }

var table = map[Option]map[core.SandboxType]Cell{
	OptFiles: {
		core.SandboxNone:   na("the agent sees your whole disk"),
		core.SandboxMac:    works("writes to the worktree, caches and temp; reads toolchains and the system, not your home"),
		core.SandboxDocker: safe("only what is mounted exists"),
		core.SandboxVM:     safe("only this repository is in the VM"),
	},
	OptGit: {
		core.SandboxNone:   na("git is fully writable"),
		core.SandboxMac:    works("enforced by file rules, parent folders pinned"),
		core.SandboxDocker: works("enforced by read-only mounts of whole folders"),
		core.SandboxVM:     works("enforced by read-only mounts, as in Docker"),
	},
	OptWorktrees: {
		core.SandboxNone:   na("the agent sees your whole disk"),
		core.SandboxMac:    works("hidden, readable or writable, by file rules; their .git pointers, hooks and .bento never writable"),
		core.SandboxDocker: works("hidden, or mounted read-only or writable; their .git pointers, hooks and .bento read-only"),
		core.SandboxVM:     works("hidden, or mounted read-only or writable, as in Docker"),
	},
	OptHome: {
		core.SandboxNone:   na("the agent uses your real ~/.claude, writable"),
		core.SandboxMac:    works("a per-space folder; ~/.claude's CLAUDE.md and other files read-only; settings limited to a safe subset"),
		core.SandboxDocker: works("mounted read-only and live; settings limited to a safe subset"),
		core.SandboxVM:     works("mounted read-only and live (as in Docker)"),
	},
	OptSkills: {
		core.SandboxNone:   na("the agent uses your skills as they are, writable"),
		core.SandboxMac:    works("read-only, off, or writable via file rules (including symlink targets)"),
		core.SandboxDocker: works("mounted read-only, off, or writable (including symlink targets)"),
		core.SandboxVM:     works("mounted read-only, off, or writable (as in Docker)"),
	},
	OptCaches: {
		core.SandboxNone:   na("tools use your Mac's own caches"),
		core.SandboxMac:    works("per-space or shared folders; your Mac's own read-only, or writable after a confirmation; no copy step"),
		core.SandboxDocker: works("per-space volumes"),
		core.SandboxVM:     works("inside the VM, shared by the space's agents"),
	},
	OptNetwork: {
		core.SandboxNone:   na("everything is reachable"),
		core.SandboxMac:    works("HTTPS and listed ports · Internet, your Mac's ports closed, the local network reachable · Internet and your Mac's ports · Host, as Internet and your Mac's ports"),
		core.SandboxDocker: works("HTTPS and listed ports · Internet · Internet and your Mac's ports · Host; addresses let through for the first two"),
		core.SandboxVM:     works("HTTPS and listed ports · Internet · Internet and your Mac's ports · Host (the VM's); addresses let through for the first two"),
	},
	OptSecrets: {
		core.SandboxNone:   na("it has your whole environment and Keychain"),
		core.SandboxMac:    works("Keychain denied; env-var secrets are readable by your other processes, file secrets are not readable by other sandboxes"),
		core.SandboxDocker: safe("nothing enters unless listed"),
		core.SandboxVM:     safe("nothing enters unless listed"),
	},
	OptDocker: {
		core.SandboxNone:   na("the agent uses your Docker, as you"),
		core.SandboxMac:    na("the socket is your whole Mac; Docker through bento comes later"),
		core.SandboxDocker: works("none, or your Docker's socket after a confirmation"),
		core.SandboxVM:     safe("its own Docker daemon, separate from your Mac's"),
	},
	OptTools: {
		core.SandboxNone:   na("tokens are readable on your Mac, so agents reach all spaces"),
		core.SandboxMac:    na("tokens are readable on your Mac, as with no sandbox"),
		core.SandboxDocker: works("this space only; never steers a less sandboxed agent"),
		core.SandboxVM:     works("off, or this space"),
	},
	OptPorts: {
		core.SandboxNone:   na("servers listen on your Mac directly"),
		core.SandboxMac:    na("servers listen on your Mac directly"),
		core.SandboxDocker: works("forwarded to the same localhost port on this Mac when listening"),
		core.SandboxVM:     works("forwarded to the same localhost port on this Mac (as in Docker)"),
	},
	OptLimits: {
		core.SandboxNone:   na("no boundary to apply them to"),
		core.SandboxMac:    na("macOS has no per-process limits"),
		core.SandboxDocker: works("memory and CPU per agent"),
		core.SandboxVM:     works("memory and CPU per agent, within the VM's limits"),
	},
	OptImage: {
		core.SandboxNone:   na("runs your Mac's own tools"),
		core.SandboxMac:    na("runs your Mac's own tools"),
		core.SandboxDocker: works("bento's image, or your Dockerfile"),
		core.SandboxVM:     works("bento's image, or your Dockerfile"),
	},
	OptAgent: {
		core.SandboxNone:   na("set in the Agent tab"),
		core.SandboxMac:    works("claude with your arguments"),
		core.SandboxDocker: works("claude with your arguments"),
		core.SandboxVM:     works("claude with your arguments"),
	},
	OptSetup: {
		core.SandboxNone:   na("nothing to set up"),
		core.SandboxMac:    works("environment, commands before the agent, services on the Mac"),
		core.SandboxDocker: works("environment, mounts, commands before the agent, services on the Mac"),
		core.SandboxVM:     works("environment, commands before the agent, services on the Mac"),
	},
	OptSudo: {
		core.SandboxNone:   na("agents run as you on your Mac"),
		core.SandboxMac:    na("agents run as you on your Mac; the Mac sandbox has no root to give"),
		core.SandboxDocker: works("root inside the container after you allow it; never on your Mac"),
		core.SandboxVM:     safe("already root inside its container (the VM only has this space's folders)"),
	},
	OptEdits: {
		core.SandboxNone:   na("agents ask as their programs do"),
		core.SandboxMac:    works("agents ask, or edit and run commands without asking, inside the sandbox"),
		core.SandboxDocker: works("agents ask, or edit and run commands without asking, inside the sandbox"),
		core.SandboxVM:     works("agents ask, or edit and run commands without asking, inside the sandbox"),
	},
	OptGPU: {
		core.SandboxNone:   na("agents use your Mac's GPU as you do"),
		core.SandboxMac:    works("Metal, for tests that draw"),
		core.SandboxDocker: works("the engine host's: NVIDIA through its Container Toolkit, or /dev/dri"),
		core.SandboxVM:     works("the VM's, when it has one"),
	},
	OptExtras: {
		core.SandboxNone:   na("nothing is blocked"),
		core.SandboxMac:    works("WebKit and new terminals, for tests that need them"),
		core.SandboxDocker: na("WebKit and new terminals are only available in the Mac sandbox"),
		core.SandboxVM:     na("WebKit and new terminals are only available in the Mac sandbox"),
	},
}

func Availability(t core.SandboxType, o Option) Cell {
	if row, ok := table[o]; ok {
		if c, ok := row[t]; ok {
			return c
		}
	}
	return na("unknown")
}

var inShort = map[Option][4]string{
	OptEdits:     {"As its program asks", "You choose", "You choose", "You choose"},
	OptGit:       {"Writable", "Protected", "Protected", "Protected"},
	OptWorktrees: {"All readable", "You choose", "You choose", "You choose"},
	OptHome:      {"Yours, writable", "Read-only", "Read-only", "Read-only"},
	OptSkills:    {"Yours, writable", "You choose", "You choose", "You choose"},
	OptCaches:    {"Your Mac's", "Per space, or shared", "Per space", "Per space"},
	OptNetwork:   {"Everything", "You choose", "You choose", "You choose"},
	OptSecrets:   {"All of yours", "No Keychain", "What you list", "What you list"},
	OptDocker:    {"Yours", "No", "If you allow it", "Its own"},
	OptSudo:      {"No", "No", "If you allow it", "Yes, inside it"},
	OptTools:     {"Every space", "Every space", "This space", "This space, or off"},
	OptImage:     {"Your Mac's tools", "Your Mac's tools", "bento's, or yours", "bento's, or yours"},
	OptAgent:     {"Set under Agent", "Your arguments", "Your arguments", "Your arguments"},
	OptSetup:     {"None", "Commands, services", "Commands, mounts", "Commands, services"},
	OptLimits:    {"None", "None", "Memory and CPU", "Memory and CPU"},
	OptGPU:       {"Yours", "Metal", "The engine's", "The VM's, if any"},
	OptExtras:    {"Everything", "WebKit, terminals", "No", "No"},
}

func Short(t core.SandboxType, o Option) string {
	words, ok := inShort[o]
	if !ok {
		return ""
	}
	switch t {
	case core.SandboxNone:
		return words[0]
	case core.SandboxMac:
		return words[1]
	case core.SandboxDocker:
		return words[2]
	case core.SandboxVM:
		return words[3]
	}
	return ""
}

func Exposes(t core.SandboxType, o Option) bool {
	if t != core.SandboxNone {
		return false
	}
	switch o {
	case OptGit, OptWorktrees, OptHome, OptSecrets, OptTools:
		return true
	}
	return false
}

func NetworkModes(t core.SandboxType) []core.NetworkMode {
	if t == core.SandboxNone {
		return nil
	}
	return slices.Clone(NetworkChoices)
}

var implemented = map[core.SandboxType]bool{core.SandboxNone: true, core.SandboxDocker: true, core.SandboxMac: true, core.SandboxVM: true}

func Implemented(t core.SandboxType) bool { return implemented[t] }
