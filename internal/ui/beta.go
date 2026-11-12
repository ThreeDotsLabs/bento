package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) beta(f core.BetaFeature) bool { return u.state.Settings.Beta(f) }

func actionFeature(act keymap.Action) (core.BetaFeature, bool) {
	switch act {
	case keymap.ToggleConcierge, keymap.AskConcierge:
		return core.BetaConcierge, true
	case keymap.ReviewProposal:
		return core.BetaConfigure, true
	case keymap.ToggleOverview:
		return core.BetaOverview, true
	}
	if info, ok := keymap.Lookup(act); ok && info.Scope == keymap.Overview {
		return core.BetaOverview, true
	}
	return "", false
}

func (u *UI) actionOn(act keymap.Action) bool {
	f, ok := actionFeature(act)
	return !ok || u.beta(f)
}

func sandboxFeature(t core.SandboxType) (core.BetaFeature, bool) {
	if t == core.SandboxVM {
		return core.BetaPrivateVM, true
	}
	return "", false
}

func (u *UI) sandboxTypeOffered(t, keep core.SandboxType) bool {
	f, ok := sandboxFeature(t)
	return !ok || u.beta(f) || t == keep
}

func (u *UI) sandboxTypeName(t core.SandboxType, w layout.Widget) layout.Widget {
	if f, ok := sandboxFeature(t); ok {
		return u.withBetaMark(f, w)
	}
	return w
}

func sandboxBetaWord(t core.SandboxType) string {
	if _, ok := sandboxFeature(t); ok {
		return "Beta"
	}
	return ""
}

func (u *UI) dropBetaOff() {
	for id, spec := range toolWindows {
		if spec.beta != "" && !u.beta(spec.beta) {
			u.hideToolWindow(toolWindowID(id))
		}
	}
	if !u.beta(core.BetaOverview) && (u.overviewOpen() || u.overview.opening) {
		u.closeOverview()
	}
}

func (u *UI) betaMark(gtx layout.Context, f core.BetaFeature) layout.Dimensions {
	id := betaLabel(f)
	return areaWith(gtx, u.tag(id), id, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(betaMarkHeight)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		gtx.Constraints.Min.X = 0
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(theme.Radius)
				fillRoundRect(gtx, gtx.Constraints.Min, theme.BetaFill, r)
				u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.BetaEdge, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = 0
							return flaskGlyph.layout(gtx, gtx.Dp(10), theme.BetaInk)
						}),
						hspace(3),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = 0
							return u.label(theme.FontUIBold, theme.TextSizeSmall, theme.BetaInk, "Beta").Layout(gtx)
						}),
					)
				})
			},
		)
	})
}

const betaMarkHeight unit.Dp = 16

func betaLabel(f core.BetaFeature) string {
	switch f {
	case core.BetaConcierge:
		return "beta:concierge"
	case core.BetaOverview:
		return "beta:overview"
	case core.BetaPrivateVM:
		return "beta:private-vm"
	case core.BetaMCP:
		return "beta:mcp"
	case core.BetaConfigure:
		return "beta:configure"
	case core.BetaDemo:
		return "beta:demo"
	case core.BetaTools:
		return "beta:tools"
	}
	return "beta:" + string(f)
}

func (u *UI) withBetaMark(f core.BetaFeature, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(w),
			hspace(betaMarkGap),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.betaMark(gtx, f) }),
		)
	}
}

const betaMarkGap unit.Dp = 6

func (u *UI) betaMarkWidth(gtx layout.Context) int {
	return gtx.Dp(4+10+3+6) + u.textWidth(gtx, theme.FontUIBold, theme.TextSizeSmall, "Beta")
}

func betaAbout(f core.BetaFeature) string {
	switch f {
	case core.BetaConcierge:
		return "A chat that drives bento: splits a list into worktrees and agents, changes settings, writes pull requests. Off, its panel and chord are gone; agents keep bento's tools."
	case core.BetaOverview:
		return "Every agent and terminal on one wall, sorted by what needs you, with Bring forward. Off, the grid button and its chord are gone."
	case core.BetaPrivateVM:
		return "A space's agents in a virtual machine of its own, with its own Docker. Off, new spaces and sandbox pickers no longer offer it; a space already in one keeps it."
	case core.BetaMCP:
		return "bento keeps your agents' MCP sign-ins and holds their writes in a sandbox. Off: agents get MCP as Claude Code has it."
	case core.BetaConfigure:
		return "The Concierge proposes changes to any setting here, new spaces and permissions, in Settings' own rows. What loosens, the team's space.yml, a new space and a permission wait for you to approve; a change that loosens nothing and stays with you is made at once, with Undo and History (Settings › Concierge › Ask first makes it wait too). It can't change Settings › Concierge, these Beta switches or Everywhere rules beyond reads. Settings › History lists every change, by you or the Concierge, and each changed row says who set it and why. Until you turn this off; off, it changes only the settings it always could, each on its card."
	case core.BetaDemo:
		return "A two-minute run of bento working on a made-up shop, played by bento's own views on a stubbed world: nothing it shows runs, reads your files or reaches the network. Off, the first launch opens straight to your own folder, and Watch the Demo is gone from the welcome and the Help menu."
	case core.BetaTools:
		return "Image and tools searches mise's registry and Debian 13, adds tools of your own from a release or an address, and shows where every file comes from, its checksums frozen in space.yml. Off, the page is as it was; the checksums space.yml already freezes are checked at every start either way."
	}
	return ""
}

func (u *UI) betaPage(gtx layout.Context) layout.Dimensions {
	b := u.newRows(pageBeta)
	u.betaRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) betaRows(b *pageRows) {
	s := &u.settings
	b.section("beta", "Beta features")
	b.note("Built and in daily use, but their shape still changes. Each wears a Beta mark where it shows and is one switch here; off, bento works as if the feature weren't there.")

	for i, f := range core.BetaFeatures {
		id := "settings:beta:" + string(f)
		b.widget(10, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.checkbox(id, &s.betaOn[i], f.Name())),
				hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.betaMark(gtx, f) }),
			}
			if !f.OnOutOfTheBox() {
				children = append(children, hspace(theme.Pad), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "off until you turn it on").Layout))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
		b.entry(id, f.Name())
		b.hint(betaAbout(f))
		for _, line := range betaMore(f) {
			b.hint("· " + line)
		}
		if f == core.BetaMCP {
			u.betaMCPLines(b, i)
		}
	}
	b.widget(12, layout.Spacer{}.Layout)
}

func mcpRunsAsClaude(p core.Pane) (asClaude, known bool) {
	for _, x := range p.MCP {
		if x.Source == string(mcp.FromBento) {
			continue
		}
		known = true
		if x.Why == mcp.WhyBetaOff {
			return true, true
		}
	}
	return false, known
}

func (u *UI) mcpOtherMode(on bool) []core.ID {
	var out []core.ID
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					if asClaude, known := mcpRunsAsClaude(p); p.Kind == core.PaneAgent && known && asClaude == on {
						out = append(out, p.ID)
					}
				}
			}
		}
	}
	return out
}

func (u *UI) betaMCPLines(b *pageRows, i int) {
	s := &u.settings
	b.widget(4, func(gtx layout.Context) layout.Dimensions {
		staged, now := s.betaOn[i].Value, u.state.Settings.Beta(core.BetaMCP)
		if staged != now {
			keep := u.mcpOtherMode(staged)
			line := "New agents start with bento's MCP: a server the repo adds waits for your Review… on its space's Tools and permissions page, and sign-ins stay in your Keychain."
			running := plural(len(keep), "running agent keeps", "running agents keep") + " Claude Code's MCP until it restarts."
			if !staged {
				line = "New agents get MCP as Claude Code has it; your spaces' MCP settings are kept for when it's back on, and Settings › MCP Sign-ins keeps Sign Out."
				running = plural(len(keep), "running agent keeps", "running agents keep") + " bento's MCP until it restarts; a write already waiting keeps its card."
			}
			if len(keep) > 0 {
				line += " " + running
			}
			return layout.Inset{Left: underLabel}.Layout(gtx, u.area("settings:beta-mcp-after", u.noteColour(line, sbAmber())))
		}
		return layout.Dimensions{}
	})
}

func betaMore(f core.BetaFeature) []string {
	if f != core.BetaMCP {
		return nil
	}
	return []string{
		"On: sign-ins and keys stay in your Keychain, a write waits on a card, and a server the repo adds waits for your Review… on its space's Tools and permissions page.",
		"Off: claude signs in with /mcp and asks about the repo's .mcp.json in its terminal, not on its space's Tools and permissions page.",
		"Either way bento's own bento server and its github server, which reads GitHub for agents (Settings › GitHub), stay, and a running agent keeps what it started with until it restarts.",
	}
}

func (s *settingsState) loadBeta(st core.Settings) {
	s.betaOn = make([]widget.Bool, len(core.BetaFeatures))
	for i, f := range core.BetaFeatures {
		s.betaOn[i].Value = st.Beta(f)
	}
}

func (s *settingsState) betaChanged(st core.Settings) bool {
	for i, f := range core.BetaFeatures {
		if i < len(s.betaOn) && s.betaOn[i].Value != st.Beta(f) {
			return true
		}
	}
	return false
}

func (s *settingsState) betaCommand() core.SetBetaFeatures {
	var c core.SetBetaFeatures
	for i, f := range core.BetaFeatures {
		if !s.betaOn[i].Value {
			c.Off = append(c.Off, f)
		}
	}
	return c
}
