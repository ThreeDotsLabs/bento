package concierge

var DocsTools = []string{"search_docs", "read_docs", "list_docs"}

func init() {
	Catalog = append(Catalog, docsTools...)
}

var docsTools = []Tool{
	{
		Name: "search_docs", Title: "Search bento's docs", Tier: Free, ForAgents: true,
		Description: "Searches bento's own docs, built into this bento, so they say what the version that runs does. " +
			"Use it for any question about bento itself: how a feature works and why it is built that way, what a setting does, what a message bento showed means, why bento refused something, how to do a task with bento's tools. " +
			"Search with bento's words: a setting's key (sandbox.runs-in), a tool's name (remove_worktrees), a label or a menu (Verify Sandbox Isolation), a message as bento showed it, or a few words of the question; the docs are in English. " +
			"Quote a phrase that must be there whole (\"HTTPS and listed ports\"). " +
			"Each result is a section: id (pass it to read_docs), title (the page and the headings down to the section), kind (Tutorial, Use case, Feature guide, How it works, Reference), url (the section on bento's site, to give the user) and a snippet; more_on_page counts the page's other matching sections. " +
			"note says when a word was read as another the docs have, or what to try when nothing matched. " +
			"Read the section with read_docs before you answer from it; when nothing matches, say the docs don't cover it rather than guess. Reads only.",
		Schema: object(map[string]any{
			"query": str("A few words, a setting's key, a tool's name, a label or a message as bento shows it."),
			"limit": integer("Most results to return: 6 by default, at most 20."),
		}, "query"),
	},
	{
		Name: "read_docs", Title: "Read a page of bento's docs", Tier: Free, ForAgents: true,
		Description: "Reads a page of bento's own docs, or one section of it, as Markdown: the docs built into this bento. " +
			"page takes a result's id from search_docs (reference/settings#sandbox.runs-in), a page's id from list_docs, or a docs link as bento's messages and the docs give it (/docs/how-it-works/sandbox/#the-network, or the full https address). " +
			"section is a heading's anchor or words; an id's #anchor is the same. A section comes with the sections under it. " +
			"A page too long to send whole comes as its start and its outline: read the section you need. " +
			"Each heading carries its anchor ({#the-network}); the links in the text are docs links read_docs opens. Give the user the url with what you tell them. Reads only.",
		Schema: object(map[string]any{
			"page":    str("A search result's id, a page's id or a docs link."),
			"section": str("A heading's anchor or words, when page names none."),
		}, "page"),
	},
	{
		Name: "list_docs", Title: "List the pages of bento's docs", Tier: Free, ForAgents: true,
		Description: "Lists the pages of bento's own docs, built into this bento: each page's id (for read_docs), title, kind (Tutorial, Use case, Feature guide, How it works, Reference), description, url and its sections' headings with their anchors. " +
			"folder narrows it to one part: start, use-cases, guides, how-it-works or reference. " +
			"To answer a question, search_docs first; list the pages to see what the docs cover, or to pick a use case or a tutorial to follow. Reads only.",
		Schema: object(map[string]any{
			"folder": str("Only the pages under this folder: start, use-cases, guides, how-it-works, reference."),
		}),
	},
}
