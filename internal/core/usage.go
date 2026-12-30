package core

import (
	"cmp"
	"fmt"
	"math"
	"slices"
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
	Samples     []UsageSample               `json:"samples,omitempty"`
	Fired       map[string]UsageFired       `json:"fired,omitempty"`
	Shares      []UsageShare                `json:"shares,omitempty"`
	Pending     []UsageSpend                `json:"pending,omitempty"`
	Weighing    string                      `json:"weighing,omitempty"`
	Rates       map[string]UsageRate        `json:"rates,omitempty"`
	RatesLearnt string                      `json:"ratesLearnt,omitempty"`
	Readers     map[AgentKind]OutsideReader `json:"-"`
}

type UsageSpend struct {
	AccountID  ID          `json:"accountId"`
	Limit      string      `json:"limit,omitempty"`
	Model      string      `json:"model,omitempty"`
	AgentID    ID          `json:"agentId"`
	WorktreeID ID          `json:"worktreeId,omitempty"`
	SpaceID    ID          `json:"spaceId,omitempty"`
	Title      string      `json:"title,omitempty"`
	Source     UsageSource `json:"source,omitempty"`
	Program    AgentKind   `json:"program,omitempty"`
	RemEnv     ID          `json:"remoteEnvironment,omitempty"`
	Weight     float64     `json:"cost"`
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
	AccountID  ID          `json:"accountId,omitempty"`
	Limit      string      `json:"limit"`
	ResetsAt   time.Time   `json:"resetsAt"`
	AgentID    ID          `json:"agentId,omitempty"`
	WorktreeID ID          `json:"worktreeId,omitempty"`
	SpaceID    ID          `json:"spaceId,omitempty"`
	Title      string      `json:"title,omitempty"`
	Source     UsageSource `json:"source,omitempty"`
	Program    AgentKind   `json:"program,omitempty"`
	RemEnv     ID          `json:"remoteEnvironment,omitempty"`
	Percent    float64     `json:"percent"`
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
	AccountID ID
	Who       string
	Limit     UsageLimit
	Threshold int
	ETA       time.Time
	Forecast  Forecast
	Others    string
}

func (e UsageAlert) Text(now time.Time) (title, body string) {
	name := e.Limit.Name()
	switch e.Kind {
	case UsageLimitReached:
		title = fmt.Sprintf("%s: %s limit reached", e.who(), name)
		body = "Resets " + FormatReset(e.Limit.ResetsAt, now)
	case UsagePaceWarning:
		title, body = e.paceText(now)
	case UsageWindowReset:
		title = fmt.Sprintf("%s: %s reset", e.who(), name)
		body = "Usable again"
	default:
		title = fmt.Sprintf("%s: %s at %d%%", e.who(), name, int(e.Limit.Percent))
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
	s.foldEndedShares(account, prev, cur, now)
	u.Shares = pruneShares(u.Shares, now)
	for _, lim := range cur {
		key := lim.Key()
		before, had := limitOf(prev, key)
		var growth float64
		between := false
		switch {
		case !had:
			u.Shares = dropShares(u.Shares, account, key, lim.ResetsAt)
			growth = lim.Percent
		default:
			switch windowMove(before.ResetsAt, lim.ResetsAt, now) {
			case windowSame:
				growth, between = lim.Percent-before.Percent, true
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
		nobody := UsageSourceElsewhere
		var total float64
		for _, sp := range u.Pending {
			if sp.waitsOn(account, lim) {
				total += sp.Weight
			}
		}
		if total == 0 {
			u.addShare(UsageShare{AccountID: account, Limit: key, ResetsAt: lim.ResetsAt, Source: nobody, Percent: growth})
			continue
		}
		explained := s.explainedGrowth(account, key, total, growth, between)
		if between && explained == growth {
			u.learnRate(account, key, total, growth, now)
		}
		if rest := growth - explained; rest > 0 {
			u.addShare(UsageShare{AccountID: account, Limit: key, ResetsAt: lim.ResetsAt, Source: nobody, Percent: rest})
		}
		for _, sp := range u.Pending {
			if !sp.waitsOn(account, lim) || explained <= 0 {
				continue
			}
			title := sp.Title
			if ag := s.agent(sp.AgentID); ag != nil {
				title = s.agentTitle(ag)
			}
			part := explained * sp.Weight / total
			u.addShare(UsageShare{AccountID: account, Limit: key, ResetsAt: lim.ResetsAt, AgentID: sp.AgentID, WorktreeID: sp.WorktreeID, SpaceID: sp.SpaceID, Title: title, Source: sp.Source, Program: sp.Program, RemEnv: sp.RemEnv, Percent: part})
			s.agentUsed(account, lim, sp.AgentID, part, had, now)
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

const (
	explainedTimes = 2
	explainedStep  = 1
)

func (s *State) explainedGrowth(account ID, limitKey string, weight, growth float64, between bool) float64 {
	if rate, ok := s.UsageRate(account, limitKey); ok {
		return min(growth, explainedTimes*weight/rate+explainedStep)
	}
	if between {
		return growth
	}
	return 0
}

const meterDropMin = 3.0

func meterReading(meter, reading []UsageLimit, now time.Time, own, lowers bool) []UsageLimit {
	out := make([]UsageLimit, 0, len(meter)+len(reading))
	for _, r := range reading {
		m, had := limitOf(meter, r.Key())
		switch {
		case !had:
		case sameCycle(m.ResetsAt, r.ResetsAt) && lowers && m.Percent-r.Percent >= meterDropMin:
			r.ResetsAt = m.ResetsAt
		case sameCycle(m.ResetsAt, r.ResetsAt):
			r.ResetsAt, r.Percent = m.ResetsAt, max(m.Percent, r.Percent)
		case own && r.ResetsAt.After(now):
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
	for id, m := range s.AccountUsage {
		s.Usage.fitShares(id, m.Limits)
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
		if x.Account() == sh.Account() && x.Limit == sh.Limit && x.AgentID == sh.AgentID && x.Source == sh.Source && x.Program == sh.Program && x.RemEnv == sh.RemEnv && sameCycle(x.ResetsAt, sh.ResetsAt) {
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

func (sp UsageSpend) waitsOn(account ID, lim UsageLimit) bool {
	if sp.AccountID != account {
		return false
	}
	if sp.Limit == "" {
		return lim.DrawnOnBy(sp.Model)
	}
	return sp.Limit == lim.Key()
}

func (s *State) spendOf(account ID, ag *Agent, weight float64) UsageSpend {
	if ag == nil {
		return UsageSpend{AccountID: account, Source: UsageSourceBento, Weight: weight}
	}
	sp := UsageSpend{AccountID: account, AgentID: ag.ID, WorktreeID: ag.WorktreeID, SpaceID: ag.SpaceID, Title: s.agentTitle(ag), Weight: weight}
	if _, wt := s.worktree(ag.WorktreeID); wt != nil {
		sp.RemEnv = wt.RemEnv
	}
	return sp
}

func (u *Usage) addSpend(s *State, add UsageSpend, model string) {
	limits := s.AccountMeter(add.AccountID).Limits
	if len(limits) == 0 {
		if acc, ok := s.Account(add.AccountID); ok && acc.Kind != AccountPlan {
			return
		}
		add.Model = model
		u.addSpendTo(add)
		return
	}
	for _, l := range limits {
		if l.DrawnOnBy(model) {
			on := add
			on.Limit = l.Key()
			u.addSpendTo(on)
		}
	}
}

func (u *Usage) addSpendTo(add UsageSpend) {
	for i := range u.Pending {
		sp := &u.Pending[i]
		if sp.AccountID == add.AccountID && sp.Limit == add.Limit && sp.Model == add.Model && sp.AgentID == add.AgentID && sp.Source == add.Source && sp.Program == add.Program && sp.RemEnv == add.RemEnv {
			sp.Weight += add.Weight
			sp.Title = add.Title
			return
		}
	}
	u.Pending = append(u.Pending, add)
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

func (s *State) RemEnvTermTitles(remEnv ID, terms []string) (named []string, others int) {
	for _, term := range terms {
		title := ""
		for _, ag := range s.Agents {
			p := s.pane(ag.PaneID)
			if p == nil || p.RemEnvTerm != term {
				continue
			}
			if _, wt := s.worktree(ag.WorktreeID); wt != nil && wt.RemEnv == remEnv {
				title = s.agentTitle(&ag)
				break
			}
		}
		if title == "" {
			others++
			continue
		}
		named = append(named, title)
	}
	return named, others
}

func (s *State) RemEnvTermsWorking(remEnv ID, terms []string) []string {
	var out []string
	for _, term := range terms {
		for _, ag := range s.Agents {
			p := s.pane(ag.PaneID)
			if p == nil || p.RemEnvTerm != term {
				continue
			}
			if _, wt := s.worktree(ag.WorktreeID); wt == nil || wt.RemEnv != remEnv {
				continue
			}
			if s.AgentStatus(&ag) == Working {
				out = append(out, term)
			}
			break
		}
	}
	return out
}

func (s *State) agentTitle(ag *Agent) string {
	if _, _, t := s.tab(ag.TabID); t != nil && t.Title != "" && strings.Trim(t.Title, "0123456789") != "" {
		return t.Title
	}
	return ag.Name
}

func (u UsageSnapshot) Stale(now time.Time) bool {
	return !u.At.IsZero() && now.Sub(u.At) > UsageStaleAfter
}

func CurrentLimits(limits []UsageLimit, now time.Time) []UsageLimit {
	out := make([]UsageLimit, 0, len(limits))
	for _, l := range limits {
		if l.ResetsAt.IsZero() || now.Before(l.ResetsAt) {
			out = append(out, l)
		}
	}
	return out
}

func (u UsageSnapshot) Visible(p UsagePrefs, now time.Time) []UsageLimit {
	var out []UsageLimit
	var weekly *UsageLimit
	for _, l := range CurrentLimits(u.Limits, now) {
		if l.Overage() {
			continue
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

func (u UsageSnapshot) TightestWeekly() (UsageLimit, bool) {
	return tightestWeekly(u.Limits)
}

func tightestWeekly(limits []UsageLimit) (UsageLimit, bool) {
	var best UsageLimit
	found := false
	for _, l := range limits {
		if l.Kind == "session" || l.Overage() {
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
	sum, _ := u.shareOf(account, lim, by, id, false)
	return sum
}

func (u Usage) shareOf(account ID, lim UsageLimit, by UsageBy, id ID, here bool) (float64, []ID) {
	key := lim.Key()
	var sum float64
	var remEnvs []ID
	for _, sh := range u.Shares {
		if sh.Limit != key || !sh.of(by, id) || sh.Account() != account || !sameCycle(sh.ResetsAt, lim.ResetsAt) {
			continue
		}
		if sh.RemEnv != "" {
			if here {
				continue
			}
			if !slices.Contains(remEnvs, sh.RemEnv) {
				remEnvs = append(remEnvs, sh.RemEnv)
			}
		}
		sum += sh.Percent
	}
	return sum, remEnvs
}

type AccountShare struct {
	AccountID ID
	Limit     UsageLimit
	Percent   float64
	RemEnvs   []ID
}

func (s *State) WeeklyShare(by UsageBy, id ID, now time.Time) AccountShare {
	return s.weeklyShare(by, id, now, false)
}

func (s *State) WeeklyShareHere(by UsageBy, id ID, now time.Time) AccountShare {
	return s.weeklyShare(by, id, now, true)
}

func (s *State) weeklyShare(by UsageBy, id ID, now time.Time, here bool) AccountShare {
	var best AccountShare
	for acct, m := range s.AccountUsage {
		sh := s.weeklyShareOn(acct, m.Limits, by, id, now, here)
		if sh.Percent > best.Percent || (sh.Percent == best.Percent && sh.Percent > 0 && acct < best.AccountID) {
			best = sh
		}
	}
	return best
}

func (s *State) weeklyShareOn(account ID, limits []UsageLimit, by UsageBy, id ID, now time.Time, here bool) AccountShare {
	lim, ok := tightestWeekly(limits)
	if !ok || (!lim.ResetsAt.IsZero() && !now.Before(lim.ResetsAt)) {
		return AccountShare{}
	}
	p, remEnvs := s.Usage.shareOf(account, lim, by, id, here)
	return AccountShare{AccountID: account, Limit: lim, Percent: p, RemEnvs: remEnvs}
}

func (s *State) WeeklyShares(by UsageBy, id ID, now time.Time) []AccountShare {
	var out []AccountShare
	add := func(account ID, limits []UsageLimit) {
		for _, l := range limits {
			if l.Kind == "session" || (!l.ResetsAt.IsZero() && !now.Before(l.ResetsAt)) {
				continue
			}
			if p, remEnvs := s.Usage.shareOf(account, l, by, id, false); p > 0 {
				out = append(out, AccountShare{AccountID: account, Limit: l, Percent: p, RemEnvs: remEnvs})
			}
		}
	}
	for acct, m := range s.AccountUsage {
		add(acct, m.Limits)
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
			if i := slices.IndexFunc(out, func(x UsageShare) bool {
				return sh.AgentID != "" && x.AgentID == sh.AgentID && x.WorktreeID == sh.WorktreeID
			}); i >= 0 {
				out[i].Percent += sh.Percent
				out[i].RemEnv = cmp.Or(out[i].RemEnv, sh.RemEnv)
				continue
			}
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

func (SetUsagePrefs) isCommand() {}
func (RefreshUsage) isCommand()  {}

func (UsageChanged) isEvent()          {}
func (UsageRefreshRequested) isEvent() {}
func (UsageAlert) isEvent()            {}
