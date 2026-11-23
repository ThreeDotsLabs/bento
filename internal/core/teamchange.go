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
}

type TeamChange struct {
	Key     string     `json:"key"`
	Label   string     `json:"label"`
	Was     string     `json:"was,omitempty"`
	Now     string     `json:"now,omitempty"`
	Looser  bool       `json:"looser,omitempty"`
	Script  bool       `json:"script,omitempty"`
	Kept    bool       `json:"kept,omitempty"`
	Allowed bool       `json:"allowed,omitempty"`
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

const recentKept = 20

type SetTeamSettings struct {
	SpaceID ID
	Values  map[string]string
	Waiting []TeamChange
	Applied []TeamChange
}

type SetTeamChangesFrom struct {
	SpaceID ID
	At      time.Time
	From    TeamCommit
}

type AllowTeamChanges struct {
	SpaceID ID
	Keys    []string
}

type KeepMineTeamChanges struct {
	SpaceID ID
	Keys    []string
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

func (SetTeamSettings) isCommand()     {}
func (SetTeamChangesFrom) isCommand()  {}
func (AllowTeamChanges) isCommand()    {}
func (KeepMineTeamChanges) isCommand() {}
func (TeamChangesAllowed) isEvent()    {}
func (UndoTeamAnswer) isCommand()      {}
func (TeamAnswerUndone) isEvent()      {}
func (TeamSettingsChanged) isEvent()   {}

func (a *applier) applyTeam(cmd Command) error {
	switch c := cmd.(type) {
	case SetTeamSettings:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		t := &sp.Team
		was := t.Held()
		t.Applied = maps.Clone(c.Values)
		if t.Applied == nil {
			t.Applied = map[string]string{}
		}
		t.Waiting = slices.Clone(c.Waiting)
		t.Recent = addRecent(t.Recent, c.Applied)
		for _, ch := range teamChanges(*sp, c.Applied) {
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
		for i := range a.s.SettingsHistory {
			h := &a.s.SettingsHistory[i]
			if h.SpaceID == sp.ID && h.By == SetByTeam && keys[h.Key] && h.From == (TeamCommit{}) {
				h.From = c.From
			}
		}
		return nil
	case AllowTeamChanges, KeepMineTeamChanges:
		var id ID
		var keys []string
		allow := false
		switch c := c.(type) {
		case AllowTeamChanges:
			id, keys, allow = c.SpaceID, c.Keys, true
		case KeepMineTeamChanges:
			id, keys = c.SpaceID, c.Keys
		}
		sp := a.s.space(id)
		if sp == nil {
			return NotFoundError{"space", id}
		}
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
				next = append(next, ch)
				done = append(done, ch)
			}
		}
		if len(done) == 0 {
			return nil
		}
		t.Waiting = next
		if allow {
			t.Recent = addRecent(t.Recent, done)
			for _, ch := range teamChanges(*sp, done) {
				ch.Why = "you allowed it"
				a.made(ch)
			}
			a.emit(TeamChangesAllowed{SpaceID: sp.ID, Changes: done})
		}
		if !allow {
			for _, tc := range done {
				a.made(macChange(*sp, TeamKeptKey(tc.Key), "Kept yours over the team's: "+cmpOr(tc.Label, tc.Key), "the team's "+cmpOr(tc.Now, "not set")+" waits", "yours kept"))
			}
		}
		a.teamAnswerNotice(sp, done, allow)
		a.emit(TeamSettingsChanged{SpaceID: sp.ID})
		return nil
	case UndoTeamAnswer:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		t := &sp.Team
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
			ch.Allowed, ch.Kept = false, false
			t.Waiting = append(t.Waiting, ch)
			back = append(back, ch)
		}
		a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == TeamAnswerKind && n.SpaceID == sp.ID })
		a.emit(NoticesChanged{})
		if len(back) == 0 {
			return nil
		}
		a.emit(TeamAnswerUndone{SpaceID: sp.ID, Changes: back, Allowed: c.Allowed})
		a.emit(TeamSettingsChanged{SpaceID: sp.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) teamAnswerNotice(sp *Space, done []TeamChange, allow bool) {
	var names []string
	for _, ch := range done {
		names = append(names, cmp.Or(ch.Label, ch.Key)+" "+cmp.Or(ch.Now, "not set"))
	}
	title := "Allowed for " + sp.Name + ": " + strings.Join(names, ", ")
	body := "New agents of " + sp.Name + " get it; running ones keep theirs until a restart."
	if !allow {
		title = "Not allowed for " + sp.Name + ": " + strings.Join(names, ", ")
		body = "Its agents keep yours; the team's change stays out until the team changes it again."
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
