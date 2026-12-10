package ui

import (
	"path/filepath"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func postRowKind(k core.ApprovalKind) bool { return k == core.KindReply || k == core.KindComment }

func (u *UI) RowByKind(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	if card.Open() && u.CardWidgets(card.ID).Look {
		r := u.RowOf(card, it, large)
		if r.Label == "" {
			r.Label = uiview.RowLabel(card, it)
		}
		return u.Area(r.Label, func(gtx layout.Context) layout.Dimensions { return u.rowByKind(gtx, card, it, large) })(gtx)
	}
	return u.rowByKind(gtx, card, it, large)
}

func (u *UI) rowByKind(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	switch {
	case card.Running() || card.State == core.CardDone || card.State == core.CardInterrupted:
		return u.outcomeRow(gtx, card, it, large)
	case !card.Open():
		if spec := kindSpecOf(it.Kind); spec.row != nil && spec.decided {
			return spec.row(u, gtx, card, it, large)
		}
	case it.TeamCommit():
		if u.CardWidgets(card.ID).Look {
			return u.LookTeamCommit(gtx, card, it, large)
		}
		return u.TeamCommitOnCard(gtx, card, it, large)
	case u.CardWidgets(card.ID).Look && postRowKind(it.Kind):
		return u.LookPost(gtx, card, it, large)
	case u.CardWidgets(card.ID).Look && it.Kind == core.KindChangeSetting:
		return u.lookSettingRow(gtx, card, it, large)
	default:
		if row := kindSpecOf(it.Kind).row; row != nil {
			return row(u, gtx, card, it, large)
		}
		if u.CardWidgets(card.ID).Look {
			return u.lookRow(gtx, card, it, large)
		}
	}
	return u.ApprovalRow(gtx, card, it, large)
}

var permissionSections = []rowSection{{name: "rule"}, {name: "why"}}

var takeBackSections = []rowSection{
	{name: "grant", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		p := x.It.Param
		return []uiview.MergeLine{
			uiview.FactLine("who", "Who", p(core.TakeBackParamWho)),
			uiview.FactLine("what", "Now", p(core.TakeBackParamWhat)+" "+p(core.TakeBackParamWhere)+", "+p(core.TakeBackParamUntil)),
			uiview.FactLine("after", "After", "from its next call it asks: a call running now finishes"),
		}
	}},
	{name: "why", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		if why := x.It.Param(core.TakeBackParamWhy); why != "" {
			return []uiview.MergeLine{uiview.FactLine("why", "Why", why)}
		}
		return nil
	}},
}

var folderReadSections = []rowSection{
	{name: "grant", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		shown := x.It.Param(core.FolderReadParamShown)
		return []uiview.MergeLine{
			uiview.FactLine("who", "Who", u.folderReadWho()),
			uiview.FactLine("what", "What", core.FolderReadWhat),
			uiview.FactLine("where", "Where", core.FolderReadWhere(shown)),
			uiview.FactLine("until", "Until", core.FolderReadUntil(shown, filepath.Base(x.It.Param(core.FolderReadParamPath)))),
			uiview.FactLine("not", "Not", core.FolderReadNot),
		}
	}},
}

func (u *UI) folderReadWho() string {
	return core.FolderReadWho(u.state.ConciergeKind().Display())
}

func (u *UI) permissionWordsOf(it core.ApprovalItem) (w core.PermWords, title, page string, open core.OpenPermissions) {
	rule, _ := core.ParseMCPRule(it.Param("rule"))
	server, tool, group := it.Param("server"), it.Param("tool"), core.MCPGroup(it.Param("group"))
	space := ""
	kept := core.KeptMine
	if it.Param("where") == "everywhere" {
		kept = core.KeptSettings
	} else if sp, ok := u.state.Space(core.ID(it.Param("space"))); ok {
		space = sp.Name
		open.SpaceID = sp.ID
	}
	w = core.PermissionWords(core.PermSubject{Rule: rule, Space: space, Server: server, Tool: tool, Group: group, Kept: kept})
	object := core.MCPServerWords(server) + " · " + tool
	if tool == "" {
		object = core.MCPToolRule{Server: server, Group: group}.Place()
	}
	verb := map[core.MCPRule]string{core.MCPRuleOff: "Turn " + object + " off", core.MCPRuleAsks: "Let " + object + " ask each time", core.MCPRuleRuns: "Let " + object + " run without asking"}[rule]
	open.Server, open.Tool = server, tool
	return w, verb + " " + w.Where, core.PermissionsPage(space), open
}

func (u *UI) postOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	var wt core.ID
	if _, w, _, ok := u.state.Pane(card.Caller); ok {
		wt = w.ID
	}
	p := u.PostOf(gtx, card, it, wt, true, large)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.PostsBody(gtx, id, []shipview.Post{p})
	})
}

func (u *UI) startOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.RowOf(card, it, true)
	u.RowInput(gtx, card, it, r)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	use, hasUse := card.UseRow()
	s := u.StartState(it.ID)
	docked := !large
	side := unit.Dp(20)
	if docked {
		side = 12
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: side, Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ic, c := u.icons.Checked, theme.Accent
					if it.Off {
						ic, c = u.icons.Unchecked, theme.TextFaint
					}
					return u.Ringed(gtx, &r.Tick, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
						return r.Tick.Layout(gtx, kit.Labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, ic, 16, c)
						}))
					})
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.startHead(gtx, card, it, id, docked)
			}),
		)
	}
	fields := u.StartForm(card, it, use, hasUse, r, s, id, docked, true)
	children := make([]layout.FlexChild, 0, len(fields)+2)
	children = append(children, layout.Rigid(head))
	for _, f := range fields {
		children = append(children, layout.Rigid(f))
	}
	if sug := u.RowSuggestion(card, it, r, id, large, side); sug != nil {
		children = append(children, layout.Rigid(sug))
	}
	return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}
