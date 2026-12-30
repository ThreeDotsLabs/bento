package concierge

import "github.com/ThreeDotsLabs/bento/internal/core"

func init() {
	Catalog = append(Catalog, catalogueTools...)
	Catalog = append(Catalog, checkTools...)
}

var checkTools = []Tool{
	{
		Name: "check_space_settings", Title: "Check that a space's agents would start", Tier: Free, ForAgents: true,
		Description: "Checks, changing nothing, whether a space's agents would still start with settings you mean to stage: the dry run of a start's own steps. Give the rows as you would to propose_settings (key and value; an empty value removes the row). For tools (tools.<name>) it resolves each version, reads what each tool's commands run on from the tool's own package (a Node script needs Node, in the versions its package takes) and says the first thing that would stop a start in the words the user would read on the stopped start's screen, with what to stage instead. It says what it checked and what it didn't. Call it before set_space_file, propose_settings or propose_tools add or change a tool: a start that stops, stops every agent of the space. Reads only; it reads the network.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
			"settings": evalList("The rows to try, with the space's own settings under them.", evalObject(map[string]any{
				"key":   evalStr("A row's key, as get_settings gives it: tools.node, tools.npm:@openai/codex."),
				"value": evalStr("The value to try; empty to try the space without the row."),
			}, "key")),
		}, "space", "settings"),
	},
	{
		Name: "check_sandbox", Title: "Check that a space's agent starts in its sandbox", Tier: Free, Acts: true, ForAgents: true,
		Description: "Starts a space's agent program once in the space's sandbox as it is set now, with no tab and no prompt, stops it, and answers each step of the start and how it ended: it works, with whether the program is signed in there; it waits for the user (a sign-in, or commands they haven't allowed), with why; or it failed, with the step, the reason and the end of its log. It is a real start, at once and without a card: it makes a container or a VM, may download an image and starts the services the user has allowed, then stops them. It changes no setting and touches no running agent. A first start can take minutes; the answer comes at the end. For another space than your own you get the steps and how it ended, without the reason or the log. When it waits for the user, tell them what for: they answer in the space's settings, under Sandbox, and the try goes on by itself; call again to hear how it ended. bento does the same by itself after a card changes a space's sandbox: calling then answers that try. To check settings before you stage them, use check_space_settings.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
		}, "space"),
	},
}

var ToolActions = []string{"add", "update", "remove", "keep", "freeze"}

var catalogueTools = []Tool{
	{
		Name: "search_tools", Title: "Search tools a space can get", Tier: Free, ForAgents: true, Catalogue: true,
		Description: "Searches what a space's agents can get, as Image and tools' search does: Bento's picks, mise's registry (tools installed from their author's releases) and Debian 13 packages. Each result has its name, source, what it is, who confirms its file (a signature, the author's checksum file, Debian's signed index, or nobody but the hash Bento freezes) and how to add it: one_press results go to propose_tools by name; a greyed one says why and is added only from a source of the user's (a GitHub release or a file's address, see propose_tools). A trap is a name that reads as something else (Debian's taskwarrior is a to-do list; its command is task too). With space, the tools it has already. Reads only.",
		Schema: evalObject(map[string]any{
			"query": evalStr("A tool's name or a command (task, agent-browser, gcloud)."),
			"space": evalStr("A space's name, to see what it has."),
		}, "query"),
	},
	{
		Name: "get_tool_source", Title: "Get where a tool's files come from", Tier: Free, ForAgents: true, Catalogue: true,
		Description: "Where a tool's files come from, as Image and tools' Source panel says it. For a tool the space has: its version, each platform's file address and sha256 as .bento/space.yml freezes them, and what checks them. For a name of the catalogue: its source, backend and who confirms its file (aqua's recipe, Debian's signed index). For a source of the user's (source: github:owner/repo, or an https address of one platform's file): the release or the address, the file each platform would get, and who vouches for them; with space too, what its download may sign in with (the space's secrets for Bento's downloads, by name). Reads only; downloads no file.",
		Schema: evalObject(map[string]any{
			"name":   evalStr("The tool's name."),
			"space":  evalStr("A space's name: the tool as that space has it."),
			"source": evalStr("github:owner/repo or an https address, for a tool from a source of the user's."),
		}, "name"),
	},
	{
		Name: "list_tool_suggestions", Title: "List the tools a space's files suggest", Tier: Free, ForAgents: true, Catalogue: true,
		Description: "What a space's project files say its agents run and the space lacks, as the repository check suggests it: each tool with its uses and files (\"task: 89 uses · Taskfile.yml 52, CLAUDE.md 20\"), where the catalogue has it, and whether one press adds it (one_press: propose_tools by name) or it needs a source of the user's (why). Uses are counted only where a command runs (scripts, Makefile recipes, Taskfile cmds, the space's own Dockerfile, the code in CLAUDE.md, AGENTS.md and skills), never in prose. Also what the check skipped and why (a folder where one manifest repeats, vendored or generated files). Reads only.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
		}, "space"),
	},
	{
		Name: "propose_tools", Title: "Propose tools for a space's agents", Tier: AlwaysAsk, Kind: core.KindTool, ForAgents: true, Catalogue: true,
		Description: "Proposes tools for every agent of a space, as rows of your card: add, update (to another version), remove, keep, or freeze. Versions never move by themselves: a newer one is offered after Bento has seen it for three days, and get_tool_source with space says it (newer, coming); update without a version takes it, keeping the spec (3.14 stays 3.14). Name each tool as search_tools or list_tool_suggestions gave it; version is latest unless the user or the project asks for one. A tool that isn't one_press needs source: github:owner/repo for a GitHub release's files, or the https address of one platform's file (Bento finds the other platforms). A source that needs a sign-in takes sign_in: github (the GitHub account Bento is signed in with), or the name of one of the space's secrets for Bento's downloads (get_tool_source with space and source names them); only the user makes one, in Sandbox › Secrets, and a secret made as a Settings row reaches the agents, so it can't sign a download in; header is where its value goes (Authorization: Bearer by default). An address's newer versions come from version_list_url, read with version_regex (a listing page; its first group is the version) or version_json_path (a JSON answer, like .releases[].version); Bento reads the page now and refuses one where it finds no release. Bento resolves each to exact files, downloads them and computes their sha256 itself; a hash you send is refused. keep is for a tool whose change the team's space.yml brought (get_tool_source with space says held or from_the_team): it keeps the old files for this user alone, in their .bento/space.local.yml. The card shows the user where each file comes from, who vouches for it and what a sign-in allows; on approval Bento writes the tool and its hashes to the space's .bento/space.yml (keep: space.local.yml), and agents get it from their next start (running agents, you too, keep theirs until a restart: the card offers it). Adding always asks; nothing installs now. Stage everything for the request, then call request_approval.",
		Schema: evalObject(map[string]any{
			"space": evalStr(""),
			"tools": evalList("", evalObject(map[string]any{
				"action":            evalEnum("add (default), update, remove, keep (the old files of a tool the team's space.yml changed, for this user only), or freeze (write the files this Mac's lock has of a tool frozen on this Mac only into .bento/space.yml, for the team).", ToolActions...),
				"name":              evalStr(""),
				"version":           evalStr("latest (default), or one like 3.54.0. For update, leave it out to take the newer version offered (get_tool_source says it): the spec stays as written."),
				"source":            evalStr("Only for a tool that isn't one_press: github:owner/repo or an https address."),
				"sign_in":           evalStr("Only with source, when its download needs a sign-in: github, or the name of a space secret for Bento's downloads."),
				"header":            evalStr("With sign_in: the header and scheme its value goes in, like Authorization: Bearer (the default) or X-Api-Key."),
				"version_list_url":  evalStr("Only with an https source: a page or JSON address that lists the tool's versions."),
				"version_regex":     evalStr("With version_list_url, a listing page: a pattern whose first group is a version."),
				"version_json_path": evalStr("With version_list_url, a JSON answer: the path to its versions, like .releases[].version."),
			}, "name")),
			"why": evalStr("The user's words or the fact that led to it (a command not found), shown on the card."),
		}, "space", "tools", "why"),
	},
}
