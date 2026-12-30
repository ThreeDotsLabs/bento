package forge

import (
	"fmt"
	"strings"
	"time"
)

type IssueSummary struct {
	Number      int
	Title       string
	URL         string
	State       string
	StateReason string
	Author      string
	Labels      []Label
	Assignees   []string
	Milestone   string
	Created     time.Time
	Updated     time.Time
	Comments    int
}

type IssueSearch struct {
	Total  int
	Issues []IssueSummary
}

type Label struct {
	Name        string
	Color       string
	Description string
}

type IssueList struct {
	Total    int
	Enabled  bool
	Issues   []IssueSummary
	ListedAt time.Time
}

type IssueState string

const (
	IssuesOpen   IssueState = "OPEN"
	IssuesClosed IssueState = "CLOSED"
)

type NewIssue struct {
	Title     string
	Body      string
	Labels    []string
	Assignees []string
	Milestone int
}

type CloseReason string

const (
	ClosedCompleted  CloseReason = "COMPLETED"
	ClosedNotPlanned CloseReason = "NOT_PLANNED"
	ClosedDuplicate  CloseReason = "DUPLICATE"
)

type Milestone struct {
	Number int
	Title  string
	Due    time.Time
}

func MilestoneNumber(ms []Milestone, name string) (int, bool) {
	name = strings.TrimSpace(name)
	for _, m := range ms {
		if strings.EqualFold(m.Title, name) || fmt.Sprint(m.Number) == name {
			return m.Number, true
		}
	}
	return 0, false
}

type RepoChoices struct {
	Labels     []Label
	People     []string
	Milestones []Milestone
}

func (ch RepoChoices) LabelNamed(name string) (Label, bool) {
	for _, l := range ch.Labels {
		if strings.EqualFold(l.Name, strings.TrimSpace(name)) {
			return l, true
		}
	}
	return Label{}, false
}

func (ch RepoChoices) Person(login string) (string, bool) {
	login = strings.TrimPrefix(strings.TrimSpace(login), "@")
	for _, p := range ch.People {
		if strings.EqualFold(p, login) {
			return p, true
		}
	}
	return "", false
}
