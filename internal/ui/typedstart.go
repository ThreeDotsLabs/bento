package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) TypedStart(sp core.Space, wt core.Worktree, c localcmd.Call) search.Start {
	return u.typedStart(sp, wt, c, nil)
}

func (u *UI) TypedWork(sp core.Space, c localcmd.Call, w search.Work) search.Start {
	return u.typedStart(sp, core.Worktree{}, c, &w)
}

func (u *UI) typedStart(sp core.Space, wt core.Worktree, c localcmd.Call, work *search.Work) search.Start {
	f := &taskField{}
	tab := c.Action == localcmd.NewAgent
	if tab {
		f.from, f.remEnv = wt, wt.RemEnv
	}
	u.taskSpaceDefaults(f, sp)
	if tab {
		f.setModel("")
	} else {
		u.typedRepo(f, sp)
	}
	f.text.SetText(c.Prompt)
	f.branch.SetText(c.Branch)
	f.edited = true
	if c.Base != "" {
		f.base.SetText(c.Base)
	}
	if c.Program != "" {
		u.taskPickAgent(f, sp, c.Program)
		if tab {
			f.setModel("")
		}
	}
	s := search.Start{Why: u.typedPlace(f, sp, wt, c)}
	if !tab && sp.NoGit {
		s.Why = core.NoGitWhy(sp.Name)
	}
	if why := u.typedPicks(f, sp, c); s.Why == "" {
		s.Why = why
	}
	if tab && s.Why == "" {
		f.sandbox = u.state.StartSandboxIn(sp, wt, typedTab(f, wt, c).Sandbox)
	}
	s.Said, s.Uses = u.typedSaid(c), u.typedUses(f, sp, c)
	if s.Why != "" {
		return s
	}
	req := u.taskRequest(f)
	req.Background = c.Background
	if c.Base != "" {
		req.Base, req.FromDefault, req.Existing = c.Base, false, false
	}
	if work != nil {
		work.On(&req)
	}
	open := func() { u.openTypedStart(sp, wt, req, work) }
	switch {
	case u.taskSandboxWider(f, sp):
		s.Opens, s.Open = fmt.Sprintf("%s is looser than %s's %s", typedSandboxName(f.sandbox), sp.Name, sp.Sandbox.Type.Name()), open
		return s
	case !tab:
		if _, _, missing := u.taskSignInNeed(f); missing {
			_, name := u.taskPickedAgent(f, sp)
			s.Opens, s.Open = name+" is not signed in", open
		}
		s.Cmd = req
	default:
		s.Cmd = typedTab(f, wt, c)
	}
	return s
}

func typedTab(f *taskField, wt core.Worktree, c localcmd.Call) core.NewTab {
	cmd := core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Prompt: c.Prompt, Agent: f.agent, Model: c.Model, Effort: c.Effort, Background: c.Background}
	if c.Sandbox != "" {
		t := f.sandbox
		cmd.Sandbox = &t
	}
	return cmd
}

func (u *UI) typedRepo(f *taskField, sp core.Space) {
	if u.repos == nil || sp.Path == "" {
		return
	}
	dir := uiview.ExpandHomeUI(u.Home(), sp.Path)
	if !u.popup.typedRepos[dir] {
		if u.popup.typedRepos == nil {
			u.popup.typedRepos = map[string]bool{}
		}
		u.popup.typedRepos[dir] = true
		u.askRepo(dir)
	}
	u.repoLanded(dir)
	if repo := u.repoOf(dir); repo.known {
		u.takeTaskRepo(f, repo.facts)
	}
}

func (u *UI) typedPlace(f *taskField, sp core.Space, wt core.Worktree, c localcmd.Call) (why string) {
	tab := c.Action == localcmd.NewAgent
	if c.Machine != "" {
		var h core.RemEnv
		if c.Machine != localcmd.ThisMac {
			i := slices.IndexFunc(u.state.Settings.RemEnvs, func(h core.RemEnv) bool { return h.Name == c.Machine })
			if i < 0 {
				return sp.Name + " has no place called " + c.Machine
			}
			h = u.state.Settings.RemEnvs[i]
		}
		if tab && h.ID != wt.RemEnv {
			u.taskSetPlace(f, sp, h.ID)
			return fmt.Sprintf("%s is on %s, not on %s", wt.DisplayName(), u.typedMachine(wt.RemEnv), u.typedMachine(h.ID))
		}
		u.taskSetPlace(f, sp, h.ID)
	}
	if c.Sandbox == "" {
		if tab {
			return ""
		}
		return u.taskPlaceProblem(f)
	}
	t := core.SandboxNone
	if c.Sandbox != localcmd.SandboxNone {
		t = core.SandboxType(c.Sandbox)
	}
	if h, ok := u.taskPickedRemEnv(f); ok {
		switch {
		case tab && t == core.SandboxDocker:
			f.sandbox = t
			return ""
		case tab:
			return core.RemEnvSandboxWhy(h)
		case t == core.SandboxDocker:
			return u.taskPlaceProblem(f)
		}
		u.taskSetPlace(f, sp, "")
	}
	f.sandbox = t
	if t != sp.Sandbox.Type && !u.SandboxTypeOffered(t, sp.Sandbox.Type) {
		return sp.Name + " has no place called " + t.Name()
	}
	return ""
}

func (u *UI) typedMachine(remEnv core.ID) string {
	if remEnv == "" {
		return oswords.Say(core.ThisMac)
	}
	return u.remEnvName(remEnv)
}

func (u *UI) typedPicks(f *taskField, sp core.Space, c localcmd.Call) (why string) {
	word, name := u.taskPickedAgent(f, sp)
	missing := (c.Program != "" || c.Action != localcmd.NewAgent) && u.taskNeedsAgent(f)
	for i, row := range u.taskAgentRows(sp) {
		missing = missing || i > 0 && row.word == word && row.why == core.AgentNotInstalled
	}
	if own, known := u.state.FoundAgentOf(word); c.Program != "" && known && !own.Installed() && u.taskPlace(f) == "" && !f.sandbox.BringsAgent() {
		missing = true
	}
	if missing {
		return oswords.Say(name + " is " + core.AgentNotInstalled + " on this Mac")
	}
	if c.Model != "" {
		models, _ := f.taskModels()
		if !slices.ContainsFunc(models.Models(), func(m core.Model) bool { return m.ID == c.Model }) {
			return name + " has no model called " + c.Model
		}
		f.setModel(c.Model)
	}
	if c.Effort != "" {
		if !slices.Contains(f.kind.EffortLevels(), c.Effort) {
			return name + " has no effort called " + c.Effort
		}
		f.effort = c.Effort
	}
	if _, remote := u.taskPickedRemEnv(f); !remote && (c.Sandbox != "" || c.Program != "") && f.sandbox != core.SandboxNone {
		if !core.AgentRunsIn(word, f.sandbox) {
			return name + " doesn't run in " + f.sandbox.Name()
		}
		if can, status, _ := u.TypeState(f.sandbox); c.Sandbox != "" && !can {
			return f.sandbox.Name() + ": " + status
		}
	}
	return ""
}

func typedSandboxName(t core.SandboxType) string {
	if t == core.SandboxNone {
		return "No sandbox"
	}
	return t.Name()
}

func (u *UI) typedSaid(c localcmd.Call) []search.CommandName {
	var out []search.CommandName
	if c.Effort != "" {
		out = append(out, search.CommandName{Text: strings.ToLower(core.EffortName(c.Effort)) + " effort", Kind: localcmd.SpanPick})
	}
	if c.Background {
		out = append(out, search.CommandName{Text: "in background", Kind: localcmd.SpanPick})
	}
	if c.Unread != "" {
		out = append(out, search.CommandName{Text: fmt.Sprintf("one agent: %q is not read", c.Unread), Kind: search.ChipUnread})
	}
	return out
}

func saidModelName(id string) string {
	for _, kind := range core.BuiltInAgents {
		if name := core.ModelLabel(kind, id); name != id {
			return name
		}
	}
	return id
}

func (u *UI) typedUses(f *taskField, sp core.Space, c localcmd.Call) []search.CommandName {
	chip := func(what, text string, said bool) search.CommandName {
		n := search.CommandName{Text: text, Kind: search.ChipPicked, What: what}
		if said {
			n.Kind = localcmd.SpanPick
		}
		return n
	}
	read := u.spaceConfigRead(sp)
	word, name := u.taskPickedAgent(f, sp)
	if c.Program == "" && !read {
		name = ""
	}
	model := ""
	switch {
	case c.Model != "":
		model = saidModelName(c.Model)
	case f.taskModel() != "":
		model = core.ModelLabel(f.kind, f.taskModel())
	case name != "" && u.defaultModelRead(f):
		model = u.taskUsualModelName(f, word)
		if u.taskUsualModel(f) == "default" {
			def, _ := u.taskDefaultModel(f)
			model = cmp.Or(def, taskOwnWords(word))
		}
	}
	where := typedSandboxName(f.sandbox)
	if h, ok := u.taskPickedRemEnv(f); ok {
		where = core.RemEnvAgentWords(h)
	} else if f.sandbox == core.SandboxNone && c.Sandbox == "" {
		where = oswords.Say(core.ThisMac)
	}
	return []search.CommandName{chip("program", name, c.Program != ""), chip("model", model, c.Model != ""), chip("where", where, c.Machine != "" || c.Sandbox != "")}
}

func (u *UI) spaceConfigRead(sp core.Space) bool {
	if u.spaceConfig == nil || sp.Path == "" {
		return true
	}
	u.SpaceConfigOf(sp, u.now)
	return !u.spaceCfgCache[sp.Path].at.IsZero()
}

func (u *UI) defaultModelRead(f *taskField) bool {
	u.taskDefaultModel(f)
	src, ok := u.modelSrc.(windowview.ModelReadSource)
	if !ok {
		return true
	}
	if _, takes := f.taskModels(); !takes {
		return true
	}
	return src.DefaultModelRead(u.modelKind(f))
}

func (u *UI) openTypedStart(sp core.Space, wt core.Worktree, req core.NewWorktree, work *search.Work) {
	if wt.ID != "" && len(sp.Worktrees) > 0 && wt.ID != sp.Worktrees[0].ID {
		u.openTaskField(windowview.NewTabPlace{Sp: sp, Wt: wt}, &wt)
	} else {
		u.openSheetOf(sp.ID, "")
	}
	f := u.popup.task
	if f == nil {
		return
	}
	if wt.ID != "" {
		req.Base = ""
	}
	u.fillFromStart(f, sp, req)
	f.work = work
	f.given.on = true
	if req.Branch == "" {
		f.edited, f.named = false, ""
		u.renameTask(f)
	}
}
