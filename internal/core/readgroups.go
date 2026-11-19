package core

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
)

const ReadsTogether = 5 * time.Second

func (s *State) ReadGroup(id ID) []GitHubRead {
	i := slices.IndexFunc(s.MCP.GitHubReads, func(r GitHubRead) bool { return r.ID == id })
	if i < 0 {
		return nil
	}
	caller := s.MCP.GitHubReads[i].Caller
	var mine []GitHubRead
	for _, r := range s.MCP.GitHubReads {
		if r.Caller == caller {
			mine = append(mine, r)
		}
	}
	slices.SortStableFunc(mine, func(a, b GitHubRead) int { return a.At.Compare(b.At) })
	has := func(group []GitHubRead) bool {
		return slices.ContainsFunc(group, func(x GitHubRead) bool { return x.ID == id })
	}
	var group []GitHubRead
	for _, r := range mine {
		if len(group) > 0 && r.At.Sub(group[0].At) > ReadsTogether {
			if has(group) {
				return group
			}
			group = nil
		}
		group = append(group, r)
	}
	return group
}

func readObject(r GitHubRead, scope GrantScope, much ReadMuch) string {
	if scope == ScopeOnce && r.Number > 0 {
		much = MuchObject
	}
	return readGrantOf(r, much, time.Time{}).Words()
}

func readsDoing(reads []GitHubRead, scope GrantScope, much []ReadMuch) string {
	var objs, parts []string
	for i, r := range reads {
		switch {
		case r.Across() && scope == ScopeOnce:
			parts = append(parts, r.Does())
		case r.Across():
			parts = append(parts, readGrantOf(r, much[i], time.Time{}).Doing())
		default:
			objs = append(objs, readObject(r, scope, much[i]))
		}
	}
	if len(objs) > 0 {
		parts = append([]string{"reads " + andList(objs) + " on GitHub"}, parts...)
	}
	return andList(parts)
}

func andList(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func (s *State) ReadsLadder(asks []AskRef, much []ReadMuch) []Rung {
	if len(asks) == 0 || len(asks) != len(much) {
		return nil
	}
	ladders := make([][]Rung, len(asks))
	subs := make([]AskSubject, len(asks))
	for i, ask := range asks {
		sub, ok := s.AskSubjectOf(ask)
		if !ok || sub.Read == nil {
			return nil
		}
		subs[i], ladders[i] = sub, s.Ladder(ask, much[i])
	}
	out := slices.Clone(ladders[0])
	for j := range out {
		r := &out[j]
		r.Repeats, r.Why = 0, ""
		reads := make([]GitHubRead, len(asks))
		for i := range asks {
			reads[i] = *subs[i].Read
			if r.Why == "" && j < len(ladders[i]) && ladders[i][j].Why != "" {
				r.Why = ladders[i][j].Why + " (" + subs[i].Read.Object() + ")"
			}
		}
		if r.Scope == ScopeOnce {
			r.Words.What = readsDoing(reads, r.Scope, much) + " this once"
			r.Words.Until = "until the calls end: the next read of each asks again"
			r.Words.Not = "only these calls: it can't comment, approve, push or merge: writes always ask"
		} else {
			r.Words.What = readsDoing(reads, r.Scope, much) + " without asking"
		}
	}
	return out
}

func (s *State) ReadsRefusal(asks []AskRef) (Refusal, bool) {
	ref, ok := s.RefusalOf(asks[0])
	if !ok {
		return Refusal{}, false
	}
	sub, _ := s.AskSubjectOf(asks[0])
	agent := sub.Agent
	if strings.HasPrefix(agent, "the ") {
		agent = capitalise(agent)
	}
	ref.Words = agent + " hears no to each and goes on without them; the next read of each asks again."
	ref.Off.Why = "Turn Off is for one read: ⋯ › Answer Each Read first"
	ref.Off.Page, ref.Off.Open = "", OpenPermissions{}
	return ref, true
}

type AnswerReads struct{ Answers []AnswerAsk }

type RevokeGrants struct {
	Grants []GrantRef
	Quiet  bool
	At     time.Time
}

func (AnswerReads) isCommand()  {}
func (RevokeGrants) isCommand() {}

type readsAnswered struct {
	sub   AskSubject
	scope GrantScope
	objs  []string
	refs  []GrantRef
}

func (a *applier) answerReads(c AnswerReads) error {
	if len(c.Answers) == 0 {
		return ValidationError{"no read to answer"}
	}
	for _, x := range c.Answers {
		sub, ok := a.s.AskSubjectOf(x.Ask)
		if !ok || sub.Read == nil {
			return NotFoundError{"read", x.Ask.ID}
		}
		if x.Allow != c.Answers[0].Allow || x.Scope != c.Answers[0].Scope {
			return ValidationError{"one prompt answers its reads at one rung"}
		}
		if x.Off {
			return ValidationError{"Turn It Off is for one read: answer each first"}
		}
		if x.Allow {
			if why := ladderWhy(sub, cmp.Or(x.Scope, ScopeOnce), x.Much); why != "" {
				return ValidationError{why + " (" + sub.Read.Object() + ")"}
			}
		}
	}
	a.grouped = &readsAnswered{}
	defer func() { a.grouped = nil }()
	for _, x := range c.Answers {
		if !slices.ContainsFunc(a.s.MCP.GitHubReads, func(r GitHubRead) bool { return r.ID == x.Ask.ID }) {
			continue
		}
		if err := a.answerAsk(x); err != nil {
			return err
		}
	}
	if g := a.grouped; len(g.refs) > 0 {
		a.grouped = nil
		a.readsBalloon(*g, c.Answers[0].At)
	}
	return nil
}

func (a *applier) readsBalloon(g readsAnswered, at time.Time) {
	w := subjectWords(g.sub, g.scope, MuchArea, at)
	title := andList(g.objs) + " can be read without asking"
	body := w.Until
	switch g.scope {
	case ScopeSession:
		who := g.sub.Agent
		if g.sub.Worktree != "" {
			who += " in " + g.sub.Worktree
		}
		title += " for " + who
	case ScopeTask:
		title += " in " + cmpOr(g.sub.Worktree, "its worktree")
		body = "every agent there, " + w.Until
	case ScopeSpace:
		title += " in " + cmpOr(g.sub.Space, "its space")
		body = "every agent there, " + w.Until
	case ScopeEverywhere:
		title += " in every space"
		body = "every agent, " + w.Until
	}
	n := Notice{Title: capitalise(title), Body: body, Info: true, Until: at.Add(AnswerUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: RevokeGrants{Grants: g.refs, Quiet: true, At: at}, Plain: true}}}
	if page, open := permissionsOpen(g.sub, g.scope, MuchArea); page != "" && strings.Contains(body, page) {
		n.Open, n.OpenLabel, n.OpenInBody = open, page, true
	}
	_ = a.apply(AddNotice{Notice: n})
}

func (a *applier) revokeGrants(c RevokeGrants) error {
	if len(c.Grants) == 0 {
		return ValidationError{"nothing to take back"}
	}
	for _, g := range c.Grants {
		err := a.revokeGrant(RevokeGrant{Grant: g, Quiet: c.Quiet, At: c.At})
		var nf NotFoundError
		if err != nil && !errors.As(err, &nf) {
			return err
		}
	}
	return nil
}
