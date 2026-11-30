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
	const commit, pulls = "Commit window", "Pull Requests window"
	return []Row{
		treeSwitch("commit.staged_split", commit, "Split the list into Staged and Unstaged", "Show the Commit window as Staged and Unstaged lists instead of one list.",
			func(st core.Settings) bool { return st.ChangesStaged }, func(b bool) core.Command { return core.SetChangesView{Staged: b} }),
		treeSwitch("commit.preview_diff", commit, "Open the diff on a click", "Open the diff of the file selected in the Commit window.",
			func(st core.Settings) bool { return !st.ChangesPreviewOff }, func(b bool) core.Command { return core.SetChangesPreview{On: b} }),
		treeSwitch("commit.hide_reviewed", commit, "Hide reviewed files", "Hide files marked reviewed in the Commit window.",
			func(st core.Settings) bool { return st.ChangesHide().Reviewed }, func(b bool) core.Command { return core.SetHideReviewed{On: b} }),
		treeSwitch("commit.hide_generated", commit, "Hide generated files", "Hide generated files in the Commit window.",
			func(st core.Settings) bool { return st.ChangesHide().Generated }, func(b bool) core.Command { return core.SetHideGenerated{On: b} }),
		treeSwitch("commit.hide_identical", commit, "Hide identical files", "Hide files that repeat another file's change in the Commit window.",
			func(st core.Settings) bool { return st.ChangesHide().Identical }, func(b bool) core.Command { return core.SetHideIdentical{On: b} }),
		treeSwitch("pull_requests.tree", pulls, "Nest files in a directory tree", "Nest pull request files in a directory tree instead of one header per directory.",
			func(st core.Settings) bool { return st.PRTree }, func(b bool) core.Command { return core.SetPRTree{On: b} }),
		treeSwitch("pull_requests.hide_reviewed", pulls, "Hide reviewed files", "Hide files marked reviewed in pull requests.",
			func(st core.Settings) bool { return st.PRHide().Reviewed }, func(b bool) core.Command { return core.SetPRHideReviewed{On: b} }),
		treeSwitch("pull_requests.hide_generated", pulls, "Hide generated files", "Hide generated files in pull requests.",
			func(st core.Settings) bool { return st.PRHide().Generated }, func(b bool) core.Command { return core.SetPRHideGenerated{On: b} }),
		treeSwitch("pull_requests.hide_identical", pulls, "Hide identical files", "Hide files that repeat another file's change in pull requests.",
			func(st core.Settings) bool { return st.PRHide().Identical }, func(b bool) core.Command { return core.SetPRHideIdentical{On: b} }),
	}
}

func agentsRows() []Row {
	sort := choiceRow("agents.sort", pageAgents, "Sort agents by", "Order of the Agents panel: each agent's latest activity first, or the spaces' order with the tabs' order in each.", AtOnce, choiceNeutral,
		choices(string(core.SortByRecent), "Recent activity", string(core.SortBySpace), "Space order"),
		func(s *core.State) string { return cmp.Or(string(s.Sidebar.AgentsSort), string(core.SortByRecent)) },
		func(_ *core.State, v string) core.Command { return core.SetAgentsSort{Sort: core.AgentSort(v)} })
	group := Row{Key: "agents.grouped", Page: pageAgents, Label: "Group agents by space", Help: "Group the Agents panel by space.", Type: Switch, Effect: AtOnce, change: switchNeutral,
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
	idle := hide("agents.hide_idle", "Hide idle agents", "Take the agents with nothing to show you out of the Agents panel; the agent on screen stays, and they wait under Hidden at the list's end.",
		func(sb core.Sidebar) bool { return sb.AgentsHideIdle }, func(b bool) core.Command { return core.SetAgentsHideIdle{On: b} })
	working := hide("agents.hide_working", "Hide working agents", "Take the agents at work out of the Agents panel; the agent on screen stays, and they wait under Hidden at the list's end.",
		func(sb core.Sidebar) bool { return sb.AgentsHideWorking }, func(b bool) core.Command { return core.SetAgentsHideWorking{On: b} })
	return []Row{sort, group, idle, working}
}
