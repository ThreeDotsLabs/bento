package github

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func (c *Client) ByNumber(ctx context.Context, repo forge.Repo, number int, _ bool) (forge.Numbered, error) {
	if err := c.checkRepo(repo); err != nil {
		return forge.Numbered{}, err
	}
	var out struct {
		Repository *struct {
			Item *struct {
				Typename string     `json:"__typename"`
				Number   int        `json:"number"`
				Title    string     `json:"title"`
				URL      string     `json:"url"`
				State    string     `json:"state"`
				Draft    bool       `json:"isDraft"`
				Closed   *time.Time `json:"closedAt"`
				Head     string     `json:"headRefName"`
				HeadRepo *struct {
					Name string `json:"nameWithOwner"`
				} `json:"headRepository"`
			} `json:"issueOrPullRequest"`
		} `json:"repository"`
	}
	err := c.GraphQL(ctx, `query($owner:String!,$name:String!,$number:Int!){
  repository(owner:$owner,name:$name){issueOrPullRequest(number:$number){__typename
    ... on Issue{number title url state closedAt}
    ... on PullRequest{number title url state closedAt isDraft headRefName headRepository{nameWithOwner}}
  }}}`, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}, &out)
	if out.Repository != nil && out.Repository.Item == nil {
		var said *forge.Error
		if err == nil || errors.As(err, &said) && !said.SAML && strings.HasPrefix(said.Message, "Could not resolve") {
			return forge.Numbered{}, forge.ErrNoNumber
		}
	}
	if err != nil {
		return forge.Numbered{}, err
	}
	if out.Repository == nil {
		return forge.Numbered{}, &forge.Error{Status: 404, Message: "no repository " + repo.String()}
	}
	it := out.Repository.Item
	n := forge.Numbered{Number: it.Number, Pull: it.Typename == "PullRequest", Title: it.Title, URL: it.URL, State: it.State, Draft: it.Draft, Head: it.Head}
	if it.Closed != nil {
		n.Closed = *it.Closed
	}
	if it.HeadRepo != nil {
		n.HeadRepo = it.HeadRepo.Name
	}
	return n, nil
}
