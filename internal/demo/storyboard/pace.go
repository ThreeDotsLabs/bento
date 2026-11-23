package storyboard

import (
	"slices"
	"time"
)

type refreshPace struct {
	first  [paceFirst]time.Duration
	n      int
	period time.Duration
	sum    time.Duration
	spans  time.Duration
	carry  time.Duration
	short  int
}

const (
	paceFirst  = 15
	paceWindow = 240
	paceUpTo   = 4
	paceShort  = 3
)

func (r *refreshPace) step(gap time.Duration) time.Duration {
	if gap <= 0 {
		return gap
	}
	if r.period == 0 {
		r.first[r.n] = gap
		if r.n++; r.n == paceFirst {
			slices.Sort(r.first[:])
			r.period = r.first[paceFirst/2]
		}
		return gap
	}
	p := r.period
	if gap > paceUpTo*p || gap < p*3/4 {
		t := gap + r.carry
		r.carry = 0
		if gap < p*3/4 {
			if r.short++; r.short >= paceShort {
				*r = refreshPace{}
			}
		}
		return t
	}
	r.short = 0
	r.sum += gap
	r.spans += (gap + p/2) / p
	if r.spans >= paceWindow {
		r.period, r.sum, r.spans = r.sum/r.spans, 0, 0
	}
	t := gap + r.carry
	n := (t + p/2) / p
	if n == 0 && gap >= p/2 {
		n = 1
	}
	if off := t - n*p; off > p*2/5 || off < -p*2/5 {
		r.carry = 0
		return t
	}
	r.carry = t - n*p
	return n * p
}
