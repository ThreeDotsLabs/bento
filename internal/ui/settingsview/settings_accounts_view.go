package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

func (u *SettingsView) accountList(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	var children []layout.FlexChild
	p.joins = p.joins[:0]
	y := 0
	row := func(selected bool, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			top := y
			d := w(gtx)
			y += d.Size.Y
			if selected {
				p.joins = append(p.joins, [2]int{top, y})
			}
			return d
		})
	}
	for _, kind := range u.AccountGroups() {
		children = append(children, row(false, func(gtx layout.Context) layout.Dimensions {
			name := u.State().AgentTypeName(kind)
			if kind.Name() != string(core.AgentClaude) && kind.Name() != string(core.AgentCodex) {
				name += " · an agent you added"
			}
			return accountListCell(gtx, layout.Inset{Top: 9, Bottom: 5, Left: 12, Right: 12}, u.Area("account-group:"+kind.Name(), u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout))
		}))
		def, _ := u.State().DefaultAccount(kind)
		for _, a := range u.accountsOf(kind) {
			c := p.rows[a.ID]
			if c == nil {
				c = &widget.Clickable{}
				p.rows[a.ID] = c
			}
			if c.Clicked(gtx) {
				p.sel, p.adding, p.types, p.testAllShown, p.sheet = a.ID, false, false, false, ""
				u.cancelSignIn()
			}
			selected := p.sel == a.ID && !p.adding && !p.testAllShown
			children = append(children, row(selected, func(gtx layout.Context) layout.Dimensions {
				return u.accountRow(gtx, c, a, a.ID == def.ID && !a.Project(), selected)
			}))
		}
		if kind.Name() == string(core.AgentCodex) {
			children = append(children, u.opencodeGroup(gtx, row)...)
		}
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 10, Left: 12, Right: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &p.add, "btn:account-add", "Add Account…", false)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &p.testAll, "btn:account-test-all", "Test All", false)
				}),
			)
		})
	}))
	p.list.Axis = layout.Vertical
	gtx.Constraints.Min.Y = 0
	dims := u.OverlayList(gtx, &p.list, 2, func(gtx layout.Context, i int) layout.Dimensions {
		if i == 1 {
			return u.forNewSpaces(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	p.joinShown = false
	if p.joined && p.list.Position.First == 0 {
		off := p.list.Position.Offset
		x := dims.Size.X - gtx.Dp(12)
		for _, j := range p.joins {
			r := image.Rect(x, j[0]-off, dims.Size.X, j[1]-off).Intersect(image.Rectangle{Max: dims.Size})
			if !r.Empty() {
				kit.FillRectAt(gtx, r, AccountPanelFill())
				p.joinShown = true
			}
		}
	}
	return dims
}

func (u *SettingsView) forNewSpaces(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Top: 8, Left: 12, Right: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.lookHeading("settings-section:for-new-spaces", "For new spaces", nil)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return InWell(gtx, wellAlone, u.newSpaceAgentRow)
			}),
		)
	})
}

func accountListCell(gtx layout.Context, in layout.Inset, w layout.Widget) layout.Dimensions {
	return accountListCellLined(gtx, in, true, w)
}

func accountListCellLined(gtx layout.Context, in layout.Inset, line bool, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return in.Layout(gtx, w)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !line {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(1), 1))}
			}
			return kit.Hline(theme.Border)(gtx)
		}),
	)
}

func (u *SettingsView) accountRowGround(gtx layout.Context, c *widget.Clickable, selected bool) layout.Dimensions {
	size := gtx.Constraints.Min
	switch {
	case selected:
		r := gtx.Dp(accountPanelR)
		rr := clip.RRect{Rect: image.Rectangle{Max: size}, NW: r, SW: r}
		if !u.Settings.acc.joined {
			rr.NE, rr.SE = r, r
		}
		paint.FillShape(gtx.Ops, AccountPanelFill(), rr.Op(gtx.Ops))
	case c.Hovered():
		kit.FillRect(gtx, size, theme.Hover)
	}
	return layout.Dimensions{Size: size}
}

func (u *SettingsView) AccountKindTag(a core.Account) string {
	if a.Project() {
		file := "from its space.yml"
		if a.Mine {
			file = "from its space.local.yml"
		}
		if sp, ok := u.State().Space(a.SpaceID); ok {
			return sp.Name + " only · " + file
		}
		return file
	}
	if a.Agent.Name() != string(core.AgentClaude) && a.Agent.Name() != string(core.AgentCodex) {
		return "variables"
	}
	switch a.Kind {
	case core.AccountAPIKey:
		return "API key"
	case core.AccountGateway:
		return "gateway"
	}
	if plan := u.accountPlanName(a); plan != "" {
		return plan
	}
	return "plan"
}

func (u *SettingsView) accountPlanName(a core.Account) string {
	if a.ID == core.TerminalAccountID(core.AgentClaude) {
		return u.State().Usage.Snapshot.Plan
	}
	return ""
}

func (u *SettingsView) accountRow(gtx layout.Context, c *widget.Clickable, a core.Account, isDefault, selected bool) layout.Dimensions {
	return u.Area("account:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions { return u.accountRowGround(gtx, c, selected) },
				func(gtx layout.Context) layout.Dimensions {
					return accountListCellLined(gtx, layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}, !selected, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, a.Name).Layout),
									kit.Hspace(8),
									layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.AccountKindTag(a)).Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !isDefault {
											return layout.Dimensions{}
										}
										return layout.Inset{Left: 8}.Layout(gtx, u.Area("account-default:"+string(a.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "new agents use it").Layout))
									}),
								)
							}),
							kit.Vspace(4),
							layout.Rigid(u.Area("account-meter:"+string(a.ID), u.accountMeterLine(a))),
						)
					})
				})
		})
	})(gtx)
}

func (u *SettingsView) accountMeterLine(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		now := gtx.Now
		m := u.State().AccountMeter(a.ID)
		var shown []core.UsageLimit
		for _, l := range m.Limits {
			if l.Kind == "session" || l.Kind == "weekly_all" {
				shown = append(shown, l)
			}
		}
		if len(shown) > 0 {
			var row []layout.FlexChild
			for i, l := range shown {
				if i > 0 {
					row = append(row, kit.Hspace(14))
				}
				l := usage.LiveLimit(l, now)
				name := "5h"
				if l.Kind == "weekly_all" {
					name = "week"
				}
				row = append(row, layout.Rigid(u.smallMeter(name, l, 48, len(shown) == 1 || l.Percent >= 100)))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
		}
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.AccountNoMeter(a, m, now)).Layout(gtx)
	}
}

func (u *SettingsView) AccountNoMeter(a core.Account, m core.AccountMeter, now time.Time) string {
	if spent := monthSpent(m, now); spent > 0 {
		return fmt.Sprintf("$%.2f spent by your agents this month", spent)
	}
	if a.Agent.Name() != string(core.AgentClaude) && a.Agent.Name() != string(core.AgentCodex) {
		return "No meter"
	}
	return "No meter yet"
}

func monthSpent(m core.AccountMeter, now time.Time) float64 {
	if m.SpentFrom.Before(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())) {
		return 0
	}
	return m.Spent
}

func (u *SettingsView) smallMeter(name string, l core.UsageLimit, width unit.Dp, reset bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		prefs := u.State().Settings.UsagePrefs()
		level := prefs.Level(l.Percent)
		ink := theme.Text
		if level != core.UsageLevelNormal {
			ink = usage.UsageColour(level)
		}
		row := []layout.FlexChild{
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout),
			kit.Hspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return usage.UsageBar(gtx, width, l.Percent, usage.UsageColour(level))
			}),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, ink, fmt.Sprintf("%d%%", int(l.Percent))).Layout),
		}
		if reset && !l.ResetsAt.IsZero() {
			row = append(row, kit.Hspace(6), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resets "+usage.ResetShort(l.ResetsAt, gtx.Now)).Layout))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	}
}

func (u *SettingsView) selectedAccount() (core.Account, bool) {
	return u.State().Account(u.Settings.acc.sel)
}

func (u *SettingsView) accountDetail(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	if p.sel == core.OpencodeOwnSignIn {
		return u.opencodeOwnDetail(gtx)
	}
	a, ok := u.selectedAccount()
	if !ok {
		p.sel = core.TerminalAccountID(core.AgentClaude)
		return layout.Dimensions{}
	}
	if p.nameFor != a.ID {
		p.nameFor = a.ID
		p.name.SetText(a.Name)
		p.replacing, p.renaming = false, false
		p.newToken.SetText("")
	}
	if p.rename.Clicked(gtx) && !a.Project() {
		next := a
		next.Name = strings.TrimSpace(p.name.Text())
		u.updateAccount(a, next)
		if p.err == "" {
			p.renaming = false
		}
	}
	if p.renameCancel.Clicked(gtx) {
		p.renaming = false
		p.name.SetText(a.Name)
	}
	if p.test.Clicked(gtx) && u.AccountsSrc() != nil {
		u.AccountsSrc().TestAccount(a, "")
	}
	if p.editKind.Clicked(gtx) {
		u.openEditAccount(a, true)
	}
	if p.useTeam.Clicked(gtx) {
		u.useTeamAgain(gtx.Now, a)
	}
	if p.whatGets.Clicked(gtx) {
		u.openAgentGets(a)
	}
	if p.replace.Clicked(gtx) {
		p.replacing = !p.replacing
	}
	if p.saveToken.Clicked(gtx) && u.AccountsSrc() != nil && !u.HeldInProposal() {
		tok := strings.TrimSpace(p.newToken.Text())
		if tok == "" {
			tok = u.AccountsSrc().SignInToken()
		}
		if tok == "" {
			p.err = "Paste the token, or sign in again."
		} else if err := u.AccountsSrc().SetAccountToken(a.ID, tok); err != nil {
			p.err = err.Error()
		} else {
			p.err, p.replacing = "", false
			p.newToken.SetText("")
			u.cancelSignIn()
			u.AccountsSrc().TestAccount(a, "")
		}
	}
	if p.readAgain.Clicked(gtx) {
		if err := u.dispatchNow(core.ReadSignInAgain{AccountID: a.ID}); err != nil {
			p.err = err.Error()
		}
	}
	if p.signInAgain.Clicked(gtx) && u.AccountsSrc() != nil && !u.HeldInProposal() {
		if a.BrowserSignIn() && u.SignInsSet() {
			if err := u.dispatchNow(core.SignInAgain{AccountID: a.ID, From: core.SignInFromAccounts}); err != nil {
				p.err = err.Error()
			}
		} else {
			p.replacing = true
			u.AccountsSrc().StartSignIn(a.Agent)
		}
	}
	def, _ := u.State().DefaultAccount(a.Agent)
	if p.useNew.Update(gtx) {
		if p.useNew.Value {
			if err := u.dispatchNow(core.SetDefaultAccount{Agent: a.Agent, ID: a.ID, From: core.ChoiceFromSettings}); err != nil {
				p.err = err.Error()
			}
		}
	}
	p.useNew.Value = def.ID == a.ID

	gtx.Constraints.Min.X = 0
	children := []layout.FlexChild{
		layout.Rigid(u.accountHeader(a)),
		u.detailLabel("Signed in"),
		layout.Rigid(u.signedInBox(a)),
		u.detailLabel(u.usageTitle(a)),
		layout.Rigid(u.accountUsage(a)),
		u.detailLabel("Used by"),
	}
	if a.Project() {
		children = append(children, layout.Rigid(u.detailNote(u.projectUsers(a))))
	} else {
		children = append(children,
			layout.Rigid(u.switchLine("checkbox:account-default", &p.useNew, "New "+u.State().AgentTypeName(a.Agent)+" agents on this Mac")),
			kit.Vspace(4),
			layout.Rigid(u.Area("account-used-by", u.detailNote(u.accountUsers(a)))),
		)
		children = append(children, u.opencodeDefaults(a)...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) ownSignInRow(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		if p.ownSignIn.Update(gtx) {
			next := a
			next.OwnSignIn = p.ownSignIn.Value
			u.updateAccount(a, next)
		} else {
			p.ownSignIn.Value = a.OwnSignIn
		}
		rows := []layout.FlexChild{layout.Rigid(u.switchLine("checkbox:account-own-sign-in", &p.ownSignIn, "With No sandbox, claude uses its own sign-in"))}
		if p.ownSignIn.Value {
			rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Area("account-own-sign-in-warning", func(gtx layout.Context) layout.Dimensions {
					return u.CautionBefore(gtx, "account-own-sign-in", u.detailNote("Its agents with No sandbox hold the sign-in themselves, can't move to another account without a restart, and bento can't read their limits off the answers. For claude.ai features bento doesn't carry."))
				})(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

func (u *SettingsView) updateAccount(was, next core.Account) {
	p := &u.Settings.acc
	if err := u.dispatchNow(core.UpdateAccount{Account: next}); err != nil {
		p.err = err.Error()
		return
	}
	p.err = ""
	if u.AccountsSrc() != nil {
		u.AccountsSrc().AccountChanged(was.ID)
	}
}

func (u *SettingsView) detailLabel(text string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 18, Bottom: 8}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, text).Layout)
	})
}

func (u *SettingsView) detailNote(text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func (u *SettingsView) accountHeader(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		if p.renaming && a.Project() {
			p.renaming = false
		}
		title := func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.Text, a.Name)
			l.MaxLines = 2
			return u.Area("account-title", l.Layout)(gtx)
		}
		if p.renaming {
			title = func(gtx layout.Context) layout.Dimensions {
				if p.focusName {
					p.focusName = false
					gtx.Execute(key.FocusCmd{Tag: &p.name})
					p.name.SetCaret(p.name.Len(), 0)
				}
				return buttonsThenEnd(gtx, 8, []layout.Widget{
					func(gtx layout.Context) layout.Dimensions {
						w := min(gtx.Dp(200), gtx.Constraints.Max.X)
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
						return u.uiField(gtx, "field:account-name", &p.name, "Name", false)
					},
					func(gtx layout.Context) layout.Dimensions {
						if t := strings.TrimSpace(p.name.Text()); t == "" || t == a.Name {
							return layout.Dimensions{}
						}
						return u.SmallButton(gtx, &p.rename, "btn:account-rename", "Rename", false)
					},
					func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &p.renameCancel, "btn:account-rename-cancel", "Cancel", false)
					},
				}, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.renaming {
					return title(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(32), 0)
						return title(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 6}.Layout(gtx, u.accountMore(a))
					}),
				)
			}),
			kit.Vspace(4),
			layout.Rigid(u.Area("account-what", u.detailNote(u.accountWhat(a)))),
		)
	}
}

func AccountMoreItems(a core.Account, rename, edit, remove func()) []menus.MenuItem {
	var items []menus.MenuItem
	if !a.Project() {
		items = append(items, menus.MenuItem{Id: "account-rename", Label: "Rename…", Action: rename})
	}
	if a.Way != core.WayTerminal {
		items = append(items, menus.MenuItem{Id: "account-edit", Label: "Edit…", Action: edit})
	}
	if !a.Project() && a.Way != core.WayTerminal {
		items = append(items, menus.Separator(), menus.MenuItem{Id: "account-remove", Label: "Remove Account", Danger: true, Action: remove})
	}
	return items
}

func (u *SettingsView) accountMore(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		items := func() []menus.MenuItem {
			return AccountMoreItems(a, func() {
				p.renaming, p.focusName = true, true
				p.name.SetText(a.Name)
			}, func() {
				u.openEditAccount(a, false)
			}, func() {
				if err := u.dispatchNow(core.RemoveAccount{ID: a.ID}); err != nil {
					p.err = err.Error()
				} else {
					p.sel = core.TerminalAccountID(a.Agent)
				}
			})
		}
		if len(items()) == 0 {
			return layout.Dimensions{}
		}
		p.moreMenu.Area.Activation = pointer.ButtonPrimary
		p.moreMenu.Area.AbsolutePosition = true
		return p.moreMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.LabelledBox("account-more:more", func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &p.more, "btn:account-more", u.Icons().More, p.moreMenu.Area.Active(), 24)
			})(gtx)
		}, items)
	}
}

func (u *SettingsView) accountWhat(a core.Account) string {
	parts := []string{u.State().AgentTypeName(a.Agent)}
	codex := a.Agent.Name() == string(core.AgentCodex)
	switch a.Kind {
	case core.AccountAPIKey:
		parts = append(parts, "an API key")
	case core.AccountGateway:
		parts = append(parts, "a gateway · "+strings.TrimPrefix(strings.TrimPrefix(a.Gateway.URL, "https://"), "http://"))
	default:
		if codex {
			parts = append(parts, "a ChatGPT plan")
		} else if a.Agent.Name() == string(core.AgentClaude) {
			parts = append(parts, "a Claude plan")
		}
	}
	if plan := u.accountPlanName(a); plan != "" {
		parts = append(parts, plan)
	}
	if a.Project() {
		if sp, ok := u.State().Space(a.SpaceID); ok {
			parts = append(parts, sp.Name+" only")
		}
	}
	return strings.Join(parts, " · ")
}

func (u *SettingsView) signedInBox(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		title, about, code := u.wayTitle(a)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					parts := []layout.FlexChild{
						layout.Rigid(u.Area("account-way", u.Label(theme.FontUI, theme.TextSize, theme.Text, title).Layout)),
						kit.Vspace(3),
						layout.Rigid(u.accountState(a)),
						layout.Rigid(u.editKindButton(a)),
					}
					if l, used, ok := u.signInLastOf(a); ok {
						parts = append(parts, u.signInLastRows(a, l, used)...)
					}
					if code != "" {
						parts = append(parts, kit.Vspace(4), layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, code).Layout))
					}
					if a.Project() {
						parts = append(parts, u.spaceAccountLines(a)...)
					}
					if about != "" {
						parts = append(parts, kit.Vspace(3), layout.Rigid(u.detailNote(about)))
					}
					if a.Agent.Name() == string(core.AgentClaude) && a.Way != core.WayTerminal {
						parts = append(parts, kit.Vspace(3), layout.Rigid(u.Area("account-key-stays", u.detailNote("Stays on this Mac. bento adds it to each request; no agent gets it, sandbox or not."))))
					}
					if a.Agent.Name() == string(core.AgentClaude) && a.Way == core.WayTerminal {
						parts = append(parts, kit.Vspace(8), layout.Rigid(u.ownSignInRow(a)))
					}
					if p.replacing {
						parts = append(parts, kit.Vspace(8), layout.Rigid(u.signInStatus(a.Agent.Name())), kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, u.Field("field:account-new-token", "", &p.newToken, "or paste it: sk-ant-oat01-…", false)),
								kit.Hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.SmallButton(gtx, &p.saveToken, "btn:account-save-token", "Store", false)
								}),
							)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12}.Layout(gtx, kit.Hline(theme.Hair))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 12, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					row := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &p.whatGets, "btn:account-gets", "What the Agent Gets…", false)
					}}
					claudeToken := !a.Project() && (a.Way == core.WayBrowser || a.Way == core.WayPaste) && a.Agent.Name() == string(core.AgentClaude)
					if a.BrowserSignIn() || claudeToken {
						row = append(row, func(gtx layout.Context) layout.Dimensions {
							refused, _ := u.signInRefused(a)
							return u.SmallButton(gtx, &p.signInAgain, "btn:account-sign-in-again", "Sign In Again", refused)
						})
					}
					if _, tryAgain := u.signInRefused(a); tryAgain {
						row = append(row, func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &p.readAgain, "btn:account-sign-in-read-again", "Try Again", false)
						})
					}
					if claudeToken {
						row = append(row, func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &p.replace, "btn:account-replace-token", "Paste a New Token", false)
						})
					}
					return buttonsThenEnd(gtx, 8, row, func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &p.test, "btn:account-test", "Test", false)
					})
				})
			}),
		}
		return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
}

func (u *SettingsView) FramedBox(gtx layout.Context, w layout.Widget) layout.Dimensions {
	fill := theme.Well
	if u.Settings.acc.inPanel {
		fill = theme.Popup
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRoundRect(gtx, gtx.Constraints.Min, fill, gtx.Dp(lookWellR))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, w)
}

func (u *SettingsView) wayTitle(a core.Account) (title, about, code string) {
	codex := a.Agent.Name() == string(core.AgentCodex)
	switch a.Way {
	case core.WayTerminal:
		if codex {
			return "In your terminal", "The account codex is signed in to on this Mac, in ~/.codex.", ""
		}
		return "In your terminal", "The account claude is signed in to on this Mac; only this Mac renews it. No agent gets its token, sandbox or not: their requests to Anthropic pass through bento, which adds this sign-in to each one.", ""
	case core.WayBrowser:
		if codex {
			return "Signed in with the browser", "In a Codex home of bento's own; Codex renews it.", ""
		}
		return "Signed in with the browser", "The token is in your Keychain, good for a year.", ""
	case core.WayPaste:
		return "A pasted token", "In your Keychain.", ""
	case core.WayEnv:
		return "A variable from your terminal", "Read from your login shell (~/.zprofile or ~/.zshenv).", "$" + a.Value
	case core.WayScript:
		return "A script", "Runs on your Mac, in your login shell; bento keeps what it printed " + keepName(a.KeepMinutes()) + ".", firstScriptLine(a.Value)
	case core.WayFile:
		return "A file", "Read when the agent asks.", a.Value
	}
	return string(a.Way), "", ""
}

func (u *SettingsView) accountState(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		text, r := "Not tested yet", testNone
		t, tested := u.testOf(a.ID)
		if l, used, ok := u.signInLastOf(a); ok && (used || !tested || t.Running) {
			text, r = u.signInLastLine(a, l, used, gtx.Now)
			if tested && t.Running && u.AccountsSrc() != nil {
				text, r = "Testing…", testNone
			}
			if r == testFailed {
				return u.Area("account-status:"+string(a.ID), u.refusedLine(text))(gtx)
			}
			return u.Area("account-status:"+string(a.ID), u.resultLine(text, r))(gtx)
		}
		if a.ID == core.TerminalAccountID(core.AgentClaude) && !u.State().Usage.Snapshot.At.IsZero() {
			text, r = "Signed in", testDone
			if plan := u.State().Usage.Snapshot.Plan; plan != "" {
				text += " · " + plan
			}
		}
		if u.AccountsSrc() != nil {
			if t, ok := u.testOf(a.ID); ok {
				switch {
				case t.Running:
					text, r = "Testing…", testNone
				case t.OK && !t.Limited:
					if r == testDone {
						text += " · " + t.Line
					} else {
						text = t.Line
					}
					r = testDone
				default:
					text, r = t.Line, testFailed
				}
			}
		}
		return u.Area("account-status:"+string(a.ID), u.resultLine(text, r))(gtx)
	}
}

func (u *SettingsView) dotLine(text string, ink color.NRGBA, filled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := gtx.Dp(7)
				if filled {
					return uiview.FilledDot(gtx, ink, d)
				}
				u.Strokes.Rrect(gtx, image.Rectangle{Max: image.Pt(d, d)}, d/2, 1, ink)
				return layout.Dimensions{Size: image.Pt(d, d)}
			}),
			kit.Hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
		)
	}
}

func (u *SettingsView) usageTitle(a core.Account) string {
	switch {
	case a.ID == core.TerminalAccountID(core.AgentClaude):
		return "Usage · asked every 5 minutes"
	case a.Agent.Name() == string(core.AgentCodex) && a.Kind == core.AccountPlan:
		return "Usage · asked from Codex every 5 minutes"
	case a.Kind == core.AccountPlan:
		return "Usage · as its agents report it"
	}
	return "Spent · at list price"
}

func (u *SettingsView) accountUsage(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		now := gtx.Now
		m := u.State().AccountMeter(a.ID)
		if len(m.Limits) == 0 {
			text := "No meter yet: Claude Code reports a plan's limits once an agent on it has worked."
			switch {
			case monthSpent(m, now) > 0:
				text = fmt.Sprintf("$%.2f by your agents this month, as their status line counts it.", monthSpent(m, now))
			case a.Kind != core.AccountPlan:
				text = "Nothing spent by your agents this month yet."
			case a.Agent.Name() == string(core.AgentCodex):
				text = "No meter yet: bento asks Codex while one of its agents is open."
			}
			return u.Area("account-usage", u.detailNote(text))(gtx)
		}
		var rows []layout.FlexChild
		for i, l := range m.Limits {
			l := usage.LiveLimit(l, now)
			if i > 0 {
				rows = append(rows, kit.Vspace(6))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(86)
						return u.Label(theme.FontUI, theme.TextSize, theme.Text, usageRowName(l)).Layout(gtx)
					}),
					layout.Rigid(u.smallMeter("", l, 150, true)),
				)
			}))
		}
		return u.Area("account-usage", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	}
}

func usageRowName(l core.UsageLimit) string {
	switch l.Kind {
	case "session":
		return "5-hour"
	case "weekly_all":
		return "Week"
	case "weekly_scoped":
		if l.Scope != "" {
			return "Week, " + l.Scope
		}
	case "spend":
		return "Spend limit"
	}
	return l.Name()
}

func (u *SettingsView) accountUsers(a core.Account) string {
	def, _ := u.State().DefaultAccount(a.Agent)
	var on, other []string
	for _, sp := range u.State().Spaces {
		got, src, ok := u.State().SpaceAccount(sp.ID, a.Agent)
		if !ok {
			got, src = def, core.AccountFromDefault
		}
		running := 0
		for _, ag := range u.State().AgentsOn(a.ID) {
			if ag.SpaceID == sp.ID {
				running++
			}
		}
		switch {
		case got.ID == a.ID && running > 0:
			on = append(on, fmt.Sprintf("%s (%s)", sp.Name, usage.AgentsWord(running)))
		case got.ID == a.ID:
			on = append(on, sp.Name)
		case running > 0:
			on = append(on, fmt.Sprintf("%s (%s, until they restart)", sp.Name, usage.AgentsWord(running)))
		case def.ID == a.ID && src == core.AccountFromSpaceProject:
			other = append(other, sp.Name+" uses the repository's")
		case def.ID == a.ID:
			other = append(other, sp.Name+" uses "+got.Name)
		}
	}
	if len(on) == 0 && len(other) == 0 {
		return "No space uses it now."
	}
	text := ""
	if len(on) > 0 {
		text = "Now: " + strings.Join(on, ", ") + "."
	}
	if len(other) > 0 {
		text = strings.TrimSpace(text + " " + strings.Join(other, ", ") + ".")
	}
	return text
}

func (u *SettingsView) projectUsers(a core.Account) string {
	name := "its own space"
	if sp, ok := u.State().Space(a.SpaceID); ok {
		name = sp.Name
	}
	text := "The agents of " + name + ", unless you pick another account there for yourself."
	if n := len(u.State().AgentsOn(a.ID)); n > 0 {
		text += " Now: " + usage.AgentsWord(n) + "."
	}
	return text
}

func (u *SettingsView) accountTestAll(gtx layout.Context) layout.Dimensions {
	var rows []layout.FlexChild
	for _, kind := range u.AccountGroups() {
		for _, a := range u.accountsOf(kind) {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				t, ok := core.AccountTest{}, false
				if u.AccountsSrc() != nil {
					t, ok = u.AccountsSrc().AccountTestOf(a.ID)
				}
				text, r := "Not tested", testNone
				switch {
				case !ok:
				case t.Running:
					text = "Testing…"
				case t.OK:
					text, r = t.Line, testResultOf(t)
				default:
					text, r = "Failed", testFailed
				}
				return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 7, Bottom: 7}, u.Area("account-test:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
					parts := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, a.Name).Layout),
							kit.Hspace(8),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.State().AgentTypeName(a.Agent)).Layout),
							kit.Hspace(12),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.E.Layout(gtx, u.resultLine(text, r))
							}),
						)
					})}
					if ok && !t.Running && !t.OK && t.Line != "" {
						parts = append(parts, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, t.Line)
							l.MaxLines = 3
							return l.Layout(gtx)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
				}))
			}))
		}
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 10}.Layout(gtx, u.detailNote("A test gets the key the account's way, then asks the agent itself one word with it, or its provider where that is free. A failure names the way and its error line. The key is never shown."))
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, "Test All").Layout),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Area("account-test-all", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})(gtx)
			})
		}),
	)
}

func (u *SettingsView) uiField(gtx layout.Context, id string, ed *widget.Editor, hint string, readOnly bool) layout.Dimensions {
	border, fill := theme.BorderLight, theme.Bg
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	if readOnly {
		fill = theme.SurfaceRaised
	}
	ed.ReadOnly = readOnly
	return u.InputBox(gtx, border, fill, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.Editor(ed, hint)
		es.Font = theme.FontUI
		es.TextSize = theme.TextSize
		es.Color = theme.Text
		es.HintColor = theme.TextFaint
		es.SelectionColor = theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	})
}

func testInk(t core.AccountTest) kit.Colour {
	if t.OK && !t.Limited {
		return uiview.SbGreen()
	}
	return theme.Text
}
