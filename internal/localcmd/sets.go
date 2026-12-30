package localcmd

import (
	"strings"
	"unicode"
)

type Set struct {
	Verb       string
	Thing      string
	State      string
	Space      string
	Everywhere bool
}

const (
	SetShow      = "show"
	SetRemove    = "remove"
	SetClose     = "close"
	SetResume    = "resume"
	SetRestart   = "restart"
	SetSleep     = "sleep"
	SetWake      = "wake"
	SetInterrupt = "interrupt"
	SetStop      = "stop"
)

const (
	SetWorktrees = "worktrees"
	SetAgents    = "agents"
	SetTabs      = "tabs"
)

const (
	StateMerged      = "merged"
	StatePRClosed    = "pr-closed"
	StateClean       = "clean"
	StateChanged     = "changed"
	StateBehind      = "behind"
	StateFailing     = "failing"
	StateNoPR        = "no-pr"
	StateWaiting     = "waiting"
	StateWorking     = "working"
	StateDone        = "done"
	StateIdle        = "idle"
	StateInterrupted = "interrupted"
	StateAsleep      = "asleep"
	StateShell       = "shell"
	StateExited      = "exited"
)

var setVerbs = map[string]string{
	"show": SetShow, "list": SetShow, "find": SetShow, "which": SetShow, "what": SetShow, "display": SetShow, "see": SetShow, "pokaż": SetShow, "pokaz": SetShow, "które": SetShow, "ktore": SetShow,
	"delete": SetRemove, "remove": SetRemove, "rm": SetRemove, "prune": SetRemove, "clean": SetRemove, "cleanup": SetRemove, "drop": SetRemove, "trash": SetRemove, "usuń": SetRemove, "usun": SetRemove, "wyczyść": SetRemove, "wyczysc": SetRemove,
	"close": SetClose, "kill": SetClose, "quit": SetClose, "zamknij": SetClose,
	"stop": SetStop, "end": SetStop,
	"resume": SetResume, "continue": SetResume, "wznów": SetResume, "wznow": SetResume,
}

var setThings = map[string]struct {
	thing, state string
	plural       bool
}{
	"worktree": {SetWorktrees, "", false}, "worktrees": {SetWorktrees, "", true}, "branch": {SetWorktrees, "", false}, "branches": {SetWorktrees, "", true},
	"checkout": {SetWorktrees, "", false}, "checkouts": {SetWorktrees, "", true}, "worktreey": {SetWorktrees, "", true},
	"agent": {SetAgents, "", false}, "agents": {SetAgents, "", true}, "claude": {SetAgents, "", false}, "claudes": {SetAgents, "", true},
	"session": {SetAgents, "", false}, "sessions": {SetAgents, "", true}, "agenty": {SetAgents, "", true}, "agentów": {SetAgents, "", true},
	"tab": {SetTabs, "", false}, "tabs": {SetTabs, "", true},
	"shell": {SetTabs, StateShell, false}, "shells": {SetTabs, StateShell, true}, "terminal": {SetTabs, StateShell, false}, "terminals": {SetTabs, StateShell, true},
	"console": {SetTabs, StateShell, false}, "consoles": {SetTabs, StateShell, true}, "terminale": {SetTabs, StateShell, true},
}

var setStates = map[string]map[string]string{
	SetWorktrees: {
		"merged": StateMerged, "zmergowane": StateMerged, "zmergowany": StateMerged,
		"clean": StateClean, "unchanged": StateClean, "untouched": StateClean,
		"dirty": StateChanged, "changed": StateChanged, "uncommitted": StateChanged, "modified": StateChanged,
		"behind": StateBehind, "stale": StateBehind, "outdated": StateBehind,
		"failing": StateFailing, "failed": StateFailing, "red": StateFailing, "broken": StateFailing,
	},
	SetAgents: {
		"waiting": StateWaiting, "blocked": StateWaiting, "asking": StateWaiting, "stuck": StateWaiting,
		"working": StateWorking, "busy": StateWorking, "running": StateWorking, "active": StateWorking,
		"done": StateDone, "finished": StateDone, "complete": StateDone, "completed": StateDone,
		"idle": StateIdle, "inactive": StateIdle,
		"interrupted": StateInterrupted,
	},
	SetTabs: {
		"exited": StateExited, "dead": StateExited, "finished": StateExited, "ended": StateExited, "stopped": StateExited,
	},
}

var setFiller = map[string]bool{
	"all": true, "every": true, "the": true, "my": true, "a": true, "an": true, "please": true, "pls": true, "me": true,
	"that": true, "which": true, "whose": true, "are": true, "is": true, "was": true, "were": true, "have": true, "has": true,
	"with": true, "of": true, "for": true, "out": true, "up": true, "there": true, "them": true, "those": true, "these": true,
	"now": true, "already": true, "wszystkie": true, "moje": true, "z": true,
}

func ReadSet(sentence string) (Set, bool) {
	if s, ok := readAgentSet(sentence); ok {
		return s, true
	}
	words := strings.FieldsFunc(strings.ToLower(sentence), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.'
	})
	var s Set
	all, plural := false, false
	said := ""
	for _, w := range words {
		if t := setThings[w].thing; t != "" {
			said = t
			break
		}
	}
	for i := 0; i < len(words); i++ {
		w := words[i]
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		switch {
		case w == "in" || w == "w" || w == "on":
			if i+1 >= len(words) {
				return Set{}, false
			}
			s.Space = strings.Join(words[i+1:], " ")
			i = len(words)
		case w == "clean" && next == "up":
			s.Verb = SetRemove
			i++
		case (w == "without" || w == "no") && (next == "changes" || next == "change"):
			s.State = StateClean
			i++
		case (w == "with" || w == "has" || w == "have") && (next == "changes" || next == "uncommitted"):
			s.State = StateChanged
		case w == "changes" || w == "change":
			if s.State == "" {
				s.State = StateChanged
			}
		case w == "without" || w == "no":
			rest := strings.Join(words[i+1:], " ")
			switch {
			case strings.HasPrefix(rest, "pr") || strings.HasPrefix(rest, "a pr") || strings.HasPrefix(rest, "pull request") || strings.HasPrefix(rest, "a pull request"):
				s.State = StateNoPR
				for i+1 < len(words) && (words[i+1] == "a" || words[i+1] == "pr" || words[i+1] == "pull" || words[i+1] == "request") {
					i++
				}
			default:
				return Set{}, false
			}
		case w == "pr" || w == "pull" || w == "request":
		case w == "closed" && s.Thing == SetWorktrees:
			s.State = StatePRClosed
		case w == "checks" || w == "check" || w == "ci":
			if s.State == "" {
				s.State = StateFailing
			}
		case w == "main" || w == "master":
		case setVerbs[w] != "" && s.Verb == "":
			s.Verb = setVerbs[w]
		case setThings[w].thing != "" && s.Thing == "":
			t := setThings[w]
			s.Thing, plural = t.thing, t.plural
			if t.state != "" && s.State == "" {
				s.State = t.state
			}
		case w == "all" || w == "every" || w == "wszystkie":
			all = true
		case setFiller[w]:
		default:
			if st := statesOf(w, said); st != "" {
				s.State = st
				continue
			}
			return Set{}, false
		}
	}
	if s.Thing == "" {
		return Set{}, false
	}
	if s.State != "" && !fits(s.Thing, s.State) {
		return Set{}, false
	}
	if s.Verb == "" {
		s.Verb = SetShow
	}
	if s.Verb == SetStop && s.Thing != SetAgents {
		s.Verb = SetClose
	}
	switch {
	case s.Thing == SetWorktrees && s.Verb == SetClose:
		s.Verb = SetRemove
	case s.Thing != SetWorktrees && s.Verb == SetRemove:
		s.Verb = SetClose
	case s.Verb == SetResume && s.Thing != SetAgents:
		return Set{}, false
	case s.Verb == SetResume && s.State == "":
		s.State = StateInterrupted
	}
	if s.State == "" && !all && !(plural && s.Verb != SetShow) {
		return Set{}, false
	}
	return s, true
}

func statesOf(w, thing string) string {
	if st := setStates[thing][w]; st != "" {
		return st
	}
	for _, k := range []string{SetWorktrees, SetAgents, SetTabs} {
		if st := setStates[k][w]; st != "" {
			return st
		}
	}
	return ""
}

func fits(thing, state string) bool {
	switch state {
	case StatePRClosed, StateNoPR, StateChanged, StateClean:
		return thing == SetWorktrees
	case StateShell:
		return thing == SetTabs
	}
	for _, st := range setStates[thing] {
		if st == state {
			return true
		}
	}
	return false
}
