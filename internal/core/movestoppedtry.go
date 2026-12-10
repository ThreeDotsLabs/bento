package core

import "strings"

const StoppedByMove = "by bento, after a move that stopped"

const (
	CutByQuit    = "by bento, after a move a quit cut off"
	DidntRunMove = "by bento, after a move that didn't run"
)

func LeftByStoppedMove(by string) bool {
	return by == StoppedByMove || by == CutByQuit || by == DidntRunMove
}

type KeepLeftByMove struct {
	WorktreeID ID
	Of         MadeForMove
}

func (KeepLeftByMove) isCommand() {}

type StoppedTry struct {
	Branch, Head string
}

func (s *State) StoppedTries(space, place, pane, source ID) []StoppedTry {
	return s.stoppedTries(space, place, pane, source, false)
}

func (s *State) StoppedTriesHeld(space, place, pane, source ID) []StoppedTry {
	return s.stoppedTries(space, place, pane, source, true)
}

func (s *State) stoppedTries(space, place, pane, source ID, held bool) []StoppedTry {
	if pane == "" || source == "" {
		return nil
	}
	var out []StoppedTry
	for _, r := range s.Removed {
		wt, by := r.Worktree, r.Worktree.LeftByMove
		if r.SpaceID != space || wt.RemEnv != place || by == nil || !LeftByStoppedMove(r.By) || !r.Gone {
			continue
		}
		if by.Pane != pane || by.Source != source || wt.Branch == "" || wt.Branch == "HEAD" || by.Head == "" {
			continue
		}
		if _, open := s.MoveBranchOpen(space, place, wt.Branch); open && !held {
			continue
		}
		out = append(out, StoppedTry{Branch: wt.Branch, Head: by.Head})
	}
	return out
}

func MoveTriedWords(f MoveFacts, beside, to string) string {
	var out string
	if f.BesideSkipped != "" {
		out += "; " + f.BesideSkipped + " on " + to + ", which a stopped try of this move left, stays as it is (" + f.BesideSkippedWhy + "): the move goes on " + beside
	}
	if len(f.BesideLeft) > 0 {
		out += "; what its other stopped tries left stays in Removed Worktrees for its days (" + strings.Join(f.BesideLeft, ", ") + ")"
	}
	return out
}

func MoveTriedRow(beside, to string) string {
	return beside + " on " + to + " is what this move's stopped try left: the move uses it"
}
