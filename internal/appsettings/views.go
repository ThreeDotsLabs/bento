package appsettings

import (
	"cmp"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func treeSwitch(key, group, label, help string, get func(core.Settings) bool, cmd func(bool) core.Command) Row {
	return grouped(group, switchRow(key, pageReview, label, help, AtOnce, switchNeutral, get,
		func(_ *core.State, b bool) core.Command { return cmd(b) }))
}

func treeRows() []Row {
	const commit, pulls, files = "Commit window", "Pull Requests window", "Worktree window"
	withAgentHelp := func(r Row, agentHelp string) Row {
		r.AgentHelp = agentHelp
		return r
	}
	return []Row{
		treeSwitch("commit.staged_split", commit, "Split the list into Staged and Unstaged", "",
			func(st core.Settings) bool { return st.ChangesStaged }, func(b bool) core.Command { return core.SetChangesView{Staged: b} }),
		withAgentHelp(treeSwitch("commit.preview_diff", commit, "Open the diff on a click", "",
			func(st core.Settings) bool { return !st.ChangesPreviewOff }, func(b bool) core.Command { return core.SetChangesPreview{On: b} }),
			"Opens the selected file's diff in the Commit window."),
		withAgentHelp(treeSwitch("commit.hide_reviewed", commit, "Hide reviewed files", "",
			func(st core.Settings) bool { return st.ChangesHide().Reviewed }, func(b bool) core.Command { return core.SetHideReviewed{On: b} }),
			"Hides files marked reviewed in the Commit window."),
		treeSwitch("commit.hide_generated", commit, "Hide generated files", "",
			func(st core.Settings) bool { return st.ChangesHide().Generated }, func(b bool) core.Command { return core.SetHideGenerated{On: b} }),
		withAgentHelp(treeSwitch("commit.hide_identical", commit, "Hide identical files", "",
			func(st core.Settings) bool { return st.ChangesHide().Identical }, func(b bool) core.Command { return core.SetHideIdentical{On: b} }),
			"Hides files that repeat another file's change in the Commit window."),
		treeSwitch("pull_requests.tree", pulls, "Nest files in a directory tree", "Instead of one header per directory.",
			func(st core.Settings) bool { return st.PRTree }, func(b bool) core.Command { return core.SetPRTree{On: b} }),
		withAgentHelp(treeSwitch("pull_requests.hide_reviewed", pulls, "Hide reviewed files", "",
			func(st core.Settings) bool { return st.PRHide().Reviewed }, func(b bool) core.Command { return core.SetPRHideReviewed{On: b} }),
			"Hides files marked reviewed in pull requests."),
		treeSwitch("pull_requests.hide_generated", pulls, "Hide generated files", "",
			func(st core.Settings) bool { return st.PRHide().Generated }, func(b bool) core.Command { return core.SetPRHideGenerated{On: b} }),
		withAgentHelp(treeSwitch("pull_requests.hide_identical", pulls, "Hide identical files", "",
			func(st core.Settings) bool { return st.PRHide().Identical }, func(b bool) core.Command { return core.SetPRHideIdentical{On: b} }),
			"Hides files that repeat another file's change in pull requests."),
		withAgentHelp(treeSwitch("worktree.hide_unchanged", files, "Hide unchanged files", "Shows only files with uncommitted changes.",
			func(st core.Settings) bool { return st.FilesHideUnchanged }, func(b bool) core.Command { return core.SetFilesHideUnchanged{On: b} }),
			"Shows only the files with an uncommitted change, new ones too, in the Worktree window's tree."),
	}
}

func agentsRows() []Row {
	sort := choiceRow("agents.sort", pageAgents, "Sort agents by", "", AtOnce, choiceNeutral,
		choices(string(core.SortByRecent), "Recent activity", string(core.SortBySpace), "Space order"),
		func(s *core.State) string { return cmp.Or(string(s.Sidebar.AgentsSort), string(core.SortByRecent)) },
		func(_ *core.State, v string) core.Command { return core.SetAgentsSort{Sort: core.AgentSort(v)} })
	sort.AgentHelp = "Order in the Agents panel: recent activity or space and tab order."
	group := Row{Key: "agents.grouped", Page: pageAgents, Label: "Group agents by space", Type: Switch, Effect: AtOnce, change: switchNeutral,
		get: func(s *core.State, _ string) string { return strconv.FormatBool(s.Sidebar.AgentsGrouped) },
		set: func(_ *core.State, _, v string) (core.Command, error) {
			b, err := parseBool(v)
			if err != nil {
				return nil, err
			}
			return core.SetAgentsGrouped{Grouped: b}, nil
		}}
	hide := func(key, label, help string, get func(core.Sidebar) bool, cmd func(bool) core.Command) Row {
		return Row{Key: key, Page: pageAgents, Label: label, Help: help, Type: Switch, Effect: AtOnce, change: switchNeutral,
			get: func(s *core.State, _ string) string { return strconv.FormatBool(get(s.Sidebar)) },
			set: func(_ *core.State, _, v string) (core.Command, error) {
				b, err := parseBool(v)
				if err != nil {
					return nil, err
				}
				return cmd(b), nil
			}}
	}
	idle := hide("agents.hide_idle", "Hide idle agents", "Moves them under Hidden (the open agent stays visible).",
		func(sb core.Sidebar) bool { return sb.AgentsHideIdle }, func(b bool) core.Command { return core.SetAgentsHideIdle{On: b} })
	working := hide("agents.hide_working", "Hide working agents", "Moves them under Hidden (the open agent stays visible).",
		func(sb core.Sidebar) bool { return sb.AgentsHideWorking }, func(b bool) core.Command { return core.SetAgentsHideWorking{On: b} })
	asleep := hide("agents.hide_asleep", "Hide asleep agents", "Moves asleep agents under Hidden even when idle agents are shown (the open agent stays visible).",
		func(sb core.Sidebar) bool { return sb.AgentsHideAsleep }, func(b bool) core.Command { return core.SetAgentsHideAsleep{On: b} })
	idleDay := hide("agents.hide_idle_day", "Hide agents idle for over a day", "Moves agents idle for over a day under Hidden even when idle agents are shown (the open agent stays visible).",
		func(sb core.Sidebar) bool { return sb.AgentsHideIdleDay }, func(b bool) core.Command { return core.SetAgentsHideIdleDay{On: b} })
	return []Row{sort, group, idle, asleep, idleDay, working}
}
