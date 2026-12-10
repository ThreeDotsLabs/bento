package core

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/forward"
)

const (
	ListPortsTool      = "list_ports"
	ForwardPortTool    = "forward_port"
	StopForwardingTool = "stop_forwarding"
)

func ForwardsPort(server, tool string) bool {
	return server == BentoServer && tool == ForwardPortTool
}

func forwardLadder(sub AskSubject) []Rung {
	n := strconv.Itoa(sub.Port)
	space := cmpOr(sub.Space, "This Space")
	once := Rung{Scope: ScopeOnce, Label: "Forward Until You Close This Tab", Words: PermWords{
		Who:   sub.Agent + inWorktree(sub.Worktree),
		What:  "forwards port " + n + " of its sandbox to localhost",
		Where: "on this Mac",
		Until: "until you close its tab or press Stop Forwarding",
	}}
	always := Rung{Scope: ScopeSpace, Label: "Always Forward " + n + " in " + space, Words: PermWords{
		Who:   "every agent's sandbox in " + space,
		What:  "forwards port " + n + " to localhost",
		Where: "on this Mac",
		Until: "now and later, until you remove it in Settings › " + space + " › Sandbox",
		Not:   "no other device reaches it",
	}}
	switch {
	case sub.JoinedFrom != "":
		once.Why, always.Why = JoinedWhy(sub.JoinedFrom), JoinedWhy(sub.JoinedFrom)
	case sub.SpaceID == "":
		always.Why = "a rule is a space's: this tab has none"
	}
	return []Rung{once, always}
}

func inWorktree(wt string) string {
	if wt == "" {
		return ""
	}
	return " in " + wt
}

func ForwardRuleWhy(port, macPort int) string {
	if macPort == 0 || macPort == port {
		return ""
	}
	return "a rule forwards on the same number: " + forward.AddressWords(forward.Localhost, port) + ", not " + strconv.Itoa(macPort)
}

func (a *applier) answerForward(sub AskSubject, c AnswerAsk, scope GrantScope) error {
	switch scope {
	case ScopeOnce:
		if c.MacPort == 0 {
			return ValidationError{"Allow on forward_port names the Mac's port: the ask's field holds it"}
		}
		if why, _ := forward.CheckMacPortNumber(c.MacPort); why != 0 {
			return ValidationError{"localhost:" + strconv.Itoa(c.MacPort) + " can't be forwarded to: " + forward.CantWords(forward.CantWhy{Why: why, Address: forward.Localhost, MacPort: c.MacPort}, "")}
		}
	case ScopeSpace:
		if why := ForwardRuleWhy(sub.Port, c.MacPort); why != "" {
			return ValidationError{why}
		}
		sp := a.s.space(sub.SpaceID)
		if sp == nil {
			return NotFoundError{"space", sub.SpaceID}
		}
		if err := a.apply(AddForwardRule{SpaceID: sp.ID, Port: sub.Port, By: SetByAgentAsked, Agent: sub.Agent, On: "always in " + sp.Name}); err != nil {
			return err
		}
		c.MacPort = sub.Port
	default:
		return ValidationError{"forward_port is allowed once or always in its space"}
	}
	return a.apply(AnswerMCPAsk{ID: c.Ask.ID, Allow: true, Scope: scope, MacPort: c.MacPort, At: c.At})
}
