package app

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const conciergeReadOnly = "Read only: only the user changes Settings › Concierge, by hand."

func (a *App) conciergeRowsOut() []settingRowOut {
	st := a.State.Settings.Concierge
	runs, _ := a.State.ConciergeRunsWith(st)
	account := "Use " + runs.AgentKind().Display() + " default"
	if st.Account != "" {
		if acc, ok := a.State.Account(st.Account); ok {
			account = acc.Name
		}
	}
	tools := strings.Join(st.Tools, ", ")
	if tools == "" {
		tools = "none"
	}
	no := false
	row := func(key, label, value, valueLabel string) settingRowOut {
		return settingRowOut{Key: key, Label: label, Page: "Concierge", Value: value, ValueLabel: valueLabel, Changeable: &no, Help: conciergeReadOnly}
	}
	group := core.AgentsGroupLabel + " › "
	return []settingRowOut{
		row(core.AgentsAccessKey, group+core.AgentTabsCanLabel, string(st.Agents), st.Agents.Label()),
		row("concierge.terminals", group+core.TerminalsLabel, string(st.Terminals), st.Terminals.Label()),
		row("concierge.at_once", "Settings that loosen nothing", strconv.FormatBool(st.AtOnce), levelOf(st.AtOnce, "Allow", "Ask")),
		row("concierge.commands", "Commands on your Mac", strconv.FormatBool(st.CommandsOff), levelOf(st.CommandsOff, "Off", "Ask")),
		row("concierge.files", "Project files", string(st.Files), filesLabel(st.Files)),
		row("concierge.agent", "Agent", string(runs.AgentKind()), runs.AgentKind().Display()),
		row("concierge.account", "Account", string(st.Account), account),
		row("concierge.command", "Command", st.Command, ""),
		row("concierge.tools", "Other tools", strings.Join(st.Tools, ","), tools),
		row("concierge.args", "Extra arguments", st.Args, ""),
	}
}

func levelOf(b bool, on, off string) string {
	if b {
		return on
	}
	return off
}

func filesLabel(f core.FilesAccess) string {
	switch f {
	case core.FilesAsk:
		return "Ask"
	case core.FilesOff:
		return "Off"
	}
	return "Allow"
}

type everywhereRuleOut struct {
	Server     string `json:"server"`
	Tools      string `json:"tools"`
	Rule       string `json:"rule"`
	Changeable bool   `json:"changeable"`
}

func (a *App) everywhereRulesOut(terms []string) []everywhereRuleOut {
	var out []everywhereRuleOut
	add := func(r everywhereRuleOut) {
		if len(terms) == 0 || matchWords(terms, r.Server+" "+r.Tools+" "+r.Rule+" permissions every space everywhere") == len(terms) {
			out = append(out, r)
		}
	}
	for _, r := range a.State.Settings.Permissions.Tools {
		server, tools := r.Server, r.Tool
		if server == "" {
			server = "every server"
		}
		if tools == "" {
			tools = strings.ToLower(r.Group.Label())
		}
		add(everywhereRuleOut{Server: server, Tools: tools, Rule: r.Rule.Word()})
	}
	for _, g := range a.State.Settings.Permissions.GitHub {
		g := g
		w := core.PermissionWords(core.PermSubject{Scope: core.ScopeEverywhere, Read: &g})
		add(everywhereRuleOut{Server: "github", Tools: w.What, Rule: core.MCPRuleRuns.Word()})
	}
	return out
}

type signInOut struct {
	Host     string `json:"host"`
	SignedIn bool   `json:"signed_in"`
	Note     string `json:"note"`
}

func (a *App) signInsOut(terms []string) []signInOut {
	var out []signInOut
	add := func(host string, on bool, page, label string) {
		note := "only the user signs in, by hand: Settings › " + page + " › " + label
		if !on {
			note = "not signed in: " + note
		}
		r := signInOut{Host: host, SignedIn: on, Note: note}
		if len(terms) == 0 || matchWords(terms, host+" "+page+" sign in signed login account") == len(terms) {
			out = append(out, r)
		}
	}
	add("github.com", a.GitHubAuth().LoggedIn, "GitHub", core.GitHubSignInLabel)
	for _, h := range a.GitLabSignIns() {
		add(h.Host, h.Auth.LoggedIn, "GitLab", core.GitLabSignInLabel)
	}
	return out
}
