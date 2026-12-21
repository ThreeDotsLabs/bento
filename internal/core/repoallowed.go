package core

import (
	"errors"
	"slices"
	"time"
)

type RepoState string

const (
	RepoRestricted RepoState = ""
	RepoTrusted    RepoState = "trusted"
)

type AllowedWhy string

const (
	AllowedByUser    AllowedWhy = ""
	AllowedAsWritten AllowedWhy = "written"
	AllowedTighter   AllowedWhy = "tighter"
	AllowedTrusted   AllowedWhy = "trusted"
)

type RecordedValue struct {
	Key     string     `json:"key"`
	Hash    string     `json:"hash"`
	Refused bool       `json:"refused,omitempty"`
	Revoked bool       `json:"revoked,omitempty"`
	Why     AllowedWhy `json:"why,omitempty"`
	At      time.Time  `json:"at"`
}

type RepoRecord struct {
	Repo         string          `json:"repo"`
	State        RepoState       `json:"state,omitempty"`
	Answered     time.Time       `json:"answered,omitzero"`
	Values       []RecordedValue `json:"values,omitempty"`
	TrustedSince time.Time       `json:"trustedSince,omitzero"`
	TrustedVia   TrustVia        `json:"trustedVia,omitempty"`
	Unasked      []UnaskedApply  `json:"unasked,omitempty"`
}

func (r *RepoRecord) Trusted() bool { return r != nil && r.State == RepoTrusted }

func (r *RepoRecord) Allows(key, hash string) bool {
	if r == nil {
		return false
	}
	return slices.ContainsFunc(r.Values, func(v RecordedValue) bool { return v.Key == key && v.Hash == hash && !v.Refused })
}

func (r *RepoRecord) Refuses(key, hash string) bool {
	if r == nil {
		return false
	}
	return slices.ContainsFunc(r.Values, func(v RecordedValue) bool { return v.Key == key && v.Hash == hash && v.Refused })
}

func (r *RepoRecord) put(v RecordedValue) {
	r.Values = slices.DeleteFunc(r.Values, func(x RecordedValue) bool { return x.Key == v.Key && x.Hash == v.Hash })
	r.Values = append(r.Values, v)
}

func (s SandboxSettings) Record(repo string) *RepoRecord {
	if repo == "" {
		return nil
	}
	for i := range s.Records {
		if s.Records[i].Repo == repo {
			return &s.Records[i]
		}
	}
	return nil
}

func (s *SandboxSettings) record(repo string) *RepoRecord {
	if r := s.Record(repo); r != nil {
		return r
	}
	s.Records = append(s.Records, RepoRecord{Repo: repo})
	return &s.Records[len(s.Records)-1]
}

func (s *State) NeverAnswered(spaceID ID) bool {
	sp := s.space(spaceID)
	if sp == nil {
		return false
	}
	if r := s.Sandboxing.Record(sp.Repo()); r != nil && (!r.Answered.IsZero() || r.Trusted()) {
		return false
	}
	return len(sp.Team.Asking()) > 0
}

type FileWaits struct {
	SpaceID ID
	Space   string
	Rows    int
}

func (r *RepoRecord) LastAllowed() time.Time {
	var at time.Time
	if r == nil {
		return at
	}
	for _, v := range r.Values {
		if !v.Refused && v.Why == AllowedByUser && v.At.After(at) {
			at = v.At
		}
	}
	return at
}

func (e *FileWaits) Error() string { return e.Space + "'s space.yml needs your review" }

func (e *FileWaits) ToolWords() string {
	return "Not started: " + e.Space + "'s space.yml needs the user's review, in Settings › " + e.Space + " › Overview. Call again after they review it."
}

func FileWaitsOf(err error) *FileWaits {
	var w *FileWaits
	if errors.As(err, &w) {
		return w
	}
	return nil
}

func (s *State) StartStops(spaceID ID) *FileWaits {
	if !s.NeverAnswered(spaceID) {
		return nil
	}
	sp := s.space(spaceID)
	if sp.Team.Why == TeamWaitsNoRecord {
		return nil
	}
	return &FileWaits{SpaceID: sp.ID, Space: sp.Name, Rows: len(sp.Team.Asking())}
}

func (s *State) StoppedForFileAnswered() []ID {
	var out []ID
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if s.NeverAnswered(sp.ID) {
			continue
		}
		for j := range sp.Worktrees {
			tabs := sp.Worktrees[j].Tabs
			for t := range tabs {
				for k := range tabs[t].Panes {
					if p := &tabs[t].Panes[k]; p.StartErrorWaits {
						out = append(out, p.ID)
					}
				}
			}
		}
	}
	return out
}

type KeepRecordsSince struct{ At time.Time }

func (KeepRecordsSince) isCommand() {}

const (
	TeamWaitsNew      = "new"
	TeamWaitsNoRecord = "no-record"
)

type LocalFinding struct {
	Path string `json:"path"`
	Why  string `json:"why"`
	Fix  string `json:"fix,omitempty"`
}

type SetLocalFinding struct {
	SpaceID ID
	Finding *LocalFinding
}

func (SetLocalFinding) isCommand() {}

type SetSpaceOwn struct {
	SpaceID ID
	Values  map[string]string
}

func (SetSpaceOwn) isCommand() {}

type ValueCheck func(key, value string) error

type NotAllowedError struct {
	Space, Key, Label string
	Value             string
	Waits             bool
}

func (e *NotAllowedError) Error() string {
	what := e.Key
	if e.Label != "" {
		what = e.Label + " (" + e.Key + ")"
	}
	return e.Space + "'s space.yml: " + what + " isn't allowed on this Mac"
}

func NotAllowedOf(err error) *NotAllowedError {
	var na *NotAllowedError
	if errors.As(err, &na) {
		return na
	}
	return nil
}

func (a *applier) allowValues(repo string, vals []RecordedValue) {
	if repo == "" || len(vals) == 0 {
		return
	}
	r := a.s.Sandboxing.record(repo)
	for _, v := range vals {
		if v.At.IsZero() {
			v.At = a.now
		}
		v.Refused = false
		r.put(v)
	}
}

func (a *applier) answerValues(repo string, changes []TeamChange, allow bool) {
	if repo == "" || len(changes) == 0 {
		return
	}
	r := a.s.Sandboxing.record(repo)
	if r.Answered.IsZero() {
		r.Answered = a.now
	}
	for _, c := range changes {
		r.put(RecordedValue{Key: c.Key, Hash: c.Hash, Refused: !allow, At: a.now})
	}
}

func (a *applier) unanswerValues(repo string, changes []TeamChange, allow bool) {
	r := a.s.Sandboxing.Record(repo)
	if r == nil {
		return
	}
	for _, c := range changes {
		r.Values = slices.DeleteFunc(r.Values, func(v RecordedValue) bool {
			return v.Key == c.Key && v.Hash == c.Hash && v.Refused == !allow && v.Why == AllowedByUser
		})
	}
	if !slices.ContainsFunc(r.Values, func(v RecordedValue) bool { return v.Why == AllowedByUser }) {
		r.Answered = time.Time{}
	}
}

func mergeRecords(rs []RepoRecord) []RepoRecord {
	var out []RepoRecord
	for _, r := range rs {
		i := slices.IndexFunc(out, func(x RepoRecord) bool { return x.Repo == r.Repo })
		if i < 0 {
			out = append(out, r)
			continue
		}
		into := &out[i]
		if into.Answered.IsZero() || !r.Answered.IsZero() && r.Answered.Before(into.Answered) {
			into.Answered = r.Answered
		}
		if r.State != RepoRestricted {
			into.State = r.State
			if into.TrustedSince.IsZero() || !r.TrustedSince.IsZero() && r.TrustedSince.Before(into.TrustedSince) {
				into.TrustedSince, into.TrustedVia = r.TrustedSince, r.TrustedVia
			}
		}
		into.Unasked = append(into.Unasked, r.Unasked...)
		slices.SortStableFunc(into.Unasked, func(a, b UnaskedApply) int { return b.At.Compare(a.At) })
		for _, v := range r.Values {
			if !slices.ContainsFunc(into.Values, func(x RecordedValue) bool { return x.Key == v.Key && x.Hash == v.Hash }) {
				into.Values = append(into.Values, v)
			}
		}
	}
	return out
}

func (e *NotAllowedError) SettingRow() string { return e.Key }
