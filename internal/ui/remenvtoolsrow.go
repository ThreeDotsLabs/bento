package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func remEnvToolsWords(h core.RemEnv) grantWords {
	var w grantWords
	w.Box = "Let agents on " + h.Name + " call bento's tools, their repository's MCP servers you allowed, and GitHub through this Mac"
	name := remenv.Name(h.Facts.Account, h.Name)
	w.With, w.Line = ownWords("until").says(" you remove it on " + h.Name + "'s page, people who can sign in as " + name + " could make those calls, and what you always allow in a space holds for its agents there too. Nothing they stage changes before you approve their card.")
	w.Own = "What you always allow in a space holds for its agents there too. Nothing they stage changes before you approve their card."
	w.Without, w.NotHeld = ownWords("agents").says(" on " + h.Name + " start without bento's tools, their repository's MCP servers and GitHub through this Mac.")
	w.More = "As an agent of their space on this Mac does (Settings › Concierge › Agents in your tabs), and GitHub through this Mac's sign-in, asked as here. Not your own MCP servers: those are the row below. " + h.Name + " carries those calls."
	return w
}

func remEnvMCPWords(h core.RemEnv, servers []string) grantWords {
	var w grantWords
	which := "your MCP servers"
	switch {
	case len(servers) > 0 && len(servers) <= 3:
		which += " " + strings.Join(servers, ", ")
	case len(servers) > 3:
		which += fmt.Sprintf(" %s and %d more", strings.Join(servers[:3], ", "), len(servers)-3)
	}
	w.Box = "Let agents on " + h.Name + " use " + which + " through this Mac too"
	name := remenv.Name(h.Facts.Account, h.Name)
	w.With, w.Line = ownWords("until").says(" you remove it on " + h.Name + "'s page, people who can sign in as " + name + " could make those calls. What a server marks as reading is answered without asking; a write waits on your card.")
	w.Own = "What a server marks as reading is answered without asking; a write waits on your card."
	w.Without, w.NotHeld = ownWords("agents").says(" on " + h.Name + " start without your MCP servers.")
	those := "Those of your ~/.claude.json"
	if len(servers) > 3 {
		those = "Those of your ~/.claude.json (" + strings.Join(servers, ", ") + ")"
	}
	w.More = those + ", each through this Mac with its key added here, never on " + h.Name + ". " + h.Name + " carries those calls. Only with bento's tools allowed above."
	return w
}

type remEnvMCPNamer interface{ RemEnvMCPServers() []string }

func (u *UI) remEnvMCPRows(h core.RemEnv) []RemEnvGrantRow {
	var servers []string
	if n, ok := u.remEnvSrc.(remEnvMCPNamer); ok {
		servers = n.RemEnvMCPServers()
	}
	w := remEnvMCPWords(h, servers)
	set := func(on bool) core.Command { return core.SetRemEnvMCP{ID: h.ID, Allowed: on} }
	return []RemEnvGrantRow{{
		ID: "mcp", Label: "your MCP servers", Box: w.Box, Line: w.Line, With: w.With, Without: w.Without, More: w.More, Own: w.Own, Permission: true,
		Ticked: h.MCP, Tick: set,
		Held:        h.MCP,
		HeldLine:    h.Name + " carries its agents' calls to your MCP servers through this Mac: what they mark as reading is answered without asking. " + othersCouldCall(h),
		NotHeldLine: w.NotHeld,
		Hand:        func() { u.sink.Push(set(true)) },
		Back:        func() { u.sink.Push(set(false)) },
		BackTitle:   "Remove the permission for MCP servers from ~/.claude.json on " + h.Name + "?",
		BackLabel:   "Remove Permission…", BackAction: "Remove Permission",
		BackMessage: "Agents there start without them from their next start; one running now keeps them until then.",
		HandLabel:   "Allow…", HandAction: "Allow Until You Remove It",
		HeldWords: "allowed, until you remove it", NotHeldWords: "not allowed",
	}}
}

func (u *UI) remEnvToolsRows(h core.RemEnv) []RemEnvGrantRow {
	w := remEnvToolsWords(h)
	set := func(on bool) core.Command { return core.SetRemEnvTools{ID: h.ID, Allowed: on} }
	return []RemEnvGrantRow{{
		ID: "tools", Label: "bento's tools and GitHub", Box: w.Box, Line: w.Line, With: w.With, Without: w.Without, More: w.More, Own: w.Own, Permission: true,
		Ticked: h.Tools, Tick: set,
		Held:        h.Tools,
		HeldLine:    h.Name + " carries its agents' calls to bento's tools and to GitHub through this Mac. " + othersCouldCall(h),
		NotHeldLine: w.NotHeld,
		Hand:        func() { u.sink.Push(set(true)) },
		Back:        func() { u.sink.Push(set(false)) },
		BackTitle:   "Remove the permission for bento's tools and GitHub on " + h.Name + "?",
		BackLabel:   "Remove Permission…", BackAction: "Remove Permission",
		BackMessage: "Agents there start without them from their next start; one running now keeps them until then.",
		HandLabel:   "Allow…", HandAction: "Allow Until You Remove It",
		HeldWords: "allowed, until you remove it", NotHeldWords: "not allowed",
	}}
}

func othersCouldCall(h core.RemEnv) string {
	return "People who can sign in as " + remenv.Name(h.Facts.Account, h.Name) + " could make those calls."
}
