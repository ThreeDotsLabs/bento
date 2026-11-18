package settingsview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func ToolSourceLines(x *uiview.RowView) []uiview.MergeLine {
	var lines []uiview.MergeLine
	for i, f := range core.ToolFacts(x.It) {
		id := "fact" + string(rune('0'+i%10))
		switch f.Mark {
		case core.FactOK:
			lines = append(lines, uiview.OkLine(id, f.Name, f.Text))
		case core.FactWarn:
			lines = append(lines, uiview.WarnLine(id, f.Name, f.Text))
		default:
			lines = append(lines, uiview.FactLine(id, f.Name, f.Text))
		}
	}
	return lines
}

func (u *SettingsView) ToolReachLines(x *uiview.RowView) []uiview.MergeLine {
	space := x.It.Param(core.ToolParamSpace)
	if sp, ok := u.State().Space(core.ID(space)); ok {
		space = sp.Name
	}
	who := u.toolAsker(x.Card)
	file := space + "'s " + x.It.Param(core.ToolParamFile)
	if x.It.Param(core.ToolParamAction) == "keep" {
		return []uiview.MergeLine{
			uiview.FactLine("where", "Where", space+"'s .bento/space.local.yml, only you: git keeps it out of commits"),
			uiview.FactLine("reach", "Reaches", "your agents of "+space+" on this Mac, from their next start, until you take it out of space.local.yml"),
			uiview.FactLine("not", "Doesn't", "change the team's space.yml: teammates get "+cmpOrDash(x.It.Param(core.ToolParamBefore))),
		}
	}
	if x.It.Param(core.ToolParamAction) == "remove" {
		return []uiview.MergeLine{
			uiview.FactLine("where", "Where", file+", for the team: it goes with your next commit"),
			uiview.FactLine("reach", "Reaches", "every agent of "+space+" from its next start; running ones keep it until a restart"),
		}
	}
	return []uiview.MergeLine{
		uiview.FactLine("where", "Where", file+", for the team: it goes with your next commit"),
		uiview.FactLine("reach", "On PATH", "for every agent of "+space+", from its next start, until it is removed from space.yml"),
		uiview.FactLine("not", "Doesn't", "install anything now; "+who+" keeps running without it until a restart"),
	}
}

func (u *SettingsView) ToolWhyLines(x *uiview.RowView) []uiview.MergeLine {
	why := strings.TrimSpace(x.It.Param(core.ToolParamWhy))
	if why == "" {
		return nil
	}
	return []uiview.MergeLine{uiview.FactLine("why", "Asks", uiview.Capitalise(u.toolAskerIn(x.Card))+": “"+why+"”")}
}

func (u *SettingsView) toolAsker(card core.ApprovalCard) string {
	return u.CardCallee(card)
}

func (u *SettingsView) toolAskerIn(card core.ApprovalCard) string {
	who := u.CardCallee(card)
	if _, wt, _, ok := u.State().Pane(card.Caller); ok {
		who += " in " + wt.DisplayName()
	}
	return who
}

func (u *SettingsView) ToolRestart(card core.ApprovalCard, it core.ApprovalItem) (string, bool) {
	if it.Kind != core.KindTool || it.Result != core.ResultDone || card.Caller == core.CallerConcierge {
		return "", false
	}
	ag, ok := u.State().AgentForPane(card.Caller)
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
