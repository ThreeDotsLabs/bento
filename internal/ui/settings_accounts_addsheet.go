package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	addStepWhat = iota
	addStepWays
	addStepGateway
	addStepForm
)

const liteLLMURL = "http://localhost:4000"

var keyFromWays = []core.AccountWay{core.WayPaste, core.WayEnv, core.WayScript, core.WayFile}

func (u *UI) sheetCard(gtx layout.Context, id, title string, scroll *widget.List, body []layout.FlexChild, buttons []layout.FlexChild) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx,
				u.area(id+":title", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			scroll.Axis = layout.Vertical
			gtx.Constraints.Min.Y = 0
			return u.materialList(gtx, scroll, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Inset{Left: 20, Right: 20, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.area(id, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
					})(gtx)
				})
			})
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 20, Right: 20, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
				})
			})
		}),
	)
}

func (u *UI) formRow(name string, w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(96)
					return layout.Inset{Top: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextDim, name).Layout)
				}),
				layout.Flexed(1, w),
			)
		})
	})
}

func (u *UI) choiceRow(c *widget.Clickable, id, title, note string, on, card, off bool) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			content := func(gtx layout.Context) layout.Dimensions {
				in := layout.Inset{Top: 3, Bottom: 3}
				if card {
					in = layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}
				}
				return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ink := theme.Text
					if off {
						ink = theme.TextFaint
					}
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.radioDot(gtx, on) })
						}),
						hspace(10),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, ink, title).Layout),
								vspace(2),
								layout.Rigid(u.detailNote(note)),
							)
						}),
					)
				})
			}
			return c.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(on).Add(gtx.Ops)
				if !card {
					return content(gtx)
				}
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						border := theme.Border
						if on {
							fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(6))
							border = theme.Accent
						} else if c.Hovered() && !off {
							fillRoundRect(gtx, gtx.Constraints.Min, theme.Hover, gtx.Dp(6))
						}
						u.strokeRoundRect(gtx, gtx.Constraints.Min, border, gtx.Dp(6))
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}, content)
			}))
		})
	})
}

func (u *UI) openAddAccount() {
	u.startAddAccount()
	p := &u.settings.acc
	p.sheet, p.adding = "add", false
}

func (u *UI) addSheet(gtx layout.Context) layout.Dimensions {
	p := &u.settings.acc
	u.addSheetEvents(gtx)
	if p.sheet != "add" {
		return layout.Dimensions{}
	}
	back := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if p.step == addStepWhat {
			return layout.Dimensions{}
		}
		return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &p.back, "btn:account-add-back", "Back", false)
		})
	})
	cancel := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, &p.cancel, "btn:account-add-cancel", "Cancel", false)
	})
	primary := func(c *widget.Clickable, id, label string, now bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if now {
					return u.nowButton(gtx, c, id, label)
				}
				return u.button(gtx, c, id, label, true)
			})
		})
	}
	add := primary(&p.addOK, "btn:account-add-ok", "Add Account", true)
	nextLabel := "Continue"
	if u.addSignsIn() {
		nextLabel = "Sign In…"
	}
	next := primary(&p.next, "btn:account-add-continue", nextLabel, false)
	switch p.step {
	case addStepWhat:
		return u.sheetCard(gtx, "sheet:account-add", "Add Account", &p.addScroll, u.addWhatBody(), []layout.FlexChild{cancel, next})
	case addStepWays:
		return u.sheetCard(gtx, "sheet:account-add", "Add Account · where the key comes from", &p.addScroll, u.addWaysBody(), []layout.FlexChild{back, cancel, next})
	case addStepGateway:
		return u.sheetCard(gtx, "sheet:account-add", "Add Account · a gateway", &p.addScroll, u.addGatewayBody(), []layout.FlexChild{back, cancel, add})
	}
	title := map[core.AccountWay]string{core.WayScript: "a script", core.WayPaste: "a token", core.WayEnv: "a variable", core.WayFile: "a file"}[p.draft.Way]
	return u.sheetCard(gtx, "sheet:account-add", "Add Account · "+title, &p.addScroll, u.addFormBody(), []layout.FlexChild{back, cancel, add})
}

func (u *UI) addSheetEvents(gtx layout.Context) {
	p := &u.settings.acc
	labels := u.addAgents()
	if len(p.agents) < len(labels)+1 {
		p.agents = make([]widget.Clickable, len(labels)+1)
	}
	for i, k := range labels {
		if p.agents[i].Clicked(gtx) {
			p.draft.Agent = k
			if !core.HasTerminalSignIn(k) && p.draft.Kind == core.AccountPlan {
				p.draft.Kind = core.AccountAPIKey
			}
			if k.Name() == string(core.AgentCodex) && p.draft.Kind == core.AccountGateway && strings.TrimSpace(p.url.Text()) == openRouterURL {
				u.fillOpenRouter()
			}
		}
	}
	if p.agents[len(labels)].Clicked(gtx) {
		u.openAgentTypes()
		return
	}
	for i, k := range core.AccountKinds {
		if p.kinds[i].Clicked(gtx) {
			p.draft.Kind = k
			if k == core.AccountGateway && strings.TrimSpace(p.url.Text()) == "" {
				u.fillOpenRouter()
			}
		}
	}
	for i, w := range addCardWays {
		if p.ways[i].Clicked(gtx) && w != core.WayTerminal {
			p.draft.Way = w
		}
	}
	for i, w := range keyFromWays {
		if p.keyFrom[i].Clicked(gtx) {
			p.draft.Way = w
		}
	}
	if p.cancel.Clicked(gtx) {
		p.sheet = ""
		u.cancelSignIn()
		return
	}
	if p.back.Clicked(gtx) {
		switch p.step {
		case addStepWays, addStepGateway:
			p.step = addStepWhat
		default:
			p.step = addStepWays
		}
		p.err = ""
	}
	if p.next.Clicked(gtx) {
		switch {
		case strings.TrimSpace(p.addName.Text()) == "":
			p.err = "Give the account a name: it shows in the status bar and on tabs."
		case p.step == addStepWhat && p.draft.Kind == core.AccountGateway:
			p.err, p.step = "", addStepGateway
			if p.draft.Way == core.WayBrowser {
				p.draft.Way = core.WayPaste
			}
		case p.step == addStepWhat && p.draft.Agent.Name() == string(core.AgentCodex) && p.draft.Kind == core.AccountPlan:
			p.draft.Way = core.WayBrowser
			u.addSignIn(gtx.Now)
			return
		case p.step == addStepWhat:
			p.err, p.step = "", addStepWays
			if p.draft.Kind != core.AccountPlan && p.draft.Way == core.WayBrowser {
				p.draft.Way = core.WayPaste
			}
		case p.draft.Way == core.WayBrowser:
			u.addSignIn(gtx.Now)
			return
		default:
			p.err, p.step = "", addStepForm
		}
	}
	if p.larger.Clicked(gtx) {
		p.tall = !p.tall
	}
	if p.examplesBtn.Clicked(gtx) {
		p.examples = !p.examples
	}
	for i, ex := range scriptExamples {
		if p.exampleRows[i].Clicked(gtx) {
			text := strings.TrimRight(p.script.Text(), "\n")
			if text != "" {
				text += "\n"
			}
			p.script.SetText(text + ex)
		}
	}
	for i := range p.keepPick {
		if p.keepPick[i].Clicked(gtx) {
			p.draft.Keep = accountKeeps[i].minutes
		}
	}
	for i := range p.presets {
		if p.presets[i].Clicked(gtx) {
			switch i {
			case 0:
				u.fillOpenRouter()
			case 1:
				p.url.SetText(liteLLMURL)
			default:
				p.url.SetText("")
			}
		}
	}
	if p.addTest.Clicked(gtx) && u.accountsSrc != nil {
		a, tok := u.addDraft()
		u.accountsSrc.TestAccount(a, tok)
	}
	if p.addOK.Clicked(gtx) && u.accountsSrc != nil && !u.heldInProposal() {
		a, tok := u.addDraft()
		if err := u.state.ValidateAccount(a); err != nil {
			p.err = err.Error()
		} else if err := u.accountsSrc.AddAccount(gtx.Now, a, tok); err != nil {
			p.err = err.Error()
		} else {
			p.err, p.sheet = "", ""
			u.cancelSignIn()
			if got, ok := u.state.AccountNamed("", a.Agent, a.Name); ok {
				p.sel, p.testAllShown = got.ID, false
			}
		}
	}
}

func (u *UI) addSignsIn() bool {
	p := &u.settings.acc
	if p.step == addStepWhat {
		return p.draft.Agent.Name() == string(core.AgentCodex) && p.draft.Kind == core.AccountPlan
	}
	return p.step == addStepWays && p.draft.Way == core.WayBrowser
}

func (u *UI) addSignIn(now time.Time) {
	p := &u.settings.acc
	if u.accountsSrc == nil {
		return
	}
	if u.heldInProposal() {
		return
	}
	a, _ := u.addDraft()
	if err := u.accountsSrc.AddAccountSignIn(now, a, ""); err != nil {
		p.err = err.Error()
		return
	}
	p.err, p.sheet, p.adding = "", "", false
	u.stepAsideForSignIn()
}

func (u *UI) stepAsideForSignIn() {
	if len(u.stagedChanges()) == 0 && u.dialog.kind == dialogSettings {
		u.closeDialog()
	}
}

func (u *UI) addAgents() []core.AgentKind {
	return u.accountGroups()
}

var addCardWays = []core.AccountWay{core.WayBrowser, core.WayTerminal, core.WayPaste, core.WayEnv, core.WayScript, core.WayFile}

var scriptExamples = []string{
	`op read "op://vault/item/field"`,
	`gcloud secrets versions access latest --secret=NAME`,
	`security find-generic-password -s NAME -w`,
}

func (u *UI) addWhatBody() []layout.FlexChild {
	p := &u.settings.acc
	agents := u.addAgents()
	labels, ids := make([]string, 0, len(agents)+1), make([]string, 0, len(agents)+1)
	on := 0
	for i, k := range agents {
		labels, ids = append(labels, u.state.AgentTypeName(k)), append(ids, k.Name())
		if p.draft.Agent.Name() == k.Name() {
			on = i
		}
	}
	labels, ids = append(labels, "Another Agent…"), append(ids, "another")
	btns := make([]*widget.Clickable, len(labels))
	for i := range btns {
		btns[i] = &p.agents[i]
	}
	body := []layout.FlexChild{
		u.formRow("Agent", func(gtx layout.Context) layout.Dimensions {
			return u.segmented(gtx, "account-agent", btns, labels, ids, on)
		}),
		u.formRow("Name", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := min(gtx.Constraints.Max.X, gtx.Dp(220))
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return u.uiField(gtx, "field:account-add-name", &p.addName, "Job", false)
				}),
				vspace(4),
				layout.Rigid(u.detailNote("Yours to choose. It shows in the status bar and on tabs.")),
			)
		}),
		u.detailLabel("What you have"),
	}
	for i, k := range core.AccountKinds {
		if k == core.AccountPlan && !core.HasTerminalSignIn(p.draft.Agent) {
			continue
		}
		name, note := kindName(k, p.draft.Agent)
		body = append(body, u.choiceRow(&p.kinds[i], "account-kind:"+string(k), name, note, p.draft.Kind == k, false, false))
	}
	return append(body, u.addError())
}

func (u *UI) addError() layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		p := &u.settings.acc
		if p.err == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 8}.Layout(gtx, u.area("account:error", u.detailNoteInk(p.err, sbRed())))
	})
}

func (u *UI) detailNoteInk(text string, ink colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func (u *UI) addWaysBody() []layout.FlexChild {
	p := &u.settings.acc
	var body []layout.FlexChild
	agent := p.draft.Agent.Name()
	for i, w := range addCardWays {
		if w == core.WayBrowser && (p.draft.Kind != core.AccountPlan || agent != string(core.AgentClaude)) {
			continue
		}
		if w == core.WayTerminal && (p.draft.Kind != core.AccountPlan || !core.HasTerminalSignIn(p.draft.Agent)) {
			continue
		}
		note := addWayNote(w, p.draft)
		off := w == core.WayTerminal
		if off {
			note = "The account " + agent + " is signed in to on this Mac: it is in the list already, as This Mac's sign-in."
		}
		body = append(body, u.choiceRow(&p.ways[i], "account-way:"+string(w), wayName(w), note, p.draft.Way == w, true, off))
	}
	return append(body, u.addError())
}

func addWayNote(w core.AccountWay, a core.Account) string {
	switch w {
	case core.WayBrowser:
		return "bento opens the sign-in in a tab; you approve it in the browser. Added once you're signed in."
	case core.WayPaste:
		if a.Kind == core.AccountPlan {
			return "From claude setup-token. Kept in your Keychain."
		}
		return "The key, pasted once. Kept in your Keychain."
	case core.WayEnv:
		return "Set when your shell logs in, in ~/.zprofile or ~/.zshenv."
	case core.WayScript:
		return "Lines that print the key: 1Password, gcloud, your own."
	case core.WayFile:
		return "A path on this Mac that holds the key."
	}
	return ""
}

func (u *UI) addTestRow() layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		p := &u.settings.acc
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &p.addTest, "btn:account-add-test", "Test", false)
			}),
			hspace(10),
			layout.Flexed(1, u.draftState()),
		)
	})
}

func (u *UI) draftState() layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.accountsSrc == nil {
			return layout.Dimensions{}
		}
		t, ok := u.accountsSrc.AccountTestOf("draft")
		if !ok {
			return layout.Dimensions{}
		}
		switch {
		case t.Running:
			return u.dotLine("Testing…", theme.TextDim, false)(gtx)
		case t.OK:
			return u.area("account-test:draft", u.dotLine(t.Line, testInk(t), true))(gtx)
		}
		return u.area("account-test:draft", u.dotLine(t.Line, sbRed(), true))(gtx)
	}
}

func (u *UI) addFormBody() []layout.FlexChild {
	p := &u.settings.acc
	var body []layout.FlexChild
	switch p.draft.Way {
	case core.WayScript:
		body = append(body, u.scriptRows()...)
	case core.WayPaste:
		hint := "sk-ant-oat01-…"
		if p.draft.Kind == core.AccountAPIKey {
			hint = "sk-ant-api03-…"
		}
		body = append(body, u.formRow("Token", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.field("field:account-token", "", &p.token, hint, false)),
				vspace(4),
				layout.Rigid(u.detailNote(addWayNote(core.WayPaste, p.draft))),
			)
		}))
	case core.WayEnv:
		body = append(body, u.formRow("Variable", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.field("field:account-var", "", &p.value, p.draft.KeyVariable(), false)),
				vspace(4),
				layout.Rigid(u.detailNote("Set when your shell logs in, in ~/.zprofile or ~/.zshenv. A line in ~/.zshrc alone is not read there.")),
			)
		}))
	case core.WayFile:
		body = append(body, u.formRow("File", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.field("field:account-file", "", &p.value, "~/.config/claude/token", false)),
				vspace(4),
				layout.Rigid(u.detailNote("Read when the agent asks; the key is what the file holds.")),
			)
		}))
	}
	return append(body, vspace(10), u.addTestRow(), u.addError())
}

func (u *UI) scriptRows() []layout.FlexChild {
	p := &u.settings.acc
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			larger := "Larger…"
			if p.tall {
				larger = "Smaller"
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Script · what it prints is the key").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &p.examplesBtn, "btn:account-script-examples", "Examples")
				}),
				hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &p.larger, "btn:account-script-larger", larger)
				}),
			)
		}),
		vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lines := 5
			if p.tall {
				lines = 14
			}
			return u.scriptBox(gtx, "field:account-script", &p.script, `op read "op://Private/Claude Code/token"`, lines, false)
		}),
	}
	if p.examples {
		rows = append(rows, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.framedBox(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					list := []layout.FlexChild{
						layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, "Examples paste one of these").Layout),
						vspace(4),
					}
					for i, ex := range scriptExamples {
						list = append(list, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return p.exampleRows[i].Layout(gtx, u.area("btn:account-script-example:"+itoa(i), u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, ex).Layout))
						}))
					}
					list = append(list, vspace(6), layout.Rigid(u.detailNote("A failing script shows its error line, never what it printed. A project's script is a line in its space.yml.")))
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, list...)
				})
			})
		}))
	}
	rows = append(rows, vspace(6), layout.Rigid(u.detailNote("Runs on your Mac, in your login shell.")), vspace(6),
		u.formRow("Keep a key", func(gtx layout.Context) layout.Dimensions {
			keep := p.draft.KeepMinutes()
			var chips []layout.FlexChild
			for i, k := range accountKeeps {
				chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.chip(gtx, &p.keepPick[i], "account-add-keep:"+itoa(k.minutes), k.label, keep == k.minutes)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, chips...)
				}),
				vspace(4),
				layout.Rigid(u.detailNote("bento runs it again before then, so an agent never waits on it.")),
			)
		}))
	return rows
}

func (u *UI) addGatewayBody() []layout.FlexChild {
	p := &u.settings.acc
	url := strings.TrimSpace(p.url.Text())
	preset := 2
	switch url {
	case openRouterURL:
		preset = 0
	case liteLLMURL:
		preset = 1
	}
	presetBtns := []*widget.Clickable{&p.presets[0], &p.presets[1], &p.presets[2]}
	keyBtns := []*widget.Clickable{&p.keyFrom[0], &p.keyFrom[1], &p.keyFrom[2], &p.keyFrom[3]}
	keyOn := 0
	for i, w := range keyFromWays {
		if p.draft.Way == w {
			keyOn = i
		}
	}
	body := []layout.FlexChild{
		u.formRow("Gateway", func(gtx layout.Context) layout.Dimensions {
			return u.segmented(gtx, "account-gateway", presetBtns, []string{"OpenRouter", "LiteLLM", "Another Address"}, []string{"openrouter", "litellm", "other"}, preset)
		}),
		u.formRow("Address", u.field("field:account-url", "", &p.url, "https://openrouter.ai/api", false)),
		u.formRow("Key from", func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.segmented(gtx, "account-key-from", keyBtns, []string{"Paste", "A variable", "A script", "A file"}, []string{"paste", "env", "script", "file"}, keyOn)
				}),
				vspace(6),
			}
			switch p.draft.Way {
			case core.WayEnv:
				rows = append(rows, layout.Rigid(u.field("field:account-var", "", &p.value, p.draft.KeyVariable(), false)))
			case core.WayFile:
				rows = append(rows, layout.Rigid(u.field("field:account-file", "", &p.value, "~/.config/openrouter/key", false)))
			case core.WayScript:
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.scriptBox(gtx, "field:account-script", &p.script, `op read "op://Private/OpenRouter/key"`, 3, false)
				}))
			default:
				rows = append(rows, layout.Rigid(u.field("field:account-token", "", &p.token, "sk-or-…", false)))
			}
			rows = append(rows, vspace(4), layout.Rigid(u.detailNote("The same ways as any account.")))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
		u.formRow("Models", u.gatewayModels()),
		vspace(8), u.addTestRow(),
	}
	if p.draft.Agent.Name() == string(core.AgentClaude) {
		body = append(body, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.warningTriangle(gtx, gtx.Dp(13)) })
				}),
				layout.Flexed(1, u.detailNoteInk("Through a gateway Claude Code has no plan limits to show, and Remote Control and claude.ai connectors don't work. bento shows what your agents spent.", sbAmber())),
			)
		}))
	}
	return append(body, u.addError())
}

func (u *UI) gatewayModels() layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.settings.acc
		names := []string{"Opus", "Sonnet", "Haiku"}
		codex := p.draft.Agent.Name() == string(core.AgentCodex)
		if codex {
			names = []string{"Model"}
		}
		for i := range p.pick {
			if p.pick[i].Clicked(gtx) {
				if p.pickFor == i {
					p.pickFor = -1
				} else {
					p.pickFor = i
					p.search.SetText("")
				}
			}
		}
		var rows []layout.FlexChild
		for i, n := range names {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(58)
							return u.label(theme.FontUI, theme.TextSize, theme.TextDim, n).Layout(gtx)
						}),
						layout.Flexed(1, u.field("field:account-model:"+strings.ToLower(n), "", &p.models[i], "a model of the gateway", false)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return p.pick[i].Layout(gtx, u.area("btn:account-pick:"+strings.ToLower(n), func(gtx layout.Context) layout.Dimensions {
								pointer.CursorPointer.Add(gtx.Ops)
								return layout.Inset{Left: 6, Right: 2, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return smallIcon(gtx, u.icons.dropdown, theme.IconChevron)
								})
							}))
						}),
					)
				})
			}))
			if p.pickFor == i {
				rows = append(rows, layout.Rigid(u.modelPicker(i)))
			}
		}
		about := "bento suggests the gateway's \"latest\" Claude names, which follow new versions by themselves. Each is a pick from the gateway's list, or a name you type."
		if codex {
			about = "The model Codex asks the gateway for, from its list or typed."
		}
		rows = append(rows, vspace(2), layout.Rigid(u.detailNote(about)))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

func (u *UI) modelPicker(target int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.settings.acc
		if u.accountsSrc == nil {
			return layout.Dimensions{}
		}
		codex := p.draft.Agent.Name() == string(core.AgentCodex)
		got := u.accountsSrc.ModelsOf(strings.TrimSpace(p.url.Text()))
		q := strings.ToLower(strings.TrimSpace(p.search.Text()))
		models := make([]core.GatewayModel, 0, len(got.Models))
		for _, m := range got.Models {
			if q == "" || strings.Contains(strings.ToLower(m.ID+" "+m.Name), q) {
				models = append(models, m)
			}
		}
		for i := range p.sorts {
			if p.sorts[i].Clicked(gtx) {
				p.sortBy = i
			}
		}
		sortModels(models, p.sortBy, codex)
		if len(models) > 200 {
			models = models[:200]
		}
		if len(p.picks) < len(models) {
			p.picks = make([]widget.Clickable, len(models))
		}
		for i, m := range models {
			if p.picks[i].Clicked(gtx) {
				p.models[target].SetText(core.LongContextName(m))
				p.pickFor = -1
			}
		}
		if p.typed.Clicked(gtx) && q != "" {
			p.models[target].SetText(strings.TrimSpace(p.search.Text()))
			p.pickFor = -1
		}
		asked := fmt.Sprintf("%d models", len(got.Models))
		switch {
		case got.Loading:
			asked = "asking the gateway…"
		case got.Err != "":
			asked = got.Err
		case !got.At.IsZero():
			asked = "asked " + core.FormatAge(got.At, gtx.Now)
		}
		current := strings.TrimSpace(p.models[target].Text())
		group := func(m core.GatewayModel) string {
			if p.sortBy != 0 {
				return ""
			}
			switch {
			case codex && strings.HasPrefix(m.ID, "openai/"):
				return "OpenAI"
			case !codex && strings.Contains(m.ID, "anthropic/"):
				return "Claude · bento's suggestion"
			case strings.HasPrefix(m.ID, "openrouter/"):
				return "Routers · the gateway picks the model"
			}
			return "All · newest first"
		}
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.framedBox(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8, Right: 10, Top: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, u.field("field:account-model-search", "", &p.search, fmt.Sprintf("Search %d models, or type a name", len(got.Models)), false)),
								hspace(8),
								layout.Rigid(u.area("account-models-status", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, asked).Layout)),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						btns := []*widget.Clickable{&p.sorts[0], &p.sorts[1], &p.sorts[2], &p.sorts[3]}
						return layout.Inset{Left: 8, Right: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Sort").Layout),
								hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.segmented(gtx, "account-model-sort", btns, []string{"Suggested", "Newest", "Price", "Score"}, []string{"suggested", "newest", "price", "score"}, p.sortBy)
								}),
							)
						})
					}),
					layout.Rigid(hline(theme.Border)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.Y = gtx.Dp(260)
						p.pickList.Axis = layout.Vertical
						return u.materialList(gtx, &p.pickList, len(models)+1, func(gtx layout.Context, i int) layout.Dimensions {
							if i == len(models) {
								if q == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 30, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.link(gtx, &p.typed, "btn:account-model-typed", "Use “"+strings.TrimSpace(p.search.Text())+"” as typed")
								})
							}
							m := models[i]
							head := group(m)
							showHead := head != "" && (i == 0 || group(models[i-1]) != head)
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !showHead {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: 10, Top: 7, Bottom: 3}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, head).Layout)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return p.picks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.area("account-model:"+m.ID, func(gtx layout.Context) layout.Dimensions {
											return layout.Background{}.Layout(gtx,
												func(gtx layout.Context) layout.Dimensions {
													if p.picks[i].Hovered() {
														fillRect(gtx, gtx.Constraints.Min, theme.Selected)
													}
													return layout.Dimensions{Size: gtx.Constraints.Min}
												},
												func(gtx layout.Context) layout.Dimensions {
													gtx.Constraints.Min.X = gtx.Constraints.Max.X
													return layout.Inset{Left: 10, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
															layout.Rigid(func(gtx layout.Context) layout.Dimensions {
																size := image.Pt(gtx.Dp(14), gtx.Dp(14))
																if current == m.ID || current == core.LongContextName(m) {
																	smallIconColour(gtx, u.icons.tick, theme.IconInline, theme.Accent)
																}
																return layout.Dimensions{Size: size}
															}),
															hspace(6),
															layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
																return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
																	layout.Rigid(func(gtx layout.Context) layout.Dimensions {
																		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
																			layout.Flexed(1, u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, m.ID).Layout),
																			hspace(8),
																			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, modelPrice(m)).Layout),
																		)
																	}),
																	layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, modelNoteColour(m, codex), modelNote(m, codex)).Layout),
																)
															}),
														)
													})
												})
										})(gtx)
									})
								}),
							)
						})
					}),
				)
			})
		})
	}
}
