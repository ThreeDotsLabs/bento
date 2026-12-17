package appsettings

import (
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pageMCP = "MCP Sign-ins"

const (
	mcpThroughKey = "mcp.through"
	mcpKeepKey    = "mcp.keep_with_bento"
)

const (
	MCPServersLabel   = "MCP servers"
	MCPThroughBento   = "Through bento"
	MCPOnTheirOwn     = "Each agent on its own"
	MCPAsOnThisMac    = "As This Mac"
	mcpThroughBentoV  = "bento"
	mcpOnTheirOwnV    = "agent"
	mcpKeepHelpForAll = "Servers that stay through bento while agents connect on their own, by name, comma-separated: a server that signs in with your own app (gmail) needs its client secret in each agent's own config otherwise."
)

func mcpRows() []Row {
	return []Row{
		choiceRow(mcpThroughKey, pageMCP, MCPServersLabel, "Through bento, bento keeps the sign-ins and holds writes on a card; on its own, each agent signs in itself and calls the server directly. A space's and a server's own choice win.", NewAgents, ranked(mcpThroughBentoV, mcpOnTheirOwnV),
			[]Choice{{Value: mcpThroughBentoV, Label: MCPThroughBento}, {Value: mcpOnTheirOwnV, Label: MCPOnTheirOwn}},
			func(s *core.State) string {
				if s.Settings.MCP.Through == core.ThroughAgent {
					return mcpOnTheirOwnV
				}
				return mcpThroughBentoV
			},
			func(s *core.State, v string) core.Command {
				return core.SetMCPThrough{Through: core.MCPThrough(v), Keep: s.Settings.MCP.Keep}
			}),
		{Key: mcpKeepKey, Page: pageMCP, Label: "Stays with bento", Group: MCPServersLabel, Help: mcpKeepHelpForAll,
			AgentHelp: "Only read while mcp.through is agent. list_mcp_servers names the servers that sign in with the user's own app.",
			Type:      Text, Effect: NewAgents, change: keepChange,
			get: func(s *core.State, _ string) string { return strings.Join(s.Settings.MCP.Keep, ", ") },
			set: func(s *core.State, _, v string) (core.Command, error) {
				return core.SetMCPThrough{Through: s.Settings.MCP.Through, Keep: splitNames(v)}, nil
			}},
	}
}

func keepChange(_ Row, old, new string) Direction {
	was, now := splitNames(old), splitNames(new)
	for _, n := range was {
		if !slices.Contains(now, n) {
			return looser
		}
	}
	return tighter
}

func splitNames(v string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		if f = strings.TrimSpace(f); f != "" && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out
}
