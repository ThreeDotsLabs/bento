package mcp

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	GitHubName     = "github"
	GitHubURL      = "https://api.githubcopilot.com/mcp/readonly"
	GitHubToolsets = "context,repos,git,issues,labels,pull_requests,actions,code_quality,code_security,dependabot,secret_protection,security_advisories,discussions,users"
)

func GitHubServer() Server {
	return Server{
		Name: GitHubName, Source: FromBento, Transport: HTTP, URL: GitHubURL,
		Headers: map[string]string{"X-MCP-Toolsets": GitHubToolsets},
	}
}

type GitHubCall struct {
	Repo   string
	Area   core.GitHubArea
	What   string
	Number int
}

var (
	searchRepo  = regexp.MustCompile(`(?:^|\s)repo:([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
	searchOwner = regexp.MustCompile(`(?:^|\s)(?:user|org):([A-Za-z0-9-]+)`)
)

func ReadOf(tool string, args json.RawMessage) GitHubCall {
	var a struct {
		Owner      string `json:"owner"`
		Repo       string `json:"repo"`
		Path       string `json:"path"`
		Number     *int   `json:"issue_number"`
		PullNumber *int   `json:"pullNumber"`
		PullNum2   *int   `json:"pull_number"`
		Query      string `json:"query"`
	}
	_ = json.Unmarshal(args, &a)
	c := GitHubCall{Area: AreaOf(tool)}
	switch {
	case a.Owner != "" && a.Repo != "":
		c.Repo = a.Owner + "/" + a.Repo
	case searchRepo.MatchString(a.Query):
		c.Repo = searchRepo.FindStringSubmatch(a.Query)[1]
	case searchOwner.MatchString(a.Query):
		c.Repo = searchOwner.FindStringSubmatch(a.Query)[1] + "/*"
	default:
		c.Repo = core.EveryOtherRepo
	}
	name := a.Repo
	if name == "" {
		name = c.Repo
	}
	switch n := firstOf(a.Number, a.PullNumber, a.PullNum2); {
	case n != nil:
		c.What, c.Number = fmt.Sprintf("%s › #%d", name, *n), *n
	case a.Path != "":
		c.What = name + " › " + a.Path
	case a.Query != "":
		c.What = "search " + a.Query
	default:
		c.What = name
	}
	return c
}

func firstOf(ns ...*int) *int {
	for _, n := range ns {
		if n != nil {
			return n
		}
	}
	return nil
}

func AreaOf(tool string) core.GitHubArea {
	t := strings.ToLower(tool)
	switch {
	case t == "get_me", strings.HasPrefix(t, "get_team"), t == "search_users":
		return core.AreaAccount
	case strings.Contains(t, "pull_request"):
		return core.AreaPullRequests
	case strings.Contains(t, "issue"), strings.Contains(t, "sub_issue"), strings.Contains(t, "label"):
		return core.AreaIssues
	case strings.HasPrefix(t, "actions_"), strings.Contains(t, "workflow"), strings.Contains(t, "job"), strings.Contains(t, "artifact"):
		return core.AreaCI
	case strings.Contains(t, "code_scanning"), strings.Contains(t, "secret_scanning"), strings.Contains(t, "dependabot"), strings.Contains(t, "security"):
		return core.AreaSecurity
	case strings.Contains(t, "discussion"):
		return core.AreaDiscussions
	}
	return core.AreaCode
}
