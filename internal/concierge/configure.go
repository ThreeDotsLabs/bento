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
	for i := range configureTools {
		configureTools[i].Configures = true
	}
	Catalog = append(Catalog, configureTools...)
}

var configureTools = []Tool{
	{
		Name: "get_settings", Title: "Get settings", Tier: Free, ForAgents: true, Agents: agentsGetSettings,
		Description: getSettingsWords + " " + getSettingsFolderWords,
		Schema: evalObject(map[string]any{
			"space":  evalStr("A space's name, for its rows; omit for This Mac's."),
			"query":  evalStr("Words to find rows by: their label, help, key or value."),
			"keys":   evalList("Keys to read, as an earlier answer listed them.", evalStr("")),
			"folder": evalStr("A folder (~/src/shop) or a git link that is no space yet: the rows its space would have."),
			"runs":   evalEnum("With folder: how its agents would run, as propose_space takes it.", RunsWords...),
		}),
		AgentsSchema: evalObject(map[string]any{
			"space": evalStr("A space's name, for its rows; omit for This Mac's."),
			"query": evalStr("Words to find rows by: their label, help, key or value."),
			"keys":  evalList("Keys to read, as an earlier answer listed them.", evalStr("")),
		}),
	},
	{
		Name: "request_folder_read", Title: "Ask to read a folder that is no space yet", Tier: AlwaysAsk, Kind: core.KindFolderRead,
		Description: "Asks the user, on a card of its own, to let you read a folder that is not one of Bento's spaces yet: read, list and search its text files (.env files too) with read_project_file and search_project_files (folder), until it is added as a space or this conversation is closed; never change or run anything, never outside it, never a file whose name looks like a key or a sign-in. Three ways to ask. With path, the folder the user named in the chat starts in the field, and they may change it. With folders, several at once (projects in several places, the folders other tools keep their settings in), a row each, ticked, which they may untick. With no path, only for a user who can't name the folder: the card asks for it, in a field with Choose…. While your read card is open, calling this again changes that card to what you ask now: when the user tells you the folder in the chat, call it with path. The whole home folder, and one above it, can't be allowed. A git link not cloned has nothing to read, and a space already is read as a space. Stage nothing else, then call request_approval, and end your turn with your message: what the card asks, and its button as the answer here names it. Once Bento typed their answer to you, request_approval names what the user allowed and what they didn't. Don't Allow stops nothing: ask in your reply where the project is if you still need it (a git link to clone), or go on from check_folder's findings and say what you couldn't read.",
		Schema: evalObject(map[string]any{
			"path": evalStr("One folder (~/src/shop), as the user named it in the chat; leave it out only when they can't name it, and they pick it on the card."),
			"why":  evalStr("What you will read it for, in a sentence the user reads. With folders, the card's line: what they have in common."),
			"folders": evalList("Several folders on one card, 10 at most, instead of path.", evalObject(map[string]any{
				"path": evalStr("The folder, from ~ or /."),
				"why":  evalStr("Why this one, in a sentence the user reads beside it."),
			}, "path", "why")),
		}, "why"),
	},
	{
		Name: "check_mac", Title: "Check what is on this Mac", Tier: Free, ForAgents: true,
		Description: "What this Mac has for Bento, as Settings › Sandboxing, Accounts and GitHub show it: each way a space's agents can run (runs, as propose_space takes it) and whether this Mac can run it now, with why (Docker running or not, the Mac sandbox, Lima for the Private VM); what new spaces run in out of Settings; the agent programs Bento finds (Claude Code, Codex), where and which version; and whether GitHub is signed in (only the user signs in, by hand, in Settings › GitHub). Reads only. Read it before asking about any of these: never ask what it answers.",
		Schema:      evalObject(map[string]any{}),
	},
	{
		Name: "propose_settings", Title: "Propose settings", Tier: AlwaysAsk, Kind: core.KindChangeSetting, ForAgents: true, Agents: agentsProposeSettings,
		Description: "Changes settings by the keys get_settings returns, as the user would in Settings. Each item: key; value, as the row names its values; space, for a space's row; side (you: space.local.yml, this user only, the default; team: .bento/space.yml, for everyone who clones the repository, only when the user said so); why: the user's words or the fact that led to it, shown under the row. Bento checks each item against its row and refuses what the row can't take, with why. A change that loosens nothing and stays with this user (a This Mac row, or a space's row on side you) is made at once: the answer says what changed, and the user has Undo and History for it. Anything that loosens, every team change, and where a space's agents run (sandbox.runs-in) with every setting of that space sent with it, is staged on your card: then call request_approval. A team change isn't the team's until it is committed: stage a commit of .bento/space.yml after it. Propose what the user asked for and what it needs, nothing else, the smallest change that does it; a space's network stays its kind's preset unless the user asked for another; a concern goes in why. A secret: send its key with no value; the user pastes the value on the card, never in the chat. A sandbox's setting (packages, tools, folders, env, addresses) reaches a running agent only at its restart: when you need it yourself to go on, stage restart_agents for yourself (omit agent) after it, and after its commit, on the same card, with message saying what to check once back: one Approve applies it and restarts you, never one before the other. " +
			"Where a space's agents run (sandbox.runs-in) is set up to work the first time: an agent in a sandbox that lacks a tool, a folder or an address fails in the middle of its work. " +
			"Asked for a sandbox, first read check_folder on the space's folder: its findings say what the project needs there, each with the setting that fixes it. " +
			"Then send runs-in with every setting it needs in one call: it all waits on one card, which the user approves or discards whole. " +
			"With a sandbox the user asked you for, and only then, send sandbox.edits-and-commands: allow in the same call: its row waits unticked, for the user's own tick. " +
			"Then tell the user what you understood the project needs, what the sandbox gives and costs, and what no file says that they may know (the local network, folders outside the worktree). " +
			"Once the card is approved bento tries the sandbox by itself: check_sandbox answers how that went. A question (\"what about Docker?\") gets an answer, not a change.",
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
		Name: "check_folder", Title: "Check a folder for New Space", Tier: Free, ForAgents: true, Agents: agentsCheckFolder,
		Description: "What New Space would see in a folder, or a git link, before it becomes a space: git or not, its branch and origin, its team settings (.bento/space.yml) if it has them, and the repository check: what its files need under a sandbox (a port docker-compose publishes, Playwright, Xcode, a tool's version), each finding with the setting and value that fix it; and languages, as Image and tools shows them: each language its files say, found from which, the tool agents get, its caches, the folders built inside, and the fix for what is missing. repositories_inside are the git repositories in the folder and one folder further down, the most recently changed first, 40 at most, with the total: the projects of the folder a user keeps them in. Reads only; runs nothing from the folder. A folder that is a space already is read the same way (already_a_space names it): read it before changing where that space's agents run. checked_for says which sandbox the findings are for: the one the folder would get (its own files', else Settings' default), or Docker when that is none. A folder that isn't there is no error: exists is false, nearest_folder is the nearest folder above it that is, and propose_space creates it on Approve. Write a folder from ~ (or $HOME) or /.",
		Schema: evalObject(map[string]any{
			"path": evalStr("A folder (~/src/shop) or a git link."),
		}, "path"),
	},
	{
		Name: "propose_space", Title: "Propose a new space", Tier: AlwaysAsk, Kind: core.KindUseSpace,
		Description: "Adds a folder, or a git link to clone, as a new space, the way New Space does. Give: folder (or link); name (omit for the folder's); runs, how its agents run: on_your_mac (no sandbox: agents run as the user, can read the whole home folder), mac_sandbox (macOS's sandbox; writes stay in the worktree), docker (a Linux container: only what Bento mounts exists), private_vm (a Linux VM per space, Beta); account, a name list_accounts gives (omit for Bento's default); settings for it, items as in propose_settings without space (a finding of check_folder names the key and value). Read check_folder first. runs is on_your_mac unless the user asked for a sandbox: a sandbox can be set up once the space is there, and nothing is asked before the card. Asked for one, send the settings its findings need with it, as propose_settings says for sandbox.runs-in; sandbox.edits-and-commands waits until the space is there. Staged on your card: nothing is cloned, written or added until the user approves; one call per space, then one request_approval for all. A folder that doesn't exist is created, empty, with the folders above it, on Approve (the row says so; check_folder has nothing to read there). A folder that is already a space is refused.",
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
		Name: "get_history", Title: "Get settings history", Tier: Free, ForAgents: true,
		Description: "Every change of a setting, a space or a permission in the last 90 days, newest first: when, the row (key and label), before → after (each the row's value, with its label), who made it (the user by hand, you on the user's approval, the team in a commit) and why. Filter by space, key or since (\"yesterday\", an ISO date). To put a change back, propose_settings its before value (the value, not the label), with why saying which change it undoes.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
			"key":   evalStr(""),
			"since": evalStr(""),
		}),
	},
	{
		Name: "list_accounts", Title: "List accounts", Tier: Free,
		Description: "The accounts Bento can sign agents in with: name, provider, whether it is the default (the account new agents start with). Use the name as listed for a space's account row, propose_space's account, or default_account.<agent> (claude, codex), the row of the default.",
		Schema:      evalObject(map[string]any{}),
	},
	{
		Name: "list_mcp_servers", Title: "List a space's MCP servers", Tier: Free,
		Description: "A space's MCP servers: each one's name and address, where it comes from (the repository's .mcp.json, Bento's own, the user's), whether it waits for the user's review, and its rules (off, asks, runs) for reads, changes and deletes.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
		}, "space"),
	},
	{
		Name: "propose_permission", Title: "Propose what a space's agents may do with an MCP server", Tier: AlwaysAsk, Kind: core.KindPermission,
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
		Name: "list_grants", Title: "List the grants that stand", Tier: Free, ForAgents: true, Agents: agentsListGrants,
		Description: "Every grant that stands now: what an agent, a worktree's agents, every agent in a space or in every space, or you, the Concierge, may do without asking, because the user allowed it on a prompt, on a card or with Send to claude…, as Get Info › Allowed and the Settings pages with Revoke list them; and what a space's sandbox runs on the Mac or mounts from it because the user answered Allow on This Mac, as its Runs on your Mac page lists it (\"runs mosquitto -c mqtt.conf on your Mac, as you, outside it, for the service mqtt\", until its text changes). Each: id; who holds it (\"claude in fix-1375-typo\", \"every agent in fix-1375-typo\", \"every agent in threedotslabs, now and later\", \"the Concierge\"); what it allows (\"calls linear · save_issue without asking\", \"reads the issues of ThreeDotsLabs/watermill on GitHub without asking\", \"reads the output of make test\"); where; its space; until when (\"until you close its tab\", \"until fix-1375-typo is removed\", \"until you quit bento\", \"until you revoke it in threedotslabs Settings › Permissions\"); what it doesn't allow; who set it. Pass space for that space's grants and those that hold in every space. Reads only.",
		Schema: evalObject(map[string]any{
			"space": evalStr("A space's name, as list_spaces gives it, not a worktree's (who names the worktree); omit for every grant."),
		}),
	},
	{
		Name: "revoke_grant", Title: "Revoke a grant", Tier: AlwaysAsk, Kind: core.KindTakeBack, ForAgents: true, Agents: agentsRevokeGrant,
		Description: "Takes back one grant list_grants lists, by its id, at once, as the user's Revoke does: from its holder's next call that call asks the user again; a call running now finishes. It only takes back: it never gives, widens or changes a grant, and nothing else of the holder's changes (to ask for a rule, propose_permission puts it on your card). why: the user's words or the fact that led to it, shown to the user. The user gets a balloon with Undo, and Undo This in Settings › History; an answer of Allow on This Mac has neither: it asks the user again where it runs, and they give it there. With Settings › Concierge's Ask first on, it is staged on your card instead: then call request_approval.",
		Schema: evalObject(map[string]any{
			"id":  evalStr("The grant's id, as list_grants gave it."),
			"why": evalStr(""),
		}, "id", "why"),
	},
	{
		Name: "commit", Title: "Commit a team change", Tier: AlwaysAsk, Kind: core.KindCommit,
		Description: "Commits as a step of your card. For you, the Concierge, it commits one file: after a team change (propose_settings with side team), .bento/space.yml in that space's main checkout. Pass space and message (a subject line, a blank line, then why); files, if given, must be [\".bento/space.yml\"]: anything else is refused. Stage it after the change it commits. Nothing is pushed: the user pushes. " +
			"A worktree's own changes: pass worktree (\"space/branch\", from list_worktrees) instead of space, and files (omit for every changed file): one commit of them, a step of your card the user approves, as an agent's commit; stage push and open_pr after it when the user asked for them.",
		Schema: evalObject(map[string]any{
			"space":    evalStr(""),
			"worktree": evalStr("A worktree whose changes this commits, instead of space's team file."),
			"message":  evalStr(""),
			"files":    evalList("", evalStr("")),
		}, "message"),
	},
}

const getSettingsWords = "Reads Bento's settings as Settings shows them: the rows of This Mac (app-wide, this user only) and of each space. Each row has its key, its label and page as Settings shows them, its value, where the value comes from (Team: the space's .bento/space.yml, committed, for everyone who clones the repository; You: the space's space.local.yml, this user only; This Mac: Bento's own state; Default), the values it takes, which way each value goes (loosens, tightens or neutral: what it lets reach the user's Mac, files and accounts), and what a change reaches (at once, each agent's next call, new agents: running ones keep theirs until a restart). Pass words (\"terminal size\", \"database port\") or keys; pass space for a space's rows (your own, or another you see what is in progress in: a change there is propose_settings with that space). Use only keys this returns: a guessed key is refused. A secret's value is never returned. This Mac's answer also reads what only the user changes, by hand, each changeable false: Settings › Concierge's rows (concierge.*: what agents in tabs and the Concierge may do, Agents can read terminals among them, and how the Concierge starts); everywhere_rules, Settings › Permissions' rules for every agent in every space (server, tools: one tool or a group, rule: Runs, Asks or Off); sign_ins, whether Bento is signed in to GitHub and each GitLab (never as whom)."

const getSettingsFolderWords = "Pass folder (and runs) instead of space for the rows of a space not made yet, as New Space would make it for that folder: its own files' values, and how it would run (runs, else the folder's .bento/space.yml, else Settings' usual for new spaces). " +
	"Each row says when it doesn't apply: doesnt_apply is why it means nothing for that space as it runs now (no network rule On your Mac, no worktrees without git), and, with keys or words, applies and not_with say where it applies and why not elsewhere, by runs."

const (
	sandboxRows           = "when your sandbox stops you: a folder of the Mac it keeps read-only or out, an address it can't reach, a tool or a package it lacks are rows of your space (Extra folder, Addresses let through, Tool, Packages)"
	agentsGetSettings     = "Use this when you need a setting's row: to answer about one, before propose_settings, or " + sandboxRows + ". " + getSettingsWords
	agentsProposeSettings = "Use this when the user asks to change a setting of Bento or of a space, as they would in Settings, or " + sandboxRows + ": by the keys get_settings returns (a name in a key goes as it is, a folder's path too: sandbox.folders.~/datasets). " +
		"Each item: key; value, as the row names its values; space, for a space's row: your own, or another you see (your card marks it outside your space); side (you: space.local.yml, this user only, the default; team: .bento/space.yml, for everyone who clones the repository, only when the user said so: then stage commit with that space after it); why: the user's words or the fact that led to it, shown under the row. " +
		"Bento checks each item against its row and refuses what the row can't take, with why. Every change of yours waits on your card: stage everything for the request, then call request_approval. New agents get it; running ones, you too, keep theirs until a restart. " +
		"Propose what the user asked for and what it needs, nothing else, the smallest change that does it; a space's network stays its kind's preset unless the user asked for another; a concern goes in why. A secret: send its key with no value; the user pastes the value on the card, never in the chat. A sandbox's setting (packages, tools, folders, env, addresses) reaches a running agent only at its restart: when you need it yourself to go on, stage restart_agents for yourself (omit agent) after it, and after its commit, on the same card, with message saying what to check once back: one Approve applies it and restarts you, never one before the other. " +
		"Where a space's agents run (sandbox.runs-in) is asked about before it is staged: read the project's files for what its work needs there (tools, folders, addresses), tell the user the whole configuration with what each choice gives and costs, and once they answered send runs-in with every setting it needs in one call. " +
		"Do not use for Settings › Concierge or Settings › Permissions' rules for every space: they are the user's alone, by hand; say so and name the page. Never edit a file under .bento/ by hand instead."
	agentsListGrants = "Use this when you need what you or other agents may do without asking: the grants that stand in the spaces you see what is in progress in, those that hold for you marked yours, because the user allowed it on a prompt, on a card or with Send to claude…, as Get Info › Allowed lists them, and what your space's sandbox runs on the Mac or mounts from it because the user answered Allow on This Mac, as its Runs on your Mac page lists it. " +
		"Each: id; who holds it (\"claude in fix-1375-typo\", \"every agent in fix-1375-typo\", \"every agent in threedotslabs, now and later\"); what it allows (\"calls linear · save_issue without asking\", \"reads the output of make test\"); where; its space; until when (\"until you close its tab\", \"until fix-1375-typo is removed\", \"until you revoke it in threedotslabs Settings › Permissions\"); what it doesn't allow; who set it. " +
		"Pass space for that space's grants and those that hold in every space. Reads only; revoke_grant takes back one marked yours."
	agentsRevokeGrant = "Use this when the user asks to take back one of your grants that list_grants lists, by its id, as the user's Revoke does. It goes on your card: once the user approves, your next call that needs it asks the user again. " +
		"It only takes back: it never gives, widens or changes a grant, and nothing else changes. why: the user's words or the fact that led to it, shown to the user. Then call request_approval. " +
		"Do not use for a grant that holds for every agent in every space: that is Settings › Permissions, the user's alone."
)

var RunsWords = []string{"on_your_mac", "mac_sandbox", "docker", "private_vm"}

var UseWords = []string{"this_space", "only_for_a_task", "never_here"}

var RuleWords = []string{"off", "asks", "runs"}

const agentsCheckFolder = "What its files need under a sandbox, for your own space's folder (path: its folder, as list_spaces names it): git, its branch and origin, its team settings (.bento/space.yml), the repository check (a port docker-compose publishes, Playwright, Xcode, a tool's version), each finding with the setting and value that fix it, and languages, as Image and tools shows them. Reads only; runs nothing from the folder. Read it before proposing where your space's agents run (propose_settings, sandbox.runs-in). checked_for says which sandbox the findings are for."
