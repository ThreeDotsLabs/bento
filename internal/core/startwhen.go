package core

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

const countHeldAfter = 5 * time.Second

const heldMargin = 3 * time.Second

func heldFrom(f time.Duration) time.Duration { return max(2*f, f+heldMargin) }

func since(at, now time.Time) time.Duration { return max(now.Sub(at), 0) }

func (w StepWait) forecast() time.Duration {
	if w.Forecast > 0 {
		return w.Forecast
	}
	return w.Typical
}

func (w StepWait) counted() bool {
	return w.Unit != "" && w.Total > 0 && w.Rate > 0
}

func WaitLeft(w StepWait, now time.Time) (time.Duration, bool) {
	if w.counted() {
		left := time.Duration(float64(w.Total-w.Done) / w.Rate * float64(time.Second))
		return max(left, 0), true
	}
	f := w.forecast()
	if f <= 0 {
		return 0, false
	}
	return f - since(w.Since, now), true
}

func WaitHeld(w StepWait, now time.Time) bool {
	if !w.Ended.IsZero() || !w.Down.IsZero() {
		return false
	}
	f := w.forecast()
	if w.Unit != "" && !w.Moved.IsZero() {
		return (w.Rate > 0 || f > 0) && since(w.Moved, now) >= countHeldAfter
	}
	return f > 0 && since(w.Since, now) >= heldFrom(f)
}

func HeldFor(w StepWait, now time.Time) time.Duration {
	if w.Unit != "" && !w.Moved.IsZero() {
		return since(w.Moved, now)
	}
	return since(w.Since, now)
}

func WaitWhen(w StepWait, now time.Time) string {
	if WaitHeld(w, now) {
		if u := cmp.Or(w.Typical, w.forecast()); u > 0 {
			return "usually " + typicalWords(u)
		}
		return ""
	}
	if !w.Ended.IsZero() {
		return ""
	}
	left, ok := WaitLeft(w, now)
	if !ok || left <= 0 {
		return ""
	}
	return LeftWords(left)
}

func WaitWords(w StepWait, now time.Time) (what, clock string) {
	end := now
	if !w.Ended.IsZero() {
		end = w.Ended
	}
	clock = waitClock(since(w.Since, end))
	what = w.What
	when := WaitWhen(w, now)
	if WaitHeld(w, now) && w.Who != "" {
		what, clock = w.Who+" has not answered for "+waitClock(HeldFor(w, now)), when
	} else if when != "" {
		clock += " · " + when
	}
	if c := waitCount(w); c != "" {
		what += " · " + c
	}
	if !w.Down.IsZero() {
		what += " · " + CantReachWords(cmpOr(w.Machine, "its remote environment"), w.Down, w.NextTry, now)
	}
	return what, clock
}

func AboutWords(d time.Duration) string {
	d = max(d, 0)
	switch {
	case d < 5*time.Second:
		return "about " + waitClock(max(d.Round(time.Second), time.Second))
	case d < 2*time.Minute:
		return "about " + waitClock(d.Round(5*time.Second))
	case d < 10*time.Minute:
		return "about " + waitClock(d.Round(15*time.Second))
	}
	return fmt.Sprintf("about %d min", int(d.Round(time.Minute).Minutes()))
}

func LeftWords(d time.Duration) string {
	if d < 5*time.Second {
		return "a few seconds left"
	}
	return AboutWords(d) + " left"
}

func tookWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Round(time.Second).Seconds()))
	case d < 10*time.Minute:
		return waitClock(d.Round(time.Second))
	}
	return fmt.Sprintf("%d min", int(d.Round(time.Minute).Minutes()))
}

type StartWhen struct {
	Right      string
	Held       bool
	NoForecast bool
	Rare       string
}

const LongerThanUsual = "longer than usual"

const startShownFrom = 5 * time.Second

func stepForecast(st StartStep) time.Duration {
	if st.Forecast > 0 {
		return st.Forecast
	}
	return st.Typical
}

func ownTime(st StartStep) bool {
	return st.Name != StepWaiting && st.Name != "Approvals" && !st.SignIn
}

func StartWhenOf(steps []StartStep, began, now time.Time) StartWhen {
	var out StartWhen
	var rest time.Duration
	history := false
	var cur *StartStep
	for i := range steps {
		st := &steps[i]
		if !ownTime(*st) {
			continue
		}
		if stepForecast(*st) > 0 {
			history = true
		}
		switch st.State {
		case StepNow:
			if cur == nil {
				cur = st
			}
		case StepTodo:
			rest += stepForecast(*st)
		}
	}
	if cur == nil {
		out.NoForecast = !history
		return out
	}
	var open []StepWait
	for _, w := range cur.Waits {
		if w.Ended.IsZero() && !w.Since.IsZero() {
			open = append(open, w)
		}
	}
	slices.SortStableFunc(open, func(x, y StepWait) int { return x.Since.Compare(y.Since) })
	held, who := false, ""
	for _, w := range open {
		if WaitHeld(w, now) {
			held, who = true, w.Who
			break
		}
	}
	if f := stepForecast(*cur); len(open) == 0 && f > 0 && since(cur.Began, now) >= heldFrom(f) {
		held = true
	}
	if held {
		out.Held = true
		out.Right = LongerThanUsual
		if who != "" {
			out.Right = "held by " + who
		}
		if rest >= time.Second {
			out.Right += " · then " + AboutWords(rest)
		}
		return out
	}
	var left time.Duration
	known, counted, down := false, false, false
	var rare StepWait
	for _, w := range open {
		if !w.Down.IsZero() {
			down = true
		}
		l, ok := WaitLeft(w, now)
		if !ok {
			continue
		}
		known = true
		if w.counted() && !counted {
			counted, left = true, l
		} else if !counted {
			left = max(left, l)
		}
		if w.Rare && l > 0 {
			rare = w
		}
	}
	if f := stepForecast(*cur); f > 0 && !counted {
		known = true
		left = max(left, f-since(cur.Began, now))
	}
	left = max(left, 0)
	if !known && rest == 0 {
		out.NoForecast = !history
		return out
	}
	total := left + rest
	if since(began, now)+total < startShownFrom {
		return out
	}
	if down {
		out.Right = AboutWords(total) + " after the link is back"
		return out
	}
	out.Right = LeftWords(total)
	if rare.Rare {
		if l, _ := WaitLeft(rare, now); l >= 30*time.Second && float64(l) >= 0.7*float64(total) {
			out.Rare = "Most of this start: the last time this took " + tookWords(cmp.Or(rare.LastTook, rare.forecast()))
		}
	}
	return out
}

func ToComeWords(st StartStep) string {
	f := stepForecast(st)
	if f < time.Second {
		return ""
	}
	return AboutWords(f)
}

const doneHeldTimes = 10

func DoneWords(st StartStep) string {
	out := typicalWords(st.Took)
	u := st.Typical
	if u <= 0 || st.Took < doneHeldTimes*u || st.Took < heldMargin {
		return out
	}
	who := ""
	var longest time.Duration
	for _, w := range st.Waits {
		end := w.Ended
		if end.IsZero() {
			continue
		}
		if d := end.Sub(w.Since); d > longest && w.Who != "" {
			longest, who = d, w.Who
		}
	}
	if who == "" {
		return out + " · longer than usual"
	}
	return out + " · " + who + " held it"
}

type HoldFacts struct {
	Who              string
	Others           int
	OthersSince      time.Time
	Calls            []EngineCallNow
	CoresUsed, Cores int
	MemoryShort      bool
	HoldsToday       []time.Duration
}

type EngineCallNow struct {
	Call  string
	N     int
	Since time.Time
	For   string
}

const holdsSaidFrom = 3

const coresBusyShare = 0.9

func HoldFactLines(f HoldFacts, held time.Duration, now time.Time) []string {
	var out []string
	who := f.Who
	if who == "" {
		who = "Docker"
	}
	switch {
	case f.Others == 1:
		out = append(out, "1 other start waits on "+who+" too, since "+f.OthersSince.Local().Format("15:04"))
	case f.Others > 1:
		out = append(out, fmt.Sprintf("%d other starts wait on %s too, since %s", f.Others, who, f.OthersSince.Local().Format("15:04")))
	}
	for _, c := range f.Calls {
		if l := callWords(c, who, now); l != "" {
			out = append(out, l)
		}
	}
	if f.Cores > 0 && float64(f.CoresUsed) >= coresBusyShare*float64(f.Cores) {
		out = append(out, fmt.Sprintf("This Mac is using %d of %d cores", f.CoresUsed, f.Cores))
	}
	if f.MemoryShort {
		out = append(out, "This Mac is short of memory")
	}
	if n := len(f.HoldsToday); n >= holdsSaidFrom {
		hs := slices.Clone(f.HoldsToday)
		slices.Sort(hs)
		if held > hs[n-1] {
			out = append(out, "Longer than any hold today ("+waitClock(hs[n-1])+")")
		} else {
			out = append(out, fmt.Sprintf("Today %s held %d times: %s to %s, mostly %s", who, n, waitClock(hs[0]), waitClock(hs[n-1]), AboutWords(hs[n/2])))
		}
	}
	return out
}

func callWords(c EngineCallNow, who string, now time.Time) string {
	n := max(c.N, 1)
	many := func(one, more string) string {
		if n == 1 {
			return one
		}
		return fmt.Sprintf("%d %s", n, more)
	}
	doing := func(verb, one, more string) string {
		return "bento is " + verb + " " + many(one, more) + " at " + who + ", for " + waitClock(since(c.Since, now))
	}
	asked := func(what string) string {
		return "bento asked " + who + " " + what + " " + waitClock(since(c.Since, now)) + " ago"
	}
	switch c.Call {
	case "Remove":
		return doing("removing", "a container", "containers")
	case "Stop":
		return doing("stopping", "a container", "containers")
	case "ContainerCreate":
		return doing("creating", "a container", "containers")
	case "ContainerStart":
		return doing("starting", "a container", "containers")
	case "RunOnce", "RunDetached":
		return doing("running", "a container", "containers")
	case "Exec", "ExecPipe":
		return doing("running", "a command in a container", "commands in containers")
	case "RemoveImage":
		return doing("removing", "an image", "images")
	case "RemoveVolume":
		return doing("removing", "a volume", "volumes")
	case "EnsureVolume":
		return doing("preparing", "a volume", "volumes")
	case "ReadVolume", "WriteVolume":
		return doing("copying", "a volume", "volumes")
	case "Tag":
		return doing("naming", "an image", "images")
	case "Prune":
		return "bento is cleaning up " + who + ", for " + waitClock(since(c.Since, now))
	case "Build", "Pull":
		verb := map[string]string{"Build": "building", "Pull": "downloading"}[c.Call]
		out := who + " is " + verb + " " + many("an image", "images")
		if c.For != "" {
			out += " for " + c.For
		}
		return out + ", for " + waitClock(since(c.Since, now))
	case "DiskUsage", "DiskSummary":
		return asked("what it holds")
	case "List":
		return asked("what it runs")
	case "ImageExists", "ImageConfig":
		return asked("about an image")
	case "HasVolume":
		return asked("about a volume")
	case "Ping":
		return asked("whether it is there")
	}
	return asked("about a container")
}
