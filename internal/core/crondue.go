package core

import (
	"strconv"
	"strings"
	"time"
)

func cronDueWithin(expr string, now time.Time, d time.Duration) (time.Time, bool) {
	f := strings.Fields(expr)
	if len(f) != 5 {
		return time.Time{}, false
	}
	var sets [5]uint64
	for i, r := range [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}} {
		set, ok := cronField(f[i], r[0], r[1])
		if !ok {
			return time.Time{}, false
		}
		sets[i] = set
	}
	if sets[4]&(1<<7) != 0 {
		sets[4] |= 1
	}
	has := func(i, v int) bool { return sets[i]&(1<<v) != 0 }
	for at := now.Truncate(time.Minute).Add(time.Minute); at.Sub(now) <= d; at = at.Add(time.Minute) {
		dom, dow := has(2, at.Day()), has(4, int(at.Weekday()))
		day := dom && dow
		if !strings.HasPrefix(f[2], "*") && !strings.HasPrefix(f[4], "*") {
			day = dom || dow
		}
		if has(0, at.Minute()) && has(1, at.Hour()) && has(3, int(at.Month())) && day {
			return at, true
		}
	}
	return time.Time{}, false
}

func cronField(field string, low, high int) (set uint64, ok bool) {
	for _, part := range strings.Split(field, ",") {
		span, step, stepped := strings.Cut(part, "/")
		by := 1
		if stepped {
			n, err := strconv.Atoi(step)
			if err != nil || n < 1 {
				return 0, false
			}
			by = n
		}
		from, to := low, high
		if span != "*" {
			a, b, ranged := strings.Cut(span, "-")
			n, err := strconv.Atoi(a)
			if err != nil {
				return 0, false
			}
			from = n
			switch {
			case ranged:
				if to, err = strconv.Atoi(b); err != nil {
					return 0, false
				}
			case !stepped:
				to = from
			}
		}
		if from < low || to > high || from > to {
			return 0, false
		}
		for v := from; v <= to; v += by {
			set |= 1 << v
		}
	}
	return set, true
}
