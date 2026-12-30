package spacesettings

import (
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/phosphor"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spaceicon"
)

type Choice struct {
	Value, Label string
}

var choices = map[string][]Choice{
	"sandbox.runs-in":            {{"vm", "Private VM"}, {"docker", "Docker"}, {"mac", "Mac sandbox"}, {"none", "No sandbox"}},
	"sandbox.network":            {{ListedAddresses, "HTTPS to listed addresses"}, {"listed", "HTTPS and listed ports"}, {"no-local", "Internet"}, {"open", "Internet and your Mac's ports"}, {"host", "Host"}},
	"sandbox.docker":             {{"none", "None"}, {"socket", macDockerWords}},
	"sandbox.git":                {{"hidden", "Hidden"}, {"read-only", "Read-only"}, {"commit", "Read and write"}},
	"sandbox.worktrees":          {{"hidden", "Hidden"}, {"read", "Read-only"}, {"write", "Read and write"}},
	"sandbox.home":               {{"none", "Nothing"}, {"shared", "Copy of ~/.claude"}, {"live", "~/.claude, live"}},
	"sandbox.skills":             {{"off", "Off"}, {"read", "Read-only"}, {"write", "Read and write"}},
	"sandbox.tools":              {{"off", "Off"}, {"space", "On"}, {"all", "On, and every other space known and seen"}},
	"sandbox.allow-sudo":         {{"false", "Off"}, {"true", "On"}},
	"sandbox.edits-and-commands": {{"ask", "Ask"}, {"allow", "Allow"}},
	"sandbox.image.own-claude":   {{"false", "Off"}, {"true", "On"}},
	"mcp.through":                {{"bento", "bento"}, {"agent", "The agent"}},
	"mcp.servers.*.through":      {{"bento", "bento"}, {"agent", "The agent"}},
	"mcp.read-only":              ruleChoices,
	"mcp.not-marked":             ruleChoices,
	"mcp.destructive":            ruleChoices,
	"mcp.servers.*.read-only":    ruleChoices,
	"mcp.servers.*.not-marked":   ruleChoices,
	"mcp.servers.*.destructive":  ruleChoices,
	"mcp.servers.*.tools.*":      ruleChoices,
	"colour":                     {{"auto", "Auto"}, {"blue", "Blue"}, {"indigo", "Indigo"}, {"purple", "Purple"}, {"magenta", "Magenta"}, {"pink", "Pink"}, {"orange", "Orange"}, {"brown", "Brown"}, {"teal", "Teal"}, {"mint", "Mint"}, {"forest", "Forest"}},
	"agent.effort":               {{"low", "Low"}, {"medium", "Medium"}, {"high", "High"}, {"xhigh", "Extra high"}, {"max", "Max"}},
	"mac.agent-tools":            {{"false", "Off"}, {"true", "On"}},
	core.RepoTrustKey:            {{core.RepoTrustRestricted, "Restricted"}, {core.RepoTrustTrusted, "Trusted"}},
	"mac.scripts.*":              scriptChoices,
	"mac.scripts.*.*":            scriptChoices,
}

const ListedAddresses = "{internet: listed-addresses}"

var scriptChoices = []Choice{{ScriptNever, "Doesn't run"}, {ScriptAsks, "Asks first"}, {ScriptAllowed, "Allowed"}}

var ruleChoices = []Choice{{"off", "Off"}, {"asks", "Ask"}, {"runs", "Allow"}}

func (r Row) Choices() []Choice { return choices[r.Key] }

func (r Row) Values() []string {
	var out []string
	for _, c := range r.Choices() {
		out = append(out, c.Value)
	}
	return out
}

func (r Row) ValueLabel(text string) string {
	if l, ok := macValueLabel(r.Key, text); ok {
		return l
	}
	if m, ok := spacefile.NetworkOf(text); ok && r.Key == "sandbox.network" {
		return sandbox.NetworkName(m)
	}
	w := word(r, text)
	for _, c := range r.Choices() {
		if c.Value == w {
			return c.Label
		}
	}
	if strings.TrimSpace(text) == "" {
		if r.Default != "" {
			return r.Default
		}
		return "not set"
	}
	if w, ok := sizeWords(r.Key, strings.TrimSpace(text)); ok {
		return w
	}
	if strings.HasPrefix(r.Key, "tools.") {
		return w
	}
	return listWords(strings.TrimSpace(text))
}

const (
	macDockerWords = "Your Docker's socket"
	vmDockerWords  = "The VM's own Docker"
)

func DockerLabel(label string, runs core.SandboxType) string {
	if runs == core.SandboxVM {
		return strings.Replace(label, macDockerWords, vmDockerWords, 1)
	}
	return strings.Replace(label, vmDockerWords, macDockerWords, 1)
}

func sizeWords(key, text string) (string, bool) {
	n, err := strconv.Atoi(text)
	switch {
	case err != nil:
		return "", false
	case strings.HasSuffix(key, "-mb"):
		return gbText(n), true
	case strings.HasSuffix(key, "-gb"):
		return strconv.Itoa(n) + " GB", true
	}
	return "", false
}

func (r Row) SizeRow() bool {
	return strings.HasSuffix(r.Key, "-mb") || strings.HasSuffix(r.Key, "-gb")
}

func listWords(text string) string {
	if !strings.HasPrefix(text, "[") {
		return text
	}
	var items []string
	if yaml.Unmarshal([]byte(text), &items) != nil || len(items) == 0 {
		return text
	}
	return strings.Join(items, ", ")
}

func PlainWords(text string) string {
	if !strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "{") {
		return text
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) != 1 {
		return text
	}
	if w := nodeWords(doc.Content[0]); w != "" {
		return w
	}
	return "none"
}

func nodeWords(n *yaml.Node) string {
	var parts []string
	switch n.Kind {
	case yaml.SequenceNode:
		sep := ", "
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				sep = " · "
			}
			parts = append(parts, nodeWords(c))
		}
		return strings.Join(parts, sep)
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			parts = append(parts, n.Content[i].Value+": "+nodeWords(n.Content[i+1]))
		}
		return strings.Join(parts, ", ")
	}
	return n.Value
}

func (r Row) Takes(text string) string {
	if _, err := spacefile.ParseValue(text); err != nil {
		return err.Error()
	}
	if r.Key == "icon" {
		return iconTakes(text)
	}
	if r.Key == "sandbox.network" {
		if _, ok := spacefile.NetworkOf(text); ok || strings.TrimSpace(text) == "" {
			return ""
		}
		words := slices.DeleteFunc(r.Values(), func(v string) bool { return strings.HasPrefix(v, "{") })
		return strings.TrimSpace(text) + " isn't one of its values: " + strings.Join(words, ", ") + ", or {internet: every-port|https|listed-addresses, mac-ports: true, local-network: true}"
	}
	if vals := r.Values(); vals != nil && strings.TrimSpace(text) != "" && !slices.Contains(vals, word(r, text)) {
		return strings.TrimSpace(text) + " isn't one of its values: " + strings.Join(vals, ", ")
	}
	return ""
}

func (r Row) Page() string {
	k := r.Key
	switch {
	case k == "mac.github-reads", k == GitHubWritesKey, k == ChangesKey:
		return core.PermissionsPageName
	case k == core.NewWorktreesOnKey, k == "icon", k == "colour":
		return "Overview"
	case k == core.ForwardRulesKey:
		return "Sandbox"
	case k == "mac.script-consent", strings.HasPrefix(k, ScriptKeyPrefix):
		return "Runs on your Mac"
	case k == "mac.agent-tools", k == "mcp.through", strings.HasPrefix(k, "agent."), k == "run", k == "run-name", k == "account", strings.HasPrefix(k, "accounts."):
		return "Agent"
	case strings.HasPrefix(k, "mcp."), k == "mac.server-reviews":
		return core.PermissionsPageName
	case strings.HasPrefix(k, "sandbox.image."), strings.HasPrefix(k, "tools."), strings.HasPrefix(k, "tool-updates."), k == "packages":
		return "Image and tools"
	case strings.HasPrefix(k, "worktree."):
		return "Worktrees"
	case strings.HasPrefix(k, "review."):
		return "Review"
	case k == "sandbox.setup", strings.HasPrefix(k, "sandbox.services."), strings.HasPrefix(k, "sandbox.secrets."):
		return "Runs on your Mac"
	}
	return "Sandbox"
}

func (s *Space) Direction(key, old, new string) Direction {
	return s.DirectionWith(key, old, new, nil)
}

type RunsIn struct {
	Team bool
	Text string
}

func (s *Space) DirectionWith(key, old, new string, _ []RunsIn) Direction {
	r, ok := Find(key)
	if !ok {
		if spacefile.SameValue(old, new) {
			return Neutral
		}
		return Looser
	}
	if r.Key == "sandbox.other-spaces.*" && key != "sandbox.other-spaces."+core.OtherSpacesEvery {
		every := ""
		if v, ok := s.Value("sandbox.other-spaces." + core.OtherSpacesEvery); ok {
			every = v.Text
		}
		if strings.TrimSpace(old) == "" {
			old = every
		}
		if strings.TrimSpace(new) == "" {
			new = every
		}
	}
	return r.Direction(old, new)
}

func iconTakes(text string) string {
	v := strings.TrimSpace(scriptText(text))
	if v == "" || v == spaceicon.Auto || v == spaceicon.Letters {
		return ""
	}
	if _, ok := phosphor.Lookup(v); ok {
		return ""
	}
	why := "Phosphor has no icon " + v + "; icon is auto, letters or a name from phosphoricons.com"
	if c := spaceicon.Closest(v); c != "" {
		why += ". Did you mean " + c + "?"
	}
	return why
}
