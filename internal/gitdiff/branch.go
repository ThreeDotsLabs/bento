package gitdiff

import (
	"context"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type BranchPoint struct {
	Ref       string
	MergeBase string
	Head      string
}

func BranchBase(ctx context.Context, r git.Facts, base string) (BranchPoint, error) {
	b, err := readBase(ctx, r, base, "HEAD")
	if err != nil {
		return BranchPoint{}, err
	}
	head := b.got["HEAD"]
	if head == "" {
		return BranchPoint{}, fmt.Errorf("HEAD: %w", git.ErrNoCommits)
	}
	var best BranchPoint
	for _, ref := range []string{b.target.Ref(), "refs/heads/" + base} {
		at := b.got[git.Ref(ref)]
		if at == "" {
			continue
		}
		mb, err := mergeBase(ctx, r, at, head)
		if err != nil {
			continue
		}
		if best.Ref == "" || (string(mb) != best.MergeBase && isAncestor(ctx, r, git.Oid(best.MergeBase), mb)) {
			best = BranchPoint{Ref: ref, MergeBase: string(mb)}
		}
	}
	if best.Ref == "" {
		return BranchPoint{}, fmt.Errorf("no branch %s to compare with", base)
	}
	best.Head = string(head)
	return best, nil
}

type baseRefs struct {
	got    map[git.Ref]git.Oid
	target Target
}

func readBase(ctx context.Context, r git.Facts, base string, extra ...git.Ref) (baseRefs, error) {
	refs := append([]git.Ref{git.Ref("refs/remotes/origin/" + base), git.Ref("refs/heads/" + base), git.Ref("refs/remotes/" + base)}, extra...)
	got, err := r.Resolve(ctx, refs...)
	if err != nil {
		return baseRefs{}, err
	}
	return baseRefs{got: got, target: baseTarget(base, got)}, nil
}

func BaseTarget(ctx context.Context, r git.Facts, base string) Target {
	b, err := readBase(ctx, r, base)
	if err != nil {
		return Origin(base)
	}
	return b.target
}

func baseTarget(base string, got map[git.Ref]git.Oid) Target {
	has := func(ref string) bool { return got[git.Ref(ref)] != "" }
	if has("refs/remotes/origin/"+base) || has("refs/heads/"+base) || !has("refs/remotes/"+base) {
		return Origin(base)
	}
	remote, branch, _ := strings.Cut(base, "/")
	return Target{Remote: remote, Branch: branch}
}

func isAncestor(ctx context.Context, r git.Facts, a, b git.Oid) bool {
	yes, err := r.IsAncestor(ctx, a, b)
	return err == nil && yes
}

func CommitsAhead(ctx context.Context, r git.Facts, from, to string) (int, error) {
	ids, err := resolve(ctx, r, from, to)
	if err != nil {
		return 0, err
	}
	c, err := compare(ctx, r, ids[0], ids[1])
	return c.OnlyB, err
}

type BranchInfo struct {
	Branch, Base, Default          string
	Point                          BranchPoint
	Commits, Files, Added, Deleted int
	Pushed, OnRemote               bool
	IsBase                         bool
	Err                            string
}

func RemoteHead(ctx context.Context, r git.Facts, t Target) string { return t.Head(ctx, r) }

func RefHead(ctx context.Context, r git.Facts, ref string) string {
	got, err := r.Resolve(ctx, git.Ref(ref))
	if err != nil {
		return ""
	}
	return string(got[git.Ref(ref)])
}

func Stacked(ctx context.Context, r git.Facts, branches []string) (string, bool) {
	refs := []git.Ref{"HEAD"}
	for _, b := range branches {
		refs = append(refs, git.Ref("refs/remotes/origin/"+b))
	}
	got, err := r.Resolve(ctx, refs...)
	if err != nil || got["HEAD"] == "" {
		return "", false
	}
	best, distance := "", -1
	for _, b := range branches {
		at := got[git.Ref("refs/remotes/origin/"+b)]
		if at == "" {
			continue
		}
		c, err := compare(ctx, r, at, got["HEAD"])
		if err != nil || c.OnlyA > 0 {
			continue
		}
		if n := c.OnlyB; n > 0 && (distance < 0 || n < distance) {
			best, distance = b, n
		}
	}
	return best, best != ""
}
