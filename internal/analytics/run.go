package analytics

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"google.golang.org/protobuf/proto"
)

const (
	tick                = 10 * time.Second
	afterFailure        = 30 * time.Second
	daily               = 24 * time.Hour
	firstWait, lastWait = time.Hour, 24 * time.Hour
)

func (r *Recorder) Start(ctx context.Context) {
	if r == nil {
		return
	}
	ctx, r.stop = context.WithCancel(ctx)
	r.done = make(chan struct{})
	crash.Go("analytics reports", func() {
		defer close(r.done)
		r.run(ctx)
	})
}

func (r *Recorder) SetSharing(on bool) error {
	if r == nil {
		return nil
	}
	if on {
		return r.startSharing()
	}
	return r.stopSharing()
}

func (r *Recorder) stopSharing() error {
	r.files.Lock()
	defer r.files.Unlock()
	r.mu.Lock()
	r.c, r.ever, r.id, r.recent, r.gone = nil, nil, nil, nil, nil
	r.firstFailure, r.onboardingDone, r.dirty = time.Time{}, false, false
	r.mu.Unlock()
	return r.store().removeAll()
}

func (r *Recorder) sharingAs(id []byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.c != nil && bytes.Equal(r.id, id)
}

func (r *Recorder) writing(id []byte, write func(store) error) error {
	r.files.Lock()
	defer r.files.Unlock()
	if !r.sharingAs(id) {
		return nil
	}
	return write(r.store())
}

func (r *Recorder) startSharing() error {
	if r.Sharing() {
		return nil
	}
	k, err := r.store().kept(r.cfg.Now())
	if err != nil {
		return err
	}
	setUpAlready := k.firstNow && r.cfg.SetUpAlready != nil && r.cfg.SetUpAlready()
	if k.firstNow && !setUpAlready {
		if err := r.store().write(timesPullRequestFile, nil); err != nil {
			return err
		}
		k.timesPullRequest = true
	}
	if setUpAlready {
		k.ever = &reportpb.Onboarding{DemoSeconds: proto.Uint32(0), SecondsToFirstWorkingAgent: proto.Uint32(0)}
	}
	r.mu.Lock()
	r.c, r.ever, r.demo, r.id, r.first, r.recent = newCounts(), k.ever, k.demo, k.id, k.first, k.recent
	r.timesPullRequest = k.timesPullRequest
	r.launch, r.part, r.started, r.factsGiven = newLaunch(), 1, false, false
	r.since, r.gone = r.cfg.Now(), &reportpb.Report{}
	r.mu.Unlock()
	if k.firstNow {
		r.saveOnboarding()
	}
	return nil
}

func (r *Recorder) Sharing() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.c != nil
}

func (r *Recorder) run(ctx context.Context) {
	r.step(ctx)
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.step(ctx)
		case <-r.kick:
			r.save()
		}
	}
}

func (r *Recorder) step(ctx context.Context) {
	if !r.Sharing() {
		return
	}
	s := r.store()
	r.mu.Lock()
	starting := !r.started
	r.started = true
	r.mu.Unlock()
	if starting {
		r.leftover()
		if err := s.forget(r.cfg.Now()); err != nil {
			r.Bug()
		}
		r.mu.Lock()
		r.dirty = true
		r.mu.Unlock()
	}
	now := r.cfg.Now()
	if trigger, ok := r.due(now, r.lastDaily(s, now)); ok {
		r.makeAndKeep(ctx, trigger)
		if trigger == reportpb.Trigger_TRIGGER_DAILY {
			if err := r.writing(r.installID(), func(s store) error { return s.setTime(dailyFile, now) }); err != nil {
				r.Bug()
			}
		}
	}
	r.save()
	r.flush(ctx)
}

func (r *Recorder) lastDaily(s store, now time.Time) time.Time {
	last, ok, err := s.timeIn(dailyFile)
	if err == nil && ok {
		return last
	}
	if err := r.writing(r.installID(), func(s store) error { return s.setTime(dailyFile, now) }); err != nil {
		r.Bug()
	}
	return now
}

func (r *Recorder) installID() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.id
}

func (r *Recorder) due(now, lastDaily time.Time) (reportpb.Trigger, bool) {
	if now.Sub(lastDaily) >= daily {
		return reportpb.Trigger_TRIGGER_DAILY, true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.onboardingDone:
		return reportpb.Trigger_TRIGGER_ONBOARDING_DONE, true
	case !r.firstFailure.IsZero() && now.Sub(r.firstFailure) >= afterFailure:
		return reportpb.Trigger_TRIGGER_FAILURE, true
	}
	return reportpb.Trigger_TRIGGER_UNSPECIFIED, false
}

func (r *Recorder) makeAndKeep(ctx context.Context, trigger reportpb.Trigger) {
	r.makeAndKeepWith(ctx, trigger, r.environment)
}

func (r *Recorder) makeAndKeepWith(ctx context.Context, trigger reportpb.Trigger, env func(context.Context) *reportpb.Environment) {
	rep := r.take(trigger)
	if rep == nil {
		return
	}
	r.addFactsFrom(ctx, rep, env)
	if err := r.keep(rep); err != nil {
		r.Bug()
	}
	r.saveOnboarding()
	if err := r.store().remove(pendingFile); err != nil {
		r.Bug()
	}
}

func (r *Recorder) leftover() {
	s := r.store()
	var rep reportpb.Report
	if err := s.message(pendingFile, &rep); err != nil || rep.GetLaunchId() == 0 {
		return
	}
	r.mu.Lock()
	ours := rep.GetLaunchId() == r.launch
	r.mu.Unlock()
	if ours {
		return
	}
	rep.Trigger = reportpb.Trigger_TRIGGER_UNEXPECTED_QUIT
	if err := r.keep(&rep); err != nil {
		r.Bug()
		return
	}
	if err := s.remove(pendingFile); err != nil {
		r.Bug()
	}
}

func (r *Recorder) save() {
	r.mu.Lock()
	dirty := r.dirty
	r.dirty = false
	r.mu.Unlock()
	if !dirty {
		return
	}
	if rep := r.snapshot(); rep != nil {
		r.mu.Lock()
		first := !r.factsGiven
		r.mu.Unlock()
		if first && r.cfg.EnvironmentNow != nil {
			rep.Environment = r.cfg.EnvironmentNow()
		}
		err := r.writing(rep.GetInstallId(), func(s store) error { return s.setMessage(pendingFile, rep) })
		if err != nil {
			r.Bug()
		}
	}
	r.saveOnboarding()
}

func (r *Recorder) saveOnboarding() {
	r.mu.Lock()
	ever, demo, id := r.ever, r.demo, r.id
	r.mu.Unlock()
	if ever == nil {
		return
	}
	err := r.writing(id, func(s store) error {
		if err := s.setMessage(onboardingFile, ever); err != nil {
			return err
		}
		if ever.DemoSeconds == nil {
			return nil
		}
		return s.write(demoFile, []byte(demo.String()+"\n"))
	})
	if err != nil {
		r.Bug()
	}
}

func (r *Recorder) flush(ctx context.Context) {
	if r.cfg.Send == nil {
		return
	}
	r.sending.Lock()
	defer r.sending.Unlock()
	now := r.cfg.Now()
	if now.Before(r.retryAt) {
		return
	}
	sent, later := sendQueue(ctx, r.store(), r.cfg.Send, now, r.sharingAs, r.Bug)
	if sent > 0 {
		r.wait = 0
	}
	if later {
		r.wait = min(max(r.wait*2, firstWait), lastWait)
		r.retryAt = now.Add(r.wait)
	}
}

func sendQueue(ctx context.Context, s store, send Sender, now time.Time, sharingAs func(id []byte) bool, bug func()) (sent int, later bool) {
	if err := s.requeueStale(now); err != nil {
		bug()
	}
	names, err := s.queue()
	if err != nil {
		bug()
		return sent, false
	}
	for _, name := range names {
		file := filepath.Join(queueDir, name)
		if now.Sub(queuedAt(name)) > keepFor {
			if err := s.remove(file); err != nil {
				bug()
			}
			continue
		}
		claimed, ok := s.claim(name, now)
		if !ok {
			continue
		}
		var rep reportpb.Report
		if err := s.message(claimed, &rep); err != nil {
			bug()
			if err := s.remove(claimed); err != nil {
				return sent, false
			}
			continue
		}
		if !sharingAs(rep.GetInstallId()) {
			_ = s.unclaim(claimed, name)
			return sent, false
		}
		err := send.Send(ctx, &rep)
		if errors.Is(err, ErrTryLater) {
			if err := s.unclaim(claimed, name); err != nil {
				bug()
			}
			return sent, true
		}
		if err != nil {
			bug()
		}
		if err := s.remove(claimed); err != nil {
			bug()
			return sent, false
		}
		sent++
	}
	return sent, false
}

func SendQueued(ctx context.Context, cfg Config) int {
	cfg = cfg.withDefaults()
	if cfg.Send == nil {
		return 0
	}
	s := store{fs: cfg.Files, dir: cfg.Dir}
	id, ok, err := s.read(idFile)
	if err != nil || !ok || len(id) != 16 {
		return 0
	}
	sent, _ := sendQueue(ctx, s, cfg.Send, cfg.Now(), func(of []byte) bool { return bytes.Equal(of, id) }, func() {})
	return sent
}

func (r *Recorder) Close(ctx context.Context, env *reportpb.Environment) {
	if r == nil || r.stop == nil {
		return
	}
	r.stop()
	select {
	case <-r.done:
	case <-ctx.Done():
		return
	}
	r.makeAndKeepWith(ctx, reportpb.Trigger_TRIGGER_QUIT, func(context.Context) *reportpb.Environment { return env })
}

func (r *Recorder) Sends() bool {
	return r != nil && r.cfg.Send != nil && r.Sharing()
}
