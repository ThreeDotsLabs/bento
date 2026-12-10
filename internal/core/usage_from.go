package core

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

type UsageSourcePart struct {
	Source  UsageSource
	Program AgentKind
	Percent float64
}

type UsageFrom struct {
	Itself  float64
	Outside float64
	Parts   []UsageSourcePart
	Legacy  float64
}

func (f UsageFrom) Part(src UsageSource) float64 {
	var sum float64
	for _, p := range f.Parts {
		if p.Source == src {
			sum += p.Percent
		}
	}
	return sum
}

type usageSourceKey struct {
	source  UsageSource
	program AgentKind
}

func (s *State) UsageFrom(account ID, lim UsageLimit, this UsageSplit, now time.Time) UsageFrom {
	by := map[usageSourceKey]float64{}
	if lim.running(now) {
		for _, sh := range s.Usage.Shares {
			if sh.AgentID == "" && sh.Account() == account && sh.Limit == lim.Key() && sameCycle(sh.ResetsAt, lim.ResetsAt) {
				by[usageSourceKey{sh.Source, sh.Program}] += sh.Percent
			}
		}
	}
	s.addWaiting(by, account, lim.Key())
	takeBefore(by, this)
	return usageFromOf(by)
}

func (s *State) UsageFromWaiting(account ID, limitKey string) UsageFrom {
	by := map[usageSourceKey]float64{}
	s.addWaiting(by, account, limitKey)
	return usageFromOf(by)
}

func (s *State) addWaiting(by map[usageSourceKey]float64, account ID, limitKey string) {
	rate, ok := s.UsageRate(account, limitKey)
	if !ok {
		return
	}
	for _, sp := range s.Usage.Pending {
		if sp.AgentID == "" && sp.AccountID == account && sp.Limit == limitKey {
			by[usageSourceKey{sp.Source, sp.Program}] += sp.Weight / rate
		}
	}
}

func takeBefore(by map[usageSourceKey]float64, this UsageSplit) {
	before := this.Before
	take := func(k usageSourceKey, most float64) {
		t := min(by[k], most, before)
		if t > 0 {
			by[k] -= t
			before -= t
		}
	}
	for _, src := range append([]UsageSource{"", UsageSourceElsewhere}, oldSurfaceSources...) {
		take(usageSourceKey{source: src}, before)
	}
}

func usageFromOf(by map[usageSourceKey]float64) UsageFrom {
	by = maps.Clone(by)
	for _, src := range oldSurfaceSources {
		k := usageSourceKey{source: src}
		by[usageSourceKey{source: UsageSourceElsewhere}] += by[k]
		delete(by, k)
	}
	var out UsageFrom
	var terminal []UsageSourcePart
	for k, p := range by {
		switch {
		case p <= 0:
		case k.source == "":
			out.Legacy += p
		case k.source == UsageSourceBento:
			out.Itself += p
		case k.source == UsageSourceTerminal:
			terminal = append(terminal, UsageSourcePart{Source: k.source, Program: k.program, Percent: p})
		}
	}
	slices.SortFunc(terminal, func(a, b UsageSourcePart) int {
		if (a.Program == AgentClaude) != (b.Program == AgentClaude) {
			if a.Program == AgentClaude {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Program, b.Program)
	})
	out.Parts = terminal
	if p := by[usageSourceKey{source: UsageSourceElsewhere}]; p > 0 {
		out.Parts = append(out.Parts, UsageSourcePart{Source: UsageSourceElsewhere, Percent: p})
	}
	for _, p := range out.Parts {
		out.Outside += p.Percent
	}
	return out
}

func UsageFromSplits(splits []UsageSplit, since time.Time) UsageFrom {
	by := map[usageSourceKey]float64{}
	from := UsageHourOf(since)
	for _, sp := range splits {
		for _, h := range sp.Hours {
			if !since.IsZero() && h.Hour.Before(from) {
				continue
			}
			for _, p := range h.Parts {
				if p.Agent == "" {
					by[usageSourceKey{p.Source, p.Program}] += p.Percent
				}
			}
		}
	}
	return usageFromOf(by)
}

type ReportOutsideReader struct {
	Agent   AgentKind
	Folder  string
	Trouble string
	At      time.Time
}

type OutsideReader struct {
	Folder  string
	Trouble string
	At      time.Time
}

func (ReportOutsideReader) isCommand() {}

func (a *applier) reportOutsideReader(c ReportOutsideReader) error {
	kind := AgentKind(c.Agent.Name())
	was, had := a.s.Usage.Readers[kind]
	if had && was.Folder == c.Folder && was.Trouble == c.Trouble || !had && c.Trouble == "" {
		return nil
	}
	if c.Trouble == "" {
		delete(a.s.Usage.Readers, kind)
	} else {
		if a.s.Usage.Readers == nil {
			a.s.Usage.Readers = map[AgentKind]OutsideReader{}
		}
		a.s.Usage.Readers[kind] = OutsideReader{Folder: c.Folder, Trouble: c.Trouble, At: c.At}
	}
	a.emit(UsageChanged{})
	return nil
}

func (s *State) OutsideReaderTrouble(kind AgentKind) (OutsideReader, bool) {
	r, ok := s.Usage.Readers[AgentKind(kind.Name())]
	return r, ok
}
