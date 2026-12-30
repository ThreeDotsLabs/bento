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
	for _, kind := range u.AccountGroups() {
		name := u.State().AgentTypeName(kind)
		if kind.Name() != string(core.AgentClaude) && kind.Name() != string(core.AgentCodex) {
			name += ", an agent you added"
		}
		def, _ := u.State().DefaultAccount(kind)
		var rows []layout.Widget
		for _, a := range u.accountsOf(kind) {
			c := p.rows[a.ID]
			if c == nil {
				c = &widget.Clickable{}
				p.rows[a.ID] = c
			}
			if c.Clicked(gtx) {
				p.sel, p.adding, p.types, p.testAllShown, p.sheet = a.ID, false, false, false, ""
			}
			selected := p.sel == a.ID && !p.adding && !p.testAllShown
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return u.accountRow(gtx, c, a, a.ID == def.ID && !a.Project(), selected)
			})
		}
		children = append(children, u.accountListGroup("account-group:"+kind.Name(), name, len(children) == 0, rows)...)
		if kind.Name() == string(core.AgentCodex) {
			children = append(children, u.opencodeGroup(gtx)...)
		}
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return Actions(u.smallButton(&p.add, "btn:account-add", "Add Account…"), u.smallButton(&p.testAll, "btn:account-test-all", "Test All"))(gtx)
		})
	}))
	p.list.Axis = layout.Vertical
	gtx.Constraints.Min.Y = 0
	n := 1
	if !p.groupTop {
		n = 2
	}
	defer u.goesOn(gtx, "accounts-list:goes-on", &p.list.List, gtx.Constraints.Max, theme.Popup)
	return u.OverlayPageList(gtx, &p.list, n, func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Max.X -= gtx.Dp(pageGutter)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if i == newAgentsGroupInList {
			return layout.Inset{Top: 8, Bottom: 12}.Layout(gtx, u.newAgentsGroup)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *SettingsView) accountListGroup(id, name string, first bool, rows []layout.Widget) []layout.FlexChild {
	top := unit.Dp(14)
	if first {
		top = 0
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: top, Bottom: 6, Left: 2}.Layout(gtx, u.Area(id, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, name).Layout))
	})}
	wells := make([]int, len(rows))
	for i := range wells {
		wells[i] = 1
	}
	for i, w := range rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return InWellAt(gtx, wells, i, w)
		}))
	}
	return children
}

func accountListCell(gtx layout.Context, in layout.Inset, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return in.Layout(gtx, w)
		}),
		layout.Rigid(kit.Hline(theme.Border)),
	)
}

func (u *SettingsView) accountRowGround(gtx layout.Context, c *widget.Clickable, selected bool) layout.Dimensions {
	size := gtx.Constraints.Min
	switch {
	case selected:
		kit.GroupRowFace(gtx, size, kit.GroupChosenFill(gtx.Source.Focused(c)))
	case c.Hovered():
		kit.GroupRowFace(gtx, size, kit.GroupRowOver(false))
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
		return u.State().PlanName(a.ID)
	}
	return ""
}

func (u *SettingsView) accountRow(gtx layout.Context, c *widget.Clickable, a core.Account, isDefault, selected bool) layout.Dimensions {
	return u.RingedRow(gtx, c, selected, func(gtx layout.Context) layout.Dimensions {
		return u.Area("account:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions { return u.accountRowGround(gtx, c, selected) },
					func(gtx layout.Context) layout.Dimensions {
						return accountRowCell(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
										layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, a.Name).Layout),
										kit.Hspace(8),
										layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.AccountKindTag(a)).Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !isDefault {
												return layout.Dimensions{}
											}
											return layout.Inset{Left: 8}.Layout(gtx, u.newAgentsUseIt(a.Agent, a))
										}),
									)
								}),
								kit.Vspace(3),
								layout.Rigid(u.accountStandLine(a)),
							)
						})
					})
			})
		})(gtx)
	})
}

func accountRowCell(gtx layout.Context, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 8}.Layout(gtx, w)
}

func (u *SettingsView) accountStandLine(a core.Account) layout.Widget {
	if s := u.accountStandOf(a); s.words != "" {
		return u.Area("account-state:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSizeNote, s.ink(), s.words)
			l.MaxLines = 1
			return l.Layout(gtx)
		})
	}
	return u.Area("account-meter:"+string(a.ID), u.accountMeterLine(a))
}

func (u *SettingsView) accountMeterLine(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		now := gtx.Now
		m := u.State().AccountMeter(a.ID)
		shown := core.UsageSnapshot{Limits: m.Limits}.Visible(core.UsagePrefs{Compact: true}, now)
		if len(shown) > 0 {
			var row []layout.FlexChild
			for i, l := range shown {
				if i > 0 {
					row = append(row, kit.Hspace(14))
				}
				name := "5h"
				switch {
				case l.Kind == "weekly_all":
					name = "week"
				case l.Kind != "session":
					name = l.Label()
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
	if a.SignsInItself() {
		return u.State().NoReadingWords(a)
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
	submitted := false
	for {
		ev, ok := p.name.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok && p.renaming {
			submitted = true
		}
	}
	name := strings.TrimSpace(p.name.Text())
	if submitted && name == a.Name {
		p.renaming = false
	} else if (p.rename.Clicked(gtx) || submitted && name != "") && !a.Project() {
		next := a
		next.Name = name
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
			p.err = "Paste the key."
		} else if err := u.AccountsSrc().SetAccountToken(a.ID, tok); err != nil {
			p.err = err.Error()
		} else {
			p.err, p.replacing = "", false
			p.newToken.SetText("")
			u.AccountsSrc().TestAccount(a, "")
		}
	}
	if p.signInAgain.Clicked(gtx) && u.AccountsSrc() != nil && !u.HeldInProposal() && u.State().ProgramMissing(a.Agent) == "" {
		if err := u.dispatchNow(core.SignInAgain{AccountID: a.ID, From: core.SignInFromAccounts}); err != nil {
			p.err = err.Error()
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

	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	children := []layout.FlexChild{layout.Rigid(u.accountHeader(a))}
	if n := u.accountNotice(a); n != nil {
		children = append(children, kit.Vspace(noticeGap), layout.Rigid(n))
	}
	children = append(children, u.detailLabel("Signed in"))
	if a.SignsInItself() {
		children = append(children,
			layout.Rigid(u.planSignedInBox(a)),
			kit.Vspace(8),
			layout.Rigid(u.Area("account-plan-note", u.detailNote(PlanSignInNote))),
		)
		if w := a.TokenWayIgnored(); w != "" {
			children = append(children, kit.Vspace(3), layout.Rigid(u.Area("account-token-ignored", u.detailNote(w))))
		}
		if a.Project() {
			children = append(children, u.spaceAccountFile(a)...)
		}
	} else {
		children = append(children, layout.Rigid(u.signedInBox(a)))
	}
	if a.Kind == core.AccountGateway {
		children = append(children, u.detailLabel("Models"), layout.Rigid(u.pageModels(a)))
	}
	children = append(children,
		u.detailLabel(u.usageTitle(a)),
		layout.Rigid(u.detailNote(u.usageFrom(a))),
		kit.Vspace(6),
		layout.Rigid(u.accountUsage(a)),
		u.detailLabel("Used by"),
	)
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
		return layout.Inset{Top: 22, Bottom: 8}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, text).Layout)
	})
}

func (u *SettingsView) detailNote(text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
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
			l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, a.Name)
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
		more := u.accountMore(a)
		if p.renaming {
			more = nil
		}
		return InWell(gtx, wellAlone, func(gtx layout.Context) layout.Dimensions {
			return u.HeroView(gtx, Hero{ID: "account-hero", Tile: u.HeroIcon(accountIcon(a)), TitleW: title,
				Under:  u.Area("account-what", u.detailNote(u.accountWhat(a))),
				Action: more})
		})
	}
}

func accountIcon(a core.Account) string {
	switch a.Kind {
	case core.AccountAPIKey:
		return "key"
	case core.AccountGateway:
		return "cloud"
	}
	return "user-circle"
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
		way := func(gtx layout.Context) layout.Dimensions {
			return InWell(gtx, wellAlone, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					parts := []layout.FlexChild{
						layout.Rigid(u.Area("account-way", u.Label(theme.FontUI, theme.TextSize, theme.Text, title).Layout)),
					}
					if !u.accountStandOf(a).test {
						parts = append(parts, kit.Vspace(3), layout.Rigid(u.accountState(a)))
					}
					parts = append(parts, layout.Rigid(u.editKindButton(a)))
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
					if p.replacing {
						parts = append(parts, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, u.Field("field:account-new-token", "", &p.newToken, pastedKeyHint(a), false)),
								kit.Hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.SmallButton(gtx, &p.saveToken, "btn:account-save-token", "Store", false)
								}),
							)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
				})
			})
		}
		off := ""
		buttons := []layout.Widget{u.smallButton(&p.whatGets, "btn:account-gets", "What the Agent Gets…")}
		if a.BrowserSignIn() {
			off = u.State().ProgramMissing(a.Agent)
			buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
				if off != "" {
					return u.DisabledRowButton(gtx, "btn:account-sign-in-again", "Sign In Again", off)
				}
				return u.rowButton(gtx, &p.signInAgain, "btn:account-sign-in-again", "Sign In Again")
			})
		}
		if claudePastedKey(a) {
			buttons = append(buttons, u.smallButton(&p.replace, "btn:account-replace-token", "Paste a New Key"))
		}
		buttons = append(buttons, u.smallButton(&p.test, "btn:account-test", "Test"))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(way),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return flowMiddle(gtx, 8, 8, buttons...) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if off == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 6}.Layout(gtx, u.Area("account-sign-in-again:off", u.detailNote(off)))
			}),
		)
	}
}

func claudePastedKey(a core.Account) bool {
	return !a.Project() && !a.SignsInItself() && (a.Way == core.WayBrowser || a.Way == core.WayPaste) && a.Agent.Name() == string(core.AgentClaude)
}

func pastedKeyHint(a core.Account) string {
	if a.Kind == core.AccountGateway {
		return "sk-or-…"
	}
	return "sk-ant-api03-…"
}

func (u *SettingsView) FramedBox(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.GroupFace(gtx, gtx.Constraints.Min)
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
		return "In your terminal", "The account claude is signed in to on this Mac, as in your terminal. bento adds nothing to its requests.", ""
	case core.WayBrowser:
		if codex {
			return "Signed in with the browser", "In a Codex home of bento's own; Codex renews it.", ""
		}
		return "Signed in with the browser", u.secretsKept("The token is in your Keychain, good for a year."), ""
	case core.WayPaste:
		return "A pasted token", u.secretsKept("In your Keychain."), ""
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
	return u.accountStateOf(a, true)
}

func (u *SettingsView) sheetAccountState(a core.Account) layout.Widget {
	return u.accountStateOf(a, false)
}

func (u *SettingsView) accountStateOf(a core.Account, output bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		text, r := "Not tested yet", testNone
		if u.AccountsSrc() != nil {
			if t, ok := u.testOf(a.ID); ok {
				switch {
				case t.Running:
					text, r = "Testing…", testNone
				case t.OK && !t.Limited:
					text, r = u.testedWords(t), testDone
				default:
					text, r = t.Line, testFailed
				}
			}
		}
		line := u.Area("account-status:"+string(a.ID), u.resultLine(text, r))
		t, ok := u.testOf(a.ID)
		if !ok || !t.Running || u.AccountsSrc() == nil {
			if t, shown := u.stateTest(a); shown && output {
				line = u.withTestOutput(line, "account-status:"+string(a.ID), u.failedLineLead, a, t)
			}
			return line(gtx)
		}
		return u.UnderLoad(gtx, "account-test-wait:"+string(a.ID), accountTestLoad(a, t), layout.Inset{}, line)
	}
}

func (u *SettingsView) stateTest(a core.Account) (core.AccountTest, bool) {
	t, ok := u.testOf(a.ID)
	if !ok || t.Running || u.AccountsSrc() == nil {
		return core.AccountTest{}, false
	}
	return t, true
}

func accountTestLoad(a core.Account, t core.AccountTest) kit.Load {
	agent := a.Agent
	if agent == "" {
		agent = core.AgentClaude
	}
	return kit.Load{What: agent.Name() + " is asking with this sign-in whether it works", Op: "account/test/" + string(agent), Since: t.At}
}

func (u *SettingsView) dotLine(text string, ink color.NRGBA, filled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := gtx.Dp(dotLineDot)
				if filled {
					return uiview.FilledDot(gtx, ink, d)
				}
				u.Strokes.Rrect(gtx, image.Rectangle{Max: image.Pt(d, d)}, d/2, 1, ink)
				return layout.Dimensions{Size: image.Pt(d, d)}
			}),
			kit.Hspace(dotLineGap),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
		)
	}
}

const (
	dotLineDot unit.Dp = 7
	dotLineGap unit.Dp = 6
)

func dotLineLead(gtx layout.Context) int { return gtx.Dp(dotLineDot) + gtx.Dp(dotLineGap) }

func (u *SettingsView) usageTitle(a core.Account) string {
	if a.Kind == core.AccountPlan || a.ID == core.TerminalAccountID(core.AgentClaude) {
		return "Usage"
	}
	return "Spent"
}

func (u *SettingsView) usageFrom(a core.Account) string {
	switch {
	case a.Agent.Name() == string(core.AgentCodex) && a.Kind == core.AccountPlan:
		return "Asked from Codex every 5 minutes."
	case u.usageTitle(a) == "Usage":
		return "As its agents report it."
	case u.State().AccountMeter(a.ID).Billed:
		return "As its gateway billed it."
	}
	return "At list price."
}

func (u *SettingsView) accountUsage(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		now := gtx.Now
		m := u.State().AccountMeter(a.ID)
		if len(m.Limits) == 0 {
			text := "No meter yet: Claude Code reports a plan's limits once an agent on it has worked."
			switch {
			case monthSpent(m, now) > 0 && m.Billed:
				text = fmt.Sprintf("$%.2f billed for your agents this month, as the gateway's answers said.", monthSpent(m, now))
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
		return "Week, " + l.ScopeName()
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
						parts = append(parts, kit.Vspace(6), layout.Rigid(u.SaidTerm("account-test-said:"+string(a.ID), t.Line, 3)))
					}
					if ok {
						parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.testOutputLink(gtx, "account-test:"+string(a.ID), 0, a, t)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
				}))
			}))
		}
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 10}.Layout(gtx, u.detailNote("Resolves the key and sends a one-word test via the agent or provider. Failures show the source and error line; the key is never displayed."))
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

func (u *SettingsView) UIField(gtx layout.Context, id string, ed *widget.Editor, hint string) layout.Dimensions {
	return u.uiField(gtx, id, ed, hint, false)
}

func (u *SettingsView) uiField(gtx layout.Context, id string, ed *widget.Editor, hint string, readOnly bool) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	ed.ReadOnly = readOnly
	return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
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
