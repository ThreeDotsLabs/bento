package prsend

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type Post struct {
	Author, Where, Body string
	At                  time.Time
	Thread, URL         string
}

type Facts struct {
	Number            int
	Checks            []forge.Check
	Unnamed           bool
	Unread            string
	News              string
	Threads, Comments []Post
	Total             int
	PassedNames       []string
	Base              string
	Auto, Bypass      bool
	Read              bool
	Latest            []forge.Check
	Running           []string
	Conflict          string
	WhyUnread         string
	SignedOut         bool
}

func (f Facts) Blocks() bool {
	return f.Unnamed || slices.ContainsFunc(f.Checks, func(c forge.Check) bool { return c.Required })
}

func Text(f Facts) string {
	items := Items(f)
	for i := range items {
		items[i].On = true
	}
	return Compose(items, Running(f))
}

func CheckLogs(c forge.Check) string {
	switch {
	case c.Log != "":
		return "The end of its log:\n```\n" + c.Log + "\n```"
	case c.App == "github-actions" && c.RunID > 0:
		job := ""
		if c.JobID > 0 {
			job = fmt.Sprintf(", job %d", c.JobID)
		}
		return fmt.Sprintf("Its logs: GitHub Actions run %d%s; read them with the github tools' get_job_logs.", c.RunID, job)
	case c.App != "" && c.App != "github-actions" && c.URL != "":
		return "Its logs: on " + c.App + ", at the link above; not on GitHub."
	case c.App != "" && c.App != "github-actions":
		return "Its logs: on " + c.App + "; not on GitHub."
	}
	return ""
}

type Need struct {
	Number int
	Failed []string
	Weak   []string
	Unread string
	News   string
	One    bool
}

func FactsOf(d forge.Detail, read bool, n Need, since time.Time) Facts {
	f := Facts{Number: n.Number, Unread: n.Unread, News: n.News}
	read = read && d.PR.Number == n.Number
	all := !n.One
	var latest []forge.Check
	if read {
		latest = forge.Latest(d.Checks)
		f.Read, f.Latest = true, latest
		f.Base, f.Auto, f.Bypass, f.Total = d.PR.BaseRef, d.AutoMerge != nil, d.CanMergeAsAdmin, len(latest)
		for _, c := range latest {
			switch forge.CheckOutcome(c) {
			case "SUCCESS":
				f.PassedNames = append(f.PassedNames, c.Name)
			case "FAILURE":
				if all {
					f.Checks = append(f.Checks, c)
				}
			case "PENDING":
				if all {
					f.Running = append(f.Running, c.Name)
				}
			}
		}
		if all && (d.PR.Mergeable == "CONFLICTING" || d.PR.MergeState == "DIRTY") {
			f.Conflict = cmp.Or(d.PR.BaseRef, "the base")
		}
	}
	for _, name := range n.Failed {
		if name == "" {
			f.Unnamed = f.Unnamed || !all || len(f.Checks) == 0
			continue
		}
		if slices.ContainsFunc(f.Checks, func(c forge.Check) bool { return c.Name == name }) {
			continue
		}
		c := forge.Check{Name: name, Conclusion: "FAILURE", Required: all}
		stale := false
		for _, l := range latest {
			if l.Name != name {
				continue
			}
			o := forge.CheckOutcome(l)
			if o == "FAILURE" || o == "CANCELLED" {
				c = l
			} else {
				stale = all
			}
			break
		}
		if !stale {
			f.Checks = append(f.Checks, c)
		}
	}
	for _, name := range n.Weak {
		if !read && all && !slices.ContainsFunc(f.Checks, func(c forge.Check) bool { return c.Name == name }) {
			f.Checks = append(f.Checks, forge.Check{Name: name, Conclusion: "FAILURE"})
		}
	}
	if !read || n.News == "" || since.IsZero() {
		return f
	}
	for _, th := range d.Threads {
		if th.Resolved {
			continue
		}
		for i := len(th.Comments) - 1; i >= 0; i-- {
			c := th.Comments[i]
			if c.Author == d.Viewer || c.Pending || c.Created.Before(since) {
				continue
			}
			where := th.Path
			if th.Line > 0 {
				where += ":" + strconv.Itoa(th.Line)
			}
			f.Threads = append(f.Threads, Post{Author: c.Author, Where: where, Body: c.Body, At: c.Created, Thread: th.ID, URL: c.URL})
			break
		}
	}
	for _, e := range d.Events {
		if e.Kind == "IssueComment" && e.Actor != d.Viewer && !e.At.Before(since) {
			f.Comments = append(f.Comments, Post{Author: e.Actor, Body: e.Body, At: e.At})
		}
	}
	return f
}
