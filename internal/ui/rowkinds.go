package ui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func postRowKind(k core.ApprovalKind) bool { return k == core.KindReply || k == core.KindComment }

func startsFromLink(it core.ApprovalItem) bool {
	return it.Kind == core.KindCreateWorktree && (it.Param("issue") != "" || it.Param("pull_request") != "" || it.Param(core.ParamLink) != "")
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
		return u.teamCommitOnCard(gtx, card, it, large)
	default:
		if row := kindSpecOf(it.Kind).row; row != nil {
			return row(u, gtx, card, it, large)
		}
	}
	return u.approvalRow(gtx, card, it, large)
}

var permissionSections = []rowSection{{name: "rule"}, {name: "why"}}

var takeBackSections = []rowSection{
	{name: "grant", lines: func(u *UI, x *rowView) []mergeLine {
		p := x.it.Param
		return []mergeLine{
			factLine("who", "Who", p(core.TakeBackParamWho)),
			factLine("what", "Now", p(core.TakeBackParamWhat)+" "+p(core.TakeBackParamWhere)+", "+p(core.TakeBackParamUntil)),
			factLine("after", "After", "from its next call it asks: a call running now finishes"),
		}
	}},
	{name: "why", lines: func(u *UI, x *rowView) []mergeLine {
		if why := x.it.Param(core.TakeBackParamWhy); why != "" {
			return []mergeLine{factLine("why", "Why", why)}
		}
		return nil
	}},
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

func (u *UI) permissionOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.rowOf(card, it, large)
	u.rowInput(gtx, card, it, r)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	w, title, page, open := u.permissionWordsOf(it)
	if r.settings.Clicked(gtx) {
		u.runCommand(open)
	}
	who := u.cardCallee(card)
	if _, wt, _, ok := u.state.Pane(card.Caller); ok {
		who += " in " + wt.DisplayName()
	}
	if strings.HasPrefix(who, "the ") {
		who = capitalise(who)
	}
	ink := theme.Text
	if it.Off {
		ink = theme.TextFaint
	}
	return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ic, c := u.icons.checked, theme.Accent
						if it.Off {
							ic, c = u.icons.unchecked, theme.TextFaint
						}
						return r.tick.Layout(gtx, labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, ic, 16, c)
						}))
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.lock, 15, theme.TextDim)
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSize, ink, title)
						l.MaxLines = 2
						return u.area(id+":title", l.Layout)(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 46, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.area(id+":sec:rule", func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.linkedText(gtx, id+":rule", w.Line(), page, &r.settings, id+":page", theme.TextSizeNote, theme.Text)
								}),
								vspace(2),
								layout.Rigid(u.area(id+":not", u.noteColour(upperFirst(w.Not)+".", theme.TextDim))),
							)
						})),
						vspace(4),
						layout.Rigid(u.area(id+":sec:why", u.area(id+":why", u.noteColour(who+" asks: “"+it.Param("why")+"”", theme.TextDim)))),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !u.suggestShown(card, it) {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.linkSized(gtx, &r.suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
							})
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sug := u.rowSuggestion(card, it, r, id, large, 46); sug != nil {
					return sug(gtx)
				}
				return layout.Dimensions{}
			}),
		)
	})
}

func (u *UI) postOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	var wt core.ID
	if _, w, _, ok := u.state.Pane(card.Caller); ok {
		wt = w.ID
	}
	p := u.postOf(gtx, card, it, wt, true, large)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.postsBody(gtx, id, []post{p})
	})
}

func (u *UI) startOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.rowOf(card, it, true)
	u.rowInput(gtx, card, it, r)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	use, hasUse := card.UseRow()
	s := u.startState(it.ID)
	docked := !large
	side := unit.Dp(20)
	if docked {
		side = 12
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: side, Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ic, c := u.icons.checked, theme.Accent
					if it.Off {
						ic, c = u.icons.unchecked, theme.TextFaint
					}
					return r.tick.Layout(gtx, labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, ic, 16, c)
					}))
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.startHead(gtx, card, it, id, docked)
			}),
		)
	}
	fields := u.startForm(card, it, use, hasUse, r, s, id, docked, true)
	children := make([]layout.FlexChild, 0, len(fields)+2)
	children = append(children, layout.Rigid(head))
	for _, f := range fields {
		children = append(children, layout.Rigid(f))
	}
	if sug := u.rowSuggestion(card, it, r, id, large, side); sug != nil {
		children = append(children, layout.Rigid(sug))
	}
	return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}
