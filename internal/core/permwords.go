package core

import (
	"strings"
	"time"
)

type GrantScope string

const (
	ScopeOnce       GrantScope = "once"
	ScopeSession    GrantScope = "session"
	ScopeTask       GrantScope = "task"
	ScopeSpace      GrantScope = "space"
	ScopeEverywhere GrantScope = "everywhere"
)

var Scopes = []GrantScope{ScopeSession, ScopeTask, ScopeSpace, ScopeEverywhere}

type PermSubject struct {
	Scope                  GrantScope
	Rule                   MCPRule
	Agent, Worktree, Space string
	Server, Tool           string
	Group                  MCPGroup
	Read                   *GitHubGrant
	Object                 string
	Kept                   RuleKept
	Note                   *RuleNote
	By                     string
	At                     time.Time
}

type PermWords struct {
	Who   string
	What  string
	Where string
	Until string
	Not   string
	SetBy string
}

func (w PermWords) String() string {
	out := w.Line() + " " + capitalise(w.Not) + "."
	if w.SetBy != "" {
		out += " Set by " + w.SetBy + "."
	}
	return out
}

func (w PermWords) Line() string {
	who := w.Who
	if strings.HasPrefix(who, "every ") || strings.HasPrefix(who, "the ") {
		who = capitalise(who)
	}
	if strings.Contains(w.Who, ", ") {
		who += ","
	}
	out := who + " " + w.What
	if !strings.Contains(w.Who, w.Where) {
		out += " " + w.Where
	}
	return out + ", " + w.Until + "."
}

const PermissionsPageName = "MCP and permissions"

func PermissionsPage(space string) string {
	if space == "" {
		return "Settings › Permissions"
	}
	return "Settings › " + space + " › " + PermissionsPageName
}

func RunsOnMacPage(space string) string {
	if space == "" {
		return "the space's Settings › Runs on your Mac"
	}
	return "Settings › " + space + " › Runs on your Mac"
}

func (w PermWords) Parts() [5]string { return [5]string{w.Who, w.What, w.Where, w.Until, w.Not} }

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func PermissionWords(s PermSubject) PermWords {
	agent := s.Agent
	if agent == "" {
		agent = "the agent"
	}
	who := agent
	if s.Worktree != "" {
		who += " in " + s.Worktree
	}
	space := s.Space
	if space == "" {
		space = "this space"
	}
	what, object, others := permObject(s)
	w := PermWords{SetBy: setBy(s)}
	if s.Rule != MCPRuleMark {
		return ruleWords(s, w, space, what, object, others)
	}
	switch s.Scope {
	case ScopeOnce:
		w.Who, w.Where = who, "in "+space
		w.What = what(false) + " this once"
		w.Until = "until the call ends: the next " + object + " asks again"
		w.Not = "only this call: " + others
	case ScopeSession:
		w.Who, w.Where = who, "in its tab"
		w.What = what(true)
		w.Until = "until you close its tab"
		w.Not = others
	case ScopeTask:
		w.Who = "every agent in " + cmpOr(s.Worktree, "the worktree")
		w.Where = "in " + space
		w.What = what(true)
		w.Until = "until " + cmpOr(s.Worktree, "the worktree") + " is removed"
		w.Not = others
	case ScopeSpace:
		w.Who, w.Where = "every agent in "+space+", now and later", "in "+space
		w.What = what(true)
		w.Until = "until you revoke it in " + PermissionsPage(space)
		w.Not = others
	case ScopeEverywhere:
		w.Who, w.Where = "every agent in every space", "in every space"
		w.What = what(true)
		w.Until = "until you revoke it in Settings › Permissions"
		w.Not = others
	}
	return w
}

func permObject(s PermSubject) (what func(standing bool) string, object, others string) {
	if r := s.Read; r != nil && r.Across() {
		what = func(standing bool) string {
			if standing {
				return r.Doing() + " without asking"
			}
			if s.Object != "" {
				return s.Object
			}
			return r.Doing()
		}
		return what, "search", "it can't comment, approve, push or merge: writes always ask"
	}
	if r := s.Read; r != nil {
		obj := r.Words()
		what = func(standing bool) string {
			if standing {
				return "reads " + obj + " on GitHub without asking"
			}
			return "reads " + obj + " on GitHub"
		}
		return what, "read of " + r.Repo, "it can't comment, approve, push or merge: writes always ask"
	}
	if readsWindow(s.Server, s.Tool) {
		what = func(standing bool) string {
			if standing || s.Object == "" {
				return "reads the Terminal window's shells without asking"
			}
			return "reads " + s.Object
		}
		return what, "read", "it can't type there"
	}
	if readsTerminal(s.Server, s.Tool) {
		what = func(standing bool) string {
			if standing || s.Object == "" {
				return "reads the terminal of any agent or shell without asking"
			}
			return "reads " + s.Object
		}
		return what, "read", "it can't type there"
	}
	server := MCPServerWords(s.Server)
	if s.Tool == "" {
		group := s.Group.words(server)
		what = func(standing bool) string {
			if standing {
				return "calls " + group + " without asking"
			}
			return "calls " + group
		}
		return what, "call of them", "only these: " + othersOf(server) + " ask as before"
	}
	what = func(standing bool) string {
		if standing {
			return "calls " + s.Tool + " on " + server + " without asking"
		}
		return "calls " + s.Tool + " on " + server
	}
	return what, s.Tool, "only " + s.Tool + ": " + server + "'s other tools ask as before"
}

func othersOf(server string) string {
	if server == "" {
		return "the other tools"
	}
	return server + "'s other tools"
}

func ruleWords(s PermSubject, w PermWords, space string, what func(bool) string, object, others string) PermWords {
	where, back := "in "+space, "until you change it in "+PermissionsPage(space)
	w.Who = "every agent in " + space
	if s.Kept == KeptSettings {
		where, back = "in every space", "until you change it in Settings › Permissions"
		w.Who = "every agent in every space"
	}
	w.Where, w.Until = where, back
	thing := object
	if s.Read != nil {
		thing = s.Read.Words()
	}
	stay := "only " + s.Tool + ": " + othersOf(MCPServerWords(s.Server)) + " stay as they are"
	if s.Tool == "" && s.Read == nil {
		stay = "only these: " + othersOf(MCPServerWords(s.Server)) + " stay as they are"
	}
	switch s.Rule {
	case MCPRuleOff:
		w.What = "doesn't get " + thingOf(s, thing) + ": it isn't in their tools, and a call is refused"
		w.Until = "until you turn it on in " + strings.TrimPrefix(back, "until you change it in ")
		w.Not = "it doesn't sign you out of " + MCPServerWords(s.Server) + ", and the other tools stay as they are"
		if s.Server == "" {
			w.Not = "it signs you out of no server, and the other tools stay as they are"
		}
		if s.Read != nil {
			w.What = "doesn't read " + thing + " on GitHub: a read of it is refused"
			w.Not = "the other reads of " + s.Read.Repo + " stay as they are"
		}
	case MCPRuleAsks:
		w.What = "waits for your answer at each call of " + thingOf(s, thing)
		w.Not = stay
	case MCPRuleRuns:
		w.What = what(true)
		w.Not = stay
	}
	if s.Read != nil {
		w.Not = others
	}
	return w
}

func thingOf(s PermSubject, thing string) string {
	if s.Read != nil {
		return thing
	}
	if s.Tool == "" {
		return s.Group.words(MCPServerWords(s.Server))
	}
	return MCPServerWords(s.Server) + " · " + s.Tool
}

func setBy(s PermSubject) string {
	if n := s.Note; n != nil {
		return "you, " + n.Where + ", " + dayWords(n.At)
	}
	if s.By != "" {
		if !s.At.IsZero() {
			return s.By + ", " + dayWords(s.At)
		}
		return s.By
	}
	if s.Kept != KeptDefault {
		return "the line in " + s.Kept.File()
	}
	return ""
}

func dayWords(t time.Time) string { return t.Format("2 Jan") }

func OffWords(p Permission, tool, space string) string {
	place := "in " + space + ": the user turned it off in " + PermissionsPage(space)
	if p.Level == LevelEverywhere {
		place = "everywhere: the user turned it off in Settings › Permissions"
	}
	if space == "" && p.Level != LevelEverywhere {
		place = "here: the user turned it off in Settings › Permissions"
	}
	return tool + " is off " + place + "; it did not run. Ask them to turn it on, or to do it themselves."
}

func ServerOffWords(server, space string) string {
	return MCPServerWords(server) + " isn't available in " + space + ": the user turned its tools off in " + PermissionsPage(space)
}

func RulesReach(kind AgentKind, sandboxed bool) string {
	if !sandboxed {
		return "Only Off reaches agents without a sandbox: " + kind.Display() + " enforces disabled tools; other native connections use its own prompts"
	}
	return "Every rule reaches its agents: bento's proxy holds the servers it stands in front of, and the agent asks before direct calls, which bento answers"
}
