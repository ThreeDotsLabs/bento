package settingsview

import (
	"cmp"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type viewSwitches struct {
	commitStaged, commitPreview                                  widget.Bool
	commitHideReviewed, commitHideGenerated, commitHideIdentical widget.Bool
	prTree                                                       widget.Bool
	prHideReviewed, prHideGenerated, prHideIdentical             widget.Bool
	filesHideUnchanged                                           widget.Bool
	agentsSort                                                   widget.Enum
	agentsGrouped                                                widget.Bool
	agentsHideIdle, agentsHideWorking                            widget.Bool
	agentsHideAsleep, agentsHideIdleDay                          widget.Bool
	keyTips                                                      widget.Bool
	heldKeys                                                     widget.Bool
	keysSymbols                                                  bool
}

func (v *viewSwitches) seed(s *core.State) {
	st := s.Settings
	ch, pr := st.ChangesHide(), st.PRHide()
	v.commitStaged.Value, v.commitPreview.Value = st.ChangesStaged, !st.ChangesPreviewOff
	v.commitHideReviewed.Value, v.commitHideGenerated.Value, v.commitHideIdentical.Value = ch.Reviewed, ch.Generated, ch.Identical
	v.prTree.Value = st.PRTree
	v.prHideReviewed.Value, v.prHideGenerated.Value, v.prHideIdentical.Value = pr.Reviewed, pr.Generated, pr.Identical
	v.filesHideUnchanged.Value = st.FilesHideUnchanged
	v.agentsSort.Value = string(agentsSortOf(s.Sidebar))
	v.agentsGrouped.Value = s.Sidebar.AgentsGrouped
	v.agentsHideIdle.Value, v.agentsHideWorking.Value = s.Sidebar.AgentsHideIdle, s.Sidebar.AgentsHideWorking
	v.agentsHideAsleep.Value, v.agentsHideIdleDay.Value = s.Sidebar.AgentsHideAsleep, s.Sidebar.AgentsHideIdleDay
	v.keyTips.Value = !st.KeyTipsOff
	v.heldKeys.Value = !st.HeldKeysOff
	v.keysSymbols = st.KeysAsSymbols
}

func agentsSortOf(sb core.Sidebar) core.AgentSort {
	return cmp.Or(sb.AgentsSort, core.SortByRecent)
}

func (v *viewSwitches) treeCommands(st core.Settings) []core.Command {
	var out []core.Command
	ch, pr := st.ChangesHide(), st.PRHide()
	for _, c := range []struct {
		on, was bool
		cmd     func(bool) core.Command
	}{
		{v.commitStaged.Value, st.ChangesStaged, func(b bool) core.Command { return core.SetChangesView{Staged: b} }},
		{v.commitPreview.Value, !st.ChangesPreviewOff, func(b bool) core.Command { return core.SetChangesPreview{On: b} }},
		{v.commitHideReviewed.Value, ch.Reviewed, func(b bool) core.Command { return core.SetHideReviewed{On: b} }},
		{v.commitHideGenerated.Value, ch.Generated, func(b bool) core.Command { return core.SetHideGenerated{On: b} }},
		{v.commitHideIdentical.Value, ch.Identical, func(b bool) core.Command { return core.SetHideIdentical{On: b} }},
		{v.prTree.Value, st.PRTree, func(b bool) core.Command { return core.SetPRTree{On: b} }},
		{v.prHideReviewed.Value, pr.Reviewed, func(b bool) core.Command { return core.SetPRHideReviewed{On: b} }},
		{v.prHideGenerated.Value, pr.Generated, func(b bool) core.Command { return core.SetPRHideGenerated{On: b} }},
		{v.prHideIdentical.Value, pr.Identical, func(b bool) core.Command { return core.SetPRHideIdentical{On: b} }},
		{v.filesHideUnchanged.Value, st.FilesHideUnchanged, func(b bool) core.Command { return core.SetFilesHideUnchanged{On: b} }},
	} {
		if c.on != c.was {
			out = append(out, c.cmd(c.on))
		}
	}
	return out
}

func (v *viewSwitches) agentCommands(sb core.Sidebar) []core.Command {
	var out []core.Command
	if want := core.AgentSort(v.agentsSort.Value); want != "" && want != agentsSortOf(sb) {
		out = append(out, core.SetAgentsSort{Sort: want})
	}
	if v.agentsGrouped.Value != sb.AgentsGrouped {
		out = append(out, core.SetAgentsGrouped{Grouped: v.agentsGrouped.Value})
	}
	if v.agentsHideIdle.Value != sb.AgentsHideIdle {
		out = append(out, core.SetAgentsHideIdle{On: v.agentsHideIdle.Value})
	}
	if v.agentsHideAsleep.Value != sb.AgentsHideAsleep {
		out = append(out, core.SetAgentsHideAsleep{On: v.agentsHideAsleep.Value})
	}
	if v.agentsHideIdleDay.Value != sb.AgentsHideIdleDay {
		out = append(out, core.SetAgentsHideIdleDay{On: v.agentsHideIdleDay.Value})
	}
	if v.agentsHideWorking.Value != sb.AgentsHideWorking {
		out = append(out, core.SetAgentsHideWorking{On: v.agentsHideWorking.Value})
	}
	return out
}

func (u *SettingsView) treeRows(b *PageRows) {
	v := &u.Settings.views
	const help = "The same switches as the Commit and Pull Requests windows' own: View Options and Hide over the Commit window's files, Tree and Hide over a pull request's."
	row := func(key, id string, val *widget.Bool, label string) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Control: u.boolSwitch(id, val)}), help)
	}
	b.Group("windows", "Commit window", nil)
	row("commit.staged_split", "settings:commit-staged", &v.commitStaged, "Split the list into Staged and Unstaged")
	row("commit.preview_diff", "settings:commit-preview", &v.commitPreview, "Open the diff on a click")
	row("commit.hide_reviewed", "settings:commit-hide-reviewed", &v.commitHideReviewed, "Hide reviewed files")
	row("commit.hide_generated", "settings:commit-hide-generated", &v.commitHideGenerated, "Hide generated files")
	row("commit.hide_identical", "settings:commit-hide-identical", &v.commitHideIdentical, "Hide identical files")
	b.Group("windows-pr", "Pull Requests window", nil)
	row("pull_requests.tree", "settings:pr-tree", &v.prTree, "Nest files in a directory tree")
	row("pull_requests.hide_reviewed", "settings:pr-hide-reviewed", &v.prHideReviewed, "Hide reviewed files")
	row("pull_requests.hide_generated", "settings:pr-hide-generated", &v.prHideGenerated, "Hide generated files")
	row("pull_requests.hide_identical", "settings:pr-hide-identical", &v.prHideIdentical, "Hide identical files")
	b.Group("windows-files", "Worktree window", nil)
	b.Row(u.macRow("worktree.hide_unchanged", LookRow{ID: "settings:files-hide-unchanged", Label: "Hide unchanged files", Control: u.boolSwitch("settings:files-hide-unchanged", &v.filesHideUnchanged)}),
		"The same switch as Hide Unchanged Files in the Worktree window's funnel: only files with uncommitted changes stay, new ones too.")
}

func (u *SettingsView) agentsPanelRows(b *PageRows) {
	v := &u.Settings.views
	b.Group("agents-panel", "In the Agents list", nil)
	b.Row(u.macRow("agents.sort", LookRow{ID: "settings:agents-sort", Label: "Sort agents by",
		Control: u.enumTrack("settings:agents-sort", &v.agentsSort, []string{string(core.SortByRecent), string(core.SortBySpace)}, []string{"Recent activity", "Space order"})}),
		"The same as the sort in the panel's funnel.")
	b.Row(u.macRow("agents.grouped", LookRow{ID: "settings:agents-grouped", Label: "Group agents by space", Control: u.boolSwitch("settings:agents-grouped", &v.agentsGrouped)}), "")
	const hidden = "Same as the Hide switches in the panel's funnel. Agents waiting for you, with unread results, or interrupted stay visible."
	hide := []struct {
		key, id, label, says string
		on                   *widget.Bool
	}{
		{"agents.hide_idle", "settings:agents-hide-idle", "Hide idle agents", "idle", &v.agentsHideIdle},
		{"agents.hide_asleep", "settings:agents-hide-asleep", "Hide asleep agents", "asleep", &v.agentsHideAsleep},
		{"agents.hide_idle_day", "settings:agents-hide-idle-day", "Hide agents idle for over a day", "idle for over a day", &v.agentsHideIdleDay},
		{"agents.hide_working", "settings:agents-hide-working", "Hide working agents", "working", &v.agentsHideWorking},
	}
	ticks := make([]layout.Widget, 0, len(hide))
	for _, h := range hide {
		mark := u.macRow(h.key, LookRow{}).Word
		ticks = append(ticks, func(gtx layout.Context) layout.Dimensions {
			return flowMiddle(gtx, 2, 0, onLine(u.Checkbox(h.id, h.on, h.says)), mark)
		})
	}
	b.Row(LookRow{ID: "settings:agents-hide", Label: "Hide agents that are", Line: "An agent that waits for you, was interrupted or has a result you haven't read stays in the list.",
		Control: func(gtx layout.Context) layout.Dimensions { return flowOnLine(gtx, 12, 4, ticks...) }}, hidden)
	for _, h := range hide {
		b.Found(h.id, h.label, hidden)
	}
}
