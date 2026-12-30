package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type moveSheet struct {
	pane, remEnv           core.ID
	worktree               core.ID
	whole                  bool
	ready                  bool
	ignored                movedIgnored
	thereReading           bool
	folder                 string
	typed                  string
	model                  string
	selected               []core.ID
	many                   *moveMany
	ignoredMode            core.IgnoredMode
	modeSet                bool
	asideSet, asideTouched bool
	reads                  string
	unsaved                string
	open                   map[string]bool
}

func readsDrawn(f core.MoveFacts) string {
	var b strings.Builder
	for _, r := range f.Reads {
		b.WriteString(string(r.Of))
		if r.Done {
			b.WriteString("+")
		}
		b.WriteString(" ")
	}
	b.WriteString(strconv.FormatBool(f.Ready))
	return b.String()
}

func (u *UI) moveReadWait(id, remEnv core.ID, of core.MoveReadOf) func() core.StepWait {
	return func() core.StepWait {
		r, ok := u.moveFacts(id, remEnv).ReadOf(of)
		if !ok || r.Done {
			return core.StepWait{}
		}
		return r.Wait
	}
}

func readingWhat(f core.MoveFacts, of core.MoveReadOf, def string) string {
	if r, ok := f.ReadOf(of); ok && r.What != "" {
		return r.What
	}
	return def
}

func (u *UI) toggleMoveOpen(id string) {
	d := u.dialog
	if d == nil || d.kind != uiview.DialogConfirm || d.moving == nil {
		return
	}
	open := map[string]bool{}
	for k, v := range d.moving.open {
		open[k] = v
	}
	open[id] = !open[id]
	d.moving.open = open
	kept := ticksByID(d.confirm.Rows, d.ticks)
	var spec uiview.ConfirmSpec
	var ms moveSheet
	if d.moving.many != nil {
		spec, ms = u.moveManySpec(*d.moving)
	} else {
		spec, ms = u.moveSpec(*d.moving)
	}
	d.confirm, d.moving = spec, &ms
	d.confirmTicks(spec)
	d.keepTicks(spec.Rows, kept)
}

func foldLink(open bool) string {
	if open {
		return "Hide Commits"
	}
	return "Show Commits"
}

func (u *UI) moveFacts(pane, to core.ID) core.MoveFacts {
	if u.remEnvSrc == nil {
		return core.MoveFacts{}
	}
	return u.remEnvSrc.MoveFacts(pane, to)
}

func (u *UI) OpenMoveSheet(pane, remEnv core.ID) {
	u.openMoveSheet(moveSheet{pane: pane, remEnv: remEnv})
}

func (u *UI) openMoveSheet(ms moveSheet) {
	spec, ms := u.moveSpec(ms)
	ms.asideSet, _ = asideOf(spec.Rows, nil, false)
	u.OpenConfirm(spec)
	u.dialog.moving = &ms
}

func (u *UI) refreshMoveSheet(d *dialogState) {
	if d.kind != uiview.DialogConfirm || d.moving == nil {
		return
	}
	if d.moving.many != nil {
		u.refreshMoveMany(d)
		return
	}
	d.noteAsideTouch()
	f := u.moveFacts(d.moving.factsOf(), d.moving.remEnv)
	_, words := u.sheetFolder(*d.moving, f)
	typed := u.moveTypedDrawn(*d.moving)
	if words == d.moving.folder && typed == d.moving.typed && u.moveModelDrawn(d.moving.pane, d.moving.remEnv) == d.moving.model && readsDrawn(f) == d.moving.reads && strings.Join(f.Unsaved, "\n") == d.moving.unsaved && d.moving.ready == !f.ReadRuns(core.MoveReadFiles) && d.moving.thereReading == f.ThereReading {
		return
	}
	was := d.moving.ready
	kept := ticksByID(d.confirm.Rows, d.ticks)
	spec, ms := u.moveSpec(*d.moving)
	d.confirm, d.moving = spec, &ms
	if !was {
		d.ticks = nil
	}
	d.confirmTicks(spec)
	if was {
		d.keepTicks(spec.Rows, kept)
	} else {
		d.moving.asideSet, _ = asideOf(spec.Rows, nil, false)
	}
}

func (u *UI) moveSheetWorktree(ms moveSheet) core.ID {
	if ms.pane == "" {
		return ms.worktree
	}
	_, own, _, _ := u.state.Pane(ms.pane)
	return own.ID
}

func (u *UI) moveTypedDrawn(ms moveSheet) string {
	wt := u.moveSheetWorktree(ms)
	return u.state.MoveTypedInTurn(wt, ms.remEnv) + "|" + u.state.MoveCarriedInTurn(wt, ms.remEnv) + "|" + u.moveProgramsDrawn(wt, ms.remEnv)
}

func (u *UI) sheetFolder(ms moveSheet, f core.MoveFacts) (folderLook, string) {
	sp, wt, _, ok := u.state.Pane(ms.pane)
	if ms.pane == "" {
		sp, _ = u.state.SpaceOfWorktree(ms.worktree)
		wt, ok = u.state.Worktree(ms.worktree)
	}
	if !ok {
		return folderNone, ""
	}
	return u.thereFolder(sp.ID, ms.remEnv, wt.Branch, u.state.PlaceName(ms.remEnv), f)
}

func (ms moveSheet) factsOf() core.ID {
	if ms.pane == "" {
		return ms.worktree
	}
	return ms.pane
}

func (u *UI) moveBusy(pane core.ID) []core.Agent {
	var out []core.Agent
	for _, p := range append([]core.ID{pane}, u.state.MoveAlong(pane)...) {
		if ag, ok := u.state.AgentForPane(p); ok && ag.InTurn() && u.state.MoveAsks(p) == core.WaitNone {
			out = append(out, ag)
		}
	}
	return out
}

func MoveNowNames(names []string) string {
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + " and " + strconv.Itoa(len(names)-3) + " more"
	}
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (u *UI) moveMessage(pane core.ID, name, from, to, wt string, busy []core.Agent) string {
	_, _, p, _ := u.state.Pane(pane)
	along := u.state.MoveAlong(pane)
	switch {
	case len(busy) > 1:
		var names []string
		for _, ag := range busy {
			names = append(names, agentName(ag))
		}
		return "The move waits for the turns of " + MoveNowNames(names) + " to end. They continue on " + to + " in " + wt + ", each with its conversation."
	case len(busy) == 0 && len(along) == 0 && u.state.MoveAsks(pane) != core.WaitNone:
		return core.MoveAskedLine(u.state.MoveAsks(pane), name, to)
	case len(busy) == 1:
		return agentName(busy[0]) + " is working. The move waits for this turn to end, then it continues on " + to + " with this conversation and its worktree, " + wt + "."
	case len(along) > 0:
		return "The " + strconv.Itoa(len(along)+1) + " agents in " + wt + " stop on " + from + " and continue on " + to + " in it, each with its conversation."
	case !p.HasConversation() && (p.StartUnderway() || p.Starting.Active()):
		return name + "'s start on " + from + " stops, and it starts on " + to + " in its worktree, " + wt + "."
	case !p.HasConversation():
		return name + " stops on " + from + " and starts on " + to + " in its worktree, " + wt + "."
	}
	return name + " stops on " + from + " and continues on " + to + " with this conversation and its worktree, " + wt + "."
}

func (u *UI) moveSpec(ms moveSheet) (uiview.ConfirmSpec, moveSheet) {
	ms.typed, ms.model = u.moveTypedDrawn(ms), u.moveModelDrawn(ms.pane, ms.remEnv)
	if ms.pane == "" {
		return u.moveEmptySpec(ms)
	}
	pane, remEnv := ms.pane, ms.remEnv
	ms.ready, ms.ignored = false, movedIgnored{}
	sp, own, p, _ := u.state.Pane(pane)
	ag, _ := u.state.AgentForPane(pane)
	name := ag.Name
	if name == "" {
		name = string(core.AgentClaude)
	}
	to, from := u.state.PlaceName(remEnv), u.state.PlaceName(own.RemEnv)
	branch := own.Branch
	title := "Move " + name + " to " + to + "?"
	if ms.whole {
		title = "Move " + own.DisplayName() + " to " + to + "?"
	}
	busy := u.moveBusy(pane)
	stillRuns := u.state.MoveMayStillRun(pane)
	if stillRuns {
		busy = slices.DeleteFunc(busy, func(b core.Agent) bool { return b.PaneID == pane })
	}
	along := u.state.MoveAlong(pane)
	if len(along) > 0 && !ms.whole {
		title = "Move " + strconv.Itoa(len(along)+1) + " agents to " + to + "?"
	}
	spec := uiview.ConfirmSpec{
		Title:   title,
		Message: u.moveMessage(pane, name, from, to, own.DisplayName(), busy),
		Action:  "Move",
		Plain:   true,
		Wide:    true,
	}
	if words := u.state.MoveJoinedWords(pane); words != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-joined", Kind: "Ends", Name: words, Prose: true, Warn: true})
	}
	if len(along) > 0 {
		selected := ms.selected
		if len(selected) == 0 {
			selected = []core.ID{pane}
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-agents", Kind: "Agents", Name: strings.Join(u.moveAgentNames(own.ID, selected), ", "), Prose: true})
	}
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-branch", Kind: "Branch", Name: branch, What: branchComes, Prose: true})
	switch why := u.state.MoveConversationRefused(pane, remEnv); {
	case why != "":
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-conversation", Kind: "Conversation", Name: "can't come along", What: why, Prose: true,
			Block: &uiview.ConfirmBlock{Title: "Its conversation can't come along", Text: sentences(why, moveNames(name, branch, to, from))}})
		spec.Off, spec.None = true, "Its conversation can't come along"
	case !p.HasConversation():
		row := uiview.ConfirmRow{Id: "move-conversation", Kind: "Conversation", Name: "none yet", What: name + " starts a new one on " + to, Prose: true}
		if p.JoinedFrom != "" {
			row.Name, row.What = "doesn't go along", "bento hasn't learnt which conversation this tab runs, so "+name+" starts a new one on "+to+"; the one it runs stays on "+from
		}
		if len(ag.Outbox) > 0 {
			row.What += "; what you typed for it goes along"
		}
		spec.Rows = append(spec.Rows, row)
	case !p.Saved:
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-conversation", Kind: "Conversation", Name: "goes along", What: "the conversation " + name + " was opened with; nothing was said in this tab yet", Prose: true})
	}
	u.moveModelRow(&spec, pane, remEnv, to)
	f, readAgain := u.moveFacts(pane, remEnv), u.readMoveFactsAgain(pane, remEnv)
	openThere := u.moveBranchThere(&spec, pane, sp.ID, remEnv, branch, to, f, readAgain)
	ms.ready, ms.thereReading, ms.reads, ms.unsaved = !f.ReadRuns(core.MoveReadFiles), f.ThereReading, readsDrawn(f), strings.Join(f.Unsaved, "\n")
	_, ms.folder = u.sheetFolder(ms, f)
	switch {
	case f.ThereReading:
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-there", Kind: "There", Name: "reading " + branch + " on " + to + "…", Prose: true,
			Reading: true, Wait: u.moveReadWait(pane, remEnv, core.MoveReadBranch)})
	case f.ThereErr != "":
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-there", Kind: "There", Name: f.ThereErr, Prose: true})
	case f.ThereUnread != "":
		thereUnreadOff(&spec, "move-there", f, branch, to, u.readMoveFactsAgain(pane, remEnv))
	default:
		u.macThereReading(&spec, f, pane, remEnv, branch, to)
	}
	if words := u.state.MoveSignInThereWords(pane, remEnv, name); words != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-signin", Kind: "There", Name: words, Prose: true})
	}
	if len(f.There) > 0 {
		only := 0
		for _, c := range f.There {
			if c.Elsewhere == "" {
				only++
			}
		}
		count, kinds := core.MoveThereWords(f.There, f.ThereCapped, branch, to, name)
		open := ms.open["move-there"]
		row := uiview.ConfirmRow{Id: "move-there", Kind: "There", Warn: only > 0, Prose: true, Name: count, What: kinds,
			Link: foldLink(open), LinkDo: func() { u.toggleMoveOpen("move-there") }}
		if open {
			row.Under = core.MoveThereLines(f.There, f.ThereCapped, middle)
		}
		spec.Rows = append(spec.Rows, row)
		replace := uiview.ConfirmChoice{Id: "replace", Name: "Replace them", Action: "Move and Replace", Warn: only > 0,
			What: core.MoveReplaceWords(len(f.There), f.ThereCapped, branch, to, name+"'s branch")}
		spec.Choices = []uiview.ConfirmChoice{
			{Id: "beside", Name: besideChoiceName(f, branch), Action: "Move",
				What: branch + " on " + to + " stays as it is" + besideTriedWords(f, branch, to)},
			replace,
		}
		spec.ChoicesAfter = "move-there"
	}
	if openThere {
		spec.Choices = []uiview.ConfirmChoice{{Id: "beside", Name: besideChoiceName(f, branch), Action: "Move",
			What: branch + " on " + to + " stays as it is" + besideTriedWords(f, branch, to)}}
		spec.ChoicesAfter = "move-branch"
	}
	for i := range spec.Choices {
		if spec.Choices[i].Id == "beside" {
			name, what := core.MoveBesideOldWorktree(branch, from)
			if spec.Choices[i].Rewords == nil {
				spec.Choices[i].Rewords = map[string]uiview.RowWords{}
			}
			spec.Choices[i].Rewords["move-remove"] = uiview.RowWords{Name: name, What: what}
		}
	}
	if !ms.whole {
		for i := range spec.Choices {
			if spec.Choices[i].Id == "beside" {
				spec.Choices[i].Leaves = besideLeaves
			}
		}
	}
	var size int64
	switch {
	case f.ReadRuns(core.MoveReadFiles):
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-files", Kind: "Files", Prose: true, Reading: true,
			Name: "reading " + readingWhat(f, core.MoveReadFiles, "the files of "+own.DisplayName()+" on "+from) + "…",
			Wait: u.moveReadWait(pane, remEnv, core.MoveReadFiles)})
	case f.Err != "":
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-files", Kind: "Files", Name: f.Err, Prose: true,
			Block: &uiview.ConfirmBlock{Title: moveFilesUnread, Raw: f.Err, Action: "Read Again", Do: readAgain}})
		spec.Off, spec.None = true, moveFilesUnread
	default:
		files := "nothing uncommitted"
		if n := len(f.Uncommitted); n > 0 {
			files = grouped(n) + map[bool]string{true: " uncommitted file", false: " uncommitted files"}[n == 1]
			if f.UncommittedSize > 0 {
				files += " · " + sizeWords(f.UncommittedSize)
			}
		}
		size += f.UncommittedSize
		row := uiview.ConfirmRow{Id: "move-files", Kind: "Files", Name: files, Prose: true}
		if len(busy) > 0 {
			row.What = "and what " + name + " changes before its turn ends"
		}
		spec.Rows = append(spec.Rows, row)
		for _, ig := range f.Ignored {
			if !ig.Over {
				size += ig.Size
			}
		}
		ms.ignored = u.moveIgnoredBlock(&spec, ms, f, sp, own, remEnv, to, name)
	}
	if f.GitOpen != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-git-open", Kind: "Git", Warn: true, Prose: true,
			Name: "a " + f.GitOpen + " is in progress", What: "finish or abort it, then move",
			Block: &uiview.ConfirmBlock{Title: "A " + f.GitOpen + " is in progress in " + own.DisplayName(), Text: "Finish or abort it, then move."}})
		spec.Off, spec.None = true, "The "+f.GitOpen+" in "+own.DisplayName()+" isn't finished"
	}
	if len(f.Unsaved) > 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-unsaved", Kind: "Unsaved", Warn: true, Prose: true, LinesMono: true, Lines: capped(f.Unsaved, 3),
			What: "not saved in the editor: the move takes what is on disk", Block: u.unsavedBlock(f.Unsaved, own, readAgain)})
		spec.Off, spec.None = true, "Save "+map[bool]string{true: "it", false: "them"}[len(f.Unsaved) == 1]+" first"
	}
	var inside []string
	for _, p := range f.Secrets {
		if !slices.Contains(ms.ignored.Rowed, p) {
			inside = append(inside, p)
		}
	}
	if len(inside) > 0 && remEnv != "" && ms.ignored.mode != core.IgnoredNone {
		keys := uiview.ConfirmRow{Id: "move-secrets", Kind: "Keys", Warn: true, Prose: true, LinesMono: true, Lines: capped(inside, 3),
			What: kit.Plural(len(inside), "file", "files") + " with keys or tokens in ticked folders: they go to " + to}
		if place := u.state.PlaceIn(remEnv); place.TakesNoKeys() && own.RemEnv != remEnv {
			keys.Warn, keys.What = false, ""
			keys.Greyed = kit.Plural(len(inside), "file", "files") + " with keys or tokens in ticked folders " + map[bool]string{true: "stays", false: "stay"}[len(inside) == 1] + " on " + from + ": " + place.NoKeysWhy()
		}
		spec.Rows = append(spec.Rows, keys)
	}
	if words := u.state.MoveMayStillRunWords(pane, to, own.DisplayName()); words != "" && len(along) == 0 {
		spec.Message = words
	}
	if ag.Subagents > 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-ends-subagents", Kind: "Ends", Prose: true, Warn: true,
			Name: kit.Plural(ag.Subagents, "background agent ends", "background agents end")})
	}
	if ag.Shells > 0 {
		ends := kit.Plural(ag.Shells, "background shell", "background shells") + " of " + name + "'s on " + from
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-ends", Kind: "Ends", Name: ends, Lines: nonEmpty(ag.ShellCommands), Prose: true, Warn: true})
	}
	if len(f.Compose) > 0 {
		what := "they stop"
		if len(f.Volumes) > 0 {
			what += "; their data stays on " + from + " in " + strings.Join(f.Volumes, ", ")
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-compose", Kind: "Ends", Warn: true, Prose: true,
			Name: "docker compose: " + strings.Join(f.Compose, ", "), What: what})
	}
	if f.Stashes > 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-stash", Kind: "Stays", Prose: true,
			Name: kit.Plural(f.Stashes, "stash", "stashes") + " of " + branch, What: map[bool]string{true: "it doesn't move: it stays in the repository on ", false: "they don't move: they stay in the repository on "}[f.Stashes == 1] + from})
	}
	{
		if shells := shellTabs(own); len(shells) > 0 {
			what, warn := u.moveTabsWords(own.ID, remEnv, to)
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-tabs", Kind: "Tabs", Name: strings.Join(shells, ", "),
				What: what, Prose: true, Warn: warn})
		}
		u.moveShellsRow(&spec, own.ID, remEnv, from, "")
	}
	u.moveForwardsRow(&spec, own.ID, remEnv, to, "")
	restarts := u.moveRestartTicks(&spec, own.ID, remEnv, from, "")
	for i := range spec.Choices {
		if spec.Choices[i].Leaves != nil {
			spec.Choices[i].Leaves = append(slices.Clone(spec.Choices[i].Leaves), restarts.ids()...)
		}
	}
	runs := "on " + to + ", in " + sp.Name + "'s sandbox there"
	if f.CopyTime != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-copy", Kind: "Copy", Prose: true,
			Name: sizeWords(size) + " · " + f.CopyTime, What: name + " starts on " + to + " once the copy is there"})
	}
	if f.Free > 0 && size > f.Free {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-room", Kind: "Room", Warn: true, Prose: true,
			Name: sizeWords(size) + " to copy, " + sizeWords(f.Free) + " free on " + to, What: "untick folders git ignores, or free up space there",
			Block: &uiview.ConfirmBlock{Title: "Not enough room on " + to, Text: "It has " + sizeWords(f.Free) + " free, and " + sizeWords(size) + " would be copied. Untick folders git ignores, or free up space there."}})
		if !spec.Off {
			spec.Off, spec.None = true, "Not enough room on "+to
		}
	}
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-runs", Kind: "Runs", Name: runs, Prose: true})
	if asked := u.state.MoveAsks(pane); asked != core.WaitNone && len(busy) == 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-then", Kind: "Then", Name: name + " asks you again on " + to, Prose: true})
	}
	if rows, ok := u.state.MoveCard(pane); ok {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-card", Kind: "Card", Prose: true, Warn: true,
			Name: core.MoveCardRow(rows, name, to)})
	}
	if len(busy) > 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-then", Kind: "Then", Name: name + " goes on by itself on " + to, Prose: true})
	}
	remove := uiview.ConfirmRow{Id: "move-remove", Name: "Then set the folder on " + from + " aside",
		What: core.AsideKept(from), Prose: true, Tick: true, On: true}
	if why := u.state.WorktreePlace(own).KeepsOldFolderWhy(); why != "" {
		remove.On, remove.Greyed = false, why
	}
	aside := ms.ignored.asideTick(&remove, spec.Rows, from, to)
	spec.Rows = append(spec.Rows, remove)
	endTyped := u.moveEndTypedTick(&spec, own.ID, remEnv, "")
	ignored := ms.ignored
	whole := ms.whole
	safe := ms.ready && !spec.Off && len(busy) == 0 && !stillRuns && u.state.MoveAsks(pane) == core.WaitNone && p.HasConversation() && moveSafe(spec.Rows)
	groupMoveRows(&spec, from, to)
	spec.Sentences = func(s string) string { return sentences(s, moveNames(name, branch, to, from, own.DisplayName())) }
	ticks := ticksOf(spec.Rows)
	var asideWords func(on []bool) map[string]uiview.RowWords
	if aside != nil {
		asideWords = aside(ticks)
	}
	spec.Reword = mergeRewords(asideWords, ms.ignored.rewordOf(ticks), safeWords(safe, spec, ticks))
	cmdOf := func(on []bool, pick string, now bool) core.Command {
		c := core.MoveAgent{PaneID: pane, RemEnv: remEnv, WithShells: whole, Now: now, AskedBy: "the move sheet"}
		if endTyped {
			c.EndTyped = ticks.on(on, "move-end-typed")
		}
		switch pick {
		case "beside":
			c.Branch = besideName(f, branch)
		case "replace":
			c.Replace = true
		}
		c.Ignored = ignored.paths(ticks, on)
		c.Remember = ignored.remember(ticks, on)
		c.IgnoredPicked = ignored.picked()
		c.RemoveThere = ticks.on(on, "move-remove")
		if pick != "beside" {
			c.Restart = restarts.picked(ticks, on)
		}
		return c
	}
	if !whole {
		cmdOf = u.stayedSheet(&spec, pane, remEnv, f, branch, from, ticks, cmdOf)
	}
	spec.CmdOf = func(on []bool, pick string) core.Command { return cmdOf(on, pick, false) }
	if len(busy) == 0 {
		return spec, ms
	}
	later := MoveLaterLabel(len(busy))
	if len(spec.Choices) > 0 {
		var names []string
		for _, b := range busy {
			names = append(names, agentName(b))
		}
		spec.Times = []uiview.ConfirmChoice{
			{Id: "now", Name: "Now", What: "stops the turns of " + MoveNowNames(names)},
			{Id: "turn-end", Name: map[bool]string{true: "After this turn", false: "After these turns"}[len(busy) == 1]},
		}
		if len(busy) == 1 {
			spec.Times[0].What = "stops the turn of " + names[0]
		}
		bg := 0
		for _, b := range busy {
			bg += b.Subagents
		}
		if bg > 0 {
			spec.Times[0].What += "; " + core.MoveBackgroundEndWords(bg)
		}
		spec.Time = 1
		spec.CmdAt = func(on []bool, pick, time string) core.Command { return cmdOf(on, pick, time == "now") }
		return spec, ms
	}
	spec.Action = later
	spec.CmdOf = func(on []bool, pick string) core.Command { return cmdOf(on, pick, false) }
	spec.Other, spec.OtherBeside = "Move Now", true
	spec.OtherLine = core.MoveLaterLine(later, len(busy), name, to, u.state.WorktreePlace(own).CopiesConversationsToThisMac())
	spec.OtherCmdOf = func(on []bool, pick string) core.Command { return cmdOf(on, pick, true) }
	return spec, ms
}

var besideLeaves = []string{"move-tabs", "move-shells-run", "move-end-typed"}

func (u *UI) moveBranchThere(spec *uiview.ConfirmSpec, factsOf, space, remEnv core.ID, branch, to string, f core.MoveFacts, readAgain func()) bool {
	if f.ThereTaken != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-taken", Kind: "There", Name: f.ThereTaken, What: f.ThereTakenNote, Prose: true})
	}
	look, what := u.thereFolder(space, remEnv, branch, to, f)
	if look == folderNone {
		if f.ThereHeld != "" {
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-held", Kind: "There", Name: f.ThereHeld, Prose: true, Warn: true})
			return true
		}
		return false
	}
	row := &spec.Rows[slices.IndexFunc(spec.Rows, func(r uiview.ConfirmRow) bool { return r.Id == "move-branch" })]
	row.What, row.Warn = what, look == folderHolds || look == folderUnread
	if look == folderReading && f.ReadRuns(core.MoveReadFolder) {
		row.Reading, row.Wait = true, u.moveReadWait(factsOf, remEnv, core.MoveReadFolder)
	}
	thereFolderOff(spec, look, to, readAgain)
	return look == folderHolds
}

func (u *UI) macThereReading(spec *uiview.ConfirmSpec, f core.MoveFacts, id, remEnv core.ID, branch, to string) {
	if remEnv != "" || len(f.Reads) == 0 || !f.ReadRuns(core.MoveReadBranch) {
		return
	}
	if i := slices.IndexFunc(spec.Rows, func(r uiview.ConfirmRow) bool { return r.Id == "move-branch" }); i >= 0 && !spec.Rows[i].Reading {
		spec.Rows[i].Reading, spec.Rows[i].Wait = true, u.moveReadWait(id, remEnv, core.MoveReadBranch)
	}
	if !spec.Off {
		spec.Off, spec.None, spec.NoneWaitsForRows = true, "Reading "+branch+" on "+to+"…", true
	}
}

type folderLook int

const (
	folderNone folderLook = iota
	folderEmpty
	folderHolds
	folderReading
	folderUnread
)

func (u *UI) thereFolder(space, remEnv core.ID, branch, to string, f core.MoveFacts) (folderLook, string) {
	wt, open, busy, holds := u.state.MoveThere(space, remEnv, branch)
	if !open {
		if f.ThereListErr != "" {
			repo := "the space"
			if sp, ok := u.state.Space(space); ok {
				repo = sp.Name
			}
			return folderUnread, "bento couldn't list " + repo + "'s worktrees on " + to + ", so it can't tell whether " + branch + " has a folder there (" + f.ThereListErr + ")"
		}
		return folderNone, ""
	}
	at := "a folder of " + branch + " is on " + to + " (" + core.PlacePath(wt.Path) + "): "
	switch {
	case busy != "" || holds != "":
		return folderHolds, at + cmpOr(busy, holds)
	case f.ThereFolderErr != "":
		return folderUnread, at + "bento couldn't read that folder (" + f.ThereFolderErr + ")"
	case f.ThereFolder != "" && f.ThereFolderSaid:
		return folderHolds, f.ThereFolder
	case f.ThereFolder != "":
		return folderHolds, at + f.ThereFolder
	case !f.Ready && f.ReadRuns(core.MoveReadFolder):
		return folderReading, "reading the folder on " + to + "…"
	case !f.Ready:
		return folderReading, "an empty folder of " + branch + " is on " + to + " (" + core.PlacePath(wt.Path) + "): the move uses it"
	}
	return folderEmpty, "an empty folder of " + branch + " is on " + to + " (" + core.PlacePath(wt.Path) + "): the move uses it"
}

func thereFolderOff(spec *uiview.ConfirmSpec, look folderLook, to string, readAgain func()) {
	switch look {
	case folderReading:
		if !spec.Off {
			spec.Off, spec.None, spec.NoneWaitsForRows = true, "Reading the folder on "+to+"…", true
		}
	case folderUnread:
		if !spec.Off {
			spec.Off, spec.None = true, "bento couldn't read the folder on "+to+": Read Again tries once more."
		}
		title := "bento couldn't read the folder on " + to
		what, block := "", ""
		for i := range spec.Rows {
			if r := &spec.Rows[i]; (r.Id == "move-branch" || strings.HasPrefix(r.Id, "move-open:")) && strings.HasPrefix(r.What, "bento couldn't") || strings.Contains(r.What, "bento couldn't read that folder") {
				what, r.What, r.Warn = r.What, "", false
				_, block, _ = strings.Cut(r.Id, ":")
			}
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-folder-unread:" + block, Prose: true, Name: title, What: what,
			Block: &uiview.ConfirmBlock{Title: title, Text: sentences(what, moveNames(to)), Action: "Read Again", Do: readAgain}})
	}
}

func thereUnreadOff(spec *uiview.ConfirmSpec, id string, f core.MoveFacts, branch, to string, readAgain func()) {
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: id, Kind: "There", Warn: true, Prose: true,
		Name:  "bento couldn't read " + branch + " on " + to + ", so it can't tell whether it has commits the move would leave behind (" + f.ThereUnread + ")",
		Block: &uiview.ConfirmBlock{Title: "bento couldn't read " + branch + " on " + to, Text: "It can't tell whether it has commits the move would leave behind.", Raw: f.ThereUnread, Action: "Read Again", Do: readAgain}})
	if !spec.Off {
		spec.Off, spec.None = true, "bento couldn't read "+branch+" on "+to+": Read Again tries once more."
	}
}

func (u *UI) readMoveFactsAgain(pane, remEnv core.ID) func() {
	return func() {
		if r, ok := u.remEnvSrc.(interface{ ReadMoveFactsAgain(pane, to core.ID) }); ok {
			r.ReadMoveFactsAgain(pane, remEnv)
		}
	}
}

func MoveLaterLabel(n int) string {
	if n == 1 {
		return "Move After This Turn"
	}
	return "Move After These Turns"
}

func (u *UI) moveEmptySpec(ms moveSheet) (uiview.ConfirmSpec, moveSheet) {
	ms.ready, ms.ignored = false, movedIgnored{}
	sp, _ := u.state.SpaceOfWorktree(ms.worktree)
	wt, _ := u.state.Worktree(ms.worktree)
	to, from := u.state.PlaceName(ms.remEnv), u.state.PlaceName(wt.RemEnv)
	branch := wt.Branch
	spec := uiview.ConfirmSpec{
		Title:   "Move " + wt.DisplayName() + " to " + to + "?",
		Message: "The worktree goes to " + to + " with its branch and files. No agent works in it: none starts there.",
		Action:  "Move",
		Plain:   true,
		Wide:    true,
	}
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-branch", Kind: "Branch", Name: branch, What: branchComes, Prose: true})
	f, readAgain := u.moveFacts(ms.worktree, ms.remEnv), u.readMoveFactsAgain(ms.worktree, ms.remEnv)
	beside := u.moveBranchThere(&spec, ms.worktree, sp.ID, ms.remEnv, branch, to, f, readAgain)
	if beside {
		spec.Choices = []uiview.ConfirmChoice{{Id: "beside", Name: besideChoiceName(f, branch), Action: "Move",
			What: branch + " on " + to + " stays as it is" + besideTriedWords(f, branch, to)}}
		name, what := core.MoveBesideOldWorktree(branch, from)
		spec.Choices[0].Rewords = map[string]uiview.RowWords{"move-remove": {Name: name, What: what}}
		spec.ChoicesAfter = "move-branch"
	}
	ms.ready, ms.thereReading, ms.reads, ms.unsaved = !f.ReadRuns(core.MoveReadFiles), f.ThereReading, readsDrawn(f), strings.Join(f.Unsaved, "\n")
	_, ms.folder = u.sheetFolder(ms, f)
	switch {
	case f.ThereReading:
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-there", Kind: "There", Name: "reading " + branch + " on " + to + "…", Prose: true,
			Reading: true, Wait: u.moveReadWait(ms.worktree, ms.remEnv, core.MoveReadBranch)})
	case f.ThereErr != "":
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-there", Kind: "There", Name: f.ThereErr, Prose: true})
	case f.ThereUnread != "":
		thereUnreadOff(&spec, "move-there", f, branch, to, u.readMoveFactsAgain(ms.worktree, ms.remEnv))
	default:
		u.macThereReading(&spec, f, ms.worktree, ms.remEnv, branch, to)
	}
	switch {
	case f.ReadRuns(core.MoveReadFiles):
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-files", Kind: "Files", Prose: true, Reading: true,
			Name: "reading " + readingWhat(f, core.MoveReadFiles, "the files of "+wt.DisplayName()+" on "+from) + "…",
			Wait: u.moveReadWait(ms.worktree, ms.remEnv, core.MoveReadFiles)})
	case f.Err != "":
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-files", Kind: "Files", Name: f.Err, Prose: true,
			Block: &uiview.ConfirmBlock{Title: moveFilesUnread, Raw: f.Err, Action: "Read Again", Do: readAgain}})
		spec.Off, spec.None = true, moveFilesUnread
	default:
		files := "nothing uncommitted"
		if n := len(f.Uncommitted); n > 0 {
			files = grouped(n) + map[bool]string{true: " uncommitted file", false: " uncommitted files"}[n == 1]
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-files", Kind: "Files", Name: files, Prose: true})
		ms.ignored = u.moveIgnoredBlock(&spec, ms, f, sp, wt, ms.remEnv, to, "")
	}
	if shells := shellTabs(wt); len(shells) > 0 {
		what, warn := u.moveTabsWords(wt.ID, ms.remEnv, to)
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-tabs", Kind: "Tabs", Name: strings.Join(shells, ", "),
			What: what, Prose: true, Warn: warn})
	}
	u.moveForwardsRow(&spec, wt.ID, ms.remEnv, to, "")
	u.moveShellsRow(&spec, wt.ID, ms.remEnv, from, "")
	restarts := u.moveRestartTicks(&spec, wt.ID, ms.remEnv, from, "")
	removeOld := uiview.ConfirmRow{Id: "move-remove", Name: "Then set the folder on " + from + " aside",
		What: core.AsideKept(from), Prose: true, Tick: true, On: true}
	if why := u.state.WorktreePlace(wt).KeepsOldFolderWhy(); why != "" {
		removeOld.On, removeOld.Greyed = false, why
	}
	aside := ms.ignored.asideTick(&removeOld, spec.Rows, from, to)
	spec.Rows = append(spec.Rows, removeOld)
	endTyped := u.moveEndTypedTick(&spec, wt.ID, ms.remEnv, "")
	stopTyped := u.moveStopTypedTick(&spec, wt.ID, ms.remEnv, "")
	ignored, id, remEnv := ms.ignored, ms.worktree, ms.remEnv
	groupMoveRows(&spec, from, to)
	spec.Sentences = func(s string) string { return sentences(s, moveNames(branch, to, from, wt.DisplayName())) }
	ticks := ticksOf(spec.Rows)
	var asideWords func(on []bool) map[string]uiview.RowWords
	if aside != nil {
		asideWords = aside(ticks)
	}
	spec.Reword = mergeRewords(asideWords, ms.ignored.rewordOf(ticks))
	spec.CmdOf = func(on []bool, pick string) core.Command {
		c := core.MoveEmptyWorktree{WorktreeID: id, RemEnv: remEnv}
		if endTyped {
			c.EndTyped = ticks.on(on, "move-end-typed")
		}
		if stopTyped {
			c.Now = ticks.on(on, "move-stop-typed")
		}
		if pick == "beside" {
			c.Branch = besideName(f, branch)
		}
		c.Ignored = ignored.paths(ticks, on)
		c.Remember = ignored.remember(ticks, on)
		c.IgnoredPicked = ignored.picked()
		c.RemoveThere = ticks.on(on, "move-remove")
		c.Restart = restarts.picked(ticks, on)
		return c
	}
	return spec, ms
}

func sizeWords(n int64) string { return core.SizeWords(n) }

func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

const moveIgnoredShown = 5

const moveFilesUnread = "Its files couldn't be read"

func capped(lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	out := make([]string, 0, n+1)
	for _, l := range lines[:n] {
		out = append(out, middle(l, 46))
	}
	return append(out, strconv.Itoa(len(lines)-n)+" more")
}

func middle(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	head := n/2 - 1
	return string(r[:head]) + "…" + string(r[len(r)-(n-head-1):])
}

func nonEmpty(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func (u *UI) MoveItems(pane core.ID) []menus.MenuItem {
	if sp, own, _, _ := u.state.Pane(pane); sp.NoGit {
		return []menus.MenuItem{shipview.NeedsGit(sp, menus.MenuItem{Id: "agent-move-place", Label: core.MoveTitle(u.state.WorktreePlace(own)), Line: uiview.UpperFirst(core.NoGitWhy(sp.Name))})}
	}
	if u.StartOutShown(pane) {
		return append(u.startMoveRows(pane), menus.MenuItem{Id: "agent-start-cancel", Label: "Cancel the Start", Action: func() { u.CancelStartSheet(pane) }})
	}
	if _, _, p, ok := u.state.Pane(pane); ok && p.ContinueNext != nil && p.ContinueNext.Moves && p.ContinueNext.Phase.Left() && !p.ContinueNext.Running {
		to := u.state.PlaceName(p.ContinueNext.To)
		if target, ok := u.state.Worktree(p.ContinueNext.WorktreeID); ok {
			to = u.state.PlaceName(target.RemEnv)
		}
		item := menus.MenuItem{Id: "agent-move-finish", Label: "Finish the Move to " + to,
			Action: func() { u.sink.Push(core.FinishLeftMove{PaneID: pane}) }}
		if p.ContinueNext.Finishing {
			item.Disabled, item.Line, item.Action = true, "It is being finished.", nil
		}
		return []menus.MenuItem{item}
	}
	if _, wt, typed := u.state.TypedMovesWith(pane); typed {
		if w, ok := u.state.Worktree(wt); ok {
			return u.moveWorktreeItems(w)
		}
	}
	places := u.state.MovePlaces(pane, u.now)
	var items []menus.MenuItem
	if join, ok := u.stayedJoinItem(pane); ok {
		items = append(items, join)
	}
	why := u.state.MoveRefused(pane, u.now)
	if why != "" {
		_, own, _, _ := u.state.Pane(pane)
		return append(items, menus.MenuItem{Id: "agent-move-place", Label: core.MoveTitle(u.state.WorktreePlace(own)), Disabled: true, Line: u.lineStart(why, own.DisplayName())})
	}
	for _, h := range places {
		items = append(items, menus.MenuItem{Id: "agent-move-place:" + string(h), Label: "Move to " + u.state.PlaceName(h) + "…", Action: func() { u.OpenMoveSheet(pane, h) }})
	}
	return items
}

func (u *UI) startMoveRows(pane core.ID) []menus.MenuItem {
	var items []menus.MenuItem
	for _, h := range u.state.MovePlaces(pane, u.now) {
		it := menus.MenuItem{Id: "agent-move-place:" + string(h), Label: "Move to " + u.state.PlaceName(h) + "…"}
		if why := u.state.MoveStartRefused(pane, h, nil, u.now); why != "" {
			it.Disabled, it.Line = true, uiview.UpperFirst(why)
		} else {
			it.Action = func() { u.sink.Push(core.MoveStart{PaneID: pane, RemEnv: h, By: ""}) }
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		_, own, _, _ := u.state.Pane(pane)
		items = append(items, menus.MenuItem{Id: "agent-move-place", Label: core.MoveTitle(u.state.WorktreePlace(own)), Disabled: true, Line: "No remote environment is ready: add one in Settings › Remote Environments"})
	}
	return items
}

func (u *UI) MovePlaceRows(pane core.ID) []search.MovePlace {
	if u.StartOutShown(pane) {
		var out []search.MovePlace
		for _, it := range u.startMoveRows(pane) {
			if !it.Disabled {
				out = append(out, search.MovePlace{RemEnv: core.ID(strings.TrimPrefix(it.Id, "agent-move-place:")), Place: strings.TrimSuffix(strings.TrimPrefix(it.Label, "Move to "), "…"), Open: it.Action})
			}
		}
		return append(out, search.MovePlace{Start: true, Open: func() { u.CancelStartSheet(pane) }})
	}
	if u.state.MoveRefused(pane, u.now) != "" {
		return nil
	}
	var out []search.MovePlace
	for _, h := range u.state.MovePlaces(pane, u.now) {
		out = append(out, search.MovePlace{RemEnv: h, Place: u.state.PlaceName(h), Open: func() { u.OpenMoveSheet(pane, h) }})
	}
	return out
}

func (u *UI) moveKey() (run func(), no core.Notice) {
	const name = "Move Agent"
	ag, _, ok := u.ActiveAgent()
	if !ok {
		return nil, core.Notice{Title: name, Body: NoAgentInView}
	}
	items := u.MoveItems(ag.PaneID)
	if n := len(items); n > 1 && items[n-1].Id == "agent-start-cancel" {
		items = items[:n-1]
	}
	return pressEntry(items, items[0].Id, name, items[0].Line)
}

func shellTabs(wt core.Worktree) []string {
	var out []string
	for _, t := range wt.Tabs {
		if t.Kind() == core.PaneShell {
			out = append(out, t.Title)
		}
	}
	return out
}

func (u *UI) moveWorktreeItems(wt core.Worktree) []menus.MenuItem {
	agents := u.state.MovingAgents(wt.ID)
	label := "Move Worktree to Another Place…"
	if left, ok := u.state.LeftMoveOn(wt.ID); ok {
		if _, pane := left.Finish.(core.FinishLeftMove); pane {
			item := menus.MenuItem{Id: "worktree-move-finish", Label: left.FinishLabel(), Action: func() { u.sink.Push(left.Finish) }}
			switch {
			case left.Running:
				item.Label, item.Disabled, item.Line, item.Action = "Cancel the Move to "+left.To, true, core.MoveLeavingWords(left.From), nil
			case left.Finishing:
				item.Disabled, item.Line, item.Action = true, "It is being finished.", nil
			}
			return []menus.MenuItem{item}
		}
	}
	if m, ok := u.state.WorktreeMoveOf(wt.ID); ok && m.WorktreeID == wt.ID {
		to := u.state.PlaceName(m.RemEnv)
		item := menus.MenuItem{Id: "worktree-move-cancel", Label: "Cancel the Move to " + to,
			Action: func() { u.sink.Push(core.CancelWorktreeMove{WorktreeID: wt.ID}) }}
		switch {
		case m.Phase.Left() && m.Running:
			item.Disabled, item.Line, item.Action = true, core.MoveLeavingWords(u.state.PlaceName(m.From)), nil
		case m.Phase.Left():
			item.Label = "Finish the Move to " + to
			item.Action = func() { u.sink.Push(core.FinishWorktreeMove{WorktreeID: wt.ID}) }
			if m.Finishing {
				item.Disabled, item.Line, item.Action = true, "It is being finished.", nil
			}
		}
		return []menus.MenuItem{item}
	}
	if sp, _ := u.state.SpaceOfWorktree(wt.ID); sp.NoGit {
		return []menus.MenuItem{shipview.NeedsGit(sp, menus.MenuItem{Id: "worktree-move-place", Label: label, Line: uiview.UpperFirst(core.NoGitWhy(sp.Name))})}
	}
	if why := u.state.MoveWorktreeRefused(wt.ID, u.now); why != "" {
		return []menus.MenuItem{{Id: "worktree-move-place", Label: label, Disabled: true, Line: u.lineStart(why, wt.DisplayName())}}
	}
	var items []menus.MenuItem
	if len(agents) == 0 {
		for _, h := range u.state.MoveWorktreePlaces(wt.ID, u.now) {
			items = append(items, menus.MenuItem{Id: "worktree-move-place:" + string(h), Label: "Move Worktree to " + u.state.PlaceName(h) + "…",
				Action: func() { u.openMoveSheet(moveSheet{worktree: wt.ID, remEnv: h, whole: true}) }})
		}
		return items
	}
	pane := agents[0].PaneID
	for _, h := range u.state.MovePlaces(pane, u.now) {
		items = append(items, menus.MenuItem{Id: "worktree-move-place:" + string(h), Label: "Move Worktree to " + u.state.PlaceName(h) + "…",
			Action: func() { u.openMoveSheet(moveSheet{pane: pane, remEnv: h, whole: true}) }})
	}
	return items
}

func besideName(f core.MoveFacts, branch string) string {
	return cmpOr(f.BesideBranch, branch+"-2")
}

func besideChoiceName(f core.MoveFacts, branch string) string {
	if f.BesideTried {
		return "Move on " + besideName(f, branch) + ", the branch its stopped try left"
	}
	return "Move on a new branch beside it: " + besideName(f, branch)
}

func besideTriedWords(f core.MoveFacts, branch, to string) string {
	return core.MoveTriedWords(f, besideName(f, branch), to)
}
