package core

import (
	"slices"
	"strings"
	"time"
)

type PRKey struct {
	SpaceID ID  `json:"spaceId"`
	Number  int `json:"number"`
}

func (k PRKey) IsZero() bool { return k.Number == 0 }

type NewsKind int

const (
	NewsNone NewsKind = iota
	NewsComment
	NewsApproved
	NewsChanges
	NewsFailed
	NewsAfterMerge
	NewsPassed
	NewsMerged
	NewsClosed
	NewsAway
	NewsMergePassed
	NewsReviewAsked
	NewsPushFailed
	NewsPushPassed
	NewsChecksPassed
)

func (k NewsKind) String() string {
	switch k {
	case NewsComment:
		return "comment"
	case NewsApproved:
		return "approved"
	case NewsChanges:
		return "changes"
	case NewsFailed:
		return "failed"
	case NewsAfterMerge:
		return "after-merge"
	case NewsPassed:
		return "passed"
	case NewsMergePassed:
		return "merge-passed"
	case NewsChecksPassed:
		return "checks-passed"
	case NewsReviewAsked:
		return "review-asked"
	case NewsPushFailed:
		return "push-failed"
	case NewsPushPassed:
		return "push-passed"
	case NewsMerged:
		return "merged"
	case NewsClosed:
		return "closed"
	case NewsAway:
		return "away"
	}
	return "none"
}

func (k NewsKind) Bad() bool {
	return k == NewsFailed || k == NewsAfterMerge || k == NewsPushFailed || k == NewsChanges
}

func (k NewsKind) AboutChecks() bool {
	switch k {
	case NewsFailed, NewsPassed, NewsChecksPassed, NewsAfterMerge, NewsMergePassed, NewsPushFailed, NewsPushPassed:
		return true
	}
	return false
}

func (k NewsKind) Stays() bool {
	return k == NewsFailed || k == NewsAfterMerge || k == NewsPushFailed || k == NewsAway
}

const (
	PRFocusChecks  = "checks"
	PRFocusCommits = "commits"
	HistoryMax     = 200
	HistoryFor     = 7 * 24 * time.Hour
	PRNewsMax      = 3
)

func PRPingID(k PRKey) ID {
	return ID("pr:" + string(k.SpaceID) + ":" + itoa(k.Number))
}

const notificationsClick = "notifications:"

func NotificationsClick(stacks []ID) string {
	ids := make([]string, len(stacks))
	for i, s := range stacks {
		ids[i] = string(s)
	}
	return notificationsClick + strings.Join(ids, "\n")
}

func ParseNotificationsClick(click string) ([]ID, bool) {
	rest, ok := strings.CutPrefix(click, notificationsClick)
	if !ok {
		return nil, false
	}
	var stacks []ID
	for s := range strings.SplitSeq(rest, "\n") {
		if s != "" {
			stacks = append(stacks, ID(s))
		}
	}
	return stacks, true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}

type HistoryEntry struct {
	ID        ID        `json:"id"`
	Stack     ID        `json:"stack"`
	Kind      PingKind  `json:"kind"`
	News      NewsKind  `json:"news,omitempty"`
	At        time.Time `json:"at"`
	Title     string    `json:"title"`
	Where     string    `json:"where,omitempty"`
	What      string    `json:"what"`
	Detail    string    `json:"detail,omitempty"`
	AgentID   ID        `json:"agentId,omitempty"`
	CardID    ID        `json:"cardId,omitempty"`
	Concierge bool      `json:"concierge,omitempty"`
	PR        PRKey     `json:"pr,omitzero"`
	Focus     string    `json:"focus,omitempty"`
	URL       string    `json:"url,omitempty"`
	PaneID    ID        `json:"paneId,omitempty"`
	Gone      string    `json:"gone,omitempty"`
	Seen      bool      `json:"seen,omitempty"`
	Quiet     bool      `json:"quiet,omitempty"`
	Asks      bool      `json:"asks,omitempty"`
}

func (e HistoryEntry) Dealt() bool { return e.Gone != "" || (e.Seen && !e.Holds()) }

func (e HistoryEntry) Holds() bool {
	return e.Gone == "" && (e.Kind == PingApproval || (e.Kind == PingInput && !e.Asks))
}

func (e HistoryEntry) Unseen() bool { return !e.Seen && e.Gone == "" }

func (e HistoryEntry) Waiting() bool {
	switch e.Kind {
	case PingInput, PingApproval:
		return true
	case PingPR:
		return e.News.Bad() || e.News == NewsReviewAsked
	}
	return false
}

type HistoryPlace struct {
	Space, Worktree string
	Branch          string
}

func (p HistoryPlace) IsZero() bool { return p.Space == "" }

func (s *State) PlaceOf(e HistoryEntry) HistoryPlace {
	if e.Concierge || e.Kind == PingUsage {
		return HistoryPlace{}
	}
	if ag, ok := s.Agent(e.AgentID); ok && e.AgentID != "" {
		sp, _ := s.Space(ag.SpaceID)
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			if wt.ID == ag.WorktreeID {
				return HistoryPlace{Space: sp.Name, Worktree: wt.DisplayName()}
			}
		}
	}
	name, branch, _ := strings.Cut(e.Where, " · ")
	sp, ok := s.SpaceByName(name)
	if !e.PR.IsZero() {
		sp, ok = s.Space(e.PR.SpaceID)
	}
	if !ok {
		return HistoryPlace{}
	}
	if branch == "" {
		return HistoryPlace{Space: sp.Name}
	}
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if wt.Branch == branch || wt.GoesBy(branch) {
			return HistoryPlace{Space: sp.Name, Worktree: wt.DisplayName()}
		}
	}
	if !e.PR.IsZero() {
		return HistoryPlace{Space: sp.Name, Branch: branch}
	}
	return HistoryPlace{Space: sp.Name, Worktree: branch}
}

func (p Ping) Stack() ID {
	switch {
	case !p.PR.IsZero():
		return PRPingID(p.PR)
	case p.PaneID != "":
		return p.PaneID
	case p.AgentID != "":
		return p.AgentID
	case p.Concierge:
		return "concierge"
	}
	return p.ID
}

type PRNews struct {
	PR    PRKey      `json:"pr"`
	Items []string   `json:"items"`
	Kinds []NewsKind `json:"kinds,omitempty"`
	From  time.Time  `json:"from"`
}

type PRMemory struct {
	Number      int       `json:"number"`
	Title       string    `json:"title,omitempty"`
	Mine        bool      `json:"mine,omitempty"`
	Open        bool      `json:"open,omitempty"`
	ReviewAsked bool      `json:"reviewAsked,omitempty"`
	Updated     time.Time `json:"updated,omitzero"`
	SeenAt      time.Time `json:"seenAt,omitzero"`
	FailedOID   string    `json:"failedOid,omitempty"`
	Failed      []string  `json:"failed,omitempty"`
	FailureTold bool      `json:"failureTold,omitempty"`
	PassedOID   string    `json:"passedOid,omitempty"`
	MergeOID    string    `json:"mergeOid,omitempty"`
	MergedBy    string    `json:"mergedBy,omitempty"`
	MergedAt    time.Time `json:"mergedAt,omitzero"`
	BaseRef     string    `json:"baseRef,omitempty"`
	WatchUntil  time.Time `json:"watchUntil,omitzero"`
	MergeFailed []string  `json:"mergeFailed,omitempty"`
}

func (m PRMemory) Watched() bool { return !m.Open && m.MergeOID != "" }

type PRSpaceMemory struct {
	SpaceID ID         `json:"spaceId"`
	ReadAt  time.Time  `json:"readAt,omitzero"`
	PRs     []PRMemory `json:"prs,omitempty"`
	Head    string     `json:"head,omitempty"`
	Push    *PushWatch `json:"push,omitempty"`
}

type PushWatch struct {
	OID        string    `json:"oid"`
	Branch     string    `json:"branch"`
	Headline   string    `json:"headline,omitempty"`
	URL        string    `json:"url,omitempty"`
	PushedAt   time.Time `json:"pushedAt"`
	WatchUntil time.Time `json:"watchUntil"`
	Failed     []string  `json:"failed,omitempty"`
}

func PushPingID(spaceID ID) ID { return ID("push:" + string(spaceID)) }

func (m PRSpaceMemory) Of(number int) (PRMemory, bool) {
	for _, p := range m.PRs {
		if p.Number == number {
			return p, true
		}
	}
	return PRMemory{}, false
}

type RememberPRs struct{ Memory PRSpaceMemory }

func (n PRNews) Text() string { return strings.Join(n.Items, " · ") }

func (n PRNews) NeedText() string {
	var parts []string
	for i, it := range n.Items {
		if !n.KindOf(i).AboutChecks() {
			parts = append(parts, it)
		}
	}
	return strings.Join(parts, " · ")
}

func (n PRNews) Verdict() (approved, written bool) {
	first := true
	for i := range n.Items {
		k := n.KindOf(i)
		if k.AboutChecks() {
			continue
		}
		if first {
			approved, first = k == NewsApproved, false
		}
		if k != NewsApproved {
			written = true
		}
	}
	return approved, written
}

func (n PRNews) KindOf(i int) NewsKind {
	if i < len(n.Kinds) {
		return n.Kinds[i]
	}
	return NewsNone
}

type RecordHistory struct{ Entries []HistoryEntry }

type ClearHistory struct {
	ID    ID
	Stack ID
	Dealt bool
	All   bool
}

type SeeHistory struct{}

type SeeHistoryOf struct {
	Stack  ID
	CardID ID
	All    bool
}

type EndHistory struct {
	Stack ID
	News  NewsKind
	Gone  string
}

type AddPRNews struct {
	PR   PRKey
	Text string
	Kind NewsKind
	At   time.Time
}

type DropPRNews struct {
	PR   PRKey
	Kind NewsKind
}

type ReadPR struct{ PR PRKey }
type ReadAllPRs struct{}

type MutePR struct {
	PR   PRKey
	Mute bool
}

type SetPRNotify struct {
	On, Comments, Bots, Reviews, Checks, WeakChecks, AfterMerge bool
	ChecksPass                                                  bool
	AfterMergePass                                              bool
	AfterPush                                                   bool
	ReviewRequests                                              bool
	SoundPath                                                   string
}

type HistoryChanged struct{}
type PRNewsChanged struct{}

type PRMemoryChanged struct{}

func (RememberPRs) isCommand()   {}
func (RecordHistory) isCommand() {}
func (ClearHistory) isCommand()  {}
func (SeeHistory) isCommand()    {}
func (SeeHistoryOf) isCommand()  {}
func (EndHistory) isCommand()    {}
func (AddPRNews) isCommand()     {}
func (DropPRNews) isCommand()    {}
func (ReadPR) isCommand()        {}
func (ReadAllPRs) isCommand()    {}
func (MutePR) isCommand()        {}
func (SetPRNotify) isCommand()   {}

func (PRMemoryChanged) isEvent() {}
func (HistoryChanged) isEvent()  {}
func (PRNewsChanged) isEvent()   {}

func (a *applier) applyNews(cmd Command) error {
	switch c := cmd.(type) {
	case RememberPRs:
		if c.Memory.SpaceID == "" {
			return ValidationError{"pull request memory needs a space"}
		}
		i := slices.IndexFunc(a.s.PRMemory, func(m PRSpaceMemory) bool { return m.SpaceID == c.Memory.SpaceID })
		if i < 0 {
			a.s.PRMemory = append(a.s.PRMemory, c.Memory)
		} else {
			a.s.PRMemory[i] = c.Memory
		}
		a.s.PRMemory = slices.DeleteFunc(a.s.PRMemory, func(m PRSpaceMemory) bool {
			return !slices.ContainsFunc(a.s.Spaces, func(sp Space) bool { return sp.ID == m.SpaceID }) && m.SpaceID != c.Memory.SpaceID
		})
		a.emit(PRMemoryChanged{})
		return nil
	case RecordHistory:
		if len(c.Entries) == 0 {
			return nil
		}
		for _, e := range c.Entries {
			if e.Stack == "" {
				return ValidationError{"a history card needs a stack"}
			}
		}
		for _, e := range c.Entries {
			a.s.HistorySeq++
			e.ID = ID("h" + itoa(a.s.HistorySeq))
			if e.At.IsZero() {
				e.At = a.now
			}
			a.s.History = append(a.s.History, e)
		}
		a.trimHistory()
		a.emit(HistoryChanged{})
		return nil
	case ClearHistory:
		n := len(a.s.History)
		a.s.History = slices.DeleteFunc(a.s.History, func(e HistoryEntry) bool {
			return c.All || (c.Dealt && e.Dealt()) || (c.ID != "" && e.ID == c.ID) || (c.Stack != "" && e.Stack == c.Stack)
		})
		if len(a.s.History) != n {
			a.emit(HistoryChanged{})
		}
		return nil
	case SeeHistory:
		a.s.HistorySeen = a.now
		a.emit(HistoryChanged{})
		return nil
	case SeeHistoryOf:
		changed := false
		for i := range a.s.History {
			e := &a.s.History[i]
			if !e.Seen && (c.All || (c.Stack != "" && e.Stack == c.Stack) || (c.CardID != "" && e.CardID == c.CardID)) {
				e.Seen, changed = true, true
			}
		}
		if changed {
			a.emit(HistoryChanged{})
		}
		return nil
	case EndHistory:
		changed := false
		for i := range a.s.History {
			e := &a.s.History[i]
			if e.Stack == c.Stack && e.News == c.News && e.Gone == "" {
				e.Gone, changed = c.Gone, true
			}
		}
		if changed {
			a.emit(HistoryChanged{})
		}
		return nil
	case AddPRNews:
		text := strings.TrimSpace(c.Text)
		if c.PR.IsZero() || text == "" {
			return ValidationError{"pull request news needs a pull request and a text"}
		}
		at := c.At
		if at.IsZero() {
			at = a.now
		}
		i := slices.IndexFunc(a.s.PRNews, func(n PRNews) bool { return n.PR == c.PR })
		if i < 0 {
			a.s.PRNews = append(a.s.PRNews, PRNews{PR: c.PR, From: at})
			i = len(a.s.PRNews) - 1
		}
		n := &a.s.PRNews[i]
		if at.Before(n.From) {
			n.From = at
		}
		items, kinds := []string{text}, []NewsKind{c.Kind}
		for j, it := range n.Items {
			if it != text && len(items) < PRNewsMax {
				items, kinds = append(items, it), append(kinds, n.KindOf(j))
			}
		}
		n.Items, n.Kinds = items, kinds
		a.emit(PRNewsChanged{})
		return nil
	case DropPRNews:
		i := slices.IndexFunc(a.s.PRNews, func(n PRNews) bool { return n.PR == c.PR })
		if i < 0 {
			return nil
		}
		n := &a.s.PRNews[i]
		var items []string
		var kinds []NewsKind
		for j, it := range n.Items {
			if k := n.KindOf(j); k != c.Kind {
				items, kinds = append(items, it), append(kinds, k)
			}
		}
		if len(items) == len(n.Items) {
			return nil
		}
		if len(items) == 0 {
			a.readPR(c.PR)
			return nil
		}
		n.Items, n.Kinds = items, kinds
		a.emit(PRNewsChanged{})
		return nil
	case ReadPR:
		a.readPR(c.PR)
		return nil
	case ReadAllPRs:
		if len(a.s.PRNews) > 0 {
			a.s.PRNews = nil
			a.emit(PRNewsChanged{})
		}
		return nil
	case MutePR:
		if c.PR.IsZero() {
			return ValidationError{"mute needs a pull request"}
		}
		muted := a.s.PRMuted(c.PR)
		switch {
		case c.Mute && !muted:
			a.s.MutedPRs = append(a.s.MutedPRs, c.PR)
		case !c.Mute && muted:
			a.s.MutedPRs = slices.DeleteFunc(a.s.MutedPRs, func(k PRKey) bool { return k == c.PR })
		default:
			return nil
		}
		a.emit(PRNewsChanged{})
		return nil
	case SetPRNotify:
		st := &a.s.Settings
		st.PRNotifyOff, st.PRCommentsOff, st.PRBots = !c.On, !c.Comments, c.Bots
		st.PRReviewsOff, st.PRChecksOff, st.PRWeakChecks, st.PRAfterMergeOff = !c.Reviews, !c.Checks, c.WeakChecks, !c.AfterMerge
		st.PRChecksPassOff = !c.ChecksPass
		st.PRAfterMergePassOff, st.PRAfterPushOff = !c.AfterMergePass, !c.AfterPush
		st.PRReviewAskOff = !c.ReviewRequests
		st.SoundPR = strings.TrimSpace(c.SoundPath)
		a.emit(SettingsChanged{})
		return nil
	case MuteNotifications:
		a.mute(c)
		return nil
	case MuteTimeUp:
		if a.s.Settings.MuteEnded(a.now) {
			a.mute(MuteNotifications{})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) trimHistory() {
	old := a.now.Add(-HistoryFor)
	a.s.History = slices.DeleteFunc(a.s.History, func(e HistoryEntry) bool { return e.At.Before(old) })
	if extra := len(a.s.History) - HistoryMax; extra > 0 {
		a.s.History = slices.Delete(a.s.History, 0, extra)
	}
}

func (a *applier) readPR(k PRKey) {
	n := len(a.s.PRNews)
	a.s.PRNews = slices.DeleteFunc(a.s.PRNews, func(n PRNews) bool { return n.PR == k })
	if len(a.s.PRNews) != n {
		a.emit(PRNewsChanged{})
	}
	a.dropPings("read", func(p Ping) bool { return p.Kind == PingPR && p.PR == k })
	changed := false
	for i := range a.s.History {
		if e := &a.s.History[i]; e.PR == k && e.Unseen() {
			e.Seen, changed = true, true
		}
	}
	if changed {
		a.emit(HistoryChanged{})
	}
}

func (a *applier) settleHistory() {
	changed := false
	for i := range a.s.History {
		e := &a.s.History[i]
		if e.Kind == PingApproval && e.CardID != "" {
			if card := a.s.card(e.CardID); card != nil {
				if gone, detail, url := CardOutcome(*card); gone != "" && (e.Gone != gone || e.Detail != detail || e.URL != url) {
					e.Gone, e.Detail, e.URL, changed = gone, detail, url, true
				}
				continue
			}
		}
		if e.Gone != "" {
			continue
		}
		if e.AgentID != "" && !e.Seen && a.s.agent(e.AgentID) == nil {
			e.Gone, changed = "Closed", true
			continue
		}
		switch e.Kind {
		case PingInput:
			ag := a.s.agent(e.AgentID)
			switch {
			case ag == nil:
				e.Gone, changed = "Answered", true
			case e.Asks:
				if ag.Status != Done && ag.Status != Idle {
					e.Gone, changed = "Answered", true
				}
			case !a.s.Waits(ag):
				e.Gone, changed = "Answered", true
			}
		case PingApproval:
			e.Gone, changed = "Answered", true
		}
		if e.Gone == "" && !e.Seen && a.resultHandled(*e) {
			e.Seen, changed = true, true
		}
	}
	if changed {
		a.emit(HistoryChanged{})
	}
}

func (a *applier) resultHandled(e HistoryEntry) bool {
	if e.AgentID == "" || !(e.Kind == PingDone || e.Kind == PingInput && e.Asks) {
		return false
	}
	ag := a.s.agent(e.AgentID)
	return ag != nil && (ag.ResultAt.IsZero() || ag.ResultAt.After(e.At))
}

func (a *applier) seeLookedAt(tabID ID) {
	pr := a.s.PROfTab(tabID)
	changed := false
	for i := range a.s.History {
		if e := &a.s.History[i]; e.Unseen() && a.s.cardAbout(*e, tabID, pr) {
			e.Seen, changed = true, true
		}
	}
	if changed {
		a.emit(HistoryChanged{})
	}
}

func (s *State) lookedAtDue(tabID ID) bool {
	pr := s.PROfTab(tabID)
	return slices.ContainsFunc(s.History, func(e HistoryEntry) bool { return e.Unseen() && s.cardAbout(e, tabID, pr) })
}

func (s *State) cardAbout(e HistoryEntry, tabID ID, pr PRKey) bool {
	if !pr.IsZero() && e.PR == pr {
		return true
	}
	if e.PaneID != "" {
		tab, ok := s.TabOfPane(e.PaneID)
		return ok && tab.ID == tabID
	}
	ag := s.agent(e.AgentID)
	return ag != nil && ag.TabID == tabID
}

func (s *State) PROfTab(tabID ID) PRKey {
	sp, _, tab := s.tab(tabID)
	if tab == nil {
		return PRKey{}
	}
	for i := range tab.Panes {
		p := &tab.Panes[i]
		if p.Kind == PanePR && p.PR > 0 {
			return PRKey{SpaceID: sp.ID, Number: p.PR}
		}
	}
	return PRKey{}
}

func (s *State) PRSeen() PRKey {
	if s.WindowAway {
		return PRKey{}
	}
	_, wt := s.worktree(s.ActiveWorktreeID)
	if wt == nil {
		return PRKey{}
	}
	return s.PROfTab(wt.ActiveTabID)
}

func (s *State) PRMemoryOf(spaceID ID) PRSpaceMemory {
	for _, m := range s.PRMemory {
		if m.SpaceID == spaceID {
			return m
		}
	}
	return PRSpaceMemory{SpaceID: spaceID}
}

func (s *State) NewsOf(k PRKey) (PRNews, bool) {
	for _, n := range s.PRNews {
		if n.PR == k {
			return n, true
		}
	}
	return PRNews{}, false
}

func (s *State) PRMuted(k PRKey) bool { return slices.Contains(s.MutedPRs, k) }

func (s *State) HistoryNew() (n int, waiting bool) {
	var stacks []ID
	for _, e := range s.History {
		if !e.Unseen() || e.Quiet {
			continue
		}
		waiting = waiting || e.Waiting()
		if !slices.Contains(stacks, e.Stack) {
			stacks = append(stacks, e.Stack)
		}
	}
	return len(stacks), waiting
}

func (s *State) PRKeyOf(worktreeID ID, number int) PRKey {
	sp, _ := s.worktree(worktreeID)
	if sp == nil {
		return PRKey{}
	}
	return PRKey{SpaceID: sp.ID, Number: number}
}

func ParsePRPingID(id ID) (k PRKey, checks, ok bool) {
	rest, found := strings.CutPrefix(string(id), "pr:")
	if !found {
		return PRKey{}, false, false
	}
	rest, checks = strings.CutSuffix(rest, ":checks")
	i := strings.LastIndexByte(rest, ':')
	if i <= 0 {
		return PRKey{}, false, false
	}
	n := 0
	for _, c := range rest[i+1:] {
		if c < '0' || c > '9' {
			return PRKey{}, false, false
		}
		n = n*10 + int(c-'0')
	}
	if n == 0 {
		return PRKey{}, false, false
	}
	return PRKey{SpaceID: ID(rest[:i]), Number: n}, checks, true
}
