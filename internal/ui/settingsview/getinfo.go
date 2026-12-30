package settingsview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func CommandSummary(pane core.Pane) string {
	words := CommandWords(pane)
	if len(pane.Started) == 0 || pane.StartErrorAttach || pane.StartError != "" {
		return words
	}
	servers := 0
	for _, x := range pane.MCP {
		if r := mcp.Route(x.Route); r != mcp.Off && r != mcp.NotHere {
			servers++
		}
	}
	if servers > 0 {
		words += ", " + kit.Plural(servers, "MCP server", "MCP servers")
	}
	return words
}

func CommandWords(pane core.Pane) string {
	if pane.StartErrorAttach {
		return "not attached: " + pane.StartError
	}
	if pane.StartError != "" {
		return "didn't start: " + pane.StartError
	}
	if len(pane.Started) == 0 {
		if pane.Starting.Active() {
			return "said once it starts"
		}
		return "not recorded: it started before this run of bento"
	}
	program := pane.Started[0].Text
	if i := strings.LastIndexByte(program, '/'); i >= 0 {
		program = program[i+1:]
	}
	flags := 0
	for _, l := range pane.Started[1:] {
		if !l.Ephemeral && l.Depth == 0 && !l.Env && strings.HasPrefix(l.Text, "-") {
			flags++
		}
	}
	return program + ", " + kit.Plural(flags, "flag", "flags")
}
