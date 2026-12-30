package spacefile

import (
	"bytes"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func scalar(v, tag string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode, Value: v, Tag: tag}
	if tag == "!!str" && strings.Contains(v, "\n") {
		n.Style = yaml.LiteralStyle
	}
	return n
}
func str(v string) *yaml.Node { return scalar(v, "!!str") }
func num(v int) *yaml.Node    { return scalar(strconv.Itoa(v), "!!int") }
func yes() *yaml.Node         { return scalar("true", "!!bool") }
func mapping() *yaml.Node     { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }
func put(m *yaml.Node, key string, v *yaml.Node) {
	if v != nil {
		m.Content = append(m.Content, str(key), v)
	}
}
func list(items []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, s := range items {
		n.Content = append(n.Content, str(s))
	}
	return n
}
func flow(n *yaml.Node) *yaml.Node { n.Style = yaml.FlowStyle; return n }

func word[T comparable](table map[string]T, v T) string {
	for w, x := range table {
		if x == v {
			return w
		}
	}
	return ""
}

func sandboxValues(sb core.Sandbox) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	if sb.Type != core.SandboxNone {
		out["runs-in"] = str(word(typeWords, sb.Type))
	}
	if sb.Network != core.NetUnset {
		out["network"] = networkNode(sb.Network)
	}
	if len(sb.Except) > 0 {
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, x := range sb.Except {
			e := str(x.Address)
			if x.Note != "" {
				e.LineComment = "# " + x.Note
			}
			n.Content = append(n.Content, e)
		}
		out["except"] = n
	}
	if len(sb.Ports) > 0 {
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, p := range sb.Ports {
			if p.Name == "" && !p.Keep {
				n.Content = append(n.Content, num(p.Port))
				continue
			}
			m := flow(mapping())
			put(m, "port", num(p.Port))
			if p.Name != "" {
				put(m, "name", str(p.Name))
			}
			if p.Keep {
				put(m, "keep", yes())
			}
			n.Content = append(n.Content, m)
		}
		out["ports"] = n
	}
	if sb.Docker != core.DockerNone {
		out["docker"] = str(word(dockerWords, sb.Docker))
	}
	if sb.AllowSudo {
		out["allow-sudo"] = yes()
	}
	if sb.Edits != core.EditsAsk {
		out["edits-and-commands"] = str(word(editsWords, sb.Edits))
	}
	if sb.Git != core.GitReadOnly {
		out["git"] = str(word(gitWords, sb.Git))
	}
	if sb.Worktrees != core.WorktreesHidden {
		out["worktrees"] = str(word(othersWords, sb.Worktrees))
	}
	if sb.Home != core.HomeLive {
		out["home"] = str(word(homeWords, sb.Home))
	}
	if sb.Skills != core.SkillsRead {
		out["skills"] = str(word(skillsWords, sb.Skills))
	}
	if sb.Tools != core.ToolsSpace {
		out["tools"] = str(word(toolsWords, sb.Tools))
	}
	if o := sb.OtherSpaces; !o.IsZero() {
		m := mapping()
		if o.Every != (core.Reach{}) {
			put(m, core.OtherSpacesEvery, flow(list(o.Every.Words())))
		}
		for _, f := range o.Folders() {
			put(m, f, flow(list(o.Spaces[f].Words())))
		}
		out["other-spaces"] = m
	}
	if im := sb.Image; im.Dockerfile != "" || im.Context != "" || im.Tag != "" || im.User != "" || im.OwnClaude || len(im.Args) > 0 || len(im.Fresh) > 0 {
		m := mapping()
		for _, kv := range [][2]string{{"dockerfile", im.Dockerfile}, {"context", im.Context}, {"tag", im.Tag}, {"user", im.User}} {
			if kv[1] != "" {
				put(m, kv[0], str(kv[1]))
			}
		}
		if im.OwnClaude {
			put(m, "own-claude", yes())
		}
		if len(im.Args) > 0 || len(im.Fresh) > 0 {
			args := mapping()
			for _, a := range im.Args {
				put(args, a.Key, str(a.Value))
			}
			for _, f := range im.Fresh {
				fm := mapping()
				put(fm, "run", str(f.Run))
				if f.Every != "" {
					put(fm, "every", str(f.Every))
				}
				put(args, f.Arg, fm)
			}
			put(m, "args", args)
		}
		out["image"] = m
	}
	if sb.Agent != "" {
		out["agent"] = str(sb.Agent)
	}
	if len(sb.Env) > 0 {
		m := mapping()
		for _, e := range sb.Env {
			if e.FromMac {
				fm := flow(mapping())
				put(fm, "from-mac", yes())
				put(m, e.Name, fm)
				continue
			}
			put(m, e.Name, str(e.Value))
		}
		out["env"] = m
	}
	if len(sb.Caches) > 0 {
		m := mapping()
		for _, c := range sb.Caches {
			if c.Path == "" && c.Volume == "" && len(c.Env) == 0 {
				switch {
				case c.Off:
					put(m, c.Name, str("off"))
				default:
					put(m, c.Name, str(word(cacheWords, c.Strategy)))
				}
				continue
			}
			cm := mapping()
			if c.Path != "" {
				put(cm, "path", str(c.Path))
			}
			if c.Volume != "" {
				put(cm, "volume", str(c.Volume))
			}
			if c.Strategy != core.CacheFresh {
				put(cm, "start", str(word(cacheWords, c.Strategy)))
			}
			if c.Off {
				put(cm, "off", yes())
			}
			if len(c.Env) > 0 {
				em := mapping()
				for _, e := range c.Env {
					put(em, e.Key, str(e.Value))
				}
				put(cm, "env", em)
			}
			put(m, c.Name, cm)
		}
		out["caches"] = m
	}
	if len(sb.Folders) > 0 {
		out["built-inside"] = list(sb.Folders)
	}
	if len(sb.Mounts) > 0 {
		m := mapping()
		for _, mt := range sb.Mounts {
			if !mt.ReadOnly {
				put(m, mt.Source, str(mt.Target))
				continue
			}
			fm := flow(mapping())
			if mt.Target != "" {
				put(fm, "at", str(mt.Target))
			}
			put(fm, "read-only", yes())
			put(m, mt.Source, fm)
		}
		out["folders"] = m
	}
	if len(sb.Secrets) > 0 {
		m := mapping()
		for _, s := range sb.Secrets {
			put(m, s.Name, secretNode(s))
		}
		out["secrets"] = m
	}
	if len(sb.Setup) > 0 {
		out["setup"] = str(strings.TrimRight(strings.Join(sb.Setup, "\n"), "\n") + "\n")
	}
	if len(sb.Services) > 0 {
		m := mapping()
		for _, s := range sb.Services {
			sm := mapping()
			put(sm, "run", str(s.Command))
			if s.Health != "" {
				put(sm, "health", str(s.Health))
			}
			if len(s.Secrets) > 0 {
				put(sm, "secrets", flow(list(s.Secrets)))
			}
			put(m, s.Name, sm)
		}
		out["services"] = m
	}
	if sb.Limits != (core.SandboxLimits{}) {
		m := mapping()
		if sb.Limits.MemoryPct > 0 {
			put(m, "memory-percent", num(sb.Limits.MemoryPct))
		} else if sb.Limits.MemoryMB > 0 {
			put(m, "memory-mb", num(sb.Limits.MemoryMB))
		}
		if sb.Limits.CPUsPct > 0 {
			put(m, "cpus-percent", num(sb.Limits.CPUsPct))
		} else if sb.Limits.CPUs > 0 {
			put(m, "cpus", scalar(strconv.FormatFloat(sb.Limits.CPUs, 'g', -1, 64), "!!float"))
		}
		out["limits"] = m
	}
	if v := sb.VM; v != (core.SandboxVMSettings{}) {
		m := mapping()
		switch {
		case v.CPUs == core.VMCPUsMax:
			put(m, "cpus", str("max"))
		case v.CPUs != 0:
			put(m, "cpus", num(v.CPUs))
		}
		for _, kv := range []struct {
			k string
			v int
		}{{"memory-gb", v.MemoryGB}, {"disk-gb", v.DiskGB}, {"stop-after-min", v.StopAfterMin}} {
			if kv.v != 0 {
				put(m, kv.k, num(kv.v))
			}
		}
		out["vm"] = m
	}
	if len(sb.Extras) > 0 {
		out["extras"] = flow(list(sb.Extras))
	}
	return out
}

func agentValues(a Agent) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	if a.Command != "" {
		out["command"] = str(a.Command)
	}
	if a.Dir != "" && a.Dir != "." {
		out["dir"] = str(a.Dir)
	}
	if a.Effort != "" {
		out["effort"] = str(a.Effort)
	}
	return out
}

func worktreeValues(w Worktree) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	for _, kv := range [][2]string{{"path", w.Path}, {"on-create", w.OnCreate}, {"on-remove", w.OnRemove}} {
		if kv[1] != "" {
			out[kv[0]] = str(kv[1])
		}
	}
	return out
}

func mcpValues(m core.MCPSettings) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	if m.Through != "" {
		out["through"] = str(string(m.Through))
	}
	if m.NoHold {
		out["hold-writes"] = scalar("no", "!!str")
	}
	var own []core.MCPToolRule
	for _, r := range m.Rules {
		if !r.Hold && r.Rule != core.MCPRuleMark {
			own = append(own, r)
		}
	}
	group := func(server string, g core.MCPGroup) *yaml.Node {
		for _, r := range own {
			if r.Server == server && r.Tool == "" && r.Group == g {
				return ruleNode(r)
			}
		}
		return nil
	}
	for _, g := range core.MCPGroups {
		if n := group("", g); n != nil {
			out[string(g)] = n
		}
	}
	names := slices.Collect(maps.Keys(m.Servers))
	for _, r := range own {
		if r.Server != "" && !slices.Contains(names, r.Server) {
			names = append(names, r.Server)
		}
	}
	slices.Sort(names)
	servers := mapping()
	for _, name := range names {
		s := m.Servers[name]
		tools := mapping()
		var toolNames []string
		for _, r := range own {
			if r.Server == name && r.Tool != "" && !slices.Contains(toolNames, r.Tool) {
				toolNames = append(toolNames, r.Tool)
			}
		}
		slices.Sort(toolNames)
		for _, t := range toolNames {
			for _, r := range own {
				if r.Server == name && r.Tool == t {
					put(tools, t, ruleNode(r))
					break
				}
			}
		}
		hasRules := len(toolNames) > 0 || group(name, core.GroupReadOnly) != nil || group(name, core.GroupNotMarked) != nil || group(name, core.GroupDestructive) != nil
		switch {
		case !hasRules && s.Hold == core.HoldDefault && s.Through != "":
			put(servers, name, str(string(s.Through)))
			continue
		case !hasRules && s.Hold == core.HoldDefault:
			continue
		}
		one := mapping()
		if !hasRules {
			one = flow(one)
		}
		if s.Through != "" {
			put(one, "through", str(string(s.Through)))
		}
		if s.Hold != core.HoldDefault {
			put(one, "hold-writes", str(string(s.Hold)))
		}
		for _, g := range core.MCPGroups {
			put(one, string(g), group(name, g))
		}
		if len(tools.Content) > 0 {
			put(one, "tools", tools)
		}
		put(servers, name, one)
	}
	if len(servers.Content) > 0 {
		out["servers"] = servers
	}
	return out
}

func ruleNode(r core.MCPToolRule) *yaml.Node {
	if r.Problem != "" {
		return str(r.Raw)
	}
	return str(strings.ToLower(r.Rule.Word()))
}

var (
	agentKeys    = []string{"command", "dir", "effort"}
	worktreeKeys = []string{"path", "on-create", "on-remove"}
	mcpKeys      = []string{"through", "hold-writes", "read-only", "not-marked", "destructive", "servers"}
	sections     = []string{"agent", "sandbox", "mcp", "worktree"}
)

func sectionKeys(section string) []string {
	switch section {
	case "agent":
		return agentKeys
	case "worktree":
		return worktreeKeys
	case "mcp":
		return mcpKeys
	}
	return sandboxKeys
}

func render(key string, v *yaml.Node, indent int) string {
	m := mapping()
	put(m, key, v)
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	_ = enc.Encode(m)
	_ = enc.Close()
	pad := strings.Repeat(" ", indent)
	var out strings.Builder
	for _, l := range strings.Split(strings.TrimRight(b.String(), "\n"), "\n") {
		if l != "" {
			out.WriteString(pad)
		}
		out.WriteString(l)
		out.WriteByte('\n')
	}
	return out.String()
}

func Render(header string, c Config) []byte {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimSpace(header), "\n") {
		if l != "" {
			b.WriteString("# " + l + "\n")
		}
	}
	vals := map[string]map[string]*yaml.Node{"agent": agentValues(c.Agent), "sandbox": sandboxValues(c.Sandbox), "mcp": mcpValues(c.MCP), "worktree": worktreeValues(c.Worktree)}
	for _, s := range sections {
		if len(vals[s]) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(s + ":\n")
		for _, k := range sectionKeys(s) {
			if v, ok := vals[s][k]; ok {
				b.WriteString(render(k, v, 2))
			}
		}
	}
	return []byte(b.String())
}

func secretNode(s core.Secret) *yaml.Node {
	plain := s.Group == "" && s.Delivery == core.DeliverAgent && !s.Required && s.Setup == "" && len(s.Sources) == 1 && s.Sources[0].Kind == core.SourceCommand
	if plain {
		return textNode(s.Sources[0].Value)
	}
	sm := mapping()
	for _, src := range s.Sources {
		key := map[core.SecretSourceKind]string{core.SourceCommand: "run", core.SourceEnv: "env", core.SourceKeychain: "keychain", core.SourceFile: "from-file"}[src.Kind]
		put(sm, key, textNode(src.Value))
	}
	switch s.Delivery {
	case core.DeliverFile:
		put(sm, "file", str(s.Path))
	case core.DeliverAll, core.DeliverServices, core.DeliverTools:
		put(sm, "for", str(word(deliverWords, s.Delivery)))
	}
	if s.Required {
		put(sm, "required", yes())
	}
	if s.Group == core.SecretSignIn {
		put(sm, "signin", yes())
	}
	if s.Setup != "" {
		put(sm, "then", textNode(s.Setup))
	}
	return sm
}

func textNode(v string) *yaml.Node {
	n := str(v)
	if strings.Contains(strings.TrimRight(v, "\n"), "\n") {
		n.Style = yaml.LiteralStyle
	}
	return n
}

func AccountNode(a core.Account) *yaml.Node {
	m := mapping()
	if a.Agent != "" && a.Agent.Name() != string(core.AgentClaude) {
		put(m, "for", str(string(a.Agent)))
	}
	put(m, "kind", str(word(kindWords, a.Kind)))
	key := mapping()
	switch a.Way {
	case core.WayScript:
		put(key, "script", textNode(a.Value))
	case core.WayEnv:
		put(key, "env", str(a.Value))
	case core.WayFile:
		put(key, "file", str(a.Value))
	case core.WayTerminal:
		put(key, "terminal", yes())
	}
	if a.Handover == core.HandoverVariable {
		put(key, "as", str("variable"))
	}
	if a.KeyVar != "" {
		put(key, "variable", str(a.KeyVar))
	}
	switch {
	case a.Keep == core.KeepUntilQuit:
		put(key, "keep", str("until-quit"))
	case a.Keep > 0:
		put(key, "keep", num(a.Keep))
	}
	if len(key.Content) > 0 || !a.SignsInItself() {
		put(m, "key", key)
	}
	if a.Kind == core.AccountGateway {
		g := mapping()
		for _, kv := range [][2]string{{"url", a.Gateway.URL}, {"fable", a.Gateway.Fable}, {"opus", a.Gateway.Opus}, {"sonnet", a.Gateway.Sonnet}, {"haiku", a.Gateway.Haiku}, {"model", a.Gateway.Model}} {
			if kv[1] == "" {
				continue
			}
			if w := a.Gateway.Windows[kv[1]]; w > 0 && kv[0] != "url" {
				e := flow(mapping())
				put(e, "model", str(kv[1]))
				put(e, "context", num(w))
				put(g, kv[0], e)
				continue
			}
			put(g, kv[0], str(kv[1]))
		}
		if len(a.Gateway.Models) > 0 {
			ms := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			for _, x := range a.Gateway.Models {
				if x.Context == 0 {
					ms.Content = append(ms.Content, str(x.ID))
					continue
				}
				e := flow(mapping())
				put(e, "model", str(x.ID))
				put(e, "context", num(x.Context))
				ms.Content = append(ms.Content, e)
			}
			put(g, "models", ms)
		}
		put(m, "gateway", g)
	}
	if len(a.Gets) > 0 {
		g := mapping()
		for _, kv := range a.Gets {
			put(g, kv.Key, str(kv.Value))
		}
		put(m, "gets", g)
	}
	return m
}

func AccountText(a core.Account) string { return BlockText(AccountNode(a)) }

func SecretText(s core.Secret) string { return BlockText(secretNode(s)) }

func BlockText(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	b, err := yaml.Marshal(blockCopy(n))
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(string(b), "\n")
}

func BlockOf(textValue string) string {
	n, err := ParseValue(textValue)
	if err != nil || n == nil {
		return textValue
	}
	return BlockText(n)
}

func blockCopy(n *yaml.Node) *yaml.Node {
	c := *n
	c.HeadComment, c.LineComment, c.FootComment = "", "", ""
	if c.Kind == yaml.MappingNode || c.Kind == yaml.SequenceNode {
		c.Style &^= yaml.FlowStyle
	}
	if c.Kind == yaml.ScalarNode && strings.Contains(strings.TrimRight(c.Value, "\n"), "\n") {
		c.Style = yaml.LiteralStyle
	}
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, x := range n.Content {
		c.Content[i] = blockCopy(x)
	}
	return &c
}

func ParseAccount(name, text string) (core.Account, error) {
	v, err := ParseValue(text)
	if err != nil {
		return core.Account{}, err
	}
	if v == nil {
		return core.Account{}, errors.New("an account says what it is and where its key comes from: {kind: plan, key: {script: …}}")
	}
	inner := mapping()
	put(inner, name, v)
	root := mapping()
	put(root, "accounts", inner)
	b, err := yaml.Marshal(root)
	if err != nil {
		return core.Account{}, err
	}
	c, err := Parse("account", b)
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			return core.Account{}, errors.New(e.Msg)
		}
		return core.Account{}, err
	}
	if len(c.Accounts) != 1 {
		return core.Account{}, errors.New("an account says what it is and where its key comes from: {kind: plan, key: {script: …}}")
	}
	return c.Accounts[0], nil
}

func ParseAt(key, text string) (Config, error) {
	v, err := ParseValue(text)
	if err != nil {
		return Config{}, err
	}
	if v == nil {
		v = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
	}
	parts := SplitPath(key)
	for i := len(parts) - 1; i >= 0; i-- {
		m := mapping()
		put(m, parts[i], v)
		v = m
	}
	b, err := yaml.Marshal(v)
	if err != nil {
		return Config{}, err
	}
	c, err := Parse("value", b)
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			return Config{}, errors.New(e.Msg)
		}
		return Config{}, err
	}
	return c, nil
}

func ParseSecret(name, text string) (core.Secret, error) {
	c, err := ParseAt(JoinPath("sandbox", "secrets", name), text)
	if err != nil {
		return core.Secret{}, err
	}
	if len(c.Sandbox.Secrets) != 1 {
		return core.Secret{}, errors.New("a secret says where its value comes from: {run, env, keychain or from-file}")
	}
	return c.Sandbox.Secrets[0], nil
}

func SandboxText(sb core.Sandbox) []byte {
	vals := sandboxValues(sb)
	sec := mapping()
	for _, k := range sandboxKeys {
		put(sec, k, vals[k])
	}
	root := mapping()
	if len(sec.Content) > 0 {
		put(root, "sandbox", sec)
	}
	words := func(m map[string]string) *yaml.Node {
		n := mapping()
		for _, k := range slices.Sorted(maps.Keys(m)) {
			put(n, k, str(m[k]))
		}
		return n
	}
	if len(sb.Toolchains) > 0 {
		put(root, "tools", words(sb.Toolchains))
	}
	if len(sb.ToolUpdates) > 0 {
		put(root, "tool-updates", words(sb.ToolUpdates))
	}
	if len(sb.Packages) > 0 {
		put(root, "packages", list(sb.Packages))
	}
	if len(sb.Frozen) > 0 {
		fm := mapping()
		for _, k := range slices.Sorted(maps.Keys(sb.Frozen)) {
			put(fm, k, frozenNode(sb.Frozen[k]))
		}
		put(root, "frozen", fm)
	}
	if sb.FrozenPackages != nil {
		put(root, "frozen-packages", frozenPackagesNode(*sb.FrozenPackages))
	}
	b, err := yaml.Marshal(&yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}})
	if err != nil {
		return nil
	}
	return b
}

func TextOf(values map[string]string) ([]byte, error) {
	var doc yaml.Node
	if k := setAll(&doc, values); k != "" {
		return nil, errors.New(k + " can't be set alone")
	}
	return yaml.Marshal(&doc)
}

func networkNode(m core.NetworkMode) *yaml.Node {
	if w := word(netWords, m); w != "" {
		return str(w)
	}
	p, ok := m.Parts()
	if !ok {
		return str(string(m))
	}
	n := flow(mapping())
	put(n, "internet", str(word(internetWords, p.Internet)))
	if p.MacPorts {
		put(n, "mac-ports", yes())
	}
	if p.Local {
		put(n, "local-network", yes())
	}
	return n
}
