package core

import "strings"

type settingWords struct {
	prefix, suffix string
	noun, button   string
}

var spaceSettingWords = []settingWords{
	{"agent.command", "", "the command that starts agents", "Agent Command"},
	{"agent.dir", "", "the folder where agents start", "Start Folder"},
	{"agent.effort", "", "the effort of agents", "Effort"},
	{"run-name", "", "the name of the Run command", "Run Command's Name"},
	{"run", "", "the Run command", "Run Command"},
	{"icon", "", "the space's icon", "Icon"},
	{"colour", "", "the space's colour", "Colour"},
	{"account", "", "the account of agents", "Account"},

	{RunsInKey, "", "where agents run", "Where Agents Run"},
	{"sandbox.network", "", "the network access of agents", "Network Access"},
	{"sandbox.except", "", "the addresses let through to agents", "Addresses"},
	{"sandbox.ports", "", "the ports forwarded from sandboxes", "Forwarded Ports"},
	{"sandbox.docker", "", "the Docker access of agents", "Docker Access"},
	{"sandbox.allow-sudo", "", "the root access of agents", "Root Access"},
	{"sandbox.edits-and-commands", "", "whether agents ask before edits and commands", "Edits and Commands"},
	{"sandbox.git", "", "the git access of agents", "Git Access"},
	{"sandbox.worktrees", "", "the access of agents to other worktrees", "Worktree Access"},
	{"sandbox.home", "", "what agents get of your home config", "Home Config"},
	{"sandbox.skills", "", "the access of agents to your skills", "Skills Access"},
	{"sandbox.tools", "", "the bento tools of agents", "bento Tools"},
	{"sandbox.other-spaces.", "", "what agents see of your other spaces", "Other Spaces"},
	{"sandbox.image.dockerfile", "", "the sandbox's Dockerfile", "Dockerfile"},
	{"sandbox.image.context", "", "the folder the sandbox's image is built from", "Build Folder"},
	{"sandbox.image.tag", "", "the tag of the sandbox's image", "Image Tag"},
	{"sandbox.image.user", "", "the user agents run as", "Image User"},
	{"sandbox.image.own-claude", "", "which Claude Code agents run", "Claude Code"},
	{"sandbox.agent", "", "the command inside the sandbox", "Command Inside"},
	{"sandbox.built-inside", "", "the folders kept inside the sandbox", "Folders Inside"},
	{"sandbox.setup", "", "the sandbox's setup script", "Setup Script"},
	{"sandbox.limits.memory", "", "the memory limit of sandboxes", "Memory Limit"},
	{"sandbox.limits.cpus", "", "the CPU limit of sandboxes", "CPU Limit"},
	{"sandbox.vm.cpus", "", "the CPUs of the VM", "VM CPUs"},
	{"sandbox.vm.memory-gb", "", "the memory of the VM", "VM Memory"},
	{"sandbox.vm.disk-gb", "", "the disk size of the VM", "VM Disk Size"},
	{"sandbox.vm.stop-after-min", "", "when the idle VM stops", "VM Stop Time"},
	{"sandbox.extras", "", "the GPU and extras of the sandbox", "GPU and Extras"},

	{"mcp.through", "", "who signs in to MCP servers", "MCP Sign-In"},
	{"mcp.hold-writes", "", "whether MCP servers' writes wait for you", "MCP Rule"},
	{"mcp.read-only", "", "the rule for MCP tools that only read", "MCP Rule"},
	{"mcp.not-marked", "", "the rule for MCP tools that change things", "MCP Rule"},
	{"mcp.destructive", "", "the rule for MCP tools that delete", "MCP Rule"},
	{"mcp.servers.", ".through", "who signs in to {name}", "MCP Sign-In"},
	{"mcp.servers.", ".hold-writes", "whether {name}'s writes wait for you", "MCP Rule"},
	{"mcp.servers.", ".read-only", "the rule for {name}'s tools that only read", "MCP Rule"},
	{"mcp.servers.", ".not-marked", "the rule for {name}'s tools that change things", "MCP Rule"},
	{"mcp.servers.", ".destructive", "the rule for {name}'s tools that delete", "MCP Rule"},
	{"mcp.servers.", "", "the rule for an MCP tool", "MCP Rule"},

	{"worktree.path", "", "the folder for new worktrees", "Worktree Folder"},
	{"worktree.on-create", "", "the script for a new worktree", "Worktree Script"},
	{"worktree.on-remove", "", "the script for a removed worktree", "Worktree Script"},
	{"review.disabled", "", "the review patterns switched off", "Review Patterns"},
	{"review.patterns", "", "the review patterns", "Review Patterns"},
	{"tool-updates.", "", "when {name} updates", "Tool Updates"},
	{"packages", "", "the packages agents get", "Packages"},
	{"frozen-packages", "", "the frozen packages", "Frozen Packages"},
	{"frozen.", "", "the frozen files of {name}", "Frozen Files"},
	{"actions", "", "the actions", "Actions"},

	{"mac.github-reads", "", "what agents may read on GitHub", "GitHub Reads"},
	{"mac.github-writes", "", "what agents may write on GitHub", "GitHub Writes"},
	{"mac.changes", "", "what agents may do in bento", "Access to bento"},
	{NewWorktreesOnKey, "", "where new worktrees start", "New Worktrees"},
	{ForwardRulesKey, "", "the ports always forwarded", "Forwarded Ports"},
	{"mac.agent-tools", "", "the bento tools of agents", "bento Tools"},
	{RepoTrustKey, "", "the trust in the repository", "Trust"},
	{"mac.server-reviews", "", "the MCP servers you allowed", "MCP Servers"},
	{"mac.script-consent", "", "the scripts you allowed", "Scripts"},
}

const RunsInKey = "sandbox.runs-in"

func SettingNoun(key string) (noun, button string, ok bool) {
	for _, w := range spaceSettingWords {
		name, under := strings.CutPrefix(key, w.prefix)
		if under {
			name, under = strings.CutSuffix(name, w.suffix)
		}
		if under {
			return strings.ReplaceAll(w.noun, "{name}", strings.ReplaceAll(name, `"`, "")), w.button, true
		}
	}
	return "", "", false
}

func runsInWords(ch SettingChange) (how, button string, ok bool) {
	if ch.Key != RunsInKey {
		return "", "", false
	}
	switch strings.Trim(strings.TrimSpace(ch.InEffect()), `"`) {
	case "", "none":
		return runsWords("on_your_mac"), "Run on Your Mac", true
	case string(SandboxMac):
		return runsWords("mac_sandbox"), "Run in the Mac Sandbox", true
	case string(SandboxDocker):
		return runsWords("docker"), "Run in Docker", true
	case string(SandboxVM):
		return runsWords("private_vm"), "Run in a Private VM", true
	}
	return "", "", false
}

func settingButton(ch SettingChange) string {
	if _, button, ok := runsInWords(ch); ok {
		return button
	}
	verb := "Change "
	for _, e := range entryNouns {
		if !strings.HasPrefix(ch.Key, e.prefix) {
			continue
		}
		switch {
		case SettingAdds(ch):
			verb = "Add "
		case ch.Value == "" && ch.Old != "":
			verb = "Remove "
		}
		words := strings.Fields(SettingKindWord(ch))
		for i, w := range words {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
		return verb + strings.Join(words, " ")
	}
	if ch.ThisMac() && strings.HasPrefix(ch.Key, MacAccountKeyPrefix) {
		if SettingAdds(ch) {
			verb = "Add "
		}
		return verb + "Account"
	}
	if _, button, ok := SettingNoun(ch.Key); ok && !ch.ThisMac() {
		if SettingAdds(ch) {
			verb = "Set "
		}
		return verb + button
	}
	return "Change Setting"
}
