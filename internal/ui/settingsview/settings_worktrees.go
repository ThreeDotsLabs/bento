package settingsview

import (
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type freshSettings struct {
	behind                   core.BehindMode
	above                    widget.Editor
	merged                   widget.Enum
	hideMerged, hideNoAgents widget.Bool
	fetch                    widget.Bool
	ahead                    widget.Bool
	dirty                    widget.Bool
	dirtyWorking             widget.Bool
	prNumbers                widget.Bool
	prSuggest                widget.Enum
	clearSilenced            widget.Clickable
	mergePrompt              widget.Editor
	mergeReset               widget.Clickable
	rebasePrompt             widget.Editor
}

var prSuggestKeys = map[core.PRSuggestMode]string{core.PRSuggestBalloon: "balloon", core.PRSuggestMark: "mark", core.PRSuggestOff: "off"}

var behindModes = []core.BehindMode{core.BehindNever, core.BehindAbove, core.BehindAlways}

var mergedKeys = map[core.MergedMode]string{core.MergedDim: "dim", core.MergedLeave: "leave"}

func (s *freshSettings) seed(f core.FreshnessSettings) {
	s.behind = f.Behind
	s.above.SingleLine, s.above.Filter = true, "0123456789"
	s.above.SetText(strconv.Itoa(f.BehindAbove()))
	s.merged.Value = mergedKeys[f.Merged]
	s.fetch.Value, s.ahead.Value = !f.FetchOff, f.ShowsAhead()
	s.hideMerged.Value, s.hideNoAgents.Value = f.HideMerged, f.HideNoAgents
	s.dirty.Value, s.dirtyWorking.Value = !f.DirtyOff, f.DirtyHideWorking
	s.prSuggest.Value = prSuggestKeys[f.PRSuggest]
	s.prNumbers.Value = f.ShowsPRNumbers()
	s.mergePrompt.SetText(f.MergeAgentPromptText())
	s.rebasePrompt.SetText(f.RebaseAgentPromptText())
}

func (s *freshSettings) staged(cur core.FreshnessSettings) core.FreshnessSettings {
	out := core.FreshnessSettings{Behind: s.behind, Above: cur.Above, FetchOff: !s.fetch.Value, AheadOff: !s.ahead.Value, HintDone: cur.HintDone,
		DirtyOff: !s.dirty.Value, DirtyHideWorking: s.dirtyWorking.Value, PRNumbersOff: !s.prNumbers.Value, DirtyHintDone: cur.DirtyHintDone,
		HideMerged: s.hideMerged.Value, HideNoAgents: s.hideNoAgents.Value}
	if n, err := strconv.Atoi(strings.TrimSpace(s.above.Text())); err == nil && n > 0 {
		out.Above = n
	}
	if out.Above == core.DefaultBehindAbove {
		out.Above = 0
	}
	for mode, key := range mergedKeys {
		if key == s.merged.Value {
			out.Merged = mode
		}
	}
	for mode, key := range prSuggestKeys {
		if key == s.prSuggest.Value {
			out.PRSuggest = mode
		}
	}
	if p := strings.TrimSpace(s.mergePrompt.Text()); p != core.DefaultMergeAgentPrompt {
		out.MergeAgentPrompt = p
	}
	if p := strings.TrimSpace(s.rebasePrompt.Text()); p != core.DefaultRebaseAgentPrompt {
		out.RebaseAgentPrompt = p
	}
	return out
}

const RemovedWorktreesLabel = "Removed Worktrees…"

func (u *SettingsView) worktreesPage(gtx layout.Context) layout.Dimensions {
	if u.Settings.removedOpen.Clicked(gtx) {
		u.OpenRemovedWorktrees()
	}
	b := u.NewRows(uiview.PageWorktrees)
	u.worktreesRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) worktreesRows(b *PageRows) {
	st := &u.Settings
	s := &st.fresh
	sw := func(key, id string, v *widget.Bool, label, line, help string) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Line: line, Control: u.boolSwitch(id, v)}), help)
	}
	b.Group("new-worktrees", "New worktrees", nil)
	last := LookRow{ID: "settings:last-place", Label: core.LastPlaceLabel, Line: "When off, always uses the space's New worktrees setting.", Control: u.boolSwitch("settings:last-place", &st.lastPlace)}
	if len(u.State().Settings.RemEnvs) == 0 {
		last.Grey, last.Control = "Disabled until a remote environment is added in Settings › Remote Environments.", disabled(last.Control)
	}
	b.Row(u.macRow("worktrees.last_place", last), "The new worktree sheet's place starts where the space's last start from the sheet went. Agents' create_worktrees reads the space's New worktrees on either way.")

	b.Group("fresh", "Up to date with main", nil)
	behind := func(gtx layout.Context) layout.Dimensions {
		on := 1
		for i, m := range behindModes {
			if m == s.behind {
				on = i
			}
		}
		track := func(gtx layout.Context) layout.Dimensions {
			return u.LookTrack(gtx, "settings:fresh-behind", []string{"never", "above", "always"}, []string{"Never", "From", "Always"}, on, kit.ArrowChooses, func(i int) { s.behind = behindModes[i] })
		}
		if s.behind != core.BehindAbove {
			return track(gtx)
		}
		return controls(track, u.unitAfter(u.sizedEditor("settings:fresh-above", &s.above, "", 52, true), "commits"))(gtx)
	}
	b.Row(u.macRow("worktrees.behind", LookRow{ID: "settings:fresh-behind:above", Label: "Show how far behind", Control: behind, Line: "Always shown in the hover card.", Problem: st.bad["settings:fresh-above"]}),
		"The Spaces tree counts how many commits behind the default branch (origin's copy) a worktree is, or compares against the base picked in branch review.")
	sw("worktrees.show_ahead", "settings:fresh-ahead", &s.ahead, "Show the branch's own commits too (↑↓)", "", "")
	b.Row(u.macRow("worktrees.merged", LookRow{ID: "settings:fresh-merged", Label: "Merged worktrees",
		Control: u.enumTrack("settings:fresh-merged", &s.merged, []string{"dim", "leave"}, []string{"Dim, with the merged icon", "Leave as they are"})}),
		"The Spaces tree marks merged worktrees.")
	sw("worktrees.fetch_main", "settings:fresh-fetch", &s.fetch, "Fetch the default branch in the background", "Every 10 minutes while focused; fetches the default branch only, with no tags or password prompts.",
		"Off: the counts are as old as your last fetch; the row's menu still has Fetch origin/main.")

	b.Group("merge-agent", appsettings.GroupFixConflictsPushed, nil)
	b.Row(u.macRow("worktrees.merge_prompt", LookRow{ID: "settings:merge-agent-prompt", Label: "Prompt",
		Control: func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.textAreaField("settings:merge-agent-prompt", "", &s.mergePrompt, core.DefaultMergeAgentPrompt)(gtx)
		},
		Line: "{ref} is the target ref (origin/main); {branch} is the worktree's branch."}),
		"Prompt sent to claude by Fix Conflicts with claude… after fetching when the branch is already on origin (merges without rewriting pushed commits). Shown before starting; sent as one message with "+keymap.KeyWord(key.NameReturn)+" at the end. Empty uses the default.")

	b.Group("rebase-agent", appsettings.GroupFixConflictsNotPushed, nil)
	b.Row(u.macRow("worktrees.rebase_prompt", LookRow{ID: "settings:rebase-agent-prompt", Label: "Prompt",
		Control: func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.textAreaField("settings:rebase-agent-prompt", "", &s.rebasePrompt, core.DefaultRebaseAgentPrompt)(gtx)
		},
		Line: "{ref} is the target ref (origin/main); {branch} is the checkout's branch."}),
		"Prompt sent to claude by Fix Conflicts with claude… after fetching when commits haven't been pushed yet (rebases onto the target branch). Shown before starting; sent as one message with "+keymap.KeyWord(key.NameReturn)+" at the end. Empty uses the default.")

	b.Group("dirty", "Uncommitted changes", nil)
	sw("worktrees.uncommitted_count", "settings:dirty-show", &s.dirty, "Show the number of uncommitted files", "", "The Spaces tree counts each worktree's files not committed, untracked included.")
	working := LookRow{ID: "settings:dirty-working", Label: "Hide it while an agent is working", Indent: true, Control: u.boolSwitch("settings:dirty-working", &s.dirtyWorking)}
	if !s.dirty.Value {
		working.Grey, working.Control = "Off while the number is hidden.", disabled(working.Control)
	}
	b.Row(u.macRow("worktrees.uncommitted_hide_working", working), "In the worktree.")

	b.Group("remove", "Removing a worktree", nil)
	sw("worktrees.remove_in_background", "settings:remove-background", &st.removeBackground, "Delete its files in the background",
		"Moves the directory aside first so removal completes immediately regardless of size.",
		"A removed worktree's files. Removing a worktree shows its steps with their times in a balloon. Every removal's times are kept in "+osdirs.LogShown("removals.jsonl")+".")
	removed := len(u.State().RemovedList())
	says := "None waiting"
	if removed > 0 {
		says = strconv.Itoa(removed) + " waiting"
	}
	b.Row(LookRow{ID: "settings:removed-worktrees", Label: "Removed worktrees", Says: says,
		Control: func(gtx layout.Context) layout.Dimensions {
			return u.rowButton(gtx, &st.removedOpen, "btn:removed-worktrees", RemovedWorktreesLabel)
		},
		Line: "Removed worktree files stay in bento's trash for 7 days, where you can Restore or Delete Now…."},
		"Removed Worktrees: every removed worktree that can still come back, in every space and place, with its size and days left.")

	b.Group("push", "Push", nil)
	pushes := "A push shows its steps with their times in a balloon. Every push's times are kept in " + osdirs.LogShown("pushes.jsonl") + ". What follows a push (the suggestion to open a pull request) is on the Pull Requests page."
	sw("push.check_origin", "settings:push-check", &st.pushCheck, "Check origin when Push opens", "Checks before pushing so you see remote changes immediately.", pushes)
	sw("push.reuse_connection", "settings:push-reuse", &st.pushReuse, "Keep the connection to origin open", "For a minute: the check and the push share one ssh connection.", pushes)
	sw("push.show_output", "settings:push-output", &st.pushOutput, "Always show git's output while pushing", "", pushes)

	b.Group("spaces-tree", "Spaces tree", nil)
	const chips = "The same switches as the chips in the Spaces header. Hidden worktrees are under each space's Hidden row."
	sw("spaces.hide_merged", "settings:spaces-hide-merged", &s.hideMerged, "Hide merged worktrees", "", chips)
	sw("spaces.hide_no_agents", "settings:spaces-hide-no-agents", &s.hideNoAgents, "Hide worktrees without agents", "", chips)
	sw("pull_requests.show_numbers", "settings:pr-numbers", &s.prNumbers, "Show pull request numbers", "#1350 beside the icon on a worktree's row.",
		"The pull request's number beside its icon on a worktree's row in the Spaces tree. Its card has the number either way.")
}

func silencedCount(s *core.State) int {
	n := 0
	for _, sp := range s.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.PR.NoSuggest {
				n++
			}
		}
	}
	return n
}

func (u *SettingsView) numberField(id string, ed *widget.Editor, width int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(unit.Dp(width)), gtx.Dp(unit.Dp(width))
		return u.InputBox(gtx, u.fieldBorder(gtx, id, ed), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			es := u.Editor(ed, "")
			es.Font = theme.FontMono
			es.TextSize = theme.TextSizeSmall
			es.Color = theme.Text
			es.SelectionColor = theme.TextSelection
			return u.Area(id, es.Layout)(gtx)
		})
	}
}
