package core

import (
	"slices"
	"strings"
	"time"
)

type PRDraft struct {
	Title       string            `json:"title,omitempty"`
	Body        string            `json:"body,omitempty"`
	Base        string            `json:"base,omitempty"`
	Draft       bool              `json:"draft,omitempty"`
	Reviewers   []string          `json:"reviewers,omitempty"`
	Attachments []string          `json:"attachments,omitempty"`
	By          string            `json:"by,omitempty"`
	At          time.Time         `json:"at,omitzero"`
	Took        time.Duration     `json:"took,omitempty"`
	Commits     int               `json:"commits,omitempty"`
	Proposed    map[string]string `json:"proposed,omitempty"`
}

func (d PRDraft) Gave(field string) string {
	if v, ok := d.Proposed[field]; ok {
		return v
	}
	switch field {
	case "title":
		return d.Title
	case "body":
		return d.Body
	}
	return ""
}

const ParamAttachments = "attachments"

const ParamAttachmentsIn = "attachments_in"

func AttachmentsOf(it ApprovalItem) []string {
	return SplitAttachments(it.Param(ParamAttachments))
}

func SplitAttachments(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func JoinAttachments(paths []string) string { return strings.Join(paths, "\n") }

var PRDraftFields = []string{"title", "body", "base", "draft", "reviewers"}

func Logins(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		p = strings.TrimPrefix(strings.TrimSpace(p), "@")
		if p != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, p) }) {
			out = append(out, p)
		}
	}
	return out
}

func PRDraftOf(it ApprovalItem) PRDraft {
	d := PRDraft{Title: it.Param("title"), Body: it.Param("body"), Base: it.Param("base"),
		Draft: it.Param("draft") == "true", Reviewers: Logins(it.Param("reviewers")), Attachments: AttachmentsOf(it)}
	for _, k := range []string{"title", "body"} {
		if v, ok := it.Proposed[k]; ok {
			if d.Proposed == nil {
				d.Proposed = map[string]string{}
			}
			d.Proposed[k] = v
		}
	}
	return d
}

func (a *applier) syncPRDraft(card *ApprovalCard, it *ApprovalItem) {
	if it.Kind != KindOpenPR || it.Step == nil {
		return
	}
	_, wt := a.s.worktree(it.Step.Worktree)
	if wt == nil {
		return
	}
	d := PRDraftOf(*it)
	if old := wt.PR.Draft; old != nil {
		d.By, d.At, d.Took, d.Commits = old.By, old.At, old.Took, old.Commits
		if _, own := it.Params[ParamAttachments]; !own {
			d.Attachments = old.Attachments
		}
	}
	if d.By == "" {
		d.By = card.CallerName
	}
	if d.At.IsZero() {
		d.At = a.now
	}
	wt.PR.Draft = &d
	a.emit(PRChanged{wt.ID})
}

type PRWritten struct {
	WorktreeID ID
	Draft      PRDraft
}

type DropPRDraft struct{ WorktreeID ID }

type AttachToPR struct {
	WorktreeID ID
	Number     int
	Paths      []string
}

type PRAttachRequested struct{ Attach AttachToPR }

func (PRWritten) isCommand()   {}
func (DropPRDraft) isCommand() {}
func (AttachToPR) isCommand()  {}

func (PRAttachRequested) isEvent() {}

func (a *applier) applyPRDraft(cmd Command) error {
	switch c := cmd.(type) {
	case PRWritten:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(c.Draft.Title) == "" {
			return ValidationError{"a pull request needs a title"}
		}
		d := c.Draft
		wt.PR.Draft = &d
		a.emit(PRChanged{wt.ID})
		return nil
	case AttachToPR:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Number <= 0 || len(c.Paths) == 0 {
			return ValidationError{"nothing to attach"}
		}
		a.emit(PRAttachRequested{c})
		return nil
	case DropPRDraft:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.PR.Draft == nil {
			return nil
		}
		wt.PR.Draft = nil
		a.emit(PRChanged{wt.ID})
		return nil
	}
	return ErrUnknownCommand
}
