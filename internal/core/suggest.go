package core

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

const SuggestionKind = "suggestion"

const (
	SuggestKeyTip    = "key-tip"
	SuggestKeysIntro = "keys-intro"
	SuggestStarAsk   = "star-ask"
	SuggestPR        = "pr-suggest"
)

const TurnOffSuggestionsLabel = "Turn Off Suggestions"

const SuggestionsHelp = "One at a time from the Concierge, when you pause, and never the same one twice. Each project you add, the first task in the background and the first look at the Overview get one at once. Off turns off key tips, the keys intro, the star ask and pull request suggestions too. All but the intro have a switch of their own, in Keymap, GitHub and Pull Requests."

type Suggestion struct {
	ID                    string
	Rank                  int
	Own                   bool
	NoSwitch              bool
	AtOnce                bool
	PerSpace              bool
	Can                   func(s *State) bool
	Replaces              func(s *State, sub SuggestionSubject, n Notice) bool
	DueOn                 func(s *State, ev Event) (SuggestionSubject, bool)
	DueNow                func(s *State) (SuggestionSubject, bool)
	Retired               func(s *State, sub SuggestionSubject) bool
	Now                   func(s *State, sub SuggestionSubject) (SuggestionSubject, bool)
	Holds                 func(s *State, sub SuggestionSubject) bool
	Place                 func(s *State) bool
	Title, Line, Third    string
	Lead                  bool
	Caption               string
	LaterTitle, LaterLine string
	LineWhen              func(s *State, sub SuggestionSubject) bool
	ThirdWhen             func(s *State) bool
	Buttons               []SuggestionButton
	Docs, DocsWords       string
}

type SuggestionButton struct {
	Label string
	Key   string
	Do    func(sub SuggestionSubject) Command
}

type SuggestionSubject struct {
	SpaceID ID            `json:"spaceId,omitempty"`
	AgentID ID            `json:"agentId,omitempty"`
	Space   string        `json:"space,omitempty"`
	Agent   string        `json:"agent,omitempty"`
	Wait    time.Duration `json:"wait,omitempty"`
	Count   int           `json:"count,omitempty"`
	Key     string        `json:"key,omitempty"`
}

func (sub SuggestionSubject) fill(s string) string {
	in := ""
	if sub.Space != "" {
		in = "in " + sub.Space
	}
	return strings.TrimSpace(strings.NewReplacer("‹space›", sub.Space, "‹in space›", in, "‹agent›", sub.Agent,
		"‹wait›", waitWords(sub.Wait), "‹Count›", upperFirst(countWord(sub.Count))).Replace(s))
}

func waitWords(d time.Duration) string {
	n, unit := int(d/time.Minute), "minute"
	if d >= time.Hour {
		n, unit = int(d/time.Hour), "hour"
	}
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

type SuggestionTable []Suggestion

var Suggestions = SuggestionTable{
	firstTaskSuggestion,
	firstTaskInFolderSuggestion,
	backgroundSuggestion,
	missedWaitSuggestion,
	sandboxSuggestion,
	overviewSuggestion,
	overviewDeckSuggestion,
	{ID: SuggestKeyTip, Rank: 10, Own: true},
	{ID: SuggestKeysIntro, Rank: 11, Own: true, NoSwitch: true},
	{ID: SuggestPR, Rank: 12, Own: true},
	{ID: SuggestStarAsk, Rank: 13, Own: true},
}

func (t SuggestionTable) Of(id string) (Suggestion, bool) {
	i := slices.IndexFunc(t, func(s Suggestion) bool { return s.ID == id })
	if i < 0 {
		return Suggestion{}, false
	}
	return t[i], true
}

func (s *State) suggestionTable() SuggestionTable {
	if s.suggestTable != nil {
		return s.suggestTable
	}
	return Suggestions
}

func (s *State) UseSuggestions(t SuggestionTable) { s.suggestTable = t }

func (s *State) SuggestionOf(id string) (Suggestion, bool) { return s.suggestionTable().Of(id) }

func suggestionDay(t time.Time) string { return t.Format("2006-01-02") }

type SuggestionsRecord struct {
	Off     bool                      `json:"off,omitempty"`
	TookOff []string                  `json:"tookOff,omitempty"`
	Dot     bool                      `json:"dot,omitempty"`
	ByID    map[string]SuggestionMark `json:"byId,omitempty"`
}

type SuggestionMark struct {
	Shown   time.Time         `json:"shown,omitzero"`
	Acted   time.Time         `json:"acted,omitzero"`
	Closed  time.Time         `json:"closed,omitzero"`
	Retired time.Time         `json:"retired,omitzero"`
	Subject SuggestionSubject `json:"subject,omitzero"`
}

func (m SuggestionMark) Listed() bool {
	return !m.Closed.IsZero() || !m.Shown.IsZero() && m.Acted.IsZero()
}

func (m SuggestionMark) When() time.Time {
	t := m.Shown
	for _, o := range []time.Time{m.Acted, m.Closed} {
		if o.After(t) {
			t = o
		}
	}
	return t
}

type SuggestionDue struct {
	ID      string
	Day     string
	Subject SuggestionSubject
	Notice  *Notice
	For     time.Duration
	Then    []Command
}

type SuggestionWhat uint8

const (
	SuggestionShown SuggestionWhat = iota + 1
	SuggestionActedOn
	SuggestionClosed
	SuggestionRetired
)

type OfferSuggestion struct{ Due SuggestionDue }

type ShowSuggestion struct{ ID string }

type SuggestionActed struct{ ID string }

type RetireSuggestion struct{ ID string }

type SetSuggestionsOff struct {
	Off        bool
	FromBubble bool
}

type SuggestionsListOpened struct{}

func (OfferSuggestion) isCommand()       {}
func (ShowSuggestion) isCommand()        {}
func (SuggestionActed) isCommand()       {}
func (RetireSuggestion) isCommand()      {}
func (SetSuggestionsOff) isCommand()     {}
func (SuggestionsListOpened) isCommand() {}

type SuggestionCounted struct {
	ID   string
	What SuggestionWhat
}

func (SuggestionCounted) isEvent() {}

func (s *State) SuggestionMayShow(id string) bool {
	sg, ok := s.SuggestionOf(id)
	if !ok {
		return false
	}
	rec := s.Settings.Suggestions
	if sg.PerSpace {
		return !rec.Off
	}
	if sg.Own {
		return !sg.NoSwitch || !rec.Off
	}
	if rec.Off {
		return false
	}
	m := rec.ByID[id]
	return m.Shown.IsZero() && m.Retired.IsZero()
}

func (s *State) SuggestionsDue(now time.Time) []SuggestionDue {
	day := suggestionDay(now)
	var out []SuggestionDue
	for _, d := range s.SuggestDue {
		if d.Day != day || !s.SuggestionMayShow(d.ID) {
			continue
		}
		if sub, ok := s.subjectNow(d); ok {
			d.Subject = sub
			out = append(out, d)
		}
	}
	slices.SortStableFunc(out, func(a, b SuggestionDue) int { return cmp.Compare(s.rankOf(a.ID), s.rankOf(b.ID)) })
	return out
}

func (s *State) subjectNow(d SuggestionDue) (SuggestionSubject, bool) {
	sg, ok := s.SuggestionOf(d.ID)
	if !ok || sg.Can != nil && !sg.Can(s) {
		return d.Subject, false
	}
	sub := s.namedNow(d.Subject)
	if sg.Now == nil {
		return sub, true
	}
	return sg.Now(s, sub)
}

func (s *State) namedNow(sub SuggestionSubject) SuggestionSubject {
	if sp, ok := s.Space(sub.SpaceID); ok {
		sub.Space = sp.Name
	}
	if ag, ok := s.Agent(sub.AgentID); ok && ag.Name != "" {
		sub.Agent = ag.Name
	}
	return sub
}

func (s *State) SuggestionWaits(id string) bool {
	return s.suggestStanding[id] || slices.ContainsFunc(s.SuggestDue, func(d SuggestionDue) bool { return d.ID == id })
}

func (s *State) rankOf(id string) int {
	sg, _ := s.SuggestionOf(id)
	return sg.Rank
}

func (s *State) SuggestionNotice(sg Suggestion, sub SuggestionSubject) Notice {
	return s.suggestionNotice(sg, sub, true)
}

func (s *State) ListedSuggestionNotice(sg Suggestion, sub SuggestionSubject) Notice {
	return s.suggestionNotice(sg, sub, sg.Now != nil || sg.Holds != nil)
}

func (s *State) suggestionNotice(sg Suggestion, sub SuggestionSubject, holds bool) Notice {
	sub = s.namedNow(sub)
	if sg.Now != nil {
		live, ok := sg.Now(s, sub)
		if holds = holds && ok; ok {
			sub = live
		}
	}
	if sg.Holds != nil {
		holds = sg.Holds(s, sub)
	}
	title, line := sg.Title, sg.Line
	if !holds {
		title, line = cmp.Or(sg.LaterTitle, title), cmp.Or(sg.LaterLine, line)
	}
	if sg.LineWhen != nil && !sg.LineWhen(s, sub) {
		if _, rest, ok := strings.Cut(line, ". "); ok {
			line = rest
		}
	}
	n := Notice{Kind: SuggestionKind, Suggestion: sg.ID, Title: sub.fill(title), Body: sub.fill(line), Lead: sg.Lead, Caption: sub.fill(sg.Caption), Info: true, Asks: true, NoNotNow: true}
	if sg.Docs != "" {
		n.Open, n.OpenLabel, n.OpenInBody = OpenDocs{Path: sg.Docs}, sg.DocsWords, true
	}
	if sg.Third != "" && (sg.ThirdWhen == nil || sg.ThirdWhen(s)) {
		n.Body += "\n" + sub.fill(sg.Third)
	}
	for i, b := range sg.Buttons {
		if sg.PerSpace && !holds {
			b.Key = ""
		}
		n.Actions = append(n.Actions, NoticeAction{Label: sub.fill(b.Label), Key: b.Key, Cmd: b.Do(sub), Plain: i > 0})
	}
	n.Actions = append(n.Actions, NoticeAction{Label: TurnOffSuggestionsLabel, InDots: true, Cmd: SetSuggestionsOff{Off: true, FromBubble: true}})
	return n
}

func (s *State) SuggestionDone(id string, sub SuggestionSubject) bool {
	sg, ok := s.SuggestionOf(id)
	return ok && sg.Retired != nil && sg.Retired(s, sub)
}

func (s *State) SuggestionListed(id string) bool {
	sg, ok := s.SuggestionOf(id)
	m := s.Settings.Suggestions.ByID[id]
	return ok && !sg.Own && m.Listed() && (sg.Can == nil || sg.Can(s)) && !s.SuggestionGone(m.Subject) && !s.SuggestionDone(id, m.Subject)
}

func (a *applier) applySuggestion(cmd Command) error {
	rec := &a.s.Settings.Suggestions
	switch c := cmd.(type) {
	case OfferSuggestion:
		d := c.Due
		if _, ok := a.s.SuggestionOf(d.ID); !ok {
			return ValidationError{"no suggestion " + d.ID}
		}
		d.Day = suggestionDay(a.now)
		a.s.SuggestDue = slices.DeleteFunc(a.s.SuggestDue, func(o SuggestionDue) bool { return o.ID == d.ID })
		a.s.SuggestDue = append(a.s.SuggestDue, d)
	case ShowSuggestion:
		return a.showSuggestion(c.ID)
	case SuggestionActed:
		a.markSuggestion(c.ID, func(m *SuggestionMark) { m.Acted = a.now })
		a.emit(SuggestionCounted{ID: c.ID, What: SuggestionActedOn})
	case SetSandboxRuns:
		a.s.SandboxRuns = c.To
	case RetireSuggestion:
		a.retireSuggestion(c.ID)
	case SetSuggestionsOff:
		a.setSuggestionsOff(c.Off)
		if !c.FromBubble || !c.Off {
			return nil
		}
		return a.apply(AddNotice{Notice: Notice{Kind: SuggestionsOffKind, Info: true, Until: a.now.Add(KeyTipFor),
			Title: SuggestionsOffTitle, Body: SuggestionsOffBody,
			Actions: []NoticeAction{{Label: "Undo", Cmd: SetSuggestionsOff{Off: false}}}}})
	case SuggestionsListOpened:
		if rec.Dot {
			rec.Dot = false
			a.emit(SettingsChanged{})
		}
	default:
		return ErrUnknownCommand
	}
	return nil
}

func (a *applier) setSuggestionsOff(off bool) {
	st := &a.s.Settings
	rec := &st.Suggestions
	switch {
	case off && !rec.Off:
		for _, sw := range ownSuggestionSwitches {
			if sw.on(st) {
				sw.set(st, false)
				rec.TookOff = append(slices.Clone(rec.TookOff), sw.id)
			}
		}
	case !off:
		for _, sw := range ownSuggestionSwitches {
			if slices.Contains(rec.TookOff, sw.id) {
				sw.set(st, true)
			}
		}
		rec.TookOff = nil
	}
	rec.Off = off
	a.emit(SettingsChanged{})
	if !off {
		return
	}
	a.s.SuggestDue = slices.DeleteFunc(a.s.SuggestDue, func(d SuggestionDue) bool {
		sg, _ := a.s.SuggestionOf(d.ID)
		return sg.Own
	})
	for id := range a.s.suggestStanding {
		a.dropSuggestionNotice(id)
		if m := rec.ByID[id]; m.Acted.Before(m.Shown) {
			a.closeSuggestion(id, false)
		}
	}
	rec.Dot = false
}

type ownSwitch struct {
	id  string
	on  func(st *Settings) bool
	set func(st *Settings, on bool)
}

var ownSuggestionSwitches = []ownSwitch{
	{SuggestKeyTip, func(st *Settings) bool { return !st.KeyTipsOff }, func(st *Settings, on bool) { st.KeyTipsOff = !on }},
	{SuggestStarAsk, func(st *Settings) bool { return !st.StarAsk.Off }, func(st *Settings, on bool) { st.StarAsk.Off = !on }},
	{SuggestPR, func(st *Settings) bool { return st.Freshness.PRSuggest.Balloon() }, func(st *Settings, on bool) {
		if on {
			st.Freshness.PRSuggest = PRSuggestBalloon
			return
		}
		st.Freshness.PRSuggest = PRSuggestMark
	}},
}

func (a *applier) ownSwitchMoved(id string) {
	rec := &a.s.Settings.Suggestions
	if slices.Contains(rec.TookOff, id) {
		rec.TookOff = slices.DeleteFunc(slices.Clone(rec.TookOff), func(o string) bool { return o == id })
	}
}

func (a *applier) dropSuggestionNotice(id string) {
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Suggestion == id })
	a.emit(NoticesChanged{})
}

const (
	SuggestionsOffKind  = "suggestions-off"
	SuggestionsOffTitle = "Suggestions are off"
	SuggestionsOffBody  = "So are key tips, the keys intro, the star ask and pull request suggestions. Turn them on in Settings › Concierge."
)

func (a *applier) showSuggestion(id string) error {
	i := slices.IndexFunc(a.s.SuggestDue, func(d SuggestionDue) bool { return d.ID == id })
	if i < 0 {
		return nil
	}
	d := a.s.SuggestDue[i]
	if d.Day != suggestionDay(a.now) || !a.s.SuggestionMayShow(id) {
		return nil
	}
	sub, ok := a.s.subjectNow(d)
	if !ok {
		return nil
	}
	d.Subject = sub
	sg, _ := a.s.SuggestionOf(id)
	a.s.SuggestDue = slices.Delete(a.s.SuggestDue, i, i+1)
	var n Notice
	switch {
	case d.Notice != nil:
		n = *d.Notice
	case sg.Own:
		return nil
	default:
		n = a.s.SuggestionNotice(sg, d.Subject)
	}
	n.Suggestion = id
	if d.For > 0 {
		n.Until = a.now.Add(d.For)
	}
	a.markSuggestion(id, func(m *SuggestionMark) { m.Subject = d.Subject })
	if a.s.replacedBy(sg, sub) {
		a.s.Notices = slices.DeleteFunc(a.s.Notices, func(o Notice) bool { return sg.Replaces(a.s, sub, o) })
		a.emit(NoticesChanged{})
	}
	if err := a.apply(AddNotice{Notice: n}); err != nil {
		return err
	}
	for _, then := range d.Then {
		if err := a.apply(then); err != nil {
			return err
		}
	}
	return nil
}

func (s *State) replacedBy(sg Suggestion, sub SuggestionSubject) bool {
	return sg.Replaces != nil && slices.ContainsFunc(s.Notices, func(n Notice) bool { return sg.Replaces(s, sub, n) })
}

func (s *State) SuggestionReplaces(d SuggestionDue, n Notice) bool {
	sg, ok := s.SuggestionOf(d.ID)
	return ok && sg.Replaces != nil && sg.Replaces(s, d.Subject, n)
}

func (a *applier) suggestionShows(id string) bool {
	if !a.s.SuggestionMayShow(id) {
		return false
	}
	if sg, _ := a.s.SuggestionOf(id); sg.PerSpace {
		if sp := a.s.space(a.s.Settings.Suggestions.ByID[id].Subject.SpaceID); sp != nil {
			sp.FirstTaskSaid = true
		}
	}
	a.markSuggestion(id, func(m *SuggestionMark) { m.Shown, m.Acted, m.Closed = a.now, time.Time{}, time.Time{} })
	if a.s.suggestStanding == nil {
		a.s.suggestStanding = map[string]bool{}
	}
	a.s.suggestStanding[id] = true
	a.emit(SuggestionCounted{ID: id, What: SuggestionShown})
	return true
}

func (a *applier) markSuggestion(id string, change func(m *SuggestionMark)) {
	rec := &a.s.Settings.Suggestions
	byID := maps.Clone(rec.ByID)
	if byID == nil {
		byID = map[string]SuggestionMark{}
	}
	m := byID[id]
	change(&m)
	byID[id] = m
	rec.ByID = byID
	a.emit(SettingsChanged{})
}

func (a *applier) retireSuggestion(id string) {
	i := slices.IndexFunc(a.s.SuggestDue, func(d SuggestionDue) bool { return d.ID == id })
	if i < 0 {
		return
	}
	sub := a.s.SuggestDue[i].Subject
	a.s.SuggestDue = slices.Delete(a.s.SuggestDue, i, i+1)
	a.markSuggestion(id, func(m *SuggestionMark) { m.Retired, m.Subject = a.now, sub })
	a.emit(SuggestionCounted{ID: id, What: SuggestionRetired})
}

func (a *applier) settleSuggestions() {
	table := a.s.suggestionTable()
	a.noteSandboxUsed()
	for _, ev := range a.events {
		if _, own := ev.(SuggestionCounted); own {
			continue
		}
		for _, sg := range table {
			if sg.Own || sg.DueOn == nil {
				continue
			}
			sub, due := sg.DueOn(a.s, ev)
			if !due {
				continue
			}
			if m := a.s.Settings.Suggestions.ByID[sg.ID]; !m.Shown.IsZero() || !m.Retired.IsZero() {
				continue
			}
			a.s.SuggestDue = slices.DeleteFunc(a.s.SuggestDue, func(d SuggestionDue) bool { return d.ID == sg.ID })
			a.s.SuggestDue = append(a.s.SuggestDue, SuggestionDue{ID: sg.ID, Day: suggestionDay(a.now), Subject: sub})
		}
	}
	day := suggestionDay(a.now)
	for _, sg := range table {
		if sg.DueNow == nil {
			continue
		}
		a.s.SuggestDue = slices.DeleteFunc(a.s.SuggestDue, func(d SuggestionDue) bool { return d.ID == sg.ID })
		if sub, due := sg.DueNow(a.s); due {
			a.s.SuggestDue = append(a.s.SuggestDue, SuggestionDue{ID: sg.ID, Day: day, Subject: sub})
		}
	}
	for i := 0; i < len(a.s.SuggestDue); i++ {
		d := a.s.SuggestDue[i]
		if d.Day != day {
			a.s.SuggestDue = slices.Delete(a.s.SuggestDue, i, i+1)
			i--
			continue
		}
		if sg, ok := table.Of(d.ID); ok && sg.Retired != nil && sg.Retired(a.s, d.Subject) {
			a.retireSuggestion(d.ID)
			i--
		}
	}
	a.leaveDoneSuggestions(table)
	a.leaveGoneSuggestions()
	a.leavePlacedSuggestions(table)
	a.sayStandingNow(table)
	for id := range a.s.suggestStanding {
		if slices.ContainsFunc(a.s.Notices, func(n Notice) bool { return n.Suggestion == id }) {
			continue
		}
		delete(a.s.suggestStanding, id)
		m := a.s.Settings.Suggestions.ByID[id]
		if !m.Acted.Before(m.Shown) {
			continue
		}
		sg, _ := table.Of(id)
		a.closeSuggestion(id, !sg.Own)
	}
}

func (a *applier) leaveDoneSuggestions(table SuggestionTable) {
	for id := range a.s.suggestStanding {
		sg, ok := table.Of(id)
		if !ok || sg.Retired == nil || !sg.Retired(a.s, a.s.Settings.Suggestions.ByID[id].Subject) {
			continue
		}
		delete(a.s.suggestStanding, id)
		a.dropSuggestionNotice(id)
		a.markSuggestion(id, func(m *SuggestionMark) { m.Acted = a.now })
		a.emit(SuggestionCounted{ID: id, What: SuggestionActedOn})
	}
}

func (a *applier) leaveGoneSuggestions() {
	for id := range a.s.suggestStanding {
		if !a.s.SuggestionGone(a.s.Settings.Suggestions.ByID[id].Subject) {
			continue
		}
		a.dropSuggestionNotice(id)
		a.closeSuggestion(id, false)
	}
}

func (a *applier) leavePlacedSuggestions(table SuggestionTable) {
	for id := range a.s.suggestStanding {
		if sg, ok := table.Of(id); ok && sg.Place != nil && !sg.Place(a.s) {
			a.dropSuggestionNotice(id)
		}
	}
}

func (a *applier) sayStandingNow(table SuggestionTable) {
	for id := range a.s.suggestStanding {
		sg, ok := table.Of(id)
		if !ok || sg.Own {
			continue
		}
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.Suggestion == id })
		if i < 0 {
			continue
		}
		was := &a.s.Notices[i]
		now := a.s.SuggestionNotice(sg, a.s.Settings.Suggestions.ByID[id].Subject)
		if was.Title == now.Title && was.Body == now.Body {
			continue
		}
		was.Title, was.Body, was.Actions = now.Title, now.Body, now.Actions
		a.emit(NoticesChanged{})
	}
}

func (s *State) SuggestionGone(sub SuggestionSubject) bool {
	if sub.AgentID != "" {
		if _, ok := s.Agent(sub.AgentID); !ok {
			return true
		}
	}
	if sub.SpaceID == "" {
		return false
	}
	_, ok := s.Space(sub.SpaceID)
	return !ok
}

func (a *applier) closeSuggestion(id string, dot bool) {
	delete(a.s.suggestStanding, id)
	a.markSuggestion(id, func(m *SuggestionMark) { m.Closed = a.now })
	if dot {
		a.s.Settings.Suggestions.Dot = true
	}
	a.emit(SuggestionCounted{ID: id, What: SuggestionClosed})
}
