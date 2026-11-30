package forge

import (
	"fmt"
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
	Number          int
	Title           string
	Body            string
	State           string
	URL             string
	Author          string
	Association     string
	Labels          []string
	LabelColors     []string
	Assignees       []string
	Milestone       string
	MilestoneNumber int
	StateReason     string
	Created         time.Time
	Linked          []LinkedPR
	Comments        []IssueComment
	IsPull          bool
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
