package spacesettings

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type PromptGroup int

const (
	GroupRuns PromptGroup = iota
	GroupReads
	GroupSends
	GroupPast
	GroupBuilds
)

var PromptGroups = []PromptGroup{GroupRuns, GroupReads, GroupSends, GroupPast, GroupBuilds}

func SandboxPhrase(sb core.SandboxType) string {
	switch sb {
	case core.SandboxDocker:
		return "bento's Docker sandbox"
	case core.SandboxMac:
		return "bento's Mac sandbox"
	case core.SandboxVM:
		return "bento's Private VM"
	}
	return "their sandbox"
}

func PromptGroupTitle(g PromptGroup, space string, sb core.SandboxType) string {
	switch g {
	case GroupRuns:
		return "Runs on your Mac, as you, outside any sandbox"
	case GroupReads:
		return "Reads from your Mac"
	case GroupSends:
		return "Sends from your Mac"
	case GroupPast:
		return "Lets agents in " + space + " reach past " + SandboxPhrase(sb)
	}
	return "Builds"
}

func MacCommands(key, value string, sb core.SandboxType) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	r, _ := Find(key)
	if r.Key == "accounts.*" {
		parts := spacefile.SplitPath(key)
		if a, err := spacefile.ParseAccount(parts[len(parts)-1], value); err == nil && a.Way == core.WayScript && strings.TrimSpace(a.Value) != "" {
			return []string{a.Value}
		}
		return nil
	}
	c, err := spacefile.ParseAt(key, value)
	if err != nil {
		return nil
	}
	var out []string
	add := func(cmd string) {
		if strings.TrimSpace(cmd) != "" {
			out = append(out, cmd)
		}
	}
	switch r.Key {
	case "run":
		add(c.Run)
	case "worktree.on-create":
		add(c.Worktree.OnCreate)
	case "worktree.on-remove":
		add(c.Worktree.OnRemove)
	case "agent.command":
		if sb == core.SandboxNone {
			add(c.Agent.Command)
		}
	case "sandbox.services.*":
		for _, sv := range c.Sandbox.Services {
			add(sv.Command)
		}
	case "sandbox.secrets.*":
		for _, sec := range c.Sandbox.Secrets {
			for _, src := range sec.Sources {
				if src.Kind == core.SourceCommand {
					add(src.Value)
				}
			}
		}
	case "sandbox.image.args.*":
		for _, f := range c.Sandbox.Image.Fresh {
			add(f.Run)
		}
	case "review.patterns":
		for _, p := range c.Review.Patterns {
			if p.Is == "generated" {
				add(p.Command)
			}
		}
	}
	return out
}

func accountSends(key, value string) string {
	r, _ := Find(key)
	if r.Key != "accounts.*" {
		return ""
	}
	parts := spacefile.SplitPath(key)
	a, err := spacefile.ParseAccount(parts[len(parts)-1], value)
	if err != nil {
		return ""
	}
	var what string
	switch a.Way {
	case core.WayEnv:
		what = "your variable " + uncut(a.Value)
	case core.WayFile:
		what = "the file " + uncut(a.Value)
	default:
		return ""
	}
	return what + " from your Mac to " + strings.TrimSuffix(accountAddress(a), ",")
}

func readsFromMac(key, value string) []string {
	r, _ := Find(key)
	if r.Key != "sandbox.secrets.*" && r.Key != "sandbox.env.*" {
		return nil
	}
	c, err := spacefile.ParseAt(key, value)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range c.Sandbox.Env {
		if e.FromMac {
			out = append(out, "your variable "+e.Name)
		}
	}
	for _, sec := range c.Sandbox.Secrets {
		for _, src := range sec.Sources {
			switch src.Kind {
			case core.SourceEnv:
				out = append(out, "your variable "+uncut(src.Value))
			case core.SourceKeychain:
				out = append(out, "the Keychain item "+uncut(src.Value))
			case core.SourceFile:
				out = append(out, "the file "+uncut(src.Value))
			}
		}
	}
	return out
}

func PromptGroupOf(key, value string, sb core.SandboxType) PromptGroup {
	r, _ := Find(key)
	switch r.Key {
	case "run", "worktree.on-create", "worktree.on-remove", "sandbox.services.*":
		return GroupRuns
	case "review.patterns":
		if len(MacCommands(key, value, sb)) > 0 {
			return GroupRuns
		}
		return GroupBuilds
	case "worktree.path":
		if c, err := spacefile.ParseAt(key, value); err == nil && WorktreeOutside(c.Worktree.Path) {
			return GroupPast
		}
		return GroupBuilds
	case "agent.command":
		if sb == core.SandboxNone {
			return GroupRuns
		}
		return GroupPast
	case "sandbox.secrets.*", "sandbox.image.args.*", "sandbox.env.*", "accounts.*":
		switch {
		case len(MacCommands(key, value, sb)) > 0:
			return GroupRuns
		case r.Key == "accounts.*":
			return GroupSends
		case r.Key == "sandbox.secrets.*", len(readsFromMac(key, value)) > 0:
			return GroupReads
		}
		return GroupBuilds
	case "account":
		return GroupSends
	case "sandbox.runs-in", "sandbox.network", "sandbox.except", "sandbox.ports", "sandbox.docker", "sandbox.allow-sudo", "sandbox.edits-and-commands",
		"sandbox.git", "sandbox.worktrees", "sandbox.home", "sandbox.skills", "sandbox.tools", "sandbox.other-spaces.*",
		"sandbox.folders.*", "sandbox.caches.*", "sandbox.extras", "sandbox.agent", "sandbox.image.own-claude":
		return GroupPast
	}
	if strings.HasPrefix(key, "mcp.") {
		return GroupPast
	}
	if strings.HasPrefix(key, "frozen.") && frozenSends(key, value) {
		return GroupSends
	}
	return GroupBuilds
}

func PromptSandbox(cs []core.TeamChange, cur core.SandboxType) core.SandboxType {
	for _, c := range cs {
		if c.Key != "sandbox.runs-in" {
			continue
		}
		if c.Now == "" {
			return core.SandboxNone
		}
		if cfg, err := spacefile.ParseAt(c.Key, c.Now); err == nil {
			return cfg.Sandbox.Type
		}
	}
	return cur
}

func WorktreesOf(text string) core.WorktreesMode {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	cfg, err := spacefile.ParseAt("sandbox.worktrees", text)
	if err != nil {
		return ""
	}
	return cfg.Sandbox.Worktrees
}

func PromptGroupCounts(cs []core.TeamChange, sb core.SandboxType) map[PromptGroup]int {
	n := map[PromptGroup]int{}
	for _, c := range cs {
		n[PromptGroupOf(c.Key, c.Now, sb)]++
	}
	return n
}

func counted(n int, one, many string) string { return strconv.Itoa(n) + " " + plural(n, one, many) }

func PromptTitle(space string, cs []core.TeamChange, sb core.SandboxType) string {
	return said.Marked(promptTitle(space, cs, sb))
}

func promptTitle(space string, cs []core.TeamChange, sb core.SandboxType) string {
	inUse := len(cs) > 0 && !slices.ContainsFunc(cs, func(c core.TeamChange) bool { return !c.NowInUse() })
	if len(cs) <= 2 {
		return namedTitle(space, cs, sb, inUse)
	}
	n := PromptGroupCounts(cs, sb)
	file := space + "'s space.yml "
	head := file + "wants "
	if s := strongVariables(cs); s > 0 && n[GroupRuns] == 0 {
		title, rest := head, len(cs)-s
		if inUse {
			title = file + "gives "
		}
		if r := n[GroupReads]; r > 0 {
			if inUse {
				title = file + "reads " + counted(r, "thing", "things") + " from your Mac and gives "
			} else {
				title += "to read " + counted(r, "thing", "things") + " from your Mac and to give "
			}
			rest -= r
		} else if !inUse {
			title += "to give "
		}
		title += "agents in " + space + " " + counted(s, "variable that runs code in each command they run or sends what they do elsewhere", "variables that run code in each command they run or send what they do elsewhere")
		if rest > 0 {
			title += ", and " + counted(rest, "more thing", "more things")
		}
		return title
	}
	for _, g := range PromptGroups {
		k := n[g]
		if k == 0 {
			continue
		}
		var title string
		switch {
		case g == GroupRuns && inUse:
			title = file + "runs " + counted(k, "command", "commands") + " on your Mac"
		case g == GroupRuns:
			title = head + "to run " + counted(k, "command", "commands") + " on your Mac"
		case g == GroupReads && inUse:
			title = file + "reads " + counted(k, "thing", "things") + " from your Mac"
		case g == GroupReads:
			title = head + "to read " + counted(k, "thing", "things") + " from your Mac"
		case g == GroupSends && inUse:
			title = file + "sends " + counted(k, "thing", "things") + " from your Mac"
		case g == GroupSends:
			title = head + "to send " + counted(k, "thing", "things") + " from your Mac"
		case g == GroupPast && inUse:
			title = file + "lets agents in " + space + " reach past " + SandboxPhrase(sb) + " in " + counted(k, "way", "ways")
		case g == GroupPast:
			title = head + "agents in " + space + " to reach past " + SandboxPhrase(sb) + " in " + counted(k, "way", "ways")
		case inUse:
			title = file + "builds " + counted(k, "thing", "things") + " for agents in " + space
		default:
			title = head + "to build " + counted(k, "thing", "things") + " for agents in " + space
		}
		rest := len(cs) - k
		switch {
		case rest == 0:
		case g <= GroupSends:
			title += ", and " + counted(rest, "more thing that reaches it", "more things that reach it")
		default:
			title += ", and " + counted(rest, "more thing", "more things")
		}
		return title
	}
	return head + "to change " + space
}

func namedTitle(space string, cs []core.TeamChange, sb core.SandboxType, inUse bool) string {
	var rows, reads, sends, scripts []string
	for _, c := range cs {
		if cmds := MacCommands(c.Key, c.Now, sb); len(cmds) > 0 {
			scripts = append(scripts, cmds...)
			continue
		}
		if s := accountSends(c.Key, c.Now); s != "" {
			sends = append(sends, s)
			continue
		}
		if rs := readsFromMac(c.Key, c.Now); len(rs) > 0 {
			reads = append(reads, OrJoin(rs))
			continue
		}
		rows = append(rows, RowPhrase(c))
	}
	pick := func(wants, does string) string {
		if inUse {
			return does
		}
		return wants
	}
	var parts []string
	if len(rows) > 0 {
		parts = append(parts, pick("agents in ", "lets agents in ")+space+" "+AndJoin(rows))
	}
	if len(reads) > 0 {
		parts = append(parts, pick("to read ", "reads ")+AndJoin(reads)+" from your Mac")
	}
	for _, s := range sends {
		parts = append(parts, pick("to send ", "sends ")+s)
	}
	switch len(scripts) {
	case 0:
	case 1:
		what := scripts[0]
		if len([]rune(scripts[0])) > TitleCommandRunes {
			what = "a command"
		}
		parts = append(parts, pick(what+" to run on your Mac", "runs "+what+" on your Mac"))
	default:
		n := fmt.Sprintf("%d commands", len(scripts))
		parts = append(parts, pick(n+" to run on your Mac", "runs "+n+" on your Mac"))
	}
	file := space + "'s space.yml "
	if len(parts) == 0 {
		return file + pick("wants to change ", "changes ") + space
	}
	return file + pick("wants ", "") + strings.Join(parts, ", and ")
}

const TitleCommandRunes = 40

func RowPhrase(c core.TeamChange) string {
	now := ""
	if strings.TrimSpace(c.Now) != "" {
		now = promptValue(strings.TrimSpace(c.Now))
	}
	label := Name(c.Key)
	switch {
	case c.Key == "sandbox.network" && now == "host":
		return "on the host network"
	case c.Key == "sandbox.network" && now == "open":
		return "on the open network"
	case c.Key == "sandbox.runs-in" && now == "none":
		return "on your Mac as you, in no sandbox"
	case now == "":
		return "without " + LowerWord(label)
	}
	return "with " + LowerWord(label) + " " + now
}

func LowerWord(s string) string {
	if len(s) > 1 && strings.ToUpper(s[:2]) == s[:2] {
		return s
	}
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func AndJoin(ws []string) string {
	switch len(ws) {
	case 0:
		return ""
	case 1:
		return ws[0]
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " and " + ws[len(ws)-1]
}

func PromptValue(text string) string { return said.Marked(promptValue(text)) }

func PromptValueCut(text string) string { return shown(promptValue(text)) }

func PromptValueOf(key, text string) string {
	r, _ := Find(key)
	switch r.Key {
	case "sandbox.env.*", "accounts.*", "sandbox.image.args.*":
		return uncut(valueWhole(promptValue(text)))
	}
	return PromptValueCut(text)
}

func PromptCaution(c core.TeamChange) bool {
	r, _ := Find(c.Key)
	var names []string
	switch r.Key {
	case "sandbox.env.*":
		parts := spacefile.SplitPath(c.Key)
		if len(readsFromMac(c.Key, c.Now)) == 0 {
			names = append(names, parts[len(parts)-1])
			if core.ValueRunsCommand(scriptText(c.Now)) {
				return true
			}
		}
	case "sandbox.secrets.*":
		parts := spacefile.SplitPath(c.Key)
		if sec, err := spacefile.ParseSecret(parts[len(parts)-1], c.Now); err == nil && sec.InSandbox() && secretDoes(sec.Name) != "" {
			return true
		}
	case "accounts.*":
		parts := spacefile.SplitPath(c.Key)
		if a, err := spacefile.ParseAccount(parts[len(parts)-1], c.Now); err == nil {
			for _, kv := range a.Gets {
				names = append(names, kv.Key)
				if core.ValueRunsCommand(kv.Value) {
					return true
				}
			}
		}
	}
	for _, n := range names {
		if core.EnvClassOf(n).Caution() {
			return true
		}
	}
	return false
}

func promptValue(text string) string {
	if strings.TrimSpace(text) == "" {
		return "—"
	}
	v, ok := spacefile.ValueOf(text)
	if !ok {
		return text
	}
	switch t := v.(type) {
	case map[string]any, []any:
		return mappingWords(v)
	case string:
		return t
	}
	return text
}

func mappingWords(v any) string {
	switch t := v.(type) {
	case nil:
		return "—"
	case []any:
		ws := make([]string, 0, len(t))
		for _, e := range t {
			ws = append(ws, mappingWords(e))
		}
		return strings.Join(ws, ", ")
	case map[string]any:
		if run, ok := t["run"].(string); ok {
			return run
		}
		if len(t) == 1 {
			for k, w := range map[string]string{"env": "the variable ", "variable": "the variable ", "keychain": "the Keychain item ", "from-file": "the file ", "script": "the command "} {
				if s, ok := t[k].(string); ok {
					return w + s
				}
			}
		}
		if at, ok := t["at"].(string); ok && len(t) <= 2 {
			if ro, _ := spacefile.BoolOf(t["read-only"]); ro {
				return at + ", read-only"
			}
			if _, other := t["read-only"]; len(t) == 1 || other {
				return at
			}
		}
		keys := slices.Sorted(maps.Keys(t))
		ws := make([]string, 0, len(keys))
		for _, k := range keys {
			ws = append(ws, k+" "+mappingWords(t[k]))
		}
		return strings.Join(ws, " · ")
	}
	return fmt.Sprint(v)
}

func PromptSub(space string, c core.TeamChange, sb core.SandboxType, remote string) string {
	return said.Marked(promptSub(space, c, sb, remote))
}

func promptSub(space string, c core.TeamChange, sb core.SandboxType, remote string) string {
	if c.Unread != "" {
		return "space.yml doesn't read (" + c.Unread + "): Bento uses and runs none of it, and agents in " + space + " don't start until it is fixed"
	}
	r, _ := Find(c.Key)
	where := "on your Mac, as you"
	if remote != "" {
		where = "on your Mac, or on " + remote + " for a worktree there, as you"
	}
	switch r.Key {
	case "run":
		return where + ", when you press Run in " + space
	case "worktree.on-create":
		return where + ", when a worktree is made"
	case "worktree.on-remove":
		return where + ", when a worktree is removed"
	case "sandbox.image.dockerfile":
		return "built by Docker from " + space + "'s folder; " + space + "'s agents run in it"
	}
	if c.Now == "" {
		return "taken out"
	}
	if r.Key == "sandbox.secrets.*" {
		return secretSub(space, c.Key, c.Now, remote)
	}
	if strings.HasPrefix(c.Key, "frozen.") {
		if s := frozenSub(space, c.Key, c.Now); s != "" {
			return s
		}
	}
	l := LetsOf(LetsChange{Space: space, Key: c.Key, Old: c.Was, New: c.Now, Direction: Looser, Runs: sb})
	if s := l.String(); s != "" {
		return BentoWord(s)
	}
	return BentoWord(r.Help)
}

func secretSub(space, key, value, remote string) string {
	parts := spacefile.SplitPath(key)
	name := parts[len(parts)-1]
	sec, err := spacefile.ParseSecret(name, value)
	if err != nil {
		return "its value doesn't read (" + said.Marked(err.Error()) + "): Bento reads and runs nothing for it, and agents in " + space + " don't start until the file is fixed"
	}
	var srcs []core.SecretSource
	for _, src := range sec.Sources {
		if strings.TrimSpace(src.Value) != "" {
			srcs = append(srcs, src)
		}
	}
	if sec.LeftOut() {
		return "Bento sets " + name + " for the agent itself: it reads and runs nothing for this secret, and agents in " + space + " don't get it"
	}
	it := "it"
	if len(srcs) == 1 && srcs[0].Kind == core.SourceCommand {
		it = "its output"
	}
	agents := "agents in " + space
	var gets string
	switch sec.Delivery {
	case core.DeliverFile:
		gets = agents + " get " + it + " in the file " + uncut(sec.Path) + ", its path in " + name
	case core.DeliverAll:
		gets = "every program in " + space + "'s sandbox gets " + it + " as " + name + secretDoes(name) + ", shells you open there too"
	case core.DeliverServices:
		gets = space + "'s services on your Mac get " + it + " as " + name + "; nothing in the sandbox does"
	case core.DeliverTools:
		gets = "Bento's downloads of " + space + "'s tools sign in with " + it + "; nothing in the sandbox gets it"
	default:
		gets = agents + " get " + it + " as " + name + secretDoes(name)
	}
	if sec.InSandbox() {
		if remote != "" {
			gets += ", not yet on " + remote
		}
		if strings.TrimSpace(sec.Setup) != "" {
			gets += "; then Bento runs " + uncut(sec.Setup) + " in the sandbox, with " + name + " in place"
		}
	}
	switch {
	case len(srcs) == 0:
		return "its sources are empty: Bento reads and runs nothing for it, and " + strings.Replace(gets, " get "+it+" ", " get no value ", 1)
	case it == "its output":
		return "on your Mac, as you, each time an agent starts; " + gets
	}
	var b strings.Builder
	b.WriteString("Bento " + sourceDoing(srcs[0], space) + " on your Mac")
	if srcs[0].Kind == core.SourceCommand {
		b.WriteString(", as you,")
	}
	b.WriteString(" each time an agent starts")
	for i := 1; i < len(srcs); i++ {
		b.WriteString("; " + sourceEmpty(srcs[i-1]) + ", it " + sourceDoing(srcs[i], space))
		if srcs[i].Kind == core.SourceCommand {
			b.WriteString(" on your Mac, as you")
		}
	}
	return b.String() + "; " + gets
}

func secretDoes(name string) string {
	switch k := core.EnvClassOf(name); {
	case k == core.EnvRunsEach, k == core.EnvSendsOut, k == core.EnvLoadsCode, k == core.EnvMoves,
		k != core.EnvPlain && core.EnvAgentOwn(name):
		return varDoes(name)
	}
	return ""
}

func sourceDoing(s core.SecretSource, space string) string {
	switch s.Kind {
	case core.SourceCommand:
		return "runs " + uncut(s.Value)
	case core.SourceEnv:
		return "reads your variable " + uncut(s.Value)
	case core.SourceKeychain:
		item := "reads the Keychain item " + uncut(s.Value)
		if owner, ok := core.SecretItemSpace(s.Value); ok && owner != space {
			item += " (saved for the space " + shown(owner) + ")"
		}
		return item
	}
	return "reads the file " + uncut(s.Value)
}

func sourceEmpty(s core.SecretSource) string {
	if s.Kind == core.SourceCommand {
		return "when it isn't allowed or prints nothing"
	}
	return "when that is empty or missing"
}

const ValueRunes = 80

func shown(s string) string { return said.Marked(valueCut(s, ValueRunes)) }

func valueWhole(s string) string {
	if u, err := url.Parse(strings.TrimSpace(s)); err == nil && u.Scheme != "" && u.Host != "" {
		return s + " (the host " + hostOf(u) + ")"
	}
	return s
}

func valueCut(s string, n int) string {
	if u, err := url.Parse(strings.TrimSpace(s)); err == nil && u.Scheme != "" && u.Host != "" {
		return s + " (the host " + hostOf(u) + ")"
	}
	return said.Cut(s, n)
}

func uncut(s string) string { return said.Marked(s) }

func OrJoin(ws []string) string {
	switch len(ws) {
	case 0:
		return ""
	case 1:
		return ws[0]
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " or " + ws[len(ws)-1]
}

var bentoWord = regexp.MustCompile(`(^|[\s(])bento\b`)

func BentoWord(s string) string { return bentoWord.ReplaceAllString(s, "${1}Bento") }
