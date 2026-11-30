package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	KindUpdateIssue ApprovalKind = "update_issue"
	KindOpenIssue   ApprovalKind = "open_issue"
)

const (
	IssueWordClose     = "close"
	IssueWordReopen    = "reopen"
	IssueWordEdit      = "edit"
	IssueWordLabels    = "labels"
	IssueWordAssignees = "assignees"
	IssueWordMilestone = "milestone"
)

const (
	IssueReasonCompleted  = "completed"
	IssueReasonNotPlanned = "not_planned"
	IssueReasonDuplicate  = "duplicate"
)

func IssueReasonWords(reason string, duplicateOf int) string {
	switch reason {
	case IssueReasonNotPlanned:
		return "as not planned"
	case IssueReasonDuplicate:
		return fmt.Sprintf("as a duplicate of #%d", duplicateOf)
	}
	return "as completed"
}

const (
	IssueParamRepo            = ParamRepo
	IssueParamReason          = "reason"
	IssueParamDuplicate       = "duplicate_of"
	IssueParamAdd             = "add"
	IssueParamRemove          = "remove"
	IssueParamLabels          = "labels"
	IssueParamAssignees       = "assignees"
	IssueParamMilestone       = "milestone"
	IssueParamMilestoneNumber = "milestone_number"
	IssueParamTitleWas        = "title_was"
	IssueParamBodyWas         = "body_was"
	IssueParamStateWas        = "state_was"
)

const OpenedIssueWords = "the issue above"

type IssueActionKind string

const (
	IssueClose     IssueActionKind = IssueWordClose
	IssueReopen    IssueActionKind = IssueWordReopen
	IssueEdit      IssueActionKind = IssueWordEdit
	IssueLabels    IssueActionKind = IssueWordLabels
	IssueAssignees IssueActionKind = IssueWordAssignees
	IssueMilestone IssueActionKind = IssueWordMilestone
	IssueComment   IssueActionKind = "comment"
)

type IssueAction struct {
	SpaceID        ID
	WorktreeID     ID
	Repo           string
	Number         int
	Kind           IssueActionKind
	Reason         string
	DuplicateOf    int
	Title, Body    *string
	Add, Remove    []string
	Milestone      int
	MilestoneTitle string
	Comment        string
	Link           string
}

type IssueCreate struct {
	SpaceID    ID
	WorktreeID ID
	Repo       string
	Title      string
	Body       string
	Labels     []string
	Assignees  []string
	Milestone  int
}

type IssueActionRequested struct{ Action IssueAction }
type IssueCreateRequested struct{ Create IssueCreate }

func (IssueAction) isCommand()        {}
func (IssueCreate) isCommand()        {}
func (IssueActionRequested) isEvent() {}
func (IssueCreateRequested) isEvent() {}

func issueRepoOK(repo string) bool {
	o, n, ok := strings.Cut(repo, "/")
	return ok && o != "" && n != ""
}

func IssueBusyKey(repo string, number int, kind IssueActionKind) string {
	return fmt.Sprintf("issue:%s#%d:%s", repo, number, kind)
}

func IssueCreateBusyKey(repo string) string { return "issue-new:" + repo }

func (a *applier) applyIssue(cmd Command) error {
	switch c := cmd.(type) {
	case IssueAction:
		if !issueRepoOK(c.Repo) || c.Number <= 0 {
			return ValidationError{"no issue"}
		}
		switch c.Kind {
		case IssueClose:
			switch c.Reason {
			case "", IssueReasonCompleted, IssueReasonNotPlanned:
			case IssueReasonDuplicate:
				if c.DuplicateOf <= 0 || c.DuplicateOf == c.Number {
					return ValidationError{"a duplicate names another issue"}
				}
			default:
				return ValidationError{"unknown reason " + c.Reason}
			}
		case IssueReopen, IssueMilestone:
		case IssueEdit:
			if c.Title == nil && c.Body == nil {
				return ValidationError{"nothing to edit"}
			}
			if c.Title != nil && strings.TrimSpace(*c.Title) == "" {
				return ValidationError{"the title can't be empty"}
			}
		case IssueLabels, IssueAssignees:
			if len(c.Add)+len(c.Remove) == 0 {
				return ValidationError{"nothing to change"}
			}
		case IssueComment:
			if strings.TrimSpace(c.Comment) == "" {
				return ValidationError{"the comment is empty"}
			}
		default:
			return ValidationError{"unknown issue action"}
		}
		a.emit(IssueActionRequested{Action: c})
		return nil
	case IssueCreate:
		if !issueRepoOK(c.Repo) {
			return ValidationError{"no repository"}
		}
		if strings.TrimSpace(c.Title) == "" {
			return ValidationError{"the title can't be empty"}
		}
		a.emit(IssueCreateRequested{Create: c})
		return nil
	}
	return ErrUnknownCommand
}

func IssueList(it ApprovalItem, key string) []string {
	var out []string
	_ = json.Unmarshal([]byte(it.Param(key)), &out)
	return out
}

func IssueListParam(xs []string) string {
	if len(xs) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(xs)
	return string(b)
}

func issueLeaving(it ApprovalItem) []string {
	if it.Kind == KindOpenIssue || it.Param(GitParamAction) == IssueWordEdit {
		return []string{"title", "body"}
	}
	return nil
}
