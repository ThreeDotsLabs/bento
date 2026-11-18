package concierge

func init() {
	Catalog = append(Catalog, macReads...)
}

var macReads = []Tool{
	{
		Name: "get_cpu_use", Title: "Get CPU use", Tier: Free, ForAgents: true,
		Description: "Use this when you need what uses the Mac's cores now, as Show CPU Use's panel says it: the Mac's load (its share of every core, of how many, whether the Mac is short of cores and for how long), bento's terminals heaviest first (an agent or a shell tab, its worktree, its busiest program as a command, its share of the Mac), bento itself, the container engine's VM with bento's containers in it, and everything else on the Mac. " +
			"An agent reads the terminals of the spaces it sees; what looks like a secret in a command is hidden and said in hidden. It reads only: it stops nothing. " +
			"Do not use for how much of the user's plan an agent used (get_usage) or for what a terminal shows (read_terminal).",
		Schema: object(map[string]any{}),
	},
	{
		Name: "get_sandboxes", Title: "Get sandboxes on this Mac", Tier: Free, ForAgents: true,
		Description: "Use this when you need what the Sandboxes page says about sandboxes on this Mac: what it can run (the Mac sandbox, each Docker engine, whether it runs and which one bento uses, Private VMs through Lima), bento's image (when it was built, its size, a build running now), what bento holds in the engine and what Clean Up would remove, the last Measure of speed and what it means, the last Verify of isolation per space (what got through), the spaces' Private VMs, and the tabs running in a sandbox now with their facts and what is wider than Balanced. " +
			"An agent reads the spaces it sees. It reads only: it measures, verifies, builds and cleans nothing; those are the page's buttons. " +
			"Do not use for a space's sandbox settings (get_settings, get_space_file) or to change them (propose_settings).",
		Schema: object(map[string]any{}),
	},
}
