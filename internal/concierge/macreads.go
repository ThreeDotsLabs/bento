package concierge

func init() {
	Catalog = append(Catalog, macReads...)
}

var macReads = []Tool{
	{
		Name: "get_cpu_use", Title: "Get CPU use", Tier: Free, ForAgents: true,
		Description: "Use this when you need what uses the Mac's cores now, as Show CPU Use's panel says it: the Mac's load (its share of every core, of how many, whether the Mac is short of cores and for how long), Bento's terminals heaviest first (an agent or a shell tab, its worktree, its busiest program as a command, its share of the Mac), Bento itself, the container engine's VM with Bento's containers in it, and everything else on the Mac. " +
			"An agent reads the terminals of the spaces it sees; what looks like a secret in a command is hidden and said in hidden. It reads only: it stops nothing. " +
			"Do not use for how much of the user's plan an agent used (get_usage) or for what a terminal shows (read_terminal).",
		Schema: object(map[string]any{}),
	},
	{
		Name: "get_sandboxes", Title: "Get sandboxes on this Mac", Tier: Free, ForAgents: true,
		Description: "Use this when you need what the Sandboxes page says about sandboxes on this Mac: what it can run (the Mac sandbox, each Docker engine, whether it runs and which one Bento uses, Private VMs through Lima), Bento's image (when it was built, its size, a build running now), what Bento holds in the engine and what Clean Up would remove, whether Docker can hold a space's network limits here, with why not and the fix, the last Measure of speed and what it means, the last Verify of isolation per space (what got through), the spaces' Private VMs, and the tabs running in a sandbox now with their facts and what is wider than Balanced. " +
			"An agent reads the spaces it sees. It reads only: it measures, verifies, builds and cleans nothing; those are the page's buttons. check_network looks again at the network limits, as Check Again in a space's Sandbox settings does, in a container of Bento's that lasts a second. " +
			"Do not use for a space's sandbox settings (get_settings, get_space_file) or to change them (propose_settings).",
		Schema: object(map[string]any{
			"check_network": map[string]any{"type": "boolean", "description": "Look again whether Docker can hold a space's network limits, then call once more to read it"},
		}),
	},
	{
		Name: "get_daemon", Title: "Get Bento's daemon", Tier: Free, ForAgents: true,
		Description: "Use this when you need what Settings › Agents says of Bento's daemon, the process that keeps this Mac's agents and shell tabs running in the background when Bento quits: whether it runs and since when, how many agents and shell tabs it keeps, its process and build, whether it is of another Bento's build, or that it doesn't answer and since when; on Linux whether the desktop shows its tray mark. " +
			"It reads only: it stops and ends nothing. While it doesn't answer, restart_agents' try_helper asks it again and end_helper ends it with what it keeps; while update_waits, its update_helper replaces it. " +
			"Do not use for what each agent does (list_agents) or for agents on a remote environment, which its own server keeps.",
		Schema: object(map[string]any{}),
	},
}
