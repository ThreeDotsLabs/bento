package github

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Link struct {
	Repo   Repo
	Pull   bool
	Number int
}

func (l Link) Supported() bool { return l.Repo.Host == "github.com" }

func (l Link) String() string {
	if l.Number == 0 {
		return l.Repo.String()
	}
	return fmt.Sprintf("%s#%d", l.Repo, l.Number)
}

func ParseLink(raw string) (Link, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Link{}, errors.New("empty link")
	}
	if !strings.Contains(raw, "://") {
		repo, num, _ := strings.Cut(raw, "#")
		owner, name, ok := strings.Cut(repo, "/")
		if !ok || owner == "" || name == "" || strings.ContainsAny(name, "/ ") {
			return Link{}, fmt.Errorf("not a GitHub link: %q", raw)
		}
		l := Link{Repo: Repo{Host: "github.com", Owner: owner, Name: strings.TrimSuffix(name, ".git")}}
		if num != "" {
			n, err := strconv.Atoi(num)
			if err != nil || n <= 0 {
				return Link{}, fmt.Errorf("not a number after #: %q", raw)
			}
			l.Number = n
		}
		return l, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Link{}, err
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return Link{}, fmt.Errorf("no owner/name in %q", raw)
	}
	l := Link{Repo: Repo{Host: strings.ToLower(strings.TrimPrefix(u.Hostname(), "www.")), Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git")}}
	if len(parts) >= 4 {
		switch parts[2] {
		case "pull", "pulls":
			l.Pull = true
		case "issues":
		default:
			return l, nil
		}
		n, err := strconv.Atoi(parts[3])
		if err != nil || n <= 0 {
			return Link{}, fmt.Errorf("no number in %q", raw)
		}
		l.Number = n
	}
	return l, nil
}

type LinkedPR struct {
	Number   int
	Title    string
	State    string
	URL      string
	Repo     string
	Head     string
	HeadRepo string
	Closes   bool
}

type IssueComment struct {
	ID      string
	Author  string
	Body    string
	Created time.Time
}

type IssueDetail struct {
	Number      int
	Title       string
	Body        string
	State       string
	URL         string
	Author      string
	Association string
	Labels      []string
	Created     time.Time
	Linked      []LinkedPR
	Comments    []IssueComment
	IsPull      bool
}

func (d IssueDetail) Trusted() bool {
	switch d.Association {
	case "OWNER", "MEMBER", "COLLABORATOR":
		return true
	}
	return false
}

func AssociationWords(a string) string {
	switch a {
	case "OWNER":
		return "owner"
	case "MEMBER":
		return "member of the organization"
	case "COLLABORATOR":
		return "collaborator"
	case "CONTRIBUTOR":
		return "contributor"
	case "FIRST_TIME_CONTRIBUTOR":
		return "first-time contributor"
	case "FIRST_TIMER":
		return "first-timer on GitHub"
	case "MANNEQUIN":
		return "imported account"
	case "NONE", "":
		return "no connection to the repository"
	}
	return strings.ToLower(strings.ReplaceAll(a, "_", " "))
}

const prOfIssue = `number title state url repository{nameWithOwner} headRefName headRepository{nameWithOwner}`

func (c *Client) Issue(ctx context.Context, repo Repo, number int) (IssueDetail, error) {
	type pr struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		State  string `json:"state"`
		URL    string `json:"url"`
		Repo   *struct {
			Name string `json:"nameWithOwner"`
		} `json:"repository"`
		Head     string `json:"headRefName"`
		HeadRepo *struct {
			Name string `json:"nameWithOwner"`
		} `json:"headRepository"`
	}
	var out struct {
		Repository struct {
			Item *struct {
				Typename    string    `json:"__typename"`
				Number      int       `json:"number"`
				Title       string    `json:"title"`
				Body        string    `json:"body"`
				State       string    `json:"state"`
				URL         string    `json:"url"`
				Association string    `json:"authorAssociation"`
				Created     time.Time `json:"createdAt"`
				Author      *struct {
					Login string `json:"login"`
				} `json:"author"`
				Labels *struct {
					Nodes []struct {
						Name string `json:"name"`
					} `json:"nodes"`
				} `json:"labels"`
				ClosedBy *struct {
					Nodes []pr `json:"nodes"`
				} `json:"closedByPullRequestsReferences"`
				Timeline *struct {
					Nodes []struct {
						Source  *pr `json:"source"`
						Subject *pr `json:"subject"`
					} `json:"nodes"`
				} `json:"timelineItems"`
				Comments *struct {
					Nodes []struct {
						ID      string    `json:"id"`
						Body    string    `json:"body"`
						Created time.Time `json:"createdAt"`
						Author  *struct {
							Login string `json:"login"`
						} `json:"author"`
					} `json:"nodes"`
				} `json:"comments"`
			} `json:"issueOrPullRequest"`
		} `json:"repository"`
	}
	err := c.GraphQL(ctx, `query($owner:String!,$name:String!,$number:Int!){
  repository(owner:$owner,name:$name){issueOrPullRequest(number:$number){__typename
    ... on PullRequest{number title body state url authorAssociation author{login}}
    ... on Issue{number title body state url authorAssociation createdAt author{login} labels(first:20){nodes{name}}
      comments(last:50){nodes{id body createdAt author{login}}}
      closedByPullRequestsReferences(first:10,includeClosedPrs:true){nodes{`+prOfIssue+`}}
      timelineItems(first:50,itemTypes:[CROSS_REFERENCED_EVENT,CONNECTED_EVENT]){nodes{
        ... on CrossReferencedEvent{source{... on PullRequest{`+prOfIssue+`}}}
        ... on ConnectedEvent{subject{... on PullRequest{`+prOfIssue+`}}}}}}}}
}`, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}, &out)
	if err != nil {
		return IssueDetail{}, err
	}
	it := out.Repository.Item
	if it == nil {
		return IssueDetail{}, &Error{Status: 404, Message: fmt.Sprintf("no issue #%d in %s", number, repo)}
	}
	d := IssueDetail{Number: it.Number, Title: it.Title, Body: it.Body, State: it.State, URL: it.URL, Association: it.Association, Created: it.Created, IsPull: it.Typename == "PullRequest"}
	if it.Author != nil {
		d.Author = it.Author.Login
	}
	if it.Labels != nil {
		for _, l := range it.Labels.Nodes {
			d.Labels = append(d.Labels, l.Name)
		}
	}
	if it.Comments != nil {
		for _, n := range it.Comments.Nodes {
			c := IssueComment{ID: n.ID, Body: n.Body, Created: n.Created}
			if n.Author != nil {
				c.Author = n.Author.Login
			}
			d.Comments = append(d.Comments, c)
		}
	}
	add := func(p *pr, closes bool) {
		if p == nil || p.Number == 0 {
			return
		}
		l := LinkedPR{Number: p.Number, Title: p.Title, State: p.State, URL: p.URL, Head: p.Head, Closes: closes}
		if p.Repo != nil {
			l.Repo = p.Repo.Name
		}
		if p.HeadRepo != nil && !strings.EqualFold(p.HeadRepo.Name, l.Repo) {
			l.HeadRepo = p.HeadRepo.Name
		}
		for i, x := range d.Linked {
			if x.Number == l.Number && strings.EqualFold(x.Repo, l.Repo) {
				d.Linked[i].Closes = x.Closes || closes
				return
			}
		}
		d.Linked = append(d.Linked, l)
	}
	if it.ClosedBy != nil {
		for i := range it.ClosedBy.Nodes {
			add(&it.ClosedBy.Nodes[i], true)
		}
	}
	if it.Timeline != nil {
		for _, n := range it.Timeline.Nodes {
			add(n.Source, false)
			add(n.Subject, false)
		}
	}
	return d, nil
}

func (c *Client) File(ctx context.Context, repo Repo, path, ref string) (text string, ok bool, err error) {
	var out struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	p := "/repos/" + repo.String() + "/contents/" + strings.TrimPrefix(path, "/")
	if ref != "" {
		p += "?ref=" + url.QueryEscape(ref)
	}
	status, err := c.REST(ctx, http.MethodGet, p, nil, &out)
	if status == http.StatusNotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if out.Encoding != "base64" {
		return out.Content, true, nil
	}
	b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
	if err != nil {
		return "", false, fmt.Errorf("GitHub's copy of %s: %w", path, err)
	}
	return string(b), true, nil
}
