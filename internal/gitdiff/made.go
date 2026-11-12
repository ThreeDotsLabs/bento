package gitdiff

import (
	"context"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

func MadeSince(ctx context.Context, r git.Facts, since time.Time) ([]string, error) {
	moves, err := r.Reflog(ctx, "HEAD", 200)
	if err != nil {
		return nil, err
	}
	var made []string
	for _, m := range moves {
		if m.At.Before(since.Truncate(time.Second)) {
			break
		}
		if madeHere(m.Text) && !contains(made, string(m.Oid)) {
			made = append(made, string(m.Oid))
		}
	}
	return made, nil
}

func madeHere(subject string) bool {
	action, msg, _ := strings.Cut(subject, ": ")
	for _, only := range []string{"(start)", "(finish)", "(abort)"} {
		if strings.Contains(action, only) {
			return false
		}
	}
	switch {
	case strings.HasPrefix(action, "commit"):
		return true
	case strings.HasPrefix(action, "merge "), strings.HasPrefix(action, "pull"):
		return !strings.HasPrefix(msg, "Fast-forward")
	case action == "cherry-pick", action == "revert", action == "am":
		return true
	case strings.HasPrefix(action, "rebase"):
		return strings.Contains(action, "(pick)") || strings.Contains(action, "(continue)") || strings.Contains(action, "(squash)") ||
			strings.Contains(action, "(fixup)") || strings.Contains(action, "(reword)")
	}
	return false
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
