package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type FreshnessSource interface {
	Freshness(wt core.ID) (core.Freshness, bool)
}

func (u *UI) SetFreshnessSource(s FreshnessSource) { u.fresh = s }

type freshHint struct {
	ok, settings widget.Clickable
	drawn        bool
}

func (u *UI) FreshnessOf(wt core.ID) (core.Freshness, bool) {
	if u.fresh == nil {
		return core.Freshness{}, false
	}
	return u.fresh.Freshness(wt)
}

func (u *UI) MergedShown(wt core.ID) bool {
	f, ok := u.FreshnessOf(wt)
	return ok && f.State() == core.FreshMerged && u.state.Settings.Freshness.Merged != core.MergedLeave
}

func (u *UI) behindText(f core.Freshness) string {
	prefs := u.state.Settings.Freshness
	switch f.State() {
	case core.FreshBehind:
	case core.FreshUnknown:
		if f.Known && prefs.Behind != core.BehindNever {
			return "↓?"
		}
		return ""
	default:
		return ""
	}
	if !prefs.ShowsBehind(f.Behind) {
		return ""
	}
	if prefs.ShowAhead && f.Ahead > 0 {
		return fmt.Sprintf("↑%d ↓%d", f.Ahead, f.Behind)
	}
	return fmt.Sprintf("↓%d", f.Behind)
}

func (u *UI) FreshBadge(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions {
	f, ok := u.FreshnessOf(wt.ID)
	if !ok {
		return layout.Dimensions{}
	}
	id := spaceName + "/" + wt.Branch
	if f.State() == core.FreshMerged {
		if u.state.Settings.Freshness.Merged == core.MergedLeave {
			return layout.Dimensions{}
		}
		if u.pulls != nil {
			if _, open := u.pulls.PRForBranch(wt.ID); open {
				return layout.Dimensions{}
			}
		}
		return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area("fresh:merged:"+id, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.icons.Pr, 12, theme.PRMerged)
			})}
			if f.PR != nil && !u.state.Settings.Freshness.PRSlim {
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("#%d", f.PR.Number)).Layout))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}))
	}
	text := u.behindText(f)
	if text == "" {
		return layout.Dimensions{}
	}
	colour := theme.TextDim
	if f.State() == core.FreshUnknown {
		colour = theme.TextFaint
	}
	dims := layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area("fresh:behind:"+id, u.Label(theme.FontUI, theme.TextSizeNote, colour, text).Layout))
	if f.State() == core.FreshBehind {
		u.layoutFreshHint(gtx, dims.Size, f)
	}
	return dims
}

func (u *UI) layoutFreshHint(gtx layout.Context, anchor image.Point, f core.Freshness) {
	h := &u.freshHint
	if u.state.Settings.Freshness.HintDone || h.drawn || u.dirtyHint.drawn || u.Modal() != "" {
		return
	}
	h.drawn = true
	if h.ok.Clicked(gtx) {
		u.sink.Push(core.DismissFreshnessHint{})
		return
	}
	if h.settings.Clicked(gtx) {
		u.sink.Push(core.DismissFreshnessHint{})
		u.OpenSettingsOn(uiview.PageWorktrees, "fresh")
		return
	}
	ref := f.Ref
	if ref == "" {
		ref = "main"
	}
	head := fmt.Sprintf("↓%d: %s has %d commits this branch doesn't have.", f.Behind, ref, f.Behind)
	if f.IsBase {
		head = fmt.Sprintf("↓%d: local %s is %d commits behind %s.", f.Behind, f.Base, f.Behind, ref)
	}
	wrapped := func(text string, c color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, c, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	u.TooltipBox(gtx, "fresh:hint", anchor, kit.TipRight, 300, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			wrapped(head, theme.Text),
			kit.Vspace(3),
			wrapped("Hover the row for details; right-click › Update from origin/main to catch up. Merged worktrees go faint.", theme.TextDim),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, &h.ok, "fresh-hint:ok", "Got it") }),
					kit.Hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &h.settings, "fresh-hint:settings", "Settings…")
					}),
				)
			}),
		)
	})
}

func (u *UI) spaceRollup(sp core.Space) string {
	text, _ := u.SpaceRollupWords(sp)
	return text
}

func (u *UI) SpaceRollupWords(sp core.Space) (string, string) {
	merged, behind := 0, 0
	for _, wt := range sp.Worktrees {
		f, ok := u.FreshnessOf(wt.ID)
		if !ok {
			continue
		}
		switch f.State() {
		case core.FreshMerged:
			merged++
		case core.FreshBehind:
			if u.state.Settings.Freshness.ShowsBehind(f.Behind) {
				behind = max(behind, f.Behind)
			}
		}
	}
	text, sentence := "", ""
	if merged > 0 && u.state.Settings.Freshness.Merged != core.MergedLeave {
		text = fmt.Sprintf("merged %d", merged)
		sentence = kit.Plural(merged, "worktree is", "worktrees are") + " merged"
	}
	if behind > 0 {
		furthest := "the furthest behind is " + kit.Plural(behind, "commit", "commits") + " behind its base"
		if text != "" {
			text += " · "
			sentence += "; " + furthest
		} else {
			sentence = "The f" + furthest[len("the f"):]
		}
		text += fmt.Sprintf("↓%d", behind)
	}
	return text, sentence
}

func (u *UI) AgentWorking(wt core.ID) bool {
	return u.state.WorktreeStatus(wt) == core.Working
}

func (u *UI) WorktreeAgent(wt core.ID) (core.Agent, bool) {
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt {
			return ag, true
		}
	}
	return core.Agent{}, false
}

func labelMergeAgent(agent string) string  { return "Merge with " + agent + "…" }
func labelRebaseAgent(agent string) string { return "Rebase with " + agent + "…" }
func labelFetch(f core.Freshness) string   { return "Fetch " + fetchedRef(f) }

func diverged(f core.Freshness) bool { return f.IsBase && f.Ahead > 0 && f.Behind > 0 }

func pullCantLine(f core.Freshness, branch string) string {
	return branch + " has " + kit.Plural(f.Ahead, "commit", "commits") + " of its own: Pull can't fast-forward"
}

func fetchedRef(f core.Freshness) string {
	if f.Base == "" {
		return "origin/main"
	}
	if strings.Contains(f.Base, "/") {
		return f.Base
	}
	return "origin/" + f.Base
}

func (u *UI) AskRebase(ag core.Agent, wt core.Worktree, ref string) {
	text := windowview.RebasePrompt(ref)
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   windowview.LabelAskRebase(ag.Name),
		Message: "bento types this into " + ag.Name + "'s tab in " + wt.Branch + ".",
		Quote:   "The task " + ag.Name + " gets",
		Quoted:  text,
		Action:  "Send",
		Safe:    true,
		Cmd:     core.QueuePrompt{AgentID: ag.ID, Text: text, At: u.now},
	})
}

func (u *UI) mergeWithAgent(sp core.Space, wt core.Worktree, ref string, rebase bool) {
	name, _ := u.SpaceAgent(sp)
	title, action := "Merge "+ref+" into "+wt.Branch+" with "+name, "Start Merge"
	if rebase {
		title, action = "Rebase "+wt.Branch+" onto "+ref+" with "+name, "Start Rebase"
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title: title,
		Message: "bento fetches " + ref + ", then opens a new " + name + " tab in " + wt.Branch + " with this task. " +
			"When " + ref + " has nothing new, no tab opens. You can change the task in Settings › Worktrees.",
		Quote:  "The task " + name + " gets",
		Quoted: u.state.Settings.Freshness.AgentPromptFor(rebase, ref, wt.Branch),
		Action: action,
		Safe:   true,
		Cmd:    core.MergeWithAgent{WorktreeID: wt.ID, Rebase: rebase},
	})
}

func (u *UI) mergeAgentItem(sp core.Space, wt core.Worktree, ref, why string, rebase bool) (menus.MenuItem, bool) {
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return menus.MenuItem{}, false
	}
	word, _ := u.SpaceAgent(sp)
	id, label := "fresh-merge-agent", labelMergeAgent(word)
	if rebase {
		id, label = "fresh-rebase-agent", labelRebaseAgent(word)
	}
	item := menus.MenuItem{Id: id, Label: label + why, Disabled: why != "", Action: func() {
		u.mergeWithAgent(sp, wt, ref, rebase)
	}}
	if why == "" && !sandboxCommits(sp.Sandbox) {
		item.Disabled, item.Hint = true, "the sandbox can't commit"
	}
	return item, true
}

func sandboxCommits(sb core.Sandbox) bool {
	return !sb.On() || sb.Git == core.GitCommit
}

func (u *UI) freshMenuItems(sp core.Space, wt core.Worktree) []menus.MenuItem {
	if u.fresh == nil {
		return nil
	}
	f, _ := u.FreshnessOf(wt.ID)
	ref := f.Ref
	if ref == "" {
		ref = "origin/main"
	}
	busy := u.AgentWorking(wt.ID)
	why := ""
	if busy {
		why = " (agent is working)"
	}
	var sub []menus.MenuItem
	if f.IsBase {
		pull := menus.MenuItem{Id: "fresh-pull", Label: windowview.LabelPullBase + why, Hint: u.Hint(keymap.UpdatePull), Of: keymap.UpdatePull, Disabled: busy, Action: func() {
			u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdatePull})
		}}
		if diverged(f) {
			pull.Disabled, pull.Line = true, pullCantLine(f, wt.Branch)
			sub = append(sub, pull, menus.Separator())
			for _, rebase := range []bool{false, true} {
				if item, ok := u.mergeAgentItem(sp, wt, ref, why, rebase); ok {
					sub = append(sub, item)
				}
			}
		} else {
			sub = append(sub, pull)
		}
	} else {
		sub = append(sub,
			menus.MenuItem{Id: "fresh-rebase", Label: windowview.LabelRebase + why, Hint: u.Hint(keymap.UpdateRebase), Of: keymap.UpdateRebase, Disabled: busy, Action: func() {
				u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateRebase})
			}},
			menus.MenuItem{Id: "fresh-merge", Label: windowview.LabelMerge + why, Hint: u.Hint(keymap.UpdateMerge), Of: keymap.UpdateMerge, Disabled: busy, Action: func() {
				u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateMerge})
			}},
		)
		var agents []menus.MenuItem
		if ag, ok := u.WorktreeAgent(wt.ID); ok {
			agents = append(agents, menus.MenuItem{Id: "fresh-ask", Label: windowview.LabelAskRebase(ag.Name), Action: func() {
				u.AskRebase(ag, wt, ref)
			}})
		}
		if item, ok := u.mergeAgentItem(sp, wt, ref, why, false); ok {
			agents = append(agents, item)
		}
		if len(agents) > 0 {
			sub = append(append(sub, menus.Separator()), agents...)
		}
	}
	items := []menus.MenuItem{{Id: "fresh-update", Label: windowview.LabelUpdateFrom(ref), Sub: sub}}
	if !f.IsBase && wt.Branch != "" && wt.Branch != "HEAD" {
		items = append(items, menus.MenuItem{Id: "fresh-pull-branch", Label: "Pull origin/" + wt.Branch + why, Hint: u.Hint(keymap.PullBranch), Of: keymap.PullBranch, Disabled: busy, Action: func() {
			u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdatePullBranch})
		}})
	}
	return append(items,
		menus.MenuItem{Id: "fresh-fetch", Label: labelFetch(f), Hint: u.Hint(keymap.FetchMain), Of: keymap.FetchMain, Action: func() { u.sink.Push(core.FetchMain{SpaceID: sp.ID}) }})
}

func (u *UI) freshLines(f core.Freshness, now time.Time) []kit.TipLine {
	ref := f.Ref
	if ref == "" {
		ref = "origin/" + f.Base
	}
	var lines []kit.TipLine
	own := func() string {
		switch f.Ahead {
		case 0:
			return "no commits of its own"
		case 1:
			return "1 commit of its own"
		}
		return fmt.Sprintf("%d commits of its own", f.Ahead)
	}
	switch f.State() {
	case core.FreshMerged:
		if f.PR != nil {
			when := ""
			if !f.PR.MergedAt.IsZero() {
				when = " · " + f.PR.MergedAt.Local().Format("2 Jan")
			}
			by := ""
			if f.PR.By != "" {
				by = " by " + f.PR.By
			}
			lines = append(lines, kit.TipLine{Text: fmt.Sprintf("Merged via #%d%s%s", f.PR.Number, when, by), C: theme.PRMerged})
		} else {
			lines = append(lines, kit.TipLine{Text: "Merged into " + ref + " (its commits are in main)", C: theme.PRMerged})
		}
		lines = append(lines, kit.TipLine{Text: "Done here: the worktree can go.", C: theme.TextDim})
	case core.FreshBehind:
		head := fmt.Sprintf("%d behind %s · %s", f.Behind, ref, own())
		if f.IsBase {
			head = fmt.Sprintf("Local %s is %d behind %s", f.Base, f.Behind, ref)
		}
		lines = append(lines, kit.TipLine{Text: head, C: theme.Text})
		if !f.OldestMissing.IsZero() {
			lines = append(lines, kit.TipLine{Text: "The oldest commit it lacks is " + age(now, f.OldestMissing) + " old.", C: theme.TextDim})
		}
		if f.PR != nil && !f.PR.HeadMatches {
			lines = append(lines, kit.TipLine{Text: fmt.Sprintf("#%d was merged; commits came after it.", f.PR.Number), C: theme.TextDim})
		}
	case core.FreshNew:
		lines = append(lines, kit.TipLine{Text: "New branch: nothing committed on it yet", C: theme.Text})
	case core.FreshCurrent:
		lines = append(lines, kit.TipLine{Text: "Up to date with " + ref + " · " + own(), C: theme.Text})
		if f.IsBase {
			lines[0].Text = "Up to date with " + ref
		}
	default:
		lines = append(lines, kit.TipLine{Text: "Can't compare with main", C: theme.Text}, kit.TipLine{Text: f.Err, C: theme.TextDim})
	}
	switch {
	case f.FetchErr != "":
		lines = append(lines, kit.TipLine{Text: "Last fetch failed: " + uiview.FirstLineOf(f.FetchErr), C: theme.TextDim})
	case !f.FetchedAt.IsZero():
		lines = append(lines, kit.TipLine{Text: "Fetched " + uiview.Ago(now, f.FetchedAt), C: theme.TextDim})
	case u.state.Settings.Freshness.FetchOff:
		lines = append(lines, kit.TipLine{Text: "Background fetch is off", C: theme.TextDim})
	}
	return lines
}

func age(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Hour:
		return "under an hour"
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

func (u *UI) FreshCard(gtx layout.Context, sp core.Space, wt core.Worktree, f core.Freshness, links *windowview.FreshLinks) layout.Dimensions {
	id := sp.Name + "/" + wt.Branch
	if links.Rebase.Clicked(gtx) {
		u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateRebase})
	}
	if links.Merge.Clicked(gtx) {
		u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateMerge})
	}
	if links.Pull.Clicked(gtx) {
		u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdatePull})
	}
	if links.Fetch.Clicked(gtx) {
		u.sink.Push(core.FetchMain{SpaceID: sp.ID})
	}
	if links.Remove.Clicked(gtx) {
		u.RemoveWorktree(sp, wt)
	}
	ref := f.Ref
	if ref == "" {
		ref = "origin/main"
	}
	ag, hasAgent := u.WorktreeAgent(wt.ID)
	if links.Ask.Clicked(gtx) && hasAgent {
		u.AskRebase(ag, wt, ref)
	}
	if links.MergeAgent.Clicked(gtx) {
		u.mergeWithAgent(sp, wt, ref, false)
	}
	if links.RebaseAgent.Clicked(gtx) {
		u.mergeWithAgent(sp, wt, ref, true)
	}
	type act struct {
		c    *widget.Clickable
		id   string
		text string
	}
	var acts []act
	state := f.State()
	busy := u.AgentWorking(wt.ID)
	switch {
	case state == core.FreshMerged && len(sp.Worktrees) > 1:
		acts = append(acts, act{&links.Remove, "remove", "Remove Worktree"})
	case state == core.FreshBehind && diverged(f) && !busy:
		for _, rebase := range []bool{false, true} {
			if item, ok := u.mergeAgentItem(sp, wt, ref, "", rebase); ok && !item.Disabled {
				c, id := &links.MergeAgent, "merge-agent"
				if rebase {
					c, id = &links.RebaseAgent, "rebase-agent"
				}
				acts = append(acts, act{c, id, item.Label})
			}
		}
	case state == core.FreshBehind && f.IsBase && !busy:
		acts = append(acts, act{&links.Pull, "pull", windowview.LabelPullBase})
	case state == core.FreshBehind && !busy:
		acts = append(acts, act{&links.Rebase, "rebase", windowview.LabelRebase}, act{&links.Merge, "merge", windowview.LabelMerge})
		if hasAgent {
			acts = append(acts, act{&links.Ask, "ask", windowview.LabelAskRebase(ag.Name)})
		}
		if item, ok := u.mergeAgentItem(sp, wt, ref, "", false); ok && !item.Disabled {
			acts = append(acts, act{&links.MergeAgent, "merge-agent", item.Label})
		}
	case state == core.FreshBehind && hasAgent:
		acts = append(acts, act{&links.Ask, "ask", windowview.LabelAskRebase(ag.Name)})
	}
	acts = append(acts, act{&links.Fetch, "fetch", labelFetch(f)})
	lines := u.freshLines(f, u.now)
	if busy && state == core.FreshBehind {
		lines = append(lines, kit.TipLine{Text: "Rebase and merge wait until the agent is done.", C: theme.TextDim})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.TooltipLines(gtx, lines) }),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			links := make([]layout.Widget, 0, len(acts))
			for _, a := range acts {
				links = append(links, func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, a.c, "fresh-"+a.id+":"+id, a.text)
				})
			}
			return uiview.FlowRow(gtx, 12, theme.PadSmall, links...)
		}),
	)
}

func (u *UI) ConfirmRemoveMerged(sp core.Space) {
	var merged []uiview.Selected
	for _, wt := range sp.Worktrees {
		if f, ok := u.FreshnessOf(wt.ID); ok && f.State() == core.FreshMerged && !f.IsBase && !wt.Removing {
			merged = append(merged, uiview.Selected{Sp: sp, Wt: wt})
		}
	}
	u.ConfirmRemoveWorktrees("Remove Merged Worktrees", merged)
}

func (u *UI) FetchFailed(sp core.Space) string {
	for _, wt := range sp.Worktrees {
		if f, ok := u.FreshnessOf(wt.ID); ok && f.FetchErr != "" {
			return f.FetchErr
		}
	}
	return ""
}
