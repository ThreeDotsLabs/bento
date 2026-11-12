package github

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type Sent struct {
	ID        string
	Author    string
	Body      string
	At        time.Time
	ThreadID  string
	Path      string
	Line      int
	StartLine int
	Side      string
	Pending   bool
	Review    string
}

const sentSkew = 2 * time.Minute

func (s Sent) same(id, author, body string, at time.Time) bool {
	if s.ID != "" && id != "" {
		return s.ID == id
	}
	return author == s.Author && strings.TrimSpace(body) == strings.TrimSpace(s.Body) && !at.Before(s.At.Add(-sentSkew))
}

func Overlay(read Detail, sent []Sent) (Detail, []Sent) {
	if len(sent) == 0 {
		return read, nil
	}
	d := read
	var left []Sent
	ownEvents, ownThreads := false, false
	threads := func() {
		if !ownThreads {
			d.Threads, ownThreads = slices.Clone(d.Threads), true
		}
	}
	for _, s := range sent {
		switch {
		case s.Path != "":
			if slices.ContainsFunc(read.Threads, func(t Thread) bool { return s.isThread(t) }) {
				continue
			}
			threads()
			id := s.ID
			if id == "" {
				id = fmt.Sprintf("sent:%s:%d:%d", s.Path, s.Line, s.At.UnixNano())
			}
			d.Threads = append(d.Threads, Thread{ID: id, Path: s.Path, Line: s.Line, StartLine: s.StartLine, Side: s.Side, Comments: []ThreadComment{
				{Author: s.Author, Body: s.Body, Created: s.At, Pending: s.Pending, Sent: true},
			}})
		case s.ThreadID != "":
			i := slices.IndexFunc(read.Threads, func(t Thread) bool { return t.ID == s.ThreadID })
			if i < 0 {
				left = append(left, s)
				continue
			}
			if slices.ContainsFunc(read.Threads[i].Comments, func(c ThreadComment) bool { return s.same(c.ID, c.Author, c.Body, c.Created) }) {
				continue
			}
			threads()
			t := d.Threads[i]
			t.Comments = append(slices.Clip(t.Comments), ThreadComment{ID: s.ID, Author: s.Author, Body: s.Body, Created: s.At, Pending: s.Pending, Sent: true})
			d.Threads[i] = t
		default:
			if slices.ContainsFunc(read.Events, func(e Event) bool {
				return e.Kind == "IssueComment" && s.same(e.ID, e.Actor, e.Body, e.At)
			}) {
				continue
			}
			if !ownEvents {
				d.Events, ownEvents = slices.Clone(d.Events), true
			}
			d.Events = append(d.Events, Event{Kind: "IssueComment", ID: s.ID, Actor: s.Author, At: s.At, Body: s.Body, Sent: true})
		}
		if s.Pending && s.Review != "" && d.PendingReview == "" {
			d.PendingReview = s.Review
		}
		left = append(left, s)
	}
	return d, left
}

func (s Sent) isThread(t Thread) bool {
	if s.ID != "" && t.ID != "" {
		return s.ID == t.ID
	}
	return t.Path == s.Path && t.Line == s.Line && len(t.Comments) > 0 &&
		s.same("", t.Comments[0].Author, t.Comments[0].Body, t.Comments[0].Created)
}

func Submitted(sent []Sent) []Sent {
	out := slices.Clone(sent)
	for i := range out {
		out[i].Pending, out[i].Review = false, ""
	}
	return out
}
