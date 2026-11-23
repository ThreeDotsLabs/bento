package shipview

import (
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) RequestReviewWhereLines(x *uiview.RowView) []uiview.MergeLine {
	space := core.ID(x.It.Param("space"))
	on := u.hostOfSpace(space).Words.RefMark + x.It.Param("number")
	if t := x.It.Param("title"); t != "" {
		on += " " + t
	}
	if sp, ok := u.State().Space(core.ID(x.It.Param("space"))); ok {
		on += " (" + sp.Name + ")"
	}
	return []uiview.MergeLine{uiview.FactLine("where", "On", on+", as "+u.asWhomOn(space))}
}

func (u *ShipView) RequestReviewWhoLines(x *uiview.RowView) []uiview.MergeLine {
	d, _ := u.requestReviewDetail(x.It)
	var lines []uiview.MergeLine
	for _, login := range core.ReviewersOf(x.It) {
		text := login
		if said := lastReviewWords(d, login, u.Now()); said != "" {
			text += " " + said
		}
		lines = append(lines, uiview.FactLine("who:"+login, "Asks", text+" → review requested"))
	}
	if len(lines) == 0 {
		return []uiview.MergeLine{uiview.WarnLine("who", "Asks", "nobody: name a reviewer")}
	}
	return lines
}

func (u *ShipView) RequestReviewDoesLines(x *uiview.RowView) []uiview.MergeLine {
	logins := core.ReviewersOf(x.It)
	whose := core.AndList(logins) + "'s"
	if len(logins) > 1 {
		whose = "their"
	}
	w := u.hostOfSpace(core.ID(x.It.Param("space"))).Words
	n := w.RefMark + x.It.Param("number")
	return []uiview.MergeLine{
		uiview.FactLine("does", "Does", n+" goes back to "+whose+" review requests on "+w.Site+", as ↻ beside a reviewer's name there"),
		uiview.FactLine("not", "Doesn't", "post text or change code; asks "+core.AndList(logins)+" only"),
	}
}

func (u *ShipView) RequestReviewLook(it core.ApprovalItem) (value, sub string) {
	logins := core.ReviewersOf(it)
	on := u.hostOfSpace(core.ID(it.Param("space"))).Words.RefMark + it.Param("number")
	if t := it.Param("title"); t != "" {
		on += ", " + t
	}
	if len(logins) == 0 {
		return "nobody on " + on, "name a reviewer: click to edit"
	}
	d, _ := u.requestReviewDetail(it)
	var said []string
	for _, login := range logins {
		if w := lastReviewWords(d, login, u.Now()); w != "" {
			said = append(said, login+" "+w)
		}
	}
	sub = "back on their review requests; posts no text"
	if len(said) > 0 {
		sub = strings.Join(said, ", ") + " · " + sub
	}
	return core.AndList(logins) + " on " + on, sub
}

func (u *ShipView) asWhomOnGitHub() string {
	if u.Pulls() != nil {
		if login := u.Pulls().GitHubAuth().Login; login != "" {
			return login + " on GitHub"
		}
	}
	return "you on GitHub"
}

func (u *ShipView) requestReviewDetail(it core.ApprovalItem) (forge.Detail, bool) {
	sp, ok := u.State().Space(core.ID(it.Param("space")))
	if !ok || len(sp.Worktrees) == 0 || u.Pulls() == nil {
		return forge.Detail{}, false
	}
	n, _ := strconv.Atoi(it.Param("number"))
	return u.Pulls().PRDetail(sp.Worktrees[0].ID, n)
}

func lastReviewWords(d forge.Detail, login string, now time.Time) string {
	var last forge.Review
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
	return strings.TrimSpace(word + " " + uiview.Ago(now, last.Submitted))
}
