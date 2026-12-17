package core

import (
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type MCPRoute struct {
	Name   string `json:"name"`
	Route  string `json:"route"`
	Remote bool   `json:"remote,omitempty"`
}

func mcpRoutesOf(uses []MCPServerUse) []MCPRoute {
	out := make([]MCPRoute, 0, len(uses))
	for _, u := range uses {
		out = append(out, MCPRoute{Name: u.Name, Route: u.Route, Remote: u.Host != "" || u.URL != ""})
	}
	return out
}

func MCPPlanChanges(started, now []MCPRoute) []string {
	var out []string
	for _, n := range now {
		i := slices.IndexFunc(started, func(s MCPRoute) bool { return s.Name == n.Name })
		if i < 0 || started[i] == n {
			continue
		}
		out = append(out, mcpChangeWords(n.Name, n.Route))
	}
	return out
}

const mcpServerWord = " MCP server"

func mcpChangeWords(name, route string) string {
	switch route {
	case "bento":
		return name + mcpServerWord + " through bento"
	case "agent":
		return name + mcpServerWord + " on its own"
	case "beside":
		return name + mcpServerWord + " beside the agent"
	case "not-here", "off", "turned-off":
		return "no " + name + mcpServerWord
	}
	return name + mcpServerWord + " " + route
}

func mcpChangeTakes(words string) string {
	name, ok := strings.CutPrefix(words, "no ")
	if !ok || !strings.HasSuffix(name, mcpServerWord) {
		return ""
	}
	return "the " + name
}

func (a *applier) setPaneMCPPlan(p *Pane, uses []MCPServerUse, kept bool) {
	routes := mcpRoutesOf(uses)
	if !kept {
		p.MCPStarted = routes
		return
	}
	if p.HelperTerm == "" || a.s.placeOfPane(p.ID) != "" {
		return
	}
	lacks := MCPPlanChanges(p.MCPStarted, routes)
	if slices.Equal(lacks, p.MCPLacks) {
		return
	}
	p.MCPLacks = lacks
	if len(lacks) > 0 {
		a.rollLagging("", semver.Version{})
	}
}

func mcpLacks(p *Pane) []Change {
	out := make([]Change, 0, len(p.MCPLacks))
	for _, w := range p.MCPLacks {
		out = append(out, Change{For: ForAgents, Words: w, Without: mcpChangeTakes(w)})
	}
	return out
}
