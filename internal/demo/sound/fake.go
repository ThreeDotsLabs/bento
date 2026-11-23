package sound

import (
	"fmt"
	"sync"
	"time"
)

type Recorder struct {
	Clock   func() time.Duration
	Latency time.Duration
	mu      sync.Mutex
	calls   []Call
	ducks   []Call
}

type Call struct {
	What, Name string
	At         time.Duration
}

func (c Call) String() string {
	if c.Name == "" {
		return c.What
	}
	return c.What + " " + c.Name
}

func (r *Recorder) Bed(track string) { r.add("bed", track) }
func (r *Recorder) EndBed()          { r.add("endbed", "") }

func (r *Recorder) BedFrom(track string, from time.Duration) {
	r.add("bed", fmt.Sprintf("%s@%v", track, from))
}
func (r *Recorder) Play(effect string)           { r.add("play", effect) }
func (r *Recorder) Say(line string, _ ...OnWord) { r.add("say", line) }
func (r *Recorder) Hold(on bool)                 { r.add("hold", fmt.Sprint(on)) }
func (r *Recorder) Mute(on bool)                 { r.add("mute", fmt.Sprint(on)) }
func (r *Recorder) Hush()                        { r.add("hush", "") }

func (r *Recorder) Duck(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := Call{What: "duck", Name: fmt.Sprint(on)}
	if r.Clock != nil {
		c.At = r.Clock()
	}
	r.ducks = append(r.ducks, c)
}

func (r *Recorder) Ducks() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.ducks...)
}
func (r *Recorder) Fade() { r.add("fade", "") }
func (r *Recorder) Stop() { r.add("stop", "") }

func (r *Recorder) OutputLatency() time.Duration { return r.Latency }

func (r *Recorder) add(what, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := Call{What: what, Name: name}
	if r.Clock != nil {
		c.At = r.Clock()
	}
	r.calls = append(r.calls, c)
}

func (r *Recorder) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}

type Silent struct{}

func (Silent) Bed(string)                    {}
func (Silent) EndBed()                       {}
func (Silent) BedFrom(string, time.Duration) {}
func (Silent) Play(string)                   {}
func (Silent) Say(string, ...OnWord)         {}
func (Silent) Hold(bool)                     {}
func (Silent) Mute(bool)                     {}
func (Silent) Hush()                         {}
func (Silent) Duck(bool)                     {}
func (Silent) Fade()                         {}
func (Silent) Stop()                         {}

func (Silent) OutputLatency() time.Duration { return 0 }
