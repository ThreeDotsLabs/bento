package spacefile

import (
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (f File) Scripts() []core.Script {
	var out []core.Script
	add := func(sc core.Script) {
		if strings.TrimSpace(sc.Text) != "" {
			out = append(out, sc)
		}
	}
	add(core.Script{Kind: core.ScriptOnCreate, Key: "worktree.on-create", Text: f.Worktree.OnCreate, Mine: f.IsMine("worktree", "on-create")})
	add(core.Script{Kind: core.ScriptOnRemove, Key: "worktree.on-remove", Text: f.Worktree.OnRemove, Mine: f.IsMine("worktree", "on-remove")})
	add(core.Script{Kind: core.ScriptRun, Key: "run", Text: f.Run, Mine: f.RunMine()})
	if cmd := strings.TrimSpace(f.Agent.Command); cmd != "" && !core.BuiltInAgentWord(cmd) {
		add(core.Script{Kind: core.ScriptAgent, Key: "agent.command", Text: cmd, Mine: f.IsMine("agent", "command")})
	}
	for _, acc := range f.Accounts {
		if acc.Way != core.WayScript {
			continue
		}
		team := slices.ContainsFunc(f.Project.Accounts, func(p core.Account) bool { return p.Name == acc.Name && p.Value == acc.Value })
		add(core.Script{Kind: core.ScriptAccountKey, Name: acc.Name, Key: JoinPath("accounts", acc.Name), Text: acc.Value, Mine: !team})
	}
	for _, sc := range SandboxScripts(f.Sandbox) {
		sc.Mine = !slices.ContainsFunc(SandboxScripts(f.Project.Sandbox), func(p core.Script) bool { return p.Hash() == sc.Hash() })
		add(sc)
	}
	team := generatorScripts(f.Project.Review, false)
	for _, sc := range team {
		add(sc)
	}
	if f.IsMine("review", "patterns") {
		for _, sc := range generatorScripts(f.Config.Review, true) {
			if !slices.ContainsFunc(team, func(t core.Script) bool { return t.Hash() == sc.Hash() }) {
				add(sc)
			}
		}
	}
	return out
}

func generatorScripts(r Review, mine bool) []core.Script {
	var out []core.Script
	for _, p := range r.Patterns {
		if p.Is == "generated" && strings.TrimSpace(p.Command) != "" {
			sc := core.GeneratorScript(p.Glob, p.Command)
			sc.Mine = mine
			out = append(out, sc)
		}
	}
	return out
}

func SandboxScripts(sb core.Sandbox) []core.Script {
	var out []core.Script
	seen := map[string]bool{}
	add := func(name, key, text string) {
		text = strings.TrimSpace(text)
		if text == "" || seen[text] {
			return
		}
		seen[text] = true
		out = append(out, core.Script{Kind: core.ScriptSandbox, Name: name, Key: key, Text: text})
	}
	for _, s := range sb.Secrets {
		for _, src := range s.Sources {
			if src.Kind == core.SourceCommand {
				add(s.Name, JoinPath("sandbox", "secrets", s.Name), src.Value)
			}
		}
	}
	for _, svc := range sb.Services {
		add(svc.Name, "sandbox.services."+svc.Name, svc.Command)
	}
	for _, fr := range sb.Image.Fresh {
		add(fr.Arg, "sandbox.image.args."+fr.Arg, fr.Run)
	}
	return out
}
