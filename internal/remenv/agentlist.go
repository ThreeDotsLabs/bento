package remenv

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
)

type RemEnvAgent struct {
	TerminalID                  string
	Device, DeviceName          string
	Agent                       string
	SignIn                      string
	WorktreeDir, Branch, Origin string
	Status                      string
	StateFrom                   string
	StateAway                   bool
}

const (
	AgentWorking = "working"
	AgentAsking  = "asking"
	AgentIdle    = "idle"
)

func (a RemEnvAgent) Works() bool { return a.Status == AgentWorking || a.Status == AgentAsking }

const MaxListedAgents = 256

var (
	termIDRe   = regexp.MustCompile(`^t[0-9a-f]{1,64}$`)
	deviceIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

var listedAgents = map[string]bool{"claude": true, "codex": true, "opencode": true}

func CheckAgents(in []RemEnvAgent, home string) []RemEnvAgent {
	var out []RemEnvAgent
	for _, a := range in {
		if len(out) == MaxListedAgents {
			break
		}
		if !termIDRe.MatchString(a.TerminalID) || a.Device != "" && !deviceIDRe.MatchString(a.Device) || !listedAgents[a.Agent] {
			continue
		}
		dir := path.Clean(a.WorktreeDir)
		home = path.Clean(home)
		if !path.IsAbs(dir) || dir != a.WorktreeDir || home == "" || !strings.HasPrefix(dir, home+"/") || len(dir) > 1024 {
			continue
		}
		if !plainWord(a.Branch, 255) || !plainWord(a.Origin, 1024) || strings.ContainsAny(a.Origin, " \t") {
			continue
		}
		switch a.Status {
		case "", AgentWorking, AgentAsking, AgentIdle:
		default:
			a.Status = ""
		}
		if a.StateAway {
			a.Status = ""
		}
		a.StateFrom, _, _ = strings.Cut(strings.TrimSpace(RemEnvWords(a.StateFrom, 64, 1)), "\n")
		a.DeviceName = strings.TrimSpace(RemEnvWords(a.DeviceName, 64, 1))
		if strings.Contains(a.DeviceName, "\n") {
			a.DeviceName, _, _ = strings.Cut(a.DeviceName, "\n")
		}
		if a.Device == "" {
			a.DeviceName = ""
		}
		out = append(out, a)
	}
	return out
}

func plainWord(s string, max int) bool {
	if len(s) > max {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

type MacAgents struct {
	Device, Name  string
	This          bool
	Agents, Works int
}

func MacsOf(list []RemEnvAgent, device string) []MacAgents {
	var out []MacAgents
	at := map[string]int{}
	for _, a := range list {
		if a.Device == "" {
			continue
		}
		i, ok := at[a.Device]
		if !ok {
			i = len(out)
			at[a.Device] = i
			out = append(out, MacAgents{Device: a.Device, Name: a.DeviceName, This: a.Device == device})
		}
		out[i].Agents++
		if a.Works() {
			out[i].Works++
		}
	}
	sortMacs(out)
	return out
}

func sortMacs(m []MacAgents) {
	for i := 1; i < len(m); i++ {
		for j := i; j > 0 && macBefore(m[j], m[j-1]); j-- {
			m[j], m[j-1] = m[j-1], m[j]
		}
	}
}

func macBefore(a, b MacAgents) bool {
	if a.This != b.This {
		return a.This
	}
	return a.Name < b.Name
}

func WhoseWords(macs []MacAgents) string {
	others := false
	for _, m := range macs {
		others = others || !m.This
	}
	if !others {
		return ""
	}
	var parts []string
	for i, m := range macs {
		who := m.Name
		if m.This {
			who = "this Mac"
		}
		if i == 0 {
			parts = append(parts, fmt.Sprintf("%d started from %s", m.Agents, who))
			continue
		}
		parts = append(parts, fmt.Sprintf("%d from %s", m.Agents, who))
	}
	return strings.Join(parts, ", ")
}

func MacRowWords(m MacAgents) string {
	name := m.Name
	if m.This {
		name += " (this Mac)"
	}
	if m.Works > 0 {
		return fmt.Sprintf("%s · %d %s working", name, m.Works, agentsWord(m.Works))
	}
	if m.Agents == 1 {
		return name + " · 1 agent, not working now"
	}
	return fmt.Sprintf("%s · %d agents, none working now", name, m.Agents)
}

func MacWords(name, self string) string {
	name = MacName(name)
	switch {
	case name == "another Mac":
		return name
	case self != "" && strings.EqualFold(name, strings.TrimSpace(self)):
		return "another Mac named \"" + name + "\""
	case PlainMacName(name):
		return name
	}
	return "the Mac named \"" + name + "\""
}

func PlainMacName(name string) bool {
	user, remEnv, ok := strings.Cut(name, "@")
	return ok && plainPart(user, 32) && plainPart(remEnv, 63)
}

func plainPart(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !alnum && (i == 0 || i == len(s)-1 || c != '.' && c != '-' && c != '_') {
			return false
		}
	}
	return true
}

func MacOwn(name, thing string) string {
	if marked(name) {
		return "the " + thing + " of " + name
	}
	return name + "'s " + thing
}

func MacsTo(name, verb string) string {
	if marked(name) {
		return "for " + name + " to " + verb
	}
	return name + "'s to " + verb
}

func marked(name string) bool {
	return strings.HasPrefix(name, "the Mac named \"") || strings.HasPrefix(name, "another Mac named \"")
}

func agentsWord(n int) string {
	if n == 1 {
		return "agent"
	}
	return "agents"
}

func SameRepository(origin string) string {
	o := strings.TrimSpace(origin)
	if o == "" {
		return ""
	}
	if i := strings.Index(o, "://"); i >= 0 {
		o = o[i+3:]
		if at := strings.LastIndex(strings.SplitN(o, "/", 2)[0], "@"); at >= 0 {
			o = o[at+1:]
		}
		remEnv, rest, _ := strings.Cut(o, "/")
		if h, _, ok := strings.Cut(remEnv, ":"); ok {
			remEnv = h
		}
		o = remEnv + "/" + rest
	} else if remEnv, rest, ok := strings.Cut(o, ":"); ok && !strings.Contains(remEnv, "/") {
		if at := strings.LastIndex(remEnv, "@"); at >= 0 {
			remEnv = remEnv[at+1:]
		}
		o = remEnv + "/" + rest
	}
	o = strings.TrimSuffix(strings.TrimSuffix(o, "/"), ".git")
	remEnv, rest, _ := strings.Cut(o, "/")
	return strings.ToLower(remEnv) + "/" + rest
}

func CantOpenWords(remEnv, origin string) string {
	address := SameRepository(origin)
	if address == "" {
		return remEnv + " doesn't say which repository it is a clone of: no space on this Mac is known to be one"
	}
	return remEnv + " says it is a clone of " + address + ": no space on this Mac is"
}
