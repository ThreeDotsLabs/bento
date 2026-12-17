package spacesettings

import (
	"net/url"
	"strings"

	"golang.org/x/net/idna"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func accountLets(space, name, text string) Lets {
	a, err := spacefile.ParseAccount(name, text)
	if err != nil {
		return Lets{"bento", "can't read account " + shown(name) + " (" + said.Marked(err.Error()) + "): agents in " + space + " don't start until the file is fixed", ""}
	}
	from := accountKeyFrom(a)
	gets := accountGets(a, space, from != "" && !a.KeyAsked())
	if from == "" {
		what := "sign in to " + accountProvider(a) + " with " + a.Agent.Name() + " where they run, as account " + shown(name)
		if gets != "" {
			what += "; " + gets
		}
		return Lets{agentsIn(space), what, ""}
	}
	what := "gets account " + shown(name) + "'s key by " + from + ", and sends it to " + accountAddress(a) + " with every request of agents in " + space
	if gets != "" {
		what += "; " + gets
	}
	return Lets{"bento", what, ""}
}

func accountKeyFrom(a core.Account) string {
	switch a.Way {
	case core.WayScript:
		return "running “" + uncut(strings.TrimSpace(a.Value)) + "” on your Mac, as you"
	case core.WayEnv:
		return "reading your variable " + uncut(a.Value) + " on your Mac"
	case core.WayFile:
		return "reading the file " + uncut(a.Value) + " on your Mac"
	case core.WayTerminal:
		return "using " + a.Agent.Display() + "'s own sign-in on your Mac"
	}
	return ""
}

func accountAddress(a core.Account) string {
	if a.Kind != core.AccountGateway {
		return accountProvider(a)
	}
	u, err := url.Parse(strings.TrimSpace(a.Gateway.URL))
	if err != nil || u.Host == "" {
		return uncut(a.Gateway.URL)
	}
	s := "the host " + hostSaid(u)
	more := false
	if p := u.EscapedPath(); p != "" && p != "/" {
		s, more = s+", path "+shown(p), true
	}
	if u.Scheme == "http" {
		s, more = s+", unencrypted", true
	}
	if more {
		s += ","
	}
	return s
}

func accountProvider(a core.Account) string {
	switch a.Agent.Name() {
	case string(core.AgentClaude):
		return "Anthropic"
	case string(core.AgentCodex):
		return "OpenAI"
	}
	return a.Agent.Display() + "'s provider"
}

func accountGets(a core.Account, space string, key bool) string {
	var parts []string
	if v := a.KeyVariable(); key && v != "" {
		parts = append(parts, "the key itself as "+shown(v))
	}
	var out []string
	for _, kv := range a.Gets {
		if core.EnvClassOf(kv.Key) == core.EnvBentoSets {
			out = append(out, kv.Key)
			continue
		}
		parts = append(parts, uncut(varSaid(kv.Key, kv.Value)))
	}
	var s string
	if len(parts) > 0 {
		s = "agents in " + space + " get " + andList(parts)
	}
	if len(out) > 0 {
		if s != "" {
			s += "; "
		}
		s += "Bento leaves out " + andList(out) + ": it sets " + plural(len(out), "it", "them") + " for the agent itself"
	}
	return s
}

func hostSaid(u *url.URL) string { return uncut(hostOf(u)) }

func hostOf(u *url.URL) string {
	host := u.Host
	if ascii, err := idna.Lookup.ToASCII(u.Hostname()); err == nil && ascii != u.Hostname() {
		host = strings.Replace(host, u.Hostname(), ascii, 1) + " (written " + u.Host + ")"
	}
	return host
}
