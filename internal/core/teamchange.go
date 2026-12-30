package core

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
)

type TeamSettings struct {
	Applied map[string]string `json:"applied,omitempty"`
	Waiting []TeamChange      `json:"waiting,omitempty"`
	Recent  []TeamChange      `json:"recent,omitempty"`
	Why     string            `json:"why,omitempty"`
	Changed time.Time         `json:"changed,omitzero"`
}

func (t TeamSettings) JustChanged(key string) (TeamChange, bool) {
	if t.Changed.IsZero() {
		return TeamChange{}, false
	}
	for _, c := range t.Recent {
		if c.Key == key && c.At.Equal(t.Changed) && !c.Allowed {
			return c, true
		}
	}
	return TeamChange{}, false
}

type TeamChange struct {
	Key     string     `json:"key"`
	Label   string     `json:"label"`
	Was     string     `json:"was,omitempty"`
	Now     string     `json:"now,omitempty"`
	Hash    string     `json:"hash,omitempty"`
	Looser  bool       `json:"looser,omitempty"`
	Script  bool       `json:"script,omitempty"`
	Kept    bool       `json:"kept,omitempty"`
	InUse   string     `json:"inUse,omitempty"`
	Allowed bool       `json:"allowed,omitempty"`
	ByTrust bool       `json:"byTrust,omitempty"`
	Unread  string     `json:"unread,omitempty"`
	From    TeamCommit `json:"from,omitzero"`
	At      time.Time  `json:"at"`
}

type TeamCommit struct {
	By      string    `json:"by,omitempty"`
	Hash    string    `json:"hash,omitempty"`
	Subject string    `json:"subject,omitempty"`
	When    time.Time `json:"when,omitzero"`
}

func (t TeamSettings) Asking() []TeamChange {
	return slices.DeleteFunc(slices.Clone(t.Waiting), func(c TeamChange) bool { return c.Kept })
}

func (c TeamChange) NowInUse() bool { return c.InUse != "" && c.InUse == c.Now }

func (t TeamSettings) InUseWithoutRecord() bool {
	return slices.ContainsFunc(t.Asking(), func(c TeamChange) bool { return c.InUse != "" })
}

func (t TeamSettings) answering(keys []string) []TeamChange {
	if len(keys) == 0 {
		return t.Asking()
	}
	return slices.DeleteFunc(slices.Clone(t.Waiting), func(c TeamChange) bool { return !slices.Contains(keys, c.Key) })
}

func (t TeamSettings) Held() map[string]string {
	if len(t.Waiting) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, c := range t.Waiting {
		out[c.Key] = t.Applied[c.Key]
	}
	return out
}

const TeamNoticeKind = "team-settings"

const FilesWaitNoticeKind = "space-files-wait"

func OpensOverview(kind string) bool { return kind == TeamNoticeKind || kind == FilesWaitNoticeKind }

const recentKept = 20

type SetTeamSettings struct {
	SpaceID ID
	Values  map[string]string
	Waiting []TeamChange
	Applied []TeamChange
	Allow   []RecordedValue
	Why     string
}

type SetTeamChangesFrom struct {
	SpaceID ID
	At      time.Time
	From    TeamCommit
}

type AllowTeamChanges struct {
	SpaceID ID
	Keys    []string
	Shown   []string
}

type KeepMineTeamChanges struct {
	SpaceID ID
	Keys    []string
	Shown   []string
}

type RevokeTeamValues struct {
	SpaceID ID
	Changes []TeamChange
}

func TeamShown(cs []TeamChange) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Key+"\x00"+c.Hash+"\x00"+c.Now)
	}
	slices.Sort(out)
	return out
}

func shownStale(sp *Space, shown []string, now []TeamChange) error {
	if shown == nil || slices.Equal(shown, TeamShown(now)) {
		return nil
	}
	return ValidationError{sp.Name + "'s space.yml changed while it was shown: nothing was answered; answer what it says now"}
}

type TeamChangesAllowed struct {
	SpaceID ID
	Changes []TeamChange
}

type UndoTeamAnswer struct {
	SpaceID ID
	Changes []TeamChange
	Allowed bool
}

type TeamAnswerUndone struct {
	SpaceID ID
	Changes []TeamChange
	Allowed bool
}

const (
	TeamUndoFor    = 10 * time.Second
	TeamAnswerKind = "team-answer"
)

type TeamSettingsChanged struct{ SpaceID ID }

type TeamTakenOut struct{ SpaceID ID }

func (SetTeamSettings) isCommand()     {}
func (RevokeTeamValues) isCommand()    {}
func (SetTeamChangesFrom) isCommand()  {}
func (AllowTeamChanges) isCommand()    {}
func (KeepMineTeamChanges) isCommand() {}
func (TeamChangesAllowed) isEvent()    {}
func (UndoTeamAnswer) isCommand()      {}
func (TeamAnswerUndone) isEvent()      {}
func (TeamSettingsChanged) isEvent()   {}
func (TeamTakenOut) isEvent()          {}

func (a *applier) applyTeam(cmd Command) error {
	switch c := cmd.(type) {
	case SetTeamSettings:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		t := &sp.Team
		was := t.Held()
		a.allowValues(sp.Repo(), c.Allow)
		t.Why = c.Why
		t.Applied = maps.Clone(c.Values)
		if t.Applied == nil {
			t.Applied = map[string]string{}
		}
		t.Waiting = slices.Clone(c.Waiting)
		t.Recent = addRecent(t.Recent, c.Applied)
		t.Changed = time.Time{}
		for _, ch := range c.Applied {
			if ch.At.After(t.Changed) {
				t.Changed = ch.At
			}
		}
		a.unaskedApply(sp, c.Applied)
		for i, ch := range teamChanges(*sp, c.Applied) {
			if c.Applied[i].ByTrust {
				ch.Why = UnaskedWhy
			}
			a.made(ch)
		}
		if len(c.Applied) > 0 || !maps.Equal(was, t.Held()) {
			a.emit(TeamSettingsChanged{SpaceID: sp.ID})
		}
		return nil
	case SetTeamChangesFrom:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		keys := map[string]bool{}
		fill := func(changes []TeamChange) {
			for i := range changes {
				if changes[i].At.Equal(c.At) && changes[i].From == (TeamCommit{}) {
					changes[i].From = c.From
					keys[changes[i].Key] = true
				}
			}
		}
		fill(sp.Team.Waiting)
		fill(sp.Team.Recent)
		if r := a.s.Sandboxing.Record(sp.Repo()); r != nil {
			for i := range r.Unasked {
				if u := &r.Unasked[i]; u.SpaceID == sp.ID && u.At.Equal(c.At) && u.From == (TeamCommit{}) {
					u.From = c.From
				}
			}
		}
		for i := range a.s.SettingsHistory {
			h := &a.s.SettingsHistory[i]
			if h.SpaceID == sp.ID && h.By == SetByTeam && keys[h.Key] && h.From == (TeamCommit{}) {
				h.From = c.From
			}
		}
		return nil
	case AllowTeamChanges, KeepMineTeamChanges:
		var id ID
		var keys, shown []string
		allow := false
		switch c := c.(type) {
		case AllowTeamChanges:
			id, keys, shown, allow = c.SpaceID, c.Keys, c.Shown, true
		case KeepMineTeamChanges:
			id, keys, shown = c.SpaceID, c.Keys, c.Shown
		}
		sp := a.s.space(id)
		if sp == nil {
			return NotFoundError{"space", id}
		}
		if err := shownStale(sp, shown, sp.Team.answering(keys)); err != nil {
			return err
		}
		done := a.answerTeam(sp, keys, allow)
		if len(done) == 0 {
			return nil
		}
		sp.Team.Changed = time.Time{}
		a.teamAnswerNotice(sp, done, allow)
		a.emit(TeamSettingsChanged{SpaceID: sp.ID})
		if !allow && slices.ContainsFunc(done, func(c TeamChange) bool { return c.InUse != "" }) {
			a.emit(TeamTakenOut{SpaceID: sp.ID})
		}
		return nil
	case RevokeTeamValues:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		t := &sp.Team
		t.Changed = time.Time{}
		var gone []TeamChange
		for _, ch := range c.Changes {
			if now, ok := t.Applied[ch.Key]; !ok || now != ch.Now || ch.Now == "" {
				continue
			}
			delete(t.Applied, ch.Key)
			t.Recent = slices.DeleteFunc(t.Recent, func(r TeamChange) bool { return r.Key == ch.Key && r.Now == ch.Now })
			t.Waiting = slices.DeleteFunc(t.Waiting, func(w TeamChange) bool { return w.Key == ch.Key })
			w := ch
			w.Was, w.Looser, w.Kept, w.Allowed, w.At = "", true, true, false, a.now
			t.Waiting = append(t.Waiting, w)
			gone = append(gone, w)
			hc := macChange(*sp, TeamKeptKey(ch.Key), cmpOr(ch.Label, ch.Key), "allowed", "not allowed")
			hc.By, hc.On = SetByYou, "with Revoke"
			a.made(hc)
		}
		if len(gone) == 0 {
			return nil
		}
		a.answerValues(sp.Repo(), gone, false)
		for _, g := range gone {
			a.s.Sandboxing.record(sp.Repo()).put(RecordedValue{Key: g.Key, Hash: g.Hash, Refused: true, Revoked: true, At: a.now})
		}
		a.emit(TeamAnswerUndone{SpaceID: sp.ID, Changes: gone, Allowed: true})
		a.emit(TeamSettingsChanged{SpaceID: sp.ID})
		return nil
	case UndoTeamAnswer:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		t := &sp.Team
		t.Changed = time.Time{}
		var back []TeamChange
		for _, ch := range c.Changes {
			if c.Allowed {
				if now, ok := t.Applied[ch.Key]; ok != (ch.Now != "") || now != ch.Now {
					continue
				}
				if ch.Was == "" {
					delete(t.Applied, ch.Key)
				} else {
					t.Applied[ch.Key] = ch.Was
				}
				t.Recent = slices.DeleteFunc(t.Recent, func(r TeamChange) bool { return r.Key == ch.Key && r.Allowed && r.Now == ch.Now })
			} else {
				i := slices.IndexFunc(t.Waiting, func(w TeamChange) bool { return w.Key == ch.Key && w.Now == ch.Now && w.Kept })
				if i < 0 {
					continue
				}
				t.Waiting = slices.Delete(t.Waiting, i, i+1)
			}
			if ch.InUse != "" {
				if t.Applied == nil {
					t.Applied = map[string]string{}
				}
				t.Applied[ch.Key] = ch.InUse
			}
			was := "not allowed"
			if c.Allowed {
				was = "allowed"
			}
			hc := macChange(*sp, TeamUndoneKey(ch.Key), cmpOr(ch.Label, ch.Key), was, "waits for you")
			hc.By, hc.On = SetByYou, "with Undo"
			a.made(hc)
			ch.Allowed, ch.Kept = false, false
			t.Waiting = append(t.Waiting, ch)
			back = append(back, ch)
		}
		a.unanswerValues(sp.Repo(), back, c.Allowed)
		if r := a.s.Sandboxing.Record(sp.Repo()); (r == nil || r.Answered.IsZero()) && t.InUseWithoutRecord() {
			t.Why = TeamWaitsNoRecord
		}
		a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == TeamAnswerKind && n.SpaceID == sp.ID })
		a.emit(NoticesChanged{})
		if len(back) == 0 {
			return nil
		}
		a.emit(TeamAnswerUndone{SpaceID: sp.ID, Changes: back, Allowed: c.Allowed})
		a.emit(TeamSettingsChanged{SpaceID: sp.ID})
		return nil
	case SetSpaceOwn:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if maps.Equal(sp.Own, c.Values) {
			a.same = true
			return nil
		}
		sp.Own = maps.Clone(c.Values)
		return nil
	case SetAllowGiven:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if c.Given == nil {
			sp.AllowGiven = nil
			return nil
		}
		given := *c.Given
		sp.AllowGiven = &given
		return nil
	case KeepRecordsSince:
		if a.s.Sandboxing.RecordsSince.IsZero() {
			a.s.Sandboxing.RecordsSince = c.At.Round(0).UTC()
		}
		return nil
	case SetLocalFinding:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if c.Finding == nil && sp.LocalFinding == nil || c.Finding != nil && sp.LocalFinding != nil && *c.Finding == *sp.LocalFinding {
			return nil
		}
		if c.Finding != nil {
			f := *c.Finding
			sp.LocalFinding = &f
		} else {
			sp.LocalFinding = nil
		}
		a.emit(TeamSettingsChanged{SpaceID: sp.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) answerTeam(sp *Space, keys []string, allow bool) []TeamChange {
	t := &sp.Team
	picked := func(ch TeamChange) bool {
		if len(keys) == 0 {
			return !ch.Kept
		}
		return slices.Contains(keys, ch.Key)
	}
	var done []TeamChange
	next := t.Waiting[:0:0]
	for _, ch := range t.Waiting {
		switch {
		case !picked(ch):
			next = append(next, ch)
		case allow:
			if t.Applied == nil {
				t.Applied = map[string]string{}
			}
			if ch.Now == "" {
				delete(t.Applied, ch.Key)
			} else {
				t.Applied[ch.Key] = ch.Now
			}
			ch.Allowed, ch.Kept, ch.At = true, false, a.now
			done = append(done, ch)
		default:
			ch.Kept = true
			done = append(done, ch)
			if ch.InUse != "" {
				if ch.Was == "" {
					delete(t.Applied, ch.Key)
				} else {
					t.Applied[ch.Key] = ch.Was
				}
				ch.InUse = ""
			}
			next = append(next, ch)
		}
	}
	if len(done) == 0 {
		return nil
	}
	t.Waiting = next
	a.answerValues(sp.Repo(), done, allow)
	if len(t.Asking()) == 0 {
		t.Why = ""
	}
	if allow {
		recent := slices.Clone(done)
		for i := range recent {
			recent[i].InUse = ""
		}
		t.Recent = addRecent(t.Recent, recent)
		for _, ch := range teamChanges(*sp, done) {
			ch.Why = "you allowed it"
			a.made(ch)
		}
		a.emit(TeamChangesAllowed{SpaceID: sp.ID, Changes: done})
	}
	if !allow {
		for _, tc := range done {
			a.made(macChange(*sp, TeamKeptKey(tc.Key), cmpOr(tc.Label, tc.Key), "waits for you", "not allowed"))
		}
	}
	return done
}

func (a *applier) teamAnswerNotice(sp *Space, done []TeamChange, allow bool) {
	var names []string
	for _, ch := range done {
		names = append(names, cmp.Or(ch.Label, ch.Key)+" "+cmp.Or(ch.Now, "not set"))
	}
	it, they := "it", "It"
	if len(done) > 1 {
		it, they = "them", "They"
	}
	title := "Allowed for " + sp.Name + ": " + strings.Join(names, ", ")
	body := "New agents of " + sp.Name + " get it; running ones keep theirs until a restart."
	if !slices.ContainsFunc(done, func(c TeamChange) bool { return !c.NowInUse() }) {
		body = they + " stay in use; nothing restarts."
	}
	if !allow {
		title = "Not allowed for " + sp.Name + ": " + strings.Join(names, ", ")
		body = "Its agents keep yours; the team's change stays out until the team changes it again."
		if slices.ContainsFunc(done, func(c TeamChange) bool { return c.InUse != "" }) {
			body = "New agents of " + sp.Name + " start without " + it + "; running ones keep " + it + " until they restart."
		}
	}
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == TeamAnswerKind && n.SpaceID == sp.ID })
	a.s.Notices = append(a.s.Notices, Notice{
		ID: a.s.newID("notice"), Kind: TeamAnswerKind, SpaceID: sp.ID, Info: true,
		Hidden: true,
		Title:  title, Body: body, Until: a.now.Add(TeamUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: UndoTeamAnswer{SpaceID: sp.ID, Changes: slices.Clone(done), Allowed: allow}}},
	})
	a.emit(NoticesChanged{})
}

func addRecent(recent, changes []TeamChange) []TeamChange {
	if len(changes) == 0 {
		return recent
	}
	out := slices.Clone(changes)
	for _, r := range recent {
		if !slices.ContainsFunc(changes, func(c TeamChange) bool { return c.Key == r.Key }) {
			out = append(out, r)
		}
	}
	if len(out) > recentKept {
		out = out[:recentKept]
	}
	return out
}
