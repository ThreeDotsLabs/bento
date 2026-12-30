package analytics

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type Recorder struct {
	cfg Config

	mu                              sync.Mutex
	c                               *counts
	firstFailure                    time.Time
	onboardingDone                  bool
	dirty                           bool
	ever                            *reportpb.Onboarding
	demo                            time.Duration
	timesPullRequest                bool
	id                              []byte
	launch                          uint64
	part                            uint32
	first                           time.Time
	started, factsGiven, firstFrame bool
	stop                            func()
	done                            chan struct{}
	kick                            chan struct{}

	files   sync.Mutex
	sending sync.Mutex
	retryAt time.Time
	wait    time.Duration
	seen    [lists]map[uint64]bool
	recent  []Made
	since   time.Time
	gone    *reportpb.Report
}

func New(cfg Config) *Recorder {
	return &Recorder{cfg: cfg.withDefaults(), launch: newLaunch(), part: 1, kick: make(chan struct{}, 1)}
}

func (r *Recorder) FirstFrame() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.firstFrame, r.dirty = true, true
	r.mu.Unlock()
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

func newLaunch() uint64 {
	var launch [8]byte
	rand.Read(launch[:])
	return binary.LittleEndian.Uint64(launch[:])
}

func (r *Recorder) Count(ctx context.Context, f func(*reportpb.Usage)) {
	r.count(ActorOf(ctx), f)
}

func (r *Recorder) CountBy(a Actor, f func(*reportpb.Usage)) {
	r.count(a, f)
}

func (r *Recorder) count(a Actor, f func(*reportpb.Usage)) {
	if r == nil {
		return
	}
	if a < You || a > Bento {
		r.bugAt(3)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c == nil {
		return
	}
	f(r.c.by[a-1])
	r.dirty = true
}

func (r *Recorder) Error(ctx context.Context, err error) {
	r.errorAt(ctx, err, 1)
}

func (r *Recorder) ErrorFrom(ctx context.Context, err error, up int) {
	r.errorAt(ctx, err, 1+up)
}

func (r *Recorder) errorAt(ctx context.Context, err error, skip int) {
	if r == nil || err == nil {
		return
	}
	a := ActorOf(ctx)
	if a < You || a > Bento {
		r.bugAt(skip + 2)
		return
	}
	if f, ok := FailureOf(err); ok {
		r.count(a, f.Count)
	} else if p, ok := placeMade(err); ok {
		r.withCounts(func(c *counts) { c.unnamed[p] = true })
	} else if p, ok := callerPlace(skip + 1); ok {
		r.withCounts(func(c *counts) { c.unnamed[p] = true })
	}
	r.mu.Lock()
	if r.c != nil && r.firstFailure.IsZero() {
		r.firstFailure = r.cfg.Now()
	}
	r.mu.Unlock()
}

type How int

const (
	Shortcut How = iota + 1
	Menu
	FindAction
	Click
)

func (r *Recorder) Action(a keymap.Action, how How) {
	if r == nil {
		return
	}
	r.withCounts(func(c *counts) {
		if use := c.actionUse(a); use != nil {
			switch how {
			case Shortcut:
				use.Shortcut++
			case Menu:
				use.Menu++
			case FindAction:
				use.FindAction++
			case Click:
				use.Click++
			}
		}
	})
}

func (r *Recorder) Took(d time.Duration, of func(*reportpb.Timings) *reportpb.Spread) {
	if r == nil {
		return
	}
	r.withCounts(func(c *counts) { addTo(of(c.timings), d) })
}

func addTo(s *reportpb.Spread, d time.Duration) {
	switch {
	case d < time.Second:
		s.UnderOneSecond++
	case d < 3*time.Second:
		s.OneToThreeSeconds++
	case d < 10*time.Second:
		s.ThreeToTenSeconds++
	case d < 30*time.Second:
		s.TenToThirtySeconds++
	case d < 2*time.Minute:
		s.ThirtySecondsToTwoMinutes++
	default:
		s.OverTwoMinutes++
	}
}

func (r *Recorder) DemoEnded(ran time.Duration) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c == nil || r.ever == nil || r.ever.DemoSeconds != nil || r.ever.SecondsToFirstWorkingAgent != nil {
		return
	}
	r.demo = max(ran, 0)
	r.ever.DemoSeconds = proto.Uint32(uint32(r.demo / time.Second))
	r.c.onboarding.DemoSeconds = r.ever.DemoSeconds
	r.dirty = true
}

func (r *Recorder) AgentTurnFinished() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c == nil || r.ever == nil || r.ever.SecondsToFirstWorkingAgent != nil {
		return
	}
	r.ever.SecondsToFirstWorkingAgent = r.sinceFirst()
	r.c.onboarding.SecondsToFirstWorkingAgent = r.ever.SecondsToFirstWorkingAgent
	r.onboardingDone, r.dirty = true, true
}

func (r *Recorder) PullRequestOpened() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c == nil || r.ever == nil || !r.timesPullRequest || r.ever.SecondsToFirstPullRequest != nil {
		return
	}
	r.ever.SecondsToFirstPullRequest = r.sinceFirst()
	r.c.onboarding.SecondsToFirstPullRequest = r.ever.SecondsToFirstPullRequest
	r.dirty = true
}

func (r *Recorder) sinceFirst() *uint32 {
	took := max(r.cfg.Now().Sub(r.first)-r.demo, 0)
	return proto.Uint32(uint32(took / time.Second))
}

func (r *Recorder) Bug() {
	r.bugAt(2)
}

func (r *Recorder) bugAt(skip int) {
	if r == nil {
		return
	}
	if p, ok := callerPlace(skip); ok {
		r.withCounts(func(c *counts) { c.bugs[p]++ })
	}
}

func (r *Recorder) withCounts(f func(*counts)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c == nil {
		return
	}
	f(r.c)
	r.dirty = true
}
