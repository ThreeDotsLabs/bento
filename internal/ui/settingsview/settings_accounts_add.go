package settingsview

import (
	"fmt"
	"sort"
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const openRouterURL = "https://openrouter.ai/api"

var openRouterSlots = [4]string{"~anthropic/claude-fable-latest[1m]", "~anthropic/claude-opus-latest[1m]", "~anthropic/claude-sonnet-latest[1m]", "~anthropic/claude-haiku-latest"}

var (
	slotNames = [4]string{"Fable", "Opus", "Sonnet", "Haiku"}
	slotWords = [4]string{"fable", "opus", "sonnet", "haiku"}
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
	return "A Claude plan", "Pro, Max, Team or Enterprise. Limits by the 5 hours and by the week. claude signs in where it runs: on this Mac now, in sandboxes and remote environments when you first use them."
}

func (u *SettingsView) startAddAccount() {
	p := &u.Settings.acc
	p.adding, p.step, p.err, p.tall = true, 0, "", false
	p.forOpencode = false
	p.draft = core.Account{Agent: core.AgentClaude, Kind: core.AccountPlan, Way: core.WayBrowser}
	for _, ed := range []*widget.Editor{&p.addName, &p.value, &p.script, &p.token, &p.url} {
		ed.SetText("")
	}
	u.setModelRows(core.Gateway{})
	p.forSpace, p.team, p.editOn, p.editing, p.sheetSpace = "", false, false, core.Account{}, ""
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
		a.Gateway = u.draftGateway()
	}
	token := ""
	switch a.Way {
	case core.WayPaste:
		token = strings.TrimSpace(p.token.Text())
	}
	return a, token
}

func (u *SettingsView) fillOpenRouter() {
	u.Settings.acc.url.SetText(openRouterURL)
	u.fillPreset(true)
}

func (u *SettingsView) fillPreset(openRouter bool) {
	p := &u.Settings.acc
	codex := p.draft.Agent.Name() == string(core.AgentCodex)
	for i := range p.form.rows {
		if !p.form.filled[i] && strings.TrimSpace(p.form.rows[i].Ed.Text()) != "" {
			continue
		}
		name := ""
		if openRouter && !codex {
			name = openRouterSlots[i]
		}
		p.form.rows[i].SetText(name)
		p.form.filled[i] = true
	}
}

func (u *SettingsView) suggestFromList(models []core.GatewayModel) {
	p := &u.Settings.acc
	if p.draft.Agent.Name() != string(core.AgentClaude) || strings.TrimSpace(p.url.Text()) == openRouterURL {
		return
	}
	for i, word := range slotWords {
		if !p.form.filled[i] || strings.TrimSpace(p.form.rows[i].Ed.Text()) != "" {
			continue
		}
		var best core.GatewayModel
		for _, m := range models {
			if strings.Contains(strings.ToLower(m.ID), word) && (best.ID == "" || m.Created.After(best.Created)) {
				best = m
			}
		}
		if best.ID != "" {
			p.form.rows[i].SetText(best.ID)
		}
	}
}

func (u *SettingsView) setModelRows(g core.Gateway) {
	p := &u.Settings.acc
	p.form.set(g, p.draft.Agent.Name() == string(core.AgentCodex))
}

func (f *modelForm) set(g core.Gateway, codex bool) {
	names := [4]string{g.Fable, g.Opus, g.Sonnet, g.Haiku}
	if codex {
		names = [4]string{g.Model}
	}
	for i := range f.rows {
		f.rows[i].SetText(names[i])
		f.rows[i].Open = false
		f.filled[i] = false
	}
	f.more = append([]core.GatewayPick(nil), g.Models...)
	f.add.SetText("")
	f.was = g
}

func (u *SettingsView) draftGateway() core.Gateway {
	p := &u.Settings.acc
	return p.form.gateway(strings.TrimSpace(p.url.Text()), p.draft.Agent.Name() == string(core.AgentCodex), u.listedModels(), p.editing.Gateway)
}

func (f *modelForm) gateway(url string, codex bool, listed []core.GatewayModel, kept core.Gateway) core.Gateway {
	row := func(i int) string { return strings.TrimSpace(f.rows[i].Ed.Text()) }
	g := core.Gateway{URL: url}
	if codex {
		g.Model = row(0)
	} else {
		g.Fable, g.Opus, g.Sonnet, g.Haiku = row(0), row(1), row(2), row(3)
	}
	g.Models = append([]core.GatewayPick(nil), f.more...)
	windows := map[string]int{}
	for _, m := range listed {
		windows[m.ID] = m.Context
		windows[core.LongContextName(m)] = m.Context
	}
	for _, s := range g.ClaudeSlots() {
		w := windows[s.Model]
		if w == 0 {
			w = kept.ContextOf(s.Model)
		}
		if s.Model != "" && w > 0 {
			if g.Windows == nil {
				g.Windows = map[string]int{}
			}
			g.Windows[s.Model] = w
		}
	}
	for i, m := range g.Models {
		if w := windows[m.ID]; w > 0 {
			g.Models[i].Context = w
		}
	}
	return g
}

func (u *SettingsView) listedModels() []core.GatewayModel {
	if u.AccountsSrc() == nil {
		return nil
	}
	p := &u.Settings.acc
	ask := core.ModelsAsk{URL: strings.TrimSpace(p.url.Text()), Account: p.draft, Token: strings.TrimSpace(p.token.Text())}
	ask.Account.Value = strings.TrimSpace(p.value.Text())
	if p.draft.Way == core.WayScript {
		ask.Account.Value = strings.TrimSpace(p.script.Text())
	}
	if p.editOn {
		ask.Account.ID = p.editing.ID
	}
	return u.AccountsSrc().ModelsOf(ask).Models
}

func (u *SettingsView) closeModelLists() bool {
	p := &u.Settings.acc
	return p.form.closeLists() || p.page.closeLists()
}

func (f *modelForm) closeLists() bool {
	closed := f.add.CloseCombo()
	for i := range f.rows {
		closed = f.rows[i].CloseCombo() || closed
	}
	return closed
}

func modelNote(m core.GatewayModel, codex bool) (note string, amber bool) {
	switch {
	case m.NoTools:
		if codex {
			return "no tool calls: Codex can't work on it", true
		}
		return "no tool calls: Claude Code can't work on it", true
	case !codex && m.Context > 0 && m.Context < 100_000:
		return fmt.Sprintf("%dk: too small for Claude Code", m.Context/1000), true
	case strings.Contains(m.ID, "pareto"):
		return "OpenRouter picks a coding model for the price", false
	case strings.HasPrefix(m.ID, "openrouter/"):
		return "the gateway picks the model", false
	case strings.HasPrefix(m.ID, "~anthropic/"):
		return "follows the newest, no /fast", false
	}
	return "", false
}

func claudes(id string) bool {
	id = strings.ToLower(id)
	return strings.Contains(id, "claude") || strings.Contains(id, "anthropic/")
}

const notClaudesHead = "Models that aren't Claude's: thinking and prompt caching may not carry over"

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

func sortModels(ms []core.GatewayModel, codex bool) {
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
		case claudes(m.ID):
			return 1
		case strings.HasPrefix(m.ID, "openrouter/"):
			return 2
		}
		return 3
	}
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		return a.Created.After(b.Created)
	})
}
