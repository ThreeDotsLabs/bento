package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

var toolSections = []rowSection{
	{name: "source", lines: func(u *UI, x *rowView) []mergeLine {
		var lines []mergeLine
		for i, f := range core.ToolFacts(x.it) {
			id := "fact" + string(rune('0'+i%10))
			switch f.Mark {
			case core.FactOK:
				lines = append(lines, okLine(id, f.Name, f.Text))
			case core.FactWarn:
				lines = append(lines, warnLine(id, f.Name, f.Text))
			default:
				lines = append(lines, factLine(id, f.Name, f.Text))
			}
		}
		return lines
	}},
	{name: "reach", lines: func(u *UI, x *rowView) []mergeLine {
		space := x.it.Param(core.ToolParamSpace)
		if sp, ok := u.state.Space(core.ID(space)); ok {
			space = sp.Name
		}
		who := u.toolAsker(x.card)
		file := space + "'s " + x.it.Param(core.ToolParamFile)
		if x.it.Param(core.ToolParamAction) == "keep" {
			return []mergeLine{
				factLine("where", "Where", space+"'s .bento/space.local.yml, only you: git keeps it out of commits"),
				factLine("reach", "Reaches", "your agents of "+space+" on this Mac, from their next start, until you take it out of space.local.yml"),
				factLine("not", "Doesn't", "change the team's space.yml: teammates get "+cmpOrDash(x.it.Param(core.ToolParamBefore))),
			}
		}
		if x.it.Param(core.ToolParamAction) == "remove" {
			return []mergeLine{
				factLine("where", "Where", file+", for the team: it goes with your next commit"),
				factLine("reach", "Reaches", "every agent of "+space+" from its next start; running ones keep it until a restart"),
			}
		}
		return []mergeLine{
			factLine("where", "Where", file+", for the team: it goes with your next commit"),
			factLine("reach", "On PATH", "for every agent of "+space+", from its next start, until it is removed from space.yml"),
			factLine("not", "Doesn't", "install anything now; "+who+" keeps running without it until a restart"),
		}
	}},
	{name: "why", lines: func(u *UI, x *rowView) []mergeLine {
		why := strings.TrimSpace(x.it.Param(core.ToolParamWhy))
		if why == "" {
			return nil
		}
		return []mergeLine{factLine("why", "Asks", capitalise(u.toolAskerIn(x.card))+": “"+why+"”")}
	}},
}

func (u *UI) toolAsker(card core.ApprovalCard) string {
	return u.cardCallee(card)
}

func (u *UI) toolAskerIn(card core.ApprovalCard) string {
	who := u.cardCallee(card)
	if _, wt, _, ok := u.state.Pane(card.Caller); ok {
		who += " in " + wt.DisplayName()
	}
	return who
}

func (u *UI) toolRestart(card core.ApprovalCard, it core.ApprovalItem) (string, bool) {
	if it.Kind != core.KindTool || it.Result != core.ResultDone || card.Caller == core.CallerConcierge {
		return "", false
	}
	ag, ok := u.state.AgentForPane(card.Caller)
	if !ok || string(ag.SpaceID) != it.Param(core.ToolParamSpace) {
		return "", false
	}
	return ag.Name, true
}

func cmpOrDash(s string) string {
	if s == "" {
		return "what it says"
	}
	return s
}
