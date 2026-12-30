package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) handRow(sc toolScope, kind core.ApprovalKind, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	switch kind {
	case core.KindOpenTab:
		return a.openTabRow(sc, row, p)
	case core.KindInterrupt:
		return a.interruptRow(sc, row, p)
	case core.KindCloseSpace:
		return a.closeSpaceRow(sc, row, p)
	case core.KindAddRemEnv:
		return a.addRemEnvRow(row, p)
	case core.KindRemoveRemEnv:
		return a.removeRemEnvRow(row, p)
	case core.KindUpdateRemEnv:
		return a.updateRemEnvRow(row, p)
	case core.KindSetRemEnvFolder:
		return a.setRemEnvFolderRow(row, p)
	case core.KindRemoveRemEnvServer:
		return a.removeRemEnvServerRow(sc, row, p)
	case core.KindRunOnMac:
		if p[core.RunParamWhat] == core.RunWhatCommand {
			row.Kind = core.KindRunOnMac
			return row, a.commandRow(&row)
		}
		return row, nil
	case core.KindMark, core.KindRestore:
		return row, nil
	}
	return row, fmt.Errorf("cannot stage %s", kind)
}

func (a *App) executeHand(sc toolScope, now time.Time, it core.ApprovalItem, done rowDone) {
	switch it.Kind {
	case core.KindRestore:
		a.executeRestore(sc, now, it, done)
	case core.KindAddRemEnv:
		a.executeAddRemEnv(it, done)
	case core.KindRemoveRemEnv:
		a.executeRemoveRemEnv(it, done)
	case core.KindUpdateRemEnv:
		a.executeUpdateRemEnv(it, done)
	case core.KindSetRemEnvFolder:
		a.executeSetRemEnvFolder(it, done)
	case core.KindRemoveRemEnvServer:
		a.executeRemoveRemEnvServer(sc, it, done)
	case core.KindRunOnMac:
		a.executeRunOnMac(now, it, done)
	case core.KindMark:
		a.executeMark(now, it, done)
	case core.KindOpenTab:
		a.executeOpenTab(sc, now, it, done)
	case core.KindInterrupt:
		ag, ok := a.State.Agent(core.ID(it.Param(core.InterruptParamAgent)))
		if !ok {
			done.onErr(errors.New("the agent is gone"))
			return
		}
		if ag.Status != core.Working && ag.Status != core.Blocked {
			done(rowResult{Note: a.tabTitle(ag.TabID) + "'s turn had ended already: nothing to stop"})
			return
		}
		if !a.interruptAgent(now, ag) {
			done.onErr(fmt.Errorf("%s's terminal isn't running: nothing to stop", a.tabTitle(ag.TabID)))
			return
		}
		done(rowResult{Note: "its turn stopped; the conversation stays, at its prompt"})
	case core.KindCloseSpace:
		id := core.ID(it.Param(core.CloseSpaceParam))
		sp, ok := a.State.Space(id)
		if !ok {
			done.onErr(errors.New("the space is gone"))
			return
		}
		if err := a.openEditors(sp); err != nil {
			done.onErr(err)
			return
		}
		if err := a.Dispatch(now, core.CloseSpace{ID: id}); err != nil {
			done.onErr(err)
			return
		}
		note := "closed; its files stay on disk"
		if grace := a.State.Settings.CloseGraceFor(); grace > 0 {
			note += " · Undo in its balloon for " + strconv.Itoa(int(grace/time.Second)) + " s, then restore brings it back"
		}
		done(rowResult{Note: note})
	default:
		done.onErr(fmt.Errorf("cannot run %s", it.Kind))
	}
}

func (a *App) handStillInScope(sc toolScope, it core.ApprovalItem) error {
	switch it.Kind {
	case core.KindOpenTab:
		if it.Param(core.TabParamWhat) == core.TabRecent {
			return nil
		}
		if w := it.Param(core.TabParamWhat); w == core.TabCommit || w == core.TabShow {
			return a.showStillThere(sc, it)
		}
		if it.Param(core.TabParamWhat) == core.TabRemEnvConversation {
			sp, _, ok := a.worktreeOf(core.ID(it.Param(remEnvConvParamWorktree)))
			if _, there := a.State.RemEnv(core.ID(it.Param(core.TabParamRemEnv))); !there || !ok || !sc.sees(sp.ID) {
				return errors.New("the remote environment or the conversation's worktree is gone")
			}
			return nil
		}
		if it.Param(core.TabParamWhat) == core.TabRemEnvAgent {
			sp, ok := a.State.Space(core.ID(it.Param(remEnvAgentParamSpace)))
			if _, there := a.State.RemEnv(core.ID(it.Param(core.TabParamRemEnv))); !there || !ok || !sc.sees(sp.ID) {
				return errors.New("the remote environment or the space is gone")
			}
			return nil
		}
		if isTerminalHome(it.Param(core.TabParamWorktree)) {
			return a.windowRefused(sc)
		}
		sp, _, ok := a.worktreeOf(core.ID(it.Param(core.TabParamWorktree)))
		if !ok || !sc.sees(sp.ID) {
			return errors.New("the worktree is gone")
		}
		return a.outsideNewAgent(sc, it)
	case core.KindInterrupt:
		ag, ok := a.State.Agent(core.ID(it.Param(core.InterruptParamAgent)))
		if !ok || !sc.sees(ag.SpaceID) {
			return errors.New("the agent is gone")
		}
		if a.outsideItsSpace(sc, ag.SpaceID) {
			return a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID))
		}
	case core.KindCloseSpace:
		sp, ok := a.State.Space(core.ID(it.Param(core.CloseSpaceParam)))
		if !ok || !sc.sees(sp.ID) {
			return errors.New("the space is gone")
		}
	case core.KindRemoveRemEnv, core.KindUpdateRemEnv, core.KindSetRemEnvFolder, core.KindRemoveRemEnvServer:
		if _, ok := a.State.RemEnv(core.ID(it.Param(core.RemEnvParamID))); !ok {
			return errors.New("the remote environment is gone")
		}
	case core.KindRunOnMac:
		if id := it.Param(core.RunParamWorktree); id != "" {
			sp, _, ok := a.worktreeOf(core.ID(id))
			if !ok || !sc.sees(sp.ID) {
				return errors.New("the worktree is gone")
			}
		}
		if it.Param(core.RunParamWhat) == core.RunWhatBento && sc.space != "" {
			return errors.New("bento's restart reaches every space: the user restarts it")
		}
	case core.KindMark:
		for _, m := range core.MarkPRs(it) {
			if !sc.sees(m.PR.SpaceID) {
				return errors.New("the space is gone")
			}
		}
	}
	return nil
}

func (a *App) interruptAgent(now time.Time, ag core.Agent) bool {
	if !a.sendInterrupt(ag.PaneID) {
		return false
	}
	a.apply(now, core.AgentInterrupted{AgentID: ag.ID})
	return true
}

func (a *App) sendInterrupt(pane core.ID) bool { return a.interruptNotSent(pane) == "" }

func (a *App) interruptNotSent(pane core.ID) string {
	s, ok := a.sessions.lookup(pane)
	if !ok || !(s.agent || a.agentPane(pane) || a.typedAgentPane(pane)) {
		return "bento holds no terminal of it"
	}
	took := func(sent bool, err error) string {
		switch {
		case err != nil:
			return err.Error()
		case !sent:
			return "its terminal took no key"
		}
		return ""
	}
	failed := func(err error) {
		why := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			why = "its server didn't answer in 5s"
		}
		a.post(func() {
			if st := a.State.MoveNowStateOf(pane, a.now()); st != core.MoveNowNone && st != core.MoveNowHeld {
				a.apply(a.now(), core.MoveEscNotSent{PaneID: pane, Why: why})
			}
		})
	}
	if th, ok := s.run.(interruptsThrough); ok {
		th.term.InterruptTurnThen(failed)
		return ""
	}
	if s.run != nil {
		return took(s.run.Interrupt())
	}
	t := s.terminal()
	if it, ok := t.(*interruptingTerminal); ok {
		it.InterruptTurnThen(failed)
		return ""
	}
	if t == nil {
		return "its terminal is closed"
	}
	if still, ok := t.(interface{ Still() bool }); ok && still.Still() {
		return "its program ended"
	}
	if stop, ok := t.(interface{ InterruptTurn() (bool, error) }); ok {
		return took(stop.InterruptTurn())
	}
	return took(t.SendKey(key.Event{Name: key.NameEscape, State: key.Press}, ""))
}

func (a *App) typedAgentPane(pane core.ID) bool {
	_, ok := a.State.AgentForPane(pane)
	return ok
}

func (a *App) agentPane(pane core.ID) bool {
	_, _, p, ok := a.State.Pane(pane)
	return ok && p.Kind == core.PaneAgent
}

func (a *App) interruptRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	ag, err := a.findAgent(sc, p[core.InterruptParamAgent])
	if err != nil {
		return row, err
	}
	name := a.tabTitle(ag.TabID)
	if ag.PaneID == sc.pane {
		return row, errors.New("that is you: your own turn stops when you end it")
	}
	if ag.Status != core.Working && ag.Status != core.Blocked {
		return row, fmt.Errorf("%s is %s, not in a turn: nothing to interrupt", name, ag.Status)
	}
	sp, wt := a.whereIs(ag)
	p[core.InterruptParamAgent] = string(ag.ID)
	p[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName() + " · " + ag.Status.String() + " now"
	row.Title, row.Verb = "Interrupt "+name+" in "+wt.DisplayName(), "Interrupt"
	row.Detail = "its turn stops, as Esc in its terminal; the conversation stays, at its prompt"
	if len(ag.Outbox) > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: plural(len(ag.Outbox), "message waits", "messages wait") + " for it: held until you send them, as after your own Esc"})
	}
	return row, nil
}

func (a *App) closeSpaceRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	sp, err := a.findSpace(sc, p[core.CloseSpaceParam])
	if err != nil {
		return row, err
	}
	if err := a.openEditors(sp); err != nil {
		return row, err
	}
	for _, wt := range sp.Worktrees {
		if wt.Changes.Committing() {
			return row, busyNow(fmt.Errorf("a commit is running in %s: close the space when it has ended", wt.DisplayName()))
		}
		if wt.Removing {
			return row, busyNow(fmt.Errorf("%s is being removed: close the space when that has ended", wt.DisplayName()))
		}
	}
	p[core.CloseSpaceParam] = string(sp.ID)
	var agents []string
	shells := 0
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, pane := range t.Panes {
				switch pane.Kind {
				case core.PaneAgent:
					name := t.Title
					if pane.ID == sc.pane {
						name += " (you)"
					}
					agents = append(agents, name+" in "+wt.DisplayName())
				case core.PaneShell:
					shells++
				}
			}
		}
	}
	where := sp.Name + " · " + plural(len(sp.Worktrees), "worktree", "worktrees")
	if shells > 0 {
		where += ", " + plural(shells, "shell", "shells")
	}
	p[core.HandParamWhere] = where + " · its files stay on disk"
	row.Title, row.Verb = "Close space "+sp.Name, "Close Space"
	row.Detail = "leaves bento with its worktrees, tabs and agents; nothing on disk changes"
	if len(agents) > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Warn: true, Text: strings.Join(agents, ", ") + " close with it"})
	}
	if says := core.WaitingGoesSays(a.State.WaitingIn(sp.Worktrees...), "the space"); says != "" {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Warn: true, Text: says})
	}
	after := "Undo in its balloon brings it back"
	if grace := a.State.Settings.CloseGraceFor(); grace > 0 {
		after += ", for " + strconv.Itoa(int(grace/time.Second)) + " s"
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: after})
	if a.outsideItsSpace(sc, sp.ID) {
		p[core.ParamReach] = core.ReachOutside
	}
	return row, nil
}

func (a *App) openEditors(sp core.Space) error {
	for _, wt := range sp.Worktrees {
		if a.Unsaved != nil {
			if files := a.Unsaved(wt.ID); len(files) > 0 {
				return busyNow(fmt.Errorf("%s has text typed in bento and not saved in %s (%s): ask the user to save or close it first, or to close the space themselves", sp.Name, wt.DisplayName(), strings.Join(files, ", ")))
			}
			continue
		}
		for _, t := range wt.Tabs {
			switch t.Kind() {
			case core.PaneEditor, core.PaneDiff:
				return busyNow(fmt.Errorf("%s has “%s” open in %s, which may hold unsaved text only the window can save: ask the user to close it first, or to close the space themselves", sp.Name, t.Title, wt.DisplayName()))
			}
		}
	}
	return nil
}

func (a *App) openTabRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	what := p[core.TabParamWhat]
	if what == core.TabRecent {
		return a.reopenRow(sc, row, p)
	}
	if what == core.TabRemEnvAgent {
		return a.remEnvAgentRow(sc, row, p)
	}
	if what == core.TabRemEnvConversation {
		return a.remEnvConversationRow(sc, row, p)
	}
	if what == core.TabCommit {
		return a.commitTabRow(sc, row, p)
	}
	if what == core.TabShow {
		return a.showRow(sc, row, p)
	}
	if what == core.TabWhatsNew {
		return a.whatsNewRow(row, p)
	}
	if what != core.TabShell && what != core.TabAgent {
		return row, fmt.Errorf("what is %s, %s, %s, %s, %s, %s, %s or %s, not %q", core.TabShell, core.TabAgent, core.TabRecent, core.TabRemEnvAgent, core.TabRemEnvConversation, core.TabCommit, core.TabShow, core.TabWhatsNew, what)
	}
	if p[core.TabParamFork] != "" {
		if what != core.TabAgent {
			return row, errors.New("fork is for an agent tab, not a shell")
		}
		return a.forkRow(sc, row, p)
	}
	if isTerminalHome(p[core.TabParamWorktree]) {
		return a.terminalTabRow(sc, row, p, what)
	}
	sp, wt, err := a.findWorktree(sc, p[core.TabParamWorktree])
	if err != nil {
		return row, err
	}
	if wt.Removing {
		return row, busyNow(fmt.Errorf("%s is being removed: nothing opens in it", wt.DisplayName()))
	}
	p[core.TabParamWorktree] = string(wt.ID)
	place := sp.Name + " / " + wt.DisplayName()
	if what == core.TabShell {
		for _, k := range []string{core.TabParamAgent, core.TabParamSandbox, "model", "effort", "prompt"} {
			if p[k] != "" {
				return row, fmt.Errorf("%s is for an agent tab, not a shell", k)
			}
		}
		dir := strings.Trim(filepath.ToSlash(filepath.Clean("/"+p[core.TabParamDir])), "/")
		if dir != "" {
			full := filepath.Join(expandHome(a.Files, wt.Path), filepath.FromSlash(dir))
			if st, err := a.Files.Stat(full); err != nil || !st.IsDir() {
				return row, fmt.Errorf("%s is no folder of %s", dir, wt.DisplayName())
			}
			place += " / " + dir
		}
		p[core.TabParamDir] = dir
		where, err := a.shellTabWhere(sp, wt, p[core.TabParamInSandbox] == "true")
		if err != nil {
			return row, err
		}
		p[core.HandParamWhere] = place + " · " + where
		row.Title, row.Verb = "Open a shell in "+wt.DisplayName(), "Open Shell"
		if dir != "" {
			row.Title += " / " + dir
		}
		if cmd := p[core.TabParamCommand]; cmd != "" {
			if strings.ContainsAny(cmd, "\r\n") {
				return row, errors.New("command is one line: it is typed at the prompt and not run, so a line break would run it")
			}
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Typed at its prompt, not run: it runs only when you press " + core.ReturnKey() + " there"})
			row.Editable = []string{core.TabParamCommand}
		}
		return row, nil
	}
	if p[core.TabParamDir] != "" || p[core.TabParamCommand] != "" || p[core.TabParamInSandbox] != "" {
		return row, errors.New("dir, command and in_sandbox are for a shell tab, not an agent")
	}
	word := p[core.TabParamAgent]
	cfg, _ := a.SpaceConfig(sp.Path)
	ownKind := a.State.AgentTypeOf(cfg.Agent.Command)
	if word == ownKind.Name() {
		word = ""
	}
	name := a.State.AgentTypeName(ownKind)
	_, builtIn := core.ModelsOf(ownKind)
	if word != "" {
		found, _ := a.InstalledAgents()
		i := slices.IndexFunc(found, func(f core.FoundAgent) bool { return f.Word == word && f.Installed() })
		if i < 0 || !a.State.AgentOffered(word) {
			var words []string
			for _, f := range found {
				if f.Installed() && a.State.AgentOffered(f.Word) {
					words = append(words, f.Word)
				}
			}
			return row, fmt.Errorf("agent %q isn't one this Mac offers (New Agent Tab with… lists %s)", word, strings.Join(words, ", "))
		}
		name = found[i].Name
		builtIn = found[i].BuiltIn
	}
	if err := checkTabModel(p, name, builtIn); err != nil {
		return row, err
	}
	p[core.TabParamAgent] = word
	picked := sp.Sandbox
	h, onRemEnv := a.State.RemEnv(wt.RemEnv)
	if key := p[core.TabParamSandbox]; onRemEnv && key != "" && key != core.SandboxDocker.Key() {
		return row, errors.New(core.RemEnvSandboxWhy(h) + ": leave sandbox out")
	}
	if word != "" && !onRemEnv && sp.Sandbox.On() && !core.AgentRunsIn(word, sp.Sandbox.Type) {
		p[core.TabParamSandbox] = core.SandboxNone.Key()
	}
	if key := p[core.TabParamSandbox]; key != "" {
		t, ok := core.SandboxTypeByKey(key)
		if !ok {
			return row, fmt.Errorf("sandbox is none, mac, docker or vm, not %q", key)
		}
		picked = sandbox.Pick(sp.Sandbox, t, a.State.Sandboxing.UsualNetwork)
		if t == sp.Sandbox.Type {
			p[core.TabParamSandbox] = ""
		}
	}
	runs := sandboxWords(picked.Type)
	if onRemEnv {
		picked.Type, runs = core.SandboxDocker, "in Docker on "+h.Name
	}
	if err := a.noWriteUp(sc, sandbox.Rank(picked), "an agent "+runs); err != nil {
		return row, err
	}
	beside := ""
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt.ID {
			beside = " beside " + a.tabTitle(ag.TabID)
			break
		}
	}
	p[core.HandParamWhere] = place + " · " + name + " " + runs + " · a new conversation"
	row.Title, row.Verb = "Open "+name+beside+" in "+wt.DisplayName(), "Open Agent"
	row.Editable = []string{"model", "effort", core.TabParamAgent, core.TabParamSandbox, "prompt"}
	core.UnmarkLooserSandbox(p)
	if sandbox.Rank(picked) < sandbox.Rank(sp.Sandbox) {
		core.MarkLooserSandbox(p, sp.Name, sp.Sandbox.Type, picked.Type, core.LooserUntilTabCloses)
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: "Runs " + sandboxWords(picked.Type) + ", less isolated than " + sp.Name + "'s " + sp.Sandbox.Type.Name() + ": this tab only, until it is restarted in its sandbox"})
	}
	return row, nil
}

func checkTabModel(p map[string]string, name string, takesModel bool) error {
	model := strings.TrimSpace(p["model"])
	p["model"] = model
	if err := core.CheckEffort(p["effort"]); err != nil {
		return err
	}
	if model == "" {
		return nil
	}
	if err := core.CheckModel(model); err != nil {
		return err
	}
	if !takesModel {
		return fmt.Errorf("bento passes no model to %s: its own settings pick it; leave model out", name)
	}
	return nil
}

func sandboxWords(t core.SandboxType) string {
	if t == core.SandboxNone {
		return "with no sandbox"
	}
	return "in " + t.Name()
}

func (a *App) reopenRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	r, err := a.closedTab(sc, p[core.TabParamRecent])
	if err != nil {
		return row, err
	}
	sp, wt, _ := a.worktreeOf(r.WorktreeID)
	p[core.TabParamRecent] = string(r.TabID)
	p[core.TabParamWorktree] = string(r.WorktreeID)
	where := sp.Name + " / " + wt.DisplayName()
	switch r.Kind {
	case core.PaneAgent:
		where += " · resumes its conversation"
	default:
		where += " · a new shell where it was"
	}
	p[core.HandParamWhere] = where
	row.Title, row.Verb = "Reopen “"+r.Title+"” in "+wt.DisplayName(), "Reopen"
	return row, nil
}

func (a *App) closedTab(sc toolScope, ref string) (core.RecentTab, error) {
	ref = strings.TrimSpace(ref)
	var found []core.RecentTab
	for _, r := range a.State.Recent {
		if !r.Closed || !sc.allows(r.SpaceID) {
			continue
		}
		if _, _, ok := a.worktreeOf(r.WorktreeID); !ok {
			continue
		}
		if string(r.TabID) == ref {
			return r, nil
		}
		if strings.EqualFold(r.Title, ref) {
			found = append(found, r)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return core.RecentTab{}, fmt.Errorf("no closed tab %q: restore without an item lists what can come back", ref)
	}
	return core.RecentTab{}, fmt.Errorf("%d closed tabs are called %q; pass the id (restore lists them)", len(found), ref)
}

func (a *App) executeOpenTab(sc toolScope, now time.Time, it core.ApprovalItem, done rowDone) {
	p := it.Params
	if p[core.TabParamFork] != "" {
		a.executeFork(now, it, done)
		return
	}
	if p[core.TabParamWhat] == core.TabRemEnvAgent {
		a.executeRemEnvAgentTab(now, it, done)
		return
	}
	if p[core.TabParamWhat] == core.TabRemEnvConversation {
		a.executeRemEnvConversationTab(it, done)
		return
	}
	if p[core.TabParamWhat] == core.TabCommit {
		a.executeCommitTab(now, it, done)
		return
	}
	if p[core.TabParamWhat] == core.TabShow {
		a.executeShow(now, it, done)
		return
	}
	if p[core.TabParamWhat] == core.TabWhatsNew {
		a.executeWhatsNewTab(now, done)
		return
	}
	if isTerminalHome(p[core.TabParamWorktree]) {
		a.executeTerminalTab(now, it, done)
		return
	}
	wtID := core.ID(p[core.TabParamWorktree])
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		done.onErr(errors.New("the worktree is gone"))
		return
	}
	before := tabIDs(wt)
	var cmd core.Command
	switch p[core.TabParamWhat] {
	case core.TabRecent:
		cmd = core.ReopenTab{ID: core.ID(p[core.TabParamRecent])}
	case core.TabShell:
		c := core.NewTab{WorktreeID: wtID, Kind: core.PaneShell, InSandbox: p[core.TabParamInSandbox] == "true", Background: p["open"] != "true"}
		if d := p[core.TabParamDir]; d != "" {
			c.Dir = filepath.Join(wt.Path, filepath.FromSlash(d))
		}
		cmd = c
	default:
		c := core.NewTab{WorktreeID: wtID, Kind: core.PaneAgent, Agent: p[core.TabParamAgent], Model: p["model"], Effort: p["effort"], Prompt: p["prompt"], Background: p["open"] != "true"}
		if key := p[core.TabParamSandbox]; key != "" {
			t, _ := core.SandboxTypeByKey(key)
			c.Sandbox = &t
		}
		cmd = c
	}
	if err := a.Dispatch(now, cmd); err != nil {
		done.onErr(err)
		return
	}
	_, wt, _ = a.worktreeOf(wtID)
	var opened core.Tab
	for _, t := range wt.Tabs {
		if !slices.Contains(before, t.ID) || t.ID == core.ID(p[core.TabParamRecent]) {
			opened = t
		}
	}
	out := map[string]string{"tab": string(opened.ID)}
	note := "opened “" + opened.Title + "” in " + wt.DisplayName()
	if p[core.TabParamWhat] == core.TabShell && len(opened.Panes) > 0 {
		out["shell"] = string(opened.Panes[0].ID)
		if text := p[core.TabParamCommand]; text != "" {
			if a.typeAtPrompt(now, opened.Panes[0].ID, text) {
				note += ", “" + text + "” typed at its prompt, not run"
			}
		}
	}
	for _, ag := range a.State.Agents {
		if ag.TabID == opened.ID {
			out["agent"] = string(ag.ID)
			if why := a.startSignedOut(ag.PaneID); why != "" {
				note += ". " + why
			}
		}
	}
	done(rowResult{Out: out, Note: note})
}

func tabIDs(wt core.Worktree) []core.ID {
	out := make([]core.ID, 0, len(wt.Tabs))
	for _, t := range wt.Tabs {
		out = append(out, t.ID)
	}
	return out
}

type arrangeArgs struct {
	Action   string `json:"action"`
	Tab      string `json:"tab"`
	Agent    string `json:"agent"`
	Space    string `json:"space"`
	Worktree string `json:"worktree"`
	To       int    `json:"to"`
	Dir      string `json:"dir"`
	Window   string `json:"window"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Share    int    `json:"share"`
	Axis     string `json:"axis"`
}

func (a *App) splitDirOf(t core.Tab, pane core.ID) (core.SplitDir, string) {
	var w, h int
	if px, ok := a.paneTerminal(pane).(interface{ PixelSize() (int, int) }); ok {
		w, h = px.PixelSize()
	}
	if w <= 0 || h <= 0 {
		return core.SplitH, ": it hasn't been on screen yet, so its shape isn't known"
	}
	if t.Zoomed {
		return t.SplitDirIn(core.Rect{W: float64(w), H: float64(h)}, pane), ", along its longer side"
	}
	return core.SplitDirFor(float64(w), float64(h)), ", along its longer side"
}

func (a *App) paneTerminal(pane core.ID) agents.Terminal {
	if s, ok := a.sessions.lookup(pane); ok {
		return s.terminal()
	}
	if st, ok := a.boot.stills[pane]; ok && st != nil {
		return st
	}
	return nil
}

func (a *App) arrange(raw []byte) (any, error) {
	var args arrangeArgs
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	now := a.now()
	tab := func() (core.Worktree, core.Tab, error) {
		id, _, err := a.tabRef(allSpaces, args.Agent, args.Tab)
		if err != nil {
			return core.Worktree{}, core.Tab{}, err
		}
		_, wt, t, _ := a.tabWhere(allSpaces, id)
		return wt, t, nil
	}
	switch args.Action {
	case "move_tab":
		wt, t, err := tab()
		if err != nil {
			return nil, err
		}
		if args.To < 1 || args.To > len(wt.Tabs) {
			return nil, fmt.Errorf("to is 1 to %d: %s's tabs", len(wt.Tabs), wt.DisplayName())
		}
		from := slices.IndexFunc(wt.Tabs, func(x core.Tab) bool { return x.ID == t.ID })
		if err := a.Dispatch(now, core.MoveTab{ID: t.ID, Delta: args.To - 1 - from}); err != nil {
			return nil, err
		}
		return fmt.Sprintf("Moved “%s” to place %d of %s's tabs.", t.Title, args.To, wt.DisplayName()), nil
	case "move_space":
		sp, err := a.findSpace(allSpaces, args.Space)
		if err != nil {
			return nil, err
		}
		if args.To < 1 || args.To > len(a.State.Spaces) {
			return nil, fmt.Errorf("to is 1 to %d: the spaces", len(a.State.Spaces))
		}
		from := slices.IndexFunc(a.State.Spaces, func(x core.Space) bool { return x.ID == sp.ID })
		if err := a.Dispatch(now, core.MoveSpace{ID: sp.ID, Delta: args.To - 1 - from}); err != nil {
			return nil, err
		}
		return fmt.Sprintf("Moved %s to place %d of the spaces.", sp.Name, args.To), nil
	case "move_worktree":
		sp, wt, err := a.findWorktree(allSpaces, args.Worktree)
		if err != nil {
			return nil, err
		}
		sib := core.WorktreeSiblings(&sp, wt.ID)
		if sib == nil {
			return nil, fmt.Errorf("%s is %s's main checkout: it stays first", wt.DisplayName(), sp.Name)
		}
		first := 1
		if !slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.ID == wt.Parent }) {
			first = 2
		}
		last := first + len(sib) - 1
		if args.To < first || args.To > last {
			return nil, fmt.Errorf("to is %d to %d: the worktrees beside %s in %s", first, last, wt.DisplayName(), sp.Name)
		}
		from := slices.Index(sib, wt.ID)
		if err := a.Dispatch(now, core.MoveWorktree{ID: wt.ID, Delta: args.To - first - from}); err != nil {
			return nil, err
		}
		return fmt.Sprintf("Moved %s to place %d of %s's worktrees beside it.", wt.DisplayName(), args.To, sp.Name), nil
	case "split":
		_, t, err := tab()
		if err != nil {
			return nil, err
		}
		pane := t.Active()
		dirs := map[string]core.SplitDir{"right": core.SplitH, "down": core.SplitV}
		dir, ok := dirs[args.Dir]
		how := ""
		switch {
		case args.Dir == "":
			dir, how = a.splitDirOf(t, pane.ID)
		case !ok:
			return nil, errors.New("dir is right or down, or left out to split along the pane's longer side")
		}
		if err := a.Dispatch(now, core.SplitPane{PaneID: pane.ID, Dir: dir, Kind: core.PaneShell}); err != nil {
			return nil, err
		}
		way := map[core.SplitDir]string{core.SplitH: "right", core.SplitV: "down"}[dir]
		return fmt.Sprintf("Split “%s” %s with a new shell%s.", t.Title, way, how), nil
	case "zoom":
		_, t, err := tab()
		if err != nil {
			return nil, err
		}
		if len(t.Panes) < 2 {
			return nil, fmt.Errorf("“%s” has one pane: nothing to zoom", t.Title)
		}
		if err := a.Dispatch(now, core.ToggleZoom{TabID: t.ID}); err != nil {
			return nil, err
		}
		return fmt.Sprintf("Toggled the zoom of “%s”.", t.Title), nil
	case "resize":
		if args.Window != "" {
			return a.resizeWindow(now, args)
		}
		_, t, err := tab()
		if err != nil {
			return nil, err
		}
		return a.resizePane(now, t, args)
	}
	return nil, errors.New("action is move_tab, move_space, move_worktree, split, zoom or resize")
}

func cutNote(asked, got int, unit, bound string) string {
	if asked == got {
		return ""
	}
	return fmt.Sprintf(" You asked for %d%s; %s, so it ended at %d%s.", asked, unit, bound, got, unit)
}

func (a *App) resizeWindow(now time.Time, args arrangeArgs) (any, error) {
	w, ok := core.FindSizedWindow(args.Window)
	if !ok {
		names := make([]string, 0, len(core.SizedWindows))
		for _, k := range core.SizedWindows {
			names = append(names, k.Title)
		}
		return nil, fmt.Errorf("window is one of %s", strings.Join(names, ", "))
	}
	c := a.State.WindowColumnOf(w)
	if !c.Open {
		return nil, core.ErrWindowClosed(w.Title)
	}
	if c.InRow {
		return a.resizeRow(now, c, args)
	}
	if args.Width <= 0 && args.Height <= 0 {
		return nil, errors.New("resize a window with width (dp, the column's) or height (dp, a column's upper window's)")
	}
	if args.Width > 0 && args.Height > 0 {
		return nil, errors.New("resize sets one size at a time: width or height")
	}
	if args.Width > 0 {
		got := core.ClampSidebarWidth(c.Right, args.Width)
		if err := a.Dispatch(now, core.SetColumnWidth(c.Right, got)); err != nil {
			return nil, err
		}
		least, most := core.ClampSidebarWidth(c.Right, 0), core.ClampSidebarWidth(c.Right, 1<<20)
		bound := fmt.Sprintf("a drag keeps a column between %d and %d", least, most)
		return fmt.Sprintf("%s's column is now %d dp wide.%s It shows less where the screen has no room for it.", w.Title, got, cutNote(args.Width, got, " dp", bound)), nil
	}
	if !c.Upper {
		if c.Other == "" {
			return nil, fmt.Errorf("%s is alone in its column: it fills it, there is no line to move", w.Title)
		}
		return nil, fmt.Errorf("%s is the column's lower window: it takes what the upper one leaves. Set %s's height instead", w.Title, c.Other)
	}
	if c.Other == "" {
		return nil, fmt.Errorf("%s is alone in its column: it fills it, there is no line to move. Open another window in the column first", w.Title)
	}
	got := core.ClampTopHeight(args.Height)
	if err := a.Dispatch(now, core.SetColumnTopHeight(c.Right, got)); err != nil {
		return nil, err
	}
	bound := "a window is at least 1 dp tall"
	return fmt.Sprintf("%s is now %d dp tall, %s under it.%s It shows less where the column has no room for it.", w.Title, got, c.Other, cutNote(args.Height, got, " dp", bound)), nil
}

func (a *App) resizeRow(now time.Time, c core.WindowColumn, args arrangeArgs) (any, error) {
	title := c.Window.Title
	how := "resize it with axis height (the row's share of the window's height) or width (its share of the row beside the other window), and share in percent, 1 to 99"
	if args.Width > 0 || args.Height > 0 || args.Share <= 0 || args.Axis != "width" && args.Axis != "height" {
		return nil, fmt.Errorf("%s is in the bottom row, sized by share, not in dp: %s", title, how)
	}
	got := min(max(args.Share, 1), 99)
	cut := cutNote(args.Share, got, "%", "a share is between 1% and 99%")
	if args.Axis == "height" {
		if err := a.Dispatch(now, core.SetBottomRowHeight{Share: got * core.MaxBottomRowShare / 100}); err != nil {
			return nil, err
		}
		return fmt.Sprintf("The bottom row, with %s, now has %d%% of the window's height.%s It shows less where the screen has no room for it.", title, got, cut), nil
	}
	if c.Other == "" {
		return nil, fmt.Errorf("%s is alone in the bottom row: it fills its width, there is no line to move. Set the row's height (axis height) instead", title)
	}
	left := got
	if c.Dock == core.DockBottomRight {
		left = 100 - got
	}
	if err := a.Dispatch(now, core.SetBottomRowSplit{Share: left * core.MaxBottomRowShare / 100}); err != nil {
		return nil, err
	}
	return fmt.Sprintf("%s now has %d%% of the bottom row's width, %s beside it.%s It shows less where the row has no room for it.", title, got, c.Other, cut), nil
}

func (a *App) resizePane(now time.Time, t core.Tab, args arrangeArgs) (any, error) {
	if len(t.Panes) < 2 {
		return nil, fmt.Errorf("“%s” has one pane: split it first, or name a tool window", t.Title)
	}
	if t.Zoomed {
		return nil, fmt.Errorf("“%s” is zoomed to one pane: zoom it back first, then resize", t.Title)
	}
	horizontal := args.Axis != "height"
	if args.Axis != "width" && args.Axis != "height" {
		return nil, errors.New("axis is width (the line between panes side by side) or height (the line between panes one above the other)")
	}
	if args.Share <= 0 {
		return nil, errors.New("share is the front pane's share of the split in percent, 1 to 99")
	}
	pane := t.Active()
	layout := t.LayoutOrDefault()
	path, kid, ok := core.PaneSplit(layout, pane.ID, horizontal)
	if !ok {
		return nil, fmt.Errorf("“%s” has no line along its %s: its panes are not split that way", t.Title, args.Axis)
	}
	ratio := core.ClampSplitRatio(core.SplitRatioFor(float64(args.Share)/100, kid))
	if err := a.Dispatch(now, core.ResizeSplit{TabID: t.ID, Path: path, Ratio: ratio}); err != nil {
		return nil, err
	}
	got := int(math.Round(core.PaneShare(ratio, kid) * 100))
	least := int(math.Round(core.MinSplitRatio * 100))
	most := int(math.Round(core.MaxSplitRatio * 100))
	bound := fmt.Sprintf("a drag keeps a pane between %d%% and %d%%", least, most)
	return fmt.Sprintf("“%s”'s front pane now has %d%% of the %s.%s It shows less where the panes have no room for it.", t.Title, got, args.Axis, cutNote(args.Share, got, "%", bound)), nil
}

func (a *App) shellTabWhere(sp core.Space, wt core.Worktree, inSandbox bool) (string, error) {
	if wt.RemEnv != "" {
		h, ok := a.State.RemEnv(wt.RemEnv)
		if !ok {
			return "", fmt.Errorf("%s's remote environment is gone", wt.DisplayName())
		}
		if inSandbox {
			return "a shell in a container like its agents' on " + h.Name, nil
		}
		who := ""
		if h.Facts.Account != "" {
			who = ", as " + h.Facts.Account
		}
		return "a shell on " + h.Name + who + ", outside every container", nil
	}
	if inSandbox {
		if !sp.Sandbox.On() {
			return "", fmt.Errorf("%s has no sandbox to open a shell in", sp.Name)
		}
		return "a shell in " + sp.Name + "'s sandbox, with the agent's mounts, network and secrets", nil
	}
	return "a shell on your Mac, as you, outside every sandbox", nil
}
