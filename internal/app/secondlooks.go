package app

import "time"

const lookEvery = time.Second

type secondLooks struct{ at time.Time }

func (l *secondLooks) next(now time.Time) time.Time {
	if !now.Before(l.at) || l.at.Sub(now) > lookEvery {
		l.at = now.Add(lookEvery)
	}
	return l.at
}
