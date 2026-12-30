package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const RemovedFor = 7 * 24 * time.Hour

type RemovedWorktree struct {
	Worktree     Worktree      `json:"worktree"`
	SpaceID      ID            `json:"spaceId"`
	Index        int           `json:"index"`
	Agents       []Agent       `json:"agents,omitempty"`
	Recent       []RecentTab   `json:"recent,omitempty"`
	Gone         bool          `json:"gone,omitempty"`
	At           time.Time     `json:"at,omitzero"`
	By           string        `json:"by,omitempty"`
	Lasting      bool          `json:"lasting,omitempty"`
	SpacePath    string        `json:"spacePath,omitempty"`
	Trash        string        `json:"trash,omitempty"`
	Repo         string        `json:"repo,omitempty"`
	KeptUntil    time.Time     `json:"keptUntil,omitzero"`
	Head         KeptHead      `json:"head,omitzero"`
	Held         KeptCounts    `json:"held,omitzero"`
	Look         KeptLook      `json:"look,omitzero"`
	Unregistered bool          `json:"unregistered,omitempty"`
	Missing      bool          `json:"missing,omitempty"`
	StayGone     bool          `json:"stayGone,omitempty"`
	Size         int64         `json:"size,omitempty"`
	SizeOf       string        `json:"sizeOf,omitempty"`
	SizeWhy      string        `json:"-"`
	Lock         *WorktreeLock `json:"lock,omitempty"`
	Undeleted    string        `json:"undeleted,omitempty"`
	UndeletedIn  string        `json:"undeletedIn,omitempty"`
	FromBento    bool          `json:"fromBento,omitempty"`
	BranchKept   string        `json:"branchKept,omitempty"`
	BranchAt     string        `json:"branchAt,omitempty"`
}

type WorktreeLock struct {
	Reason string `json:"reason,omitempty"`
}

func (l WorktreeLock) LockWords() string {
	if l.Reason == "" {
		return "no reason given"
	}
	return l.Reason
}

func StayGoneWords(branch string, commits int, ref, repo string) string {
	n := "its commits"
	switch {
	case commits == 1:
		n = "its 1 commit"
	case commits > 1:
		n = fmt.Sprintf("its %d commits", commits)
	}
	where := " as " + ref + " in " + repo + "'s git."
	if branch == "" {
		return strings.ToUpper(n[:1]) + n[1:] + " is kept" + where
	}
	return branch + " is gone since: bento keeps " + n + where
}

func MissingWords(name, place, branch string) string {
	return name + "'s kept files aren't in bento's trash on " + place + " any more; bento didn't remove them. Restore can make it again from " + branch + ", without its uncommitted files."
}

type KeptCounts struct {
	Files   int `json:"files,omitempty"`
	Commits int `json:"commits,omitempty"`
	Ignored int `json:"ignored,omitempty"`
}

type KeptLook struct {
	Files      []string `json:"files,omitempty"`
	Commits    []string `json:"commits,omitempty"`
	Own        []string `json:"own,omitempty"`
	Ignored    []string `json:"ignored,omitempty"`
	Submodules []string `json:"submodules,omitempty"`
	Stay       string   `json:"stay,omitempty"`
	Open       string   `json:"open,omitempty"`
	Stash      bool     `json:"stash,omitempty"`
}

func (l KeptLook) IsZero() bool {
	return len(l.Files)+len(l.Commits)+len(l.Own)+len(l.Ignored)+len(l.Submodules) == 0 && l.Stay == "" && l.Open == ""
}

func OpenWords(op string, stash, kept bool) string {
	what := "its steps"
	if stash {
		what = "its steps, and work it stashed away,"
	}
	end := "wait 7 days with the rest."
	if !kept {
		end = "are deleted with it."
	}
	return Article(op) + " " + op + " is open here: " + what + " " + end
}

func StashWords(op string) string {
	return "Work " + strings.ToLower(Article(op)) + " " + op + " stashed away: 1 commit"
}

func Article(op string) string {
	if op != "" && strings.ContainsRune("aeiou", rune(op[0])) {
		return "An"
	}
	return "A"
}

type KeptHead struct {
	Branch string `json:"branch,omitempty"`
	At     string `json:"at,omitempty"`
	HeldBy string `json:"heldBy,omitempty"`
}

const KeptFor = 7 * 24 * time.Hour

type KeepRemovalAt struct {
	ID          ID
	Trash, Repo string
	Until       time.Time
	Head        KeptHead
	Held        KeptCounts
	Look        KeptLook
	Lock        *WorktreeLock
}

type SettleCutShort struct {
	ID   ID
	Back bool
}

type PutBackCutShort struct{ ID ID }

type DeleteKeptNow struct {
	ID    ID
	Trash string
}

type KeptDeleteRequested struct{ ID, SpaceID ID }

func (KeptDeleteRequested) isEvent() {}
func (DeleteKeptNow) isCommand()     {}

type ReadKeptStay struct{ ID ID }

type KeptStayReadRequested struct{ ID ID }

type KeptStayRead struct {
	ID   ID
	Gone bool
}

func (ReadKeptStay) isCommand()        {}
func (KeptStayReadRequested) isEvent() {}
func (KeptStayRead) isCommand()        {}

type CutShortPutBackRequested struct{ ID ID }

func (CutShortPutBackRequested) isEvent() {}

type KeepUndeleted struct {
	ID    ID
	Words string
	Trash string
}

func (KeepUndeleted) isCommand() {}

func (KeepRemovalAt) isCommand()   {}
func (SettleCutShort) isCommand()  {}
func (PutBackCutShort) isCommand() {}

type RemoveAsk struct {
	ID                      ID
	WorktreeID              ID
	Files                   []string
	Commits                 []string
	Base                    string
	Hook                    string
	NoBranch                bool
	KeepRef                 string
	Unread                  string
	NoUndo                  string
	Ignored                 []string
	Path                    string
	Own                     []string
	Submodules              []string
	Open                    string
	Stash                   bool
	IgnoredFiles            int
	AsideRefused            string
	KeepRefRefused          string
	Lock                    *WorktreeLock
	Gone                    bool
	LastTry                 string
	DeleteBranch, BranchSet bool
}

type UndoRemove struct{ ID ID }

type RestoreWorktree struct {
	ID          ID
	PlaceProved bool
}

type ForgetRemoved struct{ ID ID }

type KeepRemovedBranch struct{ ID ID }

type RemovedBranchKept struct {
	ID      ID
	Ref, At string
}

func (RemovedBranchKept) isCommand() {}

func UnregisteredNotice(name, folder, trash string, remote bool) Notice {
	way := NoticeAction{Label: "Show in Finder", Cmd: ShowInFinder{Paths: []string{trash}}}
	if remote {
		way = NoticeAction{Label: "Copy Path", Cmd: CopyText{Text: folder}}
	}
	return Notice{
		Title:   "Couldn't bring back " + name,
		Body:    "git no longer has " + name + "'s registration, so Restore can't make it a worktree again: copy what you need from " + folder + ".",
		Actions: []NoticeAction{way},
	}
}

type KeptMissing struct{ ID ID }

type KeptUnregistered struct{ ID ID }

type AskRemove struct{ Ask RemoveAsk }

type AnswerRemoveAsk struct {
	ID      ID
	Unshown bool
}

type EndRemoveAsk struct{ ID ID }

type RemoveAskEnded struct{ ID, WorktreeID ID }

func (RemoveAskEnded) isEvent() {}

func (UndoRemove) isCommand()        {}
func (RestoreWorktree) isCommand()   {}
func (ForgetRemoved) isCommand()     {}
func (KeepRemovedBranch) isCommand() {}
func (KeptUnregistered) isCommand()  {}
func (KeptMissing) isCommand()       {}
func (AskRemove) isCommand()         {}
func (AnswerRemoveAsk) isCommand()   {}
func (EndRemoveAsk) isCommand()      {}

type WorktreeRestoreRequested struct{ ID, SpaceID ID }

type WorktreeRestored struct{ ID ID }

func (WorktreeRestoreRequested) isEvent() {}
func (WorktreeRestored) isEvent()         {}

func (s *State) RemovedWorktree(id ID) (RemovedWorktree, bool) {
	for _, r := range s.Removed {
		if r.Worktree.ID == id && r.Gone {
			return r, true
		}
	}
	return RemovedWorktree{}, false
}

func (a *applier) applyRemoveUndo(cmd Command) error {
	switch c := cmd.(type) {
	case UndoRemove:
		r, ok := a.s.RemovedWorktree(c.ID)
		if !ok || a.s.space(r.SpaceID) == nil {
			return ValidationError{"the worktree can no longer be brought back"}
		}
		if r.FromBento {
			return a.restoreFromBento(r)
		}
		if why := r.RestoreRefused(); why != "" {
			return ValidationError{why}
		}
		a.emit(WorktreeRestoreRequested{ID: c.ID, SpaceID: r.SpaceID})
		return nil
	case RestoreWorktree:
		return a.restoreWorktree(c)
	case ForgetRemoved:
		a.dropRemoved(c.ID)
		return nil
	case RemovedBranchKept:
		if i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID }); i >= 0 {
			a.s.Removed[i].BranchKept, a.s.Removed[i].BranchAt = c.Ref, c.At
		}
		return nil
	case KeepRemovedBranch:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID && r.Gone })
		if i < 0 {
			return nil
		}
		if b := a.s.Removed[i].Worktree.Branch; b == "" || b == "HEAD" {
			a.dropRemoved(c.ID)
			return nil
		}
		r := &a.s.Removed[i]
		r.Lasting = true
		r.Trash, r.Repo, r.KeptUntil = "", "", time.Time{}
		r.Undeleted, r.UndeletedIn = "", ""
		return nil
	case KeptMissing:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID && r.Gone && r.Trash != "" })
		if i >= 0 {
			a.s.Removed[i].Missing = true
		}
		return nil
	case KeptUnregistered:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID && r.Gone && r.Trash != "" })
		if i >= 0 {
			a.s.Removed[i].Unregistered = true
		}
		return nil
	case KeepRemovalAt:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID })
		if i < 0 {
			return NotFoundError{"removed worktree", c.ID}
		}
		r := &a.s.Removed[i]
		r.Trash, r.Repo, r.KeptUntil, r.Lasting, r.Missing = c.Trash, c.Repo, c.Until, false, false
		if c.Head != (KeptHead{}) {
			r.Head = c.Head
		}
		if c.Held != (KeptCounts{}) {
			r.Held = c.Held
		}
		if !c.Look.IsZero() {
			r.Look = c.Look
		}
		if c.Lock != nil {
			r.Lock = c.Lock
		}
		return nil
	case KeepUndeleted:
		if i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID }); i >= 0 {
			r := &a.s.Removed[i]
			r.Undeleted, r.UndeletedIn = c.Words, c.Trash
			r.SizeOf = ""
		}
		return nil
	case ReadKeptStay:
		if i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID }); i >= 0 && strings.HasPrefix(a.s.Removed[i].Look.Stay, "on ") {
			a.emit(KeptStayReadRequested{ID: c.ID})
		}
		return nil
	case KeptStayRead:
		if i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID }); i >= 0 {
			a.s.Removed[i].StayGone = c.Gone
		}
		return nil
	case DeleteKeptNow:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID })
		if i < 0 || !a.s.Removed[i].Gone || a.s.Removed[i].Trash == "" || a.s.Removed[i].KeptUntil.IsZero() {
			return ValidationError{"the worktree's files no longer wait in bento's trash"}
		}
		if r := a.s.Removed[i]; r.Trash != c.Trash {
			return ValidationError{r.Worktree.DisplayName() + " was restored and removed again since: look at it again"}
		}
		a.emit(KeptDeleteRequested{ID: c.ID, SpaceID: a.s.Removed[i].SpaceID})
		return nil
	case SettleCutShort:
		return a.settleCutShort(c)
	case PutBackCutShort:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID && !r.Gone && r.Trash != "" })
		if i < 0 {
			return ValidationError{"the worktree is no longer waiting to be put back"}
		}
		a.emit(CutShortPutBackRequested{ID: c.ID})
		return nil
	case AskRemove:
		if _, wt := a.s.worktree(c.Ask.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.Ask.WorktreeID}
		}
		ask := c.Ask
		if ask.ID == "" {
			ask.ID = a.s.newID("ask")
		}
		if a.s.removeAsked == nil {
			a.s.removeAsked = map[ID]RemoveAsk{}
		}
		for id, old := range a.s.removeAsked {
			if old.WorktreeID == ask.WorktreeID && id != ask.ID {
				a.endRemoveAsk(id)
			}
		}
		a.s.removeAsksNext = slices.DeleteFunc(a.s.removeAsksNext, func(q RemoveAsk) bool { return q.WorktreeID == ask.WorktreeID })
		if a.s.RemoveAsk != nil && a.s.RemoveAsk.WorktreeID == ask.WorktreeID {
			a.s.RemoveAsk = nil
		}
		a.s.removeAsked[ask.ID] = ask
		if a.s.RemoveAsk != nil {
			a.s.removeAsksNext = append(a.s.removeAsksNext, ask)
			return nil
		}
		a.s.RemoveAsk = &ask
		return nil
	case EndRemoveAsk:
		a.endRemoveAsk(c.ID)
		return nil
	case AnswerRemoveAsk:
		q := a.s.RemoveAsk
		if q == nil || c.ID != q.ID {
			return nil
		}
		if c.Unshown {
			a.endRemoveAsk(q.ID)
		} else {
			if a.s.removeAskShown == nil {
				a.s.removeAskShown = map[ID]bool{}
			}
			a.s.removeAskShown[q.ID] = true
		}
		a.s.RemoveAsk = nil
		if len(a.s.removeAsksNext) > 0 {
			next := a.s.removeAsksNext[0]
			a.s.removeAsksNext = a.s.removeAsksNext[1:]
			a.s.RemoveAsk = &next
		}
		return nil
	}
	return a.applyStartFromAsk(cmd)
}

func (a *applier) endRemoveAsk(id ID) {
	ask, ok := a.s.removeAsked[id]
	delete(a.s.removeAsked, id)
	delete(a.s.removeAskShown, id)
	if ok {
		a.emit(RemoveAskEnded{ID: id, WorktreeID: ask.WorktreeID})
	}
}

func (s *State) RemoveAskOpen(worktreeID ID) bool {
	for _, ask := range s.removeAsked {
		if ask.WorktreeID == worktreeID {
			return true
		}
	}
	return false
}

func (a *applier) keepRemoved(sp *Space, wt *Worktree, by string) {
	a.dropRemoved(wt.ID)
	r := RemovedWorktree{Worktree: *wt, SpaceID: sp.ID, By: by}
	r.Worktree.Tabs = slices.Clone(wt.Tabs)
	for _, ag := range a.s.Agents {
		if ag.WorktreeID == wt.ID {
			r.Agents = append(r.Agents, ag)
		}
	}
	for _, e := range a.s.Recent {
		if e.WorktreeID == wt.ID {
			r.Recent = append(r.Recent, e)
		}
	}
	a.s.Removed = append(a.s.Removed, r)
}

func (a *applier) settleRemoved(sp *Space, wt *Worktree, keep bool) {
	i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == wt.ID })
	if i < 0 || !keep && (wt.Branch == "" || wt.Branch == "HEAD") {
		a.dropRemoved(wt.ID)
		return
	}
	r := &a.s.Removed[i]
	r.Lasting = !keep
	tabs, active := r.Worktree.Tabs, r.Worktree.ActiveTabID
	r.Worktree = *wt
	r.Worktree.Tabs, r.Worktree.ActiveTabID = tabs, active
	r.Index = slices.IndexFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == wt.ID })
	r.Gone, r.At = true, a.now
	r.Worktree.RemoveOnMerge = nil
}

func (a *applier) giveBackTabs(sp *Space, wt *Worktree) {
	i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == wt.ID })
	if i < 0 {
		return
	}
	r := a.s.Removed[i]
	a.dropRemoved(wt.ID)
	if len(wt.Tabs) > 0 || len(r.Worktree.Tabs) == 0 {
		return
	}
	wt.Tabs, wt.ActiveTabID = endedTerms(r.Worktree.Tabs), r.Worktree.ActiveTabID
	a.returnAgents(r.Agents)
	a.returnRecent(r.Recent)
	a.emit(WorktreeRestored{ID: wt.ID})
}

func (a *applier) settleCutShort(c SettleCutShort) error {
	i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID && !r.Gone })
	if i < 0 {
		return ValidationError{"no removal of it was cut short"}
	}
	r := a.s.Removed[i]
	sp, wt := a.s.worktree(c.ID)
	switch {
	case c.Back && wt != nil:
		wt.Removing = false
		a.giveBackTabs(sp, wt)
	case c.Back:
		a.s.Removed[i].Gone = true
		if err := a.restoreWorktree(RestoreWorktree{ID: c.ID}); err != nil {
			a.s.Removed[i].Gone = false
			return err
		}
		return nil
	case wt != nil:
		wt.Removing = true
		a.s.Removed[i].Trash, a.s.Removed[i].Repo, a.s.Removed[i].KeptUntil = "", "", time.Time{}
		return a.finishRemoval(FinishRemoval{ID: c.ID, Removed: true})
	default:
		if b := r.Worktree.Branch; b == "" || b == "HEAD" {
			a.dropRemoved(c.ID)
			return nil
		}
		rr := &a.s.Removed[i]
		rr.Gone, rr.Lasting, rr.At = true, true, a.now
		rr.Trash, rr.Repo, rr.KeptUntil = "", "", time.Time{}
	}
	return nil
}

func (s *State) cutShortAt(space ID, f WorktreeInfo) bool {
	return slices.ContainsFunc(s.Removed, func(r RemovedWorktree) bool {
		return !r.Gone && r.SpaceID == space && r.Worktree.RemEnv == f.RemEnv && r.Worktree.Path == f.Path
	})
}

func (s *State) CutShortRemovals() []RemovedWorktree {
	var out []RemovedWorktree
	for _, r := range s.Removed {
		if !r.Gone {
			out = append(out, r)
		}
	}
	return out
}

func (s *State) ExpiredKept(now time.Time) []RemovedWorktree {
	var out []RemovedWorktree
	for i := range s.Removed {
		r := &s.Removed[i]
		if r.Trash == "" || !r.Gone || r.KeptUntil.IsZero() || now.Before(r.KeptUntil) {
			continue
		}
		out = append(out, *r)
	}
	return out
}

func (a *applier) returnAgents(agents []Agent) {
	for _, ag := range agents {
		if ag.Status == Working || ag.Status == Blocked {
			ag.Status = Interrupted
			if a.s.Settings.AfterRestart == AfterRestartIdle {
				ag.Status = Idle
			}
		}
		ag.Resuming = false
		a.s.Agents = append(a.s.Agents, ag)
	}
}

func endedTerms(tabs []Tab) []Tab {
	out := slices.Clone(tabs)
	for i := range out {
		out[i].Panes = slices.Clone(out[i].Panes)
		for j := range out[i].Panes {
			p := &out[i].Panes[j]
			p.HelperTerm, p.KeptCmd = "", nil
			if p.JoinedFrom == "" {
				p.RemEnvTerm = ""
			}
		}
	}
	return out
}

func (a *applier) returnRecent(entries []RecentTab) {
	a.s.Recent = append(a.s.Recent, entries...)
	if len(a.s.Recent) > MaxRecentTabs {
		a.s.Recent = a.s.Recent[:MaxRecentTabs]
	}
}

func (a *applier) dropRemoved(id ID) {
	a.s.Removed = slices.DeleteFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == id })
}

func (a *applier) restoreWorktree(c RestoreWorktree) error {
	r, ok := a.s.RemovedWorktree(c.ID)
	if !ok {
		return ValidationError{"the worktree can no longer be brought back"}
	}
	sp := a.s.space(r.SpaceID)
	if sp == nil {
		return NotFoundError{"space", r.SpaceID}
	}
	if c.PlaceProved {
		main, _ := sp.MainCheckout()
		sp.Worktrees = slices.DeleteFunc(sp.Worktrees, func(w Worktree) bool {
			return w.Path == r.Worktree.Path && w.ID != c.ID && w.ID != main.ID && len(w.Tabs) == 0
		})
	}
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if w.Path == r.Worktree.Path || w.ID == c.ID {
			return ValidationError{"a worktree is at its place again"}
		}
	}
	if r.Lasting {
		for i := range sp.Worktrees {
			w := &sp.Worktrees[i]
			if w.Branch == r.Worktree.Branch && w.RemEnv == r.Worktree.RemEnv {
				return ValidationError{"its branch " + w.Branch + " is checked out in " + w.DisplayName() + " on " + a.s.PlaceName(w.RemEnv)}
			}
		}
	}
	a.dropRemoved(c.ID)
	wt := r.Worktree
	wt.Removing = false
	wt.Tabs = endedTerms(wt.Tabs)
	at := min(max(r.Index, 1), len(sp.Worktrees))
	sp.Worktrees = slices.Insert(sp.Worktrees, at, wt)
	a.returnAgents(r.Agents)
	a.returnRecent(r.Recent)
	a.emit(WorktreeCreated{wt.ID})
	a.emit(WorktreeRestored{ID: wt.ID})
	a.setSelection(sp.ID, wt.ID, wt.ActiveTabID)
	return nil
}

func (s *State) ExpiredRemovals(now time.Time) []ID {
	var out []ID
	for _, r := range s.Removed {
		if (r.Lasting || r.FromBento) && r.Trash == "" && r.Undeleted == "" && !now.Before(r.At.Add(RemovedFor)) {
			out = append(out, r.Worktree.ID)
		}
	}
	return out
}

func (s *State) Recoverable() []RemovedWorktree {
	var out []RemovedWorktree
	for _, r := range s.Removed {
		if r.Gone && s.space(r.SpaceID) != nil {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b RemovedWorktree) int { return b.At.Compare(a.At) })
	return out
}

func (s *State) RemovedOnBranch(space, remEnv ID, branch string) []ID {
	var out []ID
	for _, r := range s.Removed {
		if r.SpaceID == space && r.Worktree.RemEnv == remEnv && r.Worktree.Branch == branch {
			out = append(out, r.Worktree.ID)
		}
	}
	return out
}

func (r RemovedWorktree) Title() string {
	for i := range r.Worktree.Tabs {
		t := &r.Worktree.Tabs[i]
		if t.ID == r.Worktree.ActiveTabID && t.Title != "" {
			return t.Title
		}
	}
	for i := range r.Worktree.Tabs {
		t := &r.Worktree.Tabs[i]
		if t.Title != "" {
			return t.Title
		}
	}
	return r.Worktree.DisplayName()
}
