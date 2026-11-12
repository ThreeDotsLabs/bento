package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) accountList(gtx layout.Context) layout.Dimensions {
	p := &u.settings.acc
	var children []layout.FlexChild
	for _, kind := range u.accountGroups() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			name := u.state.AgentTypeName(kind)
			if kind.Name() != string(core.AgentClaude) && kind.Name() != string(core.AgentCodex) {
				name += " · an agent you added"
			}
			return accountListCell(gtx, layout.Inset{Top: 9, Bottom: 5, Left: 12, Right: 12}, u.area("account-group:"+kind.Name(), u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout))
		}))
		def, _ := u.state.DefaultAccount(kind)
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
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.accountRow(gtx, c, a, a.ID == def.ID && !a.Project(), p.sel == a.ID && !p.adding && !p.testAllShown)
			}))
		}
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 10, Left: 12, Right: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &p.add, "btn:account-add", "+  Add Account…", false)
				}),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &p.testAll, "btn:account-test-all", "Test All", false)
				}),
			)
		})
	}))
	return u.pageScrolled(gtx, &p.list, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func accountListCell(gtx layout.Context, in layout.Inset, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return in.Layout(gtx, w)
		}),
		layout.Rigid(hline(theme.Border)),
	)
}

func (u *UI) accountKindTag(a core.Account) string {
	if a.Project() {
		if sp, ok := u.state.Space(a.SpaceID); ok {
			return sp.Name + " only · from its space.yml"
		}
		return "from a space.yml"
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

func (u *UI) accountPlanName(a core.Account) string {
	if a.ID == core.TerminalAccountID(core.AgentClaude) {
		return u.state.Usage.Snapshot.Plan
	}
	return ""
}

func (u *UI) accountRow(gtx layout.Context, c *widget.Clickable, a core.Account, isDefault, selected bool) layout.Dimensions {
	return u.area("account:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					switch {
					case selected:
						fillRect(gtx, gtx.Constraints.Min, theme.Selected)
					case c.Hovered():
						fillRect(gtx, gtx.Constraints.Min, theme.Hover)
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, a.Name).Layout),
									hspace(8),
									layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.accountKindTag(a)).Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !isDefault {
											return layout.Dimensions{}
										}
										return layout.Inset{Left: 8}.Layout(gtx, u.area("account-default:"+string(a.ID), u.label(theme.FontUI, theme.TextSizeSmall, theme.Accent, "new agents use it").Layout))
									}),
								)
							}),
							vspace(4),
							layout.Rigid(u.area("account-meter:"+string(a.ID), u.accountMeterLine(a))),
						)
					})
				})
		})
	})(gtx)
}

func (u *UI) accountMeterLine(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		now := gtx.Now
		m := u.state.AccountMeter(a.ID)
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
					row = append(row, hspace(14))
				}
				l := liveLimit(l, now)
				name := "5h"
				if l.Kind == "weekly_all" {
					name = "week"
				}
				row = append(row, layout.Rigid(u.smallMeter(name, l, 48, len(shown) == 1 || l.Percent >= 100)))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
		}
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.accountNoMeter(a, m, now)).Layout(gtx)
	}
}

func (u *UI) accountNoMeter(a core.Account, m core.AccountMeter, now time.Time) string {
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

func liveLimit(l core.UsageLimit, now time.Time) core.UsageLimit {
	if !l.ResetsAt.IsZero() && !now.Before(l.ResetsAt) {
		l.Percent = 0
	}
	return l
}

func (u *UI) smallMeter(name string, l core.UsageLimit, width unit.Dp, reset bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		prefs := u.state.Settings.UsagePrefs()
		level := prefs.Level(l.Percent)
		ink := theme.Text
		if level != core.UsageLevelNormal {
			ink = usageColour(level)
		}
		row := []layout.FlexChild{
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout),
			hspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return usageBar(gtx, width, l.Percent, usageColour(level)) }),
			hspace(6),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, ink, fmt.Sprintf("%d%%", int(l.Percent))).Layout),
		}
		if reset && !l.ResetsAt.IsZero() {
			row = append(row, hspace(6), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resets "+resetShort(l.ResetsAt, gtx.Now)).Layout))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	}
}

func resetShort(at, now time.Time) string {
	at = at.In(now.Location())
	if at.Sub(now) < 24*time.Hour {
		return at.Format("15:04")
	}
	return at.Format("Monday")
}

func (u *UI) selectedAccount() (core.Account, bool) {
	return u.state.Account(u.settings.acc.sel)
}

func (u *UI) accountDetail(gtx layout.Context) layout.Dimensions {
	p := &u.settings.acc
	a, ok := u.selectedAccount()
	if !ok {
		p.sel = core.TerminalAccountID(core.AgentClaude)
		return layout.Dimensions{}
	}
	if p.nameFor != a.ID {
		p.nameFor = a.ID
		p.name.SetText(a.Name)
		p.replacing = false
		p.newToken.SetText("")
	}
	if p.rename.Clicked(gtx) && !a.Project() {
		next := a
		next.Name = strings.TrimSpace(p.name.Text())
		u.updateAccount(a, next)
	}
	if p.test.Clicked(gtx) && u.accountsSrc != nil {
		u.accountsSrc.TestAccount(a, "")
	}
	if p.whatGets.Clicked(gtx) {
		u.openAgentGets(a)
	}
	if p.remove.Clicked(gtx) {
		if err := u.dispatchNow(core.RemoveAccount{ID: a.ID}); err != nil {
			p.err = err.Error()
		} else {
			p.sel = core.TerminalAccountID(a.Agent)
		}
	}
	if p.replace.Clicked(gtx) {
		p.replacing = !p.replacing
	}
	if p.saveToken.Clicked(gtx) && u.accountsSrc != nil && !u.heldInProposal() {
		tok := strings.TrimSpace(p.newToken.Text())
		if tok == "" {
			tok = u.accountsSrc.SignInToken()
		}
		if tok == "" {
			p.err = "Paste the token, or sign in again."
		} else if err := u.accountsSrc.SetAccountToken(a.ID, tok); err != nil {
			p.err = err.Error()
		} else {
			p.err, p.replacing = "", false
			p.newToken.SetText("")
			u.cancelSignIn()
			u.accountsSrc.TestAccount(a, "")
		}
	}
	if p.signInAgain.Clicked(gtx) && u.accountsSrc != nil && !u.heldInProposal() {
		if a.BrowserSignIn() && u.signInTabs != nil {
			if err := u.dispatchNow(core.SignInAgain{AccountID: a.ID}); err != nil {
				p.err = err.Error()
			} else {
				u.stepAsideForSignIn()
			}
		} else {
			p.replacing = true
			u.accountsSrc.StartSignIn(a.Agent)
		}
	}
	def, _ := u.state.DefaultAccount(a.Agent)
	if p.useNew.Update(gtx) {
		if p.useNew.Value {
			if err := u.dispatchNow(core.SetDefaultAccount{Agent: a.Agent, ID: a.ID}); err != nil {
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
			layout.Rigid(u.checkbox("checkbox:account-default", &p.useNew, "New "+u.state.AgentTypeName(a.Agent)+" agents on this Mac")),
			vspace(4),
			layout.Rigid(u.area("account-used-by", u.detailNote(u.accountUsers(a)))),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) ownSignInRow(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.settings.acc
		if p.ownSignIn.Update(gtx) {
			next := a
			next.OwnSignIn = p.ownSignIn.Value
			u.updateAccount(a, next)
		} else {
			p.ownSignIn.Value = a.OwnSignIn
		}
		rows := []layout.FlexChild{layout.Rigid(u.checkbox("checkbox:account-own-sign-in", &p.ownSignIn, "With No sandbox, claude uses its own sign-in"))}
		if p.ownSignIn.Value {
			rows = append(rows, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), "Then its agents with No sandbox hold the sign-in themselves, can't move to another account without a restart, and bento can't read their limits off the answers. For claude.ai features bento doesn't carry.")
				l.MaxLines = 0
				return layout.Inset{Left: 26}.Layout(gtx, u.area("account-own-sign-in-warning", l.Layout))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

func (u *UI) updateAccount(was, next core.Account) {
	p := &u.settings.acc
	if err := u.dispatchNow(core.UpdateAccount{Account: next}); err != nil {
		p.err = err.Error()
		return
	}
	p.err = ""
	if u.accountsSrc != nil {
		u.accountsSrc.AccountChanged(was.ID)
	}
}

func (u *UI) detailLabel(text string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 16, Bottom: 8}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, text).Layout)
	})
}

func (u *UI) detailNote(text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func (u *UI) accountHeader(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.settings.acc
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(200), gtx.Dp(200)
						return u.uiField(gtx, "field:account-name", &p.name, "Name", a.Project())
					}),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if a.Project() || strings.TrimSpace(p.name.Text()) == a.Name {
							return layout.Dimensions{}
						}
						return u.nowButton(gtx, &p.rename, "btn:account-rename", "Rename")
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if a.Project() || a.Way == core.WayTerminal {
							return layout.Dimensions{}
						}
						return u.quietLink(gtx, &p.remove, "btn:account-remove", "Remove Account")
					}),
				)
			}),
			vspace(5),
			layout.Rigid(u.area("account-what", u.detailNote(u.accountWhat(a)))),
		)
	}
}

func (u *UI) accountWhat(a core.Account) string {
	parts := []string{u.state.AgentTypeName(a.Agent)}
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
		if sp, ok := u.state.Space(a.SpaceID); ok {
			parts = append(parts, sp.Name+" only")
		}
	}
	return strings.Join(parts, " · ")
}

func (u *UI) signedInBox(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.settings.acc
		title, about, code := u.wayTitle(a)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					parts := []layout.FlexChild{
						layout.Rigid(u.area("account-way", u.label(theme.FontUI, theme.TextSize, theme.Text, title).Layout)),
						vspace(3),
						layout.Rigid(u.accountState(a)),
					}
					if code != "" {
						parts = append(parts, vspace(4), layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, code).Layout))
					}
					if about != "" {
						parts = append(parts, vspace(3), layout.Rigid(u.detailNote(about)))
					}
					if a.Agent.Name() == string(core.AgentClaude) && a.Way != core.WayTerminal {
						parts = append(parts, vspace(3), layout.Rigid(u.area("account-key-stays", u.detailNote("Stays on this Mac. bento adds it to each request; no agent gets it, sandbox or not."))))
					}
					if a.Agent.Name() == string(core.AgentClaude) && a.Way == core.WayTerminal {
						parts = append(parts, vspace(8), layout.Rigid(u.ownSignInRow(a)))
					}
					if p.replacing {
						parts = append(parts, vspace(8), layout.Rigid(u.signInStatus(a.Agent.Name())), vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, u.field("field:account-new-token", "", &p.newToken, "or paste it: sk-ant-oat01-…", false)),
								hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.nowButton(gtx, &p.saveToken, "btn:account-save-token", "Store")
								}),
							)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
				})
			}),
			layout.Rigid(hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 12, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					row := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &p.whatGets, "btn:account-gets", "What the Agent Gets…")
						}),
					}
					claudeToken := !a.Project() && (a.Way == core.WayBrowser || a.Way == core.WayPaste) && a.Agent.Name() == string(core.AgentClaude)
					if a.BrowserSignIn() || claudeToken {
						row = append(row, hspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &p.signInAgain, "btn:account-sign-in-again", "Sign In Again")
						}))
					}
					if claudeToken {
						row = append(row, hspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &p.replace, "btn:account-replace-token", "Paste a New Token")
						}))
					}
					row = append(row, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &p.test, "btn:account-test", "Test", false)
						}))
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
				})
			}),
		}
		return u.framedBox(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
}

func (u *UI) framedBox(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(6))
			u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Border, gtx.Dp(6))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, w)
}

func (u *UI) wayTitle(a core.Account) (title, about, code string) {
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

func (u *UI) accountState(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		text, ink, filled := "Not tested yet", theme.TextFaint, false
		if a.ID == core.TerminalAccountID(core.AgentClaude) && !u.state.Usage.Snapshot.At.IsZero() {
			text, ink, filled = "Signed in", sbGreen(), true
			if plan := u.state.Usage.Snapshot.Plan; plan != "" {
				text += " · " + plan
			}
		}
		if u.accountsSrc != nil {
			if t, ok := u.accountsSrc.AccountTestOf(a.ID); ok {
				switch {
				case t.Running:
					text, ink, filled = "Testing…", theme.TextDim, false
				case t.Limited:
					text, ink, filled = t.Line, sbAmber(), true
				case t.OK:
					if ink == sbGreen() {
						text += " · " + t.Line
					} else {
						text = t.Line
					}
					ink, filled = sbGreen(), true
				default:
					text, ink, filled = t.Line, sbRed(), true
				}
			}
		}
		return u.area("account-status:"+string(a.ID), u.dotLine(text, ink, filled))(gtx)
	}
}

func (u *UI) dotLine(text string, ink color.NRGBA, filled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := gtx.Dp(7)
				if filled {
					return filledDot(gtx, ink, d)
				}
				u.strokes.rrect(gtx, image.Rectangle{Max: image.Pt(d, d)}, d/2, 1, ink)
				return layout.Dimensions{Size: image.Pt(d, d)}
			}),
			hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
		)
	}
}

func (u *UI) usageTitle(a core.Account) string {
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

func (u *UI) accountUsage(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		now := gtx.Now
		m := u.state.AccountMeter(a.ID)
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
			return u.area("account-usage", u.detailNote(text))(gtx)
		}
		var rows []layout.FlexChild
		for i, l := range m.Limits {
			l := liveLimit(l, now)
			if i > 0 {
				rows = append(rows, vspace(6))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(86)
						return u.label(theme.FontUI, theme.TextSize, theme.Text, usageRowName(l)).Layout(gtx)
					}),
					layout.Rigid(u.smallMeter("", l, 150, true)),
				)
			}))
		}
		return u.area("account-usage", func(gtx layout.Context) layout.Dimensions {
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

func (u *UI) accountUsers(a core.Account) string {
	def, _ := u.state.DefaultAccount(a.Agent)
	var on, other []string
	for _, sp := range u.state.Spaces {
		got, src, ok := u.state.SpaceAccount(sp.ID, a.Agent)
		if !ok {
			got, src = def, core.AccountFromDefault
		}
		running := 0
		for _, ag := range u.state.AgentsOn(a.ID) {
			if ag.SpaceID == sp.ID {
				running++
			}
		}
		switch {
		case got.ID == a.ID && running > 0:
			on = append(on, fmt.Sprintf("%s (%s)", sp.Name, agentsWord(running)))
		case got.ID == a.ID:
			on = append(on, sp.Name)
		case running > 0:
			on = append(on, fmt.Sprintf("%s (%s, until they restart)", sp.Name, agentsWord(running)))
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

func (u *UI) projectUsers(a core.Account) string {
	name := "its own space"
	if sp, ok := u.state.Space(a.SpaceID); ok {
		name = sp.Name
	}
	text := "The agents of " + name + ", unless you pick another account there for yourself."
	if n := len(u.state.AgentsOn(a.ID)); n > 0 {
		text += " Now: " + agentsWord(n) + "."
	}
	return text
}

func agentsWord(n int) string {
	if n == 1 {
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}

func (u *UI) accountTestAll(gtx layout.Context) layout.Dimensions {
	var rows []layout.FlexChild
	for _, kind := range u.accountGroups() {
		for _, a := range u.accountsOf(kind) {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				t, ok := core.AccountTest{}, false
				if u.accountsSrc != nil {
					t, ok = u.accountsSrc.AccountTestOf(a.ID)
				}
				text, ink := "Not tested", theme.TextFaint
				switch {
				case !ok:
				case t.Running:
					text, ink = "Testing…", theme.TextDim
				case t.OK:
					text, ink = t.Line, testInk(t)
				default:
					text, ink = "Failed", sbRed()
				}
				return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 7, Bottom: 7}, u.area("account-test:"+string(a.ID), func(gtx layout.Context) layout.Dimensions {
					parts := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, a.Name).Layout),
							hspace(8),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.state.AgentTypeName(a.Agent)).Layout),
							hspace(12),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.E.Layout(gtx, u.dotLine(text, ink, ok && !t.Running))
							}),
						)
					})}
					if ok && !t.Running && !t.OK && t.Line != "" {
						parts = append(parts, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, t.Line)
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
		layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Test All").Layout),
		vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.framedBox(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.area("account-test-all", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})(gtx)
			})
		}),
	)
}

func (u *UI) uiField(gtx layout.Context, id string, ed *widget.Editor, hint string, readOnly bool) layout.Dimensions {
	border, fill := theme.BorderLight, theme.Bg
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	if readOnly {
		fill = theme.SurfaceRaised
	}
	ed.ReadOnly = readOnly
	return u.inputBox(gtx, border, fill, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := u.editor(ed, hint)
		es.Font = theme.FontUI
		es.TextSize = theme.TextSize
		es.Color = theme.Text
		es.HintColor = theme.TextFaint
		es.SelectionColor = theme.TextSelection
		return u.area(id, es.Layout)(gtx)
	})
}

func (u *UI) quietLink(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.linkWith(gtx, c, id, text, theme.TextSizeSmall, theme.TextDim, theme.Text, theme.Text)
}

func testInk(t core.AccountTest) colour {
	switch {
	case t.Limited:
		return sbAmber()
	case t.OK:
		return sbGreen()
	}
	return sbRed()
}
