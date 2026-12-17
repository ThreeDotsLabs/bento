package concierge

func init() {
	Catalog = append(Catalog, langTools...)
}

var langTools = []Tool{
	{
		Name: "get_problems", Title: "List the problems in the code", Tier: Free, ForAgents: true,
		Description: "Use this when you want the errors and warnings the editor underlines: what the language servers (gopls, jdtls, rust-analyzer, vtsls…) say is wrong in a worktree's code, errors first, each with its file, line, column, who says it and its words. " +
			"servers says which run, in what state, and what is wrong with one itself. It answers at once from what they have checked so far, and starts none. " +
			"Do not use it instead of the build or the tests: a server may have read only the files open in the editor.",
		Schema: object(map[string]any{
			"path":     str("Only this file's, relative to the worktree; all of the worktree's when left out."),
			"worktree": str("The worktree's id from list_worktrees; yours when left out."),
			"limit":    integer("Most problems to return: 100 by default, at most 1000."),
		}),
	},
	{
		Name: "read_language_server_log", Title: "Read a language server's log", Tier: Free, ForAgents: true,
		Description: "Use this when the editor's navigation, colours or errors don't work in a language (Go to Declaration finds nothing, \"jdtls couldn't import …\") and you need why: it reads what that language's server (gopls, jdtls, kotlin-lsp, rust-analyzer, csharp-ls, …) said in a worktree, as Show Language Server Log shows it: its messages, its stderr, its status, its questions, newest last. " +
			"state says whether it runs, problem what it says is wrong in bento's words, file the whole log on the user's Mac; what looks like a secret is hidden. It reads only: it starts and restarts nothing. " +
			"Do not use for a shell tab's output (read_terminal) or for your own build's errors (run the build).",
		Schema: object(map[string]any{
			"path":     str("A file of the language, relative to the worktree (src/main/java/Owner.java): its language picks the server."),
			"worktree": str("The worktree's id from list_worktrees; yours when left out."),
			"contains": str("Only entries with these words, whatever their case."),
			"limit":    integer("Most entries to return, the newest: 100 by default, at most 1000."),
		}, "path"),
	},
}
