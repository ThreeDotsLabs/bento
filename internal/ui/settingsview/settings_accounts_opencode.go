package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *SettingsView) opencodeGroup(gtx layout.Context) []layout.FlexChild {
	p := &u.Settings.acc
	if p.ocRows == nil {
		p.ocRows = map[core.ID]*widget.Clickable{}
	}
	if p.ocOwn.Clicked(gtx) {
		p.sel, p.adding, p.types, p.testAllShown, p.sheet = core.OpencodeOwnSignIn, false, false, false, ""
	}
	ownSel := p.sel == core.OpencodeOwnSignIn && !p.adding && !p.testAllShown
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return accountListCell(gtx, layout.Inset{Top: 9, Bottom: 5, Left: 12, Right: 12}, u.Area("account-group:"+core.AgentOpencode.Name(), u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, core.AgentOpencode.Display()).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.opencodeRow(gtx, &p.ocOwn, core.OpencodeOwnSignIn, core.OpencodeOwnSignInName, "", "", ownSel, u.detailNote("For the providers bento has no account for; bento doesn't count it."))
		}),
	}
	for _, prov := range core.Providers {
		def, hasDef := u.State().DefaultProviderAccount(prov)
		for _, a := range u.State().ProviderAccounts(prov) {
			c := p.ocRows[a.ID]
			if c == nil {
				c = &widget.Clickable{}
				p.ocRows[a.ID] = c
			}
			if c.Clicked(gtx) {
				p.sel, p.adding, p.types, p.testAllShown, p.sheet = a.ID, false, false, false, ""
			}
			right := ""
			if hasDef && def.ID == a.ID {
				right = "default for " + prov.Display()
			}
			also := "also " + a.Agent.Display() + "'s · "
			meter := u.accountMeterLine(a)
			selected := p.sel == a.ID && !p.adding && !p.testAllShown
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				line := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, also).Layout),
						layout.Flexed(1, meter),
					)
				}
				return u.opencodeRow(gtx, c, a.ID, a.Name, u.AccountKindTag(a), right, selected, line)
			}))
		}
	}
	return children
}

func (u *SettingsView) opencodeRow(gtx layout.Context, c *widget.Clickable, id core.ID, name, tag, right string, selected bool, meter layout.Widget) layout.Dimensions {
	return u.RingedRow(gtx, c, selected, func(gtx layout.Context) layout.Dimensions {
		return u.Area("opencode-account:"+string(id), func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions { return u.accountRowGround(gtx, c, selected) },
					func(gtx layout.Context) layout.Dimensions {
						return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
										layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout),
										kit.Hspace(8),
										layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, tag).Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if right == "" {
												return layout.Dimensions{}
											}
											return layout.Inset{Left: 8}.Layout(gtx, u.Area("opencode-default:"+string(id), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, right).Layout))
										}),
									)
								}),
								kit.Vspace(4),
								layout.Rigid(meter),
							)
						})
					})
			})
		})(gtx)
	})
}

func (u *SettingsView) opencodeDefaults(a core.Account) []layout.FlexChild {
	prov := a.Provider()
	if prov == "" || a.Project() {
		return nil
	}
	p := &u.Settings.acc
	i := providerIndex(prov)
	return []layout.FlexChild{
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			b := &p.ocUse[i]
			if b.Update(gtx) {
				id := core.OpencodeOwnSignIn
				if b.Value {
					id = a.ID
				}
				if err := u.dispatchNow(core.SetProviderDefault{Provider: prov, ID: id}); err != nil {
					p.err = err.Error()
				}
			}
			def, ok := u.State().DefaultProviderAccount(prov)
			b.Value = ok && def.ID == a.ID
			return u.switchLine("checkbox:account-opencode-default:"+string(prov), b, "Default for OpenCode's "+prov.Display()+" models")(gtx)
		}),
		kit.Vspace(4),
		layout.Rigid(u.detailNote("One meter and one budget, whichever agent spends it: " + a.Agent.Display() + "'s and OpenCode's.")),
	}
}

func (u *SettingsView) opencodeOwnDetail(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	gtx.Constraints.Min.X = 0
	children := []layout.FlexChild{
		layout.Rigid(u.Area("account-head", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.Text, core.OpencodeOwnSignInName).Layout),
				kit.Vspace(4),
				layout.Rigid(u.detailNote("The providers signed in in OpenCode on this Mac (/connect in its screen). bento doesn't count what they spend.")),
			)
		})),
		u.detailLabel("Who pays in OpenCode tabs"),
	}
	for _, prov := range core.Providers {
		prov := prov
		line := prov.Display() + "'s models: " + core.OpencodeOwnSignInName
		if a, ok := u.State().DefaultProviderAccount(prov); ok {
			line = prov.Display() + "'s models: " + a.Name + ", through bento"
		}
		children = append(children, layout.Rigid(u.Area("opencode-pays:"+string(prov), u.detailNote(line))))
	}
	children = append(children, layout.Rigid(u.detailNote("Every other provider (GitHub Copilot, Google, a local Ollama…): "+core.OpencodeOwnSignInName+".")))
	for _, prov := range core.Providers {
		if len(u.State().ProviderAccounts(prov)) == 0 {
			continue
		}
		prov, i := prov, providerIndex(prov)
		children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			b := &p.ocOwnUse[i]
			if b.Update(gtx) {
				var id core.ID
				if b.Value {
					id = core.OpencodeOwnSignIn
				}
				if err := u.dispatchNow(core.SetProviderDefault{Provider: prov, ID: id}); err != nil {
					p.err = err.Error()
				}
			}
			b.Value = u.State().OwnSignInDefault(prov)
			return u.switchLine("checkbox:account-opencode-own:"+string(prov), b, "Default for OpenCode's "+prov.Display()+" models")(gtx)
		}))
	}
	on := u.State().Settings.OpencodeSignInBoxed
	children = append(children,
		u.detailLabel("In sandboxes and on remote environments"),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			b := &p.ocBoxed
			if b.Update(gtx) {
				if err := u.dispatchNow(core.SetOpencodeSignInBoxed{On: b.Value}); err != nil {
					p.err = err.Error()
				}
			}
			b.Value = u.State().Settings.OpencodeSignInBoxed
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !b.Value {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Caution(gtx, "setting:opencode-sign-in-boxed", kit.CautionSizeSmall)
					})
				}),
				layout.Flexed(1, u.switchLine("checkbox:opencode-sign-in-boxed", b, "Use in sandboxes and on remote environments")),
			)
		}),
		kit.Vspace(4),
		layout.Rigid(u.Area("setting-line:opencode-sign-in-boxed", u.detailNote(opencodeBoxedWords(on)))),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func providerIndex(p core.Provider) int {
	for i, q := range core.Providers {
		if q == p {
			return i
		}
	}
	return 0
}

func opencodeBoxedWords(on bool) string {
	if !on {
		return "Off: in a sandbox and on a remote environment OpenCode runs Anthropic's and OpenAI's models on bento's accounts with stand-in keys, as Claude Code and Codex do, and has no other sign-in but a /login made there."
	}
	return "Every OpenCode tab started in a sandbox or on a remote environment, in every space, gets a copy of the sign-ins OpenCode keeps on this Mac (OpenCode Go and Zen, GitHub Copilot…), kept in that sandbox's or host's OpenCode until you log out there. Anthropic's and OpenAI's models still run on bento's accounts."
}
