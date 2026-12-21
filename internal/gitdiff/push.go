package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Outgoing struct {
	Branch     string
	Head       string
	Target     Target
	Upstream   string
	Commits    []OutCommit
	Behind     int
	Incoming   []OutCommit
	RemoteHead string
	Uncounted  bool
	Stopped    Stopped
}

func (o Outgoing) Files() int   { return sumOut(o.Commits, func(c OutCommit) int { return c.Files }) }
func (o Outgoing) Added() int   { return sumOut(o.Commits, func(c OutCommit) int { return c.Added }) }
func (o Outgoing) Deleted() int { return sumOut(o.Commits, func(c OutCommit) int { return c.Deleted }) }

func sumOut(cs []OutCommit, f func(OutCommit) int) int {
	n := 0
	for _, c := range cs {
		n += f(c)
	}
	return n
}

type OutCommit struct {
	OID, Short string
	Subject    string
	Author     string
	When       time.Time
	Files      int
	Added      int
	Deleted    int
	Parents    []string
}

func ReadOutgoing(ctx context.Context, r git.Repo, t Target) (Outgoing, error) {
	return readOutgoingAt(ctx, r, t, "HEAD", true)
}

func ReadOutgoingList(ctx context.Context, r git.Repo, t Target) (Outgoing, error) {
	return readOutgoingAt(ctx, r, t, "HEAD", false)
}

func CountOutgoing(ctx context.Context, r git.Repo, list Outgoing) (Outgoing, error) {
	commits, err := outgoingCommits(git.Urgent(ctx), r, git.Oid(list.Head), git.Oid(list.RemoteHead), true)
	if err != nil {
		return Outgoing{}, err
	}
	list.Commits, list.Uncounted = commits, false
	return list, nil
}

func ReadOutgoingAt(ctx context.Context, r git.Repo, t Target, sha string) (Outgoing, error) {
	return readOutgoingAt(ctx, r, t, sha, true)
}

func readOutgoingAt(ctx context.Context, r git.Repo, t Target, at string, counts bool) (Outgoing, error) {
	ctx = git.Urgent(ctx)
	h, err := r.Head(ctx)
	if err != nil {
		return Outgoing{}, err
	}
	refs := []git.Ref{git.Ref(t.Ref())}
	if at != "HEAD" {
		refs = append(refs, git.Ref(at))
	}
	got, err := r.Resolve(ctx, refs...)
	if err != nil {
		return Outgoing{}, err
	}
	head := h.Oid
	if at != "HEAD" {
		head = got[git.Ref(at)]
	}
	if head == "" {
		return Outgoing{}, fmt.Errorf("no commit %s: %w", at, git.ErrNotFound)
	}
	branch := h.Branch
	if branch == "" {
		branch = "HEAD"
	}
	o := Outgoing{Branch: branch, Head: string(head), Target: t, Uncounted: !counts, Stopped: StoppedOf(h)}
	if remote := got[git.Ref(t.Ref())]; remote != "" {
		o.Upstream, o.RemoteHead = t.String(), string(remote)
	}
	if o.Commits, err = outgoingCommits(ctx, r, head, git.Oid(o.RemoteHead), counts); err != nil {
		return Outgoing{}, err
	}
	if o.Upstream != "" {
		if o.Incoming, err = incoming(ctx, r, head, git.Oid(o.RemoteHead)); err != nil {
			return Outgoing{}, err
		}
		o.Behind = len(o.Incoming)
	}
	return o, nil
}

func outgoingCommits(ctx context.Context, r git.History, head, upstream git.Oid, counts bool) ([]OutCommit, error) {
	q := git.LogQuery{Include: []git.Oid{head}, Files: counts}
	if upstream != "" {
		q.Exclude = []git.Oid{upstream}
	} else {
		q.ExcludeRefs = []string{"refs/remotes/"}
	}
	log, err := r.Log(ctx, q)
	if err != nil {
		return nil, err
	}
	return outCommits(log), nil
}

func Incoming(ctx context.Context, r git.Repo, head, upstream string) ([]OutCommit, error) {
	ids, err := resolve(git.Urgent(ctx), r, head, upstream)
	if err != nil {
		return nil, err
	}
	return incoming(git.Urgent(ctx), r, ids[0], ids[1])
}

func incoming(ctx context.Context, r git.History, head, upstream git.Oid) ([]OutCommit, error) {
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{upstream}, Exclude: []git.Oid{head}})
	if err != nil {
		return nil, err
	}
	return outCommits(log), nil
}

func outCommits(log []git.CommitInfo) []OutCommit {
	var commits []OutCommit
	for _, c := range log {
		oc := OutCommit{OID: string(c.Oid), Short: c.Short, Author: c.Author.Name, Subject: c.Subject, When: c.Committer.When}
		for _, p := range c.Parents {
			oc.Parents = append(oc.Parents, string(p))
		}
		for _, f := range c.Files {
			oc.Files++
			oc.Added += f.Added
			oc.Deleted += f.Deleted
		}
		commits = append(commits, oc)
	}
	return commits
}

func CommitFiles(ctx context.Context, r git.Repo, oid string) ([]File, error) {
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(oid)}, Limit: 1, Files: true})
	if err != nil {
		return nil, err
	}
	if len(log) == 0 {
		return nil, fmt.Errorf("no commit %s: %w", shortOID(oid), git.ErrNotFound)
	}
	files := log[0].Files
	if len(log[0].Parents) > 1 {
		if files, err = r.Files(ctx, git.Commit(log[0].Parents[0]), git.Commit(log[0].Oid), git.DiffOptions{Renames: true}); err != nil {
			return nil, err
		}
	}
	return rangeChanges(files).Files, nil
}

type Push struct {
	Sha       string
	Target    Target
	Force     bool
	Lease     string
	HooksPath string
}

type PushResult struct {
	Output          string
	Rejected        bool
	Cancelled       bool
	Err             error
	Steps           []StepTime
	Stopped         PushStep
	HookCode        int
	Sent            string
	Secret          *PushProtection
	ProtectedBranch bool
	Stale           bool
}

func RunPush(ctx context.Context, r git.Remotes, p Push, watch PushWatch) PushResult {
	req := git.PushRequest{Remote: p.Target.Remote, Commit: git.Oid(p.Sha), Branch: p.Target.Branch, HooksPath: p.HooksPath}
	if p.Force {
		req.Lease, req.LeaseAny = git.Oid(p.Lease), p.Lease == ""
	}
	op := r.Push(ctx, req)
	var out strings.Builder
	line := func(l string) {
		out.WriteString(l + "\n")
		if watch.Line != nil {
			watch.Line(l)
		}
	}
	var res PushResult
	for e := range op.Events() {
		switch e := e.(type) {
		case git.Output:
			line(e.Text)
		case git.Progress:
			line(e.Line)
		case git.StepStarted:
			if watch.Step != nil {
				watch.Step(stepOf(e.Step), e.At)
			}
		case git.HookEnded:
			res.HookCode = e.Code
		}
	}
	pushed, err := op.Wait()
	res.Output, res.Err = out.String(), err
	for _, st := range pushed.Steps {
		res.Steps = append(res.Steps, StepTime{Step: stepOf(st.Step), Start: st.Start, End: st.End})
	}
	if len(res.Steps) == 0 {
		res.Steps = []StepTime{{Step: PushConnect, Start: time.Now(), End: time.Now()}}
	}
	res.Stopped = res.Steps[len(res.Steps)-1].Step
	res.Sent = sentSize(res.Output)
	if ctx.Err() != nil && err != nil {
		res.Cancelled, res.Err = true, ctx.Err()
		return res
	}
	var rej *git.RejectedError
	if errors.As(err, &rej) {
		res.Rejected = rej.Why == git.NotFastForward || rej.Why == git.StaleLease
		res.Stale = rej.Why == git.StaleLease
		if rej.Why == git.SecretFound {
			p := PushProtection{}
			if len(rej.Secrets) > 0 {
				s := rej.Secrets[0]
				p = PushProtection{Secret: s.Secret, Commit: s.Commit, Path: s.Path, Line: s.Line}
			}
			res.Secret = &p
		}
		res.ProtectedBranch = rej.Why == git.ProtectedBranch
	}
	var hook *git.HookError
	if errors.As(err, &hook) {
		res.HookCode = hook.Code
	}
	return res
}

func stepOf(s git.PushStep) PushStep {
	switch s {
	case git.StepPrePush:
		return PushHook
	case git.StepSend:
		return PushSend
	case git.StepRemote:
		return PushRemote
	}
	return PushConnect
}

var progressRe = regexp.MustCompile(`^(?:remote: )?([A-Z][A-Za-z ]+?):\s+(\d+)% \((\d+)/(\d+)\)`)

type PushProgress struct {
	Phase       string
	Percent     int
	Done, Total int
}

func ParsePushProgress(line string) (p PushProgress, ok bool) {
	m := progressRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return PushProgress{}, false
	}
	p.Phase = m[1]
	p.Percent, _ = strconv.Atoi(m[2])
	p.Done, _ = strconv.Atoi(m[3])
	p.Total, _ = strconv.Atoi(m[4])
	return p, true
}

func (o Outgoing) Moved(ctx context.Context, r git.Facts) bool {
	got, err := r.Resolve(git.Urgent(ctx), "HEAD", git.Ref(o.Target.Ref()))
	return err != nil || string(got["HEAD"]) != o.Head || string(got[git.Ref(o.Target.Ref())]) != o.RemoteHead
}
