package settingsview

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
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
	prBadge                  widget.Enum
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
	s.fetch.Value, s.ahead.Value = !f.FetchOff, f.ShowAhead
	s.hideMerged.Value, s.hideNoAgents.Value = f.HideMerged, f.HideNoAgents
	s.dirty.Value, s.dirtyWorking.Value = !f.DirtyOff, f.DirtyHideWorking
	s.prSuggest.Value = prSuggestKeys[f.PRSuggest]
	s.prBadge.Value = "numbers"
	if f.PRSlim {
		s.prBadge.Value = "slim"
	}
	s.mergePrompt.SetText(f.MergeAgentPromptText())
	s.rebasePrompt.SetText(f.RebaseAgentPromptText())
}

func (s *freshSettings) staged(cur core.FreshnessSettings) core.FreshnessSettings {
	out := core.FreshnessSettings{Behind: s.behind, Above: cur.Above, FetchOff: !s.fetch.Value, ShowAhead: s.ahead.Value, HintDone: cur.HintDone,
		DirtyOff: !s.dirty.Value, DirtyHideWorking: s.dirtyWorking.Value, PRSlim: s.prBadge.Value == "slim", DirtyHintDone: cur.DirtyHintDone,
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

func (u *SettingsView) worktreesPage(gtx layout.Context) layout.Dimensions {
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
	b.Group("fresh", "Up to date with main", nil)
	behind := func(gtx layout.Context) layout.Dimensions {
		on := 1
		for i, m := range behindModes {
			if m == s.behind {
				on = i
			}
		}
		track := func(gtx layout.Context) layout.Dimensions {
			return u.LookTrack(gtx, "settings:fresh-behind", []string{"never", "above", "always"}, []string{"Never", "From", "Always"}, on, func(i int) { s.behind = behindModes[i] })
		}
		if s.behind != core.BehindAbove {
			return track(gtx)
		}
		return controls(track, u.unitAfter(u.sizedEditor("settings:fresh-above", &s.above, "", 52, true), "commits"))(gtx)
	}
	b.Row(u.macRow("worktrees.behind", LookRow{ID: "settings:fresh-behind:above", Label: "Show how far behind", Control: behind, Line: "The hover card always has the number.", Problem: st.bad["settings:fresh-above"]}),
		"The Spaces tree counts how far a worktree fell behind the default branch (origin's copy). A worktree compares with the base picked in its branch review, when one was. Never, from a number of commits, or always.")
	sw("worktrees.show_ahead", "settings:fresh-ahead", &s.ahead, "Show the branch's own commits too (↑5 ↓12)", "", "")
	b.Row(u.macRow("worktrees.merged", LookRow{ID: "settings:fresh-merged", Label: "Merged worktrees",
		Control: u.enumTrack("settings:fresh-merged", &s.merged, []string{"dim", "leave"}, []string{"Dim, with the merged icon", "Leave as they are"})}),
		"The Spaces tree marks merged worktrees.")
	sw("worktrees.fetch_main", "settings:fresh-fetch", &s.fetch, "Fetch the default branch in the background", "Every 10 minutes while the window has focus: one branch, no tags, never a password.",
		"Off: the counts are as old as your last fetch; the row's menu still has Fetch Main Now.")

	b.Group("merge-agent", "Merge with an agent", nil)
	b.Row(u.macRow("worktrees.merge_prompt", LookRow{ID: "settings:merge-agent-prompt", Label: "Prompt",
		Control: func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.textAreaField("settings:merge-agent-prompt", "", &s.mergePrompt, core.DefaultMergeAgentPrompt)(gtx)
		},
		Line: "{ref} is what is merged (origin/main), {branch} the worktree's branch."}),
		"The task Update from origin/main › Merge with claude… gives the agent it opens, after bento has fetched; you see it before anything starts. Sent as typed: one message, Return at the end. Empty is the default.")

	b.Group("rebase-agent", "Rebase with an agent", nil)
	b.Row(u.macRow("worktrees.rebase_prompt", LookRow{ID: "settings:rebase-agent-prompt", Label: "Prompt",
		Control: func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.textAreaField("settings:rebase-agent-prompt", "", &s.rebasePrompt, core.DefaultRebaseAgentPrompt)(gtx)
		},
		Line: "{ref} is what the branch goes onto (origin/main), {branch} the main checkout's branch."}),
		"The task Update from origin/main › Rebase with claude… gives the agent it opens on the main checkout when it has commits of its own and origin has new ones. Sent as typed: one message, Return at the end. Empty is the default.")

	b.Group("dirty", "Uncommitted changes", nil)
	sw("worktrees.uncommitted_count", "settings:dirty-show", &s.dirty, "Show the number of uncommitted files", "", "The Spaces tree counts each worktree's files not committed, untracked included.")
	working := LookRow{ID: "settings:dirty-working", Label: "Hide it while an agent is working", Indent: true, Control: u.boolSwitch("settings:dirty-working", &s.dirtyWorking)}
	if !s.dirty.Value {
		working.Grey, working.Control = "Off while the number is hidden.", disabled(working.Control)
	}
	b.Row(u.macRow("worktrees.uncommitted_hide_working", working), "In the worktree.")

	b.Group("remove", "Removing a worktree", nil)
	sw("worktrees.remove_in_background", "settings:remove-background", &st.removeBackground, "Delete its files in the background",
		"The checkout is moved aside first: removing takes the same time whatever its size.",
		"A removed worktree's files. Removing a worktree shows its steps with their times in a balloon. Every removal's times are kept in "+osdirs.LogShown("removals.jsonl")+".")

	b.Group("push", "Push", nil)
	pushes := "A push shows its steps with their times in a balloon. Every push's times are kept in " + osdirs.LogShown("pushes.jsonl") + ". What follows a push (the suggestion to open a pull request) is on the Pull Requests page."
	sw("push.check_origin", "settings:push-check", &st.pushCheck, "Check origin when Push opens", "So \"origin moved\" is known before the push; the commits show without waiting.", pushes)
	sw("push.reuse_connection", "settings:push-reuse", &st.pushReuse, "Keep the connection to origin open", "For a minute: the check and the push share one ssh connection.", pushes)
	sw("push.show_output", "settings:push-output", &st.pushOutput, "Always show git's output while pushing", "", pushes)

	b.Group("spaces-tree", "Spaces tree", nil)
	const chips = "The same switches as the chips in the Spaces header. Hidden worktrees are under each space's Hidden row."
	sw("spaces.hide_merged", "settings:spaces-hide-merged", &s.hideMerged, "Hide merged worktrees", "", chips)
	sw("spaces.hide_no_agents", "settings:spaces-hide-no-agents", &s.hideNoAgents, "Hide worktrees without agents", "", chips)
	badgeLine := map[string]string{"numbers": "Icon, number and every mark.", "slim": "Icon and the most urgent mark."}[s.prBadge.Value]
	b.Row(u.macRow("pull_requests.badge", LookRow{ID: "settings:pr-badge", Label: "Pull request badge",
		Control: u.enumTrack("settings:pr-badge", &s.prBadge, []string{"numbers", "slim"}, []string{"Every mark", "Most urgent"}), Line: badgeLine}),
		"What a worktree's row in the Spaces tree says about its pull request. A click on the badge opens the pull request's tab. The hover card always has the number, the checks and the review.")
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
		return u.InputBox(gtx, u.fieldBorder(gtx, id, ed), theme.Bg, func(gtx layout.Context) layout.Dimensions {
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
