package git

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

func (r *repo) Fetch(ctx context.Context, remote string, specs ...Refspec) Op[Event, struct{}] {
	o := newOp[struct{}]()
	if err := optionLike(remote); err != nil {
		o.Finish(struct{}{}, err)
		return o
	}
	args := []string{"fetch", "--progress", "--no-tags", "--no-write-fetch-head", "--end-of-options", remote}
	for _, s := range specs {
		spec := s.Src
		if s.Dst != "" {
			spec += ":" + string(s.Dst)
		}
		if s.Force {
			spec = "+" + spec
		}
		args = append(args, spec)
	}
	fetch := func() (*running, error) {
		cmd, err := gitcmd.SpawnFetch(r.fsys, r.top, args...)
		if err != nil {
			return nil, err
		}
		return startSpawned(ctx, cmd, progressOrOutput(o.Emit))
	}
	run, err := fetch()
	if err != nil {
		o.Finish(struct{}{}, err)
		return o
	}
	crash.Go("git: fetch", func() {
		err := run.wait(ctx)
		out := run.lines.output()
		if err != nil && ctx.Err() == nil && gitcmd.SawFailure(r.fsys, out) {
			if again, serr := fetch(); serr == nil {
				err = again.wait(ctx)
				out = again.lines.output()
			}
		}
		switch {
		case err == nil:
			o.Finish(struct{}{}, nil)
		case ctx.Err() != nil:
			o.Finish(struct{}{}, ctx.Err())
		default:
			o.Finish(struct{}{}, failure(err, out))
		}
	})
	return o
}

func (r *repo) SetUpstream(ctx context.Context, branch, remote string, merge Ref) error {
	if err := optionLike(remote); err != nil {
		return err
	}
	if _, err := r.read(ctx, "config", "branch."+branch+".remote", remote); err != nil {
		return err
	}
	_, err := r.read(ctx, "config", "branch."+branch+".merge", string(merge))
	return err
}

func (r *repo) CreateRemote(ctx context.Context, name, url string) error {
	if err := optionLike(name, url); err != nil {
		return err
	}
	_, err := r.read(ctx, "remote", "add", "--end-of-options", name, url)
	return err
}

func (r *repo) SaveIdentity(ctx context.Context, name, email string) error {
	for _, s := range [][2]string{{"user.name", name}, {"user.email", email}} {
		if _, err := r.read(ctx, "config", "--global", "--replace-all", "--end-of-options", s[0], s[1]); err != nil {
			return err
		}
	}
	return nil
}

func optionLike(names ...string) error {
	for _, n := range names {
		if strings.HasPrefix(n, "-") {
			return fmt.Errorf("%q: %w", n, ErrOptionLike)
		}
	}
	return nil
}

func progressOrOutput(emit func(Event)) func(string) {
	return func(l string) {
		if p, ok := parseProgress(l); ok {
			emit(p)
			return
		}
		emit(Output{Text: l})
	}
}

var progressRe = regexp.MustCompile(`^(?:remote: )?([A-Z][A-Za-z ]+?):\s+(\d+)% \((\d+)/(\d+)\)`)

func parseProgress(line string) (Progress, bool) {
	m := progressRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return Progress{}, false
	}
	p := Progress{Phase: m[1], Line: line}
	p.Percent, _ = strconv.Atoi(m[2])
	p.Done, _ = strconv.ParseInt(m[3], 10, 64)
	p.Total, _ = strconv.ParseInt(m[4], 10, 64)
	return p, true
}

func pushArgs(p PushRequest, extra ...string) []string {
	args := gitcmd.HooksArgs(p.HooksPath)
	args = append(args, "push")
	args = append(args, extra...)
	if p.NoVerify {
		args = append(args, "--no-verify")
	}
	dst := "refs/heads/" + p.Branch
	switch {
	case p.Lease != "":
		args = append(args, "--force-with-lease="+dst+":"+string(p.Lease))
	case p.LeaseAny:
		args = append(args, "--force-with-lease="+dst)
	}
	return append(args, "--end-of-options", p.Remote, string(p.Commit)+":"+dst)
}

func (r *repo) Push(ctx context.Context, p PushRequest) Op[Event, PushResult] {
	o := newOp[PushResult]()
	if err := optionLike(p.Remote); err != nil {
		o.Finish(PushResult{}, err)
		return o
	}
	steps := &pushSteps{emit: o.Emit}
	push := func() (*running, error) {
		cmd := gitcmd.Push(r.fsys, r.top, pushArgs(p, "--progress")...)
		cmd.Env = append(cmd.Env, "GIT_LFS_FORCE_PROGRESS=1")
		return start(ctx, cmd, progressOrOutput(o.Emit), steps.event)
	}
	run, err := push()
	if err != nil {
		o.Finish(PushResult{}, err)
		return o
	}
	steps.begin(StepConnect, time.Now())
	crash.Go("git: push", func() {
		err := run.wait(ctx)
		out := run.lines.output()
		if err != nil && ctx.Err() == nil && gitcmd.SawFailure(r.fsys, out) {
			if again, serr := push(); serr == nil {
				err = again.wait(ctx)
				out = again.lines.output()
			}
		}
		res := PushResult{Sent: sentBytes(out)}
		res.Steps = steps.end(time.Now())
		switch {
		case err == nil:
			o.Finish(res, nil)
		case ctx.Err() != nil:
			o.Finish(res, ctx.Err())
		default:
			o.Finish(res, pushError(err, out, steps))
		}
	})
	return o
}

func pushError(err error, out string, steps *pushSteps) error {
	if code := steps.hookCode(); code != 0 {
		return &HookError{Hook: "pre-push", Code: code, Output: out}
	}
	if rej, ok := ReadRejection(out); ok {
		return rej
	}
	return failure(err, out)
}

func (r *repo) RemoteURLs(ctx context.Context, remote string) (push, fetch string, err error) {
	if err := optionLike(remote); err != nil {
		return "", "", err
	}
	if push, err = r.read(ctx, "remote", "get-url", "--push", "--", remote); err != nil {
		return "", "", err
	}
	if fetch, err = r.read(ctx, "remote", "get-url", "--", remote); err != nil {
		return "", "", err
	}
	return strings.TrimSpace(push), strings.TrimSpace(fetch), nil
}

func (r *repo) RemoteHead(ctx context.Context, remote, branch string) (Oid, error) {
	if err := optionLike(remote); err != nil {
		return "", err
	}
	if err := optionLike(branch); err != nil {
		return "", err
	}
	ref := "refs/heads/" + branch
	cmd, err := gitcmd.SpawnFetch(r.fsys, r.top, "ls-remote", "--heads", "--end-of-options", remote, ref)
	if err != nil {
		return "", err
	}
	run, err := startSpawned(ctx, cmd, nil)
	if err != nil {
		return "", err
	}
	err = run.wait(ctx)
	out := run.lines.output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", failure(err, out)
	}
	for _, l := range strings.Split(out, "\n") {
		if oid, name, ok := strings.Cut(strings.TrimSpace(l), "\t"); ok && name == ref {
			return Oid(oid), nil
		}
	}
	return "", nil
}

func (r *repo) CanPush(ctx context.Context, p PushRequest) error {
	if err := optionLike(p.Remote); err != nil {
		return err
	}
	args := pushArgs(PushRequest{Remote: p.Remote, Commit: p.Commit, Branch: p.Branch, Lease: p.Lease, LeaseAny: p.LeaseAny}, "--dry-run", "--porcelain", "--no-verify")
	dry := func() (*running, error) {
		cmd, err := gitcmd.SpawnFetch(r.fsys, r.top, args...)
		if err != nil {
			return nil, err
		}
		return startSpawned(ctx, cmd, nil)
	}
	run, err := dry()
	if err != nil {
		return err
	}
	err = run.wait(ctx)
	out := run.lines.output()
	if err != nil && ctx.Err() == nil && gitcmd.SawFailure(r.fsys, out) {
		if again, serr := dry(); serr == nil {
			err = again.wait(ctx)
			out = again.lines.output()
		}
	}
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	}
	if rej, ok := ReadRejection(out); ok {
		return rej
	}
	return failure(err, out)
}

var sentRe = regexp.MustCompile(`(?m)^Writing objects: 100% \(\d+/\d+\), ([\d.]+) (bytes|KiB|MiB|GiB)`)

func sentBytes(out string) int64 {
	m := sentRe.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	unit := map[string]float64{"bytes": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30}[m[2]]
	return int64(n * unit)
}

type child struct {
	sid string
	id  int
}

type pushSteps struct {
	emit func(Event)

	mu               sync.Mutex
	steps            []StepTime
	hook, pack       child
	hasHook, hasPack bool
	code             int
}

func (p *pushSteps) begin(step PushStep, at time.Time) {
	p.mu.Lock()
	if slices.ContainsFunc(p.steps, func(s StepTime) bool { return s.Step == step }) {
		p.mu.Unlock()
		return
	}
	if n := len(p.steps); n > 0 {
		if at.Before(p.steps[n-1].Start) {
			at = p.steps[n-1].Start
		}
		p.steps[n-1].End = at
	}
	p.steps = append(p.steps, StepTime{Step: step, Start: at})
	p.mu.Unlock()
	p.emit(StepStarted{Step: step, At: at})
}

func (p *pushSteps) end(at time.Time) []StepTime {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(p.steps); n > 0 {
		if at.Before(p.steps[n-1].Start) {
			at = p.steps[n-1].Start
		}
		p.steps[n-1].End = at
	}
	return slices.Clone(p.steps)
}

func (p *pushSteps) hookCode() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.code
}

func (p *pushSteps) event(e traceEvent) {
	switch e.Event {
	case "child_start":
		switch {
		case e.Class == "hook" && e.HookName == "pre-push":
			p.mu.Lock()
			p.hook, p.hasHook = child{e.SID, e.ChildID}, true
			p.mu.Unlock()
			p.begin(StepPrePush, e.at())
			p.emit(HookStarted{Hook: "pre-push", At: e.at()})
		case slices.Contains(e.Argv, "pack-objects"):
			p.mu.Lock()
			p.pack, p.hasPack = child{e.SID, e.ChildID}, true
			p.mu.Unlock()
		}
	case "child_exit":
		c := child{e.SID, e.ChildID}
		p.mu.Lock()
		hook := p.hasHook && c == p.hook
		pack := p.hasPack && c == p.pack
		if hook {
			p.hasHook, p.code = false, e.Code
		}
		if pack {
			p.hasPack = false
		}
		p.mu.Unlock()
		switch {
		case hook:
			p.emit(HookEnded{Hook: "pre-push", Code: e.Code, At: e.at()})
		case pack && e.Code == 0:
			p.begin(StepRemote, e.at())
		}
	case "region_enter":
		if e.Label == "push_refs" {
			p.begin(StepSend, e.at())
		}
	}
}
