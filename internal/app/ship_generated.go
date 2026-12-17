package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func checkGeneratedArgs(labels []generatedArg) error {
	for i, l := range labels {
		if len(l.Paths) == 0 {
			return fmt.Errorf("commit.generated %d: name the files you generated in paths (globs such as api/**/*.pb.go)", i+1)
		}
		if strings.TrimSpace(l.Command) == "" {
			return fmt.Errorf("commit.generated %d: give the command that generated them (buf generate): the user can run it again to compare", i+1)
		}
		for _, p := range l.Paths {
			if _, err := review.ParseGlob(strings.TrimPrefix(strings.TrimSpace(p), "./")); err != nil {
				return fmt.Errorf("commit.generated %d: %q is not a pattern bento reads: %w", i+1, p, err)
			}
		}
	}
	return nil
}

func generatedCandidates(ctx context.Context, g git.Repo, r *shipRead) []string {
	out := slices.Clone(r.draft)
	oldest := ""
	for _, c := range r.commits {
		if !c.Pushed {
			oldest = c.OID
		}
	}
	if oldest != "" && r.head != "" {
		parents, _ := gitdiff.Parents(ctx, g, oldest)
		if len(parents) == 0 {
			parents = []string{oldest + "^"}
		}
		if ch, err := gitdiff.RangeChanges(ctx, g, parents[0], r.head); err == nil {
			for _, f := range ch.Files {
				if f.Kind != gitdiff.Deleted && !slices.Contains(out, f.Path) {
					out = append(out, f.Path)
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

func checkGenerated(fsys files.FS, ctx context.Context, g git.Repo, dir string, labels []generatedArg, candidates []string) []core.GeneratedLabel {
	attrs := review.NewPatternSet(loadGitattributes(fsys, ctx, g, dir), nil)
	type mark struct {
		from string
		glob review.Glob
	}
	var marks []mark
	for _, l := range labels {
		if l.from == "" {
			continue
		}
		for _, p := range l.Paths {
			if g, err := review.ParseGlob(p); err == nil {
				marks = append(marks, mark{l.from, g})
			}
		}
	}
	taken := map[string]bool{}
	var out []core.GeneratedLabel
	for _, l := range labels {
		gl := core.GeneratedLabel{Command: strings.TrimSpace(l.Command), Team: l.team}
		var globs []review.Glob
		for _, p := range l.Paths {
			p = strings.TrimPrefix(strings.TrimSpace(p), "./")
			gl.Paths = append(gl.Paths, p)
			if g, err := review.ParseGlob(p); err == nil {
				globs = append(globs, g)
			}
		}
		for _, c := range candidates {
			if taken[c] || !slices.ContainsFunc(globs, func(g review.Glob) bool { return g.Match(c) }) {
				continue
			}
			taken[c] = true
			f := core.GeneratedFile{Path: c, Header: review.GeneratedHeader(fsys, dir, c)}
			if f.Header == "" {
				if p, ok := attrs.Match(c); ok && p.Is == review.IsGenerated {
					f.Attr = cmpOr(p.File, ".gitattributes") + ": " + p.Glob + " linguist-generated"
				} else if i := slices.IndexFunc(marks, func(m mark) bool { return m.glob.Match(c) }); i >= 0 {
					f.Attr = marks[i].from
				}
			}
			gl.Files = append(gl.Files, f)
		}
		if l.from != "" && len(gl.Files) == 0 {
			continue
		}
		out = append(out, gl)
	}
	return out
}

func spaceGenerated(fsys files.FS, root string) []generatedArg {
	if root == "" {
		return nil
	}
	sc, err := spaceconfig.Load(fsys, root)
	if err != nil {
		return nil
	}
	var out []generatedArg
	for _, p := range sc.Review.Patterns {
		if p.Is != string(review.IsGenerated) || p.Command == "" {
			continue
		}
		file, team := spacefile.Mine.Rel(), p.Team()
		switch {
		case p.Older && p.Layer == spaceconfig.LayerLocal:
			file = filepath.Join(spaceconfig.Dir, spaceconfig.LocalFile)
		case p.Older:
			file = filepath.Join(spaceconfig.Dir, spaceconfig.SharedFile)
		case team:
			file = spacefile.Project.Rel()
		}
		out = append(out, generatedArg{Paths: []string{p.Glob}, Command: p.Command, from: file + ": " + p.Glob, team: team})
	}
	return out
}

func unconfirmedGenerated(labels []core.GeneratedLabel) []string {
	var out []string
	for _, l := range labels {
		for _, f := range l.Files {
			if !f.Confirmed() {
				out = append(out, f.Path)
			}
		}
	}
	return out
}

func generatedFact(by string, labels []core.GeneratedLabel) (core.RowFact, bool) {
	paths := unconfirmedGenerated(labels)
	if len(paths) == 0 {
		return core.RowFact{}, false
	}
	by = cmpOr(by, "the agent")
	text := by + " calls " + paths[0] + " generated, but it has no header: read it as written by hand"
	if len(paths) > 1 {
		shown := paths[:min(3, len(paths))]
		more := ""
		if len(paths) > len(shown) {
			more = fmt.Sprintf(" and %d more", len(paths)-len(shown))
		}
		text = by + " calls " + plural(len(paths), "file", "files") + " generated that have no header (" + strings.Join(shown, ", ") + more + "): read them as written by hand"
	}
	return core.RowFact{Kind: core.FactGenerated, Text: text, Warn: true}, true
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
