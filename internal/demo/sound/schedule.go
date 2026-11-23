package sound

import (
	"fmt"
	"time"
)

type Cue struct {
	At       time.Duration
	AtRest   bool
	AfterEnd bool
	OnBack   bool
	Do       func(s Sound)
	Says     string
}

type Entry int

const (
	Played Entry = iota
	Back
	Cut
)

type Scheduler struct {
	dev        Device
	now        time.Duration
	due        []item
	seq        int
	rest, ends []Cue
	bed        string
	bedAt      time.Duration
	ending     bool
	endAt      time.Duration
	endHeard   time.Duration
	line       int
	chain      bool
	heardUntil time.Duration
	hushed     bool
	done       bool
	muted      bool
	ducked     bool
	downs      []time.Duration
	hasUnduck  bool
	unduckAt   time.Duration
	latency    time.Duration
	calls      []string
}

type item struct {
	at    time.Duration
	seq   int
	do    func()
	chain bool
	line  int
}

func NewScheduler(dev Device) *Scheduler { return &Scheduler{dev: dev} }

func (s *Scheduler) Now() time.Duration { return s.now }

func (s *Scheduler) Enter(cues []Cue, how Entry) {
	if s.done {
		return
	}
	s.dropKeyframe()
	s.rest = nil
	switch how {
	case Cut:
		s.cut()
	case Back:
		s.dropWords()
		if s.ending {
			s.bed, s.ending = "", false
		}
	}
	s.readLatency()
	for _, c := range cues {
		if how == Back && !c.OnBack {
			continue
		}
		switch {
		case c.AtRest:
			s.rest = append(s.rest, c)
		case c.AfterEnd:
			s.waitEnd(c)
		default:
			s.after(s.early(c.At), false, 0, func() { c.Do(s.sound()) })
			if c.Says != "" {
				s.expect(s.now+s.early(c.At), c.Says)
			}
		}
	}
	s.run()
}

func (s *Scheduler) expect(at time.Duration, line string) {
	l, ok := LineOf(line)
	if !ok {
		return
	}
	first := time.Duration(0)
	if len(l.Words) > 0 {
		first = l.Words[0].Start
	}
	s.downs = append(s.downs, max(at+first-DuckLead, s.now))
	if end := at + l.Spoken() + DuckAfter; !s.hasUnduck || end > s.unduckAt {
		s.hasUnduck, s.unduckAt = true, end
	}
}

func (s *Scheduler) duck() {
	due, soon := false, time.Duration(-1)
	keep := s.downs[:0]
	for _, at := range s.downs {
		switch {
		case at <= s.now:
			due = true
		default:
			if at-s.now < DuckGap && (soon < 0 || at < soon) {
				soon = at
			}
			keep = append(keep, at)
		}
	}
	s.downs = keep
	if due && !s.ducked {
		s.ducked = true
		s.note("duck")
		s.dev.Duck(true)
	} else if due && s.hasUnduck && s.unduckAt < s.now+DuckGap {
		s.unduckAt = s.now + DuckGap
	}
	if s.hasUnduck && s.now >= s.unduckAt {
		s.hasUnduck = false
		if soon >= 0 {
			s.hasUnduck, s.unduckAt = true, soon+DuckGap
			return
		}
		if s.ducked {
			s.ducked = false
			s.note("unduck")
			s.dev.Duck(false)
		}
	}
}

func (s *Scheduler) readLatency() {
	if l := s.dev.OutputLatency(); l != s.latency {
		s.latency = l
		s.note("latency %dms", l.Milliseconds())
	}
}

func (s *Scheduler) early(at time.Duration) time.Duration {
	return max(at-s.latency, 0)
}

func (s *Scheduler) Rest() {
	if s.done {
		return
	}
	rest := s.rest
	s.rest = nil
	for _, c := range rest {
		c.Do(s.sound())
	}
}

func (s *Scheduler) Advance(now time.Duration) {
	if now > s.now {
		s.now = now
	}
	s.run()
}

func (s *Scheduler) Hold(on bool) {
	if s.done {
		return
	}
	s.note("hold %t", on)
	s.dev.Hold(on)
}

func (s *Scheduler) Resume(dev Device) {
	if s.done {
		return
	}
	s.dev, s.muted = dev, false
	s.readLatency()
	s.note("sound on")
	if s.ducked {
		dev.Duck(true)
	}
	t, ok := TrackOf(s.bed)
	if !ok || s.ending {
		return
	}
	loop := t.LoopEnd
	if loop <= 0 {
		loop = t.Length
	}
	pos := (s.now - s.bedAt) % loop
	from := pos
	if t.Bar > 0 {
		from = (pos + t.Bar - 1) / t.Bar * t.Bar
		s.bedAt = s.now - from
		from %= loop
	}
	s.note("bed %s from %.2fs", s.bed, from.Seconds())
	dev.BedFrom(s.bed, from)
}

func (s *Scheduler) Mute(on bool) {
	if s.done || on == s.muted {
		return
	}
	s.muted = on
	s.note("mute %t", on)
	s.dev.Mute(on)
}

func (s *Scheduler) Leave() {
	if s.done {
		return
	}
	s.done, s.due, s.rest, s.ends = true, nil, nil, nil
	s.note("fade")
	s.dev.Fade()
}

func (s *Scheduler) LeaveWithEnding() {
	if s.done {
		return
	}
	s.done, s.due, s.rest, s.ends = true, nil, nil, nil
	left := afterEnding
	if t, ok := TrackOf(s.bed); ok && s.ending {
		left += t.Length - t.Ending + max(0, s.endHeard-s.now)
	}
	s.note("ending, then fade in %.2fs", left.Seconds())
	time.AfterFunc(left, s.dev.Fade)
}

const afterEnding = 300 * time.Millisecond

func (s *Scheduler) Close() {
	if s.done {
		return
	}
	s.done, s.due, s.rest, s.ends = true, nil, nil, nil
	s.note("stop")
	s.dev.Stop()
}

func (s *Scheduler) TakeCalls() []string {
	c := s.calls
	s.calls = nil
	return c
}

func (s *Scheduler) BedNow() (string, bool) { return s.bed, s.ending }

func (s *Scheduler) EndingHeard() (time.Duration, bool) { return s.endHeard, s.ending }

func (s *Scheduler) sound() Sound { return cueSound{s} }

type cueSound struct{ s *Scheduler }

func (c cueSound) Bed(track string)              { c.s.setBed(track) }
func (c cueSound) EndBed()                       { c.s.endBed() }
func (c cueSound) Play(effect string)            { c.s.play(effect) }
func (c cueSound) Say(line string, on ...OnWord) { c.s.say(line, on) }

func (s *Scheduler) setBed(track string) {
	if track == s.bed || !s.chain && s.chainWaits() {
		return
	}
	s.bed, s.bedAt, s.ending = track, s.now, false
	s.note("bed %s", track)
	s.dev.Bed(track)
}

func (s *Scheduler) endBed() {
	if s.bed == "" || s.ending {
		return
	}
	s.ending, s.endAt = true, s.now
	t, _ := TrackOf(s.bed)
	s.endHeard = s.bedAt + EndOf(t, s.now-s.bedAt) + s.latency
	s.note("endbed %s", s.bed)
	s.dev.EndBed()
	ends := s.ends
	s.ends = nil
	for _, c := range ends {
		s.waitEnd(c)
	}
}

func (s *Scheduler) play(effect string) {
	s.note("play %s", effect)
	s.dev.Play(effect)
}

func (s *Scheduler) say(line string, on []OnWord) {
	if !s.chain && s.chainWaits() {
		return
	}
	s.line++
	n := s.line
	s.dropWords()
	if s.now < s.heardUntil {
		if !s.hushed {
			s.hushed, s.heardUntil = true, s.now+HushFor
			s.note("hush")
			s.dev.Hush()
		}
		s.after(s.heardUntil-s.now, s.chain, n, func() { s.say(line, on) })
		return
	}
	s.note("say %s", line)
	s.dev.Say(line)
	l, _ := LineOf(line)
	s.hushed, s.heardUntil = false, s.now+l.Spoken()
	if !s.ducked {
		s.downs = append(s.downs, s.now)
	}
	s.hasUnduck, s.unduckAt = true, s.now+l.Spoken()+DuckAfter
	for _, w := range on {
		end, ok := l.WordEnd(w.Word)
		if !ok {
			s.note("fault: %q is no word of %s", w.Word, line)
			continue
		}
		s.after(end+w.After, true, n, w.Do)
		if w.Says != "" {
			s.expect(s.now+end+w.After, w.Says)
		}
	}
	s.duck()
}

func (s *Scheduler) waitEnd(c Cue) {
	if !s.ending {
		s.ends = append(s.ends, c)
		return
	}
	at := s.endAt + c.At - s.now
	s.after(at, true, 0, func() { c.Do(s.sound()) })
	if c.Says != "" {
		s.expect(s.now+max(at, 0), c.Says)
	}
}

func (s *Scheduler) after(d time.Duration, chain bool, line int, do func()) {
	s.seq++
	s.due = append(s.due, item{at: s.now + d, seq: s.seq, do: do, chain: chain, line: line})
}

func (s *Scheduler) run() {
	for !s.done {
		i := s.next()
		if i < 0 || s.due[i].at > s.now {
			s.duck()
			return
		}
		it := s.due[i]
		s.due = append(s.due[:i], s.due[i+1:]...)
		was := s.chain
		s.chain = it.chain
		it.do()
		s.chain = was
	}
}

func (s *Scheduler) next() int {
	first := -1
	for i, it := range s.due {
		if first < 0 || it.at < s.due[first].at || it.at == s.due[first].at && it.seq < s.due[first].seq {
			first = i
		}
	}
	return first
}

func (s *Scheduler) chainWaits() bool {
	if len(s.ends) > 0 {
		return true
	}
	for _, it := range s.due {
		if it.chain {
			return true
		}
	}
	return false
}

func (s *Scheduler) cut() {
	s.ends = nil
	keep := s.due[:0]
	for _, it := range s.due {
		if !it.chain {
			keep = append(keep, it)
		}
	}
	s.due = keep
	s.note("hush")
	s.dev.Hush()
	s.hushed, s.heardUntil = false, 0
	s.downs = s.downs[:0]
	if s.ducked {
		s.hasUnduck, s.unduckAt = true, s.now+DuckAfter
	}
	if s.ending {
		s.bed, s.ending = "", false
	}
}

func (s *Scheduler) dropKeyframe() {
	keep := s.due[:0]
	for _, it := range s.due {
		if it.chain {
			keep = append(keep, it)
		}
	}
	s.due = keep
}

func (s *Scheduler) dropWords() {
	keep := s.due[:0]
	for _, it := range s.due {
		if it.line == 0 {
			keep = append(keep, it)
		}
	}
	s.due = keep
}

const keptCalls = 64

func (s *Scheduler) note(format string, args ...any) {
	if len(s.calls) >= keptCalls {
		s.calls = s.calls[1:]
	}
	s.calls = append(s.calls, fmt.Sprintf(format, args...))
}
