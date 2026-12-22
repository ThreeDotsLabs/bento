package concierge

import "github.com/ThreeDotsLabs/bento/internal/core"

func init() {
	Catalog = append(Catalog, usageTools...)
}

var usageTools = []Tool{
	{
		Name: "get_usage", Title: "Get usage", Tier: Free, ForAgents: true,
		Description: "How much of the user's plan its agents use, as Bento counts it. Each account an agent runs on (a Claude or Codex subscription) has usage windows: a 5-hour session and weeks, each a percent used and when it resets, with Bento's forecast for the week (\"likely full Thursday morning\"). " +
			"Bento splits what the plan reports between its agents by the tokens its proxy counted: an agent's part is a percent of the week it runs out of first. A budget is what the user lets one agent use: a percent of each week, or in total over the agent's whole life; set on the agent, its worktree, its space or every agent, the nearest wins. At its budget the agent is held: its next request waits until the user answers. " +
			"Two rules on pace watch every agent: one agent using a lot of a week within a few hours is told about or held. " +
			"The answer: the accounts with their windows and forecasts, read from the agents' answers and status lines: each reading's as_of and age, a window past its reset since marked reset_since at 0, asking while Bento asks claude for a fresh one, an account never read with no windows; each week with where its use came from beside the agents, in percent of the week: bento_itself (the Concierge, tabs closed mid-answer), outside_bento (its percent and by_source: Claude Code or Codex in a terminal on this Mac, elsewhere: anything else on the account, the Claude apps and another computer among it), and other_before_told_apart (hours from before Bento told them apart); you (or the agent asked about): its part of the week, in the last hour and in total, the budget in force, whose it is, what it has used of it and what is left, whether it is held now and since when, and when it was last held and for how long; the rules; the budget for a while if one runs (all agents together until a time); keys: this Mac's uses of Bento's actions by their key and by hand in the last 30 days, the actions clicked more than keyed first, as Keyboard Shortcuts shows them (to say which keys are worth learning). " +
			"The Concierge without an agent gets every agent's part and budget. Reading changes nothing.",
		Schema: object(map[string]any{"agent": str(agentArg + " Omit for yourself; the Concierge omits it for every agent.")}),
	},
	{
		Name: "set_budget", Title: "Set budgets and rules on pace", Tier: AlwaysAsk, Kind: core.KindSetBudget, ForAgents: true,
		Description: "Use this when the user asks to change what holds their agents to their usage, or your work needs more than holds you (get_usage says what holds now). Each item is one of: a budget (on: agent, worktree, space or everything; percent 1-100; period each_week, the default, starting again when the account's week resets, or in_total, over the agent's whole life; or remove: true; or, for an agent, unlimited: true, none of Bento's limits hold it: no budget above it, no rule on pace, not the budget for a while, only the account's own week), a rule on pace (rule: burst, the first, by default 10% of a week within 1 hour, Tell Me; or day, the second, by default 50% within 12 hours, Hold It; with percent, hours 1-12 and action tell, hold or off; what you leave out stays), or the budget for a while (while: start, with percent and until, an ISO time, for all agents together on each account; or while: end). Give why for each: the user's words or the fact that led to it, shown to the user. " +
			"What only tightens is made at once, with a balloon and Undo for the user: a new budget under whatever holds its agents now (the budget above it; for an agent's own, also a rule on pace set to hold), a lower one, each week to in total, a rule held more or sooner, a budget for a while started. An agent already over a new budget is held before its next request; the answer says who. " +
			"What loosens waits on your card for the user's approval: a raise, a budget set nearer that is over the one above it (the nearest wins), an agent's first budget of its own that is over a rule on pace that holds (an agent with a budget of its own is held at that, not by the rules on pace; a place's budget leaves the rules watching), a removal that leaves a higher one or none, an agent made unlimited, in total to each week, a rule told about instead of held or off, a budget for a while ended early. Then call request_approval. " +
			"An agent asking for more for itself always goes on its card with its reason (why: what the work needs, in a sentence the user can judge); one request per agent: a new one replaces the one waiting, and Discard is the user's no. An agent never gives itself more. " +
			"An agent changes budgets in its own space; everything, the rules and the budget for a while reach every space, so an agent's change of them waits on its card. Do not use to move agents to another account (move_to_account)." + batchNote,
		Schema: items("Changes.", withRef(object(map[string]any{
			"on":        enum("What a budget is set on; omit for an agent (you by default).", "agent", "worktree", "space", "everything"),
			"agent":     str(agentArg + " Omit for yourself."),
			"worktree":  str(worktreeArg),
			"space":     str(spaceArg),
			"percent":   integer("A percent of a week, 1 to 100."),
			"period":    enum("each_week (the default) or in_total.", "each_week", "in_total"),
			"remove":    boolean("Remove the budget: the next one up applies."),
			"unlimited": boolean("For an agent only, without percent or period: none of Bento's limits hold it (no budget above it, no rule on pace, not the budget for a while); it always waits on your card."),
			"rule":      enum("A rule on pace: burst (the first) or day (the second).", "burst", "day"),
			"hours":     integer("A rule's window, 1 to 12 hours."),
			"action":    enum("What a rule does: tell (a notice), hold (the agent waits and the user is asked) or off.", "tell", "hold", "off"),
			"while":     enum("The budget for a while: start or end.", "start", "end"),
			"until":     str("When the budget for a while ends, an ISO time (2026-11-15T08:00:00+01:00)."),
			"why":       str("Why: the user's words, or for your own budget what the work needs."),
		}, "why"))),
	},
}
