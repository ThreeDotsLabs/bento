package core

import (
	"slices"
	"strings"
	"time"
)

type TrustAsker string

const (
	TrustByHand TrustAsker = "hand"
	TrustByCard TrustAsker = "card"
)

type TrustVia string

const (
	TrustViaNewSpace TrustVia = "new-space"
	TrustViaPrompt   TrustVia = "prompt"
	TrustViaSettings TrustVia = "settings"
	TrustViaCard     TrustVia = "card"
)

func (v TrustVia) Words() string {
	switch v {
	case TrustViaNewSpace:
		return "in New Space"
	case TrustViaPrompt:
		return "on the prompt"
	case TrustViaSettings:
		return "in Settings"
	case TrustViaCard:
		return "on an agent's card"
	}
	return ""
}

const RepoTrustKey = "mac.repository-trust"

const (
	RepoTrustTrusted    = "trusted"
	RepoTrustRestricted = "restricted"
)

const RepoTrustRisk = "Anyone who can change space.yml can run commands on your Mac."

func RepoTrustLine(space string) string {
	return "Every agent in " + space + ", every later change, until you revoke it in Settings › " + space + " › Overview."
}

const UnaskedWhy = "applied without asking: the repository is Trusted"

type SetRepoTrust struct {
	SpaceID ID
	Trusted bool
	Asker   TrustAsker
	CardID  ID
	ItemID  ID
	Via     TrustVia
	Shown   []string
}

type RepoTrustChanged struct {
	Repo    string
	Trusted bool
}

func (SetRepoTrust) isCommand()   {}
func (RepoTrustChanged) isEvent() {}

type UnaskedApply struct {
	SpaceID ID              `json:"spaceId"`
	At      time.Time       `json:"at"`
	From    TeamCommit      `json:"from,omitzero"`
	Changes []UnaskedChange `json:"changes"`
}

type UnaskedChange struct {
	Key   string `json:"key"`
	Label string `json:"label,omitempty"`
	Was   string `json:"was,omitempty"`
	Now   string `json:"now,omitempty"`
}

const unaskedKept = 50

type RepoTrustState struct {
	Trusted bool
	Since   time.Time
	Via     TrustVia
	Last    *UnaskedApply
}

func (s *State) RepoTrustOf(spaceID ID) RepoTrustState {
	sp := s.space(spaceID)
	if sp == nil || sp.Path == "" {
		return RepoTrustState{}
	}
	r := s.Sandboxing.Record(sp.Repo())
	if !r.Trusted() {
		return RepoTrustState{}
	}
	out := RepoTrustState{Trusted: true, Since: r.TrustedSince, Via: r.TrustedVia}
	if len(r.Unasked) > 0 {
		u := r.Unasked[0]
		out.Last = &u
	}
	return out
}

func (s SandboxSettings) RepoTrusted(repo string) bool { return s.Record(repo).Trusted() }

func (a *applier) applyRepoTrust(cmd Command) error {
	c, ok := cmd.(SetRepoTrust)
	if !ok {
		return ErrUnknownCommand
	}
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if sp.Path == "" {
		return ValidationError{sp.Name + " has no folder: there is no repository's file to trust"}
	}
	if err := a.trustAsked(c, *sp); err != nil {
		return err
	}
	if c.Trusted {
		if err := shownStale(sp, c.Shown, sp.Team.Asking()); err != nil {
			return err
		}
	}
	repo := sp.Repo()
	if a.s.Sandboxing.Record(repo).Trusted() == c.Trusted {
		return nil
	}
	rec := a.s.Sandboxing.record(repo)
	before, after := "Restricted", "Trusted"
	if c.Trusted {
		rec.State, rec.TrustedSince, rec.TrustedVia = RepoTrusted, a.now, c.Via
		if rec.Answered.IsZero() {
			rec.Answered = a.now
		}
		for i := range a.s.Spaces {
			other := &a.s.Spaces[i]
			if other.Repo() != repo || len(other.Team.Waiting) == 0 {
				continue
			}
			var keys []string
			for _, w := range other.Team.Waiting {
				keys = append(keys, w.Key)
			}
			if done := a.answerTeam(other, keys, true); len(done) > 0 {
				a.emit(TeamSettingsChanged{SpaceID: other.ID})
			}
		}
	} else {
		rec.State, rec.TrustedSince, rec.TrustedVia = RepoRestricted, time.Time{}, ""
		before, after = after, before
	}
	why := "by you"
	if w := c.Via.Words(); w != "" {
		why += ", " + w
	}
	for i := range a.s.Spaces {
		if other := &a.s.Spaces[i]; other.Repo() == repo {
			ch := macChange(*other, RepoTrustKey, "Repository › space.yml", before, after)
			if c.Asker == TrustByHand {
				ch.By, ch.Why = SetByHand, why
			}
			a.made(ch)
		}
	}
	a.emit(RepoTrustChanged{Repo: repo, Trusted: c.Trusted})
	return nil
}

func (a *applier) trustAsked(c SetRepoTrust, sp Space) error {
	switch c.Asker {
	case TrustByHand:
		return nil
	case TrustByCard:
		if card := a.s.card(c.CardID); card != nil && card.State == CardApplying {
			want := RepoTrustRestricted
			if c.Trusted {
				want = RepoTrustTrusted
			}
			for _, it := range card.Items {
				if it.ID == c.ItemID && !it.Off && !it.Result.Ended() && it.Kind == KindChangeSetting &&
					it.Param(ChangeParamKey) == RepoTrustKey && it.Param(ChangeParamSpace) == string(sp.ID) && it.Param(ChangeParamValue) == want {
					return nil
				}
			}
		}
	}
	return ValidationError{"only you set " + sp.Name + "'s repository Trusted or Restricted: an agent can propose it on its card, and a link or a repository's file can't set it"}
}

func (a *applier) unaskedApply(sp *Space, applied []TeamChange) {
	var changes []UnaskedChange
	var at time.Time
	for _, ch := range applied {
		if ch.ByTrust {
			changes = append(changes, UnaskedChange{Key: ch.Key, Label: ch.Label, Was: ch.Was, Now: ch.Now})
			at = ch.At
		}
	}
	if len(changes) == 0 {
		return
	}
	if at.IsZero() {
		at = a.now
	}
	r := a.s.Sandboxing.record(sp.Repo())
	r.Unasked = slices.Insert(r.Unasked, 0, UnaskedApply{SpaceID: sp.ID, At: at, Changes: changes})
	if len(r.Unasked) > unaskedKept {
		r.Unasked = r.Unasked[:unaskedKept]
	}
}

func (a *applier) forgetTrust(repo string) {
	r := a.s.Sandboxing.Record(repo)
	if !r.Trusted() || slices.ContainsFunc(a.s.Spaces, func(sp Space) bool { return sp.Repo() == repo }) {
		return
	}
	r.State, r.TrustedSince, r.TrustedVia = RepoRestricted, time.Time{}, ""
}

func refuseTrustAtCreate(c CreateSpace) error {
	if c.Trusted && strings.TrimSpace(c.Clone) != "" {
		return ValidationError{"a repository added from a git link can't be Trusted before it is cloned: Bento asks on the first prompt"}
	}
	if slices.ContainsFunc(c.Then, func(cmd Command) bool { _, ok := cmd.(SetRepoTrust); return ok }) {
		return ValidationError{"a new space is Trusted by New Space's Repository group only"}
	}
	return nil
}
