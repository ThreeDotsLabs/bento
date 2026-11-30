package spacesettings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Lets struct {
	Who  string
	What string
	Not  string
}

func (l Lets) String() string {
	if l.What == "" {
		return ""
	}
	s := l.Who + " " + l.What
	if l.Not != "" {
		sep := "; "
		for _, w := range []string{"nothing ", "not ", "never "} {
			if strings.HasPrefix(l.Not+" ", w) {
				sep = ", "
			}
		}
		s += sep + l.Not
	}
	return s
}

const ShortRunes = 48

func (l Lets) Short(space string) string {
	if l.Who != agentsIn(space) {
		return ""
	}
	if len([]rune(l.What)) <= ShortRunes {
		return l.What
	}
	cut := len(l.What)
	for _, sep := range []string{": ", ", "} {
		if i := strings.Index(l.What, sep); i > 0 && i < cut {
			cut = i
		}
	}
	return l.What[:cut]
}

type LetsChange struct {
	Space     string
	Key       string
	Old, New  string
	Direction Direction
	Runs      core.SandboxType
}

func LetsOf(c LetsChange) Lets {
	r, ok := Find(c.Key)
	if !ok || c.Direction == Neutral {
		return Lets{}
	}
	parts := spacefile.SplitPath(c.Key)
	name := parts[len(parts)-1]
	agents := agentsIn(c.Space)
	looser := c.Direction == Looser
	switch r.Key {
	case "agent.command":
		return commandLets(c, r)
	case "sandbox.agent":
		if !looser {
			return Lets{}
		}
		return Lets{"new agents in " + c.Space, "start with " + quoteCmd(scriptText(c.New)) + " inside their sandbox, over Command", ""}
	case "run":
		if !looser {
			return Lets{}
		}
		return Lets{"bento", "runs " + quoteCmd(scriptText(c.New)) + " on your Mac when you press Run in " + c.Space + ", in the active worktree", ""}
	case "accounts.*":
		if !looser {
			return Lets{}
		}
		return Lets{"bento", "runs account " + name + "'s key script on your Mac for agents in " + c.Space, ""}
	case "sandbox.runs-in":
		return runsInLets(agents, word(r, c.Old), word(r, c.New), looser)
	case "sandbox.network":
		return networkLets(agents, word(r, c.Old), word(r, c.New), looser, c.Runs)
	case "sandbox.except":
		return exceptLets(agents, c.Old, c.New, looser)
	case "sandbox.ports":
		return portsLets(agents, c.Old, c.New, looser)
	case "sandbox.docker":
		if !looser {
			return Lets{agents, "no longer reach a Docker engine", ""}
		}
		if c.Runs == core.SandboxVM {
			return Lets{agents, "run Docker on the VM's own engine: docker, compose and tests that start containers work", "never your Mac's"}
		}
		return Lets{agents, "control your Docker engine, which can mount any folder on your Mac: the same as no sandbox for what they do with Docker", ""}
	case "sandbox.allow-sudo":
		if !looser {
			return Lets{agents, "no longer run sudo inside their container", ""}
		}
		return Lets{agents, "run as root (sudo) inside their container", "never on your Mac"}
	case "sandbox.git":
		return gitLets(agents, word(r, c.New), looser, c.Runs)
	case "sandbox.main-checkout":
		return mainCheckoutLets(agents, word(r, c.New), looser)
	case "sandbox.worktrees":
		return worktreesLets(agents, word(r, c.New), looser)
	case "sandbox.home":
		return homeLets(agents, word(r, c.New), looser)
	case "sandbox.skills":
		return skillsLets(agents, word(r, c.New), looser)
	case "sandbox.tools":
		return toolsLets(agents, c.Space, word(r, c.New), looser)
	case "sandbox.other-spaces.*":
		return otherSpacesLets(agents, name, c.Old, c.New)
	case "sandbox.env.*":
		return envLets(agents, name, c.New, looser)
	case "sandbox.folders.*":
		return folderLets(agents, name, c.New, looser)
	case "sandbox.secrets.*":
		if !looser {
			return Lets{agents, "no longer get the secret " + name, ""}
		}
		return Lets{agents, "get the secret " + name + ": its value goes to your Keychain and the file names the item", "the Concierge never sees it"}
	case "sandbox.setup":
		return setupLets(c)
	case "sandbox.services.*":
		if !looser {
			return Lets{}
		}
		return Lets{"bento", "starts " + quoteCmd(scriptText(serviceRun(c.New))) + " on your Mac, as you, when agents in " + c.Space + " need " + name + " and it doesn't answer", ""}
	case "sandbox.extras":
		return extrasLets(agents, c.Old, c.New, looser)
	case "sandbox.caches.*":
		return cacheLets(agents, name, c.New, looser)
	case "packages":
		added, gone := listDiff(c.Old, c.New)
		if looser && len(added) > 0 {
			return Lets{agents, "get " + plural(len(added), "the apt package", "the apt packages") + " " + andList(added) + ", installed as root when the image is built", ""}
		}
		if !looser && len(gone) > 0 {
			return Lets{agents, "no longer get " + andList(gone) + " in their image", ""}
		}
	case "sandbox.image.dockerfile":
		if !looser {
			return Lets{"bento", "builds the image of agents in " + c.Space + " from its own Dockerfile again", ""}
		}
		return Lets{"bento", "builds the image of agents in " + c.Space + " from " + scriptText(c.New) + ": its steps run on your engine when it builds", ""}
	case "sandbox.image.context":
		if !looser {
			return Lets{}
		}
		return Lets{"bento", "builds the image of agents in " + c.Space + " in " + scriptText(c.New) + ": the build reads everything in that folder", ""}
	case "sandbox.image.args.*":
		if !looser {
			return Lets{}
		}
		if run := argRun(c.New); run != "" {
			return Lets{"bento", "runs " + quoteCmd(run) + " on your Mac to get " + name + " for the image of agents in " + c.Space, ""}
		}
		return Lets{"bento", "builds the image of agents in " + c.Space + " with " + name + "=" + clip(scriptText(c.New), 40), ""}
	case "mcp.through", "mcp.servers.*.through":
		what := "MCP servers"
		if r.Key != "mcp.through" {
			what = parts[2]
		}
		if !looser {
			return Lets{agents, "reach " + what + " through bento again: bento holds the sign-ins and its rules apply", ""}
		}
		return Lets{agents, "connect to " + what + " themselves, with /mcp, and hold the sign-ins", "not bento: claude asks before each call"}
	case "mcp.hold-writes", "mcp.servers.*.hold-writes":
		whose := "every server's"
		if r.Key != "mcp.hold-writes" {
			whose = parts[2] + "'s"
		}
		if !looser {
			return Lets{agents, "ask you before " + whose + " tools that change or delete", ""}
		}
		return Lets{agents, "run " + whose + " tools that change or delete without asking you first", ""}
	case "mcp.read-only", "mcp.not-marked", "mcp.destructive",
		"mcp.servers.*.read-only", "mcp.servers.*.not-marked", "mcp.servers.*.destructive", "mcp.servers.*.tools.*":
		return ruleLets(agents, parts, word(r, c.Old), word(r, c.New))
	case "worktree.on-create":
		if !looser {
			return Lets{"bento", "no longer runs a script on your Mac when a worktree of " + c.Space + " is made", ""}
		}
		return Lets{"bento", "runs " + quoteCmd(scriptText(c.New)) + " on your Mac when a worktree of " + c.Space + " is made, before its first agent", ""}
	case "worktree.on-remove":
		if !looser {
			return Lets{"bento", "no longer runs a script on your Mac before a worktree of " + c.Space + " is removed", ""}
		}
		return Lets{"bento", "runs " + quoteCmd(scriptText(c.New)) + " on your Mac before a worktree of " + c.Space + " is removed, in its checkout", ""}
	case "mac.scripts.*", "mac.scripts.*.*":
		return scriptConsentLets(c.Space, strings.TrimPrefix(c.Key, ScriptKeyPrefix), word(r, c.New))
	case "mac.github-reads":
		added, _ := listDiff(c.Old, c.New)
		if looser && len(added) > 0 {
			return Lets{agents, "read " + andList(added) + " on GitHub through bento, without asking", ""}
		}
	case "mac.agent-tools":
		if !looser {
			return Lets{agents, "no longer notify you or propose worktrees", ""}
		}
		return Lets{agents, "notify you and propose worktrees through bento's tools", ""}
	}
	return Lets{}
}

var NoLets = map[string]string{
	"mac.server-reviews": "kept by bento on this Mac and set by a server's review or propose_permission, whose card says the server: never a change row",
	"mac.script-consent": "bento's record of the scripts you allowed, set by your own Allow on a script's prompt: never a change row",
}

func agentsIn(space string) string { return "agents in " + space }

func commandLets(c LetsChange, r Row) Lets {
	who := "new agents in " + c.Space
	cmd := scriptText(c.New)
	if strings.TrimSpace(c.New) == "" {
		return Lets{who, "start with " + r.Default + ", bento's default", ""}
	}
	if c.Direction != Looser {
		return Lets{}
	}
	return Lets{who, "start with " + quoteCmd(cmd) + " on your Mac, as you", ""}
}

func presetName(t string) string {
	switch t {
	case "none":
		return "your Mac"
	case "mac":
		return "the Mac sandbox"
	case "docker":
		return "Docker"
	case "vm":
		return "a Private VM"
	}
	return t
}

func presetBlocks(t string) []string {
	if t == "none" {
		t = ""
	}
	var out []string
	for _, b := range sandbox.PresetOf(core.SandboxType(t)).Blocks {
		if strings.HasSuffix(b, " GB") {
			b = "more than " + b
		}
		out = append(out, b)
	}
	return out
}

func runsInLets(agents, old, now string, looser bool) Lets {
	if now == "none" {
		return Lets{agents, "run on your Mac as you: they can read your whole home folder, your keys included", ""}
	}
	was, will := presetBlocks(old), presetBlocks(now)
	if old == "none" || !slices.Contains([]string{"mac", "docker", "vm"}, old) {
		was = nil
	}
	move := "move to " + presetName(now)
	if looser {
		var unblocks []string
		for _, b := range was {
			if !slices.Contains(will, b) {
				unblocks = append(unblocks, b)
			}
		}
		if len(unblocks) == 0 {
			if now == "docker" && old == "vm" {
				return Lets{agents, move + ": a container on your Mac's engine, not a VM of their own", ""}
			}
			return Lets{agents, move, ""}
		}
		l := Lets{agents, move + ": unblocks " + andList(unblocks), ""}
		if len(will) > 0 {
			l.Not = "still blocks " + andList(will)
		}
		return l
	}
	var blocks []string
	for _, b := range will {
		if !slices.Contains(was, b) {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) == 0 {
		return Lets{agents, move, ""}
	}
	if len(was) > 0 {
		return Lets{agents, move + ": blocks " + andList(blocks) + " too", ""}
	}
	return Lets{agents, move + ": blocks " + andList(blocks), ""}
}

func networkLets(agents, old, now string, looser bool, runs core.SandboxType) Lets {
	if !looser {
		switch now {
		case "listed":
			return Lets{agents, "no longer reach ssh, plain HTTP, databases or servers you didn't list", "HTTPS still goes anywhere"}
		case "no-local":
			return Lets{agents, "no longer reach your Mac's ports or your network", "the internet stays"}
		case "open":
			return Lets{agents, "no longer share your Mac's network", "your Mac's ports stay in reach"}
		}
		return Lets{}
	}
	switch now {
	case "listed":
		return Lets{agents, "reach HTTPS anywhere, bento and the localhost ports you list", "no other port"}
	case "no-local":
		if old == "listed" {
			return Lets{agents, "reach the internet on every port, not only HTTPS: ssh, plain HTTP", "still not your Mac's ports"}
		}
		return Lets{agents, "reach the internet", "not your Mac's ports or your network"}
	case "open":
		return Lets{agents, "reach your Mac's ports and your network: a database or API on your Mac, local MCP servers, Ollama, LAN and VPN hosts", ""}
	case "host":
		if runs == core.SandboxVM {
			return Lets{agents, "reach your Mac's localhost, its other services and your network; the VM's ports show on your Mac's localhost", ""}
		}
		return Lets{agents, "share your Mac's network: its ports, and a server they start on 0.0.0.0 is seen on your network", ""}
	}
	return Lets{}
}

var knownPorts = map[string]string{"5432": "Postgres", "6379": "Redis", "3306": "MySQL", "27017": "Mongo"}

var macHosts = []string{"host.docker.internal", "localhost", "127.0.0.1", "::1", "host.lima.internal", "host.containers.internal", "gateway.docker.internal"}

func address(a string) (words string, onMac bool) {
	host, port := a, ""
	if i := strings.LastIndex(a, ":"); i > 0 && !strings.Contains(a[i+1:], "]") {
		if _, err := strconv.Atoi(a[i+1:]); err == nil {
			host, port = a[:i], a[i+1:]
		}
	}
	host = strings.Trim(host, "[]")
	onMac = slices.Contains(macHosts, strings.ToLower(host))
	service := knownPorts[port]
	switch {
	case onMac && port == "":
		return "every port", true
	case onMac && service != "":
		return service + " on " + port, true
	case onMac:
		return "port " + port, true
	case service != "":
		return service + " at " + a, false
	}
	return a, false
}

func exceptLets(agents, old, now string, looser bool) Lets {
	added, gone := listDiff(old, now)
	list := added
	if !looser {
		list = gone
	}
	if len(list) == 0 {
		return Lets{}
	}
	var words []string
	mac, other := 0, 0
	for _, a := range list {
		w, onMac := address(a)
		if onMac {
			mac++
		} else {
			other++
		}
		words = append(words, w)
	}
	where := "on your Mac"
	switch {
	case mac == 0:
		where = "on your network"
	case other > 0:
		where = "on your Mac and your network"
	}
	if !looser {
		return Lets{agents, "no longer reach " + andList(words) + " " + where, ""}
	}
	if mac == 1 && other == 0 && words[0] == "every port" {
		return Lets{agents, "reach every port of your Mac", ""}
	}
	count := plural(len(list), "one address", strconv.Itoa(len(list))+" addresses")
	if len(stringsOf(old)) > 0 {
		return Lets{agents, "also reach " + count + " " + where + ": " + andList(words), ""}
	}
	return Lets{agents, "reach " + count + " " + where + ": " + andList(words), "nothing else"}
}

func portsLets(agents, old, now string, looser bool) Lets {
	ports := func(text string) []string {
		var out []string
		for _, v := range listOf(decode(text)) {
			switch v := v.(type) {
			case map[string]any:
				p := fmt.Sprint(v["port"])
				if n, ok := v["name"].(string); ok && n != "" {
					p += " (" + n + ")"
				}
				out = append(out, p)
			default:
				out = append(out, fmt.Sprint(v))
			}
		}
		return out
	}
	was, will := ports(old), ports(now)
	var list []string
	for _, p := range will {
		if looser && !slices.Contains(was, p) {
			list = append(list, p)
		}
	}
	for _, p := range was {
		if !looser && !slices.Contains(will, p) {
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		return Lets{}
	}
	what := plural(len(list), "port", "ports") + " " + andList(list)
	if !looser {
		return Lets{agents, "no longer serve " + what + " on your Mac's localhost", ""}
	}
	return Lets{agents, "serve " + what + " on your Mac's localhost", "not on your network"}
}

func gitLets(agents, now string, looser bool, runs core.SandboxType) Lets {
	switch {
	case looser && now == "commit" && runs.Containers():
		return Lets{agents, "commit with git in their worktrees, and in the main checkout once you allow it there", "pushing still asks"}
	case looser && now == "commit":
		return Lets{agents, "commit with git, in the main checkout and in worktrees", "config, hooks and other worktrees stay read-only, pushing still asks"}
	case looser && now == "read-only":
		return Lets{agents, "read history and diffs", "they can't commit: each commit waits on a card for you"}
	case !looser && now == "hidden":
		return Lets{agents, "no longer use git: they see the files only", ""}
	case !looser && now == "read-only":
		return Lets{agents, "no longer commit with git: each commit waits on a card for you", ""}
	}
	return Lets{}
}

func mainCheckoutLets(agents, now string, looser bool) Lets {
	switch {
	case looser && now == "allowed":
		return Lets{agents, "commit with git in the main checkout without asking", MainCheckoutStays}
	case !looser:
		return Lets{agents, "ask you again before git writes in the main checkout", ""}
	}
	return Lets{}
}

const MainCheckoutStays = "config, hooks, info and other worktrees stay read-only, but by redirecting config an agent could still add a hook that runs when you use git here"

func worktreesLets(agents, now string, looser bool) Lets {
	switch {
	case looser && now == "write":
		return Lets{agents, "change files in the space's other worktrees", "commits only in their own"}
	case looser && now == "read":
		return Lets{agents, "read the space's other worktrees, uncommitted work included", "they can't change them"}
	case !looser && now == "hidden":
		return Lets{agents, "no longer see the space's other worktrees", ""}
	case !looser && now == "read":
		return Lets{agents, "no longer change the space's other worktrees", "they still read them"}
	}
	return Lets{}
}

func homeLets(agents, now string, looser bool) Lets {
	switch {
	case looser && now == "live":
		return Lets{agents, "read ~/.claude on your Mac as it is now: CLAUDE.md, agents, commands, plugins and a safe part of settings.json", "read-only; skills as Skills from your home folder says"}
	case looser && now == "shared":
		return Lets{agents, "get one copy of ~/.claude for every agent of the space, made once at the first start", "not ~/.claude as it is now"}
	case !looser && now == "none":
		return Lets{agents, "no longer get anything of ~/.claude but the skills: they start with an empty config", ""}
	case !looser && now == "shared":
		return Lets{agents, "get one copy of ~/.claude made once instead of ~/.claude as it is now", ""}
	}
	return Lets{}
}

func skillsLets(agents, now string, looser bool) Lets {
	switch {
	case looser && now == "write":
		return Lets{agents, "change, add and delete skills in your home folder: ~/.claude/skills and where its links lead, ~/.agents/skills and ~/.codex/skills; Claude Code and Codex on your Mac use what they change", "the rest of ~/.claude stays as Home config says"}
	case looser && now == "read":
		return Lets{agents, "read the skills in your home folder as they are now: ~/.claude/skills and where its links lead, ~/.agents/skills and ~/.codex/skills", "they can't change them"}
	case !looser && now == "off":
		return Lets{agents, "no longer get the skills in your home folder", "the project's own skills stay"}
	case !looser && now == "read":
		return Lets{agents, "no longer change the skills in your home folder", "they still read them"}
	}
	return Lets{}
}

func toolsLets(agents, space, now string, looser bool) Lets {
	switch {
	case looser && now == "all":
		return Lets{agents, "know every other space of yours exists and see what is in progress there: its Agents list's rows, branches, pull request numbers, changed files' names", "no code, no settings; they change nothing there"}
	case looser && now == "space":
		return Lets{agents, "put commits, pushes, pull requests and new worktrees on a card for you, and read " + space + "'s Agents list", "other spaces only as Your other spaces lets them"}
	case !looser && now == "off":
		return Lets{agents, "no longer use bento's MCP: no cards from them (commit, push, pull request, new worktree) and no reading of your Agents list; they work in their files and terminal only", ""}
	case !looser && now == "space":
		return Lets{agents, "no longer know every other space nor see what is in progress there; they know only what Your other spaces ticks", ""}
	}
	return Lets{}
}

func otherSpacesLets(agents, name, old, now string) Lets {
	where := "every other space of yours, also the ones you add later"
	if name != core.OtherSpacesEvery {
		where = name
	}
	was, r := reachOf(old), reachOf(now)
	var gets []string
	if r.Know && !was.Know {
		gets = append(gets, "know "+where+" exists: name, folder and GitHub repository")
	}
	if r.See && !was.See {
		gets = append(gets, "see what is in progress in "+where+": its Agents list's rows, branches, pull request numbers, changed files' names")
	}
	if r.Read && !was.Read {
		gets = append(gets, "read the files of "+where+", uncommitted work and ignored files included, from their next restart")
	}
	if len(gets) > 0 {
		return Lets{agents, strings.Join(gets, "; "), "never change a file there, nor its agents or settings"}
	}
	var lose []string
	if was.Read && !r.Read {
		lose = append(lose, "read its files once they restart")
	}
	if was.See && !r.See {
		lose = append(lose, "see what is in progress there")
	}
	if was.Know && !r.Know {
		lose = append(lose, "know it exists: they learn of it only if you name it")
	}
	if len(lose) == 0 {
		return Lets{}
	}
	return Lets{agents, "no longer " + strings.Join(lose, ", ") + " (" + where + ")", "what they already read stays in their conversations"}
}

func envLets(agents, name, now string, looser bool) Lets {
	if !looser || strings.TrimSpace(now) == "" {
		return Lets{agents, "no longer get the variable " + name, ""}
	}
	if m, ok := decode(now).(map[string]any); ok {
		if fromMac, _ := m["from-mac"].(bool); fromMac {
			return Lets{agents, "get " + name + " from your Mac's environment, its value as yours", ""}
		}
	}
	return Lets{agents, "get the variable " + name + "=" + clip(scriptText(now), 40), ""}
}

func folderLets(agents, source, now string, looser bool) Lets {
	if strings.TrimSpace(now) == "" {
		return Lets{agents, "no longer see " + source, ""}
	}
	at, readOnly := "", false
	switch v := decode(now).(type) {
	case string:
		at = v
	case map[string]any:
		at, _ = v["at"].(string)
		readOnly, _ = v["read-only"].(bool)
	}
	where := source + " of your Mac"
	if at != "" && at != source {
		where += ", at " + at
	}
	switch {
	case readOnly && looser:
		return Lets{agents, "read " + where, "they can't change it"}
	case readOnly:
		return Lets{agents, "no longer change " + source, "they still read it"}
	case looser:
		return Lets{agents, "read and change " + where, ""}
	}
	return Lets{}
}

func setupLets(c LetsChange) Lets {
	if c.Direction != Looser {
		return Lets{"bento", "no longer runs a setup script before agents in " + c.Space + " start", ""}
	}
	cmd := quoteCmd(strings.Join(stringsOf(c.New), " && "))
	if c.Runs == core.SandboxNone {
		return Lets{"bento", "runs " + cmd + " on your Mac, as you, before each agent in " + c.Space + " starts", ""}
	}
	return Lets{"bento", "runs " + cmd + " in the sandbox of " + c.Space + " before each agent starts", ""}
}

func extrasLets(agents, old, now string, looser bool) Lets {
	added, gone := listDiff(old, now)
	list := added
	if !looser {
		list = gone
	}
	var words []string
	for _, x := range list {
		switch x {
		case core.ExtraGPU:
			words = append(words, "the engine host's GPU")
		case core.ExtraWebKit:
			words = append(words, "WebKit")
		case core.ExtraTerminals:
			words = append(words, "terminals")
		default:
			words = append(words, x)
		}
	}
	if len(words) == 0 {
		return Lets{}
	}
	if !looser {
		return Lets{agents, "no longer get " + andList(words), ""}
	}
	return Lets{agents, "get " + andList(words), ""}
}

func cacheLets(agents, name, now string, looser bool) Lets {
	if !looser {
		return Lets{}
	}
	switch v := decode(now).(type) {
	case map[string]any:
		if p, ok := v["path"].(string); ok && p != "" {
			return Lets{agents, "keep the " + name + " cache in " + p + " of your Mac, writable", ""}
		}
		if vol, ok := v["volume"].(string); ok && vol != "" {
			return Lets{agents, "keep the " + name + " cache in the volume " + vol, ""}
		}
		if s, ok := v["start"].(string); ok {
			return cacheLets(agents, name, s, looser)
		}
	case string:
		switch v {
		case "gomac":
			return Lets{agents, "read your Mac's Go downloads for the " + name + " cache", "read-only"}
		case "mac-read":
			return Lets{agents, "read " + caches.MacWords(name) + " for the " + name + " cache", "read-only"}
		case "copy":
			return Lets{agents, "start the " + name + " cache from a copy of your Mac's", "yours stays as it is"}
		case "shared":
			return Lets{agents, "share one " + name + " cache with every space's agents", ""}
		case "mac":
			return Lets{agents, "write to your Mac's own " + name + " cache folder", ""}
		}
	}
	return Lets{}
}

func ruleLets(agents string, parts []string, old, now string) Lets {
	whose := "every server's"
	if len(parts) > 2 && parts[1] == "servers" {
		whose = parts[2] + "'s"
	}
	var tools string
	switch last := parts[len(parts)-1]; {
	case len(parts) > 4 && parts[3] == "tools":
		tools = whose + " tool " + last
	case last == "read-only":
		tools = whose + " tools that only read"
	case last == "destructive":
		tools = whose + " tools that delete"
	default:
		tools = whose + " tools that change"
	}
	if now == "" {
		now = "asks"
	}
	switch now {
	case "runs":
		return Lets{agents, "run " + tools + " without asking", ""}
	case "asks":
		if old == "off" {
			return Lets{agents, "use " + tools + ", asking you each time", ""}
		}
		return Lets{agents, "ask you before " + tools, ""}
	case "off":
		return Lets{agents, "no longer have " + tools, ""}
	}
	return Lets{}
}

func listOf(v any) []any {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		return v
	}
	return []any{v}
}

func stringsOf(text string) []string {
	var out []string
	for _, v := range listOf(decode(text)) {
		if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func ListGone(old, now string) []string {
	_, gone := listDiff(old, now)
	return gone
}

func listDiff(old, now string) (added, gone []string) {
	was, will := stringsOf(old), stringsOf(now)
	for _, s := range will {
		if !slices.Contains(was, s) {
			added = append(added, s)
		}
	}
	for _, s := range was {
		if !slices.Contains(will, s) {
			gone = append(gone, s)
		}
	}
	return added, gone
}

func scriptText(text string) string {
	if s, ok := decode(text).(string); ok {
		return s
	}
	return strings.TrimSpace(text)
}

func serviceRun(text string) string {
	if m, ok := decode(text).(map[string]any); ok {
		if s, ok := m["run"].(string); ok {
			return s
		}
	}
	return text
}

func argRun(text string) string {
	if m, ok := decode(text).(map[string]any); ok {
		if s, ok := m["run"].(string); ok {
			return s
		}
	}
	return ""
}

func quoteCmd(cmd string) string { return "“" + clip(strings.TrimSpace(cmd), 60) + "”" }

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func scriptConsentLets(space, script, now string) Lets {
	what := "the " + strings.ReplaceAll(script, ".", " ") + " script of " + space
	switch now {
	case "allowed":
		return Lets{"bento", "runs " + what + " on your Mac without asking", "only its exact text: a changed script asks again"}
	case "asks":
		return Lets{"bento", "asks before it runs " + what + " on your Mac", ""}
	case "never":
		return Lets{"bento", "no longer runs " + what + " on your Mac", ""}
	}
	return Lets{}
}
