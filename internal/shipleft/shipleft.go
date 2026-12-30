package shipleft

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type Facts struct {
	Files, Others      bool
	Out                []review.Out
	Unpushed, OnOrigin bool
	Remote             bool
	PR                 string
	PushesOff, PRsOff  string
}

type Left struct {
	Commit, Push bool
	PR           string
	Less         string
}

func (l Left) Nothing() bool { return !l.Commit && !l.Push && l.PR == "" }

func (f Facts) Left() Left {
	l := f.left(f.Files)
	if l.Nothing() && l.Less == "" && f.Others {
		l = f.left(true)
	}
	return l
}

func (f Facts) left(commit bool) Left {
	l := Left{Commit: commit, Push: f.Remote && (commit || f.Unpushed)}
	if f.Remote && (l.Push || f.OnOrigin) {
		l.PR = f.PR
	}
	if l.Push && f.PushesOff != "" {
		l.Push, l.PR, l.Less = false, "", f.PushesOff
	}
	if l.PR != "" && f.PRsOff != "" {
		l.PR, l.Less = "", f.PRsOff
	}
	return l
}

func (f Facts) NothingWords(place string) string {
	if f.Unpushed && !f.Remote {
		return "the repository has no remote to push to"
	}
	if len(f.Out) > 0 {
		return review.OnlyLeftOut(f.Out, place)
	}
	return "nothing to ship" + core.Placed(" in ", place)
}

type Reads interface {
	Dirty(wt core.ID) (core.Dirty, bool)
	Freshness(wt core.ID) (core.Freshness, bool)
	KnownPullRequests(wt core.ID) (forge.PRList, bool)
	HostState(wt core.ID) forge.HostState
	Host(wt core.ID) forge.HostView
}

func Of(s *core.State, r Reads, wt core.ID, ag core.Agent) Facts {
	f, known := In(s, r, wt)
	f.PushesOff, f.PRsOff = off(s, r, wt)
	if !known || ag.InTurn() {
		return Facts{Files: true, Remote: f.Remote, PR: f.PR, PushesOff: f.PushesOff, PRsOff: f.PRsOff}
	}
	d, _ := r.Dirty(wt)
	files, out := ToCommit(s, wt, d)
	f.Files = ag.ToCommit(files, Paths(out)) > 0
	return f
}

func In(s *core.State, r Reads, wt core.ID) (f Facts, known bool) {
	f.PR, f.Remote = Goes(s, r, wt)
	d, ok := r.Dirty(wt)
	fr, read := r.Freshness(wt)
	if !ok || !d.Known || d.Err != "" || !read || !fr.Known || fr.Err != "" {
		f.Files = true
		return f, false
	}
	files, out := ToCommit(s, wt, d)
	f.Files, f.Others, f.Out = files > 0, files > 0, out
	if fr.State() != core.FreshMerged {
		f.Unpushed = fr.Unpushed() > 0
		f.OnOrigin = !fr.IsBase && fr.Pushed && fr.PushedAhead > 0 && fr.Ahead > 0
	}
	return f, true
}

func ToCommit(s *core.State, wt core.ID, d core.Dirty) (files int, out []review.Out) {
	if at, ok := s.Worktree(wt); ok {
		out = review.NotTaken(at.Changes, d)
	}
	return max(d.Files-len(out), 0), out
}

func AndLeftOut(n int) string {
	if n <= 0 {
		return ""
	}
	return " · " + strconv.Itoa(n) + " left out"
}

func Paths(out []review.Out) (paths []string) {
	for _, f := range out {
		paths = append(paths, f.Path)
	}
	return paths
}

func Goes(s *core.State, r Reads, wt core.ID) (pr string, remote bool) {
	pr, remote = r.Host(wt).Words.PR, true
	if r.HostState(wt).NoPRs() {
		pr = ""
	}
	if sp, ok := s.SpaceOfWorktree(wt); ok && len(sp.Worktrees) > 0 {
		switch fr, _ := r.Freshness(sp.Worktrees[0].ID); fr.Local {
		case core.NoRemote:
			remote = false
		case core.NothingPushed:
			pr = ""
		}
	}
	if at, ok := s.Worktree(wt); ok {
		if list, known := r.KnownPullRequests(wt); known {
			if _, open := list.OfWork(at.Branch, at.PushTo().Here()); open {
				pr = ""
			}
		}
	}
	return pr, remote
}

func off(s *core.State, r Reads, wt core.ID) (pushes, prs string) {
	sp, ok := s.SpaceOfWorktree(wt)
	if !ok {
		return "", ""
	}
	list, _ := r.KnownPullRequests(wt)
	if list.Repo.Name == "" {
		return "", ""
	}
	why := func(area core.GitHubArea, what string) string {
		if answer, _, _ := core.GitHubWriteOf(sp, list.Repo.String(), area, core.VisibilityUnknown); answer != core.GrantNo {
			return ""
		}
		return what + " are turned off in " + core.PermissionsPage(sp.Name)
	}
	return why(core.AreaCode, "pushes"), why(core.AreaPullRequests, r.Host(wt).Words.PR+"s")
}

type Request struct {
	Label, Text string
	Short       string
}

func RequestFor(l Left, place, name string, w forge.Words) Request {
	ask, work, in := "Ask "+name+" ", "Commit your work", core.Placed(" in ", place)
	if !l.Commit {
		work = "Push your work"
	}
	if l.PR != "" {
		r := Request{Label: ask + "for a " + w.PRTitle, Short: "Ask for a " + w.Short}
		switch {
		case l.Commit:
			r.Text = work + in + ", push it and open a " + l.PR + " with bento."
		case l.Push:
			r.Text = work + in + " and open a " + l.PR + " with bento."
		default:
			r.Text = "Open a " + l.PR + " for your work" + in + " with bento."
		}
		return r
	}
	switch {
	case l.Commit && l.Push:
		return Request{Label: ask + "to Commit and Push", Short: "Ask to Commit and Push", Text: work + in + " and push it with bento."}
	case l.Push:
		return Request{Label: ask + "to Push", Short: "Ask to Push", Text: work + in + " with bento."}
	case l.Commit:
		return Request{Label: ask + "to Commit", Short: "Ask to Commit", Text: work + in + " with bento."}
	}
	return Request{Label: ask + "to Ship"}
}
