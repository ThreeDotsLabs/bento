package gitdiff

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

func WhitespaceOnly(ctx context.Context, r git.Changes, files []File) (map[string]bool, error) {
	nows, err := r.Files(ctx, git.AtHead, git.Worktree, git.DiffOptions{Renames: true, IgnoreWhitespace: true})
	if err != nil {
		if notFound(err) {
			return map[string]bool{}, nil
		}
		return nil, err
	}
	return whitespaceOnly(files, nows), nil
}

func RangeWhitespaceOnly(ctx context.Context, r git.Repo, base, head string, files []File) (map[string]bool, error) {
	from, to, err := rangeOf(ctx, r, base, head)
	if err != nil {
		return nil, err
	}
	nows, err := r.Files(ctx, git.Commit(from), git.Commit(to), git.DiffOptions{Renames: true, IgnoreWhitespace: true})
	if err != nil {
		return nil, err
	}
	return whitespaceOnly(files, nows), nil
}

func whitespaceOnly(all []File, nows []git.FileChange) map[string]bool {
	counted := make(map[string]int, len(nows))
	for _, c := range nows {
		counted[c.Path] = c.Added + c.Deleted
	}
	out := map[string]bool{}
	for _, f := range all {
		if f.Kind == Untracked || f.Binary || f.Added+f.Deleted <= 0 {
			continue
		}
		if counted[f.Path] == 0 {
			out[f.Path] = true
		}
	}
	return out
}

func ReadBlobHeads(ctx context.Context, r git.Changes, blobs []string, limit int) (map[string][]byte, error) {
	out := map[string][]byte{}
	want := uniqueOids(blobs)
	if len(want) == 0 {
		return out, nil
	}
	got, err := r.Read(ctx, limit, want...)
	if err != nil {
		for _, o := range want {
			if one, err := r.Read(ctx, limit, o); err == nil {
				out[string(o)] = one[o]
			}
		}
		return out, nil
	}
	for o, b := range got {
		out[string(o)] = b
	}
	return out, nil
}

func uniqueOids(blobs []string) []git.Oid {
	var want []git.Oid
	seen := map[string]bool{}
	for _, b := range blobs {
		if b != "" && !seen[b] {
			seen[b] = true
			want = append(want, git.Oid(b))
		}
	}
	return want
}

var GitattributesPathspecs = []string{":(glob)**/.gitattributes"}

func TrackedFiles(ctx context.Context, r git.Changes, pathspecs ...string) ([]string, error) {
	return r.Tracked(ctx, pathspecs...)
}
