package analytics

import (
	"context"
	"maps"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

type Made struct {
	At      time.Time
	Trigger reportpb.Trigger
	Bytes   int
	Shown
}

func made(rep *reportpb.Report) Made {
	return Made{At: rep.GetSentAt().AsTime(), Trigger: rep.GetTrigger(), Bytes: proto.Size(rep), Shown: Show(rep)}
}

func (r *Recorder) take(trigger reportpb.Trigger) *reportpb.Report {
	fresh := newCounts()
	r.mu.Lock()
	if r.c == nil {
		r.mu.Unlock()
		return nil
	}
	c := r.c
	r.c = fresh
	rep := r.envelope(trigger)
	r.part++
	r.firstFailure, r.onboardingDone, r.dirty = time.Time{}, false, false
	r.mu.Unlock()

	c.into(rep)
	r.mu.Lock()
	if r.gone != nil {
		add(r.gone.ProtoReflect(), countsOf(rep).ProtoReflect())
	}
	r.mu.Unlock()
	return rep
}

func countsOf(rep *reportpb.Report) *reportpb.Report {
	counts := proto.CloneOf(rep)
	counts.InstallId, counts.LaunchId, counts.Part, counts.SentAt, counts.Trigger, counts.BentoVersion, counts.Os = nil, 0, 0, nil, 0, nil, 0
	counts.FirstFrameDrawn = false
	return counts
}

func (r *Recorder) addFacts(ctx context.Context, rep *reportpb.Report) {
	r.addFactsFrom(ctx, rep, r.environment)
}

func (r *Recorder) addFactsFrom(ctx context.Context, rep *reportpb.Report, env func(context.Context) *reportpb.Environment) {
	r.mu.Lock()
	first := !r.factsGiven
	r.factsGiven = true
	r.mu.Unlock()
	daily := rep.GetTrigger() == reportpb.Trigger_TRIGGER_DAILY
	if first || daily {
		rep.Environment = env(ctx)
		if rep.Environment == nil {
			rep.Environment = &reportpb.Environment{}
		}
	}
	if daily && r.cfg.Settings != nil {
		rep.SettingsInUse = r.cfg.Settings(ctx)
	}
}

func (r *Recorder) envelope(trigger reportpb.Trigger) *reportpb.Report {
	return &reportpb.Report{
		InstallId:       r.id,
		LaunchId:        r.launch,
		Part:            r.part,
		SentAt:          timestamppb.New(r.cfg.Now().Truncate(time.Second)),
		Trigger:         trigger,
		BentoVersion:    proto.CloneOf(r.cfg.Version),
		Os:              r.cfg.OS,
		FirstFrameDrawn: r.firstFrame,
	}
}

func (r *Recorder) environment(ctx context.Context) *reportpb.Environment {
	var env *reportpb.Environment
	if r.cfg.Environment != nil {
		env = r.cfg.Environment(ctx)
	}
	if env == nil {
		env = &reportpb.Environment{}
	}
	return env
}

func (r *Recorder) snapshot() *reportpb.Report {
	r.mu.Lock()
	if r.c == nil {
		r.mu.Unlock()
		return nil
	}
	c := r.c.clone()
	rep := r.envelope(reportpb.Trigger_TRIGGER_UNEXPECTED_QUIT)
	r.mu.Unlock()
	c.into(rep)
	return rep
}

func (c *counts) clone() *counts {
	out := &counts{
		actions:    proto.CloneOf(c.actions),
		timings:    proto.CloneOf(c.timings),
		onboarding: proto.CloneOf(c.onboarding),
		unnamed:    maps.Clone(c.unnamed),
		bugs:       maps.Clone(c.bugs),
		crashes:    slices.Clone(c.crashes),
	}
	for i, u := range c.by {
		out.by[i] = proto.CloneOf(u)
	}
	for i, l := range c.languages {
		out.languages[i] = maps.Clone(l)
	}
	return out
}

func (r *Recorder) Counts() *reportpb.Report {
	if r == nil {
		return nil
	}
	return r.snapshot()
}

func (r *Recorder) Counted() Shown {
	if r == nil {
		return Shown{}
	}
	rep := r.snapshot()
	if rep == nil {
		return Shown{}
	}
	rep = countsOf(rep)
	r.mu.Lock()
	if r.gone != nil {
		add(rep.ProtoReflect(), r.gone.ProtoReflect())
	}
	r.mu.Unlock()
	return Show(rep)
}

func (r *Recorder) CountedSince() (since time.Time, reports int) {
	if r == nil {
		return time.Time{}, 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c == nil {
		return time.Time{}, 0
	}
	return r.since, int(r.part) - 1
}

func (r *Recorder) ID() string {
	if r == nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.id) != 16 {
		return ""
	}
	return uuidText(r.id)
}

func (r *Recorder) Recent() []Made {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Made(nil), r.recent...)
}

const recentKept = 20

func (r *Recorder) keep(rep *reportpb.Report) error {
	m := made(rep)
	kept := false
	err := r.writing(rep.GetInstallId(), func(s store) error {
		if err := s.record(rep, Text(rep)); err != nil {
			return err
		}
		kept = true
		if r.cfg.Send == nil {
			return nil
		}
		return s.setMessage(queueDir+"/"+queued(rep), rep)
	})
	if kept {
		r.mu.Lock()
		r.recent = append([]Made{m}, r.recent...)
		r.recent = r.recent[:min(len(r.recent), recentKept)]
		r.mu.Unlock()
	}
	return err
}

func (r *Recorder) store() store {
	return store{fs: r.cfg.Files, dir: r.cfg.Dir}
}
