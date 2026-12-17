package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type ReachPhase string

const (
	ReachUp      ReachPhase = ""
	ReachDown    ReachPhase = "not-reached"
	ReachRefused ReachPhase = "refused"
	ReachBack    ReachPhase = "back"
)

const ReachShownAfter = 2

type ReachFact struct {
	RemEnv        ID
	Phase         ReachPhase
	Since         time.Time
	Tries         int
	NextTry       time.Time
	At            time.Time
	Why, Error    string
	BackAt        time.Time
	Total         int
	Rang, Noticed bool
}

func (f ReachFact) Down() bool { return f.Phase == ReachDown || f.Phase == ReachRefused }

func (f ReachFact) Shown() bool {
	return f.Phase == ReachRefused || f.Phase == ReachDown && f.Tries >= ReachShownAfter || f.Phase == ReachBack
}

type RemEnvNotReached struct {
	RemEnv     ID
	At         time.Time
	Why, Error string
	NextTry    time.Time
	Refused    bool
}

type RemEnvReached struct {
	RemEnv ID
	At     time.Time
}

type TryRemEnvAgain struct{ RemEnv ID }

type OpenRemEnvsSettings struct{ RemEnv ID }

func (OpenRemEnvsSettings) isCommand() {}
func (RemEnvNotReached) isCommand()    {}
func (RemEnvReached) isCommand()       {}
func (TryRemEnvAgain) isCommand()      {}

type ReachChanged struct{}

type RemEnvTryAsked struct{ RemEnv ID }

type RemEnvReachRang struct {
	RemEnv      ID
	Title, Body string
}

func (ReachChanged) isEvent()    {}
func (RemEnvTryAsked) isEvent()  {}
func (RemEnvReachRang) isEvent() {}

func ReachNoticeKind(id ID) string { return "reach:" + string(id) }

func (s *State) Reached(id ID) (ReachFact, bool) {
	for _, f := range s.Reach {
		if f.RemEnv == id {
			return f, true
		}
	}
	return ReachFact{}, false
}

func (s *State) reach(id ID) *ReachFact {
	for i := range s.Reach {
		if s.Reach[i].RemEnv == id {
			return &s.Reach[i]
		}
	}
	return nil
}

func (a *applier) applyReach(cmd Command) error {
	switch c := cmd.(type) {
	case RemEnvNotReached:
		if _, ok := a.s.RemEnv(c.RemEnv); !ok {
			return nil
		}
		f := a.s.reach(c.RemEnv)
		if f == nil {
			a.s.Reach = append(a.s.Reach, ReachFact{RemEnv: c.RemEnv})
			f = &a.s.Reach[len(a.s.Reach)-1]
		}
		at := c.At
		if at.IsZero() {
			at = a.now
		}
		if !f.Down() {
			f.Since, f.Tries, f.Rang, f.Noticed, f.BackAt, f.Total = at, 0, false, false, time.Time{}, 0
		}
		f.At = at
		f.Tries++
		f.Phase, f.NextTry = ReachDown, c.NextTry
		if c.Refused {
			f.Phase, f.NextTry = ReachRefused, time.Time{}
		}
		f.Why, f.Error = strings.TrimSpace(c.Why), strings.TrimSpace(c.Error)
		agents, shells := a.s.ReachWaiting(c.RemEnv)
		for _, id := range append(agents, shells...) {
			if p := a.s.pane(id); p != nil {
				p.RemEnvLinkNextTry = f.NextTry
			}
		}
		a.reachSaid(f)
		return nil
	case RemEnvReached:
		a.startLeftAnswers(c.RemEnv)
		f := a.s.reach(c.RemEnv)
		if f == nil || !f.Down() {
			return nil
		}
		at := c.At
		if at.IsZero() {
			at = a.now
		}
		agents, _ := a.s.ReachWaiting(c.RemEnv)
		if !f.Shown() || len(agents) == 0 {
			a.reachQuiet(f)
			return nil
		}
		f.Phase, f.BackAt, f.Total, f.NextTry = ReachBack, at, len(agents), time.Time{}
		a.reachSaid(f)
		return nil
	case TryRemEnvAgain:
		f := a.s.reach(c.RemEnv)
		if f == nil || !f.Down() {
			return ValidationError{"that remote environment answers: there is nothing to try again"}
		}
		a.emit(RemEnvTryAsked{RemEnv: c.RemEnv})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) reachQuiet(f *ReachFact) {
	f.Phase, f.NextTry, f.Total, f.Tries = ReachUp, time.Time{}, 0, 0
	a.dropReachNotice(f.RemEnv)
	a.emit(ReachChanged{})
}

func (a *applier) reachSaid(f *ReachFact) {
	a.emit(ReachChanged{})
	line, ok := a.s.ReachLineOf(f.RemEnv, a.now)
	if !ok {
		a.dropReachNotice(f.RemEnv)
		return
	}
	if f.Down() && !f.Rang {
		f.Rang = true
		a.emit(RemEnvReachRang{RemEnv: f.RemEnv, Title: line.Title, Body: strings.Join(line.Lines, " · ")})
	}
	if a.s.agentsWindowOpen() {
		a.dropReachNotice(f.RemEnv)
		return
	}
	a.reachNotice(f, line)
}

func (a *applier) reachNotice(f *ReachFact, line EngineLine) {
	kind := ReachNoticeKind(f.RemEnv)
	n := Notice{Kind: kind, Title: line.Title, Body: strings.Join(line.Lines, " · ")}
	if line.Error != "" {
		n.Body += " · " + line.Error
	}
	for _, act := range line.Actions {
		n.Actions = append(n.Actions, NoticeAction{Label: act.Label, Cmd: act.Cmd, Plain: !act.Primary})
	}
	i := slices.IndexFunc(a.s.Notices, func(o Notice) bool { return o.Kind == kind })
	switch {
	case i >= 0:
		n.ID = a.s.Notices[i].ID
		a.s.Notices[i] = n
	case f.Phase == ReachBack || f.Noticed:
		return
	default:
		f.Noticed = true
		n.ID = a.s.newID("notice")
		a.s.Notices = append(a.s.Notices, n)
	}
	a.emit(NoticesChanged{})
}

func (a *applier) dropReachNotice(id ID) {
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == ReachNoticeKind(id) })
	if len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) reachWindowShown(open bool) {
	for i := range a.s.Reach {
		f := &a.s.Reach[i]
		if open || !f.Down() {
			a.dropReachNotice(f.RemEnv)
			continue
		}
		if line, ok := a.s.ReachLineOf(f.RemEnv, a.now); ok {
			a.reachNotice(f, line)
		}
	}
}

func (a *applier) settleReach() {
	if len(a.s.Reach) == 0 {
		return
	}
	a.s.Reach = slices.DeleteFunc(a.s.Reach, func(f ReachFact) bool {
		_, ok := a.s.RemEnv(f.RemEnv)
		return !ok
	})
	for i := range a.s.Reach {
		f := &a.s.Reach[i]
		if f.Phase != ReachBack {
			continue
		}
		if agents, _ := a.s.ReachWaiting(f.RemEnv); len(agents) == 0 {
			a.reachQuiet(f)
		}
	}
}

func (s *State) ReachWaiting(id ID) (agents, shells []ID) {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			if wt.RemEnv != id {
				continue
			}
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if !p.RemEnvLinkDown {
						continue
					}
					if p.Kind == PaneAgent {
						agents = append(agents, p.ID)
					} else {
						shells = append(shells, p.ID)
					}
				}
			}
		}
	}
	return agents, shells
}

func (s *State) PaneNotReached(pane Pane) (ReachFact, bool) {
	if !pane.RemEnvLinkDown {
		return ReachFact{}, false
	}
	_, wt, _, ok := s.Pane(pane.ID)
	if !ok {
		return ReachFact{}, false
	}
	f, ok := s.Reached(wt.RemEnv)
	if !ok || !f.Down() {
		return ReachFact{RemEnv: wt.RemEnv, Phase: ReachDown, Since: pane.RemEnvLinkSince, NextTry: pane.RemEnvLinkNextTry, Tries: 1}, true
	}
	return f, true
}

func (s *State) NotReached(ag *Agent) (ReachFact, bool) {
	if ag == nil || !s.reachShown() {
		return ReachFact{}, false
	}
	p := s.pane(ag.PaneID)
	if p == nil {
		return ReachFact{}, false
	}
	f, ok := s.PaneNotReached(*p)
	if !ok || !f.Shown() {
		return ReachFact{}, false
	}
	return f, true
}

func (s *State) ReachLines(now time.Time) []EngineLine {
	var out []EngineLine
	order := slices.Clone(s.Reach)
	slices.SortStableFunc(order, func(x, y ReachFact) int { return y.Since.Compare(x.Since) })
	for _, f := range order {
		if l, ok := s.ReachLineOf(f.RemEnv, now); ok {
			out = append(out, l)
		}
	}
	return out
}

func ReachKey(id ID) string { return "reach:" + string(id) }

const reachTitleRoom = 46

func (s *State) ReachLineOf(id ID, now time.Time) (EngineLine, bool) {
	f, ok := s.Reached(id)
	if !ok || !f.Shown() {
		return EngineLine{}, false
	}
	h, ok := s.RemEnv(id)
	if !ok {
		return EngineLine{}, false
	}
	agents, shells := s.ReachWaiting(id)
	key := ReachKey(id)
	try := EngineAction{ID: "reach-try-again", Label: "Try Again", Primary: true, Cmd: TryRemEnvAgain{RemEnv: id}}
	switch f.Phase {
	case ReachBack:
		back := f.Total - len(agents)
		return EngineLine{Key: key, Title: h.Name + " answers again", Busy: true,
			Lines: []string{fmt.Sprintf("showing %s · %d of %d", pluralWord(f.Total, "agent", "agents"), back, f.Total)}}, true
	case ReachRefused:
		if len(agents)+len(shells) == 0 {
			return EngineLine{}, false
		}
		var lines []string
		if runs := ReachRunWords(len(agents), len(shells)); runs != "" {
			lines = append(lines, runs+" · bento tries again when you say so")
		}
		return EngineLine{Key: key, Title: ReachRefusedTitle(h.Name), Amber: true, Lines: lines, Error: f.Why, Hover: f.Error,
			Actions: []EngineAction{
				{ID: "reach-open-remenvs", Label: "Open Remote Environments", Primary: true, Cmd: OpenRemEnvsSettings{RemEnv: id}},
				{ID: "reach-try-again", Label: "Try Again", Cmd: TryRemEnvAgain{RemEnv: id}},
			}}, true
	}
	if len(agents)+len(shells) == 0 {
		return EngineLine{}, false
	}
	title, since := ReachTitle(h.Name, f), ""
	if utf8.RuneCountInString(title) > reachTitleRoom && !f.Since.IsZero() {
		title, since = "Can't reach "+h.Name, "since "+ReachClock(f.Since)
	}
	two := []string{}
	if since != "" {
		two = append(two, since)
	}
	two = append(two, ReachRunWords(len(agents), len(shells)))
	if next := ReachNextTry(f, now); next != "" {
		two = append(two, next)
	}
	hover := f.Why
	if f.Error != "" && f.Error != f.Why {
		hover = strings.TrimSpace(f.Why + "\n" + f.Error)
	}
	return EngineLine{Key: key, Title: title, Lines: []string{strings.Join(two, " · ")}, Hover: hover, Ticks: !f.NextTry.IsZero(),
		Actions: []EngineAction{try}}, true
}

func ReachTitle(name string, f ReachFact) string {
	if f.Since.IsZero() {
		return "Can't reach " + name
	}
	return "Can't reach " + name + " since " + ReachClock(f.Since)
}

func ReachRefusedTitle(name string) string { return name + " refused bento's key" }

func ReachClock(t time.Time) string { return t.Local().Format("15:04") }

func ReachRunWords(agents, shells int) string {
	if agents+shells == 0 {
		return ""
	}
	if agents+shells == 1 {
		return keptCount(agents, shells) + " runs on there"
	}
	return keptCount(agents, shells) + " run on there"
}

func ReachNextTry(f ReachFact, now time.Time) string {
	if f.Phase != ReachDown || f.NextTry.IsZero() {
		return ""
	}
	if d := f.NextTry.Sub(now); d > 0 {
		return fmt.Sprintf("next try in %d s", max(int(d.Round(time.Second).Seconds()), 1))
	}
	return "trying again"
}

func ReachTabBarWords(name string, f ReachFact, program string, now time.Time, typed bool) string {
	if f.Phase == ReachRefused {
		return ReachRefusedTitle(name)
	}
	out := ReachTitle(name, f) + " · " + program + " runs on there"
	if typed {
		return out + " · what you type now isn't sent"
	}
	if next := ReachNextTry(f, now); next != "" {
		out += " · " + next
	}
	return out
}

func ReachTabNote(f ReachFact) string {
	if f.Phase == ReachRefused {
		return "Key refused"
	}
	return "Not reached"
}

func ReachBarNote(f ReachFact) string {
	if f.Phase == ReachRefused {
		return "refused bento's key"
	}
	return "not reached"
}

func ReachEmptyWords(name, program string) string {
	return program + " runs on " + name + ".\nIts screen shows here when the machine answers."
}

func ReachHover(f ReachFact, ag Agent) string {
	head := "Not reached since " + ReachClock(f.Since)
	if f.Since.IsZero() {
		head = "Not reached"
	}
	if f.Phase == ReachRefused {
		head = "Its machine refused bento's key"
	}
	switch ag.Status {
	case Working:
		return head + " · was working"
	case Blocked:
		return head + " · was waiting for you"
	case Interrupted:
		return head + " · was interrupted"
	}
	return head + " · was idle"
}

func ReachToolWords(f ReachFact) string {
	if f.Phase == ReachRefused {
		return "its machine refused bento's key"
	}
	if f.Since.IsZero() {
		return "not reached"
	}
	return "not reached since " + ReachClock(f.Since)
}

func ReachOutboxWords(n int, name string) string {
	if n == 1 {
		return "1 prompt waits for " + name
	}
	return fmt.Sprintf("%d prompts wait for %s", n, name)
}

func CantReachWords(name string, since, next, now time.Time) string {
	if since.IsZero() {
		return "can't reach " + name + " · trying again"
	}
	out := "can't reach " + name + " since " + since.Local().Format("15:04")
	if d := next.Sub(now); !next.IsZero() && d > 0 {
		out += fmt.Sprintf(" · next try in %d s", max(int(d.Round(time.Second).Seconds()), 1))
	} else if !next.IsZero() {
		out += " · trying again"
	}
	return out
}

func (s *State) reachShown() bool {
	for i := range s.Reach {
		if s.Reach[i].Shown() {
			return true
		}
	}
	return false
}

func (s *State) RowFaint(ag *Agent) bool {
	if s.EngineFaint(ag) {
		return true
	}
	_, ok := s.NotReached(ag)
	return ok
}

func (s *State) RowNotReached(wt Worktree) (ReachFact, bool) {
	if !s.reachShown() {
		return ReachFact{}, false
	}
	if _, ok := s.RemEnv(wt.RemEnv); !ok {
		return ReachFact{}, false
	}
	f, ok := s.Reached(wt.RemEnv)
	if !ok || !f.Down() || !f.Shown() {
		return ReachFact{}, false
	}
	return f, true
}

func ReachRowWords(name string, f ReachFact) string {
	if f.Phase == ReachRefused {
		return ReachRefusedTitle(name)
	}
	if f.Since.IsZero() {
		return name + " doesn't answer"
	}
	return name + " doesn't answer · not reached since " + ReachClock(f.Since)
}

func ReachRowHover(name string, f ReachFact, now time.Time) string {
	head := ReachRefusedTitle(name)
	if f.Phase != ReachRefused {
		head = name + " doesn't answer"
		if !f.Since.IsZero() {
			head += " since " + ReachClock(f.Since)
		}
		if next := ReachNextTry(f, now); next != "" {
			head += " · " + next
		}
	}
	lines := []string{head}
	line := remenv.SSHLine(f.Error)
	if line == "" {
		line = remenv.SSHLine(f.Why)
	}
	if line != "" {
		if reading := remenv.SSHReading(line); reading != "" {
			lines = append(lines, reading)
		}
		lines = append(lines, "ssh said: "+line)
	} else if why := strings.TrimSpace(f.Why); why != "" {
		lines = append(lines, why)
	}
	return strings.Join(lines, "\n")
}

func (s *State) RowNotReachedID(id ID) (ReachFact, bool) {
	if !s.reachShown() {
		return ReachFact{}, false
	}
	wt, ok := s.Worktree(id)
	if !ok {
		return ReachFact{}, false
	}
	return s.RowNotReached(wt)
}

func NotCountedOnWords(n int, name string) string {
	if n == 1 {
		return "1 worktree on " + name + " isn't counted: it doesn't answer"
	}
	return fmt.Sprintf("%d worktrees on %s aren't counted: it doesn't answer", n, name)
}
