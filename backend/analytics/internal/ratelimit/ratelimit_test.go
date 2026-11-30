package ratelimit_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/ratelimit"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestAllow_LetsMaxThroughThenRefuses(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := ratelimit.New(3, time.Hour, 10, c.now)
	id := [16]byte{1}

	got := []bool{l.Allow(id), l.Allow(id), l.Allow(id), l.Allow(id)}

	assert.Equal(t, []bool{true, true, true, false}, got)
}

func TestAllow_NewWindowStartsAfterTheHour(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := ratelimit.New(1, time.Hour, 10, c.now)
	id := [16]byte{1}
	l.Allow(id)

	c.t = c.t.Add(59 * time.Minute)
	refused := l.Allow(id)
	c.t = c.t.Add(time.Minute)
	allowed := l.Allow(id)

	assert.False(t, refused)
	assert.True(t, allowed)
}

func TestAllow_CountsEachIDOnItsOwn(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := ratelimit.New(1, time.Hour, 10, c.now)
	l.Allow([16]byte{1})

	assert.True(t, l.Allow([16]byte{2}))
}

func TestAllow_ForgetsTheLeastRecentID(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := ratelimit.New(1, time.Hour, 2, c.now)
	l.Allow([16]byte{1})
	l.Allow([16]byte{2})
	l.Allow([16]byte{3})

	assert.True(t, l.Allow([16]byte{1}), "id 1 was forgotten, so it starts again")
}

func TestCeiling_CountsEverySenderTogether(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := ratelimit.New(60, time.Hour, 10, c.now)
	ceiling := ratelimit.NewCeiling(3, time.Minute, c.now)

	var got []bool
	for i := range 4 {
		got = append(got, l.Allow([16]byte{byte(i)}) && ceiling.Allow())
	}
	c.t = c.t.Add(time.Minute)
	got = append(got, ceiling.Allow())

	assert.Equal(t, []bool{true, true, true, false, true}, got)
}

func newBudget(c *clock) *ratelimit.Budget {
	return ratelimit.NewBudget(c.now,
		ratelimit.Window{Bytes: 100, Per: time.Minute},
		ratelimit.Window{Bytes: 250, Per: 24 * time.Hour},
	)
}

func TestBudget_RefusesASpendOverTheWindowAndCountsNothingForIt(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	b := newBudget(c)

	got := []bool{b.Spend(60), b.Spend(50), b.Spend(40), b.Spend(1)}

	assert.Equal(t, []bool{true, false, true, false}, got)
}

func TestBudget_TheMinuteOpensAgainWithTheNext(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	b := newBudget(c)
	b.Spend(100)

	c.t = c.t.Add(59 * time.Second)
	refused := b.Spend(1)
	c.t = c.t.Add(time.Second)
	allowed := b.Spend(100)

	assert.False(t, refused)
	assert.True(t, allowed)
}

func TestBudget_TheDayHoldsAcrossMinutes(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	b := newBudget(c)

	var got []bool
	for range 3 {
		got = append(got, b.Spend(100))
		c.t = c.t.Add(time.Minute)
	}
	c.t = time.Unix(0, 0).Add(24 * time.Hour)
	got = append(got, b.Spend(100))

	assert.Equal(t, []bool{true, true, false, true}, got)
}
