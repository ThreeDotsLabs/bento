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

type Committed struct {
	Files  int
	Newest Commit
}

func CommittedFrom(ctx context.Context, r git.Repo, from, head string) (c Committed, ok bool, err error) {
	moves, err := r.Reflog(ctx, "HEAD", 200)
	if err != nil {
		return Committed{}, false, err
	}
	made := map[git.Oid]bool{}
	for _, m := range moves {
		if string(m.Oid) == from {
			break
		}
		if committedHere(m.Text) {
			made[m.Oid] = true
		}
	}
	if len(made) == 0 {
		return Committed{}, false, nil
	}
	q := git.LogQuery{Include: []git.Oid{git.Oid(head)}, FirstParent: true, NoMerges: true, Files: true}
	if from != "" {
		q.Exclude = []git.Oid{git.Oid(from)}
	}
	log, err := r.Log(ctx, q)
	if err != nil {
		return Committed{}, false, err
	}
	paths := map[string]bool{}
	for _, l := range log {
		if !made[l.Oid] {
			continue
		}
		if !ok {
			ok = true
			c.Newest = Commit{OID: string(l.Oid), Short: l.Short, Subject: l.Subject, Author: l.Author.Name, When: l.Committer.When}
		}
		for _, f := range l.Files {
			paths[f.Path] = true
		}
	}
	c.Files = len(paths)
	return c, ok, nil
}

func committedHere(subject string) bool {
	action, _, _ := strings.Cut(subject, ": ")
	switch action {
	case "commit (merge)":
		return false
	case "cherry-pick", "revert", "am":
		return true
	}
	return strings.HasPrefix(action, "commit")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
