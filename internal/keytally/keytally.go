package keytally

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportnames"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type Way int

const (
	Hand Way = iota + 1
	Key
	List
)

const HalfLife = 14 * 24 * time.Hour

const handsKept = 5

type Uses struct {
	Count float64     `json:"count"`
	At    time.Time   `json:"at"`
	Hands []time.Time `json:"hands,omitempty"`
	Key   time.Time   `json:"key,omitzero"`
	Days  []Day       `json:"days,omitempty"`
}

const SplitDays = 30

type Day struct {
	Date string `json:"date"`
	Hand int    `json:"hand,omitempty"`
	Key  int    `json:"key,omitempty"`
}

type Split struct {
	Hand, Key int
}

func firstDay(now time.Time) string { return now.AddDate(0, 0, 1-SplitDays).Format(time.DateOnly) }

func (u *Uses) counted(w Way, now time.Time) {
	today := now.Format(time.DateOnly)
	if n := len(u.Days); n == 0 || u.Days[n-1].Date != today {
		u.Days = append(u.Days, Day{Date: today})
	}
	d := &u.Days[len(u.Days)-1]
	if w == Hand {
		d.Hand++
	} else {
		d.Key++
	}
	from := firstDay(now)
	if i := slices.IndexFunc(u.Days, func(d Day) bool { return d.Date >= from }); i > 0 {
		u.Days = slices.Clone(u.Days[i:])
	}
}

func (u *Uses) split(now time.Time) Split {
	var s Split
	from := firstDay(now)
	for _, d := range u.Days {
		if d.Date >= from {
			s.Hand += d.Hand
			s.Key += d.Key
		}
	}
	return s
}

type Tally struct {
	First      time.Time                   `json:"first,omitzero"`
	Actions    map[keymap.Action]*Uses     `json:"actions,omitempty"`
	Tipped     map[keymap.Action]time.Time `json:"tipped,omitempty"`
	LastTip    time.Time                   `json:"lastTip,omitzero"`
	SplitSince time.Time                   `json:"splitSince,omitzero"`
}

func Counted(a keymap.Action) bool {
	_, no := reportnames.NotCounted[string(a)]
	return !no
}

func decayed(c float64, at, now time.Time) float64 {
	if c == 0 || !now.After(at) {
		return c
	}
	return c * math.Exp2(-float64(now.Sub(at))/float64(HalfLife))
}

func (t *Tally) Use(a keymap.Action, w Way, now time.Time) bool {
	if !Counted(a) {
		return false
	}
	if t.Actions == nil {
		t.Actions = map[keymap.Action]*Uses{}
	}
	if t.First.IsZero() {
		t.First = now
	}
	u := t.Actions[a]
	if u == nil {
		u = &Uses{}
		t.Actions[a] = u
	}
	u.Count, u.At = decayed(u.Count, u.At, now)+1, now
	switch w {
	case Hand:
		u.Hands = append(u.Hands, now)
		if len(u.Hands) > handsKept {
			u.Hands = slices.Clone(u.Hands[len(u.Hands)-handsKept:])
		}
	case Key:
		u.Key = now
	}
	if w == Hand || w == Key {
		if t.SplitSince.IsZero() || now.Before(t.SplitSince) {
			t.SplitSince = now
		}
		u.counted(w, now)
	}
	return true
}

func (t Tally) SplitOf(a keymap.Action, now time.Time) Split {
	if u := t.Actions[a]; u != nil {
		return u.split(now)
	}
	return Split{}
}

func (t Tally) Splits(now time.Time) map[keymap.Action]Split {
	out := map[keymap.Action]Split{}
	for a, u := range t.Actions {
		if s := u.split(now); s != (Split{}) {
			out[a] = s
		}
	}
	return out
}

func (t Tally) SplitAll(now time.Time) Split {
	var s Split
	for _, u := range t.Actions {
		us := u.split(now)
		s.Hand += us.Hand
		s.Key += us.Key
	}
	return s
}

func (t Tally) Of(a keymap.Action) Uses {
	if u := t.Actions[a]; u != nil {
		return *u
	}
	return Uses{}
}

func (t Tally) Counts(now time.Time) map[keymap.Action]float64 {
	out := make(map[keymap.Action]float64, len(t.Actions))
	for a, u := range t.Actions {
		out[a] = decayed(u.Count, u.At, now)
	}
	return out
}

func (t Tally) Clone() Tally {
	c := t
	c.Actions = make(map[keymap.Action]*Uses, len(t.Actions))
	for a, u := range t.Actions {
		cu := *u
		cu.Hands = slices.Clone(u.Hands)
		cu.Days = slices.Clone(u.Days)
		c.Actions[a] = &cu
	}
	c.Tipped = maps.Clone(t.Tipped)
	return c
}
