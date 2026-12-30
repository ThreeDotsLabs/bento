package concierge

type Effect uint8

const (
	Reads Effect = iota + 1
	Moves
	ActsAtOnce
	Proposes
	ManagesCard
)

type Reach uint8

const (
	ReachSelf Reach = iota + 1
	ReachOwn
	ReachSeen
	ReachKnown
	ReachFiles
)

type Approval uint8

const (
	NoCard Approval = iota + 1
	OnCard
	AlwaysCard
)

type Why uint8

const (
	WidensOwnReach Why = iota + 1
	MovesMain
	OutsideOwnSpace
	LeavesTheMac
	HardToUndo
	EverySpace
	Spends
)

type Rule struct {
	Effect   Effect
	Reach    Reach
	Approval Approval
	Why      Why
	Text     bool
}

func (r Rule) NeverAllowed(outside bool) bool {
	if r.Approval == NoCard {
		return false
	}
	return r.Approval == AlwaysCard || outside
}

var AlwaysCardWhen = map[string]map[string]Why{
	"update_worktree": {"merge_into_base": MovesMain, "fast_forward_base": MovesMain},
}

func NeverAllowedCall(tool, action string, outside bool) bool {
	if _, ok := AlwaysCardWhen[tool][action]; ok {
		return true
	}
	return Policy[tool].NeverAllowed(outside)
}

var (
	read      = func(r Reach) Rule { return Rule{Effect: Reads, Reach: r, Approval: NoCard} }
	readText  = func(r Reach) Rule { return Rule{Effect: Reads, Reach: r, Approval: NoCard, Text: true} }
	moves     = func(r Reach) Rule { return Rule{Effect: Moves, Reach: r, Approval: NoCard} }
	atOnce    = func(r Reach) Rule { return Rule{Effect: ActsAtOnce, Reach: r, Approval: NoCard} }
	onCard    = func(r Reach) Rule { return Rule{Effect: Proposes, Reach: r, Approval: OnCard} }
	always    = func(r Reach, why Why) Rule { return Rule{Effect: Proposes, Reach: r, Approval: AlwaysCard, Why: why} }
	ownedCard = Rule{Effect: ManagesCard, Reach: ReachSelf, Approval: NoCard}
)

var Policy = map[string]Rule{
	"list_spaces":              read(ReachKnown),
	"list_worktrees":           read(ReachSeen),
	"list_agents":              read(ReachSeen),
	"get_agent":                read(ReachSeen),
	"get_changes":              readText(ReachSeen),
	"list_pull_requests":       read(ReachSeen),
	"get_pull_request":         read(ReachSeen),
	"get_issue":                read(ReachSeen),
	"find_repository":          read(ReachKnown),
	"list_mcp_servers":         read(ReachSeen),
	"get_space_config":         read(ReachSeen),
	"get_space_file":           readText(ReachSeen),
	"read_terminal":            readText(ReachSeen),
	"read_shell_output":        readText(ReachSelf),
	"list_ports":               read(ReachOwn),
	"list_accounts":            read(ReachSeen),
	"get_usage":                read(ReachSeen),
	"list_remote_environments": read(ReachSeen),
	"get_card":                 read(ReachSelf),
	"get_settings":             read(ReachSeen),
	"get_history":              read(ReachSeen),
	"list_grants":              read(ReachSeen),
	"check_mac":                read(ReachSelf),
	"check_folder":             read(ReachOwn),
	"search_docs":              read(ReachSelf),
	"read_docs":                read(ReachSelf),
	"list_docs":                read(ReachSelf),
	"get_problems":             readText(ReachFiles),
	"read_language_server_log": readText(ReachFiles),
	"get_cpu_use":              read(ReachSelf),
	"get_sandboxes":            read(ReachSelf),
	"get_daemon":               read(ReachSelf),
	"search_tools":             read(ReachSeen),
	"get_tool_source":          read(ReachSeen),
	"list_tool_suggestions":    read(ReachSeen),
	"check_space_settings":     read(ReachSeen),
	"read_project_file":        readText(ReachSelf),
	"search_project_files":     readText(ReachSelf),

	"focus":   moves(ReachKnown),
	"arrange": moves(ReachKnown),
	"notify":  moves(ReachSelf),

	"forward_port":       atOnce(ReachOwn),
	"stop_forwarding":    atOnce(ReachOwn),
	"sleep_agents":       atOnce(ReachOwn),
	"request_mcp_server": atOnce(ReachOwn),
	"check_sandbox":      atOnce(ReachSeen),

	"request_approval": ownedCard,
	"withdraw_card":    ownedCard,

	"create_worktrees":  onCard(ReachKnown),
	"send_prompts":      onCard(ReachSeen),
	"send_pull_request": onCard(ReachSeen),
	"set_review_rules":  onCard(ReachSeen),
	"rename":            onCard(ReachSeen),
	"close_tabs":        onCard(ReachSeen),
	"open_tabs":         onCard(ReachSeen),
	"interrupt_agents":  onCard(ReachSeen),
	"add_remote":        onCard(ReachSeen),
	"restore":           onCard(ReachOwn),
	"mark":              onCard(ReachSeen),
	"move_changes":      onCard(ReachSeen),
	"track_files":       onCard(ReachSeen),
	"update_worktree":   onCard(ReachSeen),
	"format_file":       onCard(ReachSeen),

	"comment":             always(ReachSeen, LeavesTheMac),
	"request_review":      always(ReachSeen, LeavesTheMac),
	"update_pull_request": always(ReachSeen, LeavesTheMac),
	"update_issue":        always(ReachSeen, LeavesTheMac),
	"open_issue":          always(ReachSeen, LeavesTheMac),
	"run_ci":              always(ReachSeen, LeavesTheMac),
	"star_bento":          always(ReachSelf, LeavesTheMac),
	"push":                always(ReachSeen, LeavesTheMac),
	"open_pr":             always(ReachSeen, LeavesTheMac),
	"merge_pull_request":  always(ReachSeen, MovesMain),
	"share_feedback":      always(ReachSelf, LeavesTheMac),

	"propose_permission":  always(ReachSeen, WidensOwnReach),
	"propose_settings":    always(ReachSeen, WidensOwnReach),
	"set_space_file":      always(ReachSeen, WidensOwnReach),
	"propose_tools":       always(ReachSeen, WidensOwnReach),
	"run_on_mac":          always(ReachSeen, WidensOwnReach),
	"request_folder_read": always(ReachSelf, WidensOwnReach),
	"apply_team_changes":  always(ReachSeen, WidensOwnReach),
	"choose_space":        always(ReachSelf, WidensOwnReach),
	"add_space":           always(ReachSelf, WidensOwnReach),
	"propose_space":       always(ReachSelf, WidensOwnReach),
	"start_work":          always(ReachSelf, WidensOwnReach),
	"revoke_grant":        always(ReachSeen, HardToUndo),

	"remove_worktrees": always(ReachSeen, HardToUndo),
	"kill_agents":      always(ReachSeen, HardToUndo),
	"restart_agents":   always(ReachSeen, HardToUndo),
	"move_to_account":  always(ReachSeen, Spends),
	"move_agent":       always(ReachSeen, HardToUndo),
	"commit":           always(ReachSeen, HardToUndo),
	"rollback":         always(ReachSeen, HardToUndo),
	"rewrite_commits":  always(ReachSeen, HardToUndo),
	"close_spaces":     always(ReachSeen, HardToUndo),
	"set_budget":       always(ReachSeen, Spends),

	"add_remote_environment":           always(ReachSelf, EverySpace),
	"remove_remote_environment":        always(ReachSelf, EverySpace),
	"update_remote_environment":        always(ReachSelf, EverySpace),
	"set_remote_environment_folder":    always(ReachSelf, EverySpace),
	"remove_remote_environment_server": always(ReachSelf, EverySpace),
}
