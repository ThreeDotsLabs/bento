package spacesettings

import (
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/phosphor"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spaceicon"
)

type Choice struct {
	Value, Label string
}

var choices = map[string][]Choice{
	"sandbox.runs-in":           {{"vm", "Private VM"}, {"docker", "Docker"}, {"mac", "Mac sandbox"}, {"none", "No sandbox"}},
	"sandbox.network":           {{"listed", "HTTPS and listed ports"}, {"no-local", "Internet"}, {"open", "Internet and your Mac's ports"}, {"host", "Host"}},
	"sandbox.docker":            {{"none", "None"}, {"socket", "Your Docker's socket"}},
	"sandbox.git":               {{"hidden", "Hidden"}, {"read-only", "Read-only"}, {"commit", "Commit"}},
	"sandbox.worktrees":         {{"hidden", "Hidden"}, {"read", "Read-only"}, {"write", "Read and write"}},
	"sandbox.home":              {{"none", "Nothing"}, {"shared", "Copy of ~/.claude"}, {"live", "~/.claude, live"}},
	"sandbox.skills":            {{"off", "Off"}, {"read", "Read-only"}, {"write", "Read and write"}},
	"sandbox.tools":             {{"off", "Off"}, {"space", "On"}, {"all", "On, and every other space known and seen"}},
	"sandbox.allow-sudo":        {{"false", "Off"}, {"true", "On"}},
	"sandbox.image.own-claude":  {{"false", "Off"}, {"true", "On"}},
	"mcp.through":               {{"bento", "bento"}, {"agent", "The agent"}},
	"mcp.servers.*.through":     {{"bento", "bento"}, {"agent", "The agent"}},
	"mcp.read-only":             ruleChoices,
	"mcp.not-marked":            ruleChoices,
	"mcp.destructive":           ruleChoices,
	"mcp.servers.*.read-only":   ruleChoices,
	"mcp.servers.*.not-marked":  ruleChoices,
	"mcp.servers.*.destructive": ruleChoices,
	"mcp.servers.*.tools.*":     ruleChoices,
	"colour":                    {{"auto", "Auto"}, {"blue", "Blue"}, {"indigo", "Indigo"}, {"purple", "Purple"}, {"magenta", "Magenta"}, {"pink", "Pink"}, {"orange", "Orange"}, {"brown", "Brown"}, {"teal", "Teal"}, {"mint", "Mint"}, {"forest", "Forest"}},
	"agent.effort":              {{"low", "Low"}, {"medium", "Medium"}, {"high", "High"}, {"xhigh", "Extra high"}, {"max", "Max"}},
	"mac.agent-tools":           {{"false", "Off"}, {"true", "On"}},
	"mac.scripts.*":             scriptChoices,
	"mac.scripts.*.*":           scriptChoices,
}

var scriptChoices = []Choice{{ScriptNever, "Doesn't run"}, {ScriptAsks, "Asks first"}, {ScriptAllowed, "Allowed"}}

var ruleChoices = []Choice{{"off", "Off"}, {"asks", "Asks"}, {"runs", "Runs"}}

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
	return listWords(strings.TrimSpace(text))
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

func (r Row) Takes(text string) string {
	if _, err := spacefile.ParseValue(text); err != nil {
		return err.Error()
	}
	if r.Key == "icon" {
		return iconTakes(text)
	}
	if vals := r.Values(); vals != nil && strings.TrimSpace(text) != "" && !slices.Contains(vals, word(r, text)) {
		return strings.TrimSpace(text) + " isn't one of its values: " + strings.Join(vals, ", ")
	}
	return ""
}

func (r Row) Page() string {
	k := r.Key
	switch {
	case k == "mac.github-reads":
		return "Tools and permissions"
	case k == core.NewWorktreesOnKey, k == "icon", k == "colour":
		return "Overview"
	case k == core.ForwardRulesKey:
		return "Sandbox"
	case k == "mac.script-consent", strings.HasPrefix(k, ScriptKeyPrefix):
		return "Runs on your Mac"
	case k == "mac.agent-tools", k == "mcp.through", strings.HasPrefix(k, "agent."), k == "run", k == "account", strings.HasPrefix(k, "accounts."):
		return "Agent"
	case strings.HasPrefix(k, "mcp."), k == "mac.server-reviews":
		return "Tools and permissions"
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

func (s *Space) DirectionWith(key, old, new string, runsIn []RunsIn) Direction {
	r, ok := Find(key)
	if !ok {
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
	d := r.Direction(old, new)
	if key != "agent.command" || d != Looser {
		return d
	}
	const k = "sandbox.runs-in"
	team, mine := s.Sides()
	typo := s.File.SandboxTypo() != nil
	if !(Around{Mine: mine, SandboxTypo: typo}).sandboxed(team[k]) {
		return d
	}
	for _, c := range runsIn {
		side := mine
		if c.Team {
			side = team
		}
		if strings.TrimSpace(c.Text) == "" {
			delete(side, k)
		} else {
			side[k] = c.Text
		}
	}
	if !(Around{Mine: mine, SandboxTypo: typo}).sandboxed(team[k]) {
		return d
	}
	return Neutral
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
