package core

import (
	"slices"
	"strings"
)

type ContinueByHand struct {
	PaneID       ID
	Branch, Part string
	Images       []PromptImage
	Files        []string
	Open         bool
	Effort       string
}

func (ContinueByHand) isCommand() {}

type ContinueByHandRequested struct {
	PaneID       ID
	Branch, Part string
	Images       []PromptImage
	Files        []string
	Open         bool
	Effort       string
}

func (ContinueByHandRequested) isEvent() {}

func (a *applier) continueByHand(c ContinueByHand) error {
	if why := a.s.ContinueRefused(c.PaneID); why != "" {
		return ValidationError{why}
	}
	_, own, _, _ := a.s.Pane(c.PaneID)
	branch := strings.TrimSpace(c.Branch)
	switch {
	case strings.TrimSpace(c.Part) == "":
		return ValidationError{"its part of the work is empty: say what the copy does there"}
	case branch == "":
		return ValidationError{"the new worktree's branch needs a name"}
	case own.Branch == "" || own.Branch == "HEAD":
		return ValidationError{NoBranchWords(own.DisplayName())}
	}
	if err := CheckEffort(c.Effort); err != nil {
		return ValidationError{err.Error()}
	}
	var files []string
	for _, f := range c.Files {
		if f = strings.TrimSpace(f); f != "" && !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	a.s.pane(c.PaneID).ContinueWords = c.Part
	a.emit(ContinueByHandRequested{PaneID: c.PaneID, Branch: branch, Part: strings.TrimSpace(c.Part), Images: ImagesIn(c.Part, c.Images), Files: files, Open: c.Open, Effort: c.Effort})
	return nil
}

type TakeContinueWords struct{ PaneID ID }

func (TakeContinueWords) isCommand() {}

func (s *State) ContinueWordsBack(paneID ID) string {
	if p := s.pane(paneID); p != nil {
		return p.ContinueWords
	}
	return ""
}

func NoBranchWords(worktree string) string {
	return worktree + " has no branch checked out: a new worktree starts from its branch"
}

func (s *State) continueMaking(paneID ID) (string, bool) {
	for _, first := range s.FirstTabs {
		if first.For != paneID || paneID == "" {
			continue
		}
		branch := strings.TrimSpace(first.Branch)
		if _, running := s.RunningCreate(first.SpaceID, branch); running {
			return branch, true
		}
	}
	return "", false
}
