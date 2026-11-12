package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

var requestReviewSections = []rowSection{
	{name: "where", lines: func(u *UI, x *rowView) []mergeLine {
		on := "#" + x.it.Param("number")
		if t := x.it.Param("title"); t != "" {
			on += " " + t
		}
		if sp, ok := u.state.Space(core.ID(x.it.Param("space"))); ok {
			on += " (" + sp.Name + ")"
		}
		return []mergeLine{factLine("where", "On", on+", as "+u.asWhomOnGitHub())}
	}},
	{name: "who", lines: func(u *UI, x *rowView) []mergeLine {
		d, _ := u.requestReviewDetail(x.it)
		var lines []mergeLine
		for _, login := range core.ReviewersOf(x.it) {
			text := login
			if said := lastReviewWords(d, login, u.now); said != "" {
				text += " " + said
			}
			lines = append(lines, factLine("who:"+login, "Asks", text+" → review requested"))
		}
		if len(lines) == 0 {
			return []mergeLine{warnLine("who", "Asks", "nobody: name a reviewer")}
		}
		return lines
	}},
	{name: "does", lines: func(u *UI, x *rowView) []mergeLine {
		logins := core.ReviewersOf(x.it)
		whose := core.AndList(logins) + "'s"
		if len(logins) > 1 {
			whose = "their"
		}
		n := "#" + x.it.Param("number")
		return []mergeLine{
			factLine("does", "Does", n+" goes back to "+whose+" review requests on GitHub, as ↻ beside a reviewer's name there"),
			factLine("not", "Doesn't", "post text or change code; asks "+core.AndList(logins)+" only"),
		}
	}},
}

func (u *UI) asWhomOnGitHub() string {
	if u.pulls != nil {
		if login := u.pulls.GitHubAuth().Login; login != "" {
			return login + " on GitHub"
		}
	}
	return "you on GitHub"
}

func (u *UI) requestReviewDetail(it core.ApprovalItem) (github.Detail, bool) {
	sp, ok := u.state.Space(core.ID(it.Param("space")))
	if !ok || len(sp.Worktrees) == 0 || u.pulls == nil {
		return github.Detail{}, false
	}
	n, _ := strconv.Atoi(it.Param("number"))
	return u.pulls.PRDetail(sp.Worktrees[0].ID, n)
}

func lastReviewWords(d github.Detail, login string, now time.Time) string {
	var last github.Review
	for _, r := range d.Reviews {
		if strings.EqualFold(r.Author, login) && r.State != "PENDING" && r.Submitted.After(last.Submitted) {
			last = r
		}
	}
	if last.Author == "" {
		return ""
	}
	word := map[string]string{"APPROVED": "approved", "CHANGES_REQUESTED": "asked for changes", "COMMENTED": "commented", "DISMISSED": "was dismissed"}[last.State]
	if word == "" {
		word = strings.ToLower(last.State)
	}
	return strings.TrimSpace(word + " " + ago(now, last.Submitted))
}
