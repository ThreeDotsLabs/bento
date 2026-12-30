package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/compose"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type BentoUpdates interface {
	Snapshot() selfupdate.Status
	Start()
}

type runArgs struct {
	What     string   `json:"what"`
	Worktree string   `json:"worktree"`
	File     string   `json:"file"`
	Service  string   `json:"service"`
	Op       string   `json:"op"`
	Shell    string   `json:"shell"`
	Notice   string   `json:"notice"`
	Language string   `json:"language"`
	Path     string   `json:"path"`
	Runtime  string   `json:"runtime"`
	When     string   `json:"when"`
	Why      string   `json:"why"`
	Ref      string   `json:"ref"`
	Command  string   `json:"command"`
	In       string   `json:"in"`
	Also     string   `json:"also"`
	After    []string `json:"after"`
}

func errNotNamed(what string) error {
	return fmt.Errorf("%s isn't a command bento names: run_on_mac runs only what exists by name (the space's run:, a compose file's services, a shell's earlier command, a failed git command, a language server, bento's Update and Restart), never text you write. "+
		"For a command the project needs, propose it as the space's run: (propose_settings, key run) or run it yourself in your terminal; call run_on_mac without what for what is named now", what)
}

func (a *App) runOnMac(now time.Time, caller coreCaller, raw json.RawMessage, command *core.BentoCommand) (core.ApprovalItem, string, error) {
	var args runArgs
	if err := decode(raw, &args); err != nil {
		return core.ApprovalItem{}, "", err
	}
	sc := a.scopeOf(caller)
	if args.What == core.RunWhatCommand {
		p := map[string]string{core.RunParamWhat: args.What, core.HandParamWhy: args.Why}
		row := core.ApprovalItem{Kind: core.KindRunOnMac, Params: p, Replaces: args.Ref, After: args.After}
		return row, "", a.stageCommand(caller, &row, args)
	}
	if strings.TrimSpace(args.Command) != "" {
		return core.ApprovalItem{}, "", errNotNamed("“" + strings.TrimSpace(args.Command) + "”")
	}
	if args.What == "" {
		return core.ApprovalItem{}, a.namedCommands(sc), nil
	}
	p := map[string]string{core.RunParamWhat: args.What}
	row := core.ApprovalItem{Kind: core.KindRunOnMac, Params: p, Replaces: args.Ref, After: args.After}
	if why := strings.TrimSpace(args.Why); why != "" {
		p[core.HandParamWhy] = why
	}
	var err error
	switch args.What {
	case core.RunWhatRun, core.RunWhatStop:
		err = a.runCommandRow(sc, &row, args)
	case core.RunWhatCompose:
		err = a.composeRow(sc, &row, args)
	case core.RunWhatAgain:
		err = a.runAgainRow(sc, &row, args)
	case core.RunWhatGit:
		err = a.gitTerminalRow(sc, &row, args)
	case core.RunWhatServer:
		err = a.serverRow(sc, &row, args)
	case core.RunWhatBento:
		err = a.bentoRow(sc, &row, args, command)
	default:
		return row, "", errNotNamed("what “" + args.What + "”")
	}
	if err != nil {
		return row, "", err
	}
	if w := a.rowWaits(row); w != nil && !a.allowStaged(caller, nil, w.SpaceID) {
		return row, "", toolWaits{w}
	}
	if args.What != core.RunWhatBento {
		p[core.HandParamWhere] += " · " + core.AsYouOnTheMac
	}
	return row, "", nil
}

type coreCaller = core.ID

func (a *App) runWorktree(sc toolScope, row *core.ApprovalItem, ref string) (core.Space, core.Worktree, error) {
	if strings.TrimSpace(ref) == "" {
		if _, wt, _, ok := a.State.Pane(sc.pane); ok {
			ref = string(wt.ID)
		}
	}
	sp, wt, err := a.findWorktree(sc, ref)
	if err != nil {
		return sp, wt, err
	}
	row.Params[core.RunParamWorktree] = string(wt.ID)
	row.Params[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName()
	if a.outsideItsSpace(sc, sp.ID) {
		row.Params[core.ParamReach] = core.ReachOutside
	}
	return sp, wt, nil
}

func (a *App) runCommandRow(sc toolScope, row *core.ApprovalItem, args runArgs) error {
	sp, wt, err := a.runWorktree(sc, row, args.Worktree)
	if err != nil {
		return err
	}
	if sp.Run == "" {
		return fmt.Errorf("%s has no run command: %s", sp.Name, errNotNamed("a run").Error())
	}
	row.Params[core.RunParamCommand] = sp.Run
	if args.What == core.RunWhatStop {
		if !a.runRunning(wt) {
			return fmt.Errorf("nothing runs in %s's Run tab", wt.DisplayName())
		}
		row.Title, row.Verb = "Stop “"+sp.Run+"” in "+wt.DisplayName(), "Stop"
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Ends it as the Run tab's Stop does: asked to end, killed after " + strconv.Itoa(int(runStopGrace/time.Second)) + " s"})
		return nil
	}
	row.Title, row.Verb = "Run “"+sp.Run+"” in "+wt.DisplayName(), "Run"
	if a.runRunning(wt) {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: "It runs already: Run ends it and starts it again in its tab"})
	}
	if sc := worktreeScript(a.Files, sp, core.ScriptRun); !sc.Mine && strings.TrimSpace(sc.Text) == strings.TrimSpace(sp.Run) {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "The project's command: its first run on this Mac still asks you for its exact text"})
	}
	return nil
}

func (a *App) runRunning(wt core.Worktree) bool {
	t := core.RunTabOf(&wt)
	if t == nil || len(t.Panes) == 0 {
		return false
	}
	s, ok := a.sessions.lookup(t.Panes[0].ID)
	if !ok {
		return false
	}
	_, exited := s.term.ExitCode()
	return !exited
}

func (a *App) composeRow(sc toolScope, row *core.ApprovalItem, args runArgs) error {
	_, wt, err := a.runWorktree(sc, row, args.Worktree)
	if err != nil {
		return err
	}
	ops := []string{string(compose.OpUp), string(compose.OpStart), string(compose.OpStop), string(compose.OpRestart), string(compose.OpDown)}
	if !slices.Contains(ops, args.Op) {
		return fmt.Errorf("op is %s, not %q", strings.Join(ops, ", "), args.Op)
	}
	v := a.Compose(wt.ID)
	if !v.Loaded {
		return fmt.Errorf("bento is still reading %s's compose files: call run_on_mac again in a moment", wt.DisplayName())
	}
	if len(v.Stacks) == 0 {
		return fmt.Errorf("%s has no compose file bento lists: %s", wt.DisplayName(), errNotNamed("a compose command"))
	}
	i := slices.IndexFunc(v.Stacks, func(s compose.Stack) bool { return s.File.Path == strings.TrimPrefix(args.File, "./") })
	if args.File == "" && len(v.Stacks) == 1 {
		i = 0
	}
	if i < 0 {
		var files []string
		for _, s := range v.Stacks {
			files = append(files, s.File.Path)
		}
		return fmt.Errorf("file is one of %s (the Compose window's)", strings.Join(files, ", "))
	}
	st := v.Stacks[i]
	if args.Service != "" {
		if args.Op == string(compose.OpUp) || args.Op == string(compose.OpDown) {
			return fmt.Errorf("%s is the whole file's: leave service out", args.Op)
		}
		if !slices.ContainsFunc(st.Containers, func(c compose.Container) bool { return c.Service == args.Service }) {
			var names []string
			for _, c := range st.Containers {
				if !slices.Contains(names, c.Service) {
					names = append(names, c.Service)
				}
			}
			return fmt.Errorf("%s has no service %q with a container (%s): %s", st.File.Path, args.Service, cmp.Or(strings.Join(names, ", "), "none made yet: up the file first"), "service names what the Compose window lists")
		}
	}
	root := expandHome(a.Files, wt.Path)
	cmd := "docker " + strings.Join(compose.Args(root, st.File, compose.Op(args.Op), args.Service, st.Profiles), " ")
	row.Params[core.RunParamFile], row.Params[core.RunParamService], row.Params[core.RunParamOp] = st.File.Path, args.Service, args.Op
	row.Params[core.RunParamCommand] = cmd
	what := st.File.Path
	if args.Service != "" {
		what = args.Service + " of " + st.File.Path
	}
	row.Title, row.Verb = "docker compose "+args.Op+" "+what+" in "+wt.DisplayName(), "Run"
	if args.Op == string(compose.OpDown) {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: "Down removes the containers, and what they kept outside a volume"})
	}
	return nil
}

func (a *App) runAgainRow(sc toolScope, row *core.ApprovalItem, args runArgs) error {
	id := core.ID(strings.TrimSpace(args.Shell))
	sp, wt, p, ok := a.State.Pane(id)
	if !ok {
		if t, tok := a.paneOfTab(id); tok {
			sp, wt, p, ok = a.State.Pane(t)
		}
	}
	if !ok || !sc.allows(sp.ID) || p.Kind != core.PaneShell && p.Kind != core.PaneRun {
		return fmt.Errorf("no shell %q (list_worktrees lists them)", args.Shell)
	}
	if p.Ended == nil || p.Ended.Line == "" {
		return fmt.Errorf("that shell has no earlier command bento saw end: %s", errNotNamed("a command"))
	}
	row.Params[core.RunParamShell] = string(p.ID)
	row.Params[core.RunParamCommand] = p.Ended.Line
	row.Params[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName() + " · its shell “" + a.tabTitleOfPane(p.ID) + "”"
	row.Title, row.Verb = "Run “"+p.Ended.Line+"” again in "+wt.DisplayName(), "Run Again"
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Typed at the shell's prompt when it is empty; else it waits in the tab for you, as Run Again does"})
	if a.outsideItsSpace(sc, sp.ID) {
		row.Params[core.ParamReach] = core.ReachOutside
	}
	return nil
}

func (a *App) paneOfTab(tab core.ID) (core.ID, bool) {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == tab && len(t.Panes) > 0 {
					return t.Active().ID, true
				}
			}
		}
	}
	return "", false
}

func (a *App) tabTitleOfPane(pane core.ID) string {
	if t, ok := a.State.TabOfPane(pane); ok {
		return t.Title
	}
	return ""
}

func (a *App) gitTerminalCommand(cmd core.Command) (string, core.ID, error) {
	switch c := cmd.(type) {
	case core.PushInTerminal:
		_, wt, ok := a.worktreeOf(c.WorktreeID)
		if !ok {
			return "", "", errors.New("the worktree is gone")
		}
		line := "git push -u origin " + shellQuoteApp(wt.Branch)
		if c.Force {
			line = "git push -u --force-with-lease origin " + shellQuoteApp(wt.Branch)
		}
		return line, wt.ID, nil
	case core.CreateInTerminal:
		sp, ok := a.State.Space(c.SpaceID)
		if !ok || len(sp.Worktrees) == 0 {
			return "", "", errors.New("the space is gone")
		}
		settings, err := a.worktreeSettings(sp)
		if err != nil {
			return "", "", err
		}
		dir := expandHome(a.Files, sp.Path)
		line, err := a.Worktrees.CreateCommand(dir, worktree.CreateOptions{Branch: c.Branch, Base: c.Base, Existing: worktree.BranchExists(a.gitAt(dir), c.Branch), Settings: settings})
		return line, sp.Worktrees[0].ID, err
	case core.RemoveInTerminal:
		sp, wt, ok := a.worktreeOf(c.ID)
		if !ok {
			return "", "", errors.New("the worktree is gone")
		}
		if wt.Removing {
			return "", "", errors.New("a removal of " + wt.DisplayName() + " is running: wait for its balloon")
		}
		settings, err := a.worktreeSettings(sp)
		if err != nil {
			return "", "", err
		}
		line := a.Worktrees.RemoveCommand(expandHome(a.Files, sp.Path), worktree.RemoveOptions{Branch: wt.Branch, Path: expandHome(a.Files, wt.Path), DeleteBranch: c.DeleteBranch, Settings: settings})
		return line, wt.ID, nil
	}
	return "", "", errors.New("not a git command")
}

func (a *App) gitFailures(sc toolScope) []gitFailure {
	var out []gitFailure
	for _, n := range a.State.Notices {
		for _, act := range n.Actions {
			if act.Label != "Run in Terminal" {
				continue
			}
			line, wt, err := a.gitTerminalCommand(act.Cmd)
			if err != nil {
				continue
			}
			if sp, _, ok := a.worktreeOf(wt); ok && sc.allows(sp.ID) {
				out = append(out, gitFailure{notice: n, cmd: act.Cmd, line: line, wt: wt})
			}
		}
	}
	return out
}

type gitFailure struct {
	notice core.Notice
	cmd    core.Command
	line   string
	wt     core.ID
}

func (a *App) gitTerminalRow(sc toolScope, row *core.ApprovalItem, args runArgs) error {
	all := a.gitFailures(sc)
	i := slices.IndexFunc(all, func(f gitFailure) bool { return string(f.notice.ID) == strings.TrimSpace(args.Notice) })
	if i < 0 && args.Notice == "" && len(all) == 1 {
		i = 0
	}
	if i < 0 {
		if len(all) == 0 {
			return errors.New("no failed git command waits with Run in Terminal now")
		}
		return errors.New("notice is the failed command's balloon, as run_on_mac without what lists them")
	}
	f := all[i]
	sp, wt, _ := a.worktreeOf(f.wt)
	row.Params[core.RunParamNotice] = string(f.notice.ID)
	row.Params[core.RunParamCommand] = f.line
	row.Params[core.HandParamWhere] = sp.Name + " / " + wt.DisplayName() + " · in a task tab"
	row.Title, row.Verb = "Run in Terminal: "+f.line, "Run in Terminal"
	row.Detail = "after: " + f.notice.Title
	return nil
}

func (a *App) serverRow(sc toolScope, row *core.ApprovalItem, args runArgs) error {
	if args.Op == "remove_runtime" {
		return a.removeRuntimeRow(row, args)
	}
	l, ok := lang.ByID(strings.ToLower(strings.TrimSpace(args.Language)))
	if !ok || l.Server == nil {
		var ids []string
		for _, g := range lang.ServerGroups() {
			ids = append(ids, g.ID)
		}
		return fmt.Errorf("language is one bento has a server for: %s", strings.Join(ids, ", "))
	}
	if a.langOff(l) {
		return fmt.Errorf("%s is turned off in Settings › Editor › Language servers: only the user turns it on", l.Server.Name())
	}
	row.Params[core.RunParamLanguage], row.Params[core.RunParamOp] = l.ID, args.Op
	name := l.Server.Name()
	switch args.Op {
	case "install", "update":
		st := a.serverState(l)
		if n := st.Needs; n != nil && n.Button != "" {
			row.Params[core.RunParamCommand] = n.Command + " (opens its installer, which asks before it downloads)"
			row.Params[core.HandParamWhere] = "this Mac, for every program on it"
			row.Title, row.Verb = n.Button+" for "+name, "Install"
			return nil
		}
		if n := st.Needs; n != nil {
			msg := fmt.Sprintf("%s needs %s: %s; "+oswords.Say("nothing installs until this Mac has it"), name, n.What, n.Found)
			if n.Command != "" {
				msg += " (the user runs " + n.Command + ")"
			}
			return errors.New(msg)
		}
		cmd := "install " + name
		if v := lang.PinnedOf(l.Server); v != "" {
			cmd += " " + v
		}
		if note := st.Install; note != "" {
			cmd += " (" + note + ")"
		}
		group := lang.GroupName(l)
		row.Params[core.RunParamCommand] = cmd
		row.Params[core.HandParamWhere] = "bento's data folder, for every space's " + group
		row.Title, row.Verb = strings.ToUpper(args.Op[:1])+args.Op[1:]+" "+name+" for "+group, strings.ToUpper(args.Op[:1])+args.Op[1:]
	case "restart":
		_, wt, err := a.runWorktree(sc, row, args.Worktree)
		if err != nil {
			return err
		}
		if lang.ForPath(args.Path).ID != l.ID {
			return fmt.Errorf("path is a %s file of %s whose server restarts", l.Name, wt.DisplayName())
		}
		row.Params[core.RunParamPath] = filepath.ToSlash(args.Path)
		row.Params[core.RunParamCommand] = name + " (restarted)"
		row.Title, row.Verb = "Restart "+name+" in "+wt.DisplayName(), "Restart"
	case "run_setup":
		return a.runSetupRow(sc, row, args, l)
	case "get_runtime":
		_, wt, err := a.runWorktree(sc, row, args.Worktree)
		if err != nil {
			return err
		}
		path := filepath.ToSlash(args.Path)
		if lang.ForPath(path).ID != l.ID {
			return fmt.Errorf("path is a %s file of %s whose project lacks something", l.Name, wt.DisplayName())
		}
		st := a.LangStatus(wt.ID, path)
		switch f := st.Fix; {
		case f == nil:
			return fmt.Errorf("%s says nothing is missing that bento can get for %s: read_language_server_log says what it says", name, wt.DisplayName())
		case f.Command != "":
			return fmt.Errorf("%s needs no download: its own %q wasn't run there (op run_setup)", wt.DisplayName(), f.Command)
		case f.None != "":
			return errors.New(f.None)
		case f.Busy != "":
			return errors.New(f.Busy + " already")
		default:
			note := f.Note
			if note == "" {
				note = "downloads it into bento's data folder"
			}
			row.Params[core.RunParamPath] = path
			row.Params[core.RunParamCommand] = "get " + f.Title + " (" + note + ")"
			row.Params[core.HandParamWhere] = "bento's data folder, for every project that needs it"
			row.Title, row.Verb = "Get "+f.Title+" for "+wt.DisplayName(), "Get"
		}
	default:
		return errors.New("op is install, update, restart, get_runtime, run_setup or remove_runtime")
	}
	return nil
}

func (a *App) bentoRow(sc toolScope, row *core.ApprovalItem, args runArgs, command *core.BentoCommand) error {
	if args.Op == core.RunOpInstallCommand {
		if sc.space != "" {
			return errors.New("the bento command is the whole Mac's, beyond your space: the user installs it with " + core.BentoCommandLabel + " in the bento menu")
		}
		return a.installCommandRow(row, command)
	}
	if sc.space != "" {
		return errors.New("bento's Update and Restart reach every space's agents, beyond your own: ask the user, who restarts it from the app menu")
	}
	switch args.Op {
	case "restart":
		if a.RestartBento == nil {
			return errors.New("this bento can't restart itself: the user quits and opens it")
		}
		row.Params[core.RunParamCommand] = "restart bento"
		row.Title, row.Verb = "Restart bento", "Restart bento"
	case "update":
		if a.Updates == nil || a.RestartUpdated == nil {
			return errors.New("this bento has no update to install: its title bar offers one when there is")
		}
		if a.UpdateHeld.Held() {
			return errors.New(a.UpdateHeld.Sentence())
		}
		st := a.Updates.Snapshot()
		if !st.Ready && !st.Available {
			return errors.New("no update of bento is waiting: its title bar says when one is")
		}
		if cmd := a.updateCommand(); cmd != "" {
			row.Params[core.RunParamOp], row.Params[core.RunParamCommand] = args.Op, cmd
			row.Params[core.HandParamWhere] = core.TerminalName + " · a shell on your Mac, as you"
			row.Params[core.ParamReach] = core.ReachEvery
			row.Title, row.Verb = "Open a shell with bento's update typed", "Open Shell"
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Typed at its prompt, not run: it runs only when you press " + core.ReturnKey() + " there. Then Restart to Update is in the title bar."})
			return nil
		}
		row.Params[core.RunParamCommand] = "update bento, then restart into it"
		row.Title, row.Verb = "Update and restart bento", "Update and Restart"
	default:
		return errors.New("op is update, restart or install_command")
	}
	when := cmp.Or(args.When, core.RunAfterTurns)
	if when != core.RunAfterTurns && when != core.RunNow {
		return errors.New("when is turn_end (the default) or now")
	}
	row.Params[core.RunParamOp], row.Params[core.RunParamWhen] = args.Op, when
	row.Params[core.HandParamWhere] = "bento itself, " + core.AsYouOnTheMac
	row.Params[core.ParamReach] = core.ReachEvery
	var names, kept, remote []string
	for _, ag := range a.State.Agents {
		_, wt := a.whereIs(ag)
		name := a.tabTitle(ag.TabID) + " in " + wt.DisplayName()
		if a.keptByHelper(ag) {
			kept = append(kept, name)
			continue
		}
		if a.State.RunsOnRemEnv(ag) {
			remote = append(remote, name)
			continue
		}
		names = append(names, name)
	}
	if len(names) > 0 {
		how := "after their turns end"
		if when == core.RunNow {
			how = "now, stopping the turns under way"
		}
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Warn: when == core.RunNow, Text: strings.Join(names, ", ") + " restart " + how + "; their conversations resume"})
	}
	if args.Op == "update" {
		if f, ok := a.updateRestartsFact(); ok {
			row.Facts = append(row.Facts, f)
			if f.Warn {
				return nil
			}
		}
	}
	switch len(kept) {
	case 0:
	case 1:
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Text: kept[0] + ", in the background, works on through the restart"})
	default:
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Text: strings.Join(kept, ", ") + ", in the background, work on through the restart"})
	}
	switch len(remote) {
	case 0:
	case 1:
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Text: remote[0] + ", on a remote environment, works on through the restart"})
	default:
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAgents, Text: strings.Join(remote, ", ") + ", on remote environments, work on through the restart"})
	}
	return nil
}

func (a *App) updateRestartsFact() (core.RowFact, bool) {
	said, ok := a.readyMacVersion()
	if !ok {
		return core.RowFact{}, false
	}
	e := a.State.UpdateEffectOf("", core.MacVersion, said.Version, said.Changes, true)
	if len(e.Panes) == 0 {
		return core.RowFact{}, false
	}
	w := a.rollingWords(core.RollingView{Waiting: e.Panes})
	name := "The new bento"
	if said.App != "" {
		name = "bento " + said.App
	}
	if e.AtOnce {
		return core.RowFact{Kind: core.FactAgents, Warn: true, Text: name + " is ready. " + core.RestartAllWords("that runs in the background", e.Agents(), e.Shells(), e.Ends()) +
			" Restart at once: " + strings.Join(w.WhoAll(), ", ") + "."}, true
	}
	return core.RowFact{Kind: core.FactAgents, Text: name + " is ready. " + e.Sentence("Restarting", "on this Mac") +
		" Keep working: " + strings.Join(w.WhoAll(), ", ") + ". Then restart " + w.ThenRestart() + "."}, true
}

func (a *App) readyMacVersion() (core.MacVersionSaid, bool) {
	if a.ReadyMacVersion == nil || a.Updates == nil || !a.Updates.Snapshot().Ready {
		return core.MacVersionSaid{}, false
	}
	type answer struct {
		said core.MacVersionSaid
		err  error
	}
	got := make(chan answer, 1)
	read := a.ReadyMacVersion
	crash.Go("reading the Mac's version", func() {
		said, err := read()
		got <- answer{said, err}
	})
	select {
	case r := <-got:
		return r.said, r.err == nil
	case <-time.After(readyVersionWait):
		return core.MacVersionSaid{}, false
	}
}

const readyVersionWait = 2 * time.Second

func (a *App) keptByHelper(ag core.Agent) bool {
	_, _, p, ok := a.State.Pane(ag.PaneID)
	return ok && p.HelperTerm != ""
}

func (a *App) namedCommands(sc toolScope) string {
	var b strings.Builder
	b.WriteString(oswords.Say("Named commands run_on_mac can run now (each on a card, on the user's Mac, as them):\n"))
	for _, sp := range a.spacesIn(sc) {
		if sp.Run != "" {
			fmt.Fprintf(&b, "- what run / stop in a worktree of %s: %s\n", sp.Name, sp.Run)
		}
		for _, wt := range sp.Worktrees {
			v := a.Compose(wt.ID)
			if !v.Loaded {
				fmt.Fprintf(&b, "- what compose, worktree %s/%s: bento is still reading its compose files; call run_on_mac again in a moment\n", sp.Name, wt.Branch)
			}
			for _, st := range v.Stacks {
				var services []string
				for _, c := range st.Containers {
					if !slices.Contains(services, c.Service) {
						services = append(services, c.Service)
					}
				}
				fmt.Fprintf(&b, "- what compose, worktree %s/%s, file %s (up, start, stop, restart, down), services: %s\n", sp.Name, wt.Branch, st.File.Path, cmp.Or(strings.Join(services, ", "), "none made yet"))
			}
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					if p.Kind == core.PaneShell && p.Ended != nil && p.Ended.Line != "" {
						fmt.Fprintf(&b, "- what run_again, shell %s (%s in %s/%s): %s\n", p.ID, t.Title, sp.Name, wt.Branch, p.Ended.Line)
					}
				}
			}
		}
	}
	for _, f := range a.gitFailures(sc) {
		fmt.Fprintf(&b, "- what git, notice %s (%s): %s\n", f.notice.ID, f.notice.Title, f.line)
	}
	var servers []string
	for _, g := range lang.ServerGroups() {
		if !a.langOff(g) {
			servers = append(servers, g.ID+" ("+g.Server.Name()+")")
		}
	}
	fmt.Fprintf(&b, "- what language_server, op install / update / restart, or get_runtime (what the project of a file is built with and its server says is missing: a Java, a .NET SDK) or run_setup (its own set-up command when nobody ran it there: npm install): %s\n", strings.Join(servers, ", "))
	if got, known := a.langRuntimesSoon(); !known {
		b.WriteString("- what language_server, op remove_runtime: bento is still reading what it downloaded; call run_on_mac again in a moment\n")
	} else if len(got) > 0 {
		var list []string
		for _, g := range got {
			list = append(list, g.Title+" (got for "+g.For+")")
		}
		fmt.Fprintf(&b, "- what language_server, op remove_runtime, runtime: %s\n", strings.Join(list, ", "))
	}
	if sc.space == "" && a.RestartBento != nil {
		b.WriteString("- what bento, op restart")
		if a.Updates != nil && a.Updates.Snapshot().Available {
			b.WriteString(" or update (an update is waiting)")
		}
		b.WriteString("\n")
	}
	if sc.space == "" && a.commandMissing {
		b.WriteString("- what bento, op install_command: puts the bento command on the user's PATH\n")
	}
	b.WriteString("Anything else isn't named: propose it as the space's run: (propose_settings) or run it yourself.")
	return b.String()
}

func (a *App) executeRunOnMac(now time.Time, it core.ApprovalItem, done rowDone) {
	p := it.Params
	wtID := core.ID(p[core.RunParamWorktree])
	switch p[core.RunParamWhat] {
	case core.RunWhatRun:
		a.dispatchDone(now, done, "started in its Run tab", core.Run{WorktreeID: wtID})
	case core.RunWhatStop:
		a.dispatchDone(now, done, "stopped as the Run tab's Stop does", core.StopRun{WorktreeID: wtID})
	case core.RunWhatCompose:
		a.dispatchDone(now, done, "docker compose "+p[core.RunParamOp]+" started: the Compose window shows how it goes", core.ComposeAction{WorktreeID: wtID, File: p[core.RunParamFile], Service: p[core.RunParamService], Op: p[core.RunParamOp]})
	case core.RunWhatAgain:
		a.dispatchDone(now, done, "typed again in its shell, or waiting in its tab", core.ShellRunAgain{PaneID: core.ID(p[core.RunParamShell])})
	case core.RunWhatGit:
		for _, f := range a.gitFailures(allSpaces) {
			if string(f.notice.ID) == p[core.RunParamNotice] {
				line, _, err := a.gitTerminalCommand(f.cmd)
				if err == nil && line != p[core.RunParamCommand] {
					done(rowResult{Err: errors.New("the command changed since the card was made: nothing ran"), NoRetry: true, RetryWhy: "the card shows the old command", StageAgain: "it again with run_on_mac: it reads the command anew"})
					return
				}
				a.dispatchDone(now, done, "running in a task tab", f.cmd, core.DismissNotice{ID: f.notice.ID})
				return
			}
		}
		done.onErr(errors.New("its balloon is gone: the command it offered isn't waiting any more"))
	case core.RunWhatServer:
		switch p[core.RunParamOp] {
		case "restart":
			a.RestartServer(wtID, p[core.RunParamPath])
			done(rowResult{Note: "restarted"})
		case "run_setup":
			if st := a.LangStatus(wtID, p[core.RunParamPath]); st.Fix == nil || st.Fix.Command != p[core.RunParamCommand] {
				done(rowResult{Err: errors.New("what is missing there changed since the card was made: nothing ran"), NoRetry: true, RetryWhy: "the card shows the old command", StageAgain: "it again with run_on_mac: it reads what is missing anew"})
				return
			}
			if err := a.RunSetup(now, wtID, p[core.RunParamPath], true); err != nil {
				done.onErr(err)
				return
			}
			done(rowResult{Note: "running in a new shell tab of the worktree; the language server starts again when it is done"})
		case "get_runtime":
			a.GetRuntime(wtID, p[core.RunParamPath])
			done(rowResult{Note: "downloading: the strip above the file shows how it goes, and its server starts again with it"})
		case "remove_runtime":
			if !a.removeRuntimeNamed(p[core.RunParamRuntime]) {
				done.onErr(errors.New(p[core.RunParamRuntime] + " isn't there any more"))
				return
			}
			done(rowResult{Note: "removed"})
		default:
			a.installServer(p[core.RunParamLanguage])
			done(rowResult{Note: "installing: the editor's bar shows how it goes"})
		}
	case core.RunWhatCommand:
		a.runCommand(now, it, done)
	case core.RunWhatBento:
		if p[core.RunParamOp] == core.RunOpInstallCommand {
			a.executeInstallCommand(now, it, done)
			return
		}
		if p[core.RunParamWhen] == "" {
			cmd := a.updateCommand()
			if cmd == "" {
				done(rowResult{Note: "nothing left to run: Restart to Update is in the title bar"})
				return
			}
			a.typeUpdate(now, cmd)
			done(rowResult{Note: "“" + cmd + "” typed in the " + core.TerminalName + " window, not run: the user runs it, then Restart to Update is in the title bar"})
			return
		}
		a.bentoRestart = &pendingRestart{update: p[core.RunParamOp] == "update", now: p[core.RunParamWhen] == core.RunNow, done: done, actor: cmp.Or(a.actor, analytics.Bento)}
		if a.bentoRestart.update && !a.Updates.Snapshot().Ready {
			a.Updates.Start()
		}
		a.tickBentoRestart()
	default:
		done.onErr(fmt.Errorf("unknown named command %q", p[core.RunParamWhat]))
	}
}

func (a *App) dispatchDone(now time.Time, done rowDone, note string, cmds ...core.Command) {
	for _, c := range cmds {
		if err := a.Dispatch(now, c); err != nil {
			done.onErr(err)
			return
		}
	}
	done(rowResult{Note: note})
}

type pendingRestart struct {
	update, now bool
	done        rowDone
	actor       analytics.Actor
}

func (a *App) countUpdate() {
	if a.Updates == nil {
		return
	}
	st := a.Updates.Snapshot()
	actor, card := analytics.You, false
	if r := a.bentoRestart; r != nil && r.update {
		actor, card = r.actor, true
	}
	if st.Ready && !a.updateReady && !st.Build {
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.App.Update.Installed++ })
	}
	if st.Error != "" && st.Error != a.updateErr && !card {
		a.Analytics.Error(analytics.WithActor(context.Background(), actor), analytics.NewFailure(st.Error, updateFailed[st.Why]))
	}
	a.updateReady, a.updateErr = st.Ready, st.Error
}

var updateFailed = map[selfupdate.Why]func(*reportpb.Usage){
	selfupdate.WhyOther:        func(u *reportpb.Usage) { u.App.Update.FailedBecause.Other++ },
	selfupdate.WhyNothingNewer: func(u *reportpb.Usage) { u.App.Update.FailedBecause.NothingNewer++ },
	selfupdate.WhyDownload:     func(u *reportpb.Usage) { u.App.Update.FailedBecause.Download++ },
	selfupdate.WhyChecksum:     func(u *reportpb.Usage) { u.App.Update.FailedBecause.ChecksumOrSignature++ },
	selfupdate.WhyHomebrew:     func(u *reportpb.Usage) { u.App.Update.FailedBecause.Homebrew++ },
	selfupdate.WhyReplace:      func(u *reportpb.Usage) { u.App.Update.FailedBecause.Replace++ },
}

func (a *App) tickBentoRestart() {
	r := a.bentoRestart
	if r == nil {
		return
	}
	if r.update {
		st := a.Updates.Snapshot()
		if st.Error != "" {
			a.bentoRestart = nil
			r.done.onErr(analytics.NewFailure("the update failed: "+st.Error, updateFailed[st.Why]))
			return
		}
		if !st.Ready {
			return
		}
	}
	if !r.now && len(a.State.CutByRestart()) > 0 {
		return
	}
	a.bentoRestart = nil
	note := "bento restarts now; every agent's conversation resumes"
	if len(a.State.KeptAgents()) > 0 {
		note = "Bento restarts now; the conversations of the agents inside it resume, and the ones in the background work on"
	}
	r.done(rowResult{Note: note})
	if r.update {
		a.RestartUpdated()
		return
	}
	a.RestartBento()
}
