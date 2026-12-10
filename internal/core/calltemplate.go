package core

import (
	"strings"
	"time"
)

type Frees struct {
	Words, Number, Area, Args bool
	Who, When                 string
	Wide                      bool
}

func (f Frees) Any() bool { return f.Words || f.Number || f.Area || f.Args }

func (s *State) FreesOf(ask AskRef, scope GrantScope, much ReadMuch) (Frees, bool) {
	sub, ok := s.AskSubjectOf(ask)
	if !ok {
		return Frees{}, false
	}
	return freesOf(sub, scope, much), true
}

func freesOf(sub AskSubject, scope GrantScope, much ReadMuch) Frees {
	f := Frees{Who: sub.Agent, When: "this once"}
	if sub.Worktree != "" {
		f.Who += " in " + sub.Worktree
	}
	switch scope {
	case ScopeOnce:
		return f
	case ScopeSession:
		f.When = "until you close this tab"
		if sub.Caller == CallerConcierge {
			f.When = "until you quit bento"
		}
	case ScopeTask:
		f.Who, f.When, f.Wide = "every agent in "+cmpOr(sub.Worktree, "the worktree"), "until "+cmpOr(sub.Worktree, "the worktree")+" is removed", true
	case ScopeSpace:
		f.Who, f.When, f.Wide = "every agent in "+cmpOr(sub.Space, "this space"), "always", true
		if ForwardsPort(sub.Server, sub.Tool) {
			f.Who = "every agent's sandbox in " + cmpOr(sub.Space, "this space")
		}
	case ScopeEverywhere:
		f.Who, f.When, f.Wide = "every agent, every space", "always", true
	}
	if sub.Read == nil {
		f.Args = true
		return f
	}
	g := readGrantOf(*sub.Read, much, time.Time{})
	f.Number = sub.Read.Number > 0 && g.Number == 0
	f.Area = g.Area == ""
	f.Words = sub.Read.Query() != "" && g.Across()
	return f
}

func (s *State) AnyWords(ask AskRef, much ReadMuch) string {
	sub, ok := s.AskSubjectOf(ask)
	if !ok || sub.Read == nil {
		return ""
	}
	return readGrantOf(*sub.Read, much, time.Time{}).Words()
}

func AnyArg(name string) string { return "any " + strings.TrimSpace(name) }
