package core

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (s *State) ChangeTrack(caller ID, f StepFacts) (ChangeGrant, bool) {
	if caller == CallerConcierge {
		return ChangeGrant{}, false
	}
	if _, _, _, ok := s.Pane(caller); !ok {
		return ChangeGrant{}, false
	}
	rule := f.rule()
	if rule.Class != ClassInBento && rule.Class != ClassGitHubWrite || f.alwaysCard(rule) != "" {
		return ChangeGrant{}, false
	}
	if rule.Class == ClassInBento {
		return ChangeGrant{Class: ClassInBento}, true
	}
	if !isPlainRepo(f.Repo) {
		return ChangeGrant{}, false
	}
	return ChangeGrant{Class: ClassGitHubWrite, Area: f.area(rule), Repo: f.Repo}, true
}

func cardTracks(card ApprovalCard) (tracks []ChangeGrant, asks []string) {
	for _, it := range card.Items {
		if it.Off {
			continue
		}
		if it.Track == nil {
			if l := stillAsksLabel(it); !slices.Contains(asks, l) {
				asks = append(asks, l)
			}
			continue
		}
		if !slices.ContainsFunc(tracks, func(g ChangeGrant) bool { return sameChangeGrant(g, *it.Track) }) {
			tracks = append(tracks, *it.Track)
		}
	}
	return tracks, asks
}

func stillAsksLabel(it ApprovalItem) string {
	if it.Kind == KindPush && (it.Danger || it.Step != nil && it.Step.Force) {
		return "Force Push"
	}
	words := strings.Fields(it.Kind.Label())
	for i, w := range words {
		words[i] = capitalise(w)
	}
	return strings.Join(words, " ")
}

type ChangeAllowOffer struct {
	Tab, Space ChangeAnswerOffer
	Groups     []ChangeGrant
	Asks       []string
}

type ChangeAnswerOffer struct {
	Label string
	Words PermWords
}

func (o ChangeAnswerOffer) Line() string {
	out := o.Words.Line()
	if o.Words.Not != "" {
		out += " " + capitalise(o.Words.Not) + "."
	}
	return out
}

func ChangeSpaceLabel(space string) string { return "Approve, and Always Allow in " + space }

func (s *State) ChangeAllowOffer(card ApprovalCard) (ChangeAllowOffer, bool) {
	if card.Caller == CallerConcierge {
		return ChangeAllowOffer{}, false
	}
	if _, ok := s.ShowAllowOffer(card); ok {
		return ChangeAllowOffer{}, false
	}
	sp, wt, _, ok := s.Pane(card.Caller)
	if !ok {
		return ChangeAllowOffer{}, false
	}
	tracks, asks := cardTracks(card)
	if len(tracks) == 0 {
		return ChangeAllowOffer{}, false
	}
	who := "the agent"
	if ag, ok := s.AgentForPane(card.Caller); ok && ag.Name != "" {
		who = ag.Name
	}
	what := tracksWhat(tracks) + " without asking"
	not := ""
	if len(asks) > 0 {
		verb := " still asks"
		if len(asks) > 1 {
			verb = " still ask"
		}
		not = joinAnd(asks) + verb
	}
	o := ChangeAllowOffer{Groups: tracks, Asks: asks}
	o.Tab = ChangeAnswerOffer{Label: ShowGrantLabel, Words: PermWords{
		Who: who + " in " + wt.DisplayName(), What: what, Until: "until you close its tab", Not: not}}
	o.Space = ChangeAnswerOffer{Label: ChangeSpaceLabel(sp.Name), Words: PermWords{
		Who: "every agent in " + sp.Name + ", now and later", What: what, Where: "in " + sp.Name,
		Until: "until you change it in " + PermissionsPage(sp.Name) + " › " + tracksPages(tracks), Not: not}}
	return o, true
}

func tracksWhat(tracks []ChangeGrant) string {
	parts := make([]string, len(tracks))
	for i, g := range tracks {
		parts[i] = strings.TrimSuffix(g.What(), " without asking")
	}
	return joinAnd(parts)
}

func tracksPages(tracks []ChangeGrant) string {
	var pages []string
	for _, g := range tracks {
		if p := g.page(); !slices.Contains(pages, p) {
			pages = append(pages, p)
		}
	}
	return joinAnd(pages)
}

func (g ChangeGrant) page() string {
	if g.Class == ClassGitHubWrite {
		return "github"
	}
	return "bento"
}

func (a *applier) allowCardTracks(card *ApprovalCard, space bool, at time.Time) error {
	o, ok := a.s.ChangeAllowOffer(*card)
	if !ok {
		return ValidationError{"nothing on this card can run without asking"}
	}
	if !space {
		if slices.ContainsFunc(card.Items, func(it ApprovalItem) bool { return !it.Off && ShowsInBackground(it) }) {
			a.giveShow(card.Caller, at)
			card.GaveShow = a.s.ShowsWithoutAsking(card.Caller)
		}
		for _, g := range o.Groups {
			if err := a.apply(GrantTabChange{PaneID: card.Caller, Grant: g, Where: "on its card", At: at}); err != nil {
				return err
			}
		}
		return nil
	}
	sp, _, _, _ := a.s.Pane(card.Caller)
	return a.setCardTracks(sp.ID, card, o.Groups, GrantYes)
}

func (a *applier) setCardTracks(spaceID ID, card *ApprovalCard, groups []ChangeGrant, answer GrantAnswer) error {
	sp := a.s.space(spaceID)
	if sp == nil {
		return NotFoundError{"space", spaceID}
	}
	repos := map[string]map[GitHubArea]GrantAnswer{}
	var order []string
	for _, g := range groups {
		switch g.Class {
		case ClassInBento:
			now := ChangeRules{InBento: answer, Tools: maps.Clone(sp.Changes.Tools)}
			maps.DeleteFunc(now.Tools, func(k ApprovalKind, _ GrantAnswer) bool { return StepPolicy(k).Class != ClassInBento })
			for _, it := range card.Items {
				if it.Track != nil && it.Track.Class == ClassInBento {
					delete(now.Tools, it.Kind)
				}
			}
			if err := a.apply(SetSpaceChanges{SpaceID: spaceID, Changes: now}); err != nil {
				return err
			}
		case ClassGitHubWrite:
			if !isPlainRepo(g.Repo) {
				return ValidationError{RepoWords(g.Repo) + " isn't one of " + sp.Name + "'s repositories"}
			}
			key := strings.ToLower(g.Repo)
			if repos[key] == nil {
				repos[key] = map[GitHubArea]GrantAnswer{}
				order = append(order, g.Repo)
			}
			repos[key][g.Area] = answer
		}
	}
	for _, repo := range order {
		sp = a.s.space(spaceID)
		writes := map[GitHubArea]GrantAnswer{}
		if i := slices.IndexFunc(sp.GitHub, func(r GitHubGrantRow) bool { return strings.EqualFold(r.Repo, repo) }); i >= 0 {
			maps.Copy(writes, sp.GitHub[i].Writes)
		}
		maps.Copy(writes, repos[strings.ToLower(repo)])
		if err := a.apply(SetGitHubWrites{SpaceID: spaceID, Repo: repo, Writes: writes, Own: []string{repo}}); err != nil {
			return err
		}
	}
	return nil
}

type ChangeOffOffer struct {
	ID, Label, Line string
	Groups          []ChangeGrant
}

func (s *State) ChangeOffOffers(card ApprovalCard) []ChangeOffOffer {
	if card.Caller == CallerConcierge {
		return nil
	}
	sp, _, _, ok := s.Pane(card.Caller)
	if !ok {
		return nil
	}
	tracks, _ := cardTracks(card)
	line := func(page string) string {
		return "Agents in " + sp.Name + " are told not to propose them, until you change it in " + PermissionsPage(sp.Name) + " › " + page + "."
	}
	var out []ChangeOffOffer
	has := func(repo string, area GitHubArea) bool {
		return slices.ContainsFunc(tracks, func(g ChangeGrant) bool {
			return g.Class == ClassGitHubWrite && g.Area == area && strings.EqualFold(g.Repo, repo)
		})
	}
	for _, g := range tracks {
		switch {
		case g.Class == ClassInBento:
			out = append(out, ChangeOffOffer{ID: "turn-off:" + g.key(), Label: "Turn Worktrees, Agents and Tabs Off in " + sp.Name, Line: line("bento"), Groups: []ChangeGrant{g}})
		case g.Area == AreaPullRequests && has(g.Repo, AreaCode):
		case g.Area == AreaCode && has(g.Repo, AreaPullRequests):
			pr := ChangeGrant{Class: ClassGitHubWrite, Area: AreaPullRequests, Repo: g.Repo}
			out = append(out, ChangeOffOffer{ID: "turn-off:" + g.key() + "+" + string(AreaPullRequests), Label: "Turn Push and Pull Requests Off in " + sp.Name,
				Line: line("github"), Groups: []ChangeGrant{g, pr}})
		default:
			out = append(out, ChangeOffOffer{ID: "turn-off:" + g.key(), Label: "Turn " + areaOffNoun(g.Area) + " Off in " + sp.Name, Line: line("github"), Groups: []ChangeGrant{g}})
		}
	}
	return out
}

func areaOffNoun(area GitHubArea) string {
	switch area {
	case AreaCode:
		return "Pushes"
	case AreaPullRequests:
		return "Pull Requests"
	case AreaIssues:
		return "Issue Changes"
	case AreaCI:
		return "CI Runs"
	case AreaMerges:
		return "Merges"
	}
	return capitalise(area.Label())
}

type TurnChangesOff struct {
	CardID ID
	Groups []ChangeGrant
	At     time.Time
}

func (TurnChangesOff) isCommand() {}

func (a *applier) turnChangesOff(c TurnChangesOff) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	if !card.Open() {
		return ValidationError{"the card was already decided"}
	}
	offers := a.s.ChangeOffOffers(*card)
	i := slices.IndexFunc(offers, func(o ChangeOffOffer) bool {
		return slices.EqualFunc(o.Groups, c.Groups, sameChangeGrant)
	})
	if i < 0 {
		return ValidationError{"the card has no such group to turn off"}
	}
	offer := offers[i]
	sp, _, _, _ := a.s.Pane(card.Caller)
	var undo Command
	if offer.Groups[0].Class == ClassInBento {
		undo = SetSpaceChanges{SpaceID: sp.ID, Changes: ChangeRules{InBento: sp.Changes.InBento, Tools: maps.Clone(sp.Changes.Tools)}}
	} else {
		repo := offer.Groups[0].Repo
		var was map[GitHubArea]GrantAnswer
		if j := slices.IndexFunc(sp.GitHub, func(r GitHubGrantRow) bool { return strings.EqualFold(r.Repo, repo) }); j >= 0 {
			was = maps.Clone(sp.GitHub[j].Writes)
		}
		undo = SetGitHubWrites{SpaceID: sp.ID, Repo: repo, Writes: was, Own: []string{repo}}
	}
	if err := a.setCardTracks(sp.ID, card, offer.Groups, GrantNo); err != nil {
		return err
	}
	left := false
	for j := range card.Items {
		it := &card.Items[j]
		if it.Off {
			continue
		}
		if it.Track != nil && slices.ContainsFunc(offer.Groups, func(g ChangeGrant) bool { return sameChangeGrant(g, *it.Track) }) {
			it.Off, it.OffWhy = true, "off in "+sp.Name
			continue
		}
		left = true
	}
	a.emit(ApprovalsChanged{card.ID})
	if !left {
		if err := a.apply(RejectCard{CardID: card.ID, At: c.At}); err != nil {
			return err
		}
	}
	page := offer.Groups[0].page()
	return a.apply(AddNotice{Notice: Notice{Title: offTitle(offer.Groups) + " are off in " + sp.Name,
		Body: "Agents there are told not to propose them, until you change it in " + PermissionsPage(sp.Name) + " › " + page,
		Info: true, Until: c.At.Add(AnswerUndoFor),
		Open: OpenPermissions{SpaceID: sp.ID, Server: page}, OpenLabel: "Show in Settings",
		Actions: []NoticeAction{{Label: "Undo", Cmd: undo, Plain: true}}}})
}

func offTitle(groups []ChangeGrant) string {
	if groups[0].Class == ClassInBento {
		return "Worktrees, agents and tabs"
	}
	nouns := make([]string, len(groups))
	for i, g := range groups {
		nouns[i] = strings.ToLower(areaOffNoun(g.Area))
	}
	return capitalise(joinAnd(nouns)) + " to " + RepoWords(groups[0].Repo)
}

type CardTally struct {
	Day       string         `json:"day,omitempty"`
	Approved  map[string]int `json:"approved,omitempty"`
	Discarded map[string]int `json:"discarded,omitempty"`
}

func (t CardTally) today(day string) CardTally {
	if t.Day != day {
		return CardTally{Day: day}
	}
	return t
}

func (a *applier) countCard(card *ApprovalCard, approved bool, at time.Time) {
	if card.Caller == CallerConcierge {
		return
	}
	sp, _, _, ok := a.s.Pane(card.Caller)
	if !ok {
		return
	}
	var keys []string
	for _, it := range card.Items {
		if it.Track == nil || approved && it.Off {
			continue
		}
		if k := it.Track.key(); !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return
	}
	s := a.s.space(sp.ID)
	t := s.CardTally.today(starDay(at))
	m := &t.Discarded
	if approved {
		m = &t.Approved
	}
	if *m == nil {
		*m = map[string]int{}
	}
	for _, k := range keys {
		(*m)[k]++
	}
	s.CardTally = t
}

type TallyLine struct {
	Text, Link string
	Discarded  bool
	OffID      string
}

func (s *State) CardTallyLine(card ApprovalCard, now time.Time) (TallyLine, bool) {
	if card.Caller == CallerConcierge || !card.Open() {
		return TallyLine{}, false
	}
	sp, _, _, ok := s.Pane(card.Caller)
	if !ok {
		return TallyLine{}, false
	}
	t := sp.CardTally.today(starDay(now))
	tracks, _ := cardTracks(card)
	most := func(m map[string]int) (int, ChangeGrant) {
		n, at := 0, ChangeGrant{}
		for _, g := range tracks {
			if m[g.key()] > n {
				n, at = m[g.key()], g
			}
		}
		return n, at
	}
	if n, g := most(t.Discarded); n >= 2 {
		for _, o := range s.ChangeOffOffers(card) {
			if slices.ContainsFunc(o.Groups, func(x ChangeGrant) bool { return sameChangeGrant(x, g) }) {
				return TallyLine{Text: nthCardLike(n+1, " discarded today"), Link: "Turn Off ›", Discarded: true, OffID: o.ID}, true
			}
		}
	}
	if n, _ := most(t.Approved); n >= 2 {
		if _, ok := s.ChangeAllowOffer(card); ok {
			return TallyLine{Text: nthCardLike(n+1, " today"), Link: "Stop Asking ›"}, true
		}
	}
	return TallyLine{}, false
}

func nthCardLike(n int, tail string) string {
	ordinals := []string{3: "Third", 4: "Fourth", 5: "Fifth", 6: "Sixth", 7: "Seventh", 8: "Eighth", 9: "Ninth", 10: "Tenth"}
	if n >= 3 && n < len(ordinals) {
		return ordinals[n] + " card like this" + tail
	}
	return "Card " + strconv.Itoa(n) + " like this" + tail
}
