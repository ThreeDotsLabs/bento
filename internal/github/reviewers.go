package github

import (
	"slices"
	"strings"
)

func PastReviewers(d Detail) []string {
	var out []string
	add := func(login string) {
		if login == "" || strings.EqualFold(login, d.Viewer) || strings.EqualFold(login, d.PR.Author) || strings.HasSuffix(login, "[bot]") {
			return
		}
		if !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, login) }) {
			out = append(out, login)
		}
	}
	for _, r := range d.Reviews {
		if r.State != "PENDING" {
			add(r.Author)
		}
	}
	for _, o := range d.Opinions {
		add(o.Login)
	}
	for _, t := range d.Threads {
		for _, c := range t.Comments {
			if !c.Pending {
				add(c.Author)
			}
		}
	}
	return out
}

func ThreadAuthors(d Detail, threads []string) []string {
	var out []string
	for _, id := range threads {
		for _, t := range d.Threads {
			if t.ID != id || len(t.Comments) == 0 {
				continue
			}
			a := t.Comments[0].Author
			if a != "" && !strings.EqualFold(a, d.Viewer) && !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	return out
}
