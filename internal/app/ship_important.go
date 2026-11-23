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
	if args.Commit != nil {
		for _, m := range args.Commit.Important {
			if p := cleanPath(m.Path); !slices.Contains(r.draft, p) {
				return fmt.Errorf("commit.important: %s is not in this commit, which carries %s: mark a file on the step that commits it (get_changes lists your changes)", p, someOf(r.draft))
			}
		}
	}
	if len(args.pushImportant) == 0 {
		return nil
	}
	carried := generatedCandidates(ctx, r.git, r)
	for _, f := range r.files {
		carried = append(carried, f.Path)
	}
	for _, m := range args.pushImportant {
		if p := cleanPath(m.Path); !slices.Contains(carried, p) {
			return fmt.Errorf("push.important: %s is not among the files this ship carries (your changes, as get_changes lists them, and your commits not pushed yet)", p)
		}
	}
	return nil
}

func someOf(names []string) string {
	if len(names) == 0 {
		return "nothing"
	}
	if len(names) <= 5 {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:5], ", "), len(names)-5)
}

func unmarkedPushWords(card core.ApprovalCard) string {
	for _, it := range card.Items {
		if it.Kind != core.KindPush || it.Step == nil || len(it.Step.Important) > 0 {
			continue
		}
		var sent []string
		for _, c := range it.Step.Commits {
			if !c.Pushed {
				sent = append(sent, c.Short)
			}
		}
		if len(sent) == 0 {
			return ""
		}
		return fmt.Sprintf("This push sends %s you made with git (%s), and marks none of their files: stage it again with important for the few the reviewer must read closely, or leave it as it is.",
			plural(len(sent), "commit", "commits"), someOf(sent))
	}
	return ""
}
