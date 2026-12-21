package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
)

func remEnvEnvironmentWords(c concierge.Caller, macOS, macArch string) string {
	mac := machineName(macOS)
	var b strings.Builder
	b.WriteString("Your environment, from bento. ")
	b.WriteString("You run in a Linux container, Docker (" + osArch(c.Env.OS, c.Env.Arch) + "), on " + c.RemEnv + ", a remote environment (a Linux machine bento reaches over the user's ssh), not on " + mac + " (" + osArch(macOS, macArch) + "). ")
	b.WriteString("Everything this session starts runs there too: your commands, subagents, background jobs and whatever the user types into this session. ")
	b.WriteString("This worktree is " + c.RemEnv + "'s copy; what only " + mac + " has (its files, programs, apps and keychain) isn't here, and you reach " + mac + " only through bento's tools.")
	if s := remEnvGitWords(c, mac); s != "" {
		b.WriteString("\n\n" + s)
	}
	b.WriteString("\n\nWhat you can do from here: " + remEnvCanWords(c, mac))
	b.WriteString("\n\n" + whatLastsWords(c))
	b.WriteString("\n\n" + remEnvServerWords(c, mac))
	b.WriteString("\n\n" + remEnvRefusalWords(c, mac))
	return b.String()
}

func remEnvServerWords(c concierge.Caller, mac string) string {
	h := c.RemEnv
	tools := c.Access != core.AgentsNone && c.RemEnvTools
	s := "A server you start here: Docker publishes none of this container's ports on " + h + ", so nothing reaches it from outside on its own. " +
		forwardWords(tools, mac) + " " +
		"Someone else with bento and their own ssh key to " + h + " opens this agent from " + h + "'s page in Settings › Remote Environments and forwards the port in " + forward.PanelName + " on that tab. "
	switch {
	case (core.Sandbox{Network: c.Env.Network}).NoNetworkOnRemEnv():
		return s + "This container has no network of its own (the space's network rule, row sandbox.network): " + h + " itself and whoever logs in there reach the server only through bento, never at an address."
	case c.RemEnvMachineDocker:
		return s + "On " + h + " itself, and for anyone who logs in there (an ssh -L tunnel), a server listening on 0.0.0.0 is at this container's address on Docker's network (its line in /etc/hosts), which changes when the container starts again."
	}
	return s + "Docker on " + h + " is the account's own (rootless): this container's address is in a network of its own, which " + h + "'s shell and an ssh -L tunnel don't reach, only bento does."
}

func remEnvEnvironmentLine(c concierge.Caller, macOS, macArch string) string {
	mac := machineName(macOS)
	return "You run in a Docker container on " + c.RemEnv + ", a remote environment (a Linux machine bento reaches over the user's ssh), not on " + mac + " (" + osArch(macOS, macArch) + "): what must run on " + mac +
		" goes through bento's tools or a setting's row, or you tell the user to run it there, never in this session. " +
		"A server you start here reaches " + mac + " through forward_port, others as your session's start said."
}

func remEnvCanWords(c concierge.Caller, mac string) string {
	switch {
	case c.Access == core.AgentsNone:
		return "bento's tools are off for you (Settings › Concierge, the user's). What needs " + mac + " or another agent you ask the user for, naming what they do in bento: a menu item, a setting."
	case !c.RemEnvTools:
		return "bento's tools aren't given to agents on " + c.RemEnv + " (Settings › Remote Environments › " + c.RemEnv + ", bento's tools and GitHub; or the space's sandbox turns them off), the user's. " +
			"What needs " + mac + " or another agent you ask the user for, naming what they do in bento: a menu item, a setting."
	case c.Access == core.AgentsRead:
		return "commit, push and open_pr go on your card and run through bento, outside your container, once the user approves, push and open_pr at once where the space allows them (bento tells you); " +
			"anything else (a setting, another agent, a command on " + mac + ") you ask the user for, naming where in bento."
	}
	var parts []string
	if !c.SpaceToolsOff {
		parts = append(parts, "a fresh agent with a task in this space: create_worktrees or open_tabs, then send_prompts with the task (in another space you see, the card marks it outside your space)")
	}
	parts = append(parts,
		"push runs through bento, outside your container",
		"let your container reach more: propose_settings with the space's row (its network and packages are the container's on "+c.RemEnv+" too)",
		"anything the user does by hand in bento: find its tool (search your tools for bento's)")
	return strings.Join(parts, "; ") + ". Each waits on your card for the user's approval, unless the space allows it (bento tells you)."
}

func remEnvGitPlaces(sb core.Sandbox) []core.EnvPlace {
	if sb.Git == core.GitHidden {
		return []core.EnvPlace{{Name: "git", Access: core.EnvHidden, Row: "sandbox.git"}}
	}
	own, main := core.EnvRead, core.EnvRead
	if sb.Git == core.GitCommit {
		own = core.EnvWrite
	}
	if gitMovesMain(sb) {
		main = core.EnvWrite
	}
	return []core.EnvPlace{
		{Name: "this worktree's git (commits)", Access: own, Row: "sandbox.git"},
		{Name: "the main checkout's git (its HEAD and index: moving main there)", Access: main, Row: "sandbox.worktrees"},
	}
}

func remEnvGitWords(c concierge.Caller, mac string) string {
	own, main := gitAccess(c)
	cards := c.Access != core.AgentsNone && c.RemEnvTools
	land := "update_worktree with merge_into_base: it brings your commits to " + mac + "'s main checkout and moves main there"
	switch {
	case own == core.EnvWrite && main == core.EnvWrite && cards:
		return "Git is yours here, as in the user's terminal: commit, rebase and merge with git; main here is " + mac + "'s main, which bento keeps in step. " +
			"Land your finished branch on main with " + land + ", at once, as git would on " + mac + ". On your card unless the space allows them (bento tells you): push, open_pr and the code host's writes."
	case own == core.EnvWrite && cards:
		return "Git commits here, as in the user's terminal: commit and rebase with git; main here is " + mac + "'s main, which bento keeps in step. " +
			"Landing your branch on main goes on your card: " + land + ". On your card unless the space allows them (bento tells you): push, open_pr and the code host's writes."
	case own == core.EnvWrite:
		return "Git commits here, as in the user's terminal: commit and rebase with git; main here is " + mac + "'s main, which bento keeps in step. Landing your branch on main is the user's."
	case own != "" && cards:
		return "Git is " + accessWord(own) + " here: commits go on your card (commit), and landing on main too (" + land + ")."
	case own != "":
		return "Git is " + accessWord(own) + " here: commits and landing on main are the user's."
	}
	return ""
}

func remEnvRefusalWords(c concierge.Caller, mac string) string {
	s := "When the container says no (a read-only file system, permission denied, a host it can't reach, a command not found), that is the sandbox, not the task. "
	if c.Access == core.AgentsReadAsk && c.RemEnvTools {
		s += "First a tool above that does it outside the container, then the space's row that lets the container do it; only then "
	} else {
		s += "Then "
	}
	return s + "tell the user what to run and where: in a Shell on " + c.RemEnv + " tab of this worktree (" + core.KeyByDefault(core.KeyNewTab) + "; the account's login shell there, outside every container) or in a Terminal on " + mac + ", never as something to type into this session."
}

func keptUnseen(c concierge.Caller) bool {
	return c.Kept && c.Sandbox != core.SandboxNone && !c.Env.Set()
}

func keptPlace(t core.SandboxType) string {
	switch t {
	case core.SandboxMac:
		return "in bento's Mac sandbox"
	case core.SandboxVM:
		return "in the space's Private VM, Linux"
	}
	return "in a Linux container, Docker"
}

func keptWhereWords(t core.SandboxType, hostOS, hostArch string) string {
	mac := machineName(hostOS)
	return "You run " + keptPlace(t) + " on " + mac + " (" + osArch(hostOS, hostArch) + "), kept running in the background by Bento's daemon. " +
		"Everything this session starts runs there too: your commands, subagents, background jobs and whatever the user types into this session. " +
		"You reach " + mac + " only through bento's tools. What the sandbox reaches is what the space's sandbox settings give it."
}

func keptEnvironmentLine(t core.SandboxType, hostOS, hostArch string) string {
	mac := machineName(hostOS)
	return "You run " + keptPlace(t) + ", not on " + mac + " (" + osArch(hostOS, hostArch) + "): what must run on " + mac +
		" goes through bento's tools or a setting's row, or you tell the user to run it in a Terminal on " + mac + ", outside bento's sandboxes, never in this session."
}
