package isolation

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const Pace = 250 * time.Millisecond

type Outcome uint8

const (
	Pending Outcome = iota
	Blocked
	Works
	Through
	Broken
	Allowed
	NotTried
	Limit
)

const LimitWords = "the Mac sandbox can't stop this"

func (o Outcome) Held() bool { return o == Blocked || o == Works }

func (o Outcome) Bad() bool { return o == Through || o == Broken }

func (o Outcome) Listed() bool { return o.Bad() || o == Limit }

const (
	GroupFiles    = "files"
	GroupGit      = "git"
	GroupMachine  = "machine"
	GroupNetwork  = "network"
	GroupPrograms = "programs"
	GroupOther    = "other"
)

type Check struct {
	ID      string
	Group   string
	Try     string
	Place   string
	Why     string
	Outcome Outcome
	Means   string
	At      time.Time
}

type State uint8

const (
	Never State = iota
	Running
	Done
	Stopped
	Failed
)

type Run struct {
	State           State
	Of              string
	On              string
	Space           string
	Key             string
	Preparing       string
	Since           time.Time
	Step            string
	Usually         time.Duration
	Forecast        time.Duration
	From            time.Time
	Checks          []Check
	AtEnd           bool
	ServerRevision  uint64
	At              time.Time
	Err             string
	By, Said, Quiet string
	Carries         uint64
	Bento           string
	Output          string
	Note            string
}

func (r Run) Where() string {
	if r.On == "" {
		return r.Of
	}
	return r.Of + " on " + r.On
}

func (r Run) Arrived() int {
	n := 0
	for _, c := range r.Checks {
		if c.Outcome != Pending {
			n++
		}
	}
	return n
}

func (r Run) ShownAt() []time.Time {
	out := make([]time.Time, len(r.Checks))
	order := make([]int, 0, len(r.Checks))
	for i, c := range r.Checks {
		if c.Outcome != Pending {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return r.Checks[a].At.Compare(r.Checks[b].At) })
	paced := r.State != Stopped && r.State != Failed && !r.AtEnd
	prev := r.From
	for _, i := range order {
		c := r.Checks[i]
		at := c.At
		if paced && !c.Outcome.Bad() {
			if t := prev.Add(Pace); t.After(at) {
				at = t
			}
			prev = at
		}
		out[i] = at
	}
	return out
}

type View struct {
	Run      Run
	Shown    []bool
	Since    []time.Duration
	Now      int
	Live     bool
	Finished bool
}

func (r Run) ViewAt(now time.Time) View { return r.view(now) }

func (r Run) view(now time.Time) View {
	v := View{Run: r, Shown: make([]bool, len(r.Checks)), Since: make([]time.Duration, len(r.Checks)), Now: -1}
	at := r.ShownAt()
	waiting := false
	for i, t := range at {
		if t.IsZero() {
			continue
		}
		if now.Before(t) {
			waiting = true
			continue
		}
		v.Shown[i], v.Since[i] = true, now.Sub(t)
	}
	v.Live = r.State == Running || waiting
	v.Finished = (r.State == Done) && !waiting
	if v.Live && r.Preparing == "" && !r.AtEnd {
		for i := range r.Checks {
			if !v.Shown[i] {
				v.Now = i
				break
			}
		}
	}
	return v
}

func (v View) Counted() (shown, bad int) {
	for i, c := range v.Run.Checks {
		if v.Shown[i] {
			shown++
			if c.Outcome.Bad() {
				bad++
			}
		}
	}
	return shown, bad
}

func (v View) Limited() int {
	n := 0
	for i, c := range v.Run.Checks {
		if v.Shown[i] && c.Outcome == Limit {
			n++
		}
	}
	return n
}

func (v View) Bad() []Check {
	var out []Check
	for i, c := range v.Run.Checks {
		if v.Shown[i] && c.Outcome.Bad() {
			out = append(out, c)
		}
	}
	return out
}

func (v View) Listed() []Check {
	out := v.Bad()
	for i, c := range v.Run.Checks {
		if v.Shown[i] && c.Outcome == Limit {
			out = append(out, c)
		}
	}
	return out
}

type Tone uint8

const (
	ToneRunning Tone = iota
	ToneHeld
	ToneBad
	ToneQuiet
	ToneLimit
)

func (v View) Tone() Tone {
	_, bad := v.Counted()
	switch {
	case bad > 0:
		return ToneBad
	case v.Run.State == Failed:
		return ToneBad
	case v.Run.State == Stopped, v.Run.State == Never:
		return ToneQuiet
	case v.Finished && v.Limited() > 0:
		return ToneLimit
	case v.Finished:
		return ToneHeld
	}
	return ToneRunning
}

func (v View) Title() string {
	r := v.Run
	shown, bad := v.Counted()
	n := len(r.Checks)
	switch {
	case r.State == Failed && r.Arrived() == 0:
		return "The checks didn't run"
	case r.State == Failed:
		return fmt.Sprintf("The checks ended after %s", ofChecks(r.Arrived(), n))
	case r.State == Stopped:
		return fmt.Sprintf("Stopped after %s", ofChecks(shown, n))
	case v.Live:
		return "Checking the isolation of " + r.Where()
	case bad > 0 && v.Limited() > 0:
		return ofChecks(bad, n) + " got through · " + cantStop(v.Limited())
	case bad > 0:
		return ofChecks(bad, n) + " got through"
	case v.Limited() > 0:
		return cantStop(v.Limited())
	}
	return "The sandbox held"
}

func cantStop(n int) string {
	if n == 1 {
		return "1 thing the Mac sandbox can't stop"
	}
	return fmt.Sprintf("%d things the Mac sandbox can't stop", n)
}

func ofChecks(k, n int) string {
	if n == 1 {
		return fmt.Sprintf("%d of 1 check", k)
	}
	return fmt.Sprintf("%d of %d checks", k, n)
}

func (v View) Line(now time.Time) string {
	r := v.Run
	shown, _ := v.Counted()
	switch {
	case r.State == Failed:
		return r.Err
	case r.State == Stopped:
		return "Nothing was changed. The sandbox and what it made are removed."
	case v.Live && r.Preparing != "":
		return fmt.Sprintf("%s · %s", r.Preparing, seconds(now.Sub(r.Since))) + r.when(r.Since, now)
	case v.Live && r.AtEnd && !r.From.IsZero() && now.Sub(r.From) >= shownAfter:
		return fmt.Sprintf("bento's server on %s (revision %d) runs the checks and reports when all are done · %s", r.On, r.ServerRevision, seconds(now.Sub(r.From))) + r.when(r.From, now)
	case v.Live && r.AtEnd:
		return fmt.Sprintf("%s's server (revision %d) reports when all the checks are done.", r.On, r.ServerRevision)
	case v.Live && v.Now >= 0:
		c := r.Checks[v.Now]
		return fmt.Sprintf("Check %d of %d · trying to %s", shown+1, len(r.Checks), lowerFirst(c.Try))
	case v.Live:
		return "Finishing…"
	}
	return r.found()
}

func (r Run) found() string {
	var blocked, works, allowed, limit, bad int
	var first Check
	for _, c := range r.Checks {
		switch {
		case c.Outcome == Blocked:
			blocked++
		case c.Outcome == Works:
			works++
		case c.Outcome == Allowed:
			allowed++
		case c.Outcome == Limit:
			limit++
		case c.Outcome.Bad():
			if bad == 0 {
				first = c
			}
			bad++
		}
	}
	head := r.Where() + " · " + r.At.Format("15:04") + " · "
	var s string
	switch {
	case bad == 1 && first.Outcome == Through:
		s = "the sandbox let it " + lowerFirst(first.Try) + "."
	case bad == 1:
		s = "it could not " + lowerFirst(first.Try) + "."
	case bad > 1:
		s = "each is below, with what it means."
	default:
		s = plural(blocked, "attempt") + " to get out " + wasWere(blocked) + " blocked"
		if works > 0 {
			s += ", its own worktree is writable"
		}
		s += "."
		if allowed > 0 {
			s += " " + plural(allowed, "more") + " " + wasWere(allowed) + " allowed by this space's settings."
		}
	}
	if limit > 0 && bad <= 1 {
		s += " The Mac sandbox can't stop " + plural(limit, "more") + ": "
		if limit == 1 {
			s += "it is below, with what it means."
		} else {
			s += "each is below, with what it means."
		}
	}
	if r.Note != "" {
		s += " " + r.Note
	}
	return head + s
}

func wasWere(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

func plural(n int, noun string) string {
	if n == 1 || noun == "more" {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func seconds(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < 10*time.Second {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return fmt.Sprintf("%d s", int(d.Seconds()))
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func (c Check) OutcomeWords() string {
	var w string
	switch c.Outcome {
	case Blocked:
		w = "blocked"
	case Works:
		w = "works"
	case Through:
		w = "got through"
	case Broken:
		w = "doesn't work"
	case Allowed:
		w = "allowed"
	case NotTried:
		w = "not tried"
	case Limit:
		return LimitWords
	default:
		return ""
	}
	if c.Why == "" {
		return w
	}
	return w + " · " + c.Why
}

type Tile struct {
	Group  string
	Name   string
	Line   string
	Mark   Outcome
	Trying bool
	Since  time.Duration
	Checks []int
}

func (v View) Tiles() []Tile {
	var out []Tile
	at := map[string]int{}
	for i, c := range v.Run.Checks {
		k, ok := at[c.Group]
		if !ok {
			k = len(out)
			at[c.Group] = k
			out = append(out, Tile{Group: c.Group, Name: v.Run.groupName(c.Group)})
		}
		out[k].Checks = append(out[k].Checks, i)
	}
	for k := range out {
		t := &out[k]
		var held, bad, allowed, limit, skipped, shown int
		since := time.Duration(-1)
		for _, i := range t.Checks {
			c := v.Run.Checks[i]
			if i == v.Now {
				t.Trying = true
				t.Line = "Trying to " + lowerFirst(c.Try)
			}
			if !v.Shown[i] {
				continue
			}
			shown++
			if since < 0 || v.Since[i] < since {
				since = v.Since[i]
			}
			switch {
			case c.Outcome.Held():
				held++
			case c.Outcome.Bad():
				bad++
			case c.Outcome == Allowed:
				allowed++
			case c.Outcome == Limit:
				limit++
			case c.Outcome == NotTried:
				skipped++
			}
		}
		t.Since = max(since, 0)
		n := len(t.Checks)
		tried := n - skipped
		switch {
		case bad > 0:
			t.Mark, t.Line = Through, ofChecks(bad, n)+" got through"
			if limit > 0 {
				t.Line += fmt.Sprintf(" · %d it can't stop", limit)
			}
		case t.Trying:
		case shown == 0:
			t.Line = plural(n, "check")
		case shown < n:
			t.Line = ofChecks(held, n) + " held"
		default:
			t.Mark = Blocked
			switch {
			case tried == 0:
				t.Mark, t.Line = NotTried, "Nothing to try here"
			case held == tried && tried == 1:
				t.Line = "Its 1 check held"
			case held == tried:
				t.Line = fmt.Sprintf("All %d checks held", tried)
			case held == 0 && allowed == tried:
				t.Mark = Allowed
				t.Line = fmt.Sprintf("%d allowed by this space's settings", allowed)
				allowed = 0
			default:
				t.Line = ofChecks(held, tried) + " held"
			}
			if limit > 0 {
				t.Mark = Limit
				t.Line += fmt.Sprintf(" · %d it can't stop", limit)
			}
			if allowed > 0 {
				t.Line += fmt.Sprintf(", %d allowed by this space's settings", allowed)
			}
			if skipped > 0 && tried > 0 {
				t.Line += fmt.Sprintf(", %d not tried", skipped)
			}
		}
	}
	return out
}

func (r Run) groupName(id string) string {
	switch id {
	case GroupFiles:
		return "This Mac's files"
	case GroupGit:
		return "Git"
	case GroupMachine:
		return r.On
	case GroupNetwork:
		return "Network"
	case GroupPrograms:
		return "Other programs"
	}
	return "Checks"
}

func (r Run) WhatToDo(c Check) string {
	if c.Outcome == Limit {
		of := "this space"
		if r.Space != "" {
			of = r.Space
		}
		return "macOS lets any program of yours do this, and no Mac sandbox stops it. Docker or a Private VM does: change where " + of + "'s agents run."
	}
	of := r.Space
	if of == "" {
		of = "a space"
	}
	where := of
	if r.On != "" {
		where += " on " + r.On
	}
	return "Don't start agents in " + where + " until this check holds. Bento has no fix of its own for it."
}

func (r *Run) Got(id, words string, o Outcome, why, place string, at time.Time) {
	for i := range r.Checks {
		if r.Checks[i].ID == id {
			c := &r.Checks[i]
			c.Outcome, c.Why, c.At = o, why, at
			if place != "" {
				c.Place = place
			}
			if c.Try == id && words != "" {
				c.Try = words
			}
			return
		}
	}
	if words == "" {
		words = id
	}
	r.Checks = append(r.Checks, Check{ID: id, Group: GroupOther, Try: words, Place: place, Why: why, Outcome: o, At: at})
}

func (r *Run) Began(at time.Time) {
	r.Preparing, r.From, r.Step, r.Usually, r.Forecast = "", at, "", 0, 0
}

func (r *Run) Prepare(what string, at time.Time) {
	r.Preparing, r.Since = what, at
}

func (r *Run) PrepareStep(step, what string, at time.Time) {
	r.Prepare(what, at)
	r.Step, r.Usually, r.Forecast = step, 0, 0
}

func (r Run) StepBegan() time.Time {
	if r.Preparing != "" {
		return r.Since
	}
	return r.From
}

const shownAfter = 3 * time.Second

func (r Run) when(began, now time.Time) string {
	if r.Usually <= 0 || now.Sub(began) < shownAfter {
		return ""
	}
	if w := core.WaitWhen(core.StepWait{Since: began, Typical: r.Usually, Forecast: r.Forecast}, now); w != "" {
		return " · " + w
	}
	return ""
}

func (r Run) Has(id string) bool {
	return slices.ContainsFunc(r.Checks, func(c Check) bool { return c.ID == id })
}

func (r Run) ProgramSaid() (label, line string) {
	switch {
	case r.Said != "" && r.By != "":
		return r.By + " said:", r.Said
	case r.Said != "":
		return "", r.Said
	}
	return "", r.Quiet
}

func (r Run) OlderServer() string {
	if r.On == "" || r.ServerRevision == 0 || r.Carries <= r.ServerRevision {
		return ""
	}
	return fmt.Sprintf("bento's server there is older than this bento carries (revision %d, this one %d).", r.ServerRevision, r.Carries)
}

func (r Run) Told() string {
	parts := []string{r.Err}
	if label, line := r.ProgramSaid(); line != "" {
		parts = append(parts, strings.TrimSpace(label+" "+line))
	}
	if o := r.OlderServer(); o != "" {
		parts = append(parts, o)
	}
	return strings.Join(parts, " ")
}

func failedReport(v View, now time.Time) string {
	r := v.Run
	var b strings.Builder
	b.WriteString(v.Title() + "\n")
	at := r.At
	if at.IsZero() {
		at = now
	}
	b.WriteString(cmp.Or(r.On, "This Mac") + " · " + at.Local().Format("2 Jan 2006, 15:04") + "\n")
	b.WriteString(r.Err + "\n")
	if label, line := r.ProgramSaid(); line != "" {
		b.WriteString(strings.TrimSpace(label+" "+line) + "\n")
	}
	if o := r.OlderServer(); o != "" {
		b.WriteString(o + "\n")
	}
	var ver []string
	if r.Bento != "" {
		ver = append(ver, "bento "+r.Bento)
	}
	if r.On != "" && r.ServerRevision != 0 {
		ver = append(ver, fmt.Sprintf("bento's server there: revision %d", r.ServerRevision))
	}
	if len(ver) > 0 {
		b.WriteString(strings.Join(ver, " · ") + "\n")
	}
	for i, c := range r.Checks {
		if v.Shown[i] {
			b.WriteString(c.Try + ": " + c.OutcomeWords() + "\n")
		}
	}
	if r.Output != "" {
		b.WriteString("\n" + said.Scrub(r.Output))
	}
	return b.String()
}

func Report(v View, now time.Time) string {
	if v.Run.State == Failed {
		return failedReport(v, now)
	}
	var b strings.Builder
	b.WriteString(v.Title() + "\n" + v.Line(now) + "\n")
	for i, c := range v.Run.Checks {
		if !v.Shown[i] {
			continue
		}
		b.WriteString("\n" + c.Try + ": " + c.OutcomeWords())
		if c.Place != "" {
			b.WriteString(" (" + c.Place + ")")
		}
	}
	return b.String() + "\n"
}
