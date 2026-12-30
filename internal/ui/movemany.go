package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type moveMany struct {
	leads []core.ID
	drawn string
}

func (u *UI) moveAgentNames(wt core.ID, selected []core.ID) []string {
	var out []string
	for _, ag := range u.state.MovingAgents(wt) {
		name := u.AgentTitle(&ag)
		if !slices.Contains(selected, ag.PaneID) {
			name = core.MoveAlongWords(name)
		}
		out = append(out, name)
	}
	return out
}

func agentName(ag core.Agent) string {
	if ag.Name == "" {
		return string(core.AgentClaude)
	}
	return ag.Name
}

func (u *UI) moveSplit(sel []core.Agent, remEnv core.ID) (leads []core.ID, stays []uiview.ConfirmRow) {
	seen := map[core.ID]bool{}
	for _, ag := range sel {
		if seen[ag.WorktreeID] {
			continue
		}
		seen[ag.WorktreeID] = true
		why := u.moveWhy(ag.PaneID, remEnv)
		if why == "" {
			leads = append(leads, ag.PaneID)
			continue
		}
		var names []string
		for _, o := range sel {
			if o.WorktreeID == ag.WorktreeID {
				names = append(names, agentName(o))
			}
		}
		wtName := ""
		if wt, ok := u.state.Worktree(ag.WorktreeID); ok {
			wtName = wt.DisplayName()
		}
		stays = append(stays, uiview.ConfirmRow{Id: "move-stays:" + string(ag.ID), Kind: "Stays", Prose: true,
			Name: strings.Join(names, ", ") + " in " + wtName, What: why})
	}
	return leads, stays
}

func (u *UI) moveWhy(pane, remEnv core.ID) string {
	if why := u.state.MoveRefused(pane, u.now); why != "" {
		return why
	}
	_, own, _, _ := u.state.Pane(pane)
	if own.RemEnv == remEnv {
		return "already on " + u.state.PlaceName(remEnv)
	}
	if !slices.Contains(u.state.MovePlaces(pane, u.now), remEnv) {
		return u.state.PlaceName(remEnv) + " isn't ready for its space's agents"
	}
	return ""
}

func (u *UI) moveCount(leads []core.ID) int {
	n := 0
	for _, lead := range leads {
		n += 1 + len(u.state.MoveAlong(lead))
	}
	return n
}

func (u *UI) MoveSelectionItems(sel []core.Agent) []menus.MenuItem {
	n := len(sel)
	var places []core.ID
	count := map[core.ID]int{}
	firstWhy := ""
	for _, ag := range sel {
		if why := u.state.MoveRefused(ag.PaneID, u.now); why != "" {
			firstWhy = cmpOr(firstWhy, why)
			continue
		}
		for _, h := range u.state.MovePlaces(ag.PaneID, u.now) {
			if count[h] == 0 {
				places = append(places, h)
			}
			count[h]++
		}
	}
	order := func(h core.ID) int {
		if h == "" {
			return -1
		}
		return slices.IndexFunc(u.state.Settings.RemEnvs, func(r core.RemEnv) bool { return r.ID == h })
	}
	slices.SortStableFunc(places, func(a, b core.ID) int { return order(a) - order(b) })
	var items []menus.MenuItem
	for _, h := range places {
		items = append(items, menus.MenuItem{Id: "agents-move-place:" + string(h), Label: "Move to " + u.state.PlaceName(h) + "…",
			Hint: uiview.Some(count[h], n, "", "agents"), Action: func() { u.OpenMoveMany(sel, h) }})
	}
	if len(items) == 0 {
		items = append(items, menus.MenuItem{Id: "agents-move-place", Label: core.MoveTitle(u.state.PlaceIn("")), Disabled: true, Line: uiview.UpperFirst(firstWhy)})
	}
	return append(items, u.moveToAccountRow(sel))
}

func accountKinds(sel []core.Agent) ([]core.AgentKind, map[core.AgentKind][]core.Agent) {
	var kinds []core.AgentKind
	by := map[core.AgentKind][]core.Agent{}
	for _, ag := range sel {
		k := core.AgentKindOfName(ag.Name)
		if _, ok := by[k]; !ok {
			kinds = append(kinds, k)
		}
		by[k] = append(by[k], ag)
	}
	return kinds, by
}

func (u *UI) moveToAccountRow(sel []core.Agent) menus.MenuItem {
	return menus.MenuItem{Id: "agents-move-account", Label: "Move to Account", Sub: u.MoveToAccountSub(sel)}
}

func (u *UI) MoveToAccountSub(sel []core.Agent) []menus.MenuItem {
	kinds, by := accountKinds(sel)
	var rows []menus.MenuItem
	for i, k := range kinds {
		agents := by[k]
		kindName := u.state.AgentTypeName(k)
		if i > 0 {
			rows = append(rows, menus.Separator())
		}
		rows = append(rows, menus.MenuItem{Id: "agents-account-kind:" + string(k), Label: kindName + " · " + kit.Plural(len(agents), "agent", "agents"), Disabled: true})
		if k == core.AgentOpencode {
			rows = append(rows, menus.MenuItem{Id: "agents-account-none:" + string(k), Label: "From each agent's own usage popup", Disabled: true, Info: true,
				Line: "OpenCode runs each provider's models on an account of its own"})
			continue
		}
		var accounts []core.Account
		for _, ag := range agents {
			for _, a := range u.state.SwitchAccounts(ag.PaneID) {
				if !slices.ContainsFunc(accounts, func(o core.Account) bool { return o.ID == a.ID }) {
					accounts = append(accounts, a)
				}
			}
		}
		if len(accounts) < 2 {
			rows = append(rows, menus.MenuItem{Id: "agents-account-none:" + string(k), Label: "No other " + kindName + " account", Disabled: true, Info: true,
				Line: "Add one in Settings › Accounts"})
			continue
		}
		for _, acc := range accounts {
			var on, goes []core.ID
			for _, ag := range agents {
				if cur, ok := u.state.PaneAccount(ag.PaneID); ok && cur.ID == acc.ID {
					on = append(on, ag.PaneID)
					continue
				}
				if slices.ContainsFunc(u.state.SwitchAccounts(ag.PaneID), func(o core.Account) bool { return o.ID == acc.ID }) {
					goes = append(goes, ag.PaneID)
				}
			}
			row := menus.MenuItem{Id: "agents-account:" + string(acc.ID), Label: acc.Name}
			if len(on) > 0 {
				row.Hint = "on " + strconv.Itoa(len(on))
			}
			switch {
			case len(goes) == 0 && len(on) == len(agents):
				row.Disabled, row.Line = true, "Every one is on it"
			case len(goes) == 0:
				row.Disabled, row.Line = true, "Not an account of their spaces"
			default:
				row.Action = func() {
					u.sink.Push(core.RestartOnAccount{PaneIDs: goes, AccountID: acc.ID, From: core.ChoiceFromUsagePopup})
				}
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func (u *UI) OpenMoveMany(sel []core.Agent, remEnv core.ID) {
	var picked []core.ID
	for _, ag := range sel {
		picked = append(picked, ag.PaneID)
	}
	leads, _ := u.moveSplit(sel, remEnv)
	if len(leads) == 1 {
		u.openMoveSheet(moveSheet{pane: leads[0], remEnv: remEnv, selected: picked})
		return
	}
	ms := moveSheet{remEnv: remEnv, selected: picked, many: &moveMany{}}
	spec, ms := u.moveManySpec(ms)
	u.OpenConfirm(spec)
	u.dialog.moving = &ms
}

func (u *UI) selectedAgents(picked []core.ID) []core.Agent {
	var out []core.Agent
	for _, pane := range picked {
		if ag, ok := u.state.AgentForPane(pane); ok {
			out = append(out, ag)
		}
	}
	return out
}

const moveManyFold = 6

func (u *UI) moveManySpec(ms moveSheet) (uiview.ConfirmSpec, moveSheet) {
	sel := u.selectedAgents(ms.selected)
	remEnv := ms.remEnv
	to := u.state.PlaceName(remEnv)
	leads, stays := u.moveSplit(sel, remEnv)
	many := &moveMany{leads: leads}
	n := u.moveCount(leads)
	message := "Each stops where it runs and continues on " + to + " with its conversation. A worktree moves whole: every agent in it goes."
	if slices.ContainsFunc(sel, func(ag core.Agent) bool { return ag.InTurn() }) {
		message = "Each finishes its turn, stops where it runs and continues on " + to + " with its conversation. A worktree moves whole: every agent in it goes."
	}
	spec := uiview.ConfirmSpec{
		Title:   "Move " + kit.Plural(n, "agent", "agents") + " to " + to + "?",
		Message: message,
		Action:  "Move " + kit.Plural(n, "Agent", "Agents"),
		Plain:   true,
		Wide:    true,
	}
	if n == 0 {
		spec.Title, spec.Action = "Move agents to "+to+"?", "Move Agents"
	}
	var drawn []string
	ready := true
	froms := map[string]bool{}
	var folded []core.ID
	beside := map[core.ID]bool{}
	blocks := map[core.ID]string{}
	ignored := map[core.ID]movedIgnored{}
	restarts := map[core.ID]moveRestarts{}
	aside := map[core.ID]manyAside{}
	shown := 0
	for _, lead := range leads {
		sp, own, _, _ := u.state.Pane(lead)
		froms[u.state.PlaceName(own.RemEnv)] = true
		f := u.moveFacts(lead, remEnv)
		ready = ready && f.Ready && !f.ThereReading
		names := u.moveAgentNames(own.ID, ms.selected)
		drawn = append(drawn, string(lead)+"="+strings.Join(names, ","))
		look, words := u.thereFolder(sp.ID, remEnv, own.Branch, to, f)
		drawn = append(drawn, words, readsDrawn(f), strings.Join(f.Unsaved, ","))
		decide := look > folderEmpty || f.ThereTaken != "" || f.ThereHeld != "" || len(f.There) > 0 || f.ThereUnread != "" || len(f.Unsaved) > 0 || f.Err != "" || len(shellTabs(own)) > 0 || u.state.MoveTypedInTurn(own.ID, remEnv) != "" || ignoredKeysGo(f, remEnv)
		var keep core.Place
		if own.RemEnv != remEnv {
			keep = u.state.PlaceIn(remEnv)
		}
		if !decide && shown >= moveManyFold {
			folded = append(folded, lead)
			a := manyAside{name: own.DisplayName(), folder: core.PlacePath(own.Path)}
			for _, ig := range f.Ignored {
				if ig.Over {
					a.over = append(a.over, ig.Path)
				}
			}
			if keep.TakesNoKeys() {
				a.keys = slices.Clone(f.Secrets)
			}
			aside[lead] = a
			continue
		}
		shown++
		id := own.DisplayName()
		value := id
		if own.Branch != id {
			value += " · branch " + middle(own.Branch, 40)
		}
		var keyRows uiview.ConfirmSpec
		ign := manyIgnoredRows(&keyRows, f, remEnv, to, u.state.PlaceName(own.RemEnv), id, keep)
		blocks[lead], ignored[lead] = id, ign
		aside[lead] = manyAside{name: id, folder: core.PlacePath(own.Path), keys: ign.keysLeft, shown: true}
		what := strings.Join(names, ", ")
		wtRow := uiview.ConfirmRow{Id: "move-wt:" + id, Kind: "Worktree", Name: value, Called: id, Prose: true}
		if of, ok := manyReadOnRow(f); ok {
			wtRow.Reading, wtRow.Wait = true, u.moveReadWait(lead, remEnv, of)
			what += " · reading " + map[core.MoveReadOf]string{
				core.MoveReadFiles:  "its files",
				core.MoveReadBranch: "its branch on " + to,
			}[of] + "…"
		} else if facts := manyFactsWords(f, ign.Rowed); facts != "" {
			what += " · " + facts
		}
		wtRow.What = what
		spec.Rows = append(spec.Rows, wtRow)
		spec.Rows = append(spec.Rows, keyRows.Rows...)
		switch look {
		case folderEmpty, folderReading:
			open := uiview.ConfirmRow{Id: "move-open:" + id, Kind: "Branch", Prose: true, Name: own.Branch, What: words}
			if look == folderReading && f.ReadRuns(core.MoveReadFolder) {
				open.Reading, open.Wait = true, u.moveReadWait(lead, remEnv, core.MoveReadFolder)
			}
			spec.Rows = append(spec.Rows, open)
		case folderHolds, folderUnread:
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-open:" + id, Kind: "Branch", Warn: true, Prose: true, Name: own.Branch, What: words})
		}
		if f.ThereTaken != "" {
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-taken:" + id, Kind: "There", Prose: true, Name: f.ThereTaken, What: f.ThereTakenNote})
		}
		if look == folderNone && f.ThereHeld != "" {
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-held:" + id, Kind: "There", Warn: true, Prose: true, Name: f.ThereHeld})
			look = folderHolds
		}
		if look == folderHolds {
			besideWhat := own.Branch + " on " + to + " stays as it is"
			if f.BesideTried {
				besideWhat = core.MoveTriedRow(besideName(f, own.Branch), to)
			}
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-beside:" + id, Prose: true, Name: "On a new branch: " + besideName(f, own.Branch),
				What: besideWhat})
			beside[lead] = true
		}
		thereFolderOff(&spec, look, to, u.readMoveFactsAgain(lead, remEnv))
		if f.ThereUnread != "" {
			thereUnreadOff(&spec, "move-there:"+id, f, own.Branch, to, u.readMoveFactsAgain(lead, remEnv))
		}
		if f.Err != "" {
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-err:" + id, Kind: "Files", Warn: true, Prose: true, Name: f.Err,
				Block: &uiview.ConfirmBlock{Title: "The files of " + id + " couldn't be read", Raw: f.Err, Action: "Read Again", Do: u.readMoveFactsAgain(lead, remEnv)}})
			spec.Off, spec.None = true, uiview.UpperFirst(f.Err)
		}
		if len(f.There) > 0 {
			only := slices.ContainsFunc(f.There, func(c core.MoveCommit) bool { return c.Elsewhere == "" })
			count, kinds := core.MoveThereWords(f.There, f.ThereCapped, own.Branch, to, cmpOr(strings.Join(names, ", "), "its agent"))
			then := "The move goes on a new branch, " + own.Branch + "-2, unless Replace is ticked."
			if kinds != "" {
				then = kinds + " " + then
			}
			rowID := "move-there:" + id
			open := ms.open[rowID]
			there := uiview.ConfirmRow{Id: rowID, Kind: "There", Warn: only, Prose: true, Name: count, What: then,
				Link: foldLink(open), LinkDo: func() { u.toggleMoveOpen(rowID) }}
			if open {
				there.Under = core.MoveThereLines(f.There, f.ThereCapped, middle)
			}
			spec.Rows = append(spec.Rows, there)
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-replace:" + id, Name: "Replace them", Prose: true, Tick: true,
				What: core.MoveReplaceWords(len(f.There), f.ThereCapped, own.Branch, to, "the branch of "+cmpOr(strings.Join(names, ", "), "its agent"))})
		}
		if len(f.Unsaved) > 0 {
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-unsaved:" + id, Kind: "Unsaved", Warn: true, Prose: true, LinesMono: true, Lines: capped(f.Unsaved, 3),
				What: "not saved in the editor: the move takes what is on disk", Block: u.unsavedBlock(f.Unsaved, own, u.readMoveFactsAgain(lead, remEnv))})
			spec.Off, spec.None = true, "Save the files not saved first"
		}
		if shells := shellTabs(own); len(shells) > 0 {
			what, _ := u.moveTabsWords(own.ID, remEnv, to)
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-shells:" + id, Name: "With its shell tabs: " + strings.Join(shells, ", "), Prose: true, Tick: true,
				What: "they " + what})
		}
		u.moveShellsRow(&spec, own.ID, remEnv, u.state.PlaceName(own.RemEnv), ":"+id)
		restarts[lead] = u.moveRestartTicks(&spec, own.ID, remEnv, u.state.PlaceName(own.RemEnv), ":"+id)
		u.moveForwardsRow(&spec, own.ID, remEnv, to, ":"+id)
		u.moveEndTypedTick(&spec, own.ID, remEnv, ":"+id)
		drawn = append(drawn, u.state.MoveTypedInTurn(own.ID, remEnv))
		drawn = append(drawn, u.moveProgramsDrawn(own.ID, remEnv))
	}
	if len(folded) > 0 {
		agents := 0
		var size int64
		for _, lead := range folded {
			agents += 1 + len(u.state.MoveAlong(lead))
			size += u.moveFacts(lead, remEnv).CopySize()
		}
		what := kit.Plural(agents, "agent", "agents")
		if size > 0 {
			what += " · " + sizeWords(size)
		}
		row := uiview.ConfirmRow{Id: "move-folded", Kind: "Worktrees", Prose: true,
			Name: "+" + kit.Plural(len(folded), "worktree", "worktrees") + ", nothing to decide", What: what}
		for _, lead := range folded {
			if of, ok := manyReadOnRow(u.moveFacts(lead, remEnv)); ok {
				row.Reading, row.Wait = true, u.moveReadWait(lead, remEnv, of)
				row.What += " · reading " + map[core.MoveReadOf]string{
					core.MoveReadFiles:  "their files",
					core.MoveReadBranch: "their branches on " + to,
				}[of] + "…"
				break
			}
		}
		spec.Rows = append(spec.Rows, row)
	}
	from := "where they were"
	if len(froms) == 1 {
		for f := range froms {
			from = f
		}
	}
	setAside := "Then set the folders they leave on " + from + " aside"
	if len(froms) != 1 {
		setAside = "Then set the folders they leave aside"
	}
	removeRow := uiview.ConfirmRow{Id: "move-remove", Name: setAside, Prose: true, Tick: true, On: true,
		What: manyAsideKept(from, to)}
	asideWords := manyAsideTick(&removeRow, spec.Rows, leads, aside, ignored, from, to)
	spec.Rows = append(spec.Rows, stays...)
	if len(leads) > 0 {
		spec.Rows = append(spec.Rows, removeRow)
	}
	placeWhy := ""
	if h, ok := u.state.RemEnv(remEnv); ok && remEnv != "" {
		if sp, ok := u.state.Space(firstSpace(u, sel)); ok {
			placeWhy = u.state.RemEnvPlaceWhy(h, sp.ID, u.now)
		}
		if placeWhy != "" {
			spec.Off, spec.None = true, h.Name+" "+placeWhy
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-place", Name: h.Name, What: placeWhy, Prose: true,
				Block: &uiview.ConfirmBlock{Title: h.Name + " can't take them now", Text: sentences(h.Name+" "+placeWhy, []string{h.Name})}})
		}
	}
	switch {
	case len(leads) == 0 && !spec.Off:
		spec.Off, spec.None = true, "None of them can move to "+to
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-none", Name: spec.None, Prose: true,
			Block: &uiview.ConfirmBlock{Title: spec.None, Text: "Each row says why."}})
	case !ready && !spec.Off:
		spec.Off, spec.None, spec.NoneWaitsForRows = true, "Reading the worktrees…", true
	}
	groupMoveMany(&spec)
	spec.Sentences = func(s string) string { return sentences(s, moveNames(names(leads, u)...)) }
	ticks := ticksOf(spec.Rows)
	rewords := []func(on []bool) map[string]uiview.RowWords{}
	if asideWords != nil {
		rewords = append(rewords, asideWords(ticks))
	}
	for _, ign := range ignored {
		rewords = append(rewords, ign.rewordOf(ticks))
	}
	spec.Reword = mergeRewords(rewords...)
	spec.CmdsOf = func(on []bool, _ string) []core.Command {
		remove := ticks.on(on, "move-remove")
		var cmds []core.Command
		for _, lead := range leads {
			_, own, _, _ := u.state.Pane(lead)
			f := u.moveFacts(lead, remEnv)
			id, shown := blocks[lead]
			c := core.MoveAgent{PaneID: lead, RemEnv: remEnv, AskedBy: "the move sheet", RemoveThere: remove && len(aside[lead].keys) == 0,
				WithShells: ticks.on(on, "move-shells:"+id), Replace: ticks.on(on, "move-replace:"+id), EndTyped: ticks.on(on, "move-end-typed:"+id)}
			if len(f.There) > 0 && !c.Replace || beside[lead] {
				c.Branch, c.Replace = besideName(f, own.Branch), c.Replace && !beside[lead]
			}
			c.Restart = restarts[lead].picked(ticks, on)
			if shown {
				c.Ignored = ignored[lead].paths(ticks, on)
			} else {
				for _, ig := range f.Ignored {
					if !ig.Over {
						c.Ignored = append(c.Ignored, ig.Path)
					}
				}
			}
			cmds = append(cmds, c)
		}
		return cmds
	}
	many.drawn = strings.Join(drawn, ";") + "|" + strconv.FormatBool(ready) + "|" + placeWhy + "|" + strconv.Itoa(len(stays))
	ms.many = many
	return spec, ms
}

func names(leads []core.ID, u *UI) []string {
	var out []string
	for _, lead := range leads {
		_, own, _, _ := u.state.Pane(lead)
		out = append(out, own.DisplayName(), own.Branch, u.state.PlaceName(own.RemEnv))
		for i := range own.Tabs {
			for j := range own.Tabs[i].Panes {
				p := &own.Tabs[i].Panes[j]
				if ag, ok := u.state.AgentForPane(p.ID); ok {
					out = append(out, ag.Name, agentName(ag))
				}
			}
		}
	}
	return out
}

func firstSpace(u *UI, sel []core.Agent) core.ID {
	if len(sel) == 0 {
		return ""
	}
	return sel[0].SpaceID
}

func manyReadOnRow(f core.MoveFacts) (core.MoveReadOf, bool) {
	switch {
	case f.ReadRuns(core.MoveReadFiles):
		return core.MoveReadFiles, true
	case f.ThereReading || len(f.Reads) > 0 && f.ReadRuns(core.MoveReadBranch):
		return core.MoveReadBranch, true
	}
	return "", false
}

func manyFactsWords(f core.MoveFacts, rowed []string) string {
	if f.ReadRuns(core.MoveReadFiles) {
		return ""
	}
	var parts []string
	if n := len(f.Uncommitted); n > 0 {
		parts = append(parts, kit.Plural(n, "uncommitted file", "uncommitted files"))
	}
	var size int64
	k := 0
	for _, ig := range f.Ignored {
		if !ig.Over && !slices.Contains(rowed, ig.Path) {
			k++
			size += ig.Size
		}
	}
	if k > 0 {
		parts = append(parts, kit.Plural(k, "folder git ignores", "folders git ignores")+" ("+sizeWords(size)+")")
	}
	if len(parts) == 0 {
		return ""
	}
	return "takes " + strings.Join(parts, " and ")
}

func (u *UI) refreshMoveMany(d *dialogState) {
	ms := *d.moving
	if len(u.selectedAgents(ms.selected)) == 0 {
		u.CloseDialog()
		return
	}
	spec, next := u.moveManySpec(ms)
	if next.many.drawn == ms.many.drawn {
		return
	}
	d.confirm, d.moving = spec, &next
	d.confirmTicks(spec)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func ignoredKeysGo(f core.MoveFacts, remEnv core.ID) bool {
	return remEnv != "" && slices.ContainsFunc(f.Ignored, func(ig core.MoveIgnored) bool { return slices.Contains(f.Secrets, ig.Path) })
}

type manyAside struct {
	name, folder string
	keys, over   []string
	shown        bool
}

func manyAsideKept(from, to string) string {
	trash := "in bento's trash on " + from
	if from == "where they were" {
		trash = "in bento's trash where they were"
	}
	return "each once its agents run on " + to + "; kept 7 days " + trash + "; Restore, on each move's balloon and in Recent Tabs, brings one back"
}

func manyAsideTick(row *uiview.ConfirmRow, rows []uiview.ConfirmRow, leads []core.ID, aside map[core.ID]manyAside, ignored map[core.ID]movedIgnored, from, to string) func(t sheetTicks) func(on []bool) map[string]uiview.RowWords {
	var keyed []string
	var keys []string
	can := false
	for _, lead := range leads {
		a := aside[lead]
		if len(a.keys) > 0 {
			keyed = append(keyed, a.name)
			for _, k := range a.keys {
				if len(leads) > 1 {
					k += " in " + a.name
				}
				keys = append(keys, k)
			}
			continue
		}
		can = can || a.shown && len(ignored[lead].order) > 0 || len(a.over) > 0
	}
	if row.Greyed != "" {
		return nil
	}
	if len(keyed) == len(leads) && len(leads) > 0 {
		row.On = false
		if len(leads) == 1 {
			row.Greyed = core.KeysKeepFolderWhy(from, to, keys)
			return nil
		}
		row.Greyed = "The old folders stay on " + from + ": " + core.NamesAndMore(keys, 1) + " aren't sent to " + to + ", so the copies in them are the only ones"
		return nil
	}
	base := manyAsideKept(from, to)
	if len(keyed) == 1 {
		base += " · " + keyed[0] + "'s old folder stays: its files with keys or tokens aren't sent"
	} else if len(keyed) > 1 {
		base += " · the old folders of " + core.NamesAndMore(keyed, 2) + " stay: their files with keys or tokens aren't sent"
	}
	words := func(t sheetTicks, on []bool) string {
		var stays []string
		for _, lead := range leads {
			a := aside[lead]
			if len(a.keys) > 0 {
				continue
			}
			s := a.over
			if a.shown {
				s = ignored[lead].stays(t, on)
			}
			for _, p := range s {
				if len(leads) > 1 {
					p += " in " + a.name
				}
				stays = append(stays, p)
			}
		}
		if len(stays) == 0 {
			return base
		}
		return "with what stays in them: " + core.NamesAndMore(stays, 2) + " · " + base
	}
	row.What = words(ticksOf(rows), restOn(rows))
	if row.What != base {
		row.On = false
	}
	if !can {
		return nil
	}
	id, name := row.Id, row.Name
	return func(t sheetTicks) func(on []bool) map[string]uiview.RowWords {
		return func(on []bool) map[string]uiview.RowWords {
			return map[string]uiview.RowWords{id: {Name: name, What: words(t, on)}}
		}
	}
}
