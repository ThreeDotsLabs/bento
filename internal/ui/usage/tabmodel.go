package usage

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type TabRange int

const (
	RangeThisWeek TabRange = iota
	RangeLastWeek
	RangeFourWeeks
)

var rangeNames = []string{"This week", "Last week", "4 weeks"}

type ink int

const (
	inkText ink = iota
	inkDim
	inkFaint
	inkAmber
	inkRed
)

type tabModel struct {
	key modelKey

	Accounts  []tileModel
	Picked    int
	Windows   []windowModel
	Week      core.UsageLimit
	WeekWords string
	Weeks     []weekChoice
	Ran       int
	Lead      string
	LeadInk   ink

	Chart    chartModel
	Tree     []treeRow
	PartHead string

	PastFrom   time.Time
	RecordFrom time.Time
	Missing    core.UsageRecordMissing
	MissingOK  bool
	NoWeek     bool
	MissingWhy string
}

type modelKey struct {
	rev    uint64
	picked core.ID
	week   string
	rng    TabRange
	hour   time.Time
	folds  int
}

type weekChoice struct {
	Key, Name string
}

func weekChoiceName(l core.UsageLimit) string {
	if scope := l.ScopeName(); scope != "" {
		return scope
	}
	return "All models"
}

func limitWords(l core.UsageLimit) string {
	if scope := l.ScopeName(); scope != "" {
		return scope + " limit"
	}
	return "limit over all models"
}

type tileModel struct {
	ID          core.ID
	Name        string
	Plan        string
	PerToken    bool
	Codex       bool
	Big, Unit   string
	Outside     string
	Foot        string
	FootInk     ink
	At          time.Time
	Age         string
	Spent, Body string
}

type windowModel struct {
	Name       string
	Percent    float64
	ResetSince bool
	Reset      string
	Forecast   string
	Ink        ink
}

type chartModel struct {
	Start, End  time.Time
	Now         time.Time
	Used        float64
	Series      []seriesInfo
	Weeks       []chartWeek
	Ticks       []chartTick
	HasForecast bool
	Forecast    core.Forecast
	ResetsAt    time.Time
	Note        string
	NoteInk     ink
	RecordFrom  time.Time
	RecordWord  string
}

type seriesInfo struct {
	Key    string
	Name   string
	Colour int
}

const (
	otherWords   = "other (chats, outside the app)"
	beforeWords  = "Before bento kept a record"
	outsideBand  = "outside bento"
	itselfLegend = core.UsageItselfWords
)

const (
	colourOther  = -1
	colourMore   = -2
	colourBefore = -3
	colourItself = -4
)

type chartWeek struct {
	Start, End time.Time
	Points     []chartPoint
}

type chartPoint struct {
	At    time.Time
	Parts []float64
}

type chartTick struct {
	At    time.Time
	Label string
	Line  bool
}

type rowKind int

const (
	rowSpace rowKind = iota
	rowWorktree
	rowAgent
	rowOther
	rowItself
	rowOutside
	rowSource
)

type treeRow struct {
	Kind                          rowKind
	ID                            string
	Fold                          string
	Label                         string
	Note                          string
	Sub, Tip, TipID               string
	Depth                         int
	Folded                        bool
	Foldable                      bool
	AgentID                       core.ID
	Owner                         core.ID
	Status                        core.Status
	Colour                        int
	Part                          float64
	Hour                          float64
	Today                         float64
	Lately                        bool
	Budget                        string
	BudgetInk                     ink
	PartCell, HourCell, TodayCell treeCell
	BudgetID, BudgetTipID         string
}

type treeCell struct {
	Text, ID, TipID, Tip string
}

func cellOf(r treeRow, col string, v float64, of string, shown bool) treeCell {
	if !shown {
		return treeCell{Text: "·"}
	}
	c := treeCell{Text: core.UsedPercent(v), ID: "usage-cell:" + col + ":" + r.ID}
	c.TipID = "tooltip:" + c.ID
	c.Tip = r.Label + ": " + c.Text + " " + of
	return c
}

func cellsOf(rows []treeRow, of string) {
	for i := range rows {
		r := &rows[i]
		r.PartCell = cellOf(*r, "part", r.Part, of, true)
		r.HourCell = cellOf(*r, "hour", r.Hour, of+", in the last hour", r.Lately && r.Hour >= 0.1)
		r.TodayCell = cellOf(*r, "today", r.Today, of+", today", r.Lately && r.Today >= 0.1)
		r.BudgetID = r.ID + ":budget"
		r.BudgetTipID = "tooltip:" + r.BudgetID
	}
}

const usageWeekLength = 7 * 24 * time.Hour

func tabAccounts(s *core.State) []core.Account {
	var all []core.Account
	for _, kind := range []core.AgentKind{core.AgentClaude, core.AgentCodex} {
		all = append(all, s.MacAccounts(kind)...)
	}
	for i := range s.Spaces {
		all = append(all, s.Spaces[i].Accounts...)
	}
	if s.OpencodeGoInUse() || !s.AccountMeter(core.OpencodeOwnSignIn).At.IsZero() {
		all = append(all, core.OpencodeGoAccount())
	}
	var out []core.Account
	seen := map[core.ID]bool{}
	for _, a := range all {
		if seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		m := s.AccountMeter(a.ID)
		plan := a.SignsInItself() && (a.ID != core.TerminalAccountID(core.AgentClaude) || s.SignedIn(a.ID, core.SignInThisMac))
		goAccount := a.ID == core.OpencodeOwnSignIn
		if goAccount || plan || len(m.Limits) > 0 || m.Spent > 0 || len(s.AgentsOn(a.ID)) > 0 {
			out = append(out, a)
		}
	}
	return out
}

func perToken(a core.Account, m core.AccountMeter) bool {
	if a.Kind != core.AccountPlan {
		return true
	}
	_, ok := core.TightestWeek(m.Limits)
	return !ok && m.Spent > 0
}

func buildTabModel(s *core.State, key modelKey, folded map[string]bool, now time.Time) tabModel {
	m := tabModel{key: key, Picked: -1}
	m.Missing, m.MissingOK = s.UsageRecordMissing()
	m.MissingWhy = missingReason(m.Missing)
	accts := tabAccounts(s)
	for i, a := range accts {
		m.Accounts = append(m.Accounts, tileOf(s, a, sharedName(accts, a), now))
		if a.ID == key.picked {
			m.Picked = i
		}
	}
	if m.Picked < 0 {
		for i, t := range m.Accounts {
			if !t.PerToken {
				m.Picked = i
				break
			}
		}
		if m.Picked < 0 && len(m.Accounts) > 0 {
			m.Picked = 0
		}
	}
	m.NoWeek = len(m.Accounts) > 0 && !slices.ContainsFunc(m.Accounts, func(t tileModel) bool { return !t.PerToken })
	if m.Picked < 0 {
		return m
	}
	if m.Accounts[m.Picked].PerToken {
		m.Lead, m.LeadInk = m.Accounts[m.Picked].Spent, inkDim
		return m
	}
	acc := accts[m.Picked]
	meter := s.AccountMeter(acc.ID)
	week, ok := core.TightestWeek(meter.Limits)
	if !ok {
		t := m.Accounts[m.Picked]
		m.Lead, m.LeadInk = sentence(strings.TrimSpace(t.Foot)), inkDim
		return m
	}
	for _, l := range meter.Limits {
		if !l.Weekly() {
			continue
		}
		m.Weeks = append(m.Weeks, weekChoice{Key: l.Key(), Name: weekChoiceName(l)})
		if l.Key() == key.week {
			week = l
		}
	}
	m.Week, m.WeekWords = week, limitWords(week)
	end := week.ResetsAt
	thisStart := end.Add(-usageWeekLength)
	splits := map[time.Time]core.UsageSplit{}
	splitOf := func(cycleEnd time.Time) core.UsageSplit {
		if sp, ok := splits[cycleEnd]; ok {
			return sp
		}
		sp := core.SplitUsageWeek(s.UsageHours(acc.ID, cycleEnd.Add(-usageWeekLength), cycleEnd), week.Key(), cycleEnd)
		splits[cycleEnd] = sp
		return sp
	}
	this := splitOf(end)
	if words, in := forecastOf(s, acc.ID, week, this, now); in == inkRed {
		m.Accounts[m.Picked].Foot = upperFirst(strings.SplitN(words, ", ", 2)[0])
	}
	if tightest, ok := core.TightestWeek(meter.Limits); ok {
		m.Lead, m.LeadInk = leadOf(s, acc.ID, tightest, splitOf(tightest.ResetsAt), now)
	}
	for _, l := range meter.Limits {
		m.Windows = append(m.Windows, windowOf(s, acc.ID, l, this, now))
	}
	if starts, any := s.UsageRecordStarts(); !any || !starts.Before(thisStart) {
		m.PastFrom = end
	}

	var cycles []time.Time
	switch key.rng {
	case RangeLastWeek:
		cycles = []time.Time{thisStart}
	case RangeFourWeeks:
		cycles = []time.Time{end.Add(-3 * usageWeekLength), end.Add(-2 * usageWeekLength), thisStart, end}
	default:
		cycles = []time.Time{end}
	}
	m.Chart = chartOf(s, acc.ID, week, cycles, splitOf, key.rng == RangeThisWeek || key.rng == RangeFourWeeks, now)
	if key.rng == RangeThisWeek && this.Before > 0 {
		m.RecordFrom = this.First
	}
	of := "of this week's " + m.WeekWords
	switch key.rng {
	case RangeLastWeek:
		of = "of last week's " + m.WeekWords
	case RangeFourWeeks:
		of = "of a week's " + m.WeekWords + ", over 4 weeks"
	}
	m.PartHead = "Part " + of
	if key.rng == RangeThisWeek {
		m.Tree, m.Ran = thisWeekTree(s, acc, week, this, folded, now)
	} else {
		var parts []core.UsageSplit
		for _, c := range cycles {
			parts = append(parts, splitOf(c))
		}
		m.Tree, m.Ran = pastTree(s, acc, parts, folded, now)
	}
	cellsOf(m.Tree, of)
	return m
}

func missingReason(m core.UsageRecordMissing) string {
	why := m.Why
	if i := strings.LastIndex(why, m.Path); m.Path != "" && i >= 0 {
		why = why[i+len(m.Path):]
	}
	return strings.TrimSpace(strings.TrimLeft(why, ": "))
}

func weekName(l core.UsageLimit) string {
	if scope := l.ScopeName(); scope != "" {
		return scope
	}
	return "the week"
}

func sentence(words string) string {
	if words == "" || strings.HasSuffix(words, ".") {
		return upperFirst(words)
	}
	return upperFirst(words) + "."
}

func leadOf(s *core.State, account core.ID, l core.UsageLimit, this core.UsageSplit, now time.Time) (string, ink) {
	l = LiveLimit(l, now)
	name := weekName(l)
	resets := "It resets " + core.UsageClock(l.ResetsAt, now) + "."
	if l.Percent >= 100 {
		words := name + " is full"
		if since, ok := fullSince(this); ok {
			words += " since " + core.UsageClock(since, now)
		}
		return upperFirst(words) + ". " + resets, inkRed
	}
	of := "the week"
	if scope := l.ScopeName(); scope != "" {
		of = "the " + scope + " week"
	}
	used := core.UsedPercent(l.Percent) + " of " + of + " is used."
	if _, missing := s.UsageRecordMissing(); missing {
		return used + " " + resets, inkDim
	}
	f, _ := s.UsageForecast(account, l.Key())
	switch f.Kind {
	case core.ForecastLikely:
		return fmt.Sprintf("%s is likely full on %s, %s before it resets.", upperFirst(name), dayPartWords(f.FullAt, now), span(l.ResetsAt.Sub(f.FullAt))), inkAmber
	case core.ForecastEnough:
		return fmt.Sprintf("%s likely lasts: about %.0f%% used when it resets %s.", upperFirst(name), min(math.Round(f.AtReset), 99), core.UsageClock(l.ResetsAt, now)), inkDim
	}
	return used + " It's too early to say whether it lasts.", inkDim
}

func span(d time.Duration) string {
	if h := int(math.Round(d.Hours())); h < 36 {
		return kit.Plural(max(h, 1), "hour", "hours")
	}
	return kit.Plural(int(math.Round(d.Hours()/24)), "day", "days")
}

func sharedName(all []core.Account, a core.Account) bool {
	return slices.ContainsFunc(all, func(o core.Account) bool { return o.ID != a.ID && o.Name == a.Name })
}

func tileOf(s *core.State, a core.Account, shared bool, now time.Time) tileModel {
	m := s.AccountMeter(a.ID)
	t := tileModel{ID: a.ID, Name: a.Name, Plan: s.PlanName(a.ID), At: m.At, Codex: a.Agent.Name() == core.AgentCodex.Name()}
	t.Age = tileAge(s, a.ID, m.At, now)
	if t.Plan == "" {
		t.Plan = accountKindWord(a)
	}
	switch {
	case shared:
		t.Name += ", " + s.AgentTypeName(a.Agent)
	case a.Agent.Name() != core.AgentClaude.Name():
		t.Plan = s.AgentTypeName(a.Agent) + ", " + t.Plan
	}
	if perToken(a, m) {
		t.PerToken = true
		t.Big, t.Unit = fmt.Sprintf("$%.0f", m.Spent), "since "+m.SpentFrom.In(now.Location()).Format("2 Jan")
		if m.SpentFrom.IsZero() {
			t.Unit = "this month"
		}
		t.Foot, t.FootInk = "Billed per token: "+core.BudgetWhyPerToken, inkDim
		t.Spent = t.Big + " spent " + t.Unit + "."
		parts := []string{"There is " + core.BudgetWhyPerToken + ", so nothing to chart, forecast or budget."}
		for _, words := range []string{DayWords(s, m.Today.On(now)), m.TokenWords()} {
			if words != "" {
				parts = append(parts, words+".")
			}
		}
		t.Body = strings.Join(parts, " ")
		return t
	}
	live := make([]core.UsageLimit, 0, len(m.Limits))
	for _, l := range m.Limits {
		live = append(live, LiveLimit(l, now))
	}
	week, ok := core.TightestWeek(live)
	if !ok && len(live) > 0 {
		l := live[0]
		t.Big, t.Unit, t.Foot, t.FootInk = fmt.Sprintf("%d%%", int(l.Percent)), "of "+l.Name(), "No week read yet", inkDim
		return t
	}
	if !ok {
		t.Big, t.Unit, t.Foot, t.FootInk = "—", "not read yet", "Updates when an agent responds", inkDim
		if a.SignsInItself() {
			t.Unit, t.Foot = "", s.NoReadingWords(a)
		}
		return t
	}
	t.Big = fmt.Sprintf("%d%%", int(week.Percent))
	t.Unit = "of the week"
	if scope := week.ScopeName(); scope != "" {
		t.Unit = "of the " + scope + " week"
	}
	t.Outside = outsideWords(s, a.ID, week, now)
	words, in := forecastOf(s, a.ID, week, core.UsageSplit{}, now)
	if i := strings.IndexAny(words, ",("); i >= 0 {
		words = strings.TrimSpace(words[:i])
	}
	t.Foot, t.FootInk = upperFirst(words), in
	return t
}

func outsideWords(s *core.State, account core.ID, week core.UsageLimit, now time.Time) string {
	end := week.ResetsAt
	this := core.SplitUsageWeek(s.UsageHours(account, end.Add(-usageWeekLength), end), week.Key(), end)
	words := core.UsedPercent(s.UsageFrom(account, week, this, now).Outside)
	if words == "0%" {
		return ""
	}
	return words + " outside bento"
}

func accountKindWord(a core.Account) string {
	switch a.Kind {
	case core.AccountAPIKey:
		return "API key"
	case core.AccountGateway:
		return "gateway"
	}
	return "plan"
}

func tileAge(s *core.State, account core.ID, at, now time.Time) string {
	var parts []string
	if !at.IsZero() {
		parts = append(parts, core.ReadingAge(at, now))
	}
	if s.AskingLimits(account) {
		parts = append(parts, "asking…")
	}
	return strings.Join(parts, ", ")
}

func windowOf(s *core.State, account core.ID, l core.UsageLimit, this core.UsageSplit, now time.Time) windowModel {
	w := windowModel{Name: l.Name(), Percent: l.Percent}
	if !l.ResetsAt.IsZero() {
		w.Reset = "resets " + core.UsageClock(l.ResetsAt, now)
	}
	if !l.ResetsAt.IsZero() && !now.Before(l.ResetsAt) {
		w.Percent, w.ResetSince, w.Reset = 0, true, "reset since"
		return w
	}
	if !l.Weekly() {
		return w
	}
	words, in := forecastOf(s, account, l, this, now)
	w.Forecast, w.Ink = upperFirst(words), in
	return w
}

func forecastOf(s *core.State, account core.ID, l core.UsageLimit, this core.UsageSplit, now time.Time) (string, ink) {
	if l.Percent >= 100 {
		words := "full"
		if since, ok := fullSince(this); ok {
			words += " since " + core.UsageClock(since, now)
		}
		return words, inkRed
	}
	if _, missing := s.UsageRecordMissing(); missing {
		return "", inkDim
	}
	f, ok := s.UsageForecast(account, l.Key())
	if !ok {
		return "too early to say", inkDim
	}
	words := strings.ReplaceAll(core.ForecastWords(f, l.ResetsAt, now.Location()), " · ", ", ")
	if f.Kind == core.ForecastLikely {
		return words, inkAmber
	}
	return words, inkDim
}

func fullSince(sp core.UsageSplit) (time.Time, bool) {
	for i, h := range sp.Hours {
		if h.Reading >= 100 {
			return h.Hour, i > 0
		}
	}
	return time.Time{}, false
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func seriesKeys(s *core.State) map[core.ID]int {
	out := make(map[core.ID]int, len(s.Spaces))
	for i := range s.Spaces {
		out[s.Spaces[i].ID] = i
	}
	return out
}

const seriesColours = 5

func seriesOfPart(p core.UsageSplitPart, index map[core.ID]int) (string, int) {
	switch {
	case p.Itself():
		return "itself", colourItself
	case p.Other() || p.Space == "":
		return "other", colourOther
	}
	if i, ok := index[p.Space]; ok && i < seriesColours {
		return string(p.Space), i
	}
	return "more", colourMore
}

func chartOf(s *core.State, account core.ID, week core.UsageLimit, cycles []time.Time, splitOf func(time.Time) core.UsageSplit, live bool, now time.Time) chartModel {
	c := chartModel{Start: cycles[0].Add(-usageWeekLength), End: cycles[len(cycles)-1]}
	index := seriesKeys(s)
	order := map[string]int{}
	var series []seriesInfo
	add := func(key, name string, colour int) int {
		if i, ok := order[key]; ok {
			return i
		}
		order[key] = len(series)
		series = append(series, seriesInfo{Key: key, Name: name, Colour: colour})
		return len(series) - 1
	}
	type hourParts struct {
		at    time.Time
		parts map[int]float64
	}
	var weeks [][]hourParts
	outside := 0.0
	remEnvsOf := map[int][]core.ID{}
	for _, end := range cycles {
		sp := splitOf(end)
		var hours []hourParts
		for i, h := range sp.Hours {
			hp := hourParts{at: h.Hour.Add(time.Hour), parts: map[int]float64{}}
			if i == 0 && sp.Before > 0 {
				hp.parts[add("before", beforeWords, colourBefore)] += sp.Before
			}
			for _, p := range h.Parts {
				key, colour := seriesOfPart(p, index)
				name := otherWords
				switch colour {
				case colourMore:
					name = "other spaces"
				case colourItself:
					name = itselfLegend
				case colourOther:
					if p.Outside() {
						outside += p.Percent
					}
				default:
					name = s.Spaces[colour].Name
				}
				k := add(key, name, colour)
				hp.parts[k] += p.Percent
				if h := worktreeRemEnv(s, p.Worktree); h != "" && p.Percent > 0 && !slices.Contains(remEnvsOf[k], h) {
					remEnvsOf[k] = append(remEnvsOf[k], h)
				}
			}
			if hp.at.After(end) {
				hp.at = end
			}
			if live && end.Equal(cycles[len(cycles)-1]) && hp.at.After(now) {
				hp.at = now
			}
			hours = append(hours, hp)
		}
		weeks = append(weeks, hours)
	}
	if i, ok := order["other"]; ok && outside >= fromSeen {
		series[i].Name = outsideBand
	}
	totals := make([]float64, len(series))
	for _, hours := range weeks {
		for _, hp := range hours {
			for k, v := range hp.parts {
				totals[k] += v
			}
		}
	}
	var kept []seriesInfo
	for i, si := range series {
		if totals[i] >= fromSeen {
			if mark := RemEnvsSumWords(s, remEnvsOf[i]); mark != "" {
				si.Name += ", " + mark
			}
			kept = append(kept, si)
		}
	}
	rank := func(si seriesInfo) int {
		switch si.Colour {
		case colourBefore:
			return -1
		case colourMore:
			return 100
		case colourItself:
			return 101
		case colourOther:
			return 102
		}
		return si.Colour
	}
	sorted := kept
	slices.SortStableFunc(sorted, func(a, b seriesInfo) int { return rank(a) - rank(b) })
	remap := make([]int, len(series))
	for i := range remap {
		remap[i] = -1
	}
	for i, si := range sorted {
		remap[order[si.Key]] = i
	}
	c.Series = sorted
	for wi, end := range cycles {
		cw := chartWeek{Start: end.Add(-usageWeekLength), End: end}
		sums := make([]float64, len(sorted))
		for _, hp := range weeks[wi] {
			for k, v := range hp.parts {
				if remap[k] >= 0 {
					sums[remap[k]] += v
				}
			}
			cw.Points = append(cw.Points, chartPoint{At: hp.at, Parts: slices.Clone(sums)})
		}
		c.Weeks = append(c.Weeks, cw)
	}
	c.Ticks = ticksOf(c.Start, c.End, len(cycles), now)
	last := cycles[len(cycles)-1]
	if live && now.Before(last) {
		c.Now, c.Used, c.ResetsAt = now, week.Percent, week.ResetsAt
		switch f, ok := s.UsageForecast(account, week.Key()); {
		case week.Percent >= 100:
			c.Note, c.NoteInk = "full", inkRed
			if since, ok := fullSince(splitOf(last)); ok {
				c.Note = "full since " + core.UsageClock(since, now)
			}
		case !ok || f.Kind == core.ForecastTooEarly:
			c.Note, c.NoteInk = "too early to say where it is heading", inkDim
		default:
			c.HasForecast, c.Forecast = true, f
		}
		if sp := splitOf(last); sp.Before > 0 && !sp.First.IsZero() {
			c.RecordFrom = sp.First
			c.RecordWord = "bento's record starts here, " + core.UsageClock(sp.First, now)
		}
	}
	return c
}

func ticksOf(start, end time.Time, weeks int, now time.Time) []chartTick {
	loc := now.Location()
	var out []chartTick
	if weeks > 1 {
		for at := start; at.Before(end); at = at.Add(usageWeekLength) {
			out = append(out, chartTick{At: at, Label: "week of " + at.In(loc).Format("2 Jan"), Line: !at.Equal(start)})
		}
		return out
	}
	out = append(out, chartTick{At: start, Label: start.In(loc).Format("Mon 15:04")})
	l := start.In(loc)
	day := time.Date(l.Year(), l.Month(), l.Day()+1, 0, 0, 0, 0, loc)
	for ; day.Before(end); day = day.AddDate(0, 0, 1) {
		label := day.Format("Mon")
		if end.Sub(day) < 12*time.Hour {
			label = ""
		}
		out = append(out, chartTick{At: day, Label: label, Line: true})
	}
	return out
}

type treeBuild struct {
	s      *core.State
	folded map[string]bool
	spaces map[core.ID]*treeSpace
}

type treeSpace struct {
	row       treeRow
	worktrees []*treeWorktree
}

type treeWorktree struct {
	row    treeRow
	agents []treeRow
}

func (b *treeBuild) space(id core.ID) *treeSpace {
	if sp, ok := b.spaces[id]; ok {
		return sp
	}
	row := treeRow{Kind: rowSpace, Owner: id, Colour: colourMore, Label: "a removed space", Note: "removed", Foldable: true}
	for i := range b.s.Spaces {
		if b.s.Spaces[i].ID == id {
			row.Label, row.Note = b.s.Spaces[i].Name, ""
			if i < seriesColours {
				row.Colour = i
			}
		}
	}
	row.ID, row.Fold = "usage-row:space:"+row.Label, "space:"+string(id)
	sp := &treeSpace{row: row}
	b.spaces[id] = sp
	return sp
}

func (b *treeBuild) worktree(spaceID, id core.ID) *treeWorktree {
	sp := b.space(spaceID)
	for _, wt := range sp.worktrees {
		if wt.row.Fold == "worktree:"+string(id) {
			return wt
		}
	}
	row := treeRow{Kind: rowWorktree, Owner: id, Depth: 1, Label: "a removed worktree", Note: "removed", Foldable: true, Colour: sp.row.Colour}
	for i := range b.s.Spaces {
		if b.s.Spaces[i].ID != spaceID {
			continue
		}
		for j := range b.s.Spaces[i].Worktrees {
			if wt := &b.s.Spaces[i].Worktrees[j]; wt.ID == id {
				row.Label, row.Note = wt.DisplayName(), ""
				if wt.RemEnv != "" {
					row.Sub = onRemEnvWords(b.s, wt.RemEnv)
				}
			}
		}
	}
	row.ID, row.Fold = "usage-row:worktree:"+sp.row.Label+"/"+row.Label, "worktree:"+string(id)
	wt := &treeWorktree{row: row}
	sp.worktrees = append(sp.worktrees, wt)
	return wt
}

func (b *treeBuild) rows(from []treeRow) (rows []treeRow, ran int) {
	order := map[core.ID]int{}
	for i := range b.s.Spaces {
		order[b.s.Spaces[i].ID] = i
		for j := range b.s.Spaces[i].Worktrees {
			order[b.s.Spaces[i].Worktrees[j].ID] = j
		}
	}
	rank := func(id core.ID) int {
		if i, ok := order[id]; ok {
			return i
		}
		return math.MaxInt32
	}
	var ids []core.ID
	for id := range b.spaces {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(x, y core.ID) int {
		if rank(x) != rank(y) {
			return rank(x) - rank(y)
		}
		return strings.Compare(string(x), string(y))
	})
	var out []treeRow
	for i, id := range ids {
		sp := b.spaces[id]
		slices.SortStableFunc(sp.worktrees, func(x, y *treeWorktree) int {
			return rank(core.ID(strings.TrimPrefix(x.row.Fold, "worktree:"))) - rank(core.ID(strings.TrimPrefix(y.row.Fold, "worktree:")))
		})
		var remEnvs []core.ID
		for _, wt := range sp.worktrees {
			if h := worktreeRemEnv(b.s, core.ID(strings.TrimPrefix(wt.row.Fold, "worktree:"))); h != "" && len(wt.agents) > 0 && !slices.Contains(remEnvs, h) {
				remEnvs = append(remEnvs, h)
			}
			for _, ag := range wt.agents {
				if ag.Part > 0 {
					ran++
				}
				wt.row.Part += ag.Part
				wt.row.Hour += ag.Hour
				wt.row.Today += ag.Today
			}
			wt.row.Lately = len(wt.agents) > 0 && wt.agents[0].Lately
			sp.row.Part += wt.row.Part
			sp.row.Hour += wt.row.Hour
			sp.row.Today += wt.row.Today
			sp.row.Lately = sp.row.Lately || wt.row.Lately
		}
		sp.row.Sub = RemEnvsSumWords(b.s, remEnvs)
		folded, set := b.folded[sp.row.Fold]
		sp.row.Folded = folded || !set && i > 0
		out = append(out, sp.row)
		if sp.row.Folded {
			continue
		}
		for _, wt := range sp.worktrees {
			wt.row.Folded = b.folded[wt.row.Fold]
			out = append(out, wt.row)
			if wt.row.Folded {
				continue
			}
			slices.SortStableFunc(wt.agents, func(x, y treeRow) int {
				switch {
				case x.Part > y.Part:
					return -1
				case x.Part < y.Part:
					return 1
				}
				return strings.Compare(x.Label, y.Label)
			})
			out = append(out, wt.agents...)
		}
	}
	return append(out, from...), ran
}

func thisWeekTree(s *core.State, acc core.Account, week core.UsageLimit, this core.UsageSplit, folded map[string]bool, now time.Time) ([]treeRow, int) {
	account := acc.ID
	b := &treeBuild{s: s, folded: folded, spaces: map[core.ID]*treeSpace{}}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	today := map[core.ID]float64{}
	for _, h := range this.Hours {
		if h.Hour.Before(midnight.UTC().Truncate(time.Hour)) {
			continue
		}
		for _, p := range h.Parts {
			if p.Agent != "" {
				today[p.Agent] += p.Percent
			}
		}
	}
	key := week.Key()
	cant, cantYes := s.UsageCantMeasure(account, now)
	live := map[core.ID]bool{}
	for _, ag := range s.AgentsOn(account) {
		live[ag.ID] = true
		row := treeRow{Kind: rowAgent, Depth: 2, AgentID: ag.ID, ID: "usage-row:agent:" + string(ag.ID), Label: s.AgentTitle(ag.ID), Lately: true}
		row.Status = s.AgentStatus(&ag)
		row.Part = s.AgentPartOn(account, week, ag.ID, now)
		row.Hour = s.AgentLatelyOn(account, key, ag.ID, time.Hour, now)
		row.Today = today[ag.ID] + s.AgentWaitingOn(account, key, ag.ID)
		row.Budget, row.BudgetInk = agentBudget(s, ag, cant, cantYes, now)
		if row.Part < 0.05 && row.Hour < 0.05 && row.Today < 0.05 && !ag.Hold.Holds() {
			continue
		}
		wt := b.worktree(ag.SpaceID, ag.WorktreeID)
		row.Colour = wt.row.Colour
		wt.agents = append(wt.agents, row)
	}
	closed := map[core.ID]int{}
	for _, sh := range s.Usage.SharesOf(account, week) {
		switch {
		case sh.AgentID == "":
		case live[sh.AgentID]:
		default:
			wt := b.worktree(sh.SpaceID, sh.WorktreeID)
			if i, ok := closed[sh.AgentID]; ok {
				wt.agents[i].Part += sh.Percent
				continue
			}
			title := sh.Title
			if title == "" {
				title = "an agent"
			}
			row := treeRow{Kind: rowAgent, Depth: 2, ID: "usage-row:agent:" + string(sh.AgentID), Label: title, Note: "closed", Part: sh.Percent, Today: today[sh.AgentID], Lately: true, Colour: wt.row.Colour, Budget: "closed", BudgetInk: inkFaint, Status: core.Idle}
			closed[sh.AgentID] = len(wt.agents)
			wt.agents = append(wt.agents, row)
		}
	}
	for _, sp := range b.spaces {
		sp.row.Budget, sp.row.BudgetInk = ownerBudget(s, core.BudgetOwner{Kind: core.BudgetOfSpace, ID: core.ID(strings.TrimPrefix(sp.row.Fold, "space:"))})
		for _, wt := range sp.worktrees {
			wt.row.Budget, wt.row.BudgetInk = ownerBudget(s, core.BudgetOwner{Kind: core.BudgetOfWorktree, ID: core.ID(strings.TrimPrefix(wt.row.Fold, "worktree:"))})
		}
	}
	from := s.UsageFrom(account, week, this, now)
	splits := []core.UsageSplit{this}
	hour, day := core.UsageFromSplits(splits, now.Add(-time.Hour)), core.UsageFromSplits(splits, midnight)
	waiting := s.UsageFromWaiting(account, key)
	rows, ran := b.rows(fromTreeRows(fromRows(from, fromWordsOf(s, acc, now)), folded,
		func(r fromRow) float64 { return partOf(hour, r) + partOf(waiting, r) },
		func(r fromRow) float64 { return partOf(day, r) + partOf(waiting, r) }))
	if this.Before > 0 {
		rows = append(rows, beforeRow(this.Before, true))
	}
	return rows, ran
}

func beforeRow(part float64, lately bool) treeRow {
	return treeRow{Kind: rowOther, ID: "usage-row:before", Label: beforeWords, Colour: colourBefore, Part: part, Lately: lately}
}

func agentBudget(s *core.State, ag core.Agent, cant time.Time, cantYes bool, now time.Time) (string, ink) {
	b, owner, ok := s.BudgetOf(ag.ID)
	words := "none"
	if ok {
		words = core.BudgetWords(b, owner)
	}
	switch {
	case ag.Hold.Holds():
		return holdBudget(s, &ag, words, ok)
	case !ok:
		return words, inkFaint
	case cantYes && !cant.IsZero():
		return words + " · can't measure since " + core.UsageClock(cant, now), inkAmber
	}
	return words, inkText
}

func holdBudget(s *core.State, ag *core.Agent, words string, budgeted bool) (string, ink) {
	h := ag.Hold
	line := s.HoldUnder(ag)
	if w := s.WaitingFor(ag); w.Kind == core.WaitHold {
		line = w.Detail
	}
	line = strings.TrimPrefix(line, core.WaitWord(core.WaitHold)+" · ")
	own := budgeted && h.Reasons[0].Kind == core.HoldBudget
	switch {
	case h.ByYou():
		return words + " · " + line, inkAmber
	case h.Asks() && own:
		return words + " · held", inkRed
	case h.Asks():
		return words + " · held: " + line, inkRed
	case own:
		return words + " · at its budget", inkText
	}
	return words + " · " + line, inkText
}

func ownerBudget(s *core.State, owner core.BudgetOwner) (string, ink) {
	b, ok := s.BudgetFor(owner)
	if !ok {
		return "", inkFaint
	}
	return "each agent " + b.Words(), inkDim
}

func pastTree(s *core.State, acc core.Account, splits []core.UsageSplit, folded map[string]bool, now time.Time) ([]treeRow, int) {
	b := &treeBuild{s: s, folded: folded, spaces: map[core.ID]*treeSpace{}}
	before := 0.0
	type agentKey struct{ agent, worktree, space core.ID }
	index := map[agentKey]int{}
	for _, sp := range splits {
		before += sp.Before
		for _, h := range sp.Hours {
			for _, p := range h.Parts {
				if p.Other() {
					continue
				}
				wt := b.worktree(p.Space, p.Worktree)
				k := agentKey{p.Agent, p.Worktree, p.Space}
				if i, ok := index[k]; ok {
					wt.agents[i].Part += p.Percent
					continue
				}
				row := treeRow{Kind: rowAgent, Depth: 2, AgentID: p.Agent, ID: "usage-row:agent:" + string(p.Agent), Label: p.Title, Part: p.Percent, Colour: wt.row.Colour, Status: core.Idle}
				if ag, ok := s.Agent(p.Agent); ok {
					row.Label, row.Status = s.AgentTitle(ag.ID), s.AgentStatus(&ag)
				} else {
					row.Note, row.AgentID = "closed", ""
				}
				if row.Label == "" {
					row.Label = "an agent"
				}
				index[k] = len(wt.agents)
				wt.agents = append(wt.agents, row)
			}
		}
	}
	from := core.UsageFromSplits(splits, time.Time{})
	rows, ran := b.rows(fromTreeRows(fromRows(from, fromWordsOf(s, acc, now)), folded, nil, nil))
	if before > 0 {
		rows = append(rows, beforeRow(before, false))
	}
	return rows, ran
}
