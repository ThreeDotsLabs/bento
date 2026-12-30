package usage

import (
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const newAgentsEntry = "new-agents"

const newAgentsWord = "new agents"

func (u *Usage) newAgentsApart() bool {
	if u.FocusArea() == uiview.AreaConcierge {
		return true
	}
	_, ok := u.UsageAgent()
	return ok
}

func (u *Usage) newAgentsKind() (core.AgentKind, bool) {
	if !u.newAgentsApart() {
		return "", false
	}
	kind := u.usageKind()
	if kind == core.AgentOpencode || len(u.State().MacAccounts(kind)) == 0 {
		return "", false
	}
	return kind, true
}

func (u *Usage) isNewAgentsAccount(r AccountRow) bool {
	if !u.newAgentsApart() || r.Acc.Project() {
		return false
	}
	if r.provider != "" {
		def, ok := u.State().DefaultProviderAccount(r.provider)
		return ok && def.ID == opencodeRowAccount(r.Acc.ID)
	}
	def, ok := u.State().DefaultAccount(r.Acc.Agent)
	return ok && def.ID == r.Acc.ID
}

func (u *Usage) newAgentsMark(r AccountRow) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if !u.isNewAgentsAccount(r) {
			return layout.Dimensions{}
		}
		return layout.Inset{Left: 8}.Layout(gtx, u.Area("usage-new-agents:"+string(r.Acc.ID), func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.TagFace(gtx, gtx.Constraints.Min, theme.Text)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 6, Right: 6, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, newAgentsWord).Layout)
				},
			)
		}))
	})
}

func (u *Usage) newAgentsItems(kind core.AgentKind) []menus.MenuItem {
	def, _ := u.State().DefaultAccount(kind)
	var items []menus.MenuItem
	for _, a := range u.State().MacAccounts(kind) {
		items = append(items, menus.MenuItem{Id: "usage-new-agents:" + string(a.ID), Label: a.Name, Radio: true, Ticked: a.ID == def.ID,
			Action: func() {
				u.PushCmd(core.SetDefaultAccount{Agent: kind, ID: a.ID, From: core.ChoiceFromUsagePopup})
			}})
	}
	return append(items, menus.Separator(), menus.MenuItem{Id: "usage-new-agents-accounts", Label: "Accounts…", Hint: "Settings › Accounts",
		Action: func() {
			u.ClosePopup()
			u.OpenSettingsAt(uiview.PageAccounts)
		}})
}

func (u *Usage) newAgentsFoot(gtx layout.Context) layout.Dimensions {
	kind, ok := u.newAgentsKind()
	if !ok {
		return layout.Dimensions{}
	}
	m := &u.newAgents
	if u.openNewAgents {
		u.openNewAgents = false
		m.Area.Open()
	}
	_, at := u.usageEntry(newAgentsEntry)
	keyed := at >= 0 && at == u.PopupList().Selected
	def, _ := u.State().DefaultAccount(kind)
	return u.highlighted(gtx, keyed, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: usageSide, Right: usageSide, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.Text, "New agents start on").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					m.Area.Activation = pointer.ButtonPrimary
					m.Area.AbsolutePosition = true
					return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Area("usage:new-agents", func(gtx layout.Context) layout.Dimensions {
							return kit.ValueFace(gtx, &m.Over, m.IsOpen(), func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, def.Name).Layout),
									kit.Hspace(4),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
									}),
								)
							})
						})(gtx)
					}, func() []menus.MenuItem { return u.newAgentsItems(kind) })
				}),
			)
		})
	})
}
