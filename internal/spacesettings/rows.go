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
		return "the team"
	case You, ThisMac:
		return "only you"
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

type Class int

const (
	NoClass Class = iota
	NeverAsks
	AsksIfLooser
	AlwaysAsks
)

func (c Class) String() string {
	switch c {
	case NeverAsks:
		return "never asks"
	case AsksIfLooser:
		return "asks if looser"
	case AlwaysAsks:
		return "always asks"
	}
	return "no class"
}

type Files uint8

const (
	InTeam Files = 1 << iota
	InYou
	InMac
	InFiles = InTeam | InYou
)

type Row struct {
	Key       string
	Label     string
	Help      string
	AgentHelp string
	Files     Files
	Default   string
	Effect    Effect
	Class     Class
	change    func(r Row, old, new string) Direction
}

func (r Row) HelpForAgent() string {
	switch {
	case r.Help != "" && r.AgentHelp != "":
		return r.Help + " " + r.AgentHelp
	case r.AgentHelp != "":
		return r.AgentHelp
	default:
		return r.Help
	}
}

func (r Row) Direction(old, new string) Direction {
	if spacefile.SameValue(old, new) {
		return Neutral
	}
	switch r.Class {
	case NeverAsks:
		return Neutral
	case AlwaysAsks:
		return Looser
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
	{Key: "agent.command", Label: "Command", Help: "Command run for each new agent (supports wrappers).", Files: InFiles, Default: "claude", Effect: NewAgents, Class: AsksIfLooser, change: agentCommand},
	{Key: "agent.dir", Label: "Starts in", Help: "Worktree subfolder where agents start.", Files: InFiles, Default: ".", Effect: NewConversation, Class: NeverAsks, change: neutral},
	{Key: "agent.effort", Label: "Effort", Help: "Reasoning effort for new agents.", AgentHelp: "Empty uses the model's default. Maps to claude's --effort or codex's model_reasoning_effort.", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "run", Label: "Run", Help: "Command started on your Mac in the active worktree.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: script},
	{Key: "run-name", Label: "Run is called", Help: "What menus call the Run command.", AgentHelp: "Empty: the command itself.", Files: InFiles, Effect: AtOnce, Class: NeverAsks, change: neutral},
	{Key: "icon", Label: "Icon", Help: "Tile icon in sidebars and pickers.", AgentHelp: "Values: auto (inferred from name, or letters), letters, or a Phosphor icon name (phosphoricons.com).", Files: InFiles, Default: "auto", Effect: AtOnce, Class: NeverAsks, change: neutral},
	{Key: "colour", Label: "Colour", AgentHelp: "Tile colour: auto (from the space name) or a preset colour.", Files: InFiles, Default: "auto", Effect: AtOnce, Class: NeverAsks, change: neutral},
	{Key: "account", Label: "Account", AgentHelp: "Account name used by this space's agents.", Files: InFiles, Effect: NewAgents, Class: AlwaysAsks, change: neutral},
	{Key: "accounts.*", Label: "Account of this repository", Help: "Repository-defined account and the script on your Mac that fetches its key.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: script},

	{Key: "sandbox.runs-in", Label: "Runs in", AgentHelp: "Where agents run. Values: none (your Mac), mac (Mac sandbox), docker, or vm (Private VM).", Files: InFiles, Default: "none", Effect: NewAgents, Class: AsksIfLooser, change: ranked("vm", "docker", "mac", "none")},
	{Key: "sandbox.network", Label: "Network", AgentHelp: "Network access allowed for agents: one of the words, or another combination of its parts as {internet: every-port|https|listed-addresses, mac-ports: true, local-network: true}, a box only where it is ticked. At listed-addresses agents reach only what sandbox.except lists (exact names, no *.), their model and bento; no name server. On a Claude plan Anthropic's API takes any account's sign-in.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: networkChange},
	{Key: "sandbox.except", Label: "Addresses let through", Help: "Host or network addresses allowed through the sandbox firewall.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: grows},
	{Key: "sandbox.ports", Label: "Listed ports", Help: "Sandbox ports forwarded to localhost when they start listening.", Files: InFiles, Effect: WhenItListens, Class: AsksIfLooser, change: grows},
	{Key: "sandbox.docker", Label: "Docker inside", AgentHelp: "Whether agents can reach a Docker engine.", Files: InFiles, Default: "none", Effect: NewAgents, Class: AsksIfLooser, change: ranked("none", "socket")},
	{Key: "sandbox.allow-sudo", Label: "Root (sudo)", Help: "Allows sudo inside the container (never on your Mac).", Files: InFiles, Default: "false", Effect: NewAgents, Class: AsksIfLooser, change: onLooser},
	{Key: "sandbox.edits-and-commands", Label: "Edits and commands", Help: "Whether agents in this space's sandbox ask before each edit and command.", AgentHelp: "ask, or allow: Claude Code, Codex and OpenCode in the space's sandbox edit files and run commands without asking, now and later. The user's own (space.local.yml), never the team's. Holds only for agents that start in the space's sandbox. Propose allow only when the user's own words ask for it, or, when you are the Concierge, in the call that sets up a sandbox they asked you for; its row always waits unticked, for the user's own tick.", Files: InYou, Default: "ask", Effect: NewAgents, Class: AsksIfLooser, change: ranked("ask", "allow")},
	{Key: "sandbox.git", Label: "Git", Help: "In the main checkout and worktrees.", AgentHelp: "Git access in the main checkout and worktrees: hidden, read-only, or commit.", Files: InFiles, Default: "read-only", Effect: NewAgents, Class: AsksIfLooser, change: ranked("hidden", "read-only", "commit")},
	{Key: "sandbox.worktrees", Label: "Other worktrees", AgentHelp: "Access to the space's other worktrees: hidden, read, or write.", Files: InFiles, Default: "hidden", Effect: NewAgents, Class: AsksIfLooser, change: ranked("hidden", "read", "write")},
	{Key: "sandbox.home", Label: "Home config", Help: "How ~/.claude (or ~/.codex) is shared with agents.", AgentHelp: "Values: live (read-only), shared (one-time copy), or none.", Files: InFiles, Default: "live", Effect: NewAgents, Class: AsksIfLooser, change: ranked("none", "shared", "live")},
	{Key: "sandbox.skills", Label: "Skills from your home folder", AgentHelp: "Access to skills in your home folder: off, read, or write. Claude Code reads ~/.claude/skills (following symlinks); Codex reads ~/.agents/skills and ~/.codex/skills.", Files: InFiles, Default: "read", Effect: NewAgents, Class: AsksIfLooser, change: ranked("off", "read", "write")},
	{Key: "sandbox.tools", Label: ToolsLabel, Help: "Lets agents propose git/worktree cards and read the Agents list.", Files: InFiles, Default: "space", Effect: NewAgents, Class: AsksIfLooser, change: ranked("off", "space", "all")},
	{Key: "sandbox.other-spaces.*", Label: "Your other spaces", Help: "What agents can see of your other spaces (existence, progress, or files).", AgentHelp: "Key suffix is \"every\" or a space folder path.", Files: InYou, Effect: NextCall, Class: AsksIfLooser, change: reachChange},
	{Key: "sandbox.image.dockerfile", Label: "Dockerfile", Help: "Custom Dockerfile used instead of bento's default.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: script},
	{Key: "sandbox.image.context", Label: "Build folder", AgentHelp: "Build context folder for the Dockerfile.", Files: InFiles, Effect: NewAgents, Class: AlwaysAsks, change: script},
	{Key: "sandbox.image.tag", Label: "Image tag", AgentHelp: "Tag name for the built sandbox image.", Files: InFiles, Effect: NewAgents, Class: AlwaysAsks, change: neutral},
	{Key: "sandbox.image.user", Label: "Image user", AgentHelp: "User account the agent runs as inside the container.", Files: InFiles, Effect: NewAgents, Class: AlwaysAsks, change: neutral},
	{Key: "sandbox.image.own-claude", Label: "The image's own Claude Code", Help: "Use the Claude Code installed in the image instead of bento's.", Files: InFiles, Default: "false", Effect: NewAgents, Class: AsksIfLooser, change: onLooser},
	{Key: "sandbox.image.args.*", Label: "Build argument", Help: "Docker build arg value, or a command on your Mac whose output supplies it.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: script},
	{Key: "sandbox.agent", Label: "Command inside (older)", Help: "Legacy override for Command inside the sandbox (can only be removed).", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: script},
	{Key: "sandbox.env.*", Label: "Variable", Help: "Environment variable passed to agents.", AgentHelp: "Set a literal value or {from-mac: true} to forward your Mac's variable.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: valued},
	{Key: "sandbox.caches.*", Label: "Cache", Help: "Package manager cache for Go, npm, pnpm, Yarn, uv, Poetry, pip, Maven, Gradle, NuGet, Composer, and SwiftPM.", AgentHelp: "Values: fresh, shared, copy, mac-read (or gomac), mac, off, or {start, path, volume}.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: cache},
	{Key: "sandbox.built-inside", Label: "Folders built inside", Help: "Worktree folders kept inside the sandbox instead of shared with your Mac.", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.folders.*", Label: "Extra folder", Help: "Folder of your Mac mounted for agents (read-only or writable).", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: folder},
	{Key: "sandbox.secrets.*", Label: "Secret", Help: "Secret passed to agents via a command on your Mac.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: script},
	{Key: "sandbox.setup", Label: "Setup", Help: "Script run before each agent starts, inside its environment.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: script},
	{Key: "sandbox.services.*", Label: "Service", Help: "Service command on your Mac started on demand when agents try to reach it.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: script},
	{Key: "sandbox.limits.memory-mb", Label: "Memory", AgentHelp: "Maximum container memory in MB.", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.limits.cpus", Label: "CPUs", AgentHelp: "Maximum container CPUs.", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.limits.memory-percent", Label: "Memory, in percent", AgentHelp: "Percentage of Docker's memory limit.", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.limits.cpus-percent", Label: "CPUs, in percent", AgentHelp: "Percentage of Docker's CPU limit.", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.vm.cpus", Label: "VM CPUs", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.vm.memory-gb", Label: "VM memory", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.vm.disk-gb", Label: "VM disk", Help: "Private VM disk size in GB (grows on next start; never shrinks).", Files: InFiles, Effect: NewAgents, Class: NeverAsks, change: neutral},
	{Key: "sandbox.vm.stop-after-min", Label: "VM stops after", AgentHelp: "Minutes of idle time (no running agents) before the Private VM stops.", Files: InFiles, Effect: NextCall, Class: NeverAsks, change: neutral},
	{Key: "sandbox.extras", Label: "GPU and extras", Help: "The GPU, and the Mac sandbox's extras (WebKit, terminals).", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: grows},

	{Key: "mcp.through", Label: "Who signs in", Help: "Whether bento or the agent holds MCP server credentials.", Files: InFiles, Default: "bento", Effect: NewAgents, Class: AsksIfLooser, change: ranked("bento", "agent")},
	{Key: "mcp.hold-writes", Label: "Writes wait (older)", Help: "Legacy setting for whether write/delete tools ask first.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: ranked("yes", "no")},
	{Key: "mcp.read-only", Label: "Reads", Help: "Default policy for read-only MCP tools.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: rule},
	{Key: "mcp.not-marked", Label: "Changes", Help: "Default policy for MCP tools that modify state.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: rule},
	{Key: "mcp.destructive", Label: "Deletes", Help: "Default policy for destructive MCP tools.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: rule},
	{Key: "mcp.servers.*.through", Label: "Who signs in to this server", AgentHelp: "Whether bento or the agent holds this server's sign-in.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: ranked("bento", "agent")},
	{Key: "mcp.servers.*.hold-writes", Label: "This server's writes wait (older)", AgentHelp: "Legacy setting for whether this server's write tools ask first.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: ranked("yes", "no")},
	{Key: "mcp.servers.*.read-only", Label: "This server's reads", AgentHelp: "Policy for this server's read-only tools: off, asks, or runs.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: rule},
	{Key: "mcp.servers.*.not-marked", Label: "This server's changes", AgentHelp: "Policy for this server's tools that modify state: off, asks, or runs.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: rule},
	{Key: "mcp.servers.*.destructive", Label: "This server's deletes", AgentHelp: "Policy for this server's destructive tools: off, asks, or runs.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: rule},
	{Key: "mcp.servers.*.tools.*", Label: "Tool", AgentHelp: "Policy for a specific MCP tool: off, asks, or runs.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: rule},

	{Key: "worktree.path", Label: "Where a worktree goes", Help: "Path for new worktrees, relative to the main checkout.", Files: InFiles, Default: ".worktrees/{{ branch }}", Effect: NewWorktrees, Class: AlwaysAsks, change: neutral},
	{Key: "worktree.on-create", Label: "When a worktree is made", Help: "Script run on your Mac in the new checkout before its first agent.", Files: InFiles, Effect: NewWorktrees, Class: AsksIfLooser, change: script},
	{Key: "worktree.on-remove", Label: "When a worktree is removed", Help: "Script run on your Mac in the checkout before removal.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: script},

	{Key: "review.disabled", Label: "Patterns switched off", Help: "Built-in or .gitattributes patterns disabled for this space.", Files: InFiles, Effect: NextCall, Class: NeverAsks, change: neutral},
	{Key: "review.patterns", Label: "Patterns", Help: "Custom globs marking generated, vendored, lock, or fixture files.", Files: InFiles, Effect: NextCall, Class: AsksIfLooser, change: patterns},
	{Key: "review.rules.*", Label: "Review rule", AgentHelp: "How a review rule treats matching files here: fold, lower, or off.", Files: InFiles, Effect: NextCall, Class: NeverAsks, change: neutral},

	{Key: "tools.*", Label: "Tool", Help: "Pinned tool version from bento's catalogue across all sandboxes.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: valued},
	{Key: "tool-updates.*", Label: "Tool's updates", AgentHelp: "When a tool updates: asks (ask first), after-3-days (three days after release), or at-once.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: toolUpdatesChange},
	{Key: "packages", Label: "Packages", Help: "apt packages installed as root in the Linux sandbox image.", Files: InFiles, Effect: NewAgents, Class: AsksIfLooser, change: grows},

	{Key: "mac.github-reads", Label: "GitHub reads", Help: "Repositories agents can read via bento's GitHub integration.", Files: InMac, Effect: NextCall, change: githubReads},
	{Key: GitHubWritesKey, Label: "GitHub writes", Help: "What agents change on GitHub through bento without asking, per repository and area.", AgentHelp: "Rows [{repo: \"owner/name\", code: yes, pull_requests: ask, issues: no, actions: ask, merges: ask}]: yes runs at once, ask goes on the card, no refuses; yes only on the space's own repositories. Your own space's change always goes on your card.", Files: InMac, Effect: NextCall, change: githubWritesDirection},
	{Key: ChangesKey, Label: "Changes in bento", Help: "What agents change in bento itself without asking: worktrees, agents, tabs.", AgentHelp: "A map {in-bento: yes, close_tab: no}: in-bento answers for worktrees, agents and tabs, a tool's kind sets it apart; yes runs at once, ask goes on the card, no refuses. Your own space's change always goes on your card.", Files: InMac, Effect: NextCall, change: changesDirection},
	{Key: core.NewWorktreesOnKey, Label: core.NewWorktreesOnLabel, Help: "Default location for new worktrees (This Mac or a remote environment).", Files: InMac, Default: core.ThisMac, Effect: NewWorktrees, change: neutral},
	{Key: core.ForwardRulesKey, Label: "Always forward", Help: "Sandbox ports forwarded to localhost on this Mac when they start listening.", Files: InMac, Effect: WhenItListens, change: grows},
	{Key: "mac.agent-tools", Label: "Agents' bento tools", Help: "Lets agents send notifications and propose worktrees.", Files: InMac, Default: "true", Effect: NextCall, change: onLooser},
	{Key: core.RepoTrustKey, Label: "Repository", Help: "Whether space.yml waits for your Allow (Restricted) or applies without asking (Trusted).", AgentHelp: "Values: restricted or trusted. Only the user sets it: a change goes on your card, amber, and Approve is theirs.", Files: InMac, Default: core.RepoTrustRestricted, Effect: NewAgents, change: ranked(core.RepoTrustRestricted, core.RepoTrustTrusted)},
	{Key: "mac.server-reviews", Label: "Servers you allowed", Help: "MCP servers allowed for this space, a task, or never.", Files: InMac, Effect: NewAgents, change: grows},
	{Key: "mac.script-consent", Label: "Scripts on your Mac", Help: "Repository scripts you allowed on your Mac, keyed by exact text.", Files: InMac, Default: "false", Effect: NextCall, change: onLooser},
	{Key: "mac.scripts.*", Label: "Script on your Mac", Help: "Whether this repository script can run on your Mac without asking.", AgentHelp: "Values: asks (asks first), allowed (for exact text), or never.", Files: InMac, Default: "asks", Effect: NextCall, change: ranked("never", "asks", "allowed")},
	{Key: "mac.scripts.*.*", Label: "Script on your Mac", Help: "Whether this repository script can run on your Mac without asking.", AgentHelp: "Values: asks (asks first), allowed (for exact text), or never.", Files: InMac, Default: "asks", Effect: NextCall, change: ranked("never", "asks", "allowed")},
}

type KeyClass struct {
	Key   string
	Label string
	Class Class
}

var RowlessKeys = []KeyClass{
	{Key: "frozen.*", Label: "Frozen files of", Class: AlwaysAsks},
	{Key: "frozen-packages", Label: "Frozen packages", Class: AlwaysAsks},
	{Key: "actions", Label: "Actions", Class: AlwaysAsks},
}

func rowless(key string) (KeyClass, bool) {
	for _, k := range RowlessKeys {
		if k.Key == key || spacefile.MatchPath(k.Key, key) && len(spacefile.SplitPath(k.Key)) == len(spacefile.SplitPath(key)) {
			return k, true
		}
	}
	return KeyClass{}, false
}

func ClassOf(key string) Class {
	if r, ok := Find(key); ok {
		return r.Class
	}
	if k, ok := rowless(key); ok {
		return k.Class
	}
	return NoClass
}

const ToolsLabel = "Agents use bento's MCP"
