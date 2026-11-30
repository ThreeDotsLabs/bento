package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
			return errors.New(core.AgentRefusedInSandbox(found.Name, sp.Sandbox.Type.Name()))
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
	if ok, why := a.State.CanBudgetNew(sp.ID, kind); !ok {
		return fmt.Errorf("budget: %s's new agent %s; leave budget out", sp.Name, why)
	}
	return nil
}
