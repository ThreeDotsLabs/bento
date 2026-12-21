package core

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type RemEnvGroupKind uint8

const (
	GroupOffersKeep RemEnvGroupKind = iota + 1
	GroupOffersEnds
	GroupRuns
)

type RemEnvUpdateGroup struct {
	Kind    RemEnvGroupKind
	Notices []Notice
}

func (g RemEnvUpdateGroup) IDs() []ID {
	ids := make([]ID, len(g.Notices))
	for i, n := range g.Notices {
		ids[i] = n.ID
	}
	return ids
}

func (g RemEnvUpdateGroup) Ticked() []Notice {
	var out []Notice
	for _, n := range g.Notices {
		if !n.Unticked {
			out = append(out, n)
		}
	}
	return out
}

func (g RemEnvUpdateGroup) Newest(ns []Notice) ID {
	newest, at := ID(""), -1
	for _, m := range g.Notices {
		if i := slices.IndexFunc(ns, func(n Notice) bool { return n.ID == m.ID }); i > at {
			newest, at = m.ID, i
		}
	}
	return newest
}

func remEnvGroupOf(n Notice) RemEnvGroupKind {
	switch {
	case n.Hidden || n.RemEnvID == "":
		return 0
	case n.Kind == RemEnvUpdateOfferKind && n.Ends != "":
		return GroupOffersEnds
	case n.Kind == RemEnvUpdateOfferKind:
		return GroupOffersKeep
	case n.Kind == RemEnvUpdateKind:
		return GroupRuns
	}
	return 0
}

func RemEnvUpdateGroups(ns []Notice) []RemEnvUpdateGroup {
	var groups []RemEnvUpdateGroup
	for _, k := range []RemEnvGroupKind{GroupOffersKeep, GroupOffersEnds, GroupRuns} {
		g := RemEnvUpdateGroup{Kind: k}
		for _, n := range ns {
			if remEnvGroupOf(n) == k {
				g.Notices = append(g.Notices, n)
			}
		}
		if len(g.Notices) < 2 {
			continue
		}
		slices.SortStableFunc(g.Notices, func(a, b Notice) int {
			return cmp.Or(cmp.Compare(b.RemEnvAgents, a.RemEnvAgents), cmp.Compare(a.RemEnvName, b.RemEnvName))
		})
		groups = append(groups, g)
	}
	return groups
}

func RemEnvUpdateGroupOf(ns []Notice, id ID) (RemEnvUpdateGroup, bool) {
	for _, g := range RemEnvUpdateGroups(ns) {
		if slices.ContainsFunc(g.Notices, func(n Notice) bool { return n.ID == id }) {
			return g, true
		}
	}
	return RemEnvUpdateGroup{}, false
}

func RemEnvGroupTitle(g RemEnvUpdateGroup) string {
	n := len(g.Notices)
	if g.Kind != GroupRuns {
		return fmt.Sprintf("bento's server has an update on %d remote environments", n)
	}
	var running, done, failed int
	for _, m := range g.Notices {
		switch {
		case m.Progress == nil:
			n--
		case m.Progress.Running:
			running++
		case m.Progress.Failed():
			failed++
		default:
			done++
		}
	}
	switch {
	case running > 0:
		return fmt.Sprintf("Updating bento's server on %d remote environments", n)
	case failed == 0:
		return fmt.Sprintf("bento's server is updated on %d remote environments", done)
	case done == 0:
		return fmt.Sprintf("bento's server wasn't updated on %d remote environments", failed)
	}
	return fmt.Sprintf("bento's server is updated on %d of %d remote environments", done, n)
}

func UpdateServersLabel(k RemEnvGroupKind, ticked int) string {
	label := fmt.Sprintf("Update %d Servers", ticked)
	if ticked == 1 {
		label = "Update 1 Server"
	}
	if k == GroupOffersEnds {
		label += "…"
	}
	return label
}

func RemEnvKeepWorking(servers int) string {
	if servers == 1 {
		return "Agents keep working: nothing has to stop while the server updates."
	}
	return "Agents keep working: nothing has to stop while the servers update."
}

func RemEnvUpdateLine(h RemEnv, u RemEnvUpdate) string {
	to := u.To
	if to.IsZero() {
		to = semver.Revision(u.Revision)
	}
	what := upperFirst(VersionNamed(h.ServerVersion())) + " → " + strings.TrimPrefix(strings.TrimPrefix(VersionNamed(to), "version "), "revision ")
	if u.OtherBuild != "" {
		what = "Another build of " + VersionNamed(to)
	}
	how := "not signed"
	if u.Signed {
		how = "signed"
	}
	line := what + ", " + how + "."
	if u.Effect.AtOnce && max(u.Effect.Agents(), u.Agents)+u.Effect.Shells() > 0 {
		return line
	}
	if u.Effect.KeepsEverything() {
		return line
	}
	return line + " " + u.Effect.Sentence("It", "there")
}

type TickNotice struct {
	ID     ID
	Ticked bool
}

type AnswerRemEnvOffers struct {
	IDs      []ID
	Update   bool
	WhenIdle bool
	Later    RemindWhen
}

func (TickNotice) isCommand()         {}
func (AnswerRemEnvOffers) isCommand() {}

func (a *applier) applyRemEnvGroups(cmd Command) error {
	switch c := cmd.(type) {
	case TickNotice:
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == c.ID })
		if i < 0 {
			return NotFoundError{"notice", c.ID}
		}
		if a.s.Notices[i].Kind != RemEnvUpdateOfferKind {
			return ValidationError{"only an update's offer has a tick"}
		}
		a.s.Notices[i].Unticked = !c.Ticked
		a.emit(NoticesChanged{})
		return nil
	case AnswerRemEnvOffers:
		return a.answerRemEnvOffers(c)
	}
	return ErrUnknownCommand
}

func (a *applier) answerRemEnvOffers(c AnswerRemEnvOffers) error {
	var offers []Notice
	for _, id := range c.IDs {
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == id })
		if i < 0 || a.s.Notices[i].Kind != RemEnvUpdateOfferKind {
			continue
		}
		offers = append(offers, a.s.Notices[i])
	}
	ticked := slices.DeleteFunc(slices.Clone(offers), func(n Notice) bool { return n.Unticked })
	if c.Later != 0 {
		if len(ticked) == 0 {
			ticked = offers
		}
		for _, n := range ticked {
			if n.Remind == nil || !a.s.reminderHolds(*n.Remind) {
				a.dropNotice(n.ID)
				continue
			}
			if err := a.applyReminders(RemindLater{Of: *n.Remind, When: c.Later, NoticeID: n.ID}); err != nil {
				return err
			}
		}
		return nil
	}
	if !c.Update && !c.WhenIdle {
		return ValidationError{"an answer updates, waits for idle or puts off"}
	}
	if len(ticked) == 0 {
		return ValidationError{"no server is ticked"}
	}
	for _, n := range offers {
		a.dropNotice(n.ID)
		if !n.Unticked {
			if h := a.s.remEnv(n.RemEnvID); h != nil {
				h.UpdateWhenIdle = c.WhenIdle
				a.emit(RemEnvUpdateAsked{ID: n.RemEnvID, WhenIdle: c.WhenIdle})
			}
			continue
		}
		if n.Remind == nil || !a.s.reminderHolds(*n.Remind) {
			continue
		}
		r := *n.Remind
		if err := a.applyReminders(RemindLater{Of: r, When: RemindTomorrow}); err != nil {
			return err
		}
		due := RemindDue(a.now, RemindTomorrow)
		row := RemEnvPutOffNotice(n, due, a.now)
		row.ID = a.s.newID("notice")
		a.s.Notices = append(a.s.Notices, row)
	}
	a.emit(SettingsChanged{})
	a.emit(NoticesChanged{})
	return nil
}

func RemEnvPutOffNotice(offer Notice, due, now time.Time) Notice {
	r := *offer.Remind
	return Notice{
		Kind: RemEnvUpdateKind, RemEnvID: offer.RemEnvID, RemEnvName: offer.RemEnvName, RemEnvAgents: offer.RemEnvAgents,
		Info:    true,
		Title:   offer.Title,
		Body:    "Not now: asks again " + dayAndClock(due, now) + ".",
		Remind:  &r,
		PutOff:  due,
		Actions: []NoticeAction{{Label: "Update Now", Cmd: UpdateRemEnv{ID: offer.RemEnvID}}},
	}
}

func RemEnvRunsHold(ns []Notice) bool {
	runs := 0
	hold := false
	for _, n := range ns {
		if n.Kind != RemEnvUpdateKind || n.RemEnvID == "" {
			continue
		}
		runs++
		if p := n.Progress; p != nil && (p.Running || p.Failed()) {
			hold = true
		}
	}
	return runs > 1 && hold
}
