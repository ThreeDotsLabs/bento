package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type importantArg struct {
	Path  string `json:"path"`
	Level string `json:"level"`
	Why   string `json:"why"`
}

func checkImportantArgs(tool string, marks []importantArg) error {
	for i, m := range marks {
		if cleanPath(m.Path) == "" {
			return fmt.Errorf("%s.important %d: give the file's path, as get_changes lists it", tool, i+1)
		}
		if !review.MarkLevel(m.Level).Known() {
			return fmt.Errorf("%s.important %d: level is critical, core or notable, not %q", tool, i+1, m.Level)
		}
		if strings.TrimSpace(m.Why) == "" {
			return fmt.Errorf("%s.important %d: say what to check in why, in a few words the reviewer reads first", tool, i+1)
		}
	}
	return nil
}

func importantFiles(marks []importantArg) []core.ImportantFile {
	if len(marks) == 0 {
		return nil
	}
	out := make([]core.ImportantFile, 0, len(marks))
	for _, m := range marks {
		out = append(out, core.ImportantFile{Path: cleanPath(m.Path), Level: m.Level, Why: strings.TrimSpace(m.Why)})
	}
	return out
}

func cleanPath(p string) string { return strings.TrimPrefix(strings.TrimSpace(p), "./") }

func checkImportantPaths(ctx context.Context, r *shipRead, args shipArgs) error {
	var marks []importantArg
	tool := "push"
	if args.Commit != nil {
		marks, tool = args.Commit.Important, "commit"
	}
	marks = append(marks, args.pushImportant...)
	if len(marks) == 0 {
		return nil
	}
	carried := generatedCandidates(ctx, r.git, r)
	for _, f := range r.files {
		carried = append(carried, f.Path)
	}
	for _, m := range marks {
		if p := cleanPath(m.Path); !slices.Contains(carried, p) {
			return fmt.Errorf("%s.important: %s is not among the files this ship carries (your changes, as get_changes lists them, and your commits not pushed yet)", tool, p)
		}
	}
	return nil
}
