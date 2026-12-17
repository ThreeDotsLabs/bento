package core

import (
	"cmp"
	"strings"
	"time"
	"unicode"
)

type Tokens struct {
	Input      int64 `json:"input,omitempty"`
	Output     int64 `json:"output,omitempty"`
	CacheRead  int64 `json:"cacheRead,omitempty"`
	CacheWrite int64 `json:"cacheWrite,omitempty"`
}

func (t Tokens) Add(o Tokens) Tokens {
	return Tokens{Input: t.Input + o.Input, Output: t.Output + o.Output, CacheRead: t.CacheRead + o.CacheRead, CacheWrite: t.CacheWrite + o.CacheWrite}
}

const (
	weightInput      = 1.0
	weightOutput     = 5.0
	weightCacheWrite = 1.25
	weightCacheRead  = 0.1
)

var modelFactors = []struct {
	family string
	factor float64
}{
	{"opus", 1},
	{"fable", 1},
	{"sonnet", 0.6},
	{"haiku", 0.2},
	{"nano", 0.04},
	{"mini", 0.2},
}

func TokenWeight(model string, t Tokens) float64 {
	sum := weightInput*float64(t.Input) + weightOutput*float64(t.Output) +
		weightCacheWrite*float64(t.CacheWrite) + weightCacheRead*float64(t.CacheRead)
	return sum * modelFactor(model)
}

func modelFactor(model string) float64 {
	words := nameWords(model)
	for _, f := range modelFactors {
		if strings.Contains(words, "-"+f.family+"-") {
			return f.factor
		}
	}
	return 1
}

func (l UsageLimit) DrawnOnBy(model string) bool {
	name := l.ScopeName()
	if name == "" {
		return true
	}
	scope := nameWords(name)
	return scope != "-" && strings.Contains(nameWords(model), scope)
}

func nameWords(name string) string {
	var b strings.Builder
	b.WriteByte('-')
	inWord := false
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			inWord = true
		case inWord:
			b.WriteByte('-')
			inWord = false
		}
	}
	if inWord {
		b.WriteByte('-')
	}
	return b.String()
}

type CountAgentTokens struct {
	PaneID    ID
	AccountID ID
	Model     string
	Tokens    Tokens
	Unread    int
	Billed    bool
	At        time.Time
}

func (CountAgentTokens) isCommand() {}

func (a *applier) applyUsageTokens(cmd Command) error {
	c, ok := cmd.(CountAgentTokens)
	if !ok {
		return ErrUnknownCommand
	}
	if _, ok := a.s.Account(c.AccountID); !ok {
		return nil
	}
	var ag *Agent
	if c.PaneID != "" {
		ag = a.s.agentByPane(c.PaneID)
	}
	if c.Unread > 0 && ag != nil {
		a.s.noteUncounted(ag, c.AccountID, c.Unread)
	}
	if c.Billed && ag != nil {
		ag.BilledOn = c.AccountID
	}
	weight := TokenWeight(c.Model, c.Tokens)
	if weight <= 0 {
		if c.Unread > 0 && ag != nil {
			a.emit(AccountUsageChanged{AccountID: c.AccountID})
		}
		return nil
	}
	if ag != nil {
		ag.notePace(weight, cmp.Or(c.At, a.now))
	}
	spend := a.s.spendOf(c.AccountID, ag, weight)
	a.s.Usage.addSpend(a.s, spend, c.Model)
	a.recordUsageTokens(spend, c.Model, c.Tokens, c.At)
	a.emit(AccountUsageChanged{AccountID: c.AccountID})
	a.judgeUsage(c.At)
	return nil
}

type UsageRate struct {
	PerPercent float64   `json:"perPercent"`
	At         time.Time `json:"at"`
	SpanWeight float64   `json:"spanWeight,omitempty"`
	SpanGrowth float64   `json:"spanGrowth,omitempty"`
}

const usageRateAlpha = 0.3

func rateKey(account ID, limit string) string { return string(account) + "|" + limit }

const usageRateFloor = 10_000

const rateSpanMin = 5

func (u *Usage) learnRate(account ID, limit string, weight, growth float64, now time.Time) {
	if growth < 1 || weight <= 0 {
		return
	}
	key := rateKey(account, limit)
	r := u.Rates[key]
	r.SpanWeight += weight
	r.SpanGrowth += growth
	if r.SpanGrowth >= rateSpanMin {
		rate := r.SpanWeight / r.SpanGrowth
		if r.PerPercent > 0 {
			rate = (1-usageRateAlpha)*r.PerPercent + usageRateAlpha*rate
		}
		r = UsageRate{PerPercent: rate, At: now}
	}
	if u.Rates == nil {
		u.Rates = map[string]UsageRate{}
	}
	u.Rates[key] = r
}

const ratesBySpan = "span"

func (s *State) relearnRates() {
	if s.Usage.RatesLearnt == ratesBySpan {
		return
	}
	s.Usage.Rates = nil
	s.Usage.RatesLearnt = ratesBySpan
}

func (s *State) UsageRate(account ID, limitKey string) (float64, bool) {
	r, ok := s.Usage.Rates[rateKey(account, limitKey)]
	if !ok || r.PerPercent < usageRateFloor {
		return 0, false
	}
	return r.PerPercent, true
}

const usageWeighingTokens = "tokens"

func (s *State) weighByTokens() {
	if s.Usage.Weighing == usageWeighingTokens {
		return
	}
	s.Usage.Pending = nil
	s.Usage.Weighing = usageWeighingTokens
}
