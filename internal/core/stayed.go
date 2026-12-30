package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

type Stayed struct {
	WorktreeID  ID       `json:"worktreeId"`
	Lead        ID       `json:"lead,omitempty"`
	RemoveThere bool     `json:"removeThere,omitempty"`
	Shells      bool     `json:"shells,omitempty"`
	Ignored     []string `json:"ignored,omitempty"`
}

func (m *Stayed) clone() *Stayed {
	if m == nil {
		return nil
	}
	c := *m
	c.Ignored = slices.Clone(m.Ignored)
	return &c
}

type MarkStayed struct {
	PaneID ID
	Stayed Stayed
}

func (MarkStayed) isCommand() {}

func (a *applier) markStayed(c MarkStayed) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	m := c.Stayed
	if _, ok := a.s.stayedOf(c.PaneID, &m); !ok {
		return ValidationError{"its worktree isn't at another place: nothing to stay behind"}
	}
	p.Stayed = m.clone()
	a.emit(PaneChanged{p.ID})
	return nil
}

type StayedFacts struct {
	PaneID   ID
	Agent    string
	From, To string
	Worktree ID
	Name     string
	ToRemEnv ID
	Mark     Stayed
}

func (f StayedFacts) Hover() string {
	return f.Agent + " stayed on " + f.From + " when " + f.Name + " moved to " + f.To + ": it works in " + f.Name + "'s old folder on " + f.From +
		". " + f.JoinLabel() + ", in its menu, takes it to " + f.Name + "."
}

func (f StayedFacts) JoinLabel() string { return "Move to " + f.To + " with " + f.Name }

func (f StayedFacts) JoinLine() string {
	return f.Name + " moved to " + f.To + " without " + f.Agent
}

func (s *State) Stayed(paneID ID) (StayedFacts, bool) {
	p := s.pane(paneID)
	if p == nil || p.Stayed == nil {
		return StayedFacts{}, false
	}
	return s.stayedOf(paneID, p.Stayed)
}

func (s *State) stayedOf(paneID ID, m *Stayed) (StayedFacts, bool) {
	sp, own, _, p := s.PanePlace(paneID)
	if p == nil || p.Kind != PaneAgent {
		return StayedFacts{}, false
	}
	tsp, wt := s.worktree(m.WorktreeID)
	switch {
	case wt == nil || tsp.ID != sp.ID:
		return StayedFacts{}, false
	case wt.ID == own.ID || wt.RemEnv == own.RemEnv:
		return StayedFacts{}, false
	case wt.Removing || wt.Gone:
		return StayedFacts{}, false
	}
	return StayedFacts{PaneID: paneID, Agent: s.agentNameOfPaneOr(paneID), From: s.placeName(own.RemEnv), To: s.placeName(wt.RemEnv),
		Worktree: wt.ID, Name: wt.DisplayName(), ToRemEnv: wt.RemEnv, Mark: *m}, true
}

func (s *State) StayedIn(wtID ID) []StayedFacts {
	var out []StayedFacts
	if ix := s.stayed; ix != nil {
		for _, id := range ix.by[wtID] {
			if p := s.pane(id); p != nil && p.Stayed != nil && p.Stayed.WorktreeID == wtID {
				if f, ok := s.stayedOf(p.ID, p.Stayed); ok {
					out = append(out, f)
				}
			}
		}
		return out
	}
	for i := range s.Agents {
		p := s.pane(s.Agents[i].PaneID)
		if p == nil || p.Stayed == nil || p.Stayed.WorktreeID != wtID {
			continue
		}
		if f, ok := s.stayedOf(p.ID, p.Stayed); ok {
			out = append(out, f)
		}
	}
	return out
}

func (s *State) StayedRowWords(wtID ID) string {
	in := s.StayedIn(wtID)
	if len(in) == 0 {
		return ""
	}
	return pluralWord(len(in), "agent", "agents") + " stayed on " + andList(s.stayedPlaces(in))
}

func (s *State) StayedRowHover(wtID ID) string {
	in := s.StayedIn(wtID)
	if len(in) == 0 {
		return ""
	}
	var parts []string
	for _, place := range s.stayedPlaces(in) {
		var names []string
		for _, f := range in {
			if f.From == place {
				names = append(names, cmpOr(s.AgentTitleOfPane(f.PaneID), f.Agent))
			}
		}
		parts = append(parts, namesUpTo(names, sentenceNames)+" stayed on "+place)
	}
	return strings.Join(parts, "; ") + " when " + in[0].Name + " moved to " + in[0].To
}

func (s *State) stayedPlaces(in []StayedFacts) []string {
	var places []string
	for _, f := range in {
		if !slices.Contains(places, f.From) {
			places = append(places, f.From)
		}
	}
	return places
}

func (s *State) StayedJoinWhy(paneID ID, now time.Time) string {
	f, ok := s.Stayed(paneID)
	if !ok {
		return s.agentNameOfPaneOr(paneID) + " has no worktree at another place to join"
	}
	_, wt := s.worktree(f.Worktree)
	place := s.WorktreePlace(*wt)
	if why := place.GoneWhy(); why != "" {
		return why
	}
	if place.ReachedThroughItsServer() {
		if r, ok := s.Reached(wt.RemEnv); ok && r.Shown() && r.Phase != ReachBack {
			return f.To + " doesn't answer"
		}
		sp, _ := s.worktree(f.Worktree)
		if h, ok := s.RemEnv(wt.RemEnv); ok {
			if why := s.RemEnvPlaceWhy(h, sp.ID, now); why != "" {
				return f.To + " " + why
			}
		}
	}
	return s.MoveWaitRefused(paneID, "", "", now)
}

type JoinStayed struct {
	PaneID        ID
	Now           bool
	RemoveThere   bool
	KeepIfIgnored bool
}

func (JoinStayed) isCommand() {}

func (a *applier) joinStayed(c JoinStayed) error {
	f, ok := a.s.Stayed(c.PaneID)
	if !ok {
		return ValidationError{a.s.agentNameOfPaneOr(c.PaneID) + " has no worktree at another place to join"}
	}
	if why := a.s.StayedJoinWhy(c.PaneID, a.now); why != "" {
		return a.s.refusedWith(c.PaneID, a.now, "", why)
	}
	_, own, _, _ := a.s.PanePlace(c.PaneID)
	lead := ID(cmpOr(string(f.Mark.Lead), string(f.Worktree)))
	return a.waitToContinue(WaitToContinue{PaneID: c.PaneID, Continue: PendingContinue{WorktreeID: f.Worktree, From: own.ID, Goes: true, Moves: true,
		Along: lead, RemoveThere: c.RemoveThere, KeepIfIgnored: c.KeepIfIgnored, Shells: f.Mark.Shells, Ignored: slices.Clone(f.Mark.Ignored), Now: c.Now}})
}

type stayedIndex struct{ by map[ID][]ID }

var noneStayed = &stayedIndex{}

func (a *applier) settleStayed() {
	var by map[ID][]ID
	for i := range a.s.Agents {
		p := a.s.pane(a.s.Agents[i].PaneID)
		if p == nil || p.Stayed == nil {
			continue
		}
		_, own, _, _ := a.s.PanePlace(p.ID)
		_, wt := a.s.worktree(p.Stayed.WorktreeID)
		if wt != nil && !wt.Gone && wt.ID != own.ID && wt.RemEnv != own.RemEnv {
			if by == nil {
				by = map[ID][]ID{}
			}
			by[wt.ID] = append(by[wt.ID], p.ID)
			continue
		}
		if wt == nil && a.s.removedWaits(p.Stayed.WorktreeID) {
			continue
		}
		p.Stayed = nil
		a.emit(PaneChanged{p.ID})
	}
	a.s.stayed = noneStayed
	if by != nil {
		a.s.stayed = &stayedIndex{by: by}
	}
}

func (s *State) removedWaits(id ID) bool {
	return slices.ContainsFunc(s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == id })
}

const StayedCommitsCap = 200

func StayedCommitsCount(n int) string {
	if n > StayedCommitsCap {
		return strconv.Itoa(StayedCommitsCap) + " or more commits"
	}
	return pluralWord(n, "commit", "commits")
}

func StayedCommitsWords(branch, from string, n int, worktree, to string) string {
	return "The old folder stays on " + from + ": " + branch + " there has " + StayedCommitsCount(n) + " that " + worktree + " on " + to + " doesn't"
}

func StayedFilesAndCommitsWords(from string, files int, branch string, n int, worktree, to string) string {
	return "The old folder stays on " + from + ": " + pluralWord(files, "file", "files") + " in it, and " + branch + " there has " + StayedCommitsCount(n) + " that " + worktree + " on " + to + " doesn't"
}

func StayedCommitsBefore(n int, from, worktree, to string) string {
	stay, them := "stay", "them"
	if n == 1 {
		stay, them = "stays", "it"
	}
	return StayedCommitsCount(n) + " made on " + from + " " + stay + " on " + from + ": " + worktree + " on " + to + " doesn't have " + them
}

type StayedStay struct {
	Kind   StayKind `json:"kind,omitempty"`
	Files  []string `json:"files,omitempty"`
	Op     string   `json:"op,omitempty"`
	Branch string   `json:"branch,omitempty"`
	Said   string   `json:"said,omitempty"`
}

type StayKind string

const (
	StayOwnCommits  StayKind = "own-commits"
	StayDirty       StayKind = "dirty"
	StayOpen        StayKind = "open"
	StayNoBranch    StayKind = "no-branch"
	StayOtherBranch StayKind = "other-branch"
	StayInTheWay    StayKind = "in-the-way"
	StayUnread      StayKind = "unread"
	StayRefused     StayKind = "refused"
)

func (s StayedStay) Words(worktree, to, branch string) string {
	there := worktree + " on " + to
	switch s.Kind {
	case StayOwnCommits:
		return there + " has commits of its own, so bringing them takes a merge, which bento leaves to you"
	case StayDirty:
		return there + " has uncommitted changes to " + NamesAndMore(s.Files, 2) + " that they change too, so bringing them waits until you commit those changes or set them aside"
	case StayOpen:
		return "a " + cmpOr(s.Op, "git operation") + " is still open in " + there + ", so bringing them waits until you finish it or abort it"
	case StayNoBranch:
		return "the old folder is on no branch, so they aren't on " + branch + " and nothing brings them there"
	case StayOtherBranch:
		return "the old folder is on " + s.Branch + " now, so they are on " + s.Branch + ", not " + branch
	case StayInTheWay:
		what := " is a file git ignores where they add one, so bringing them waits until you move it away"
		if len(s.Files) > 1 {
			what = " are files git ignores where they add some, so bringing them waits until you move those away"
		}
		return NamesAndMore(s.Files, 2) + " in " + there + what
	case StayUnread:
		return there + " couldn't be read, so bento left them where they are rather than risk overwriting anything there"
	}
	if s.Said != "" {
		return "git refused to add them to " + there + " (" + s.Said + "), so nothing there changed"
	}
	return "git refused to add them to " + there + ", so nothing there changed"
}

func StayedTickKeeps(n int) string {
	if n == 1 {
		return "the old folder stays: it holds that commit"
	}
	return "the old folder stays: it holds those " + StayedCommitsCount(n)
}

func StayedKeptWords(from string, files, n int, stays []string, why string) string {
	with := StayedCommitsCount(n)
	if files > 0 {
		with = pluralWord(files, "file", "files") + " and " + with
	}
	return "The old folder stays on " + from + " with " + with + AndIgnoredIn(stays) + ": " + why + "."
}

func StayedCommitsGo(n int, from, worktree, to string) string {
	goes, them := "go", "them"
	if n == 1 {
		goes, them = "goes", "it"
	}
	return StayedCommitsCount(n) + " made on " + from + " " + goes + " with it: " + worktree + " on " + to + " takes " + them + ", nothing there is rewritten"
}

func StayedCommitsStay(n int, from, why string) string {
	stay := "stay"
	if n == 1 {
		stay = "stays"
	}
	return StayedCommitsCount(n) + " " + stay + " in the old folder on " + from + ": " + why
}

func StayedTookWords(n int, from, worktree, to string) string {
	return worktree + " on " + to + " took the " + StayedCommitsCount(n) + " made on " + from + "; nothing there was rewritten"
}

func StayedCommitsUnread(branch, place string) string {
	return "bento couldn't read " + branch + " on " + place
}
