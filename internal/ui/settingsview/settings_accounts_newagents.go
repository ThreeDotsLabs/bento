package settingsview

import (
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const newAgentsTopMinH unit.Dp = 560

const newAgentsGroupInList = 1

type newAgentsPick struct {
	menus map[string]*menus.Menu
	useIt map[string]*widget.Clickable
	open  string
}

type newAgentsRow struct {
	key, label, face string
	items            func() []menus.MenuItem
}

func NewAgentsKey(kind core.AgentKind) string { return kind.Name() }

func (u *SettingsView) newAgentsRows() []newAgentsRow {
	st := u.State()
	var rows []newAgentsRow
	for _, kind := range u.AccountGroups() {
		face := "No account yet"
		if def, ok := st.DefaultAccount(kind); ok {
			face = def.Name
		}
		rows = append(rows, newAgentsRow{
			key:   NewAgentsKey(kind),
			label: st.AgentTypeName(kind) + " starts on",
			face:  face,
			items: func() []menus.MenuItem { return u.newAgentsKindItems(kind) },
		})
	}
	for _, prov := range core.Providers {
		if len(st.ProviderAccounts(prov)) == 0 {
			continue
		}
		face := core.OpencodeOwnSignInName
		if a, ok := st.DefaultProviderAccount(prov); ok {
			face = a.Name
		}
		rows = append(rows, newAgentsRow{
			key:   "opencode." + string(prov),
			label: "OpenCode, " + prov.Display() + "'s models",
			face:  face,
			items: func() []menus.MenuItem { return u.newAgentsProviderItems(prov) },
		})
	}
	return rows
}

func (u *SettingsView) newAgentsKindItems(kind core.AgentKind) []menus.MenuItem {
	st := u.State()
	def, _ := st.DefaultAccount(kind)
	var items []menus.MenuItem
	for _, a := range st.MacAccounts(kind) {
		items = append(items, menus.MenuItem{
			Id: "new-agents:" + kind.Name() + ":" + string(a.ID), Label: a.Name, Hint: u.newAgentsFailed(a),
			Radio: true, Ticked: a.ID == def.ID,
			Action: func() {
				if err := u.dispatchNow(core.SetDefaultAccount{Agent: kind, ID: a.ID, From: core.ChoiceFromSettings}); err != nil {
					u.Settings.acc.err = err.Error()
				}
			},
		})
	}
	return append(items, u.newAgentsAddItem(kind.Name())...)
}

func (u *SettingsView) newAgentsProviderItems(prov core.Provider) []menus.MenuItem {
	st := u.State()
	def, ok := st.DefaultProviderAccount(prov)
	pick := func(id core.ID) func() {
		return func() {
			if err := u.dispatchNow(core.SetProviderDefault{Provider: prov, ID: id}); err != nil {
				u.Settings.acc.err = err.Error()
			}
		}
	}
	key := "opencode." + string(prov)
	items := []menus.MenuItem{{Id: "new-agents:" + key + ":" + string(core.OpencodeOwnSignIn), Label: core.OpencodeOwnSignInName,
		Radio: true, Ticked: !ok, Action: pick(core.OpencodeOwnSignIn)}}
	for _, a := range st.ProviderAccounts(prov) {
		items = append(items, menus.MenuItem{Id: "new-agents:" + key + ":" + string(a.ID), Label: a.Name, Hint: u.newAgentsFailed(a),
			Radio: true, Ticked: ok && a.ID == def.ID, Action: pick(a.ID)})
	}
	return append(items, u.newAgentsAddItem(key)...)
}

func (u *SettingsView) newAgentsAddItem(key string) []menus.MenuItem {
	return []menus.MenuItem{menus.Separator(), {Id: "new-agents-add:" + key, Label: "Add Account…", Action: u.openAddAccount}}
}

func (u *SettingsView) newAgentsFailed(a core.Account) string {
	if u.AccountsSrc() == nil {
		return ""
	}
	if t, ok := u.AccountsSrc().AccountTestOf(a.ID); ok && !t.Running && !t.OK {
		return "Failed"
	}
	return ""
}

func (u *SettingsView) newAgentsGroup(gtx layout.Context) layout.Dimensions {
	rows := u.newAgentsRows()
	n := len(rows) + 1
	part := func(i int) wellPart {
		switch {
		case n == 1:
			return wellAlone
		case i == 0:
			return wellFirst
		case i == n-1:
			return wellLast
		}
		return wellMiddle
	}
	children := []layout.FlexChild{
		layout.Rigid(u.lookHeading("settings-section:new-agents", "New agents", nil)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return InWell(gtx, part(0), u.newSpaceAgentRow)
		}),
	}
	for i, r := range rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return InWell(gtx, part(i+1), func(gtx layout.Context) layout.Dimensions {
				return u.newAgentsRowView(gtx, r)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) newAgentsRowView(gtx layout.Context, r newAgentsRow) layout.Dimensions {
	p := &u.Settings.acc.newAgents
	if p.menus == nil {
		p.menus = map[string]*menus.Menu{}
	}
	m := p.menus[r.key]
	if m == nil {
		m = &menus.Menu{}
		p.menus[r.key] = m
	}
	if p.open == r.key {
		p.open = ""
		m.Area.Open()
	}
	control := func(gtx layout.Context) layout.Dimensions {
		m.Corner = lookFieldRadius
		m.Area.Activation = pointer.ButtonPrimary
		m.Area.AbsolutePosition = true
		m.Width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Area("settings:new-agents:"+r.key, func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, theme.BorderLight, r.face)
			})(gtx)
		}, r.items)
	}
	return u.LookRowView(gtx, LookRow{ID: "new-agents:" + r.key, Label: r.label, Control: control})
}

func (u *SettingsView) newAgentsUseIt(kind core.AgentKind, a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc.newAgents
		if p.useIt == nil {
			p.useIt = map[string]*widget.Clickable{}
		}
		key := NewAgentsKey(kind)
		c := p.useIt[key]
		if c == nil {
			c = &widget.Clickable{}
			p.useIt[key] = c
		}
		if c.Clicked(gtx) {
			p.open = key
			if !u.Settings.acc.groupTop {
				u.Settings.acc.list.ScrollTo(newAgentsGroupInList)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		return u.dimLink(gtx, c, "account-default:"+string(a.ID), "new agents use it")
	}
}
