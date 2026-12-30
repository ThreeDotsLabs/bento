package gitdiff

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

func PRRef(number int) string { return fmt.Sprintf("refs/bento/pr/%d", number) }

func FetchPR(ctx context.Context, r git.Repo, number int, src, base, headOID string) (baseRef, headRef string, err error) {
	headRef = PRRef(number)
	baseRef = "refs/remotes/origin/" + base
	if headOID != "" {
		got, err := r.Resolve(ctx, git.Ref(headRef), git.Ref(baseRef))
		if err == nil && string(got[git.Ref(headRef)]) == headOID && got[git.Ref(baseRef)] != "" {
			return baseRef, headRef, nil
		}
	}
	op := r.Fetch(ctx, "origin",
		git.Refspec{Src: src, Dst: git.Ref(headRef), Force: true},
		git.Refspec{Src: "refs/heads/" + base, Dst: git.Ref(baseRef), Force: true})
	if _, err := op.Wait(); err != nil {
		return "", "", fmt.Errorf("git fetch origin pull %d: %w", number, err)
	}
	return baseRef, headRef, nil
}

func isOid(rev string) bool {
	return (len(rev) == 40 || len(rev) == 64) && strings.Trim(rev, "0123456789abcdef") == ""
}

func resolve(ctx context.Context, r git.Facts, revs ...string) ([]git.Oid, error) {
	out := make([]git.Oid, len(revs))
	var ask []git.Ref
	for i, rev := range revs {
		if isOid(rev) {
			out[i] = git.Oid(rev)
		} else {
			ask = append(ask, git.Ref(rev))
		}
	}
	if len(ask) == 0 {
		return out, nil
	}
	got, err := r.Resolve(ctx, ask...)
	if err != nil {
		return nil, err
	}
	for i, rev := range revs {
		if out[i] != "" {
			continue
		}
		if out[i] = got[git.Ref(rev)]; out[i] == "" {
			return nil, fmt.Errorf("no commit %s: %w", rev, git.ErrNotFound)
		}
	}
	return out, nil
}

var mergeBases = struct {
	mu    sync.Mutex
	bases map[[2]git.Oid]git.Oid
}{bases: map[[2]git.Oid]git.Oid{}}

func mergeBase(ctx context.Context, r git.Facts, a, b git.Oid) (git.Oid, error) {
	key := [2]git.Oid{a, b}
	mergeBases.mu.Lock()
	mb, ok := mergeBases.bases[key]
	mergeBases.mu.Unlock()
	if ok {
		return mb, nil
	}
	mb, err := r.MergeBase(ctx, a, b)
	if err != nil {
		return "", err
	}
	if mb == "" {
		return "", fmt.Errorf("%s and %s have no merge base: %w", short(string(a)), short(string(b)), git.ErrNotFound)
	}
	mergeBases.mu.Lock()
	if len(mergeBases.bases) > 4096 {
		clear(mergeBases.bases)
	}
	mergeBases.bases[key] = mb
	mergeBases.mu.Unlock()
	return mb, nil
}

func rangeOf(ctx context.Context, r git.Facts, base, head string) (from, to git.Oid, err error) {
	ids, err := resolve(ctx, r, base, head)
	if first, ok := strings.CutSuffix(base, "^"); ok && errors.Is(err, git.ErrNotFound) {
		if at, ferr := resolve(ctx, r, first, head); ferr == nil {
			return emptyTree, at[1], nil
		}
	}
	if err != nil {
		return "", "", err
	}
	from, err = mergeBase(ctx, r, ids[0], ids[1])
	return from, ids[1], err
}

func RangeChanges(ctx context.Context, r git.Repo, base, head string) (Changes, error) {
	from, to, err := rangeOf(ctx, r, base, head)
	if err != nil {
		return Changes{}, err
	}
	files, err := r.Files(ctx, git.Commit(from), git.Commit(to), git.DiffOptions{Renames: true})
	if err != nil {
		return Changes{}, err
	}
	return rangeChanges(files), nil
}

func rangeChanges(files []git.FileChange) Changes {
	ch := Changes{Base: map[string]string{}}
	for _, c := range files {
		f := fileOf(c)
		f.Staged, f.Unstaged = false, false
		f.Blob = string(c.NewBlob)
		if c.Binary {
			f.Added, f.Deleted = -1, -1
		}
		if c.OldBlob != "" {
			ch.Base[c.Path] = string(c.OldBlob)
		}
		ch.Files = append(ch.Files, f)
	}
	sort.Slice(ch.Files, func(i, j int) bool { return ch.Files[i].Path < ch.Files[j].Path })
	return ch
}

func RangeDiff(ctx context.Context, r git.Repo, base, head, path string) (FileDiff, error) {
	from, to, err := rangeOf(ctx, r, base, head)
	if err != nil {
		return FileDiff{}, err
	}
	d, err := r.FileDiff(ctx, git.Commit(from), git.Commit(to), path, git.DiffOptions{Renames: true})
	if err != nil {
		return FileDiff{}, err
	}
	return fileDiffOf(d), nil
}

func RangeDiffHashes(ctx context.Context, r git.Repo, base, head string) (map[string]string, error) {
	from, to, err := rangeOf(ctx, r, base, head)
	if err != nil {
		return nil, err
	}
	diffs, err := r.FileDiffs(ctx, git.Commit(from), git.Commit(to), git.DiffOptions{Renames: true})
	if err != nil {
		return nil, err
	}
	return hashDiffs(diffs), nil
}

func hashDiffs(diffs []git.FileDiff) map[string]string {
	hashes := make(map[string]string, len(diffs))
	sum := sha1.New()
	line := func(parts ...string) {
		for _, p := range parts {
			io.WriteString(sum, p)
		}
		sum.Write([]byte{'\n'})
	}
	for _, d := range diffs {
		sum.Reset()
		if d.Binary {
			old, new := "a/"+d.Path, "b/"+d.Path
			if d.OldPath != "" {
				old = "a/" + d.OldPath
			}
			if d.OldBlob == "" {
				old = "/dev/null"
			}
			if d.NewBlob == "" {
				new = "/dev/null"
			}
			line("Binary files ", old, " and ", new, " differ")
		}
		for _, h := range d.Hunks {
			for _, l := range h.Lines {
				sign := " "
				switch l.Kind {
				case git.Add:
					sign = "+"
				case git.Del:
					sign = "-"
				}
				if t := sign + l.Text; !strings.HasPrefix(t, "--- ") && !strings.HasPrefix(t, "+++ ") {
					line(t)
				}
				if l.NoNewline {
					line(`\ No newline at end of file`)
				}
			}
		}
		hashes[d.Path] = hex.EncodeToString(sum.Sum(nil))[:16]
	}
	return hashes
}

func MergeBase(ctx context.Context, r git.Facts, a, b string) (string, error) {
	ids, err := resolve(ctx, r, a, b)
	if err != nil {
		return "", err
	}
	mb, err := mergeBase(ctx, r, ids[0], ids[1])
	return string(mb), err
}

func CommitSubjects(ctx context.Context, r git.Repo, base, head string) ([]string, error) {
	ids, err := resolve(ctx, r, base, head)
	if err != nil {
		return nil, err
	}
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{ids[1]}, Exclude: []git.Oid{ids[0]}, Reverse: true})
	if err != nil {
		return nil, err
	}
	var subjects []string
	for _, c := range log {
		if s := strings.TrimSpace(c.Subject); s != "" {
			subjects = append(subjects, s)
		}
	}
	return subjects, nil
}

func OnRemote(ctx context.Context, r git.Facts, t Target) bool {
	return t.Head(ctx, r) != ""
}

func CommitSubject(ctx context.Context, r git.History, oid string) string {
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(oid)}, Limit: 1})
	if err != nil || len(log) == 0 {
		return ""
	}
	return strings.TrimSpace(log[0].Subject)
}

func notFound(err error) bool {
	return errors.Is(err, git.ErrNotFound) || errors.Is(err, git.ErrNoCommits)
}
