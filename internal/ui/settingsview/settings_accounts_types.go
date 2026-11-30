package settingsview

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type agentTypeRow struct {
	name, command, test widget.Editor
	provider            core.AgentKind
	providers           [3]widget.Clickable
	remove              widget.Clickable
}

func (u *SettingsView) openAgentTypes() {
	p := &u.Settings.acc
	p.sheet, p.types, p.adding, p.err = "types", false, false, ""
	u.cancelSignIn()
	p.typeRows = nil
	for _, t := range u.State().Settings.AgentTypes {
		p.typeRows = append(p.typeRows, newTypeRow(t))
	}
	p.offer = map[string]*widget.Bool{}
	for _, f := range u.State().AgentCandidates() {
		p.offer[f.Word] = &widget.Bool{Value: u.State().AgentOffered(f.Word)}
	}
	if u.AgentSourceSet() {
		u.RefreshInstalledAgents()
	}
}

func (p *accountsPage) offerOf(word string) *widget.Bool {
	if p.offer == nil {
		p.offer = map[string]*widget.Bool{}
	}
	b, ok := p.offer[word]
	if !ok {
		b = &widget.Bool{Value: true}
		p.offer[word] = b
	}
	return b
}

func (p *accountsPage) notOffered(types []core.AgentType) []string {
	var words []string
	for _, k := range core.BuiltInAgents {
		words = append(words, string(k))
	}
	for _, t := range types {
		words = append(words, t.Command)
	}
	var out []string
	for _, w := range words {
		if !p.offerOf(w).Value {
			out = append(out, w)
		}
	}
	return out
}

var installLines = func() map[string]string {
	out := map[string]string{}
	for _, k := range core.BuiltInAgents {
		out[string(k)] = core.AgentInstallLine(string(k))
	}
	return out
}()

func (u *SettingsView) agentFound(gtx layout.Context, word string) layout.Dimensions {
	p := &u.Settings.acc
	var found core.FoundAgent
	looked, listed := false, false
	if u.AgentSourceSet() {
		var list []core.FoundAgent
		list, looked = u.InstalledAgentList()
		for _, f := range list {
			if f.Word == word {
				found, listed = f, true
			}
		}
	}
	where := func(gtx layout.Context) layout.Dimensions {
		switch {
		case word == "" || !u.AgentSourceSet():
			return layout.Dimensions{}
		case !looked:
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Looking…").Layout(gtx)
		case !listed:
			return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Looked for after Save").Layout(gtx)
		case found.Installed():
			return kit.LabelledBox("agent-found:"+word, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, found.Path).Layout)(gtx)
		}
		text := "Not found by your login shell"
		if line, ok := installLines[word]; ok {
			text += " · " + line
		}
		return kit.LabelledBox("agent-missing:"+word, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, where),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if word == "" {
				return layout.Dimensions{}
			}
			return u.CheckboxSmall("check:agent-offer:"+word, p.offerOf(word), "Offer in New Tab")(gtx)
		}),
	)
}

func newTypeRow(t core.AgentType) agentTypeRow {
	var r agentTypeRow
	r.provider = t.Provider
	for _, ed := range []*widget.Editor{&r.name, &r.command, &r.test} {
		ed.SingleLine = true
	}
	r.name.SetText(t.Name)
	r.command.SetText(t.Command)
	r.test.SetText(t.Test)
	return r
}

func (p *accountsPage) typesInEditor() []core.AgentType {
	var out []core.AgentType
	for i := range p.typeRows {
		r := &p.typeRows[i]
		t := core.AgentType{Name: strings.TrimSpace(r.name.Text()), Command: strings.TrimSpace(r.command.Text()), Test: strings.TrimSpace(r.test.Text()), Provider: r.provider}
		if t.Name == "" && t.Command == "" && t.Test == "" {
			continue
		}
		if t.Name == "" {
			t.Name = t.Command
		}
		out = append(out, t)
	}
	return out
}

func (u *SettingsView) agentTypesSheet(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	if p.addType.Clicked(gtx) {
		p.typeRows = append(p.typeRows, newTypeRow(core.AgentType{}))
	}
	for i := range p.typeRows {
		for j, kind := range []core.AgentKind{"", core.AgentClaude, core.AgentCodex} {
			if p.typeRows[i].providers[j].Clicked(gtx) {
				p.typeRows[i].provider = kind
			}
		}
		if p.typeRows[i].remove.Clicked(gtx) {
			p.typeRows = append(p.typeRows[:i:i], p.typeRows[i+1:]...)
			break
		}
	}
	if p.typesCancel.Clicked(gtx) {
		p.sheet = ""
		return layout.Dimensions{}
	}
	if p.saveTypes.Clicked(gtx) {
		types := p.typesInEditor()
		err := u.dispatchNow(core.SetAgentTypes{Types: types})
		if err == nil {
			err = u.dispatchNow(core.SetAgentsOffered{NotOffered: p.notOffered(types)})
		}
		if err != nil {
			p.err = err.Error()
		} else {
			p.err, p.sheet = "", ""
			return layout.Dimensions{}
		}
	}
	builtIn := func(name, command string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(110)
								return u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout(gtx)
							}),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "a tab whose command runs ").Layout),
							layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, command).Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								what := "bento's suggestions · meter"
								switch {
								case core.AgentRunsInSandbox(command):
								case core.AgentRunsIn(command, core.SandboxMac):
									what += " · the Mac sandbox; Docker and the VM planned"
								default:
									what += " · no sandbox yet (planned)"
								}
								return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what).Layout)
							}),
						)
					}),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.agentFound(gtx, command) }),
				)
			})
		})
	}
	var rows []layout.FlexChild
	for _, k := range core.BuiltInAgents {
		rows = append(rows, builtIn(k.Display(), string(k)))
	}
	for i := range p.typeRows {
		r := &p.typeRows[i]
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return u.uiField(gtx, "field:agent-type-name", &r.name, "Gemini CLI", false)
							}),
							kit.Hspace(8),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "runs").Layout),
							kit.Hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(120), gtx.Dp(120)
								return u.Field("field:agent-type-command", "", &r.command, "gemini", false)(gtx)
							}),
						)
					}),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						on := 0
						if r.provider == core.AgentClaude {
							on = 1
						}
						if r.provider == core.AgentCodex {
							on = 2
						}
						return u.Segmented(gtx, "agent-type-provider:"+strings.TrimSpace(r.command.Text()), []*widget.Clickable{&r.providers[0], &r.providers[1], &r.providers[2]}, []string{"Own agent", "Claude wrapper", "Codex wrapper"}, []string{"own", "claude", "codex"}, on)
					}),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "test").Layout),
							kit.Hspace(8),
							layout.Flexed(1, u.Field("field:agent-type-test", "", &r.test, `gemini -p "Say ok"`, false)),
							kit.Hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.QuietLink(gtx, &r.remove, "btn:agent-type-remove", "Remove")
							}),
						)
					}),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.agentFound(gtx, strings.TrimSpace(r.command.Text()))
					}),
				)
			})
		}))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, &p.addType, "btn:agent-type-add", "+ Add an Agent Type")
		})
	}))
	body := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}),
		kit.Vspace(10),
		layout.Rigid(u.detailNote("Own agents keep their own accounts and variables; Test runs their test command. A Claude or Codex wrapper uses that provider's accounts and integration: its script must forward bento's documented launch configuration. Declaring a wrapper identifies its provider; it does not prove that its script forwards the configuration. Offered agents can open a tab through Agent with… or New Agent Tab with….")),
		u.addError(),
	}
	buttons := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &p.typesCancel, "btn:agent-types-cancel", "Cancel", false)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.NowButton(gtx, &p.saveTypes, "btn:agent-types-save", "Save")
		}),
	}
	return u.sheetCard(gtx, "sheet:agent-types", "Agent Types", &p.addScroll, body, buttons)
}
