package core

import "time"

const RateWindow = 5 * time.Second

type CountRate struct {
	samples []countSample
}

type countSample struct {
	at   time.Time
	done int64
}

func (c *CountRate) Count(w *StepWait, done, total int64, unit WaitUnit, now time.Time) {
	if done != w.Done || w.Moved.IsZero() {
		w.Moved = now
	}
	w.Done, w.Total, w.Unit = done, total, unit
	c.samples = append(c.samples[c.from(now):], countSample{at: now, done: done})
	w.Rate = c.rate()
}

func (c *CountRate) from(now time.Time) int {
	from := 0
	for i, s := range c.samples {
		if now.Sub(s.at) <= RateWindow {
			break
		}
		from = i
	}
	return from
}

func (c *CountRate) rate() float64 {
	first, last := c.samples[0], c.samples[len(c.samples)-1]
	span := last.at.Sub(first.at)
	if span < 500*time.Millisecond {
		return 0
	}
	return float64(last.done-first.done) / span.Seconds()
}
