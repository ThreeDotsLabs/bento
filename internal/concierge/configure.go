package concierge

import "github.com/ThreeDotsLabs/bento/internal/core"

func evalObject(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func evalStr(desc string) map[string]any {
	if desc == "" {
		return map[string]any{"type": "string"}
	}
	return map[string]any{"type": "string", "description": desc}
}

func evalEnum(desc string, values ...string) map[string]any {
	s := evalStr(desc)
	s["enum"] = values
	return s
}

func evalList(desc string, item map[string]any) map[string]any {
	s := map[string]any{"type": "array", "items": item}
	if desc != "" {
		s["description"] = desc
	}
	return s
}

func evalValue(desc string) map[string]any {
	s := map[string]any{"type": []string{"string", "number", "boolean"}}
	if desc != "" {
		s["description"] = desc
	}
	return s
}

func init() {
	Catalog = append(Catalog, configureTools...)
}

var configureTools = []Tool{
	{
		Name: "get_settings", Title: "Get settings", Tier: Free, Configure: ConfigureOn,
		Description: "Reads bento's settings as Settings shows them: the rows of This Mac (app-wide, this user only) and of each space. Each row has its key, its label and page as Settings shows them, its value, where the value comes from (Team: the space's .bento/space.yml, committed, for everyone who clones the repository; You: the space's space.local.yml, this user only; This Mac: bento's own state; Default), the values it takes, which way each value goes (loosens, tightens or neutral: what it lets reach the user's Mac, files and accounts), and what a change reaches (at once, each agent's next call, new agents: running ones keep theirs until a restart). Pass words (\"terminal size\", \"database port\") or keys; pass space for a space's rows. Use only keys this returns: a guessed key is refused. A secret's value is never returned.",
		Schema: evalObject(map[string]any{
			"space": evalStr("A space's name, for its rows; omit for This Mac's."),
			"query": evalStr("Words to find rows by: their label, help, key or value."),
			"keys":  evalList("Keys to read, as an earlier answer listed them.", evalStr("")),
		}),
	},
	{
		Name: "propose_settings", Title: "Propose settings", Tier: AlwaysAsk, Kind: core.KindChangeSetting, Configure: ConfigureOn,
		Description: "Changes settings by the keys get_settings returns, as the user would in Settings. Each item: key; value, as the row names its values; space, for a space's row; side (you: space.local.yml, this user only, the default; team: .bento/space.yml, for everyone who clones the repository, only when the user said so); why: the user's words or the fact that led to it, shown under the row. bento checks each item against its row and refuses what the row can't take, with why. A change that loosens nothing and stays with this user (a This Mac row, or a space's row on side you) is made at once: the answer says what changed, and the user has Undo and History for it. Anything that loosens, every team change, and where a space's agents run (sandbox.runs-in) with every setting of that space sent with it, is staged on your card: then call request_approval. A team change isn't the team's until it is committed: stage a commit of .bento/space.yml after it. Propose what the user asked for and what it needs, nothing else, at the narrowest value that does it; a concern goes in why. A secret: send its key with no value; the user pastes the value on the card, never in the chat. " +
			"Where a space's agents run (sandbox.runs-in) is set up to work the first time and asked about before anything changes: an agent in a sandbox that lacks a tool, a folder or an address fails in the middle of its work. " +
			"First read check_folder on the space's folder: its findings say what the project needs there, each with the setting that fixes it. " +
			"Then tell the user the whole configuration: what you understood the project needs, each choice with what it gives and what it costs, and as questions what the findings can't settle (which sandbox, this user or the team, what its work reaches that no file names: the local network, folders outside the worktree). " +
			"Once they answered, send runs-in with every setting it needs in one call: it all waits on one card, which the user approves or discards whole. A question (\"what about Docker?\") gets that answer, not a change.",
		Schema: evalObject(map[string]any{
			"items": evalList("", evalObject(map[string]any{
				"key":   evalStr(""),
				"value": evalValue("The row's value, as get_settings names it. Omit for a secret."),
				"space": evalStr("The space, for a space's row."),
				"side":  evalEnum("you (default) or team.", "you", "team"),
				"why":   evalStr(""),
			}, "key", "why")),
		}, "items"),
	},
	{
		Name: "check_folder", Title: "Check a folder for New Space", Tier: Free, Configure: ConfigureOn,
		Description: "What New Space would see in a folder, or a git link, before it becomes a space: git or not, its branch and origin, its team settings (.bento/space.yml) if it has them, and the repository check: what its files need under a sandbox (a port docker-compose publishes, Playwright, Xcode, a tool's version), each finding with the setting and value that fix it. Reads only; runs nothing from the folder. A folder that is a space already is read the same way (already_a_space names it): read it before changing where that space's agents run. checked_for says which sandbox the findings are for: the one the folder would get (its own files', else Settings' default), or Docker when that is none.",
		Schema: evalObject(map[string]any{
			"path": evalStr("A folder (~/src/shop) or a git link."),
		}, "path"),
	},
	{
		Name: "propose_space", Title: "Propose a new space", Tier: AlwaysAsk, Kind: core.KindUseSpace, Configure: ConfigureOn,
		Description: "Adds a folder, or a git link to clone, as a new space, the way New Space does. Give: folder (or link); name (omit for the folder's); runs, how its agents run: on_your_mac (no sandbox: agents run as the user, can read the whole home folder), mac_sandbox (macOS's sandbox; writes stay in the worktree), docker (a Linux container: only what bento mounts exists), private_vm (a Linux VM per space, Beta); account, a name list_accounts gives (omit for bento's default); settings for it, items as in propose_settings without space (a finding of check_folder names the key and value). Read check_folder first. How its agents run is asked about before it is staged, even when the user named it, as propose_settings says for sandbox.runs-in: tell the user what check_folder found and what each way of running gives and costs here, and stage once they answered. Staged on your card: nothing is cloned, written or added until the user approves; one call per space, then one request_approval for all. A folder that is already a space, or doesn't exist, is refused.",
		Schema: evalObject(map[string]any{
			"folder":  evalStr(""),
			"name":    evalStr(""),
			"runs":    evalEnum("", RunsWords...),
			"account": evalStr(""),
			"settings": evalList("", evalObject(map[string]any{
				"key":   evalStr(""),
				"value": evalValue(""),
				"why":   evalStr(""),
			}, "key", "why")),
			"why": evalStr(""),
		}, "folder", "runs", "why"),
	},
	{
		Name: "get_history", Title: "Get settings history", Tier: Free, Configure: ConfigureOn,
		Description: "Every change of a setting, a space or a permission in the last 90 days, newest first: when, the row (key and label), before → after (each the row's value, with its label), who made it (the user by hand, you on the user's approval, the team in a commit) and why. Filter by space, key or since (\"yesterday\", an ISO date). To put a change back, propose_settings its before value (the value, not the label), with why saying which change it undoes.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
			"key":   evalStr(""),
			"since": evalStr(""),
		}),
	},
	{
		Name: "list_spaces", Title: "List spaces", Tier: Free, Configure: ConfigureOn,
		Description: "The user's spaces: name, folder, git or not, how its agents run, its account.",
		Schema:      evalObject(map[string]any{}),
	},
	{
		Name: "list_accounts", Title: "List accounts", Tier: Free, Configure: ConfigureOn,
		Description: "The accounts bento can sign agents in with: name, provider, whether it is the default. Use the name as listed for a space's account row or propose_space's account.",
		Schema:      evalObject(map[string]any{}),
	},
	{
		Name: "list_mcp_servers", Title: "List a space's MCP servers", Tier: Free, MCP: true, Configure: ConfigureOn,
		Description: "A space's MCP servers: each one's name and address, where it comes from (the repository's .mcp.json, bento's own, the user's), whether it waits for the user's review, and its rules (off, asks, runs) for reads, changes and deletes.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
		}, "space"),
	},
	{
		Name: "propose_permission", Title: "Propose what a space's agents may do with an MCP server", Tier: AlwaysAsk, Kind: core.KindPermission, MCP: true, Configure: ConfigureOn,
		Description: "Changes what a space's agents may do with an MCP server, staged on your card (permissions always ask). server: its name. use (required when list_mcp_servers says the server waits for the user's review): this_space (every agent of the space, from its next start), only_for_a_task, never_here. reads, changes, deletes: off, asks or runs. where: space (the default; this user's space.local.yml) or everywhere (reads only). Propose only the access the user asked for: reads that run don't make changes or deletes run.",
		Schema: evalObject(map[string]any{
			"space":   evalStr(""),
			"server":  evalStr(""),
			"use":     evalEnum("", UseWords...),
			"reads":   evalEnum("", RuleWords...),
			"changes": evalEnum("", RuleWords...),
			"deletes": evalEnum("", RuleWords...),
			"where":   evalEnum("", "space", "everywhere"),
			"why":     evalStr(""),
		}, "space", "server", "why"),
	},
	{
		Name: "list_grants", Title: "List the grants that stand", Tier: Free, Configure: ConfigureOn,
		Description: "Every grant that stands now: what an agent, a worktree's agents, every agent in a space or in every space, or you, the Concierge, may do without asking, because the user allowed it on a prompt, on a card or with Send to claude…, as Get Info › Allowed and the Settings pages with Revoke list them. Each: id; who holds it (\"claude in fix-1375-typo\", \"every agent in fix-1375-typo\", \"every agent in threedotslabs, now and later\", \"the Concierge\"); what it allows (\"calls linear · save_issue without asking\", \"reads the issues of ThreeDotsLabs/watermill on GitHub without asking\", \"reads the output of make test\"); where; its space; until when (\"until you close its tab\", \"until fix-1375-typo is removed\", \"until you quit bento\", \"until you take it back in threedotslabs Settings › Permissions\"); what it doesn't allow; who set it. Pass space for that space's grants and those that hold in every space. Reads only.",
		Schema: evalObject(map[string]any{
			"space": evalStr("A space's name, as list_spaces gives it, not a worktree's (who names the worktree); omit for every grant."),
		}),
	},
	{
		Name: "revoke_grant", Title: "Take a grant back", Tier: AlwaysAsk, Kind: core.KindTakeBack, Configure: ConfigureOn,
		Description: "Takes back one grant list_grants lists, by its id, at once, as the user's Revoke does: from its holder's next call that call asks the user again; a call running now finishes. It only takes back: it never gives, widens or changes a grant, and nothing else of the holder's changes (to ask for a rule, propose_permission puts it on your card). why: the user's words or the fact that led to it, shown to the user. The user gets a balloon with Undo, and Undo This in Settings › History. With Settings › Concierge's Ask first on, it is staged on your card instead: then call request_approval.",
		Schema: evalObject(map[string]any{
			"id":  evalStr("The grant's id, as list_grants gave it."),
			"why": evalStr(""),
		}, "id", "why"),
	},
	{
		Name: "commit", Title: "Commit a team change", Tier: AlwaysAsk, Kind: core.KindCommit, Configure: ConfigureOn,
		Description: "Commits as a step of your card. For you, the Concierge, it commits one file: after a team change (propose_settings with side team), .bento/space.yml in that space's main checkout. Pass space and message (a subject line, a blank line, then why); files, if given, must be [\".bento/space.yml\"]: anything else is refused. Stage it after the change it commits. Nothing is pushed: the user pushes.",
		Schema: evalObject(map[string]any{
			"space":   evalStr(""),
			"message": evalStr(""),
			"files":   evalList("", evalStr("")),
		}, "space", "message"),
	},
}

var RunsWords = []string{"on_your_mac", "mac_sandbox", "docker", "private_vm"}

var UseWords = []string{"this_space", "only_for_a_task", "never_here"}

var RuleWords = []string{"off", "asks", "runs"}
