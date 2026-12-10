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
	RemEnv       ID
	Move         bool
}

func (ContinueByHand) isCommand() {}

type ContinueByHandRequested struct {
	PaneID       ID
	Branch, Part string
	Images       []PromptImage
	Files        []string
	Open         bool
	Effort       string
	RemEnv       ID
	Move         bool
}

func (ContinueByHandRequested) isEvent() {}

func (a *applier) continueByHand(c ContinueByHand) error {
	if why := a.s.ContinueRefused(c.PaneID, a.now); why != "" {
		return a.s.refusedWith(c.PaneID, a.now, "", why)
	}
	sp, own, _, _ := a.s.Pane(c.PaneID)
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
	if c.Move && c.RemEnv == own.RemEnv {
		return ValidationError{"closing claude here is for a copy that goes on another machine"}
	}
	if c.RemEnv != "" {
		if why := a.s.ContinueToRemEnvRefused(c.PaneID); why != "" {
			return ValidationError{why}
		}
		h := a.s.remEnv(c.RemEnv)
		switch {
		case h == nil:
			return NotFoundError{"remote environment", c.RemEnv}
		case a.s.RemEnvPlaceWhy(*h, sp.ID, a.now) != "":
			return ValidationError{h.Name + " " + a.s.RemEnvPlaceWhy(*h, sp.ID, a.now)}
		}
	}
	var files []string
	for _, f := range c.Files {
		if f = strings.TrimSpace(f); f != "" && !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	a.s.pane(c.PaneID).ContinueWords = c.Part
	a.beginMove(a.s.pane(c.PaneID), PendingContinue{Name: branch, To: c.RemEnv, Goes: c.Move, Open: c.Open, Part: strings.TrimSpace(c.Part), From: own.ID})
	a.emit(ContinueByHandRequested{PaneID: c.PaneID, Branch: branch, Part: strings.TrimSpace(c.Part), Images: ImagesIn(c.Part, c.Images), Files: files, Open: c.Open, Effort: c.Effort, RemEnv: c.RemEnv, Move: c.Move})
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
