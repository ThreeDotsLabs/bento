package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type setupRun struct {
	id     core.ID
	ctx    context.Context
	cancel context.CancelFunc
	wake   chan wakeMsg

	mu     sync.Mutex
	live   remenv.SetupLive
	shown  time.Time
	called string
}

type wakeMsg struct {
	linesRun     bool
	lingerAnyway bool
	docker       remenv.DockerAnswer
	asRoot       bool
	skip         bool
}

func (a *App) RemEnvSetupLive(id core.ID) (remenv.SetupLive, bool) {
	r := a.remEnvsState().setups[id]
	if r == nil {
		return remenv.SetupLive{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.live, true
}

func (a *App) RemEnvTabShown(id core.ID) {
	if r := a.remEnvsState().setups[id]; r != nil {
		r.mu.Lock()
		r.shown = a.now()
		r.mu.Unlock()
	}
}

func (a *App) RemEnvUseDocker(id core.ID, answer remenv.DockerAnswer) {
	h, ok := a.State.RemEnv(id)
	if !ok {
		return
	}
	ch := h.Choice
	ch.Docker = answer
	_ = a.Dispatch(a.now(), core.SetRemEnvChoice{ID: id, Choice: ch})
	if r := a.remEnvsState().setups[id]; r != nil {
		r.poke(wakeMsg{docker: answer})
	}
}

func (a *App) RunRemEnvAsRoot(id core.ID) {
	if r := a.remEnvsState().setups[id]; r != nil {
		r.poke(wakeMsg{asRoot: true})
	}
}

func (a *App) RemEnvCheckAgain(id core.ID) {
	if r := a.remEnvsState().setups[id]; r != nil {
		r.poke(wakeMsg{})
		return
	}
	a.RelookRemEnv(id)
}

func (a *App) SkipRemEnvSignIn(id core.ID) {
	if r := a.remEnvsState().setups[id]; r != nil {
		r.poke(wakeMsg{skip: true})
	}
}

func (a *App) pokeSetupSignedIn(account core.ID, place core.SignInPlace) {
	id, remote := place.RemEnv()
	if !remote || !a.State.SignedIn(account, place) {
		return
	}
	if r := a.remEnvsState().setups[id]; r != nil {
		r.poke(wakeMsg{})
	}
}

func (a *App) RemEnvGoOnAnyway(id core.ID) {
	if h, ok := a.State.RemEnv(id); ok {
		ch := h.Choice
		ch.LingerAnyway = true
		a.apply(a.now(), core.SetRemEnvChoice{ID: id, Choice: ch})
	}
	if r := a.remEnvsState().setups[id]; r != nil {
		r.poke(wakeMsg{lingerAnyway: true})
	}
}

func (r *setupRun) poke(m wakeMsg) {
	select {
	case r.wake <- m:
	default:
	}
}

func (a *App) StopRemEnvSetup(id core.ID) {
	if r := a.remEnvsState().setups[id]; r != nil {
		r.cancel()
	}
}

func (a *App) RelookRemEnv(id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil {
		return
	}
	link, now := a.RemEnvs.Link, a.now()
	live := a.remEnvLive(id)
	live.Reading = true
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		f, err := link.Look(ctx, h.Name, h.Target, now)
		a.post(func() {
			live.Reading = false
			if err != nil {
				live.Problem, live.ProblemOutput = err.Error(), remenv.OutputOf(err)
				return
			}
			live.Problem, live.ProblemOutput = "", ""
			_ = a.Dispatch(a.now(), core.SetRemEnvFacts{ID: id, Facts: f})
		})
	})
}

func (a *App) startSetup(now time.Time, id core.ID) {
	hr := a.remEnvsState()
	if r := hr.setups[id]; r != nil {
		r.poke(wakeMsg{})
		return
	}
	h, ok := a.State.RemEnv(id)
	if !ok {
		return
	}
	if a.RemEnvs.Link == nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "bento can't set up " + h.Name, Body: "This bento reaches no remote environment: it was built without ssh."}})
		return
	}
	carried := a.RemEnvCarried(h.Facts.Arch)
	useAccount := a.State.RemEnvSetupUse(carried.Revision)
	plan := remenv.PlanUsing(h.Name, h.Facts, carried, h.Choice, now, useAccount)
	if plan.Waits != "" {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Set Up " + h.Name + " waits", Body: plan.Waits + "."}})
		return
	}
	setup := freshSetup(h.Setup, plan, now)
	ctx, cancel := context.WithCancel(context.Background())
	r := &setupRun{id: id, ctx: ctx, cancel: cancel, wake: make(chan wakeMsg, 1)}
	hr.setups[id] = r
	a.apply(now, core.SetRemEnvSetup{ID: id, Setup: setup})
	keys := a.remEnvKeyBindings(a.tickedKeyAccounts(h))
	for _, b := range keys {
		if b.account.Project() && !b.allowed {
			if sp, ok := a.State.Space(b.account.SpaceID); ok {
				if sc, has := keyScript(a.Files, sp, b.account); has {
					a.withScript(now, sp, sc, "Handing its key over to "+h.Name, "", func(time.Time, bool) {})
				}
			}
		}
	}
	crash.Go("setting up a remote environment", func() { a.runSetup(r, h, setup, keys, useAccount) })
}

func freshSetup(was core.RemEnvSetup, p remenv.Plan, now time.Time) core.RemEnvSetup {
	names := []struct{ id, name string }{
		{core.RemEnvStepServer, p.Server.RunName()},
		{core.RemEnvStepDocker, p.Docker.RunName()},
		{core.RemEnvStepSandbox, p.Sandbox.RunName()},
		{core.RemEnvStepSignIn, p.SignIn.Title},
		{core.RemEnvStepImage, remenv.ImageStepName},
	}
	out := core.RemEnvSetup{State: core.SetupRunning, Began: now}
	for _, n := range names {
		st := core.RemEnvStep{ID: n.id, Name: n.name, State: core.StepTodo}
		for _, w := range was.Steps {
			if w.ID == n.id && w.State == core.StepDone {
				st = w
			}
		}
		out.Steps = append(out.Steps, st)
	}
	return out
}

func (a *App) runSetup(r *setupRun, h core.RemEnv, setup core.RemEnvSetup, keys []keyBinding, useAccount remenv.UseAccount) {
	setup.Steps = append([]core.RemEnvStep(nil), setup.Steps...)
	link := a.RemEnvs.Link
	s := &setupDoing{a: a, r: r, h: h, setup: setup, link: link, keys: keys, useAccount: useAccount}
	s.answer = h.Docker
	if s.answer == "" {
		s.answer = s.plan().Docker.Picked
	}
	defer func() {
		s.dropAPI()
		r.cancel()
		a.post(func() {
			if a.remEnvsState().setups[r.id] == r {
				delete(a.remEnvsState().setups, r.id)
			}
		})
	}()
	s.startFacts()
	for _, st := range []struct {
		id string
		do func() error
	}{
		{core.RemEnvStepServer, s.server},
		{core.RemEnvStepDocker, s.docker},
		{core.RemEnvStepSandbox, s.sandbox},
		{core.RemEnvStepSignIn, s.signIn},
		{core.RemEnvStepImage, s.image},
	} {
		if s.step(st.id).State == core.StepDone {
			continue
		}
		s.begin(st.id)
		if st.id != core.RemEnvStepServer {
			if err := s.connect(); err != nil {
				a.countSetupEnded(setupAt(setupFailedAt, st.id), err)
				s.fail(st.id, err)
				return
			}
		}
		err := st.do()
		if r.ctx.Err() != nil {
			a.countSetupEnded(setupAt(setupStoppedAt, st.id), nil)
			s.stopped()
			return
		}
		if err != nil {
			a.countSetupEnded(setupAt(setupFailedAt, st.id), err)
			s.fail(st.id, err)
			return
		}
		s.done(st.id, s.notes[st.id])
	}
	a.countSetupEnded(func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.Done++ }, nil)
	s.finish()
}

type setupDoing struct {
	sent          remenv.SentServer
	a             *App
	r             *setupRun
	h             core.RemEnv
	link          remenv.Link
	setup         core.RemEnvSetup
	api           remenv.API
	release       func()
	rev           uint64
	version       semver.Version
	answer        remenv.DockerAnswer
	keys          []keyBinding
	handed        []core.ID
	useAccount    remenv.UseAccount
	install       string
	woke          time.Time
	notes         map[string]string
	dockerSaid    []string
	joined        bool
	stoppedServer bool
	waited        map[string]bool
}

func usualSetup(id string) string { return "setup:" + id }

func (s *setupDoing) note(id, text string) {
	if s.notes == nil {
		s.notes = map[string]string{}
	}
	s.notes[id] = text
}

func (s *setupDoing) step(id string) *core.RemEnvStep {
	for i := range s.setup.Steps {
		if s.setup.Steps[i].ID == id {
			return &s.setup.Steps[i]
		}
	}
	return &core.RemEnvStep{}
}

func (s *setupDoing) wake(last bool) {
	if !last && time.Since(s.woke) < 100*time.Millisecond {
		return
	}
	s.woke = time.Now()
	s.a.post(func() {})
}

func (s *setupDoing) post() {
	setup := s.setup
	setup.Steps = append([]core.RemEnvStep(nil), s.setup.Steps...)
	rev, version, docker, install, id, sent := s.rev, s.version, s.answer, s.install, s.r.id, s.sent
	handed := slices.Clone(s.handed)
	s.a.post(func() {
		_ = s.a.Dispatch(s.a.now(), core.SetRemEnvSetup{ID: id, Setup: setup, Revision: rev, Version: version, Docker: docker, InstallID: install, Sent: sent})
		for _, acc := range handed {
			_ = s.a.Dispatch(s.a.now(), core.SetRemEnvKey{ID: id, Account: acc, Held: true})
		}
	})
}

func (s *setupDoing) begin(id string) {
	st := s.step(id)
	st.State, st.Began, st.Detail, st.Output, st.ServerOlder = core.StepNow, s.a.now(), "", "", ""
	st.Typical = s.a.usual().Typical(string(s.h.ID), usualSetup(id))
	st.Forecast = s.a.usual().Forecast(string(s.h.ID), usualSetup(id), st.Began)
	s.setup.State = core.SetupRunning
	s.post()
}

func (s *setupDoing) done(id, detail string) {
	st := s.step(id)
	if st.State == core.StepDone {
		return
	}
	st.State, st.Took = core.StepDone, s.a.now().Sub(st.Began)
	if !s.waited[id] {
		s.a.usual().Add(string(s.h.ID), usualSetup(id), st.Took, s.a.now())
	}
	if detail != "" {
		st.Detail = detail
	} else {
		st.Detail = ""
	}
	s.post()
}

func (s *setupDoing) olderLine() string {
	c := s.a.RemEnvCarried(s.h.Facts.Arch)
	if s.rev == 0 || c.Missing != "" || c.Revision <= s.rev {
		return ""
	}
	return remenv.OlderServer(s.rev, c.Revision)
}

func (s *setupDoing) fail(id string, err error) {
	st := s.step(id)
	st.State, st.Took = core.StepFailed, s.a.now().Sub(st.Began)
	st.Detail = errLine(err)
	st.Output = ""
	if st.Detail != strings.TrimSpace(err.Error()) {
		st.Output = err.Error()
	}
	var pe *remenv.ProbeError
	var f *remenv.Failed
	body := ""
	switch {
	case errors.As(err, &pe):
		st.Detail = "failed at: " + pe.Text
		st.Output = cmp.Or(pe.Printed, pe.Why)
		if said := remenv.ProbeSaid(st.Output, s.answer, s.h.Name); said != "" {
			body = st.Detail + ". " + said
		}
	case errors.As(err, &f):
		st.Detail = (&remenv.Failed{Sentence: sentenceOn(f.Sentence, s.h.Name), By: f.By, Line: f.Line, Ended: f.Ended}).Error()
		st.Output = f.Output
	default:
		if f := remenv.FailedOfWords(st.Detail); f.By != "" {
			st.Detail = (&remenv.Failed{Sentence: sentenceOn(f.Sentence, s.h.Name), By: f.By, Line: f.Line}).Error()
		}
	}
	if id == core.RemEnvStepDocker {
		s.r.mu.Lock()
		if said := strings.Join(s.dockerSaid, "\n"); said != "" {
			st.Output = said + "\n" + cmp.Or(st.Output, err.Error())
		}
		s.r.mu.Unlock()
	}
	if id == core.RemEnvStepImage {
		st.ServerOlder = s.olderLine()
	}
	s.setup.State = core.SetupFailed
	s.post()
	s.call(fmt.Sprintf("%s: %s failed", s.h.Name, st.Name), cmp.Or(body, st.Detail))
}

func waitBody(step int, detail string) string {
	for _, said := range []string{"waits for you: ", "waits for an admin of "} {
		if rest, ok := strings.CutPrefix(detail, said); ok {
			detail = rest
			if said != "waits for you: " {
				detail = "an admin of " + rest
			}
			break
		}
	}
	return fmt.Sprintf("Step %d: %s", step, detail)
}

func (s *setupDoing) stopped() {
	s.setup.Stop()
	s.post()
}

func (s *setupDoing) wait(id, detail string, recheck, look bool) (wakeMsg, error) {
	st := s.step(id)
	st.State, st.Detail = core.StepWaits, detail
	if s.waited == nil {
		s.waited = map[string]bool{}
	}
	s.waited[id] = true
	s.setup.State = core.SetupWaits
	s.post()
	s.call(s.h.Name+" waits for you", waitBody(stepNumber(id), detail))
	every := s.a.RemEnvs.RecheckEvery
	if every == 0 {
		every = 3 * time.Second
	}
	if !recheck {
		every = s.a.RemEnvs.LookEvery
		if every == 0 {
			every = 10 * time.Second
		}
	}
	var tick <-chan time.Time
	if recheck || look {
		t := time.NewTicker(every)
		defer t.Stop()
		tick = t.C
		s.setNext(s.a.now().Add(every))
	}
	defer s.setNext(time.Time{})
	for {
		select {
		case <-s.r.ctx.Done():
			return wakeMsg{}, s.r.ctx.Err()
		case m := <-s.r.wake:
			s.r.mu.Lock()
			s.r.called = ""
			s.r.mu.Unlock()
			if m.linesRun {
				s.r.mu.Lock()
				s.r.live.LinesRun = true
				s.r.mu.Unlock()
			}
			st.State = core.StepNow
			s.setup.State = core.SetupRunning
			s.post()
			return m, nil
		case <-tick:
			now := s.a.now()
			s.setNext(now.Add(every))
			s.r.mu.Lock()
			shown := now.Sub(s.r.shown) <= 2*every
			s.r.mu.Unlock()
			if recheck || shown {
				return wakeMsg{}, nil
			}
		}
	}
}

func (s *setupDoing) setNext(t time.Time) {
	s.r.mu.Lock()
	s.r.live.Waiting.Next = t
	s.r.mu.Unlock()
	s.wake(true)
}

func stepNumber(id string) int {
	switch id {
	case core.RemEnvStepServer:
		return 1
	case core.RemEnvStepDocker:
		return 2
	case core.RemEnvStepSandbox:
		return 3
	case core.RemEnvStepImage:
		return 5
	}
	return 4
}

func (s *setupDoing) call(title, body string) {
	said := title + "\n" + body
	s.r.mu.Lock()
	again := said == s.r.called
	s.r.mu.Unlock()
	if again {
		return
	}
	id, name := s.r.id, s.h.Name
	s.a.post(func() {
		if tab, ok := s.a.State.ActiveTab(); ok && tab.Kind() == core.PaneRemEnv && tab.Panes[0].ShowsRemEnv == id {
			return
		}
		s.r.mu.Lock()
		s.r.called = said
		s.r.mu.Unlock()
		s.a.apply(s.a.now(), core.AddNotice{Notice: core.Notice{Kind: core.RemEnvSetupKind, RemEnvID: id, Title: title, Body: body,
			Open: core.OpenRemEnv{ID: id}, OpenLabel: "Open " + name}})
	})
}

func (s *setupDoing) look() (remenv.Facts, error) {
	ctx, cancel := context.WithTimeout(s.r.ctx, 2*time.Minute)
	defer cancel()
	f, err := s.link.Look(ctx, s.h.Name, s.h.Target, s.a.now())
	if err != nil {
		return f, err
	}
	s.h.Facts = f
	id := s.r.id
	s.a.post(func() { _ = s.a.Dispatch(s.a.now(), core.SetRemEnvFacts{ID: id, Facts: f}) })
	return f, nil
}

func (s *setupDoing) startFacts() {
	looked := false
	if s.h.Facts.OlderLook() {
		_, err := s.look()
		looked = err == nil
	}
	p := s.plan()
	redo := false
	if st := s.step(core.RemEnvStepDocker); st.State == core.StepDone && p.Docker.Lines != nil {
		st.State, st.Detail, st.Took = core.StepTodo, "", 0
		redo = true
	}
	if !looked && !redo {
		return
	}
	for _, n := range freshSetup(core.RemEnvSetup{}, p, s.setup.Began).Steps {
		if st := s.step(n.ID); st.State != core.StepDone {
			st.Name = n.Name
		}
	}
	s.post()
}

func (s *setupDoing) plan() remenv.Plan {
	return remenv.PlanUsing(s.h.Name, s.h.Facts, s.a.RemEnvCarriedOff(s.h.Facts.Arch), s.h.Choice, s.a.now(), s.useAccount)
}

func (s *setupDoing) server() error {
	p := s.plan()
	switch p.Server.Case {
	case remenv.ServerSame, remenv.ServerNewer:
		s.rev, s.version = s.h.Facts.Server.Newest(), semver.Version{}
		s.note(core.RemEnvStepServer, p.Server.Note)
	case remenv.ServerCantRun, remenv.ServerMissing:
		return errors.New(p.Server.Note)
	default:
		b, err := s.a.carriedBuild(s.h.Facts.Arch)
		if err != nil {
			return err
		}
		b.Under = p.Server.Under
		res, err := s.link.Install(s.r.ctx, s.h.Name, s.h.Target, b, s.a.RemEnvs.MacName, func(sent remenv.Sent) {
			s.r.mu.Lock()
			s.r.live.Sent = sent
			s.r.mu.Unlock()
			s.wake(sent.Checking)
		})
		if err != nil {
			return err
		}
		s.rev, s.version = b.Revision, b.ServerVersion
		s.sent = remenv.SentServer{Revision: b.Revision, SHA256: b.SHA256, Signed: b.Signed}
		s.note(core.RemEnvStepServer, remenv.SentNote(b.Signed))
		for res.Linger == "refused" && !s.h.Choice.LingerAnyway {
			s.step(core.RemEnvStepServer).Output = res.LingerWhy
			m, err := s.wait(core.RemEnvStepServer, s.h.Name+" ends this account's programs at logout", false, false)
			if err != nil {
				return err
			}
			if m.lingerAnyway {
				s.h.Choice.LingerAnyway = true
				break
			}
			f, err := s.look()
			if err != nil {
				return err
			}
			if f.Linger {
				res.Linger = "on"
			}
		}
	}
	return s.connect()
}

func (s *setupDoing) dropAPI() {
	if s.release != nil {
		s.release()
		s.api, s.release = nil, nil
		return
	}
	if s.api != nil {
		_ = s.api.Close()
		s.api = nil
	}
}

func (s *setupDoing) connect() error {
	if s.api != nil {
		return nil
	}
	if s.rev == 0 {
		s.rev = s.h.Revision
	}
	api, err := s.link.Connect(s.h.Name, s.h.Target, s.rev, s.h.Device)
	if err != nil {
		return err
	}
	hello, err := api.Hello(s.r.ctx)
	if err != nil {
		_ = api.Close()
		return remEnvServerSilent(s.h.Name, err)
	}
	if why, ok := remenvapi.Speaks(hello.Majors); !ok {
		_ = api.Close()
		return errors.New(why)
	}
	s.api = api
	s.rev, s.version, s.install = hello.Revision, hello.VersionOf(), hello.InstallID
	id, caps := s.r.id, hello.Capabilities
	s.a.post(func() { s.a.noteCaps(id, caps) })
	return nil
}

func (s *setupDoing) docker() error {
	joins := remenv.JoinsDockerGroup(s.h.Facts)
	for {
		p := s.plan()
		d := p.Docker
		if g := answerGrey(d); g != "" {
			return errors.New(g)
		}
		s.answer = d.Picked
		if d.Ticked {
			s.dropLines()
			if d.Picked == remenv.AnswerMachine && joins && !remenv.JoinsDockerGroup(s.h.Facts) {
				return s.joinedDocker()
			}
			return nil
		}
		if d.Lines != nil {
			shown, fresh := s.keepLines(*d.Lines)
			if fresh && shown.ForAdmin {
				s.askRootKey()
			}
			detail := "waits for you: " + shown.Count() + " to run with sudo"
			if shown.ForAdmin {
				detail = "waits for an admin of " + s.h.Name + ": " + shown.Count() + " to run as root"
			}
			s.r.mu.Lock()
			recheck := s.r.live.LinesRun
			s.r.mu.Unlock()
			m, err := s.wait(core.RemEnvStepDocker, detail, recheck, true)
			if err != nil {
				return err
			}
			if m.asRoot {
				s.runAsRoot()
			}
			if m.docker != "" {
				s.h.Choice.Docker = m.docker
				s.step(core.RemEnvStepDocker).Name = s.plan().Docker.RunName()
				s.post()
				continue
			}
			joined := remenv.JoinsDockerGroup(s.h.Facts)
			if err := s.lookAtLines(); err != nil {
				continue
			}
			if joined && !remenv.JoinsDockerGroup(s.h.Facts) {
				s.link.Close(s.r.ctx, s.h.Target)
				s.dropAPI()
			}
			if err := s.connect(); err != nil {
				return err
			}
			continue
		}
		s.dropLines()
		if d.Picked != remenv.AnswerAccount {
			return fmt.Errorf("the machine's Docker on %s doesn't answer this account", s.h.Name)
		}
		s.startUserBus()
		err := s.api.InstallDocker(s.r.ctx, remenv.DockerVersion, func(pr remenv.Progress) {
			s.r.mu.Lock()
			s.r.live.Progress = pr
			if n := len(s.dockerSaid); pr.Text != "" && (n == 0 || s.dockerSaid[n-1] != pr.Text) {
				s.dockerSaid = append(s.dockerSaid, pr.Text)
			}
			s.r.mu.Unlock()
			s.wake(pr.Total > 0 && pr.Done == pr.Total)
		})
		if err != nil {
			return err
		}
		f, err := s.look()
		if err != nil {
			return err
		}
		if !f.Docker.Account.Running {
			return fmt.Errorf("Docker in %s was installed but doesn't answer", remenv.Name(f.Account, s.h.Name))
		}
		return nil
	}
}

func (s *setupDoing) keepLines(l remenv.RootLines) (shown remenv.RootLines, fresh bool) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	w := &s.r.live.Waiting
	if w.Lines == nil || !coversKinds(*w.Lines, l) {
		*w = remenv.LinesWait{Lines: &l}
		fresh = true
	}
	w.Marks = remenv.Marks(*w.Lines, s.h.Facts, w.FailedAt)
	return *w.Lines, fresh
}

func (s *setupDoing) askRootKey() {
	ok := s.link.RootLogsIn(s.r.ctx, s.h.Name, s.h.Target)
	s.r.mu.Lock()
	s.r.live.Waiting.RootKey = ok
	s.r.mu.Unlock()
	s.wake(true)
}

func (s *setupDoing) runAsRoot() {
	s.r.mu.Lock()
	w := &s.r.live.Waiting
	if w.Lines == nil || !w.RootKey || w.RootRunning {
		s.r.mu.Unlock()
		return
	}
	left := w.Lines.Left(w.Marks)
	w.RootRunning, w.RootOut, w.RootErr, w.FailedAt = true, "", "", 0
	s.r.mu.Unlock()
	s.wake(true)
	err := s.link.RunAsRoot(s.r.ctx, s.h.Name, s.h.Target, left, func(b []byte) {
		s.r.mu.Lock()
		out := s.r.live.Waiting.RootOut + string(b)
		if len(out) > remenv.RootOutKept {
			out = out[len(out)-remenv.RootOutKept:]
		}
		s.r.live.Waiting.RootOut = out
		s.r.mu.Unlock()
		s.wake(false)
	})
	s.r.mu.Lock()
	w = &s.r.live.Waiting
	w.RootRunning = false
	if err != nil {
		w.RootErr = rootLinesStopped(s.h, w.RootOut, err)
	}
	if n := remenv.FailedLine(w.RootOut); n > 0 && n <= len(left.Lines) {
		for i, l := range w.Lines.Lines {
			if l.Command == left.Lines[n-1].Command {
				w.FailedAt = i + 1
			}
		}
	}
	s.r.mu.Unlock()
	s.wake(true)
}

func rootLinesStopped(h core.RemEnv, out string, err error) string {
	var ce *remenv.ConnectError
	var ke *remenv.ChangedKeyError
	var f *remenv.Failed
	if errors.As(err, &ce) || errors.As(err, &ke) || errors.As(err, &f) {
		return err.Error()
	}
	return remenv.RootStopped(h.Name, h.Target.AsRoot().Dest, out, err).Error()
}

func coversKinds(kept, l remenv.RootLines) bool {
	if kept.ForAdmin != l.ForAdmin {
		return false
	}
	for _, x := range l.Lines {
		if !slices.ContainsFunc(kept.Lines, func(k remenv.RootLine) bool { return k.Kind == x.Kind && k.Command == x.Command }) {
			return false
		}
	}
	return true
}

func (s *setupDoing) lookAtLines() error {
	s.r.mu.Lock()
	s.r.live.Waiting.Looking = true
	s.r.mu.Unlock()
	s.wake(true)
	_, err := s.look()
	s.r.mu.Lock()
	w := &s.r.live.Waiting
	w.Looking = false
	if err != nil {
		w.LookErr = err.Error()
	} else {
		w.LookErr, w.Checked = "", s.a.now()
		if w.Lines != nil {
			w.Marks = remenv.Marks(*w.Lines, s.h.Facts, w.FailedAt)
		}
	}
	s.r.mu.Unlock()
	s.wake(true)
	return err
}

func (s *setupDoing) dropLines() {
	s.r.mu.Lock()
	s.r.live.Waiting = remenv.LinesWait{}
	s.r.mu.Unlock()
}

func (s *setupDoing) joinedDocker() error {
	s.joined = true
	s.note(core.RemEnvStepDocker, s.h.Facts.Account+" in docker · Bento's server started again")
	if s.h.Facts.Systemd {
		return nil
	}
	return s.stopServer()
}

func (s *setupDoing) stopServer() error {
	if err := s.connect(); err != nil {
		return err
	}
	_ = s.api.StopServer(s.r.ctx)
	s.link.Close(s.r.ctx, s.h.Target)
	s.dropAPI()
	return nil
}

const settleTries = 5

func answerGrey(d remenv.DockerStep) string {
	for _, a := range d.Answers {
		if a.ID == d.Picked {
			return a.Grey
		}
	}
	return ""
}

func (s *setupDoing) sandbox() error {
	settle, asked := 0, false
	for {
		err := s.probe()
		var pe *remenv.ProbeError
		lacks := errors.As(err, &pe) && pe.Step == remenv.ProbeStepGroups
		ended := err != nil && s.api != nil && s.api.Ended()
		switch {
		case err == nil, !lacks && !ended:
			return err
		case s.joined && settle < settleTries:
			settle++
			if err := s.pause(); err != nil {
				return err
			}
		case ended && !asked:
			return err
		case ended:
			if err := s.pause(); err != nil {
				return err
			}
		case !s.h.Facts.Systemd && !s.stoppedServer:
			s.stoppedServer = true
			if err := s.stopServer(); err != nil {
				return err
			}
		default:
			asked = true
			if err := s.waitForRestart(pe); err != nil {
				return err
			}
		}
		if s.api != nil && s.api.Ended() {
			s.dropAPI()
		}
		if err := s.connect(); err != nil {
			return err
		}
	}
}

func (s *setupDoing) startUserBus() {
	if s.answer != remenv.AnswerAccount || !s.h.Facts.Systemd {
		return
	}
	_ = s.link.StartUserBus(s.r.ctx, s.h.Name, s.h.Target)
}

func (s *setupDoing) probe() error {
	s.startUserBus()
	dir := s.plan().Sandbox.Dir
	var uid uint32
	s.r.mu.Lock()
	s.r.live.Probe = nil
	s.r.mu.Unlock()
	err := s.api.Probe(s.r.ctx, dir, "1000:1000", s.answer, func(ps remenv.ProbeStep) {
		if ps.SandboxUID != 0 {
			uid = ps.SandboxUID
		}
		s.r.mu.Lock()
		s.r.live.Probe = append(s.r.live.Probe, ps)
		s.r.mu.Unlock()
		s.wake(true)
	})
	if err == nil {
		s.note(core.RemEnvStepSandbox, remenv.ProbeNote(uid, uint32(max(s.h.Facts.UID, 0))))
	}
	return err
}

func (s *setupDoing) pause() error {
	every := s.a.RemEnvs.RecheckEvery
	if every == 0 {
		every = 3 * time.Second
	}
	t := time.NewTimer(every)
	defer t.Stop()
	select {
	case <-s.r.ctx.Done():
		return s.r.ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *setupDoing) waitForRestart(pe *remenv.ProbeError) error {
	lines, ok := remenv.RestartLines(s.h.Facts)
	if !ok {
		return &remenv.ProbeError{Step: pe.Step, Text: remenv.StartedBeforeJoin(s.h.Name, s.h.Facts.Account), Why: pe.Why, Printed: pe.Printed}
	}
	detail := "waits for you: " + lines.Count() + " to run with sudo"
	if lines.ForAdmin {
		detail = "waits for an admin of " + s.h.Name + ": " + lines.Count() + " to run as root"
	}
	s.r.mu.Lock()
	recheck := s.r.live.LinesRun
	s.r.mu.Unlock()
	_, err := s.wait(core.RemEnvStepSandbox, detail, recheck, false)
	return err
}

func tokenMayGo(h core.RemEnv, c remenv.Carried, hello remenv.Hello) error {
	if h.InstallID != "" && hello.InstallID != h.InstallID {
		return fmt.Errorf("bento's server on %s says it is another install: no sign-in goes to it", h.Name)
	}
	if !c.Checks(hello) {
		return fmt.Errorf("bento's server on %s isn't the build this Mac carries and checked: no sign-in goes to it. Update it from its page first", h.Name)
	}
	return nil
}

func (s *setupDoing) signIn() error {
	if s.useAccount.SignIn {
		return s.signInPlan()
	}
	return s.handTicked()
}

func (s *setupDoing) signInPlan() error {
	acc, ok := s.planAccount()
	if !ok {
		return s.handTicked()
	}
	place := core.SignInOnRemEnv(s.h.ID)
	for {
		r, err := s.a.readRemEnvPlan(s.r.ctx, s.h, acc)
		if err != nil {
			if s.r.ctx.Err() != nil {
				return s.r.ctx.Err()
			}
			m, err2 := s.wait(core.RemEnvStepSignIn, "waits for you: bento couldn't read "+acc.Name+"'s sign-in ("+err.Error()+")", false, true)
			if err2 != nil {
				return err2
			}
			if m.skip {
				s.note(core.RemEnvStepSignIn, "skipped: an agent's start on "+s.h.Name+" asks for it")
				return s.handTicked()
			}
			continue
		}
		read := make(chan struct{})
		s.a.post(func() {
			r.At = s.a.now()
			_ = s.a.Dispatch(s.a.now(), core.ReportSignIn{AccountID: acc.ID, Place: place, Reading: r, Cause: core.SignInLooked})
			close(read)
		})
		select {
		case <-read:
		case <-s.r.ctx.Done():
			return s.r.ctx.Err()
		}
		if r.SignedIn {
			s.note(core.RemEnvStepSignIn, "signed in as "+r.Email)
			return s.handTicked()
		}
		m, err := s.wait(core.RemEnvStepSignIn, "waits for you: "+acc.Name+" isn't signed in", false, true)
		if err != nil {
			return err
		}
		if m.skip {
			s.note(core.RemEnvStepSignIn, "skipped: an agent's start on "+s.h.Name+" asks for it")
			return s.handTicked()
		}
	}
}

func (s *setupDoing) planAccount() (core.Account, bool) {
	got := make(chan core.Account, 1)
	s.a.post(func() {
		acc, ok := s.a.State.DefaultAccount(core.AgentClaude)
		if !ok || !acc.SignsInItself() {
			acc = core.Account{}
		}
		got <- acc
	})
	select {
	case acc := <-got:
		return acc, acc.ID != ""
	case <-s.r.ctx.Done():
		return core.Account{}, false
	}
}

func (s *setupDoing) handTicked() error {
	for _, b := range s.keys {
		acc := b.account
		if _, err := s.a.readRemEnvChatGPT(s.h.ID, acc.ID); chatgptAccount(acc) && errors.Is(err, errNoRemEnvChatGPT) {
			s.step(core.RemEnvStepSignIn).Detail = "signing " + s.h.Name + " in to " + acc.Name + ": your browser opens again, on this Mac"
			s.post()
		}
		if err := s.a.handKey(s.r.ctx, s.api, s.h, b); err != nil {
			return err
		}
		s.handed = append(s.handed, acc.ID)
	}
	return nil
}

func (s *setupDoing) image() error {
	s.r.mu.Lock()
	s.r.live.Progress = remenv.Progress{}
	s.r.mu.Unlock()
	built := s.a.buildingImage(s.h.ID)
	defer built()
	if err := s.serverFirst(); err != nil {
		return err
	}
	there, said := false, false
	err := s.api.PrepareImage(s.r.ctx, image.Tag(), image.Dockerfile(), s.answer, func(p remenv.Progress) {
		if !said && strings.HasSuffix(p.Text, " is there") {
			there = true
		}
		said = true
		live := remenv.Progress{Step: "image", Text: remenv.Line(p.Text, remenv.MaxDetail)}
		if done, total, ok := buildCount(p.Text); ok {
			live.Done, live.Total = int64(done), int64(total)
		}
		s.r.mu.Lock()
		if live.Total == 0 {
			live.Done, live.Total = s.r.live.Progress.Done, s.r.live.Progress.Total
		}
		s.r.live.Progress = live
		s.r.mu.Unlock()
		s.wake(false)
	})
	if err != nil {
		return err
	}
	if there {
		s.note(core.RemEnvStepImage, "already built")
	}
	return nil
}

const setupBuildingImage = "setting up: building the sandbox's image"

func (a *App) buildingImage(id core.ID) func() {
	st := a.remEnvsState()
	ch := make(chan struct{})
	st.mu.Lock()
	if st.imageBuilds == nil {
		st.imageBuilds = map[core.ID]chan struct{}{}
	}
	st.imageBuilds[id] = ch
	st.mu.Unlock()
	return func() {
		st.mu.Lock()
		if st.imageBuilds[id] == ch {
			delete(st.imageBuilds, id)
		}
		st.mu.Unlock()
		close(ch)
	}
}

func (a *App) setupBuildsImage(id core.ID) <-chan struct{} {
	st := a.remEnvsState()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.imageBuilds[id]
}

func (s *setupDoing) serverFirst() error {
	if s.api == nil {
		return nil
	}
	st := s.step(core.RemEnvStepImage)
	fresh, release, err := s.a.remEnvServerFirst(s.r.ctx, s.h, s.api, serverFirstSay{
		before: "before the setup built the sandbox's image",
		updating: func(to uint64, _ string) {
			st.Detail = fmt.Sprintf("updating bento's server to revision %d first", to)
			s.post()
		},
		notUpdated: func(why string) {
			st.Detail = "bento's server wasn't updated: " + notUpdatedWhy(why)
			s.post()
		},
	})
	if err != nil {
		return err
	}
	if fresh == s.api {
		return nil
	}
	s.dropAPI()
	s.api, s.release = fresh, release
	if hello, err := fresh.Hello(s.r.ctx); err == nil {
		s.rev, s.version, s.install = hello.Revision, hello.VersionOf(), hello.InstallID
	}
	st.Detail = ""
	return nil
}

func sentenceOn(sentence, name string) string {
	if sentence == "" || strings.Contains(sentence, name) {
		return sentence
	}
	return strings.TrimSuffix(sentence, ".") + " on " + name + "."
}

func (s *setupDoing) finish() {
	s.setup.State, s.setup.Ended = core.SetupDone, s.a.now()
	s.dropAPI()
	s.post()
	s.call(s.h.Name+" is ready", ReadyLine(s.h.Facts, s.answer))
}

func ReadyLine(f remenv.Facts, docker remenv.DockerAnswer) string {
	var parts []string
	switch docker {
	case remenv.AnswerAccount:
		v := f.Docker.Account.Version
		if v == "" {
			v = remenv.DockerVersion
		}
		parts = append(parts, "Docker "+shortVer(v)+" in this account")
	case remenv.AnswerMachine:
		parts = append(parts, "Docker "+shortVer(firstNonEmpty(f.Docker.Machine.Server, f.Docker.Machine.Version))+", the machine's")
	}
	return strings.Join(parts, " · ")
}

func shortVer(v string) string {
	p := strings.Split(v, ".")
	if len(p) > 2 {
		p = p[:2]
	}
	return strings.Join(p, ".")
}

func (a *App) carriedBuild(arch string) (remenv.Build, error) {
	if a.RemEnvs.Carried == nil {
		return remenv.Build{}, errors.New("this build of bento carries no server for remote environments")
	}
	return a.RemEnvs.Carried(arch)
}

func (a *App) RemEnvCarriedOff(arch string) remenv.Carried { return a.RemEnvCarried(arch) }

func (a *App) remEnvLive(id core.ID) *remenv.Live {
	h := a.remEnvsState()
	l := h.live[id]
	if l == nil {
		l = &remenv.Live{}
		h.live[id] = l
	}
	return l
}

func remEnvServerSilent(name string, err error) error {
	words := said.Of(err)
	if rest, ok := strings.CutPrefix(words, "bento's server "); ok {
		return &remEnvServerError{words: "bento's server on " + name + " " + rest, err: err}
	}
	head := "bento's server on " + name + " didn't answer"
	if rest, ok := strings.CutPrefix(words, "it didn't answer"); ok {
		return &remEnvServerError{words: head + rest + ".", err: err}
	}
	return &remEnvServerError{words: remenv.After(head, err), err: err}
}

type remEnvServerError struct {
	words string
	err   error
}

func (e *remEnvServerError) Error() string { return e.words }
func (e *remEnvServerError) Unwrap() error { return e.err }
