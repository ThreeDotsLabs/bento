package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type settingKey struct {
	key, label, desc string
	values           []string
	get              func(s *core.State) string
	set              func(s *core.State, v string) (core.Command, error)
}

func settingByKey(key string) (settingKey, bool) {
	for _, k := range settingKeys {
		if k.key == strings.TrimSpace(key) {
			return k, true
		}
	}
	return settingKey{}, false
}

func parseBool(v string) (bool, error) {
	switch lower(v) {
	case "true", "on", "yes", "1":
		return true, nil
	case "false", "off", "no", "0":
		return false, nil
	}
	return false, fmt.Errorf("%q is not true or false", v)
}

func boolText(b bool) string { return strconv.FormatBool(b) }

func rowSetting(key, label, desc string) settingKey {
	r, ok := appsettings.Find(key)
	if !ok {
		panic("app: " + key + " is no row of internal/appsettings")
	}
	return settingKey{key: key, label: label, desc: desc, values: r.Values(),
		get: func(s *core.State) string { return r.Get(s, key) },
		set: func(s *core.State, v string) (core.Command, error) { return r.Set(s, key, v) },
	}
}

func invertedRowSetting(key, row, label, desc string) settingKey {
	k := rowSetting(row, label, desc)
	get, set := k.get, k.set
	k.key = key
	k.get = func(s *core.State) string {
		b, _ := parseBool(get(s))
		return boolText(!b)
	}
	k.set = func(s *core.State, v string) (core.Command, error) {
		b, err := parseBool(v)
		if err != nil {
			return nil, err
		}
		return set(s, boolText(!b))
	}
	return k
}

func boolSetting(key, label, desc string, get func(core.Settings) bool, cmd func(bool) core.Command) settingKey {
	return settingKey{key: key, label: label, desc: desc, values: []string{"true", "false"},
		get: func(s *core.State) string { return boolText(get(s.Settings)) },
		set: func(_ *core.State, v string) (core.Command, error) {
			b, err := parseBool(v)
			if err != nil {
				return nil, err
			}
			return cmd(b), nil
		},
	}
}

var settingKeys = []settingKey{
	rowSetting("terminal.font_size", "Terminal font size", "Text size of every terminal in points (8–32); empty for the default."),
	rowSetting("terminal.font", "Terminal font", "Typeface of the terminals; empty for the default."),
	rowSetting("interface.font", "Interface font", "Typeface of the window's own text (menus, tabs, dialogs); empty for the default."),
	rowSetting("markdown.face", "Rendered Markdown face", "The typeface Markdown files are rendered in: quiet (the interface's font), book (Literata, a serif) or writer (IBM Plex Sans with IBM Plex Mono, flat headings)."),
	rowSetting("markdown.size", "Rendered Markdown size", "Text size of rendered Markdown files in pixels: auto follows the display (16 on a laptop, 18 on a large display), auto+1 or auto-1 steps from that, a number (12–32) is one size on every display."),
	rowSetting("markdown.width", "Rendered Markdown line width", "How long a line of rendered Markdown gets: narrow (about 72 characters), medium (80), wide (93) or full (the pane)."),
	rowSetting("markdown.outline", "Rendered Markdown outline", "Show a document's headings beside it when the pane has the room."),
	rowSetting("terminal.weight", "Terminal font weight", "Weight preset of terminal text; empty for the default."),
	rowSetting("terminal.thickness", "Terminal text thickness", "Ink of terminal, editor and diff text in steps of a tenth; 0 draws what Ghostty draws."),
	rowSetting("notifications.sound", "Sounds", "Play a sound when a background agent finishes or needs input."),
	rowSetting("notifications.toast", "System notifications", "Show a system notification when a background agent finishes or needs input and the app is not in front."),
	rowSetting("notifications.notice", "Notices in the window", "Show a notice top right when a background agent finishes or needs input while the app is in front."),
	rowSetting("notifications.pulse", "Pulse status dots", "Pulse the agent's status dot for a few seconds when it finishes or needs input."),
	rowSetting("notifications.pull_requests", "Pull request notifications", "Tell the user about the pull requests they opened: comments, reviews, failed checks. The switches below pick the kinds."),
	rowSetting("notifications.pull_requests.comments", "Pull request comments", "Comments and reviews with text by someone else."),
	rowSetting("notifications.pull_requests.bots", "Pull request comments from bots", "Also comments by accounts GitHub marks as bots (Codecov, Copilot)."),
	rowSetting("notifications.pull_requests.reviews", "Pull request reviews", "Approved or changes requested, and merged or closed by someone else."),
	rowSetting("notifications.pull_requests.checks", "Failed checks on the branch", "The first failed check that blocks the merge, once per push."),
	rowSetting("notifications.pull_requests.weak_checks", "Failed checks that do not block the merge", "Also failed checks that are not required."),
	rowSetting("notifications.pull_requests.checks_pass", "Passed checks on the branch", "Tell once per push when every check finished and none that blocks the merge failed."),
	rowSetting("notifications.pull_requests.after_merge", "Failed checks after the merge", "Follow the merge commit's checks on the base branch for an hour and tell a failure."),
	rowSetting("notifications.pull_requests.after_merge_pass", "Passed checks after the merge", "Also tell when the merge commit's checks all pass."),
	rowSetting("notifications.pull_requests.after_push", "Checks after a push to the default branch", "Follow the checks of a commit the user pushed straight onto the default branch for an hour: tell a failure, and when they all pass."),
	rowSetting("notifications.pull_requests.review_requests", "Review requests", "Tell when the user's review is requested on someone else's pull request."),
	rowSetting("keymap.preset", "Keymap", "The base keymap. Switching drops the user's own shortcut changes."),
	rowSetting("usage.show", "Usage meters", "Show the plan's usage meters in the status bar."),
	rowSetting("usage.compact", "Compact usage meters", "Show the usage meters as numbers only."),
	rowSetting("usage.warn", "Usage warning at", "Percentage at which a meter turns amber."),
	rowSetting("usage.alert", "Usage alert at", "Percentage at which a meter turns red and the app alerts."),
	rowSetting("usage.alerts", "Usage alerts", "Alert when a limit crosses the thresholds."),
	rowSetting("usage.pace", "Usage pace", "Show whether usage runs ahead of the window's time."),
	rowSetting("usage.reset", "Usage reset time", "Show when each window resets."),
	rowSetting("usage.shares", "Usage per agent", "Estimate each agent's share of the usage."),
	rowSetting("spaces.hide_merged", "Hide merged worktrees", "Put merged worktrees under each space's Hidden row in the Spaces tree."),
	rowSetting("spaces.hide_no_agents", "Hide worktrees without agents", "Put worktrees without agents under each space's Hidden row in the Spaces tree."),
	boolSetting("commit.staged_split", "Staged / Unstaged split", "Show the Commit window as Staged and Unstaged lists instead of one list.",
		func(s core.Settings) bool { return s.ChangesStaged }, func(b bool) core.Command { return core.SetChangesView{Staged: b} }),
	boolSetting("commit.preview_diff", "Preview diff", "Open the diff of the file selected in the Commit window.",
		func(s core.Settings) bool { return !s.ChangesPreviewOff }, func(b bool) core.Command { return core.SetChangesPreview{On: b} }),
	boolSetting("commit.hide_reviewed", "Hide reviewed files (Commit)", "Hide files marked reviewed in the Commit window.",
		func(s core.Settings) bool { return s.ChangesHide().Reviewed }, func(b bool) core.Command { return core.SetHideReviewed{On: b} }),
	boolSetting("commit.hide_generated", "Hide generated files (Commit)", "Hide generated files in the Commit window.",
		func(s core.Settings) bool { return s.ChangesHide().Generated }, func(b bool) core.Command { return core.SetHideGenerated{On: b} }),
	boolSetting("commit.hide_identical", "Hide identical files (Commit)", "Hide files that repeat another file's change in the Commit window.",
		func(s core.Settings) bool { return s.ChangesHide().Identical }, func(b bool) core.Command { return core.SetHideIdentical{On: b} }),
	boolSetting("pull_requests.hide_reviewed", "Hide reviewed files (Pull Requests)", "Hide files marked reviewed in pull requests.",
		func(s core.Settings) bool { return s.PRHide().Reviewed }, func(b bool) core.Command { return core.SetPRHideReviewed{On: b} }),
	boolSetting("pull_requests.hide_generated", "Hide generated files (Pull Requests)", "Hide generated files in pull requests.",
		func(s core.Settings) bool { return s.PRHide().Generated }, func(b bool) core.Command { return core.SetPRHideGenerated{On: b} }),
	boolSetting("pull_requests.hide_identical", "Hide identical files (Pull Requests)", "Hide files that repeat another file's change in pull requests.",
		func(s core.Settings) bool { return s.PRHide().Identical }, func(b bool) core.Command { return core.SetPRHideIdentical{On: b} }),
	boolSetting("pull_requests.tree", "Directory tree (Pull Requests)", "Nest pull request files in a directory tree instead of one header per directory.",
		func(s core.Settings) bool { return s.PRTree }, func(b bool) core.Command { return core.SetPRTree{On: b} }),
	rowSetting("review.group", "Group by importance", "When diffs are grouped by importance: never, always, or above review.group_above files."),
	rowSetting("review.group_above", "Group above", "File count above which diffs are grouped by importance."),
	invertedRowSetting("review.keep_in_place", "review.fold", "Keep files that need no review in place", "Dim and tag them where they are instead of folding them into No review needed."),
	rowSetting("review.count_folded_reviewed", "Count folded files as reviewed", "Folded files count as reviewed."),
	boolSetting("agents.grouped", "Group agents", "Group the Agents window by space.",
		func(s core.Settings) bool { return false }, func(b bool) core.Command { return core.SetAgentsGrouped{Grouped: b} }),
	{key: "agents.sort", label: "Sort agents", desc: "Order of the Agents window.", values: []string{string(core.SortByRecent), string(core.SortBySpace)},
		get: func(s *core.State) string { return string(s.Sidebar.AgentsSort) },
		set: func(_ *core.State, v string) (core.Command, error) {
			switch core.AgentSort(lower(v)) {
			case core.SortByRecent, core.SortBySpace:
				return core.SetAgentsSort{Sort: core.AgentSort(lower(v))}, nil
			}
			return nil, fmt.Errorf("sort must be space or priority")
		}},
}

func init() {
	for i := range settingKeys {
		if settingKeys[i].key == "agents.grouped" {
			settingKeys[i].get = func(s *core.State) string { return boolText(s.Sidebar.AgentsGrouped) }
		}
	}
}

type settingOut struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Value       string   `json:"value"`
	Values      []string `json:"allowed_values,omitempty"`
	Description string   `json:"description"`
}

func (a *App) settingsOut() []settingOut {
	out := make([]settingOut, 0, len(settingKeys))
	for _, k := range settingKeys {
		out = append(out, settingOut{Key: k.key, Name: k.label, Value: k.get(a.State), Values: k.values, Description: k.desc})
	}
	return out
}
