package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/worktreename"
)

func (a *App) startPicks(sp core.Space, p map[string]string) error {
	agent, model := strings.TrimSpace(p["agent"]), strings.TrimSpace(p["model"])
	delete(p, "agent")
	delete(p, "model")
	if agent == "" && model == "" {
		return nil
	}
	if err := core.CheckModel(model); err != nil {
		return err
	}
	cfg, _ := a.agentConfig(sp)
	ownKind := a.State.AgentTypeOf(cfg.Command)
	if agent == ownKind.Name() {
		agent = ""
	}
	_, takesModel := core.ModelsOf(ownKind)
	name := a.State.AgentTypeName(ownKind)
	if agent != "" {
		found, err := a.offeredAgent(agent)
		if err != nil {
			return err
		}
		if !found.Installed() {
			return fmt.Errorf("%s is %s on this Mac", found.Name, core.AgentNotInstalled)
		}
		if sp.Sandbox.On() && !core.AgentRunsIn(agent, sp.Sandbox.Type) {
			return errors.New(a.State.AgentRefusedInSandbox(found.Name, agent, sp.Sandbox.Type))
		}
		name, takesModel = found.Name, found.BuiltIn
		p["agent"], p[core.ParamAgentName] = agent, agent
	}
	if model != "" {
		if !takesModel {
			return fmt.Errorf("bento passes no model to %s: its own settings pick it; leave model out", name)
		}
		p["model"] = model
	}
	return nil
}

func (a *App) offeredAgent(word string) (core.FoundAgent, error) {
	found, known := a.InstalledAgents()
	if !known {
		return core.FoundAgent{}, errors.New("bento is still looking for this Mac's agents: call again in a moment")
	}
	var words []string
	for _, f := range found {
		if !a.State.AgentOffered(f.Word) {
			continue
		}
		if f.Word == word {
			return f, nil
		}
		words = append(words, f.Word)
	}
	return core.FoundAgent{}, fmt.Errorf("no agent %q is offered on this Mac: %s", word, strings.Join(words, ", "))
}

func picksWithConversation(p map[string]string) error {
	if strings.TrimSpace(p["sandbox"]) != "" {
		return errors.New("sandbox goes with a new agent, not with conversation \"this\": your conversation goes on there as any new agent of your space, in its sandbox; leave it out")
	}
	if strings.TrimSpace(p["account"]) != "" {
		return errors.New("account goes with a new agent, not with conversation \"this\": your conversation goes on there on your account; leave it out")
	}
	if strings.TrimSpace(p["budget"]) != "" {
		return errors.New("budget goes with a new agent, not with conversation \"this\": your conversation goes on there with your budget; leave it out")
	}
	if strings.TrimSpace(p["agent"]) == "" && strings.TrimSpace(p["model"]) == "" {
		return nil
	}
	return errors.New("agent and model go with a new agent, not with conversation \"this\": your conversation goes on there with you, on your agent and model; leave them out")
}

func budgetParam(p map[string]string) error {
	v := strings.ToLower(strings.TrimSpace(p["budget"]))
	delete(p, "budget")
	if v == "" {
		return nil
	}
	if v != core.BudgetParamUnlimited {
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(v, "%")))
		if err != nil || n < 1 || n > 100 {
			return fmt.Errorf("budget is a whole percent of each week, 1 to 100, or \"unlimited\", not %q", v)
		}
		v = strconv.Itoa(n)
	}
	p["budget"] = v
	return nil
}

func (a *App) startBudget(sp core.Space, p map[string]string) error {
	if err := budgetParam(p); err != nil || p["budget"] == "" {
		return err
	}
	cfg, _ := a.agentConfig(sp)
	kind := a.State.AgentTypeOf(cfg.Command)
	if agent := strings.TrimSpace(p["agent"]); agent != "" {
		kind = a.State.AgentTypeOf(agent)
	}
	remEnv, _ := a.placeOf(p["place"])
	if ok, why := a.State.CanBudgetNew(sp.ID, kind, remEnv); !ok {
		return fmt.Errorf("budget: %s's new agent %s; leave budget out", sp.Name, why)
	}
	return nil
}

func (a *App) startSandbox(sp core.Space, p map[string]string) error {
	v := strings.ToLower(strings.TrimSpace(p["sandbox"]))
	delete(p, "sandbox")
	core.UnmarkLooserSandbox(p)
	if v == "" {
		return nil
	}
	t, ok := core.SandboxTypeByKey(v)
	if !ok {
		keys := make([]string, 0, len(core.SandboxTypes))
		for _, t := range core.SandboxTypes {
			keys = append(keys, t.Key())
		}
		return fmt.Errorf("sandbox is one of %s, not %q", strings.Join(keys, ", "), v)
	}
	if t == sp.Sandbox.Type {
		return nil
	}
	if place := strings.TrimSpace(p["place"]); place != "" && place != core.ThisMac {
		return fmt.Errorf("on %s agents run in Docker: leave sandbox out", place)
	}
	if !sandbox.OnThisOS(t) {
		return fmt.Errorf("%s isn't on this system: leave sandbox out", t.Name())
	}
	word := strings.TrimSpace(p["agent"])
	if word == "" {
		cfg, _ := a.agentConfig(sp)
		word = a.State.AgentTypeOf(cfg.Command).Name()
	}
	if t != core.SandboxNone && !core.AgentRunsIn(word, t) {
		return fmt.Errorf("%s doesn't run in the %s: %s. Leave sandbox out", word, t.Name(), core.SandboxGap(word, t))
	}
	p["sandbox"] = t.Key()
	if sandbox.LooserPick(sp.Sandbox, t) {
		core.MarkLooserSandbox(p, sp.Name, sp.Sandbox.Type, t, core.LooserUntilTabCloses)
	}
	return nil
}

func (a *App) startAccount(sp core.Space, p map[string]string) error {
	v := strings.TrimSpace(p["account"])
	delete(p, "account")
	if v == "" {
		return nil
	}
	if p[core.ParamStart] == core.StartNone {
		return errors.New("account goes with an agent, not with start none: leave it out")
	}
	acc, err := a.rowAccount(sp, v, p["agent"])
	if err != nil {
		return err
	}
	if remEnv, err := a.placeOf(p["place"]); err == nil && remEnv != "" {
		if h, ok := a.State.RemEnv(remEnv); ok {
			if why := h.StartAccountWhy(acc); why != "" {
				return errors.New(why)
			}
		}
	}
	p["account"] = acc.Name
	return nil
}

func (a *App) rowAccount(sp core.Space, name, agent string) (core.Account, error) {
	cfg, _ := a.agentConfig(sp)
	kind := a.State.AgentTypeOf(cfg.Command)
	if agent = strings.TrimSpace(agent); agent != "" {
		kind = a.State.AgentTypeOf(agent)
	}
	if kind.Name() == core.AgentOpencode.Name() {
		return core.Account{}, errors.New("OpenCode runs on its providers' accounts, which its model picks: leave account out")
	}
	accts := a.State.StartAccounts(sp.ID, kind)
	names := make([]string, 0, len(accts))
	for _, acc := range accts {
		if core.SameAccountName(acc.Name, name) {
			return acc, nil
		}
		names = append(names, acc.Name)
	}
	return core.Account{}, fmt.Errorf("no account %q for %s: one of %s", name, a.State.AgentTypeName(kind), strings.Join(names, ", "))
}

func (a *App) rowAccountID(sp core.Space, p map[string]string) core.ID {
	if p["account"] == "" {
		return ""
	}
	acc, err := a.rowAccount(sp, p["account"], p["agent"])
	if err != nil {
		return ""
	}
	return acc.ID
}

func rowSandbox(p map[string]string) *core.SandboxType {
	if v := p["sandbox"]; v != "" {
		if t, ok := core.SandboxTypeByKey(v); ok {
			return &t
		}
	}
	return nil
}

func branchFromPrompt(sp core.Space, prompt string) string {
	return worktreename.Name(prompt, func(b string) bool {
		for _, wt := range sp.Worktrees {
			if wt.Branch == b {
				return true
			}
		}
		return false
	})
}
