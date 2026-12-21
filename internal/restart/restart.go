package restart

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Lack struct {
	Key      string
	Label    string
	Had, Now string
	Keys     []string
	Fresh    bool
	Items    bool
}

func (l Lack) Words() string {
	switch {
	case l.Items:
		return l.Now
	case l.Now == "":
		return l.Label
	}
	return l.Label + " " + l.Now
}

const (
	KeyKind    = "kind"
	KeyDir     = "dir"
	KeyAccount = "account"
	KeyCommand = "command"
	KeyEffort  = "effort"
)

func Diff(had, now core.StartRecord) []Lack {
	var out []Lack
	kind := had.Kind.Name() != now.Kind.Name()
	if kind {
		out = append(out, Lack{Key: KeyKind, Label: "Agent", Had: had.Kind.Name(), Now: now.Kind.Name(), Keys: []string{"agent.command"}, Fresh: true})
	}
	if dirOf(had.Dir) != dirOf(now.Dir) {
		out = append(out, Lack{Key: KeyDir, Label: "Starts in", Had: dirOf(had.Dir), Now: dirOf(now.Dir), Keys: []string{"agent.dir"}, Fresh: true})
	}
	if had.Account != now.Account {
		out = append(out, accountLack(string(had.Account), string(now.Account)))
	}
	var sbLacks []sandbox.Change
	if had.Sandbox != now.Sandbox {
		hadSB, _ := sandbox.FromKey(had.Sandbox)
		nowSB, _ := sandbox.FromKey(now.Sandbox)
		sbLacks = sandbox.StartChanges(hadSB, nowSB)
	}
	for _, c := range sbLacks {
		l := Lack{Key: "sandbox:" + c.Label, Label: c.Label, Had: c.Before, Now: c.After, Keys: c.Keys}
		if len(c.Items) > 0 {
			names, words := make([]string, len(c.Items)), make([]string, len(c.Items))
			for i, it := range c.Items {
				names[i], words[i] = it.Name, it.Words
			}
			l.Label, l.Now, l.Items = AndWords(names), AndWords(words), true
		}
		out = append(out, l)
	}
	if !kind && !sameLines(had.Command, now.Command) {
		out = append(out, commandLacks(had.Command, now.Command, len(sbLacks) > 0, &out)...)
	}
	out = append(out, mcpLacks(had.MCP, now.MCP)...)
	return out
}

func sameLines(a, b []core.CommandLine) bool {
	return slices.EqualFunc(a, b, func(x, y core.CommandLine) bool {
		return core.CommandLineKey(x) == core.CommandLineKey(y) && x.Setting == y.Setting && x.Ephemeral == y.Ephemeral
	})
}

func dirOf(d string) string {
	if d = filepath.Clean(strings.TrimSpace(d)); d == "" {
		return "."
	}
	return d
}

func accountLack(had, now string) Lack {
	return Lack{Key: KeyAccount, Label: "Account", Had: had, Now: now, Keys: []string{"account", "accounts.*"}}
}

func commandLacks(had, now []core.CommandLine, sandboxLacks bool, lacks *[]Lack) []Lack {
	added, removed := core.CommandChanges(had, now)
	by := map[string][]string{}
	var order []string
	note := func(l core.CommandLine, sign string) {
		switch l.Setting {
		case core.CommandFromMCP, core.CommandFromTask:
			return
		case core.CommandFromSandboxing:
			if sandboxLacks {
				return
			}
		}
		if _, ok := by[l.Setting]; !ok {
			order = append(order, l.Setting)
		}
		by[l.Setting] = append(by[l.Setting], sign+l.Text)
	}
	for _, l := range added {
		note(l, "+ ")
	}
	for _, l := range removed {
		note(l, "− ")
	}
	var out []Lack
	for _, s := range order {
		words := lineWords(by[s])
		switch s {
		case core.CommandFromAccounts:
			if !slices.ContainsFunc(*lacks, func(l Lack) bool { return l.Key == KeyAccount }) {
				l := accountLack("", "")
				l.Now = words
				out = append(out, l)
			}
		case core.CommandFromAgents:
			out = append(out, Lack{Key: KeyCommand, Label: "Command", Now: words, Keys: []string{"agent.command", "sandbox.agent"}})
		case core.CommandFromEffort:
			out = append(out, Lack{Key: KeyEffort, Label: "Effort", Now: words, Keys: []string{"agent.effort"}})
		case core.CommandFromSandboxing:
			out = append(out, Lack{Key: KeyCommand + ":sandbox", Label: "The sandbox's command", Now: words, Keys: []string{"sandbox.runs-in", "sandbox.agent"}})
		case core.CommandFromAnalytics:
			now := "off"
			if strings.HasPrefix(by[s][0], "+ ") {
				now = "on"
			}
			out = append(out, Lack{Key: KeyCommand + ":analytics", Label: "Ask agents not to track", Now: now, Keys: []string{"analytics.ask_not_to_track"}})
		default:
			out = append(out, Lack{Key: KeyCommand + ":bento", Label: "bento's flags", Now: words})
		}
	}
	return out
}

func lineWords(lines []string) string {
	const shown = 2
	if len(lines) <= shown {
		return strings.Join(lines, " · ")
	}
	return strings.Join(lines[:shown], " · ") + " and " + strconv.Itoa(len(lines)-shown) + " more"
}

func mcpLacks(had, now []core.MCPServerUse) []Lack {
	if slices.EqualFunc(had, now, func(x, y core.MCPServerUse) bool {
		return x.Name == y.Name && x.Route == y.Route && x.Hash == y.Hash && x.Why == y.Why
	}) {
		return nil
	}
	on := func(x core.MCPServerUse) bool {
		r := mcp.Route(x.Route)
		return r != mcp.Off && r != mcp.NotHere
	}
	find := func(list []core.MCPServerUse, name string) (core.MCPServerUse, bool) {
		i := slices.IndexFunc(list, func(x core.MCPServerUse) bool { return x.Name == name })
		if i < 0 {
			return core.MCPServerUse{}, false
		}
		return list[i], true
	}
	var names []string
	for _, x := range slices.Concat(had, now) {
		if !slices.Contains(names, x.Name) {
			names = append(names, x.Name)
		}
	}
	var out []Lack
	for _, name := range names {
		h, inHad := find(had, name)
		n, inNow := find(now, name)
		switch {
		case inHad && inNow:
			if h.Route == n.Route && h.Hash == n.Hash {
				continue
			}
		case inHad && !on(h), inNow && !on(n):
			continue
		}
		out = append(out, Lack{Key: "mcp:" + name, Label: name, Had: routeWords(h, inHad), Now: routeWords(n, inNow),
			Keys: []string{"mcp.through", "mcp.servers." + name + ".through", "mac.server-reviews"}})
	}
	return out
}

func routeWords(x core.MCPServerUse, ok bool) string {
	if !ok {
		return "not used"
	}
	switch mcp.Route(x.Route) {
	case mcp.ThroughBento:
		return "through bento"
	case mcp.AsTheAgentHasIt:
		return "signed in by the agent"
	case mcp.Beside:
		return "beside the agent"
	case mcp.Off, mcp.NotHere, mcp.TurnedOff:
		return "off"
	}
	return x.Route
}

func Restartable(lacks []Lack) []Lack {
	return slices.DeleteFunc(slices.Clone(lacks), func(l Lack) bool { return l.Fresh })
}

func Names(lacks []Lack) string {
	var a []string
	for _, l := range lacks {
		if !slices.Contains(a, l.Label) {
			a = append(a, l.Label)
		}
	}
	return strings.Join(a, ", ")
}

func Holds(lacks []Lack, key string) bool {
	return slices.ContainsFunc(lacks, func(l Lack) bool {
		return slices.ContainsFunc(l.Keys, func(k string) bool { return keyMatch(k, key) || keyMatch(key, k) })
	})
}

func AndWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func keyMatch(pattern, key string) bool {
	p, k := spacefile.SplitPath(pattern), spacefile.SplitPath(key)
	if len(p) != len(k) {
		return false
	}
	for i := range p {
		if p[i] != "*" && p[i] != k[i] {
			return false
		}
	}
	return true
}

type Read struct {
	Kind    core.AgentKind
	Dir     string
	DirRead bool
	Command []core.CommandLine
	Plan    *mcp.SpacePlan
	Usual   core.NetworkMode
}

func Now(st *core.State, sp core.Space, wt core.Worktree, p core.Pane, had core.StartRecord, r Read) core.StartRecord {
	now := had
	if p.AgentPick == "" && r.Kind != "" {
		now.Kind = r.Kind
	}
	if r.DirRead {
		now.Dir = r.Dir
	}
	if acc, ok := st.StartsOn(p.ID, had.Kind, true); ok && had.Account != "" {
		now.Account = acc.ID
	}
	picked := p.SandboxPick != nil && *p.SandboxPick != sp.Sandbox.Type
	if r.Command != nil && p.AgentPick == "" && !picked && !slices.ContainsFunc(r.Command, func(l core.CommandLine) bool { return l.Text == "—" }) {
		now.Command = r.Command
		if p.Effort != "" {
			now.Command = slices.DeleteFunc(slices.Clone(now.Command), func(l core.CommandLine) bool { return l.Setting == core.CommandFromEffort })
		}
	}
	if !p.Sandbox.Unsandboxed {
		now.Sandbox = ""
		if sb := sandbox.ForPane(sp, p, r.Usual); sb.On() {
			now.Sandbox = sandbox.Key(sb)
		}
	}
	if r.Plan != nil && had.MCP != nil {
		elsewhere := wt.Path != sp.Path || dirOf(had.Dir) != "."
		now.MCP = nil
		if elsewhere {
			for _, x := range had.MCP {
				if x.Source == string(mcp.FromLocal) {
					now.MCP = append(now.MCP, x)
				}
			}
		}
		for _, x := range r.Plan.Uses {
			if elsewhere && x.Source == mcp.FromLocal {
				continue
			}
			use := core.MCPServerUse{Name: x.Name, Hash: x.Hash(), Source: string(x.Source), Route: string(x.Route), Why: x.Why}
			if mcp.Route(use.Route) == mcp.Off {
				if _, on := st.MCPConsented(sp.ID, wt.ID, use.Name, use.Hash); on {
					use.Route = string(mcp.ThroughBento)
				}
			}
			now.MCP = append(now.MCP, use)
		}
	}
	return now
}
