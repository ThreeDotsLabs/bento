package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const logFormat = "--format=%x1e%H%x00%h%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%s%x00%B%x1f"

func (r *repo) Log(ctx context.Context, q LogQuery) ([]CommitInfo, error) {
	for _, o := range append([]Oid{q.CherryPickFrom}, q.Include...) {
		if err := optionLike(string(o)); err != nil {
			return nil, err
		}
	}
	args := []string{"log", logFormat}
	if q.Files {
		args = append(args, "--raw", "--numstat", "--no-abbrev", "-M", "-z")
	}
	if q.FirstParent {
		args = append(args, "--first-parent")
	}
	if q.NoMerges {
		args = append(args, "--no-merges")
	}
	if q.MergesOnly {
		args = append(args, "--merges")
	}
	if !q.Since.IsZero() {
		args = append(args, "--since=@"+strconv.FormatInt(q.Since.Unix(), 10))
	}
	if q.Limit > 0 {
		args = append(args, "-n", strconv.Itoa(q.Limit))
	}
	if q.Skip > 0 {
		args = append(args, "--skip="+strconv.Itoa(q.Skip))
	}
	if q.Reverse {
		args = append(args, "--reverse")
	}
	switch {
	case q.CherryPickFrom != "":
		if len(q.Include) != 1 {
			return nil, errors.New("a log with CherryPickFrom starts from one commit")
		}
		args = append(args, "--cherry-pick", "--right-only", string(q.CherryPickFrom)+"..."+string(q.Include[0]))
	case len(q.Include) == 0:
		args = append(args, "HEAD")
	default:
		for _, o := range q.Include {
			args = append(args, string(o))
		}
	}
	for _, o := range q.Exclude {
		args = append(args, "^"+string(o))
	}
	var prefixes []string
	var whole []Ref
	for _, name := range q.ExcludeRefs {
		if strings.HasSuffix(name, "/") {
			prefixes = append(prefixes, name)
		} else {
			whole = append(whole, Ref(name))
		}
	}
	if len(whole) > 0 {
		oids, err := r.Resolve(ctx, whole...)
		if err != nil {
			return nil, err
		}
		for _, ref := range whole {
			if o := oids[ref]; o != "" {
				args = append(args, "^"+string(o))
			}
		}
	}
	if len(prefixes) > 0 {
		args = append(args, "--not")
		for _, prefix := range prefixes {
			args = append(args, "--glob="+strings.TrimSuffix(prefix, "/"))
		}
	}
	args = append(args, "--")
	args = append(args, q.Paths...)
	out, err := r.read(ctx, args...)
	if err != nil {
		return nil, err
	}
	return parseLog(out), nil
}

func parseLog(out string) []CommitInfo {
	var commits []CommitInfo
	for _, rec := range strings.Split(out, "\x1e") {
		head, files, ok := strings.Cut(rec, "\x1f")
		if !ok {
			continue
		}
		f := strings.SplitN(head, "\x00", 11)
		if len(f) < 11 {
			continue
		}
		c := CommitInfo{
			Oid:       Oid(f[0]),
			Short:     f[1],
			Author:    Person{Name: f[3], Email: f[4], When: unix(f[5])},
			Committer: Person{Name: f[6], Email: f[7], When: unix(f[8])},
			Subject:   f[9],
			Message:   strings.TrimRight(f[10], "\n"),
			Body:      bodyOf(f[10]),
		}
		if len(c.Short) == len(c.Oid) && len(c.Short) > 7 {
			c.Short = c.Short[:7]
		}
		for _, p := range strings.Fields(f[2]) {
			c.Parents = append(c.Parents, Oid(p))
		}
		if files = strings.Trim(files, "\x00\n"); files != "" {
			c.Files, _ = parseRawNumstat(files)
		}
		commits = append(commits, c)
	}
	return commits
}

func bodyOf(message string) string {
	lines := strings.Split(message, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "" && i > 0 {
			return strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
		}
	}
	return ""
}

func unix(s string) time.Time {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(n, 0)
}

func (r *repo) Changed(ctx context.Context, since time.Time) (map[string]PathHistory, error) {
	out, err := r.read(ctx, "log", "--since=@"+strconv.FormatInt(since.Unix(), 10), "--no-merges", "--no-renames", "--name-only", "--format=%x01%an%x02%ct")
	if err != nil {
		if errors.Is(err, ErrNoCommits) {
			return map[string]PathHistory{}, nil
		}
		return nil, err
	}
	return parseChanged(out), nil
}

func parseChanged(out string) map[string]PathHistory {
	type entry struct {
		PathHistory
		authors map[string]bool
	}
	seen := map[string]*entry{}
	var author string
	var at time.Time
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "\x01"); ok {
			a, ts, _ := strings.Cut(rest, "\x02")
			author, at = a, unix(ts)
			continue
		}
		p := strings.TrimSpace(line)
		if p == "" || !InsidePath(p) {
			continue
		}
		h := seen[p]
		if h == nil {
			h = &entry{authors: map[string]bool{}}
			seen[strings.Clone(p)] = h
		}
		h.Commits++
		h.authors[author] = true
		h.Authors = len(h.authors)
		switch {
		case h.Last.IsZero():
			h.Last = at
		case h.Previous.IsZero():
			h.Previous = at
		}
	}
	hist := make(map[string]PathHistory, len(seen))
	for p, h := range seen {
		hist[p] = h.PathHistory
	}
	return hist
}

func (r *repo) Count(ctx context.Context, q LogQuery) (int, error) {
	for _, o := range q.Include {
		if err := optionLike(string(o)); err != nil {
			return 0, err
		}
	}
	args := []string{"rev-list", "--count"}
	if len(q.Include) == 0 {
		args = append(args, "HEAD")
	}
	for _, o := range q.Include {
		args = append(args, string(o))
	}
	for _, o := range q.Exclude {
		args = append(args, "^"+string(o))
	}
	out, err := r.read(ctx, append(args, "--")...)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("git rev-list --count said %q", strings.TrimSpace(out))
	}
	return n, nil
}
