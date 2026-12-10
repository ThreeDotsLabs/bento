package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/vm"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

var errContinueWorkIn = errors.New(`conversation "this" goes on in a worktree of your own space, not in the one a "Work in" row stages`)

func continueRefused(why string) error {
	return fmt.Errorf("Not staged: %s. Start a new agent with a whole prompt, use git, or ask the user", why)
}

func continueOnBranch(branch, where string) error {
	at := ""
	if where != "here" {
		at = " on " + where
	}
	return fmt.Errorf("there is a branch %s%s already: your conversation goes on in a new branch made from yours, or in a worktree of your space with no agent; name a new branch", branch, at)
}

func (a *App) continueCallerRefused(pane core.ID) string {
	if why := a.State.ContinueCantFork(pane); why != "" {
		return why + "; the user can update it"
	}
	return a.State.ContinueRefused(pane, a.now())
}

func (a *App) continueFirst(sc toolScope, sp core.Space, p map[string]string) error {
	if p[core.ParamConversation] != core.ConversationThis {
		return fmt.Errorf("conversation is %q (your conversation goes on there) or left out (a new agent with a whole prompt), not %q", core.ConversationThis, p[core.ParamConversation])
	}
	if why := a.continueCallerRefused(sc.pane); why != "" {
		return continueRefused(why)
	}
	home, own, _, _ := a.State.Pane(sc.pane)
	if home.ID != sp.ID {
		return continueRefused(fmt.Sprintf("your conversation goes on in a worktree of your own space, %s: %s is another space", home.Name, sp.Name))
	}
	branch := strings.TrimSpace(p["branch"])
	if branch == own.Branch || branch == own.DisplayName() {
		return fmt.Errorf("you work in %s: your conversation goes on in another worktree; name a new branch, or a worktree of %s with no agent", own.DisplayName(), sp.Name)
	}
	for _, wt := range sp.Worktrees {
		if wt.Branch != branch {
			continue
		}
		for _, ag := range a.State.Agents {
			if ag.WorktreeID == wt.ID {
				return fmt.Errorf("an agent already works in %s (%s, %s): your conversation goes on in a new worktree or in one with no agent", wt.DisplayName(), cmp.Or(ag.Name, string(core.AgentClaude)), ag.Status)
			}
		}
	}
	return nil
}

func continueFields(p map[string]string, own core.Worktree) error {
	switch {
	case p["pull_request"] != "":
		return fmt.Errorf("with conversation the new worktree starts from your branch (%s), not a pull request's head: leave pull_request out", own.Branch)
	case p["base"] != "" && p["base"] != own.Branch:
		return fmt.Errorf("with conversation the new worktree starts from your branch (%s) at its last commit: leave base out", own.Branch)
	case p["mode"] != "":
		return errors.New("with conversation the new agent goes on in your conversation's own mode: leave mode out")
	}
	return nil
}

func continueChoices(p map[string]string, worktree string, uncommitted []core.UncommittedFile) ([]string, error) {
	var missing []string
	for _, k := range []string{core.ParamWho, core.ParamFiles, core.ParamFilesWhy, core.ParamOpen, core.ParamOpenWhy} {
		if strings.TrimSpace(p[k]) == "" {
			missing = append(missing, k)
		}
	}
	facts := core.UncommittedList(worktree, uncommitted) + "."
	if len(missing) > 0 {
		return nil, fmt.Errorf("conversation \"this\" needs your choices, from the user's words, with no default; missing: %s. "+
			"who: %q (you go on there, and this tab closes once the new one runs) or %q (a copy of you goes on there, and you stay here). "+
			"files, with files_why: the uncommitted files of %s that come along, moved there ([] for none), and why in one line. "+
			"open, with open_why: true to take the user's view there when it starts (only on their words), false to leave it where it is, and why in one line. %s",
			strings.Join(missing, ", "), core.WhoMe, core.WhoCopy, worktree, facts)
	}
	if who := p[core.ParamWho]; who != core.WhoMe && who != core.WhoCopy {
		return nil, fmt.Errorf("who is %q or %q, not %q", core.WhoMe, core.WhoCopy, who)
	}
	if open := p[core.ParamOpen]; open != "true" && open != "false" {
		return nil, fmt.Errorf("open is true or false, not %q", open)
	}
	var list []string
	if err := json.Unmarshal([]byte(p[core.ParamFiles]), &list); err != nil {
		return nil, fmt.Errorf("files is a list of paths ([] for none), not %s", p[core.ParamFiles])
	}
	want := map[string]bool{}
	for _, f := range list {
		if f = strings.TrimPrefix(strings.TrimSpace(f), "./"); f != "" {
			want[f] = false
		}
	}
	out := []string{}
	for _, f := range uncommitted {
		hit := false
		for w := range want {
			if f.Path == w || strings.HasSuffix(w, "/") && strings.HasPrefix(f.Path, w) {
				want[w], hit = true, true
			}
		}
		if hit {
			out = append(out, f.Path)
		}
	}
	var none []string
	for w, found := range want {
		if !found {
			none = append(none, w)
		}
	}
	if len(none) > 0 {
		slices.Sort(none)
		return nil, fmt.Errorf("files names no uncommitted change in %s: %s. %s", worktree, strings.Join(none, ", "), facts)
	}
	return out, nil
}

func stringParams(m map[string]any) map[string]string {
	p := make(map[string]string, len(m))
	for k := range m {
		p[k] = arg(m, k)
	}
	return p
}

type continueStage struct {
	continuing []int
	own        core.Worktree
	home       core.Space
	vm         *vmLook
	pane       core.Pane
	kind       core.AgentKind
	types      []core.AgentType
}

func (a *App) continueSnapshot(sc toolScope, items []map[string]any) (continueStage, error) {
	home, own, p, _ := a.State.Pane(sc.pane)
	ag, _ := a.State.AgentForPane(sc.pane)
	stage := continueStage{own: own, home: home, pane: p, kind: cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name)), types: slices.Clone(a.State.Settings.AgentTypes)}
	for i, m := range items {
		delete(m, core.ParamUncommitted)
		delete(m, core.ParamAt)
		delete(m, core.ParamWorktreePath)
		if arg(m, core.ParamConversation) == "" {
			continue
		}
		if why := a.continueCallerRefused(sc.pane); why != "" {
			return continueStage{}, fmt.Errorf("item %d: %w", i+1, continueRefused(why))
		}
		if _, ok := a.stagedUse(sc, cmp.Or(arg(m, core.ParamSpaceRepo), arg(m, "space"))); ok {
			return continueStage{}, fmt.Errorf("item %d: %w", i+1, errContinueWorkIn)
		}
		sp, err := a.findSpace(sc, arg(m, "space"))
		if err != nil {
			return continueStage{}, fmt.Errorf("item %d: %w", i+1, err)
		}
		p := stringParams(m)
		if err := a.continueFirst(sc, sp, p); err != nil {
			return continueStage{}, fmt.Errorf("item %d: %w", i+1, err)
		}
		if err := continueFields(p, own); err != nil {
			return continueStage{}, fmt.Errorf("item %d: %w", i+1, err)
		}
		stage.continuing = append(stage.continuing, i)
	}
	if len(stage.continuing) > 0 {
		stage.vm = a.continueVMLook(sc.pane)
	}
	return stage, nil
}

type vmLook struct {
	name, home string
	worktree   string
	pane       core.Pane
	space      core.Space
}

func (a *App) continueVMLook(pane core.ID) *vmLook {
	sp, own, p, ok := a.State.Pane(pane)
	_, to, kind, crosses := a.State.ContinueEdge(pane)
	if !ok || !crosses || kind != core.AgentClaude || to.Type != core.SandboxVM || to.Conversations(kind) != core.ConversationsShared || !a.vmRunsOthers(sp, pane) {
		return nil
	}
	return &vmLook{name: a.vmName(sp.ID), home: a.limaHome(), worktree: expandHome(a.Files, own.Path), pane: p, space: sp}
}

func (a *App) vmMissing(l vmLook) string {
	cfg, err := a.agentConfig(l.space)
	if err != nil {
		return ""
	}
	_, dir, err := startDir(a.Files, l.worktree, l.pane, cfg, true)
	if err != nil {
		return ""
	}
	claude, err := a.macClaudeHome()
	if err != nil {
		return ""
	}
	need := vm.Mount{Path: filepath.Join(claude, "projects", sandbox.ProjectDirName(dir)), Writable: true}
	have := vm.Lima{Home: l.home, Files: a.Files}.Remembered(l.name)
	if len(vm.Cover(have, []vm.Mount{need})) == len(have) {
		return ""
	}
	return "can't continue there now: this space's Private VM doesn't see the folder this conversation is kept in, and adding it restarts the VM, which would stop the agents running there"
}

func (a *App) readContinueChoices(ctx context.Context, items []map[string]any, stage continueStage) error {
	continuing, own, home := stage.continuing, stage.own, stage.home
	if stage.vm != nil {
		if why := a.vmMissing(*stage.vm); why != "" {
			return fmt.Errorf("item %d: %w", continuing[0]+1, continueRefused(why))
		}
	}
	if cfg, err := a.agentConfig(home); err == nil {
		command := forkCommand(cfg, stage.pane, stage.kind, func(c string) core.AgentKind { return core.AgentTypeIn(stage.types, c) })
		if why := forkLaunchWhy(home.Name, stage.kind, command, home.Sandbox); why != "" {
			return fmt.Errorf("item %d: %w", continuing[0]+1, continueRefused(why))
		}
	}
	files, err := a.uncommittedOf(ctx, own)
	if err != nil {
		return err
	}
	read, err := json.Marshal(files)
	if err != nil {
		return err
	}
	at, place := "", ""
	if head, err := gitdiff.Head(ctx, a.gitAt(expandPath(a.Files, own.Path))); err == nil {
		at = shortOid(head)
	}
	if f, err := spacefile.Read(a.Files, expandPath(a.Files, home.Path)); err == nil {
		place = f.Worktree.Path
	}
	for _, i := range continuing {
		chosen, err := continueChoices(stringParams(items[i]), own.DisplayName(), files)
		if err != nil {
			return fmt.Errorf("item %d: %w", i+1, err)
		}
		items[i][core.ParamFiles], items[i][core.ParamUncommitted] = chosen, string(read)
		if at != "" {
			items[i][core.ParamAt] = at
		}
		if place != "" {
			items[i][core.ParamWorktreePath] = place
		}
	}
	return nil
}

func continueEditable(fields []string) []string {
	return append(slices.DeleteFunc(fields, func(k string) bool { return k == "base" || k == "mode" }), core.ParamOpen)
}

func (a *App) continueRow(sc toolScope, sp core.Space, p map[string]string) error {
	if err := a.continueFirst(sc, sp, p); err != nil {
		return err
	}
	_, own, _, _ := a.State.Pane(sc.pane)
	if p[core.ParamUncommitted] == "" {
		return errors.New("bento hasn't read your worktree's uncommitted files for this row: stage it again with create_worktrees")
	}
	files, err := continueChoices(p, own.DisplayName(), core.ContinueUncommitted(core.ApprovalItem{Params: p}))
	if err != nil {
		return err
	}
	kept := core.KeptFiles(core.ApprovalItem{Params: p})
	for _, f := range files {
		if slices.Contains(kept, f) {
			return fmt.Errorf("%s has uncommitted changes in %s already, so it can't come along there: leave it with you (drop it from files) or go on in a new worktree", f, p["branch"])
		}
	}
	list, _ := json.Marshal(files)
	p[core.ParamFiles] = string(list)
	return nil
}

func (a *App) uncommittedOf(ctx context.Context, wt core.Worktree) ([]core.UncommittedFile, error) {
	st, err := a.gitAt(expandPath(a.Files, wt.Path)).Status(ctx, git.StatusOptions{Untracked: true, Lines: true})
	if err != nil {
		return nil, fmt.Errorf("git couldn't read the uncommitted files of %s: %w", wt.DisplayName(), err)
	}
	out := make([]core.UncommittedFile, 0, len(st.Files))
	for _, f := range st.Files {
		u := core.UncommittedFile{Path: f.Path, Added: f.Added, Deleted: f.Deleted}
		switch {
		case f.Kind == git.Untracked:
			u.Note = "new"
		case f.Kind == git.Deleted:
			u.Note = "deleted"
		case f.Binary:
			u.Note = "binary"
		case f.OldPath != "":
			u.Note = "renamed from " + f.OldPath
		}
		out = append(out, u)
	}
	return out, nil
}

func continueClash(held, rows []core.ApprovalItem) error {
	goes := ""
	brings := map[string]string{}
	for _, it := range held {
		if !core.Continues(it) {
			continue
		}
		if core.ContinueGoes(it) {
			goes = it.Param("branch")
		}
		for _, f := range core.ContinueFiles(it) {
			brings[f] = it.Param("branch")
		}
	}
	for i, row := range rows {
		if !core.Continues(row) {
			continue
		}
		branch := row.Param("branch")
		if core.ContinueGoes(row) {
			if goes != "" {
				return fmt.Errorf("item %d: you go on in one worktree at most, and %s takes you already (who %q): make this one a copy (who %q)", i+1, goes, core.WhoMe, core.WhoCopy)
			}
			goes = branch
		}
		for _, f := range core.ContinueFiles(row) {
			if there, ok := brings[f]; ok {
				return fmt.Errorf("item %d: %s comes along to %s already: an uncommitted file goes to one worktree only", i+1, f, there)
			}
			brings[f] = branch
		}
	}
	return nil
}
