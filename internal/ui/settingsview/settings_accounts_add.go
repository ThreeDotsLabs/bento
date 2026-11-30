package settingsview

import (
	"fmt"
	"sort"
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	openRouterURL    = "https://openrouter.ai/api"
	openRouterOpus   = "~anthropic/claude-opus-latest"
	openRouterSonnet = "~anthropic/claude-sonnet-latest"
	openRouterHaiku  = "~anthropic/claude-haiku-latest"
)

var addWays = []core.AccountWay{core.WayBrowser, core.WayPaste, core.WayEnv, core.WayScript, core.WayFile}

func wayName(w core.AccountWay) string {
	switch w {
	case core.WayBrowser:
		return "Sign in with the browser"
	case core.WayTerminal:
		return "Same as in your terminal"
	case core.WayPaste:
		return "Paste a token"
	case core.WayEnv:
		return "A variable from your terminal"
	case core.WayScript:
		return "A script"
	case core.WayFile:
		return "A file"
	}
	return string(w)
}

func kindName(k core.AccountKind, agent core.AgentKind) (string, string) {
	switch k {
	case core.AccountAPIKey:
		if agent.Name() == string(core.AgentCodex) {
			return "An API key", "Pay for what you use, billed in OpenAI's platform."
		}
		return "An API key", "Pay for what you use, billed in Anthropic's Console."
	case core.AccountGateway:
		return "A gateway", "OpenRouter, LiteLLM or your company's: one key, a bill of its own."
	}
	if agent.Name() == string(core.AgentCodex) {
		return "A ChatGPT plan", "Plus, Pro, Business. Limits by the 5 hours and by the week."
	}
	return "A Claude plan", "Pro, Max, Team or Enterprise. Limits by the 5 hours and by the week."
}

func (u *SettingsView) startAddAccount() {
	p := &u.Settings.acc
	p.adding, p.step, p.err, p.tall = true, 0, "", false
	p.forOpencode = false
	p.draft = core.Account{Agent: core.AgentClaude, Kind: core.AccountPlan, Way: core.WayBrowser}
	for _, ed := range []*widget.Editor{&p.addName, &p.value, &p.script, &p.token, &p.url, &p.search} {
		ed.SetText("")
	}
	for i := range p.models {
		p.models[i].SetText("")
	}
	p.pickFor = -1
	p.forSpace, p.team, p.editOn, p.editing, p.sheetSpace = "", false, false, core.Account{}, ""
	u.cancelSignIn()
}

func (u *SettingsView) addDraft() (core.Account, string) {
	p := &u.Settings.acc
	a := p.draft
	a.Name = strings.TrimSpace(p.addName.Text())
	a.Value = ""
	switch a.Way {
	case core.WayEnv:
		a.Value = strings.TrimPrefix(strings.TrimSpace(p.value.Text()), "$")
	case core.WayFile:
		a.Value = strings.TrimSpace(p.value.Text())
	case core.WayScript:
		a.Value = strings.TrimSpace(p.script.Text())
	}
	if a.Kind == core.AccountGateway {
		a.Gateway = core.Gateway{URL: strings.TrimSpace(p.url.Text()), Opus: strings.TrimSpace(p.models[0].Text()), Sonnet: strings.TrimSpace(p.models[1].Text()), Haiku: strings.TrimSpace(p.models[2].Text())}
		if a.Agent.Name() == string(core.AgentCodex) {
			a.Gateway = core.Gateway{URL: a.Gateway.URL, Model: a.Gateway.Opus}
		}
	}
	token := ""
	switch a.Way {
	case core.WayPaste:
		token = strings.TrimSpace(p.token.Text())
	}
	return a, token
}

func (u *SettingsView) fillOpenRouter() {
	p := &u.Settings.acc
	p.url.SetText(openRouterURL)
	if p.draft.Agent.Name() == string(core.AgentCodex) {
		for i := range p.models {
			p.models[i].SetText("")
		}
		return
	}
	p.models[0].SetText(openRouterOpus)
	p.models[1].SetText(openRouterSonnet)
	p.models[2].SetText(openRouterHaiku)
}

func modelNote(m core.GatewayModel, codex bool) string {
	if codex {
		switch {
		case strings.HasPrefix(m.ID, "openai/"):
			return "OpenAI's, as Codex expects"
		case strings.HasPrefix(m.ID, "openrouter/"):
			return "the gateway picks the model"
		}
		return "may not work with Codex"
	}
	switch {
	case strings.Contains(m.ID, "pareto"):
		return "OpenRouter picks a coding model for the price"
	case strings.HasPrefix(m.ID, "openrouter/"):
		return "the gateway picks the model"
	case strings.HasPrefix(m.ID, "~anthropic/"):
		return "follows the newest"
	case strings.HasPrefix(m.ID, "anthropic/"):
		return "stays on this version"
	}
	return "may not work with Claude Code"
}

func modelNoteColour(m core.GatewayModel, codex bool) kit.Colour {
	if codex && (strings.HasPrefix(m.ID, "openai/") || strings.HasPrefix(m.ID, "openrouter/")) {
		return theme.TextDim
	}
	if !codex && (strings.Contains(m.ID, "anthropic/") || strings.HasPrefix(m.ID, "openrouter/")) {
		return theme.TextDim
	}
	return uiview.SbAmber()
}

func modelPrice(m core.GatewayModel) string {
	ctx := ""
	if m.Context >= 1_000_000 {
		ctx = fmt.Sprintf("%dM", m.Context/1_000_000)
	} else if m.Context > 0 {
		ctx = fmt.Sprintf("%dk", m.Context/1000)
	}
	if m.In < 0 || m.Out < 0 {
		return strings.TrimSpace(ctx + " · varies")
	}
	if m.In == 0 && m.Out == 0 {
		return ctx
	}
	return strings.TrimSpace(fmt.Sprintf("%s · $%g / $%g", ctx, m.In, m.Out))
}

func sortModels(ms []core.GatewayModel, by int, codex bool) {
	rank := func(m core.GatewayModel) int {
		if codex {
			switch {
			case strings.HasPrefix(m.ID, "openai/"):
				return 0
			case strings.HasPrefix(m.ID, "openrouter/"):
				return 2
			}
			return 3
		}
		switch {
		case strings.HasPrefix(m.ID, "~anthropic/"):
			return 0
		case strings.HasPrefix(m.ID, "anthropic/"):
			return 1
		case strings.HasPrefix(m.ID, "openrouter/"):
			return 2
		}
		return 3
	}
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		switch by {
		case 1:
			return a.Created.After(b.Created)
		case 2:
			pa, pb := a.In+a.Out, b.In+b.Out
			if pa < 0 {
				pa = 1e9
			}
			if pb < 0 {
				pb = 1e9
			}
			return pa < pb
		case 3:
			return a.Score > b.Score
		}
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		return a.Created.After(b.Created)
	})
}
