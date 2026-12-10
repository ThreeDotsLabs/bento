package spacesettings

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Source int

const (
	Default Source = iota
	Team
	You
	ThisMac
)

func (s Source) Pill() string {
	switch s {
	case Team:
		return "team"
	case You, ThisMac:
		return "local"
	}
	return "Default"
}

const BentoPillTip = "Kept by bento on this Mac, in no file"

func (s Source) Tag() string {
	switch s {
	case Team:
		return "Team"
	case You:
		return "You"
	case ThisMac:
		return "This Mac"
	}
	return "Default"
}

type Effect int

const (
	NoEffect Effect = iota
	NextCall
	NewAgents
	NewWorktrees
	NewConversation
	WhenItListens
	AtOnce
)

func (e Effect) Line() string {
	switch e {
	case NextCall:
		return "From each agent's next call: no restart"
	case NewAgents:
		return "New agents get it; running ones keep theirs until a restart"
	case NewWorktrees:
		return "New worktrees only"
	case NewConversation:
		return "Needs a new conversation"
	case WhenItListens:
		return "Forwarded when the port listens: no restart"
	case AtOnce:
		return "Shows at once"
	}
	return ""
}

type Direction int

const (
	Neutral Direction = iota
	Tighter
	Looser
)

func (d Direction) String() string {
	switch d {
	case Tighter:
		return "tighter"
	case Looser:
		return "looser"
	}
	return "neutral"
}

type Files uint8

const (
	InTeam Files = 1 << iota
	InYou
	InMac
	InFiles = InTeam | InYou
)

type Row struct {
	Key     string
	Label   string
	Help    string
	Files   Files
	Default string
	Effect  Effect
	change  func(r Row, old, new string) Direction
}

func (r Row) Direction(old, new string) Direction {
	if spacefile.SameValue(old, new) {
		return Neutral
	}
	return r.change(r, old, new)
}

func (r Row) EffectOf(old, new string) Effect {
	if r.Key == "agent.command" && agentKind(old) != agentKind(new) {
		return NewConversation
	}
	if r.Key == "sandbox.other-spaces.*" && reachOf(old).Read != reachOf(new).Read {
		return NewAgents
	}
	return r.Effect
}

func Find(key string) (Row, bool) {
	for _, r := range Rows {
		if r.Key == key {
			return r, true
		}
	}
	for _, r := range Rows {
		if spacefile.MatchPath(r.Key, key) && len(spacefile.SplitPath(r.Key)) == len(spacefile.SplitPath(key)) {
			return r, true
		}
	}
	return Row{}, false
}

func MacKeys() []string {
	var out []string
	for _, r := range Rows {
		if r.Files == InMac {
			out = append(out, r.Key)
		}
	}
	return slices.Clip(out)
}

var Rows = []Row{
	{Key: "agent.command", Label: "Command", Help: "What a new agent runs, as you'd type it in a terminal, wrappers too.", Files: InFiles, Default: "claude", Effect: NewAgents, change: script},
	{Key: "agent.dir", Label: "Starts in", Help: "The folder of the worktree an agent starts in.", Files: InFiles, Default: ".", Effect: NewConversation, change: neutral},
	{Key: "agent.effort", Label: "Effort", Help: "How hard a new agent thinks: claude's --effort, codex's model_reasoning_effort; the model's own when not set.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "run", Label: "Run", Help: "The command the Run button starts, on your Mac, in the active worktree.", Files: InFiles, Effect: NextCall, change: script},
	{Key: "icon", Label: "Icon", Help: "The icon of the space's tile in the Spaces list, ⌘E, Agents, ⌘N and Settings: auto (what its name means, or its letters), letters, or a Phosphor icon's name (phosphoricons.com).", Files: InFiles, Default: "auto", Effect: AtOnce, change: neutral},
	{Key: "colour", Label: "Colour", Help: "The colour of the space's tile: auto (what its name brings) or one of the tile's colours.", Files: InFiles, Default: "auto", Effect: AtOnce, change: neutral},
	{Key: "account", Label: "Account", Help: "The account the space's agents sign in with.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "accounts.*", Label: "Account of this repository", Help: "An account the repository defines, and the script on your Mac that gets its key.", Files: InFiles, Effect: NewAgents, change: script},

	{Key: "sandbox.runs-in", Label: "Runs in", Help: "Where the agents run: on your Mac, in the Mac sandbox, in Docker or in a Private VM.", Files: InFiles, Default: "none", Effect: NewAgents, change: ranked("vm", "docker", "mac", "none")},
	{Key: "sandbox.network", Label: "Network", Help: "What the agents can reach: the internet, your Mac's ports, the engine's own network.", Files: InFiles, Effect: NewAgents, change: ranked("listed", "no-local", "open", "host")},
	{Key: "sandbox.except", Label: "Addresses let through", Help: "Addresses on your Mac or your network the agents can reach anyway.", Files: InFiles, Effect: NewAgents, change: grows},
	{Key: "sandbox.ports", Label: "Listed ports", Help: "Ports of the sandbox the space's file forwards to this Mac's localhost, on the same number, when they start listening.", Files: InFiles, Effect: WhenItListens, change: grows},
	{Key: "sandbox.docker", Label: "Docker inside", Help: "Whether the agents reach a Docker engine.", Files: InFiles, Default: "none", Effect: NewAgents, change: ranked("none", "socket")},
	{Key: "sandbox.allow-sudo", Label: "Root (sudo)", Help: "Whether sudo works inside the container: root there, never on your Mac.", Files: InFiles, Default: "false", Effect: NewAgents, change: onLooser},
	{Key: "sandbox.git", Label: "Git", Help: "What the agents can do with git: nothing, read, or commit, in the main checkout and in worktrees.", Files: InFiles, Default: "read-only", Effect: NewAgents, change: ranked("hidden", "read-only", "commit")},
	{Key: "sandbox.worktrees", Label: "Other worktrees", Help: "Whether an agent sees the space's other worktrees.", Files: InFiles, Default: "hidden", Effect: NewAgents, change: ranked("hidden", "read", "write")},
	{Key: "sandbox.home", Label: "Home config", Help: "What of ~/.claude (Codex: ~/.codex) on your Mac the agents get: it live and read-only, a copy made once, or nothing.", Files: InFiles, Default: "live", Effect: NewAgents, change: ranked("none", "shared", "live")},
	{Key: "sandbox.skills", Label: "Skills from your home folder", Help: "Whether the agents get the skills in your home folder (Claude Code: ~/.claude/skills and where its links lead; Codex: ~/.agents/skills and ~/.codex/skills): off, read-only, or read and write.", Files: InFiles, Default: "read", Effect: NewAgents, change: ranked("off", "read", "write")},
	{Key: "sandbox.tools", Label: ToolsLabel, Help: "Whether the agents put commits, pushes, pull requests and new worktrees on a card for you, and read your Agents list, or work in their files and terminal only.", Files: InFiles, Default: "space", Effect: NewAgents, change: ranked("off", "space", "all")},
	{Key: "sandbox.other-spaces.*", Label: "Your other spaces", Help: "What the agents know of another space of yours: that it exists, what is in progress there, its files to read; every other space, or one by its folder.", Files: InYou, Effect: NextCall, change: reachChange},
	{Key: "sandbox.image.dockerfile", Label: "Dockerfile", Help: "The image is built from this Dockerfile instead of bento's.", Files: InFiles, Effect: NewAgents, change: script},
	{Key: "sandbox.image.context", Label: "Build folder", Help: "The folder the Dockerfile is built in.", Files: InFiles, Effect: NewAgents, change: script},
	{Key: "sandbox.image.tag", Label: "Image tag", Help: "The name the built image is kept under.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.image.user", Label: "Image user", Help: "The user the agent runs as in the image.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.image.own-claude", Label: "The image's own Claude Code", Help: "Use the Claude Code the image has instead of bento's, in your Mac's version.", Files: InFiles, Default: "false", Effect: NewAgents, change: neutral},
	{Key: "sandbox.image.args.*", Label: "Build argument", Help: "A value the image is built with, or a command on your Mac whose answer it is.", Files: InFiles, Effect: NewAgents, change: script},
	{Key: "sandbox.agent", Label: "Command inside (older)", Help: "The agent's command inside the sandbox, over Command: can only be removed.", Files: InFiles, Effect: NewAgents, change: script},
	{Key: "sandbox.env.*", Label: "Variable", Help: "A variable the agents get; from-mac passes your Mac's.", Files: InFiles, Effect: NewAgents, change: grows},
	{Key: "sandbox.caches.*", Label: "Cache", Help: "Where a package cache lives (Go, npm, pnpm, Yarn, uv, Poetry, pip, Maven, Gradle, NuGet, Composer, SwiftPM): per space, shared, with your Mac's downloads read-only, or your Mac's own folder.", Files: InFiles, Effect: NewAgents, change: cache},
	{Key: "sandbox.built-inside", Label: "Folders built inside", Help: "Folders of the worktree kept in the sandbox, not shared with your Mac.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.folders.*", Label: "Extra folder", Help: "A folder of your Mac the agents see, read-only or writable.", Files: InFiles, Effect: NewAgents, change: grows},
	{Key: "sandbox.secrets.*", Label: "Secret", Help: "A secret the agents get, and the command on your Mac that gets it.", Files: InFiles, Effect: NewAgents, change: script},
	{Key: "sandbox.setup", Label: "Setup", Help: "A script run where the agent runs, before it, at every start.", Files: InFiles, Effect: NewAgents, change: script},
	{Key: "sandbox.services.*", Label: "Service", Help: "A command on your Mac the agents use, started when it doesn't answer.", Files: InFiles, Effect: NewAgents, change: script},
	{Key: "sandbox.limits.memory-mb", Label: "Memory", Help: "The most memory an agent's container may use.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.limits.cpus", Label: "CPUs", Help: "The most CPUs an agent's container may use.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.limits.memory-percent", Label: "Memory, in percent", Help: "The most memory an agent's container may use, in percent of what the engine has.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.limits.cpus-percent", Label: "CPUs, in percent", Help: "The most CPUs an agent's container may use, in percent of what the engine has.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.vm.cpus", Label: "VM CPUs", Help: "The Private VM's CPUs.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.vm.memory-gb", Label: "VM memory", Help: "The Private VM's memory.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.vm.disk-gb", Label: "VM disk", Help: "The Private VM's disk; it grows at the VM's next start and never shrinks.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "sandbox.vm.stop-after-min", Label: "VM stops after", Help: "Minutes the Private VM keeps running with no agent.", Files: InFiles, Effect: NextCall, change: neutral},
	{Key: "sandbox.extras", Label: "GPU and extras", Help: "The GPU, and the Mac sandbox's extras (WebKit, terminals).", Files: InFiles, Effect: NewAgents, change: grows},

	{Key: "mcp.through", Label: "Who signs in", Help: "Who holds the MCP servers' sign-ins: bento, or the agent.", Files: InFiles, Default: "bento", Effect: NewAgents, change: ranked("bento", "agent")},
	{Key: "mcp.hold-writes", Label: "Writes wait (older)", Help: "The older word for whether tools that change or delete ask first.", Files: InFiles, Effect: NextCall, change: ranked("yes", "no")},
	{Key: "mcp.read-only", Label: "Reads", Help: "Every server's tools that only read: off, asks, or runs.", Files: InFiles, Effect: NextCall, change: rule},
	{Key: "mcp.not-marked", Label: "Changes", Help: "Every server's tools not marked as reads or deletes: off, asks, or runs.", Files: InFiles, Effect: NextCall, change: rule},
	{Key: "mcp.destructive", Label: "Deletes", Help: "Every server's tools marked as deleting: off, asks, or runs.", Files: InFiles, Effect: NextCall, change: rule},
	{Key: "mcp.servers.*.through", Label: "Who signs in to this server", Help: "Who holds this server's sign-in: bento, or the agent.", Files: InFiles, Effect: NewAgents, change: ranked("bento", "agent")},
	{Key: "mcp.servers.*.hold-writes", Label: "This server's writes wait (older)", Help: "The older word for whether this server's writes ask first.", Files: InFiles, Effect: NextCall, change: ranked("yes", "no")},
	{Key: "mcp.servers.*.read-only", Label: "This server's reads", Help: "This server's tools that only read: off, asks, or runs.", Files: InFiles, Effect: NextCall, change: rule},
	{Key: "mcp.servers.*.not-marked", Label: "This server's changes", Help: "This server's tools not marked as reads or deletes: off, asks, or runs.", Files: InFiles, Effect: NextCall, change: rule},
	{Key: "mcp.servers.*.destructive", Label: "This server's deletes", Help: "This server's tools marked as deleting: off, asks, or runs.", Files: InFiles, Effect: NextCall, change: rule},
	{Key: "mcp.servers.*.tools.*", Label: "Tool", Help: "One tool by name: off, asks, or runs.", Files: InFiles, Effect: NextCall, change: rule},

	{Key: "worktree.path", Label: "Where a worktree goes", Help: "The folder of a new worktree, from the main checkout.", Files: InFiles, Default: ".worktrees/{{ branch }}", Effect: NewWorktrees, change: neutral},
	{Key: "worktree.on-create", Label: "When a worktree is made", Help: "A script on your Mac, in the new checkout, before its first agent.", Files: InFiles, Effect: NewWorktrees, change: script},
	{Key: "worktree.on-remove", Label: "When a worktree is removed", Help: "A script on your Mac, in the checkout, before it is removed.", Files: InFiles, Effect: NextCall, change: script},

	{Key: "review.disabled", Label: "Patterns switched off", Help: "Built-in or .gitattributes patterns this space doesn't use.", Files: InFiles, Effect: NextCall, change: neutral},
	{Key: "review.patterns", Label: "Patterns", Help: "Files of this repository that are generated, vendored, lock files or fixtures.", Files: InFiles, Effect: NextCall, change: neutral},
	{Key: "review.rules.*", Label: "Review rule", Help: "How a review rule treats its files here: fold, lower, or off.", Files: InFiles, Effect: NextCall, change: neutral},

	{Key: "tools.*", Label: "Tool", Help: "A tool from bento's catalogue and the version agents get, the same in Docker, the Private VM and the Mac sandbox.", Files: InFiles, Effect: NewAgents, change: neutral},
	{Key: "tool-updates.*", Label: "Tool's updates", Help: "How a tool takes a newer release: bento asks before each one unless this says it updates by itself, three days after a release or at once.", Files: InFiles, Effect: NewAgents, change: toolUpdatesChange},
	{Key: "packages", Label: "Packages", Help: "apt packages added to bento's image: installed as root when the image is built, Linux only.", Files: InFiles, Effect: NewAgents, change: grows},

	{Key: "mac.github-reads", Label: "GitHub reads", Help: "What of the space's repositories the agents may read through bento's GitHub.", Files: InMac, Effect: NextCall, change: githubReads},
	{Key: core.NewWorktreesOnKey, Label: core.NewWorktreesOnLabel, Help: "Where the space's new worktrees start when no other place is picked: This Mac, or one of this Mac's remote environments by its name.", Files: InMac, Default: core.ThisMac, Effect: NewWorktrees, change: neutral},
	{Key: core.ForwardRulesKey, Label: "Always forward", Help: "Ports of every agent's sandbox in the space forwarded to this Mac's localhost, on the same number, when they start listening: kept on this Mac, in no file.", Files: InMac, Effect: WhenItListens, change: grows},
	{Key: "mac.agent-tools", Label: "Agents' bento tools", Help: "Whether the space's agents can notify you and propose worktrees.", Files: InMac, Default: "true", Effect: NextCall, change: onLooser},
	{Key: "mac.server-reviews", Label: "Servers you allowed", Help: "The MCP servers you allowed for this space, for a task, or never.", Files: InMac, Effect: NewAgents, change: grows},
	{Key: "mac.script-consent", Label: "Scripts on your Mac", Help: "The repository's scripts you allowed on your Mac, each for its exact text, kept by repository.", Files: InMac, Default: "false", Effect: NextCall, change: onLooser},
	{Key: "mac.scripts.*", Label: "Script on your Mac", Help: "Whether a script of the repository's files runs on your Mac without asking: allowed for its exact text, asks first, or doesn't run.", Files: InMac, Default: "asks", Effect: NextCall, change: ranked("never", "asks", "allowed")},
	{Key: "mac.scripts.*.*", Label: "Script on your Mac", Help: "Whether a script of the repository's files runs on your Mac without asking: allowed for its exact text, asks first, or doesn't run.", Files: InMac, Default: "asks", Effect: NextCall, change: ranked("never", "asks", "allowed")},
}

const ToolsLabel = "Agents use bento's MCP"
