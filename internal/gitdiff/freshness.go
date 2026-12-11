package gitdiff

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Freshness struct {
	Main, MainAt  string
	Head          string
	Ahead, Behind int
	Contained     bool
	OwnCommits    bool
	Pushed        bool
	PushedHead    string
	PushedAhead   int
	PushedAt      time.Time
}

func ReadFreshness(ctx context.Context, r git.Repo, head git.Oid, branch, base string, pushed Target) (Freshness, error) {
	if head == "" {
		return Freshness{}, fmt.Errorf("HEAD: %w", git.ErrNoCommits)
	}
	b, err := readBase(ctx, r, base, git.Ref(pushed.Ref()))
	if err != nil {
		return Freshness{}, err
	}
	remote, local := b.target.Ref(), "refs/heads/"+base
	remoteAt, localAt := b.got[git.Ref(remote)], b.got[git.Ref(local)]
	ref, refAt := remote, remoteAt
	switch {
	case remoteAt == "" && localAt == "":
		return Freshness{}, fmt.Errorf("no branch %s to compare with", base)
	case remoteAt == "":
		ref, refAt = local, localAt
	case localAt != "" && branch != base && hasOwn(ctx, r, localAt, remoteAt):
		ref, refAt = local, localAt
	}
	f := Freshness{Main: ref, MainAt: string(refAt), Head: string(head)}
	c, err := compare(ctx, r, refAt, head)
	if err != nil {
		return Freshness{}, err
	}
	f.Behind, f.Ahead = c.OnlyA, c.OnlyB
	f.Contained = f.Ahead == 0
	if f.Contained && branch != base {
		f.OwnCommits = ownCommits(ctx, r, branch)
	}
	if branch != "" && branch != base {
		if at := b.got[git.Ref(pushed.Ref())]; at != "" {
			readPushed(ctx, r, pushed, at, refAt, &f)
		}
	}
	return f, nil
}

func readPushed(ctx context.Context, r git.Facts, t Target, at, base git.Oid, f *Freshness) {
	c, err := compare(ctx, r, base, at)
	if err != nil {
		return
	}
	f.Pushed, f.PushedHead, f.PushedAhead = true, string(at), c.OnlyB
	if moves, err := r.Reflog(ctx, git.Ref(t.Ref()), 1); err == nil && len(moves) > 0 {
		f.PushedAt = moves[0].At
	}
}

func hasOwn(ctx context.Context, r git.Facts, a, b git.Oid) bool {
	c, err := compare(ctx, r, a, b)
	return err == nil && c.OnlyA > 0
}

type LocalBase struct {
	Own, Missing int
}

func ReadLocalBase(ctx context.Context, r git.Facts, base string) (LocalBase, error) {
	local, remote := git.Ref("refs/heads/"+base), git.Ref(Origin(base).Ref())
	got, err := r.Resolve(ctx, local, remote)
	if err != nil || got[local] == "" || got[remote] == "" {
		return LocalBase{}, err
	}
	c, err := compare(ctx, r, got[local], got[remote])
	if err != nil {
		return LocalBase{}, err
	}
	return LocalBase{Own: c.OnlyA, Missing: c.OnlyB}, nil
}

func ownCommits(ctx context.Context, r git.Facts, branch string) bool {
	moves, err := r.Reflog(ctx, git.Ref("refs/heads/"+branch), 0)
	if err != nil {
		return false
	}
	for _, m := range moves {
		if strings.HasPrefix(m.Text, "commit") || strings.HasPrefix(m.Text, "cherry-pick") || strings.HasPrefix(m.Text, "revert") {
			return true
		}
	}
	return false
}

var comparisons = struct {
	mu   sync.Mutex
	byAB map[[2]git.Oid]git.Comparison
}{byAB: map[[2]git.Oid]git.Comparison{}}

func compare(ctx context.Context, r git.Facts, a, b git.Oid) (git.Comparison, error) {
	key := [2]git.Oid{a, b}
	comparisons.mu.Lock()
	c, ok := comparisons.byAB[key]
	comparisons.mu.Unlock()
	if ok {
		return c, nil
	}
	c, err := r.Compare(ctx, a, b)
	if err != nil {
		return git.Comparison{}, err
	}
	comparisons.mu.Lock()
	if len(comparisons.byAB) > 4096 {
		clear(comparisons.byAB)
	}
	comparisons.byAB[key] = c
	comparisons.mu.Unlock()
	return c, nil
}

func FetchBranch(ctx context.Context, r git.Remotes, t Target) error {
	spec := git.Refspec{Src: "refs/heads/" + t.Branch, Dst: git.Ref(t.Ref()), Force: true}
	_, err := r.Fetch(ctx, t.Remote, spec).Wait()
	if err != nil && ctx.Err() == nil && isRefLockRace(err) {
		_, err = r.Fetch(ctx, t.Remote, spec).Wait()
	}
	return err
}

func isRefLockRace(err error) bool {
	out := git.OutputOf(err)
	if out == "" {
		out = err.Error()
	}
	return strings.Contains(out, "cannot lock ref ") && strings.Contains(out, "but expected ")
}
