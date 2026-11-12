package ui

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type freshSettings struct {
	behind                   core.BehindMode
	above                    widget.Editor
	behindBtns               [3]widget.Clickable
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
	return out
}

func (u *UI) worktreesPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.fresh
	for i, m := range behindModes {
		if s.behindBtns[i].Clicked(gtx) {
			s.behind = m
		}
	}
	b := u.newRows(pageWorktrees)
	u.worktreesRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) worktreesRows(b *pageRows) {
	st := &u.settings
	s := &st.fresh
	on := 1
	for i, m := range behindModes {
		if m == s.behind {
			on = i
		}
	}
	labels := []string{"Never", "From " + strings.TrimSpace(s.above.Text()) + " commits", "Always"}
	btns := []*widget.Clickable{&s.behindBtns[0], &s.behindBtns[1], &s.behindBtns[2]}
	ids := []string{"never", "above", "always"}

	b.section("fresh", "Up to date with main")
	b.note("The Spaces tree marks merged worktrees and counts how far the others fell behind the default branch (origin's copy). A worktree compares with the base picked in its branch review, when one was.")
	b.widget(12, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "Show how far behind").Layout),
			hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segmented(gtx, "settings:fresh-behind", btns, labels, ids, on)
			}),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.behind != core.BehindAbove {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.numberField("settings:fresh-above", &s.above, 44)),
					hspace(6),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "commits").Layout),
				)
			}),
		)
	})
	b.entry("settings:fresh-behind:above", "Show how far behind")
	b.problem("settings:fresh-above")
	b.note("The hover card always has the number.")
	b.check("settings:fresh-ahead", &s.ahead, "Show the branch's own commits too (↑5 ↓12)")
	b.sub("Merged worktrees")
	b.radio("settings:fresh-merged:dim", &s.merged, "dim", "Dim them, with the merged icon")
	b.radio("settings:fresh-merged:leave", &s.merged, "leave", "Leave them as they are")
	b.sub("Hide in the Spaces tree")
	b.check("settings:spaces-hide-merged", &s.hideMerged, "Merged worktrees")
	b.check("settings:spaces-hide-no-agents", &s.hideNoAgents, "Worktrees without agents")
	b.hint("The same switches as the chips in the Spaces header. Hidden worktrees are under each space's Hidden row.")
	b.widget(16, u.checkbox("settings:fresh-fetch", &s.fetch, "Fetch the default branch in the background"))
	b.entry("settings:fresh-fetch", "Fetch the default branch in the background")
	b.hint("Every 10 minutes while the window has focus: one branch, no tags, never asks for a password.")
	b.hint("Off: the counts are as old as your last fetch; the row's menu still has Fetch Main Now.")

	b.section("merge-agent", "Merge with an agent")
	b.note("The task Update from origin/main › Merge with claude… gives the agent it opens, after bento has fetched; you see it before anything starts. {ref} is what is merged (origin/main), {branch} the worktree's branch.")
	b.widget(12, u.textAreaField("settings:merge-agent-prompt", "Prompt", &s.mergePrompt, core.DefaultMergeAgentPrompt))
	b.entry("settings:merge-agent-prompt", "Prompt")
	b.widget(4, func(gtx layout.Context) layout.Dimensions {
		if s.mergeReset.Clicked(gtx) {
			s.mergePrompt.SetText(core.DefaultMergeAgentPrompt)
		}
		if strings.TrimSpace(s.mergePrompt.Text()) == core.DefaultMergeAgentPrompt {
			return layout.Dimensions{}
		}
		return u.link(gtx, &s.mergeReset, "settings:merge-agent-reset", "Reset to Default")
	})
	b.note("Sent as typed: one message, Return at the end. Empty is the default.")

	b.section("dirty", "Uncommitted changes")
	b.note("The Spaces tree counts each worktree's files not committed, untracked included.")
	b.check("settings:dirty-show", &s.dirty, "Show the number of uncommitted files")
	b.check("settings:dirty-working", &s.dirtyWorking, "Hide it while an agent is working in the worktree")

	b.section("remove", "Removing a worktree")
	b.note("Removing a worktree shows its steps with their times in a balloon. Every removal's times are kept in ~/Library/Logs/bento/removals.jsonl.")
	b.check("settings:remove-background", &st.removeBackground, "Delete a removed worktree's files in the background: the checkout is moved aside first, so removing takes the same time whatever its size")

	b.section("push", "Push")
	b.note("A push shows its steps with their times in a balloon. Every push's times are kept in ~/Library/Logs/bento/pushes.jsonl.")
	b.check("settings:push-check", &st.pushCheck, "Check origin when the Push dialog opens, so \"origin moved\" is known before the push (the commits show without waiting for it)")
	b.check("settings:push-reuse", &st.pushReuse, "Keep the connection to origin open for a minute: the check and the push share one ssh connection")
	b.check("settings:push-output", &st.pushOutput, "Always show git's output while pushing")
	b.aside("What follows a push (the suggestion to open a pull request) is on the Pull Requests page.")
	b.widget(12, layout.Spacer{}.Layout)
}

func (u *UI) silencedBranches(gtx layout.Context, s *freshSettings) layout.Dimensions {
	if s.clearSilenced.Clicked(gtx) {
		u.sink.Push(core.ClearPRSuggestOff{})
	}
	n := 0
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.PR.NoSuggest {
				n++
			}
		}
	}
	if n == 0 {
		return layout.Dimensions{}
	}
	text := fmt.Sprintf("Branches you silenced with Don't Suggest a PR for This Branch: %d", n)
	return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.area("settings:pr-suggest-silenced", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.nowButton(gtx, &s.clearSilenced, "settings:pr-suggest-clear", "Clear")
					}),
				)
			}),
			vspace(6),
			layout.Rigid(u.nowNote),
		)
	})
}

func (u *UI) numberField(id string, ed *widget.Editor, width int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(unit.Dp(width)), gtx.Dp(unit.Dp(width))
		return u.inputBox(gtx, u.fieldBorder(gtx, id, ed), theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			es := u.editor(ed, "")
			es.Font = theme.FontMono
			es.TextSize = theme.TextSizeSmall
			es.Color = theme.Text
			es.SelectionColor = theme.TextSelection
			return u.area(id, es.Layout)(gtx)
		})
	}
}
