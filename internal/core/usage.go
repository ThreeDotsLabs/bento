package core

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	UsageWarnDefault  = 70
	UsageAlertDefault = 90
	UsageStaleAfter   = 15 * time.Minute
	UsageShareNotable = 5.0
	usagePaceFraction = 0.1
	usagePaceSpan     = 1.0 / 3
	usageSampleKeep   = 24 * time.Hour
	usageSampleMax    = 1200
)

type Usage struct {
	Snapshot UsageSnapshot         `json:"snapshot,omitzero"`
	Error    string                `json:"-"`
	ErrorAt  time.Time             `json:"-"`
	Samples  []UsageSample         `json:"samples,omitempty"`
	Fired    map[string]UsageFired `json:"fired,omitempty"`
	Shares   []UsageShare          `json:"shares,omitempty"`
	Pending  []UsageSpend          `json:"pending,omitempty"`
}

type UsageSpend struct {
	AccountID  ID      `json:"accountId"`
	Limit      string  `json:"limit,omitempty"`
	AgentID    ID      `json:"agentId"`
	WorktreeID ID      `json:"worktreeId,omitempty"`
	SpaceID    ID      `json:"spaceId,omitempty"`
	Title      string  `json:"title,omitempty"`
	Cost       float64 `json:"cost"`
}

type UsageSample struct {
	Key      string    `json:"key"`
	At       time.Time `json:"at"`
	Percent  float64   `json:"percent"`
	ResetsAt time.Time `json:"resetsAt"`
}

type UsageFired struct {
	ResetsAt   time.Time `json:"resetsAt"`
	Thresholds []int     `json:"thresholds,omitempty"`
	Pace       bool      `json:"pace,omitempty"`
}

type UsageShare struct {
	AccountID  ID        `json:"accountId,omitempty"`
	Limit      string    `json:"limit"`
	ResetsAt   time.Time `json:"resetsAt"`
	AgentID    ID        `json:"agentId,omitempty"`
	WorktreeID ID        `json:"worktreeId,omitempty"`
	SpaceID    ID        `json:"spaceId,omitempty"`
	Title      string    `json:"title,omitempty"`
	Percent    float64   `json:"percent"`
}

type UsageLevel int

const (
	UsageLevelNormal UsageLevel = iota
	UsageLevelWarn
	UsageLevelAlert
	UsageLevelReached
)

type UsagePrefs struct {
	Show       bool
	Compact    bool
	Warn       int
	Alert      int
	Thresholds bool
	Pace       bool
	Reset      bool
	Shares     bool
	SoundPath  string
}

func (s Settings) UsagePrefs() UsagePrefs {
	p := UsagePrefs{
		Show:       !s.UsageHidden,
		Compact:    s.UsageCompact,
		Warn:       s.UsageWarn,
		Alert:      s.UsageAlert,
		Thresholds: !s.UsageAlertsOff,
		Pace:       !s.UsagePaceOff,
		Reset:      !s.UsageResetOff,
		Shares:     s.UsageShares,
		SoundPath:  s.SoundUsage,
	}
	if p.Warn == 0 {
		p.Warn = UsageWarnDefault
	}
	if p.Alert == 0 {
		p.Alert = UsageAlertDefault
	}
	return p
}

func (p UsagePrefs) Level(percent float64) UsageLevel {
	switch {
	case percent >= 100:
		return UsageLevelReached
	case percent >= float64(p.Alert):
		return UsageLevelAlert
	case percent >= float64(p.Warn):
		return UsageLevelWarn
	}
	return UsageLevelNormal
}

type SetUsagePrefs struct {
	Show, Compact           bool
	Warn, Alert             int
	Thresholds, Pace, Reset bool
	Shares                  bool
	SoundPath               string
}

func (a *applier) setUsagePrefs(c SetUsagePrefs) error {
	warn := min(max(c.Warn, 1), 100)
	alert := min(max(c.Alert, 1), 100)
	if warn >= alert {
		return ValidationError{fmt.Sprintf("warn threshold %d must be below alert threshold %d", warn, alert)}
	}
	st := &a.s.Settings
	st.UsageHidden, st.UsageCompact = !c.Show, c.Compact
	st.UsageWarn, st.UsageAlert = warn, alert
	if warn == UsageWarnDefault && alert == UsageAlertDefault {
		st.UsageWarn, st.UsageAlert = 0, 0
	}
	st.UsageAlertsOff, st.UsagePaceOff, st.UsageResetOff = !c.Thresholds, !c.Pace, !c.Reset
	st.UsageShares = c.Shares
	st.SoundUsage = strings.TrimSpace(c.SoundPath)
	a.emit(SettingsChanged{})
	return nil
}

type ReportUsage struct{ Snapshot UsageSnapshot }

type UsageFetchFailed struct {
	Err string
	At  time.Time
}

type RefreshUsage struct{}

type UsageChanged struct{}

type UsageRefreshRequested struct{}

type UsageAlertKind int

const (
	UsageThresholdCrossed UsageAlertKind = iota
	UsageLimitReached
	UsagePaceWarning
	UsageWindowReset
)

type UsageAlert struct {
	Kind      UsageAlertKind
	Limit     UsageLimit
	Threshold int
	ETA       time.Time
	Others    string
}

func (e UsageAlert) Text(now time.Time) (title, body string) {
	name := e.Limit.Name()
	switch e.Kind {
	case UsageLimitReached:
		title = fmt.Sprintf("Claude usage: %s limit reached", name)
		body = "Resets " + FormatReset(e.Limit.ResetsAt, now)
	case UsagePaceWarning:
		title = fmt.Sprintf("Claude usage: %s will run out", name)
		body = fmt.Sprintf("At this pace ~%s, %s before the reset", FormatClock(e.ETA, now), FormatDuration(e.Limit.ResetsAt.Sub(e.ETA)))
	case UsageWindowReset:
		title = fmt.Sprintf("Claude usage: %s reset", name)
		body = "Usable again"
	default:
		title = fmt.Sprintf("Claude usage: %s at %d%%", name, int(e.Limit.Percent))
		body = "Resets " + FormatReset(e.Limit.ResetsAt, now)
	}
	if e.Others != "" {
		body += " · " + e.Others
	}
	return title, body
}

func FormatReset(at, now time.Time) string {
	if at.IsZero() {
		return "at an unknown time"
	}
	d := at.Sub(now)
	if d < 0 {
		return "now"
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("in %s (%s)", FormatDuration(d), at.In(now.Location()).Format("15:04"))
	}
	return at.In(now.Location()).Format("Mon 15:04")
}

func FormatClock(at, now time.Time) string {
	l := at.In(now.Location())
	if l.YearDay() == now.YearDay() && l.Year() == now.Year() {
		return l.Format("15:04")
	}
	return l.Format("Mon 15:04")
}

func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Minute)
	days := int(d / (24 * time.Hour))
	h := int(d/time.Hour) % 24
	m := int(d/time.Minute) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, h)
	case h > 0:
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func FormatAge(at, now time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%d days ago", int(d/(24*time.Hour)))
}

func (a *applier) reportUsage(c ReportUsage) error {
	if len(c.Snapshot.Limits) == 0 {
		return ValidationError{"usage snapshot without limits"}
	}
	u := &a.s.Usage
	prev := u.Snapshot
	now := c.Snapshot.At
	prefs := a.s.Settings.UsagePrefs()
	if u.Fired == nil {
		u.Fired = map[string]UsageFired{}
	}
	u.attribute(a.s, TerminalAccountID(AgentClaude), prev.Limits, c.Snapshot.Limits, now)
	for _, lim := range c.Snapshot.Limits {
		key := lim.Key()
		fired, had := u.Fired[key]
		if had && !sameCycle(fired.ResetsAt, lim.ResetsAt) {
			ended := windowMove(fired.ResetsAt, lim.ResetsAt, now) == windowNext
			if ended && prefs.Reset && (len(fired.Thresholds) > 0 || fired.Pace) {
				a.emit(UsageAlert{Kind: UsageWindowReset, Limit: lim, Others: others(c.Snapshot, key)})
			}
			fired = UsageFired{}
			u.Samples = dropSamples(u.Samples, key)
		}
		fired.ResetsAt = lim.ResetsAt
		u.Samples = append(u.Samples, UsageSample{Key: key, At: now, Percent: lim.Percent, ResetsAt: lim.ResetsAt})

		var crossed int
		for _, th := range []int{prefs.Warn, prefs.Alert, 100} {
			if lim.Percent >= float64(th) && !containsInt(fired.Thresholds, th) {
				fired.Thresholds = append(fired.Thresholds, th)
				crossed = th
			}
		}
		if crossed > 0 && prefs.Thresholds {
			kind := UsageThresholdCrossed
			if crossed == 100 {
				kind = UsageLimitReached
			}
			a.emit(UsageAlert{Kind: kind, Limit: lim, Threshold: crossed, Others: others(c.Snapshot, key)})
		}

		if !fired.Pace && lim.Percent < 100 && !lim.ResetsAt.IsZero() {
			if eta, ok := usagePace(u.Samples, key, now, lim.Length()); ok && eta.Before(lim.ResetsAt) {
				fired.Pace = true
				if prefs.Pace {
					a.emit(UsageAlert{Kind: UsagePaceWarning, Limit: lim, ETA: eta, Others: others(c.Snapshot, key)})
				}
			}
		}
		u.Fired[key] = fired
	}
	u.Samples = pruneSamples(u.Samples, now)
	u.Snapshot = c.Snapshot
	u.Error, u.ErrorAt = "", time.Time{}
	a.emit(UsageChanged{})
	return nil
}

func sameCycle(a, b time.Time) bool {
	if a.IsZero() || b.IsZero() {
		return a.IsZero() == b.IsZero()
	}
	d := a.Sub(b)
	return d < time.Minute && d > -time.Minute
}

const usageResetEarly = 5 * time.Minute

type windowStep int

const (
	windowSame windowStep = iota
	windowNext
	windowOther
)

func windowMove(before, after, now time.Time) windowStep {
	switch {
	case sameCycle(before, after):
		return windowSame
	case before.IsZero() || after.IsZero() || !now.Before(before.Add(-usageResetEarly)):
		return windowNext
	}
	return windowOther
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func others(s UsageSnapshot, key string) string {
	var parts []string
	for _, l := range s.Limits {
		if l.Key() == key {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %d%%", strings.ToLower(l.Label()), int(l.Percent)))
	}
	return strings.Join(parts, ", ")
}

func usagePace(samples []UsageSample, key string, now time.Time, window time.Duration) (time.Time, bool) {
	lookback := time.Duration(float64(window) * usagePaceFraction)
	if lookback <= 0 {
		return time.Time{}, false
	}
	var xs, ys []float64
	var first time.Time
	for _, s := range samples {
		if s.Key != key || now.Sub(s.At) > lookback {
			continue
		}
		if first.IsZero() {
			first = s.At
		}
		xs = append(xs, s.At.Sub(first).Minutes())
		ys = append(ys, s.Percent)
	}
	if len(xs) < 2 || xs[len(xs)-1]-xs[0] < lookback.Minutes()*usagePaceSpan {
		return time.Time{}, false
	}
	n := float64(len(xs))
	var sx, sy, sxx, sxy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
		sxx += xs[i] * xs[i]
		sxy += xs[i] * ys[i]
	}
	den := n*sxx - sx*sx
	if den == 0 {
		return time.Time{}, false
	}
	slope := (n*sxy - sx*sy) / den
	if slope <= 0 {
		return time.Time{}, false
	}
	last := ys[len(ys)-1]
	minutes := (100 - last) / slope
	if math.IsInf(minutes, 0) || math.IsNaN(minutes) {
		return time.Time{}, false
	}
	return now.Add(time.Duration(minutes * float64(time.Minute))), true
}

func dropSamples(samples []UsageSample, key string) []UsageSample {
	out := samples[:0]
	for _, s := range samples {
		if s.Key != key {
			out = append(out, s)
		}
	}
	return out
}

func pruneSamples(samples []UsageSample, now time.Time) []UsageSample {
	out := samples[:0]
	for _, s := range samples {
		if now.Sub(s.At) <= usageSampleKeep {
			out = append(out, s)
		}
	}
	if len(out) > usageSampleMax {
		out = out[len(out)-usageSampleMax:]
	}
	return out
}

func (u *Usage) attribute(s *State, account ID, prev, cur []UsageLimit, now time.Time) {
	u.Shares = pruneShares(u.Shares, now)
	for _, lim := range cur {
		key := lim.Key()
		before, had := limitOf(prev, key)
		var growth float64
		switch {
		case !had:
			u.Shares = dropShares(u.Shares, account, key, lim.ResetsAt)
			growth = lim.Percent
		default:
			switch windowMove(before.ResetsAt, lim.ResetsAt, now) {
			case windowSame:
				growth = lim.Percent - before.Percent
			case windowNext:
				u.Shares = dropShares(u.Shares, account, key, before.ResetsAt)
				growth = lim.Percent
			case windowOther:
				u.Pending = dropSpend(u.Pending, account, key)
				continue
			}
		}
		if growth <= 0 {
			continue
		}
		var total float64
		for _, sp := range u.Pending {
			if sp.AccountID == account && (sp.Limit == key || sp.Limit == "") {
				total += sp.Cost
			}
		}
		if total == 0 {
			u.addShare(UsageShare{AccountID: account, Limit: key, ResetsAt: lim.ResetsAt, Percent: growth})
			continue
		}
		for _, sp := range u.Pending {
			if sp.AccountID != account || (sp.Limit != key && sp.Limit != "") {
				continue
			}
			title := sp.Title
			if ag := s.agent(sp.AgentID); ag != nil {
				title = s.agentTitle(ag)
			}
			u.addShare(UsageShare{AccountID: account, Limit: key, ResetsAt: lim.ResetsAt, AgentID: sp.AgentID, WorktreeID: sp.WorktreeID, SpaceID: sp.SpaceID, Title: title, Percent: growth * sp.Cost / total})
		}
		u.Pending = dropSpend(u.Pending, account, key)
	}
	u.fitShares(account, cur)
	out := u.Pending[:0]
	for _, sp := range u.Pending {
		if _, has := limitOf(cur, sp.Limit); sp.AccountID != account || (sp.Limit != "" && has) {
			out = append(out, sp)
		}
	}
	u.Pending = out
}

func meterReading(meter, reading []UsageLimit, now time.Time) []UsageLimit {
	out := make([]UsageLimit, 0, len(meter)+len(reading))
	for _, r := range reading {
		m, had := limitOf(meter, r.Key())
		switch {
		case !had:
		case sameCycle(m.ResetsAt, r.ResetsAt):
			r.ResetsAt, r.Percent = m.ResetsAt, max(m.Percent, r.Percent)
		case !m.ResetsAt.IsZero() && (r.ResetsAt.IsZero() || r.ResetsAt.Before(m.ResetsAt)):
			r = m
		}
		out = append(out, r)
	}
	for _, m := range meter {
		if _, has := limitOf(reading, m.Key()); !has && (m.ResetsAt.IsZero() || now.Before(m.ResetsAt)) {
			out = append(out, m)
		}
	}
	return out
}

func (u *Usage) fitShares(account ID, limits []UsageLimit) {
	for _, l := range limits {
		of := func(sh UsageShare) bool {
			return sh.Account() == account && sh.Limit == l.Key() && sameCycle(sh.ResetsAt, l.ResetsAt)
		}
		var sum float64
		for _, sh := range u.Shares {
			if of(sh) {
				sum += sh.Percent
			}
		}
		if sum <= l.Percent {
			continue
		}
		for i := range u.Shares {
			if of(u.Shares[i]) {
				u.Shares[i].Percent *= l.Percent / sum
			}
		}
	}
}

func (s *State) fitUsageShares() {
	terminal := TerminalAccountID(AgentClaude)
	s.Usage.fitShares(terminal, s.Usage.Snapshot.Limits)
	for id, m := range s.AccountUsage {
		if id != terminal {
			s.Usage.fitShares(id, m.Limits)
		}
	}
}

func limitOf(limits []UsageLimit, key string) (UsageLimit, bool) {
	for _, l := range limits {
		if l.Key() == key {
			return l, true
		}
	}
	return UsageLimit{}, false
}

func (sh UsageShare) Account() ID {
	if sh.AccountID == "" {
		return TerminalAccountID(AgentClaude)
	}
	return sh.AccountID
}

func (u *Usage) addShare(sh UsageShare) {
	for i := range u.Shares {
		x := &u.Shares[i]
		if x.Account() == sh.Account() && x.Limit == sh.Limit && x.AgentID == sh.AgentID && sameCycle(x.ResetsAt, sh.ResetsAt) {
			x.Percent += sh.Percent
			if sh.Title != "" {
				x.Title = sh.Title
			}
			return
		}
	}
	u.Shares = append(u.Shares, sh)
}

func dropShares(shares []UsageShare, account ID, limit string, resetsAt time.Time) []UsageShare {
	out := shares[:0]
	for _, sh := range shares {
		if sh.Account() != account || sh.Limit != limit || !sameCycle(sh.ResetsAt, resetsAt) {
			out = append(out, sh)
		}
	}
	return out
}

func pruneShares(shares []UsageShare, now time.Time) []UsageShare {
	out := shares[:0]
	for _, sh := range shares {
		if sh.ResetsAt.IsZero() || now.Before(sh.ResetsAt) {
			out = append(out, sh)
		}
	}
	return out
}

func (u *Usage) addSpend(s *State, account ID, ag *Agent, cost float64) {
	limits := s.AccountMeter(account).Limits
	if len(limits) == 0 {
		u.addSpendTo(s, account, "", ag, cost)
		return
	}
	for _, l := range limits {
		u.addSpendTo(s, account, l.Key(), ag, cost)
	}
}

func (u *Usage) addSpendTo(s *State, account ID, limit string, ag *Agent, cost float64) {
	for i := range u.Pending {
		sp := &u.Pending[i]
		if sp.AccountID == account && sp.Limit == limit && sp.AgentID == ag.ID {
			sp.Cost += cost
			sp.Title = s.agentTitle(ag)
			return
		}
	}
	u.Pending = append(u.Pending, UsageSpend{AccountID: account, Limit: limit, AgentID: ag.ID, WorktreeID: ag.WorktreeID, SpaceID: ag.SpaceID, Title: s.agentTitle(ag), Cost: cost})
}

func dropSpend(pending []UsageSpend, account ID, limit string) []UsageSpend {
	out := pending[:0]
	for _, sp := range pending {
		if sp.AccountID != account || sp.Limit != limit {
			out = append(out, sp)
		}
	}
	return out
}

func (s *State) AgentTitle(id ID) string {
	ag := s.agent(id)
	if ag == nil {
		return ""
	}
	return s.agentTitle(ag)
}

func (s *State) agentTitle(ag *Agent) string {
	if _, _, t := s.tab(ag.TabID); t != nil && t.Title != "" && strings.Trim(t.Title, "0123456789") != "" {
		return t.Title
	}
	return ag.Name
}

func (u Usage) Stale(now time.Time) bool {
	return !u.Snapshot.At.IsZero() && now.Sub(u.Snapshot.At) > UsageStaleAfter
}

func (u Usage) Visible(p UsagePrefs, now time.Time) []UsageLimit {
	var out []UsageLimit
	var weekly *UsageLimit
	for _, l := range u.Snapshot.Limits {
		if !l.ResetsAt.IsZero() && !now.Before(l.ResetsAt) {
			l.Percent = 0
		}
		if !p.Compact {
			out = append(out, l)
			continue
		}
		if l.Kind == "session" {
			out = append(out, l)
		} else if weekly == nil || l.Percent > weekly.Percent {
			l := l
			weekly = &l
		}
	}
	if weekly != nil {
		out = append(out, *weekly)
	}
	return out
}

func (u Usage) TightestWeekly() (UsageLimit, bool) {
	return tightestWeekly(u.Snapshot.Limits)
}

func tightestWeekly(limits []UsageLimit) (UsageLimit, bool) {
	var best UsageLimit
	found := false
	for _, l := range limits {
		if l.Kind == "session" {
			continue
		}
		if !found || l.Percent > best.Percent {
			best, found = l, true
		}
	}
	return best, found
}

type UsageBy int

const (
	UsageByAgent UsageBy = iota
	UsageByWorktree
	UsageBySpace
)

func (sh UsageShare) of(by UsageBy, id ID) bool {
	switch by {
	case UsageByWorktree:
		return sh.WorktreeID == id
	case UsageBySpace:
		return sh.SpaceID == id
	}
	return sh.AgentID == id
}

func (u Usage) ShareOf(account ID, lim UsageLimit, by UsageBy, id ID) float64 {
	key := lim.Key()
	var sum float64
	for _, sh := range u.Shares {
		if sh.Limit == key && sh.of(by, id) && sh.Account() == account && sameCycle(sh.ResetsAt, lim.ResetsAt) {
			sum += sh.Percent
		}
	}
	return sum
}

type AccountShare struct {
	AccountID ID
	Limit     UsageLimit
	Percent   float64
}

func (s *State) WeeklyShare(by UsageBy, id ID, now time.Time) AccountShare {
	terminal := TerminalAccountID(AgentClaude)
	best := s.weeklyShareOn(terminal, s.Usage.Snapshot.Limits, by, id, now)
	for acct, m := range s.AccountUsage {
		if acct == terminal {
			continue
		}
		sh := s.weeklyShareOn(acct, m.Limits, by, id, now)
		if sh.Percent > best.Percent || (sh.Percent == best.Percent && sh.Percent > 0 && acct < best.AccountID) {
			best = sh
		}
	}
	return best
}

func (s *State) weeklyShareOn(account ID, limits []UsageLimit, by UsageBy, id ID, now time.Time) AccountShare {
	lim, ok := tightestWeekly(limits)
	if !ok || (!lim.ResetsAt.IsZero() && !now.Before(lim.ResetsAt)) {
		return AccountShare{}
	}
	return AccountShare{AccountID: account, Limit: lim, Percent: s.Usage.ShareOf(account, lim, by, id)}
}

func (s *State) WeeklyShares(by UsageBy, id ID, now time.Time) []AccountShare {
	var out []AccountShare
	add := func(account ID, limits []UsageLimit) {
		for _, l := range limits {
			if l.Kind == "session" || (!l.ResetsAt.IsZero() && !now.Before(l.ResetsAt)) {
				continue
			}
			if p := s.Usage.ShareOf(account, l, by, id); p > 0 {
				out = append(out, AccountShare{AccountID: account, Limit: l, Percent: p})
			}
		}
	}
	terminal := TerminalAccountID(AgentClaude)
	add(terminal, s.Usage.Snapshot.Limits)
	for acct, m := range s.AccountUsage {
		if acct != terminal {
			add(acct, m.Limits)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Percent != out[j].Percent {
			return out[i].Percent > out[j].Percent
		}
		if out[i].AccountID != out[j].AccountID {
			return out[i].AccountID < out[j].AccountID
		}
		return out[i].Limit.Key() < out[j].Limit.Key()
	})
	return out
}

func (u Usage) SharesOf(account ID, lim UsageLimit) []UsageShare {
	key := lim.Key()
	var out []UsageShare
	for _, sh := range u.Shares {
		if sh.Limit == key && sh.Percent > 0 && sh.Account() == account && sameCycle(sh.ResetsAt, lim.ResetsAt) {
			out = append(out, sh)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].AgentID == "") != (out[j].AgentID == "") {
			return out[j].AgentID == ""
		}
		return out[i].Percent > out[j].Percent
	})
	return out
}

func (SetUsagePrefs) isCommand()    {}
func (ReportUsage) isCommand()      {}
func (UsageFetchFailed) isCommand() {}
func (RefreshUsage) isCommand()     {}

func (UsageChanged) isEvent()          {}
func (UsageRefreshRequested) isEvent() {}
func (UsageAlert) isEvent()            {}
