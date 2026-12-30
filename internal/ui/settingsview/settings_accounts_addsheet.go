package settingsview

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	addStepWhat = iota
	addStepWays
	addStepGateway
	addStepForm
)

const liteLLMURL = "http://localhost:4000"

var keyFromWays = []core.AccountWay{core.WayPaste, core.WayEnv, core.WayScript, core.WayFile}

func (u *SettingsView) sheetCard(gtx layout.Context, id, title string, scroll *widget.List, body []layout.FlexChild, buttons []layout.FlexChild) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx,
				u.Area(id+":title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			scroll.Axis = layout.Vertical
			gtx.Constraints.Min.Y = 0
			return u.MaterialList(gtx, scroll, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Inset{Left: 20, Right: 20, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.Area(id, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
					})(gtx)
				})
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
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

func (u *SettingsView) formRow(name string, w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(u.formLabelWidth())
					return layout.Inset{Top: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, name).Layout)
				}),
				layout.Flexed(1, w),
			)
		})
	})
}

func (u *SettingsView) formLabelWidth() unit.Dp {
	p := &u.Settings.acc
	if p.sheet == "add" && p.editOn {
		return 118
	}
	return 96
}

func (u *SettingsView) choiceRow(c *widget.Clickable, id, title, note string, on, card, off bool) layout.FlexChild {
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
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.RadioDot(gtx, on) })
						}),
						kit.Hspace(10),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, ink, title).Layout),
								kit.Vspace(2),
								layout.Rigid(u.detailNote(note)),
							)
						}),
					)
				})
			}
			radius := 0
			if card {
				radius = gtx.Dp(6)
			}
			return u.Ringed(gtx, c, radius, func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
					semantic.SelectedOp(on).Add(gtx.Ops)
					if !card {
						return content(gtx)
					}
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							kit.ChoiceFace(gtx, gtx.Constraints.Min, on, c.Hovered() && !off)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						}, content)
				}))
			})
		})
	})
}

func (u *SettingsView) openAddAccount() {
	u.startAddAccount()
	p := &u.Settings.acc
	p.sheet, p.adding = "add", false
}

func (u *SettingsView) addSheet(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	u.addSheetEvents(gtx)
	if p.sheet != "add" {
		return layout.Dimensions{}
	}
	back := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if p.step == addStepWhat {
			return layout.Dimensions{}
		}
		return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &p.back, "btn:account-add-back", "Back", false)
		})
	})
	cancel := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Button(gtx, &p.cancel, "btn:account-add-cancel", "Cancel", false)
	})
	primary := func(c *widget.Clickable, id, label string, now bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if now {
					return u.NowButton(gtx, c, id, label)
				}
				return u.Button(gtx, c, id, label, true)
			})
		})
	}
	if gone := u.sheetSpaceGone(); gone != "" {
		u.closeEditSheet("")
		p.err = gone + " was removed from bento while its account's sheet was open: nothing was written."
		return layout.Dimensions{}
	}
	if p.editOn {
		return u.editSheet(gtx, cancel)
	}
	add := primary(&p.addOK, "btn:account-add-ok", "Add Account", true)
	nextLabel := "Continue"
	switch {
	case u.addSignsIn():
		nextLabel = "Sign In…"
	case p.step == addStepWhat && u.addSpacePlan():
		nextLabel = "Add Account"
	}
	next := primary(&p.next, "btn:account-add-continue", nextLabel, false)
	if off := u.addSignInOff(); off != "" {
		next = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.DisabledButton(gtx, "btn:account-add-continue", nextLabel, off)
			})
		})
	}
	switch p.step {
	case addStepWhat:
		if p.forOpencode {
			u.ChoicesIn(gtx, p.ocProvs[:], slices.Index(core.Providers, p.ocProv), kit.ArrowChooses)
		}
		u.ChoicesIn(gtx, p.kinds[:], slices.Index(core.AccountKinds, p.draft.Kind), kit.ArrowChooses)
		return u.sheetCard(gtx, "sheet:account-add", "Add Account", &p.addScroll, u.addWhatBody(), []layout.FlexChild{cancel, next})
	case addStepWays:
		u.ChoicesIn(gtx, p.ways[:], slices.Index(addCardWays, p.draft.Way), kit.ArrowChooses)
		return u.sheetCard(gtx, "sheet:account-add", "Add Account · where the key comes from", &p.addScroll, u.addWaysBody(), []layout.FlexChild{back, cancel, next})
	case addStepGateway:
		return u.sheetCardFoot(gtx, "sheet:account-add", "Add Account · a gateway", &p.addScroll, append(u.addGatewayBody(), u.firstAccountNote()), u.spaceSaveFoot(), []layout.FlexChild{back, cancel, add})
	}
	title := map[core.AccountWay]string{core.WayScript: "a script", core.WayPaste: "a token", core.WayEnv: "a variable", core.WayFile: "a file"}[p.draft.Way]
	return u.sheetCardFoot(gtx, "sheet:account-add", "Add Account · "+title, &p.addScroll, append(u.addFormBody(), u.firstAccountNote()), u.spaceSaveFoot(), []layout.FlexChild{back, cancel, add})
}

func (u *SettingsView) addSheetEvents(gtx layout.Context) {
	p := &u.Settings.acc
	labels := u.addSegments()
	if len(p.agents) < len(labels)+1 {
		p.agents = make([]widget.Clickable, len(labels)+1)
	}
	for i, sg := range labels {
		if p.agents[i].Clicked(gtx) {
			k := sg.kind
			p.forOpencode = sg.opencode
			if sg.opencode {
				if p.ocProv == "" {
					p.ocProv = core.ProviderAnthropic
				}
				k = p.ocProv.Agent()
				if p.draft.Kind == core.AccountPlan {
					p.draft.Kind = core.AccountAPIKey
				}
			}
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
	for i, prov := range core.Providers {
		if p.ocProvs[i].Clicked(gtx) && p.forOpencode {
			p.ocProv = prov
			p.draft.Agent = prov.Agent()
		}
	}
	for i, k := range core.AccountKinds {
		if p.kinds[i].Clicked(gtx) {
			if k == core.AccountPlan && p.forOpencode {
				continue
			}
			p.draft.Kind = k
			if k == core.AccountGateway && strings.TrimSpace(p.url.Text()) == "" {
				u.fillOpenRouter()
			}
		}
	}
	for i, w := range addCardWays {
		if p.ways[i].Clicked(gtx) && w != core.WayTerminal && (p.forSpace == "" || spaceWayWhy(w) == "") {
			p.draft.Way = w
		}
	}
	for i, w := range keyFromWays {
		if p.keyFrom[i].Clicked(gtx) {
			p.draft.Way = w
		}
	}
	if p.cancel.Clicked(gtx) {
		p.sheet, p.editOn, p.editing = "", false, core.Account{}
		return
	}
	if p.save.Clicked(gtx) && p.editOn && !u.HeldInProposal() {
		u.saveEdit(gtx.Now)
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
	if p.next.Clicked(gtx) && u.addSignInOff() == "" {
		switch {
		case p.step == addStepWhat && u.addClaudePlan():
			u.addPlanSignIn()
			return
		case strings.TrimSpace(p.addName.Text()) == "":
			p.err = "Give the account a name: it shows in the status bar and on tabs."
		case p.step == addStepWhat && u.addSpacePlan():
			p.draft.Way = core.WayBrowser
			if u.AccountsSrc() != nil && !u.HeldInProposal() {
				u.addSpaceAccount(gtx.Now)
			}
			return
		case p.step == addStepWhat && p.draft.Kind == core.AccountGateway:
			p.err, p.step = "", addStepGateway
			if p.draft.Way == core.WayBrowser {
				p.draft.Way = core.WayPaste
				if p.forSpace != "" {
					p.draft.Way = core.WayEnv
				}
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
			if p.forSpace != "" && spaceWayWhy(p.draft.Way) != "" {
				p.draft.Way = core.WayScript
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
				u.fillPreset(false)
			default:
				p.url.SetText("")
				u.fillPreset(false)
			}
		}
	}
	if p.addTest.Clicked(gtx) && u.AccountsSrc() != nil {
		a, tok := u.addDraft()
		p.testID = "draft"
		if p.editOn {
			a, tok = u.editedAccount()
			if a.Way == core.WayPaste && tok == "" && p.editing.Way == core.WayPaste {
				p.testID = a.ID
			} else {
				a.ID = ""
			}
		}
		u.AccountsSrc().TestAccount(a, tok)
	}
	addOK := p.addOK.Clicked(gtx)
	if addOK && u.AccountsSrc() != nil && !u.HeldInProposal() && p.forSpace != "" {
		u.addSpaceAccount(gtx.Now)
		return
	}
	if addOK && u.AccountsSrc() != nil && !u.HeldInProposal() {
		a, tok := u.addDraft()
		if err := u.State().ValidateAccount(a); err != nil {
			p.err = err.Error()
		} else if err := u.AccountsSrc().AddAccount(gtx.Now, a, tok); err != nil {
			p.err = err.Error()
		} else {
			p.err, p.sheet = "", ""
			if got, ok := u.State().AccountNamed("", a.Agent, a.Name); ok {
				p.sel, p.testAllShown = got.ID, false
			}
		}
	}
}

func (u *SettingsView) addSignsIn() bool {
	p := &u.Settings.acc
	if p.step == addStepWhat {
		return p.draft.Kind == core.AccountPlan && (p.draft.Agent.Name() == string(core.AgentCodex) || u.addClaudePlan())
	}
	return p.step == addStepWays && p.draft.Way == core.WayBrowser
}

func (u *SettingsView) addClaudePlan() bool {
	p := &u.Settings.acc
	return p.draft.Agent.Name() == string(core.AgentClaude) && p.draft.Kind == core.AccountPlan && !p.forOpencode && p.forSpace == ""
}

func (u *SettingsView) addSpacePlan() bool {
	p := &u.Settings.acc
	return p.draft.Agent.Name() == string(core.AgentClaude) && p.draft.Kind == core.AccountPlan && !p.forOpencode && p.forSpace != ""
}

func (u *SettingsView) addPlanSignIn() {
	p := &u.Settings.acc
	if u.HeldInProposal() {
		return
	}
	if err := u.dispatchNow(core.SignInNewPlan{Place: core.SignInThisMac, Asker: core.AskedInSettings}); err != nil {
		p.err = err.Error()
		return
	}
	p.err, p.sheet, p.adding = "", "", false
}

func (u *SettingsView) addSignIn(now time.Time) {
	p := &u.Settings.acc
	if u.AccountsSrc() == nil {
		return
	}
	if u.HeldInProposal() {
		return
	}
	a, _ := u.addDraft()
	if err := u.AccountsSrc().AddAccountSignIn(now, a); err != nil {
		p.err = err.Error()
		return
	}
	p.err, p.sheet, p.adding = "", "", false
}

func (u *SettingsView) addAgents() []core.AgentKind {
	return u.AccountGroups()
}

type addSegment struct {
	kind     core.AgentKind
	opencode bool
}

func (u *SettingsView) addSegments() []addSegment {
	var out []addSegment
	for _, k := range u.addAgents() {
		out = append(out, addSegment{kind: k})
		if k.Name() == string(core.AgentCodex) {
			out = append(out, addSegment{kind: core.AgentOpencode, opencode: true})
		}
	}
	return out
}

var addCardWays = []core.AccountWay{core.WayBrowser, core.WayTerminal, core.WayPaste, core.WayEnv, core.WayScript, core.WayFile}

var scriptExamples = []string{
	`op read "op://vault/item/field"`,
	`gcloud secrets versions access latest --secret=NAME`,
	`security find-generic-password -s NAME -w`,
}

func (u *SettingsView) addWhatBody() []layout.FlexChild {
	p := &u.Settings.acc
	segs := u.addSegments()
	labels, ids := make([]string, 0, len(segs)+1), make([]string, 0, len(segs)+1)
	on := 0
	for i, sg := range segs {
		labels, ids = append(labels, u.State().AgentTypeName(sg.kind)), append(ids, sg.kind.Name())
		if sg.opencode == p.forOpencode && (sg.opencode || p.draft.Agent.Name() == sg.kind.Name()) {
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
			return u.Segmented(gtx, "account-agent", btns, labels, ids, on)
		}),
		u.addForRow(),
	}
	if !u.addClaudePlan() {
		body = append(body, u.formRow("Name", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := min(gtx.Constraints.Max.X, gtx.Dp(220))
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return u.uiField(gtx, "field:account-add-name", &p.addName, "Job", false)
				}),
				kit.Vspace(4),
				layout.Rigid(u.detailNote("Yours to choose. It shows in the status bar and on tabs.")),
			)
		}))
	}
	if p.forOpencode {
		body = append(body, u.detailLabel("Its models"))
		for i, prov := range core.Providers {
			note := "An API key, or a gateway that speaks Messages. Listed under Claude Code too: one meter, one budget."
			if prov == core.ProviderOpenAI {
				note = "An API key, or a gateway that speaks Responses. Listed under Codex too: one meter, one budget."
			}
			body = append(body, u.choiceRow(&p.ocProvs[i], "account-provider:"+string(prov), prov.Display(), note, p.ocProv == prov, false, false))
		}
		body = append(body, layout.Rigid(u.detailNote("A Claude plan can't run OpenCode (Anthropic's terms); a ChatGPT plan isn't offered to it.")))
	}
	body = append(body, u.detailLabel("What you have"))
	for i, k := range core.AccountKinds {
		if k == core.AccountPlan && (!core.HasTerminalSignIn(p.draft.Agent) || p.forOpencode) {
			continue
		}
		name, note := kindName(k, p.draft.Agent)
		body = append(body, u.choiceRow(&p.kinds[i], "account-kind:"+string(k), name, note, p.draft.Kind == k, false, false))
	}
	if off := u.addSignInOff(); off != "" {
		body = append(body, layout.Rigid(u.Area("account-add:not-installed", u.detailNote(off))))
	}
	return append(body, u.addError())
}

func (u *SettingsView) addSignInOff() string {
	p := &u.Settings.acc
	if !u.addSignsIn() || p.forSpace != "" {
		return ""
	}
	return u.State().ProgramMissing(p.draft.Agent)
}

func (u *SettingsView) addError() layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		if p.err == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 8}.Layout(gtx, u.Area("account:error", u.detailNoteInk(p.err, SbRed())))
	})
}

func (u *SettingsView) detailNoteInk(text string, ink kit.Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func (u *SettingsView) addWaysBody() []layout.FlexChild {
	p := &u.Settings.acc
	var body []layout.FlexChild
	agent := p.draft.Agent.Name()
	for i, w := range addCardWays {
		if w == core.WayBrowser && (p.draft.Kind != core.AccountPlan || agent != string(core.AgentClaude)) {
			continue
		}
		if w == core.WayTerminal && (p.draft.Kind != core.AccountPlan || !core.HasTerminalSignIn(p.draft.Agent)) {
			continue
		}
		note := u.secretsKept(addWayNote(w))
		off := w == core.WayTerminal
		if off {
			note = "The account " + agent + " is signed in to on this Mac: it is in the list already, as This Mac's sign-in."
		}
		if why := spaceWayWhy(w); p.forSpace != "" && why != "" {
			off, note = true, why
		}
		body = append(body, u.choiceRow(&p.ways[i], "account-way:"+string(w), wayName(w), note, p.draft.Way == w, true, off))
	}
	return append(body, u.addError())
}

func addWayNote(w core.AccountWay) string {
	switch w {
	case core.WayBrowser:
		return "bento opens the sign-in in a tab; you approve it in the browser. Added once you're signed in."
	case core.WayPaste:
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

func (u *SettingsView) addTestRow() layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &p.addTest, "btn:account-add-test", "Test", false)
					}),
					kit.Hspace(10),
					layout.Flexed(1, u.draftState()),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				t, ok := u.draftTest()
				if !ok {
					return layout.Dimensions{}
				}
				return u.testOutputBox(gtx, "account-test:draft", "draft", t)
			}),
		)
	})
}

func (u *SettingsView) draftTest() (core.AccountTest, bool) {
	if u.AccountsSrc() == nil {
		return core.AccountTest{}, false
	}
	id := core.ID("draft")
	if p := &u.Settings.acc; p.editOn && p.testID != "" {
		id = p.testID
	}
	t, ok := u.AccountsSrc().AccountTestOf(id)
	if !ok || u.Settings.acc.editOn && !u.draftTestShown(t) {
		return core.AccountTest{}, false
	}
	return t, true
}

func (u *SettingsView) draftState() layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		t, ok := u.draftTest()
		if !ok {
			return layout.Dimensions{}
		}
		switch {
		case t.Running:
			return u.resultLine("Testing…", testNone)(gtx)
		case t.OK:
			return u.Area("account-test:draft", u.resultLine(t.Line, testResultOf(t)))(gtx)
		}
		return u.Area("account-test:draft", u.resultLine(t.Line, testFailed))(gtx)
	}
}

func (u *SettingsView) addFormBody() []layout.FlexChild {
	return append(u.wayRows(), kit.Vspace(10), u.addTestRow(), u.addError())
}

func (u *SettingsView) wayRows() []layout.FlexChild {
	p := &u.Settings.acc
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
				layout.Rigid(u.Field("field:account-token", "", &p.token, hint, false)),
				kit.Vspace(4),
				layout.Rigid(u.detailNote(u.secretsKept(addWayNote(core.WayPaste)))),
			)
		}))
	case core.WayEnv:
		body = append(body, u.formRow("Variable", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Field("field:account-var", "", &p.value, p.draft.KeyVariable(), false)),
				kit.Vspace(4),
				layout.Rigid(u.detailNote("Set in your login shell (~/.zprofile or ~/.zshenv). Variables only in ~/.zshrc are not loaded.")),
			)
		}))
	case core.WayFile:
		body = append(body, u.formRow("File", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.PathFieldLabelled("field:account-file", "", &p.value, "~/.config/claude/token", uiview.PathOpts{Kind: filepick.File, Hidden: true, Title: "The file that holds the key", Button: "Use This File"})),
				kit.Vspace(4),
				layout.Rigid(u.detailNote("Read when the agent starts; uses the file's contents as the key.")),
			)
		}))
	}
	return body
}

func (u *SettingsView) scriptRows() []layout.FlexChild {
	p := &u.Settings.acc
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			larger := "Larger…"
			if p.tall {
				larger = "Smaller"
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Script · what it prints is the key").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &p.examplesBtn, "btn:account-script-examples", "Examples")
				}),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &p.larger, "btn:account-script-larger", larger)
				}),
			)
		}),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lines := 5
			if p.tall {
				lines = 14
			}
			return u.scriptBox(gtx, "field:account-script", &p.script, `op read "op://Private/Claude Code/token"`, lines, false)
		}),
	}
	if p.examples {
		rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					list := []layout.FlexChild{
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "Examples paste one of these").Layout),
						kit.Vspace(4),
					}
					for i, ex := range scriptExamples {
						list = append(list, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return p.exampleRows[i].Layout(gtx, u.Area("btn:account-script-example:"+uiview.Itoa(i), u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, ex).Layout))
						}))
					}
					list = append(list, kit.Vspace(6), layout.Rigid(u.detailNote("Failing scripts show their error line only, never stdout. Project scripts are configured in space.yml.")))
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, list...)
				})
			})
		}))
	}
	rows = append(rows, kit.Vspace(6), layout.Rigid(u.detailNote("Runs on your Mac, in your login shell.")), kit.Vspace(6),
		u.formRow("Keep a key", func(gtx layout.Context) layout.Dimensions {
			keep := p.draft.KeepMinutes()
			var chips []layout.FlexChild
			for i, k := range accountKeeps {
				chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Chip(gtx, &p.keepPick[i], "account-add-keep:"+uiview.Itoa(k.minutes), k.label, keep == k.minutes)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, chips...)
				}),
				kit.Vspace(4),
				layout.Rigid(u.detailNote("bento refreshes it ahead of time so agents never wait.")),
			)
		}))
	return rows
}

func (u *SettingsView) addGatewayBody() []layout.FlexChild {
	p := &u.Settings.acc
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
			return u.Segmented(gtx, "account-gateway", presetBtns, []string{"OpenRouter", "LiteLLM", "Another Address"}, []string{"openrouter", "litellm", "other"}, preset)
		}),
		u.formRow("Address", func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{layout.Rigid(u.Field("field:account-url", "", &p.url, "https://openrouter.ai/api", false))}
			if why := remoteGatewayWhy(url); why != "" {
				rows = append(rows, kit.Vspace(4), layout.Rigid(u.Area("account-url-remote", u.detailNoteInk(why, uiview.SbAmber()))))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
		u.formRow("Key from", func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Segmented(gtx, "account-key-from", keyBtns, []string{"Paste", "A variable", "A script", "A file"}, []string{"paste", "env", "script", "file"}, keyOn)
				}),
				kit.Vspace(6),
			}
			switch p.draft.Way {
			case core.WayEnv:
				rows = append(rows, layout.Rigid(u.Field("field:account-var", "", &p.value, p.draft.KeyVariable(), false)))
			case core.WayFile:
				rows = append(rows, layout.Rigid(u.PathFieldLabelled("field:account-file", "", &p.value, "~/.config/openrouter/key", uiview.PathOpts{Kind: filepick.File, Hidden: true, Title: "The file that holds the key", Button: "Use This File"})))
			case core.WayScript:
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.scriptBox(gtx, "field:account-script", &p.script, `op read "op://Private/OpenRouter/key"`, 3, false)
				}))
			default:
				rows = append(rows, layout.Rigid(u.Field("field:account-token", "", &p.token, "sk-or-…", false)))
			}
			rows = append(rows, kit.Vspace(4), layout.Rigid(u.detailNote("The same ways as any account.")))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
		u.formRow("Models", u.gatewayModels()),
		kit.Vspace(8), u.addTestRow(),
	}
	if p.draft.Agent.Name() == string(core.AgentClaude) {
		body = append(body, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.FailMark(gtx, gtx.Dp(13)) })
				}),
				layout.Flexed(1, u.detailNoteInk("Through a gateway Claude Code has no plan limits to show, and Remote Control and claude.ai connectors don't work. bento shows what your agents spent.", uiview.SbAmber())),
			)
		}))
	}
	return append(body, u.addError())
}

func (u *SettingsView) gatewayModels() layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		ask := core.ModelsAsk{URL: strings.TrimSpace(p.url.Text())}
		ask.Account, ask.Token = u.addDraft()
		if p.editOn {
			ask.Account.ID = p.editing.ID
		}
		return u.modelRows(gtx, &p.form, "account-model", ask, p.draft.Agent.Name() == string(core.AgentCodex), true)
	}
}

func (u *SettingsView) modelRows(gtx layout.Context, f *modelForm, id string, ask core.ModelsAsk, codex, sheet bool) layout.Dimensions {
	names := slotNames[:]
	if codex {
		names = []string{"Model"}
	}
	got := core.GatewayModels{}
	if u.AccountsSrc() != nil && ask.URL != "" {
		got = u.AccountsSrc().ModelsOf(ask)
	}
	if sheet && !got.Loading && len(got.Models) > 0 {
		u.suggestFromList(got.Models)
	}
	models := append([]core.GatewayModel(nil), got.Models...)
	sortModels(models, codex)
	byID := make(map[string]core.GatewayModel, len(models))
	ids := make([]string, 0, len(models))
	for _, m := range models {
		name := core.LongContextName(m)
		byID[name] = m
		ids = append(ids, name)
	}
	gateway := gatewayNameOf(ask.URL)
	var rows []layout.FlexChild
	for i, n := range names {
		c := &f.rows[i]
		u.modelCombo(gtx, c, ids, byID, got, codex)
		if c.Picked || c.Typed() {
			f.filled[i] = false
		}
		rows = append(rows, layout.Rigid(u.modelRow(n, id+":"+strings.ToLower(n), c)))
		if note := modelRowNote(strings.TrimSpace(c.Ed.Text()), byID, got, gateway); note != "" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 64, Bottom: 4}.Layout(gtx, u.detailNoteInk(note, uiview.SbAmber()))
			}))
		}
	}
	rows = append(rows, u.moreRows(gtx, f, id, ids, byID, got, codex)...)
	if f.again.Clicked(gtx) && u.AccountsSrc() != nil {
		ask.Again = true
		u.AccountsSrc().ModelsOf(ask)
	}
	if status := modelsStatus(got, gateway, ask.Account.Way); status != "" {
		rows = append(rows, kit.Vspace(2), layout.Rigid(u.Area(id+"s-status", u.detailNoteInk(status, uiview.SbAmber()))))
		if got.Err != "" && !got.NeedsKey && !got.NoList {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &f.again, "btn:"+id+"s-again", "Ask Again")
			}))
		}
	}
	about := "Claude Code sends these when an agent asks for Fable, Opus, Sonnet or Haiku; an empty one leaves it to Claude Code. More: also in /model and bento's Model menu."
	if codex {
		about = "The model Codex asks the gateway for. More: also in bento's Model menu."
	}
	if sheet {
		about += " Change them later on the account's page."
	} else {
		about += " Saved when you pick one; agents already running keep theirs until they start again."
	}
	rows = append(rows, kit.Vspace(2), layout.Rigid(u.detailNote(about)))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *SettingsView) gatewayName() string {
	return gatewayNameOf(strings.TrimSpace(u.Settings.acc.url.Text()))
}

func gatewayNameOf(url string) string {
	url = strings.TrimRight(url, "/")
	switch url {
	case openRouterURL:
		return "OpenRouter"
	case liteLLMURL:
		return "LiteLLM"
	}
	host := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if host == "" {
		return "the gateway"
	}
	return host
}

func (u *SettingsView) modelCombo(gtx layout.Context, c *kit.Combo, ids []string, byID map[string]core.GatewayModel, got core.GatewayModels, codex bool) {
	c.Options, c.Rows, c.OfferTyped, c.ListWidth = ids, 10, true, 480
	c.Head = ""
	if !codex {
		for _, id := range c.Shown {
			if _, listed := byID[id]; listed && !claudes(id) {
				c.Head = notClaudesHead
				break
			}
		}
	}
	c.Foot = fmt.Sprintf("%d of %d", len(c.Shown), len(ids))
	if !got.At.IsZero() {
		c.Foot += " · asked " + core.FormatAge(got.At, gtx.Now)
	}
	current := strings.TrimSpace(c.Ed.Text())
	c.Render = func(gtx layout.Context, i int, id string, typed bool) layout.Dimensions {
		return layout.Inset{Left: 8, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if typed {
				return u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Use “"+id+"” as typed").Layout(gtx)
			}
			m := byID[id]
			note, amber := modelNote(m, codex)
			ink := theme.TextDim
			if amber {
				ink = uiview.SbAmber()
			}
			side := strings.TrimPrefix(strings.Trim(note+" · "+modelPrice(m), " ·"), "· ")
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Dp(14), gtx.Dp(14))
					if id == current {
						kit.SmallIconColour(gtx, u.Icons().Tick, theme.IconInline, theme.Accent)
					}
					return layout.Dimensions{Size: size}
				}),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = min(gtx.Constraints.Max.X/2, gtx.Constraints.Max.X)
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, id)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, side)
						l.MaxLines = 1
						return l.Layout(gtx)
					})
				}),
			)
		})
	}
	c.Update(gtx)
}

func (u *SettingsView) modelRow(name, id string, c *kit.Combo) layout.Widget {
	c.HintWords = true
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(58)
					return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, name).Layout(gtx)
				}),
				layout.Flexed(1, u.ComboField(strings.TrimPrefix(id, "field:"), "", c, "a model of the gateway")),
			)
		})
	}
}

func (u *SettingsView) moreRows(gtx layout.Context, f *modelForm, id string, ids []string, byID map[string]core.GatewayModel, got core.GatewayModels, codex bool) []layout.FlexChild {
	for i := range min(len(f.del), len(f.more)) {
		if f.del[i].Clicked(gtx) {
			f.more = append(f.more[:i:i], f.more[i+1:]...)
			break
		}
	}
	add := &f.add
	add.HintWords = true
	u.modelCombo(gtx, add, ids, byID, got, codex)
	if add.Picked {
		f.addMore(strings.TrimSpace(add.Ed.Text()), byID)
	}
	for len(f.del) < len(f.more) {
		f.del = append(f.del, widget.Clickable{})
	}
	var rows []layout.FlexChild
	rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(58)
				return layout.Inset{Top: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "More").Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				var items []layout.FlexChild
				for i, m := range f.more {
					items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, u.Area(id+"-more:"+m.ID, u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, m.ID).Layout)),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &f.del[i], "btn:"+id+"-more-remove:"+m.ID, "Remove")
								}),
							)
						})
					}))
				}
				items = append(items, layout.Rigid(u.ComboField(id+"-more", "", add, "+ a model, offered in /model and the Model menu")))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
			}),
		)
	}))
	return rows
}

func (f *modelForm) addMore(id string, byID map[string]core.GatewayModel) {
	f.add.SetText("")
	if id == "" {
		return
	}
	for _, m := range f.more {
		if m.ID == id {
			return
		}
	}
	f.more = append(f.more, core.GatewayPick{ID: id, Context: byID[id].Context})
}

func modelRowNote(name string, byID map[string]core.GatewayModel, got core.GatewayModels, gateway string) string {
	if name == "" || len(got.Models) == 0 {
		return ""
	}
	if _, ok := byID[name]; ok {
		return ""
	}
	for id := range byID {
		if strings.TrimSuffix(id, "[1m]") == strings.TrimSuffix(name, "[1m]") {
			return ""
		}
	}
	return "Not in " + gateway + "'s list: Test says if it answers."
}

func modelsStatus(got core.GatewayModels, gateway string, way core.AccountWay) string {
	switch {
	case got.Loading && len(got.Models) == 0:
		return ""
	case got.NeedsKey && !got.WithKey && way == core.WayScript:
		return gateway + " lists its models only with the key: press Test, which runs the script."
	case got.NeedsKey && !got.WithKey:
		return gateway + " lists its models only with the key: give it above."
	case got.NoList:
		return gateway + " doesn't list its models: type a name."
	case got.Err != "":
		return gateway + "'s models didn't come: " + got.Err + ". A typed name still works."
	}
	return ""
}

func remoteGatewayWhy(url string) string {
	if url == "" {
		return ""
	}
	if _, err := remenv.CheckGatewayURL(url); err != nil {
		return "Agents on this Mac and in its sandboxes reach it through bento; on a remote environment they can't: " + err.Error() + "."
	}
	return ""
}
