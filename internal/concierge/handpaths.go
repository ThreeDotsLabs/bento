package concierge

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type HandPath struct {
	Keys  []keymap.Action
	Menus []string
	Typed string
}

const (
	OneWayAnswers       = "approving a card or answering a prompt: the user decides; an agent asks, and never answers its own ask"
	OneWayAgentsWords   = "an agent's own words to the user (notify), like its reply: the user doesn't notify themself"
	OneWayDocsOnTheSite = "bento's docs: the user reads and searches them on bento's site (bento.threedots.tech/docs, its own search); the tools give agents the same pages, built into the version that runs"
)

var KeysThatSetARow = map[keymap.Action]string{
	keymap.CycleAppearance:     "appearance",
	keymap.KeepComputerAwake:   "computer.keep_awake",
	keymap.SecureKeyboardEntry: "terminal.secure_keyboard_entry",
	keymap.ZoomInterfaceIn:     "interface.zoom",
	keymap.ZoomInterfaceOut:    "interface.zoom",
	keymap.ZoomInterfaceReset:  "interface.zoom",
	keymap.MuteNotifications:   "notifications.muted-until",
	keymap.TerminalZoomIn:      "terminal.font_size",
	keymap.TerminalZoomOut:     "terminal.font_size",
	keymap.TerminalZoomReset:   "terminal.font_size",
	keymap.EditorZoomIn:        "editor.font_size",
	keymap.EditorZoomOut:       "editor.font_size",
	keymap.EditorZoomReset:     "editor.font_size",
	keymap.EditorToggleVim:     "editor.vim",
	keymap.DiffZoomIn:          "diff.font_size",
	keymap.DiffZoomOut:         "diff.font_size",
	keymap.DiffZoomReset:       "diff.font_size",
	keymap.DiffSoftWrap:        "diff.soft_wrap",
}

func settingsKeys(keys ...keymap.Action) []keymap.Action {
	for _, info := range keymap.Actions {
		if _, ok := KeysThatSetARow[info.ID]; ok && !slices.Contains(keys, info.ID) {
			keys = append(keys, info.ID)
		}
	}
	return keys
}

var settingsMenus = []string{"btn:remove-mine:", "btn:reset-team:", "term-zoom-in", "diff-zoom-in", "diff-soft-wrap", "mute-", "agents-sort-recent", "agents-group", "agents-hide-idle", "agents-hide-asleep", "agents-hide-idle-day", "agents-hide-working", "keep-in-sidebar-", "files-hide-unchanged"}

var ToolHands = map[string]HandPath{
	"read_project_file":        {Keys: []keymap.Action{keymap.GotoFile}},
	"search_project_files":     {Keys: []keymap.Action{keymap.FindInFiles, keymap.ToggleFiles, keymap.ToggleFind}, Menus: []string{"find-in-folder"}},
	"list_spaces":              {Keys: []keymap.Action{keymap.ToggleSpaces}},
	"list_worktrees":           {Keys: []keymap.Action{keymap.ToggleSpaces, keymap.CopyWorktreePath, keymap.ToggleTerminalWindow, keymap.ShowRemovedWorktrees}, Menus: []string{"copy-path", "removed-worktrees"}},
	"list_agents":              {Keys: []keymap.Action{keymap.ToggleAgents, keymap.FilterAgents}},
	"get_agent":                {Keys: []keymap.Action{keymap.AgentInfo, keymap.AgentInfoInEditor, keymap.CopyAgentPath}, Menus: []string{"agent-info", "copy-agent-path", "outbox-check:"}},
	"get_changes":              {Keys: []keymap.Action{keymap.ToggleCommit, keymap.ShowDiff, keymap.RefreshChanges}, Menus: []string{"show-diff"}},
	"list_pull_requests":       {Keys: []keymap.Action{keymap.TogglePullRequests, keymap.RefreshPulls}},
	"get_pull_request":         {Keys: []keymap.Action{keymap.OpenConversation}, Menus: []string{"worktree-open-pr"}},
	"get_issue":                {Keys: []keymap.Action{keymap.OpenLink}, Menus: []string{"newtab-open-link", "term-link-bento"}},
	"find_repository":          {Keys: []keymap.Action{keymap.StartWork}, Menus: []string{"newtab-start-work"}},
	"get_settings":             {Keys: []keymap.Action{keymap.Settings, keymap.SpaceSettings, keymap.SpaceSettingsInSpaces, keymap.SearchEverywhere}},
	"get_space_config":         {Keys: []keymap.Action{keymap.SpaceSettings, keymap.SpaceSettingsInSpaces}, Menus: []string{"title-space-settings"}},
	"get_space_file":           {Keys: []keymap.Action{keymap.SpaceSettings, keymap.SpaceSettingsInSpaces}, Menus: []string{"title-space-settings", "agent-space-settings"}},
	"get_history":              {Keys: []keymap.Action{keymap.Settings}},
	"list_grants":              {Keys: []keymap.Action{keymap.Settings, keymap.AgentInfo, keymap.SpaceSettings}, Menus: []string{"agent-info", "title-space-settings"}},
	"list_accounts":            {Keys: []keymap.Action{keymap.OpenUsage, keymap.Settings}},
	"list_mcp_servers":         {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"title-space-settings"}},
	"get_usage":                {Keys: []keymap.Action{keymap.OpenUsage}},
	"get_cpu_use":              {Keys: []keymap.Action{keymap.ShowCPUUse}, Menus: []string{"show-cpu-use", "overview-cpu-use"}},
	"get_problems":             {Keys: []keymap.Action{keymap.CodeProblems}, Menus: []string{"lsp-problems"}},
	"read_language_server_log": {Keys: []keymap.Action{keymap.ServerLog}, Menus: []string{"lsp-log"}},
	"get_sandboxes": {Keys: []keymap.Action{keymap.Sandboxes}, Menus: []string{"info-sandboxes-page",
		"btn:net-check-again"}},
	"get_daemon":            {Keys: []keymap.Action{keymap.Settings}},
	"read_terminal":         {Keys: []keymap.Action{keymap.ToggleTerminal, keymap.FocusPane, keymap.ToggleTerminalWindow}},
	"list_ports":            {Keys: []keymap.Action{keymap.ForwardingPanel}, Menus: []string{"agent-forwarding"}},
	"forward_port":          {Keys: []keymap.Action{keymap.ForwardingPanel}, Menus: []string{"agent-forwarding", "forwarding-until-close:", "forwarding-change:"}},
	"stop_forwarding":       {Keys: []keymap.Action{keymap.ForwardingPanel}, Menus: []string{"agent-forwarding", "forwarding-stop-item:"}},
	"read_shell_output":     {Keys: []keymap.Action{keymap.ToggleTerminal, keymap.FocusPane}},
	"check_folder":          {Keys: []keymap.Action{keymap.NewSpace}, Menus: []string{"new-space"}},
	"check_mac":             {Keys: []keymap.Action{keymap.Settings}},
	"search_tools":          {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"title-space-settings"}},
	"check_space_settings":  {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"title-space-settings"}},
	"check_sandbox":         {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"btn:sandbox-try:"}},
	"get_tool_source":       {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"btn:tool-source:"}},
	"list_tool_suggestions": {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"title-space-settings"}},
	"get_card":              {Keys: []keymap.Action{keymap.NextBlocked, keymap.ShipShow}},
	"focus": {Keys: append(append([]keymap.Action{keymap.NextSpace, keymap.PreviousSpace, keymap.NextTab, keymap.PreviousTab,
		keymap.NextBlocked, keymap.PreviousBlocked, keymap.LastPane, keymap.Switcher, keymap.SwitcherBack}, keymap.SelectSpaceActions...), keymap.SelectTabActions...),
		Menus: []string{"switch-space", "open-agent"}},
	"arrange": {Keys: []keymap.Action{keymap.MoveTabLeft, keymap.MoveTabRight, keymap.MoveSpaceUp, keymap.MoveSpaceDown, keymap.SplitPane, keymap.SplitRight, keymap.SplitDown, keymap.ZoomPane, keymap.ResizeMode, keymap.ResizeNarrower, keymap.ResizeWider},
		Menus: []string{"move-tab-left", "move-tab-right", "move-space-up", "move-space-down", "move-worktree-up", "move-worktree-down", "pane-split-auto", "pane-split-right", "pane-split-down", "pane-zoom", "terminal-split-right", "terminal-split-down", "resize-"}},

	"apply_team_changes":               {Keys: []keymap.Action{keymap.SpaceSettings, keymap.SpaceSettingsInSpaces}, Menus: []string{"repo-prompt", "repo-folded", "title-space-settings", "review-space-file"}},
	"propose_settings":                 {Keys: settingsKeys(keymap.Settings, keymap.SpaceSettings, keymap.SpaceSettingsInSpaces), Menus: settingsMenus},
	"set_space_file":                   {Keys: []keymap.Action{keymap.SpaceSettings, keymap.SpaceSettingsInSpaces}, Menus: []string{"title-space-settings", "agent-space-settings"}},
	"set_review_rules":                 {Keys: []keymap.Action{keymap.Settings, keymap.SpaceSettings}, Menus: []string{"mark-generated", "dir-mark-generated", "always-review", "rule-fold"}},
	"propose_permission":               {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"title-space-settings"}},
	"request_mcp_server":               {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"title-space-settings"}},
	"revoke_grant":                     {Keys: []keymap.Action{keymap.Settings, keymap.AgentInfo, keymap.SpaceSettings}, Menus: []string{"agent-info", "title-space-settings"}},
	"propose_tools":                    {Keys: []keymap.Action{keymap.SpaceSettings}, Menus: []string{"btn:block-add-package", "btn:add-tool:", "btn:tool-remove:", "btn:tool-pin:", "btn:tool-update:", "btn:tool-write-frozen:", "btn:repo-add-all"}},
	"set_budget":                       {Keys: []keymap.Action{keymap.StartBudgetWhile, keymap.EndBudgetWhile}, Menus: []string{"agent-budget", "budget-agent:unlimited"}},
	"propose_space":                    {Keys: []keymap.Action{keymap.NewSpace}, Menus: []string{"new-space"}},
	"add_space":                        {Keys: []keymap.Action{keymap.NewSpace}, Menus: []string{"new-space"}},
	"list_remote_environments":         {Keys: []keymap.Action{keymap.ShowRemEnvs, keymap.ShowRemEnvConversations}, Menus: []string{"remenv-conversations"}},
	"add_remote_environment":           {Keys: []keymap.Action{keymap.AddRemEnv}, Menus: []string{"add-remenv"}},
	"remove_remote_environment":        {Keys: []keymap.Action{keymap.RemoveRemEnv}, Menus: []string{"remove-remenv"}},
	"update_remote_environment":        {Keys: []keymap.Action{keymap.UpdateRemEnv, keymap.UpdateRemEnvs}, Menus: []string{"update-remenv", "update-remenvs", "btn:remenv-update-all"}},
	"set_remote_environment_folder":    {Keys: []keymap.Action{keymap.ChangeRemEnvFolder}, Menus: []string{"remenv-folder"}},
	"remove_remote_environment_server": {Keys: []keymap.Action{keymap.RemoveRemEnvServer}, Menus: []string{"remove-remenv-server"}},
	"choose_space":                     {Keys: []keymap.Action{keymap.StartWork}, Menus: []string{"newtab-start-work"}},

	"start_work":       {Keys: []keymap.Action{keymap.StartWork}, Menus: []string{"newtab-start-work", "pr-start-work", "term-link-start"}},
	"add_remote":       {Keys: []keymap.Action{keymap.AddRemote}, Menus: []string{"add-remote"}},
	"create_worktrees": {Keys: []keymap.Action{keymap.NewWorktree, keymap.NewAgentTab}, Menus: []string{"new-worktree", "plus:new-worktree", "new-worktree-from", "task-budget:"}},
	"move_changes":     {Keys: []keymap.Action{keymap.MoveChanges}, Menus: []string{"move-changes", "move-changes-into"}},
	"remove_worktrees": {Keys: []keymap.Action{keymap.RemoveWorktree, keymap.DeleteSelected, keymap.RemoveWhenMerged}, Menus: []string{"remove-worktree", "remove-when-merged", "keep-worktree"}},
	"close_spaces":     {Keys: []keymap.Action{keymap.DeleteSelected}, Menus: []string{"close-space"}},
	"rename":           {Keys: []keymap.Action{keymap.RenameSpace, keymap.RenameTab, keymap.RenamePane, keymap.RenameWorktree}, Menus: []string{"rename-space", "rename-tab", "agent-rename", "rename-worktree"}},
	"format_file":      {Keys: []keymap.Action{keymap.EditorReformatFile}, Menus: []string{"editor-reformat-file"}},
	"open_tabs": {Keys: []keymap.Action{keymap.NewTab, keymap.NewShellTab, keymap.NewAgentTab, keymap.ReopenClosedTab, keymap.AgentFork, keymap.Switcher, keymap.NextSpace, keymap.NextTab, keymap.SearchEverywhere, keymap.WhatsNew},
		Menus: []string{"new-shell-tab", "new-agent-tab", "new-agent-tab-in", "new-agent-tab-with", "file-new-shell-tab", "agent-fork", "terminal-new-shell-tab", "btn:terminal-new-tab", "newtab:sandbox-shell", "switch-space", "open-agent", "show-commit:", "term-link-commit", "commit-open"}},
	"close_tabs": {Keys: []keymap.Action{keymap.CloseTab, keymap.CloseTabNow, keymap.CloseAllTabs, keymap.ClosePane, keymap.OverviewClose},
		Menus: []string{"close-tab", "close-all-tabs", "close-gone-tabs", "pane-close", "overview-close", "terminal-close-all"}},
	"restore":          {Keys: []keymap.Action{keymap.UndoClose, keymap.ReopenClosedTab, keymap.RecentTabs, keymap.OverviewUndo}, Menus: []string{"Undo"}},
	"interrupt_agents": {Keys: []keymap.Action{keymap.EngineInterruptAll}, Menus: []string{"agent-interrupt", "agents-interrupt", "engine-interrupt-all"}, Typed: "Esc"},
	"sleep_agents":     {Keys: []keymap.Action{keymap.AgentSleep, keymap.AgentWake}, Menus: []string{"agent-sleep", "agent-wake", "agents-sleep", "agents-wake"}},
	"kill_agents": {Keys: []keymap.Action{keymap.KillAgent, keymap.KillAgentNow}, Menus: []string{"kill-agent", "agents-close",
		"btn:start-cancel:", "agent-start-cancel", "action:start-cancel", "btn:start-edit-retry:"}},
	"restart_agents": {Keys: []keymap.Action{keymap.AgentRestart, keymap.AgentsRestart, keymap.AgentRestartFresh, keymap.OverviewResumeAll, keymap.EngineStart, keymap.EngineDontStart, keymap.EngineRestart, keymap.RemEnvTryAgain},
		Menus: []string{"agent-restart", "agents-restart", "agent-restart-fresh", "agents-restart-fresh", "agent-restart-unsandboxed", "resume-agent", "mark-agent-idle", "agents-resume", "agents-mark-idle",
			"btn:start-retry:",
			"helper-try-again", "helper-end",
			"btn:helper-update-now",
			"engine-start", "engine-try-again", "engine-dont-start", "btn:engine-start:",
			"engine-restart",
			"reach-try-again", "btn:reach-primary:", "btn:reach-try:",
			"btn:start-end-helper:", "btn:sandbox-start-anyway:",
			"btn:vm-restart-for", "btn:vm-start-as-is",
			"btn:may-be-done-idle:"}},
	"move_to_account": {Keys: []keymap.Action{keymap.MoveToAccount}, Menus: []string{"agent-move-account", "agents-move-account", "btn:usage-", "account-move-now", "account-move-cancel"}},
	"move_agent":      {Keys: []keymap.Action{keymap.AgentMovePlace}, Menus: []string{"agent-move-join", "agent-move-place", "agents-move-place", "worktree-move-place", "worktree-move-cancel", "worktree-move-finish", "agent-move-finish", "continue-bar-finish", "btn:start-move:", "start-move:", "start-move-sandbox:", "start-moved-undo:", "continue-bar-now", "continue-bar-cancel", "move-toast-move-cancel", "move-toast-stop", "move-toast-stop-again"}},
	"send_prompts": {Keys: []keymap.Action{keymap.SendBatch, keymap.CommentOnLines, keymap.EditorCommentLines, keymap.Outbox, keymap.ShipAsk},
		Menus: []string{"diff-send-batch", "diff-comment", "editor-comment", "worktree-ask-ship"}},
	"send_pull_request": {Keys: []keymap.Action{keymap.SendPRToAgent}, Menus: []string{"worktree-send-pr"}},
	"run_on_mac": {Keys: []keymap.Action{keymap.RunToggle, keymap.TerminalRerun, keymap.ToggleCompose, keymap.NewShellTab, keymap.InstallBentoCommand},
		Menus: []string{"run", "space-run", "compose-up", "compose-start", "compose-stop", "compose-restart", "compose-down", "Update & Restart", "Install the bento Command…", "new-shell-tab"}},
	"mark": {Keys: []keymap.Action{keymap.MarkAgentUnread, keymap.OverviewDone, keymap.OverviewDoneAll},
		Menus: []string{"pr-read", "pr-mute", "pr-unmute", "mark-agent-unread", "overview-done", "worktree-pr-suggest-on", "worktree-pr-suggest-off", "history-clear-earlier", "history-read-all"}},

	"commit":   {Keys: []keymap.Action{keymap.Commit, keymap.CommitNow, keymap.CommitAndPush, keymap.ToggleTicked, keymap.ShipStart}, Menus: []string{"worktree-commit", "selection-include", "worktree-ship"}},
	"push":     {Keys: []keymap.Action{keymap.Push, keymap.CommitAndPush}, Menus: []string{"worktree-push"}},
	"open_pr":  {Keys: []keymap.Action{keymap.CreatePullRequest}, Menus: []string{"worktree-create-pr"}},
	"rollback": {Keys: []keymap.Action{keymap.RollbackSelected, keymap.DiffRevert, keymap.EditorRollbackLines}, Menus: []string{"rollback", "diff-revert", "diff-rollback-file", "editor-rollback-change"}},
	"track_files": {Keys: []keymap.Action{keymap.AddToGit, keymap.KeepOnDisk, keymap.AddToGitignore, keymap.IgnoreForMe},
		Menus: []string{"add-to-git", "keep-on-disk", "add-to-gitignore", "ignore-for-me"}},
	"update_worktree": {Keys: []keymap.Action{keymap.Update, keymap.PullBranch, keymap.MergeIntoBase, keymap.FetchMain, keymap.BringMainHere, keymap.UseMacMainThere},
		Menus: []string{"fresh-update", "fresh-pull-branch", "fresh-ff-base", "fresh-fetch", "selection-update", "remenv-main-bring", "remenv-main-use"}},
	"rewrite_commits": {Keys: []keymap.Action{keymap.ShipReword, keymap.ShipUndoCommit}, Menus: []string{"ship-reword", "ship-undo-commit"}},
	"update_pull_request": {Keys: []keymap.Action{keymap.PRToDraft, keymap.PRReady, keymap.PRClose, keymap.PRReopen, keymap.PREdit},
		Menus: []string{"pr-to-draft", "pr-ready", "pr-close", "pr-reopen", "pr-edit"}},
	"request_review": {Keys: []keymap.Action{keymap.PRRerequestReview}, Menus: []string{"pr-rerequest-review"}},
	"update_issue": {Keys: []keymap.Action{keymap.IssueClose, keymap.IssueReopen, keymap.IssueEdit},
		Menus: []string{"issue-close", "issue-reopen", "issue-edit", "issue-close-not-planned", "issue-close-duplicate", "side-gear:"}},
	"open_issue":     {Keys: []keymap.Action{keymap.NewIssue}, Menus: []string{"pulls:new-issue"}},
	"share_feedback": {Keys: []keymap.Action{keymap.ShareFeedback, keymap.WriteFeedbackOnGitHub}, Menus: []string{"share-feedback-open"}},
	"star_bento":     {Keys: []keymap.Action{keymap.StarBento}, Menus: []string{"Star bento on GitHub…", "btn:github-star"}},
	"run_ci": {Keys: []keymap.Action{keymap.PRRerunFailed, keymap.RunWorkflow},
		Menus: []string{"pr-rerun-failed", "check-rerun", "check-rerun-failed", "check-rerun-all", "check-cancel", "run-workflow", "check-run-workflow"}},
	"comment":            {Keys: []keymap.Action{keymap.OpenConversation}, Menus: []string{"worktree-open-pr"}},
	"merge_pull_request": {Keys: []keymap.Action{keymap.OpenConversation}, Menus: []string{"worktree-open-pr"}},
}

var ToolsOneWay = map[string]string{
	"request_approval":    OneWayAnswers,
	"withdraw_card":       OneWayAnswers,
	"notify":              OneWayAgentsWords,
	"request_folder_read": OneWayAnswers,
	"search_docs":         OneWayDocsOnTheSite,
	"read_docs":           OneWayDocsOnTheSite,
	"list_docs":           OneWayDocsOnTheSite,
}
