package ui

import (
	"cmp"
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
	if prefs.ShowsAhead() && f.Ahead > 0 {
		return "↑↓"
	}
	return "↓"
}

func (u *UI) FreshBadge(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions {
	if _, down := u.state.RowNotReached(wt); down {
		return layout.Dimensions{}
	}
	f, ok := u.FreshnessOf(wt.ID)
	if !ok {
		return layout.Dimensions{}
	}
	if f.State() == core.FreshUnknown && u.onRemEnvRow(wt) {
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
				return kit.SmallIconColour(gtx, u.icons.Pr, 12, u.MarkInk(theme.PRMerged))
			})}
			if f.PR != nil && u.state.Settings.Freshness.ShowsPRNumbers() {
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, u.MarkInk(theme.TextDim), fmt.Sprintf("#%d", f.PR.Number)).Layout))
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
	dims := layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area("fresh:behind:"+id, u.Label(theme.FontUI, theme.TextSizeNote, u.MarkInk(colour), text).Layout))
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
	if _, up := u.shipCardInFront(); up {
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
	head := fmt.Sprintf("↓: %s has %d commits this branch doesn't have.", ref, f.Behind)
	if f.IsBase {
		head = fmt.Sprintf("↓: local %s is %d commits behind %s.", f.Base, f.Behind, ref)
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
			wrapped("Hover a row for details; right-click › "+windowview.LabelUpdateFrom(core.UpdateRef(f))+" to catch up. Merged worktrees dim.", theme.TextDim),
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

func (u *UI) SpaceRollupOf(sp core.Space) windowview.SpaceRollup {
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
	var r windowview.SpaceRollup
	if merged > 0 && u.state.Settings.Freshness.Merged != core.MergedLeave {
		r.Merged = true
		r.Sentence = kit.Plural(merged, "worktree is", "worktrees are") + " merged"
	}
	if behind > 0 {
		r.Behind = true
		furthest := "the furthest behind is " + kit.Plural(behind, "commit", "commits") + " behind its base"
		if r.Merged {
			r.Sentence += "; " + furthest
		} else {
			r.Sentence = "The f" + furthest[len("the f"):]
		}
	}
	return r
}

func (u *UI) SpaceRollupMarks(gtx layout.Context, name string, r windowview.SpaceRollup) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !r.Merged {
				return layout.Dimensions{}
			}
			return kit.LabelBox(gtx, "fresh:rollup-merged:"+name, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.icons.Pr, 12, theme.PRMerged)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !r.Behind {
				return layout.Dimensions{}
			}
			in := layout.Inset{}
			if r.Merged {
				in.Left = theme.PadSmall
			}
			return in.Layout(gtx, kit.LabelledBox("fresh:rollup-behind:"+name, u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, theme.TextDim), "↓").Layout))
		}),
	)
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

func labelFetch(f core.Freshness) string { return "Fetch " + fetchedRef(f) }

func fetchedRef(f core.Freshness) string {
	if f.Base == "" {
		return "origin/main"
	}
	if strings.Contains(f.Base, "/") {
		return f.Base
	}
	return "origin/" + f.Base
}

func fixConflictsTitle(agent string) string { return "Fix conflicts with " + agent }

func fixConflictsCant(sp core.Space) string {
	if windowview.SandboxCommits(sp.Sandbox) {
		return ""
	}
	return "The sandbox of " + sp.Name + " can't commit: an agent there couldn't finish it"
}

func (u *UI) fixConflictsSheet(sp core.Space, wt core.Worktree, ref string, rebase bool, pin string) {
	if pin != "" {
		ref = pin
	}
	section := "merge-agent"
	if rebase {
		section = "rebase-agent"
	}
	spec := uiview.ConfirmSpec{
		Quoted: u.state.MergeAgentTask(wt.ID, "", rebase, ref, wt.Branch),
		Cmd:    core.MergeWithAgent{WorktreeID: wt.ID, Rebase: rebase, Ref: pin},
		Link:   "Change the Task…",
		LinkDo: func() { u.OpenSettingsOn(uiview.PageWorktrees, section) },
	}
	task := u.state.Settings.Freshness.AgentTaskFor(rebase, ref, wt.Branch, false)
	u.OpenConfirm(u.fixConflictsSpec(sp, wt, spec, func(ag core.Agent) (core.Command, string) {
		return core.MergeWithAgent{WorktreeID: wt.ID, Rebase: rebase, Ref: pin, To: ag.ID}, task
	}))
}

func (u *UI) askFixConflicts(n core.Notice, ask core.AskFixConflicts) {
	sp, wt, ok := u.spaceWorktree(ask.WorktreeID)
	if !ok {
		return
	}
	u.OpenConfirm(u.fixConflictsSpec(sp, wt, uiview.ConfirmSpec{
		Quoted: ask.Task,
		Cmd:    core.FixConflictsWithAgent{WorktreeID: wt.ID, Task: ask.Task},
		Also:   []core.Command{core.DismissNotice{ID: n.ID}},
	}, func(ag core.Agent) (core.Command, string) {
		return core.QueuePrompt{AgentID: ag.ID, Text: ask.Task, At: u.Now(), Bentos: true}, ask.Task
	}))
}

func (u *UI) spaceWorktree(id core.ID) (core.Space, core.Worktree, bool) {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.ID == id {
				return sp, wt, true
			}
		}
	}
	return core.Space{}, core.Worktree{}, false
}

func (u *UI) fixConflictsSpec(sp core.Space, wt core.Worktree, spec uiview.ConfirmSpec, sendTo func(core.Agent) (core.Command, string)) uiview.ConfirmSpec {
	word, _ := u.SpaceAgent(sp)
	branch := cmp.Or(wt.Branch, wt.DisplayName())
	spec.Title, spec.Quote, spec.Action, spec.Safe = fixConflictsTitle(word), "The task "+word+" gets", "Start", true
	spec.Message = "A new " + word + " tab in " + branch + " gets this task."
	if agents := u.fixConflictsAgents(wt); len(agents) > 0 {
		spec.Message = "Who gets this task?"
		spec.Choices = append(spec.Choices, uiview.ConfirmChoice{Id: "new", Name: "A new " + word + " tab in " + branch,
			What: "Two agents change the same files.", Warn: true, Action: "Start", Cmd: spec.Cmd, Quoted: spec.Quoted})
		for _, ag := range agents {
			w, _ := u.state.NamedAgent(ag.ID)
			name := w.Name
			if w.Title != "" && w.Title != w.Name {
				name += " · " + w.Title
			}
			what := "In " + branch + " already."
			switch {
			case u.state.AgentStatus(&ag) == core.Working:
				what = "In " + branch + " already, working now: it gets the task when its turn ends."
			case ag.Asleep:
				what = "In " + branch + " already, asleep: sending wakes it."
			}
			cmd, task := sendTo(ag)
			spec.Choices = append(spec.Choices, uiview.ConfirmChoice{Id: string(ag.ID), Name: name, What: what, Action: "Send to " + w.Name, Cmd: cmd, Quoted: task})
		}
	}
	if why := fixConflictsCant(sp); why != "" {
		spec.Count, spec.None = func(int) string { return "" }, why
	}
	return spec
}

func (u *UI) fixConflictsAgents(wt core.Worktree) []core.Agent {
	first := u.TargetFor(wt, "").Agent
	if first == "" {
		first = u.state.NewestSendTarget(wt.ID, u.AgentExited).Agent
	}
	var agents []core.Agent
	for _, ag := range u.state.Agents {
		if ag.WorktreeID != wt.ID || u.AgentExited(ag) {
			continue
		}
		if ag.ID == first {
			agents = append([]core.Agent{ag}, agents...)
			continue
		}
		agents = append(agents, ag)
	}
	return agents
}

func (u *UI) updateItem(sp core.Space, wt core.Worktree) menus.MenuItem {
	r := u.UpdateRow(sp, wt)
	item := menus.MenuItem{Id: "fresh-update", Label: r.Label, Line: r.Line, Disabled: r.Greyed, Hint: u.Hint(keymap.Update), Of: keymap.Update}
	switch r.Act {
	case core.UpdateActNone:
		return item
	case core.UpdateActAgent:
		if why := u.fixConflictsRowCant(sp, wt); why != "" {
			item.Disabled, item.Line = true, fmt.Sprintf("conflicts in %s · %s", kit.Plural(len(r.Files), "file", "files"), why)
			return item
		}
		item.Action = func() { u.fixConflictsSheet(sp, wt, r.Ref, r.Rebase, "") }
	default:
		item.Action = func() { u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateAuto}) }
	}
	if r.Working != "" {
		item.Caution = true
		item.LineRuns = []menus.LineRun{{Id: "menu-working:fresh-update", Text: r.Working, Caution: true}}
	}
	return item
}

func (u *UI) fixConflictsRowCant(sp core.Space, wt core.Worktree) string {
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return "no branch checked out"
	}
	if !windowview.SandboxCommits(sp.Sandbox) {
		return "the sandbox can't commit"
	}
	return ""
}

func (u *UI) freshMenuItems(sp core.Space, wt core.Worktree) []menus.MenuItem {
	if u.fresh == nil {
		return nil
	}
	f, _ := u.FreshnessOf(wt.ID)
	items := []menus.MenuItem{u.updateItem(sp, wt)}
	if !f.IsBase && wt.Branch != "" && wt.Branch != "HEAD" {
		pull := menus.MenuItem{Id: "fresh-pull-branch", Label: "Pull origin/" + wt.Branch, Hint: u.Hint(keymap.PullBranch), Of: keymap.PullBranch, Action: func() {
			u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdatePullBranch})
		}}
		u.workingLine(&pull, wt.ID)
		items = append(items, pull)
		items = append(items, u.mergeIntoBaseItem(sp, wt, f))
	}
	items = append(items,
		menus.MenuItem{Id: "fresh-fetch", Label: labelFetch(f), Hint: u.Hint(keymap.FetchMain), Of: keymap.FetchMain, Action: func() { u.sink.Push(core.FetchMain{SpaceID: sp.ID}) }})
	return items
}

func (u *UI) workingLine(item *menus.MenuItem, wt core.ID) {
	if item.Disabled {
		return
	}
	if w, ok := u.state.WorkingIn(wt, ""); ok {
		item.Line, item.Caution = w.Here(), true
	}
}

func (u *UI) mergeIntoBaseItem(sp core.Space, wt core.Worktree, f core.Freshness) menus.MenuItem {
	base := cmp.Or(f.Base, "main")
	item := menus.MenuItem{Id: "fresh-ff-base", Label: "Merge into " + base, Hint: u.Hint(keymap.MergeIntoBase), Of: keymap.MergeIntoBase, Action: func() {
		u.sink.Push(core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateMergeIntoBase})
	}}
	checkout, why, found := u.state.BaseCheckoutFor(sp, wt, base)
	switch {
	case !f.Known || f.Base == "":
		item.Disabled, item.Line = true, "bento is still reading how "+wt.Branch+" stands"
	case why != "":
		item.Disabled, item.Line = true, why
	case !found:
		item.Disabled, item.Line = true, base+" isn't checked out in "+sp.Name
	case f.Landing != nil && f.Landing.Arrive == 0:
		item.Disabled, item.Line = true, base+" has every commit of "+wt.Branch+" already"
	default:
		if w, ok := u.state.WorkingIn(checkout.ID, ""); ok {
			item.Line, item.Caution = w.In(base, 0), true
		}
	}
	return item
}

func WorkingCardLine(w core.WorkingAgent) string {
	return w.Name + " is working here: an update changes files under it."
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
			lines = append(lines, kit.TipLine{Text: "The oldest missing commit is " + age(now, f.OldestMissing) + " old.", C: theme.TextDim})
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
		lines = append(lines, kit.TipLine{Text: f.FetchErr, C: theme.TextDim, Wrap: true})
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
	update := u.updateItem(sp, wt)
	if (links.Update.Clicked(gtx) || links.FixConflicts.Clicked(gtx)) && !update.Disabled && update.Action != nil {
		update.Action()
	}
	var land menus.MenuItem
	if !f.IsBase && wt.Branch != "" && wt.Branch != "HEAD" {
		land = u.mergeIntoBaseItem(sp, wt, f)
	}
	if links.Merge.Clicked(gtx) && !land.Disabled && land.Action != nil {
		land.Action()
	}
	if links.Fetch.Clicked(gtx) {
		u.sink.Push(core.FetchMain{SpaceID: sp.ID})
	}
	if links.Remove.Clicked(gtx) {
		u.RemoveWorktree(sp, wt)
	}
	type act struct {
		c    *widget.Clickable
		id   string
		text string
	}
	var acts []act
	state := f.State()
	switch {
	case state == core.FreshMerged && len(sp.Worktrees) > 1:
		acts = append(acts, act{&links.Remove, "remove", "Remove Worktree"})
	case update.Disabled:
	case u.UpdateRow(sp, wt).Act == core.UpdateActAgent:
		word, _ := u.SpaceAgent(sp)
		acts = append(acts, act{&links.FixConflicts, "fix-conflicts", "Fix Conflicts with " + word + "…"})
	default:
		acts = append(acts, act{&links.Update, "update", "Update"})
	}
	if state != core.FreshMerged && land.Action != nil && !land.Disabled && f.Landing != nil && f.Landing.Arrive > 0 {
		acts = append(acts, act{&links.Merge, "merge", land.Label})
	}
	acts = append(acts, act{&links.Fetch, "fetch", labelFetch(f)})
	lines := u.freshLines(f, u.now)
	if w, ok := u.state.WorkingIn(wt.ID, ""); ok && state == core.FreshBehind {
		lines = append(lines, kit.TipLine{Text: WorkingCardLine(w), C: theme.TextDim})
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

func (u *UI) FetchFailed(sp *core.Space) (line, whole string) {
	for i := range sp.Worktrees {
		if f, ok := u.FreshnessOf(sp.Worktrees[i].ID); ok && f.FetchLine != "" {
			return f.FetchLine, f.FetchErr
		}
	}
	return "", ""
}
