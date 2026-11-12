package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type FreshnessSource interface {
	Freshness(wt core.ID) (core.Freshness, bool)
}

func (u *UI) SetFreshnessSource(s FreshnessSource) { u.fresh = s }

type freshLinks struct {
	rebase, merge, pull, ask, mergeAgent, remove, fetch widget.Clickable
}

type freshHint struct {
	ok, settings widget.Clickable
	drawn        bool
}

func (u *UI) freshnessOf(wt core.ID) (core.Freshness, bool) {
	if u.fresh == nil {
		return core.Freshness{}, false
	}
	return u.fresh.Freshness(wt)
}

func (u *UI) mergedShown(wt core.ID) bool {
	f, ok := u.freshnessOf(wt)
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

func (u *UI) freshBadge(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions {
	f, ok := u.freshnessOf(wt.ID)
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
		return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.area("fresh:merged:"+id, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.pr, 12, theme.PRMerged)
			})}
			if f.PR != nil && !u.state.Settings.Freshness.PRSlim {
				children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("#%d", f.PR.Number)).Layout))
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
	dims := layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.area("fresh:behind:"+id, u.label(theme.FontUI, theme.TextSizeNote, colour, text).Layout))
	if f.State() == core.FreshBehind {
		u.layoutFreshHint(gtx, dims.Size, f)
	}
	return dims
}

func (u *UI) layoutFreshHint(gtx layout.Context, anchor image.Point, f core.Freshness) {
	h := &u.freshHint
	if u.state.Settings.Freshness.HintDone || h.drawn || u.dirtyHint.drawn || u.modal() != "" {
		return
	}
	h.drawn = true
	if h.ok.Clicked(gtx) {
		u.sink.Push(core.DismissFreshnessHint{})
		return
	}
	if h.settings.Clicked(gtx) {
		u.sink.Push(core.DismissFreshnessHint{})
		u.openSettingsOn(pageWorktrees, "fresh")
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
			l := u.label(theme.FontUI, theme.TextSizeSmall, c, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	u.tooltipBox(gtx, "fresh:hint", anchor, tipRight, 300, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			wrapped(head, theme.Text),
			vspace(3),
			wrapped("Hover the row for details; right-click › Update from origin/main to catch up. Merged worktrees go faint.", theme.TextDim),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, &h.ok, "fresh-hint:ok", "Got it") }),
					hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &h.settings, "fresh-hint:settings", "Settings…")
					}),
				)
			}),
		)
	})
}

func (u *UI) spaceRollup(sp core.Space) string {
	text, _ := u.spaceRollupWords(sp)
	return text
}

func (u *UI) spaceRollupWords(sp core.Space) (string, string) {
	merged, behind := 0, 0
	for _, wt := range sp.Worktrees {
		f, ok := u.freshnessOf(wt.ID)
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
		sentence = plural(merged, "worktree is", "worktrees are") + " merged"
	}
	if behind > 0 {
		furthest := "the furthest behind is " + plural(behind, "commit", "commits") + " behind its base"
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

func (u *UI) agentWorking(wt core.ID) bool {
	return u.state.WorktreeStatus(wt) == core.Working
}

func (u *UI) worktreeAgent(wt core.ID) (core.Agent, bool) {
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt {
			return ag, true
		}
	}
	return core.Agent{}, false
}

func rebasePrompt(ref string) string {
	return "Rebase this branch onto " + ref + " (run `git fetch` first if needed), resolve any conflicts, run the tests, and tell me what changed."
}

const (
	labelRebase   = "Rebase"
	labelMerge    = "Merge"
	labelPullBase = "Pull (fast-forward only)"
)

func labelUpdateFrom(ref string) string   { return "Update from " + ref }
func labelAskRebase(agent string) string  { return "Ask " + agent + " to Rebase…" }
func labelMergeAgent(agent string) string { return "Merge with " + agent + "…" }
func labelFetch(f core.Freshness) string  { return "Fetch " + fetchedRef(f) }

func fetchedRef(f core.Freshness) string {
	if f.Base == "" {
		return "origin/main"
	}
	if strings.Contains(f.Base, "/") {
		return f.Base
	}
	return "origin/" + f.Base
}

func (u *UI) askRebase(ag core.Agent, wt core.Worktree, ref string) {
	text := rebasePrompt(ref)
	u.openConfirm(confirmSpec{
		title:   labelAskRebase(ag.Name),
		message: "bento types this into " + ag.Name + "'s tab in " + wt.Branch + ".",
		quote:   "The task " + ag.Name + " gets",
		quoted:  text,
		action:  "Send",
		safe:    true,
		cmd:     core.QueuePrompt{AgentID: ag.ID, Text: text, At: u.now},
	})
}

func (u *UI) mergeWithAgent(sp core.Space, wt core.Worktree, ref string) {
	name, _ := u.spaceAgent(sp)
	u.openConfirm(confirmSpec{
		title: "Merge " + ref + " into " + wt.Branch + " with " + name,
		message: "bento fetches " + ref + ", then opens a new " + name + " tab in " + wt.Branch + " with this task. " +
			"When " + ref + " has nothing new, no tab opens. You can change the task in Settings › Worktrees.",
		quote:  "The task " + name + " gets",
		quoted: u.state.Settings.Freshness.MergeAgentPromptFor(ref, wt.Branch),
		action: "Start Merge",
		safe:   true,
		cmd:    core.MergeWithAgent{WorktreeID: wt.ID},
	})
}

func (u *UI) mergeAgentItem(sp core.Space, wt core.Worktree, ref, why string) (menuItem, bool) {
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return menuItem{}, false
	}
	word, _ := u.spaceAgent(sp)
	item := menuItem{id: "fresh-merge-agent", label: labelMergeAgent(word) + why, disabled: why != "", action: func() {
		u.mergeWithAgent(sp, wt, ref)
	}}
	if why == "" && !sandboxCommits(sp.Sandbox) {
		item.disabled, item.hint = true, "the sandbox can't commit"
	}
	return item, true
}

func sandboxCommits(sb core.Sandbox) bool {
	return !sb.On() || sb.Git == core.GitCommit
}

func (u *UI) freshMenuItems(sp core.Space, wt core.Worktree) []menuItem {
	if u.fresh == nil {
		return nil
	}
	f, _ := u.freshnessOf(wt.ID)
	ref := f.Ref
	if ref == "" {
		ref = "origin/main"
	}
	busy := u.agentWorking(wt.ID)
	why := ""
	if busy {
		why = " (agent is working)"
	}
	var sub []menuItem
	if f.IsBase {
		sub = append(sub, menuItem{id: "fresh-pull", label: labelPullBase + why, disabled: busy, action: func() {
			u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdatePull})
		}})
	} else {
		sub = append(sub,
			menuItem{id: "fresh-rebase", label: labelRebase + why, disabled: busy, action: func() {
				u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateRebase})
			}},
			menuItem{id: "fresh-merge", label: labelMerge + why, disabled: busy, action: func() {
				u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateMerge})
			}},
		)
		var agents []menuItem
		if ag, ok := u.worktreeAgent(wt.ID); ok {
			agents = append(agents, menuItem{id: "fresh-ask", label: labelAskRebase(ag.Name), action: func() {
				u.askRebase(ag, wt, ref)
			}})
		}
		if item, ok := u.mergeAgentItem(sp, wt, ref, why); ok {
			agents = append(agents, item)
		}
		if len(agents) > 0 {
			sub = append(append(sub, separator()), agents...)
		}
	}
	items := []menuItem{{id: "fresh-update", label: labelUpdateFrom(ref), sub: sub}}
	if !f.IsBase && wt.Branch != "" && wt.Branch != "HEAD" {
		items = append(items, menuItem{id: "fresh-pull-branch", label: "Pull origin/" + wt.Branch + why, disabled: busy, action: func() {
			u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdatePullBranch})
		}})
	}
	return append(items,
		menuItem{id: "fresh-fetch", label: labelFetch(f), action: func() { u.sink.Push(core.FetchMain{SpaceID: sp.ID}) }})
}

type tipLine = struct {
	text string
	c    color.NRGBA
}

func (u *UI) freshLines(f core.Freshness, now time.Time) []tipLine {
	ref := f.Ref
	if ref == "" {
		ref = "origin/" + f.Base
	}
	var lines []tipLine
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
			lines = append(lines, tipLine{fmt.Sprintf("Merged via #%d%s%s", f.PR.Number, when, by), theme.PRMerged})
		} else {
			lines = append(lines, tipLine{"Merged into " + ref + " (its commits are in main)", theme.PRMerged})
		}
		lines = append(lines, tipLine{"Done here: the worktree can go.", theme.TextDim})
	case core.FreshBehind:
		head := fmt.Sprintf("%d behind %s · %s", f.Behind, ref, own())
		if f.IsBase {
			head = fmt.Sprintf("Local %s is %d behind %s", f.Base, f.Behind, ref)
		}
		lines = append(lines, tipLine{head, theme.Text})
		if !f.OldestMissing.IsZero() {
			lines = append(lines, tipLine{"The oldest commit it lacks is " + age(now, f.OldestMissing) + " old.", theme.TextDim})
		}
		if f.PR != nil && !f.PR.HeadMatches {
			lines = append(lines, tipLine{fmt.Sprintf("#%d was merged; commits came after it.", f.PR.Number), theme.TextDim})
		}
	case core.FreshNew:
		lines = append(lines, tipLine{"New branch: nothing committed on it yet", theme.Text})
	case core.FreshCurrent:
		lines = append(lines, tipLine{"Up to date with " + ref + " · " + own(), theme.Text})
		if f.IsBase {
			lines[0].text = "Up to date with " + ref
		}
	default:
		lines = append(lines, tipLine{"Can't compare with main", theme.Text}, tipLine{f.Err, theme.TextDim})
	}
	switch {
	case f.FetchErr != "":
		lines = append(lines, tipLine{"Last fetch failed: " + firstLineOf(f.FetchErr), theme.TextDim})
	case !f.FetchedAt.IsZero():
		lines = append(lines, tipLine{"Fetched " + ago(now, f.FetchedAt), theme.TextDim})
	case u.state.Settings.Freshness.FetchOff:
		lines = append(lines, tipLine{"Background fetch is off", theme.TextDim})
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

func (u *UI) freshCard(gtx layout.Context, sp core.Space, wt core.Worktree, f core.Freshness, links *freshLinks) layout.Dimensions {
	id := sp.Name + "/" + wt.Branch
	if links.rebase.Clicked(gtx) {
		u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateRebase})
	}
	if links.merge.Clicked(gtx) {
		u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateMerge})
	}
	if links.pull.Clicked(gtx) {
		u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdatePull})
	}
	if links.fetch.Clicked(gtx) {
		u.sink.Push(core.FetchMain{SpaceID: sp.ID})
	}
	if links.remove.Clicked(gtx) {
		u.removeWorktree(sp, wt)
	}
	ref := f.Ref
	if ref == "" {
		ref = "origin/main"
	}
	ag, hasAgent := u.worktreeAgent(wt.ID)
	if links.ask.Clicked(gtx) && hasAgent {
		u.askRebase(ag, wt, ref)
	}
	if links.mergeAgent.Clicked(gtx) {
		u.mergeWithAgent(sp, wt, ref)
	}
	type act struct {
		c    *widget.Clickable
		id   string
		text string
	}
	var acts []act
	state := f.State()
	busy := u.agentWorking(wt.ID)
	switch {
	case state == core.FreshMerged && len(sp.Worktrees) > 1:
		acts = append(acts, act{&links.remove, "remove", "Remove Worktree"})
	case state == core.FreshBehind && f.IsBase && !busy:
		acts = append(acts, act{&links.pull, "pull", labelPullBase})
	case state == core.FreshBehind && !busy:
		acts = append(acts, act{&links.rebase, "rebase", labelRebase}, act{&links.merge, "merge", labelMerge})
		if hasAgent {
			acts = append(acts, act{&links.ask, "ask", labelAskRebase(ag.Name)})
		}
		if item, ok := u.mergeAgentItem(sp, wt, ref, ""); ok && !item.disabled {
			acts = append(acts, act{&links.mergeAgent, "merge-agent", item.label})
		}
	case state == core.FreshBehind && hasAgent:
		acts = append(acts, act{&links.ask, "ask", labelAskRebase(ag.Name)})
	}
	acts = append(acts, act{&links.fetch, "fetch", labelFetch(f)})
	lines := u.freshLines(f, u.now)
	if busy && state == core.FreshBehind {
		lines = append(lines, tipLine{"Rebase and merge wait until the agent is done.", theme.TextDim})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tooltipLines(gtx, lines) }),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			links := make([]layout.Widget, 0, len(acts))
			for _, a := range acts {
				links = append(links, func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, a.c, "fresh-"+a.id+":"+id, a.text)
				})
			}
			return flowRow(gtx, 12, theme.PadSmall, links...)
		}),
	)
}

func flowRow(gtx layout.Context, gapX, gapY unit.Dp, ws ...layout.Widget) layout.Dimensions {
	maxW, gx, gy := gtx.Constraints.Max.X, gtx.Dp(gapX), gtx.Dp(gapY)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	x, y, rowH, width := 0, 0, 0, 0
	for _, w := range ws {
		m := op.Record(gtx.Ops)
		d := w(cgtx)
		call := m.Stop()
		if x > 0 && x+d.Size.X > maxW {
			x, y, rowH = 0, y+rowH+gy, 0
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		rowH, width = max(rowH, d.Size.Y), max(width, x+d.Size.X)
		x += d.Size.X + gx
	}
	return layout.Dimensions{Size: image.Pt(width, y+rowH)}
}

func (u *UI) confirmRemoveMerged(sp core.Space) {
	var merged []selected
	for _, wt := range sp.Worktrees {
		if f, ok := u.freshnessOf(wt.ID); ok && f.State() == core.FreshMerged && !f.IsBase && !wt.Removing {
			merged = append(merged, selected{sp: sp, wt: wt})
		}
	}
	u.confirmRemoveWorktrees("Remove Merged Worktrees", merged)
}

func (u *UI) fetchFailed(sp core.Space) string {
	for _, wt := range sp.Worktrees {
		if f, ok := u.freshnessOf(wt.ID); ok && f.FetchErr != "" {
			return f.FetchErr
		}
	}
	return ""
}
