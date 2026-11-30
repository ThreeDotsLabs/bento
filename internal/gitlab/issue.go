package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) Issue(ctx context.Context, repo forge.Repo, number int) (forge.IssueDetail, error) {
	project := repo.String()
	issuePath := fmt.Sprintf("%s/issues/%d", projectPath(project), number)
	var is struct {
		IID         int        `json:"iid"`
		Title       string     `json:"title"`
		Description string     `json:"description"`
		State       string     `json:"state"`
		WebURL      string     `json:"web_url"`
		CreatedAt   time.Time  `json:"created_at"`
		Labels      []string   `json:"labels"`
		Author      *restUser  `json:"author"`
		Assignees   []restUser `json:"assignees"`
		Milestone   *struct {
			ID    int    `json:"id"`
			Title string `json:"title"`
		} `json:"milestone"`
	}
	if _, err := c.rest(ctx, http.MethodGet, issuePath, nil, &is); err != nil {
		return forge.IssueDetail{}, err
	}
	d := forge.IssueDetail{Number: is.IID, Title: is.Title, Body: is.Description, URL: is.WebURL, Created: is.CreatedAt, Labels: is.Labels}
	for _, a := range is.Assignees {
		d.Assignees = append(d.Assignees, a.Username)
	}
	if is.Milestone != nil {
		d.Milestone, d.MilestoneNumber = is.Milestone.Title, is.Milestone.ID
	}
	switch is.State {
	case "opened":
		d.State = forge.StateOpen
	case "closed":
		d.State = forge.StateClosed
	default:
		return forge.IssueDetail{}, fmt.Errorf("GitLab's issue state %q is new to bento", is.State)
	}
	if is.Author != nil {
		d.Author = is.Author.Username
		a, err := c.association(ctx, project, is.Author.ID)
		if err != nil {
			return forge.IssueDetail{}, err
		}
		d.Association = a
	}
	var notes []noteREST
	if _, err := c.rest(ctx, http.MethodGet, issuePath+"/notes?sort=desc&order_by=created_at&per_page=50", nil, &notes); err != nil {
		return forge.IssueDetail{}, err
	}
	for i := len(notes) - 1; i >= 0; i-- {
		n := notes[i]
		if n.System {
			continue
		}
		d.Comments = append(d.Comments, forge.IssueComment{ID: noteID(n.ID), Author: n.Author.Username, Body: n.Body, Created: n.CreatedAt})
	}
	for _, linked := range []struct {
		path   string
		closes bool
	}{{issuePath + "/closed_by", true}, {issuePath + "/related_merge_requests?per_page=100", false}} {
		var mrs []linkedMR
		if _, err := c.rest(ctx, http.MethodGet, linked.path, nil, &mrs); err != nil {
			return forge.IssueDetail{}, err
		}
		for _, m := range mrs {
			l := m.toLinked(linked.closes)
			if m.SourceProjectID != 0 && m.SourceProjectID != m.TargetProjectID {
				fork, err := c.projectByID(ctx, m.SourceProjectID)
				if err != nil {
					return forge.IssueDetail{}, err
				}
				l.HeadRepo = fork.PathWithNamespace
			}
			d.Linked = addLinked(d.Linked, l)
		}
	}
	return d, nil
}

type linkedMR struct {
	IID             int    `json:"iid"`
	Title           string `json:"title"`
	State           string `json:"state"`
	WebURL          string `json:"web_url"`
	SourceBranch    string `json:"source_branch"`
	SourceProjectID int64  `json:"source_project_id"`
	TargetProjectID int64  `json:"target_project_id"`
	References      struct {
		Full string `json:"full"`
	} `json:"references"`
}

func (m linkedMR) toLinked(closes bool) forge.LinkedPR {
	state, err := stateOf(m.State)
	if err != nil {
		state = ""
	}
	l := forge.LinkedPR{Number: m.IID, Title: m.Title, State: state, URL: m.WebURL, Head: m.SourceBranch, Closes: closes}
	if repo, _, ok := strings.Cut(m.References.Full, "!"); ok {
		l.Repo = repo
	}
	return l
}

func addLinked(list []forge.LinkedPR, l forge.LinkedPR) []forge.LinkedPR {
	i := slices.IndexFunc(list, func(x forge.LinkedPR) bool { return x.Number == l.Number && strings.EqualFold(x.Repo, l.Repo) })
	if i >= 0 {
		list[i].Closes = list[i].Closes || l.Closes
		return list
	}
	return append(list, l)
}

func (c *Client) association(ctx context.Context, project string, userID int64) (string, error) {
	var m struct {
		Access int `json:"access_level"`
	}
	status, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/members/all/%d", projectPath(project), userID), nil, &m)
	if status == http.StatusNotFound {
		return "NONE", nil
	}
	if err != nil {
		return "", err
	}
	return associationOf(m.Access), nil
}
