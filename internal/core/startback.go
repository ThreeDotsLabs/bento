package core

import (
	"strings"
	"time"
)

type StartBack struct {
	Start  NewWorktree   `json:"start"`
	Failed *StartFailure `json:"failed,omitempty"`
}

type StartFailure struct {
	At     time.Time `json:"at"`
	Why    string    `json:"why"`
	Said   string    `json:"said,omitempty"`
	Notice ID        `json:"notice,omitempty"`
}

func (f StartFailure) Words() string {
	why := strings.TrimRight(strings.TrimSpace(f.Why), ".")
	return "Not created at " + f.At.Local().Format("15:04") + ": " + why + ". Nothing was made."
}

type GiveBackStart struct {
	Start  NewWorktree
	Failed *StartFailure
}

type SetStartBack struct {
	SpaceID ID
	Start   *NewWorktree
}

func (GiveBackStart) isCommand() {}
func (SetStartBack) isCommand()  {}

func (a *applier) applyStartBack(cmd Command) error {
	switch c := cmd.(type) {
	case GiveBackStart:
		sp := a.s.space(c.Start.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.Start.SpaceID}
		}
		req := c.Start
		if text := strings.TrimSpace(req.Prompt); text != "" && req.Tab != PaneShell {
			images := ImagesIn(req.Prompt, req.Images)
			words := req.Prompt
			if draft := strings.TrimSpace(sp.TaskDraft); draft != "" && draft != text {
				words, images = JoinPrompts(req.Prompt, images, sp.TaskDraft, sp.TaskDraftImages)
			}
			if strings.TrimSpace(words) != strings.TrimSpace(sp.TaskDraft) {
				sp.TaskDraftAt = a.now
			}
			sp.TaskDraft, sp.TaskDraftImages = words, ImagesIn(words, images)
		}
		if req.Sheet {
			sp.StartBack = &StartBack{Start: picksOf(req), Failed: c.Failed}
		}
		delete(a.s.FirstTabs, firstTabKey(sp.ID, req.Branch))
		return nil
	case SetStartBack:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if c.Start == nil {
			sp.StartBack = nil
			return nil
		}
		back := &StartBack{Start: picksOf(*c.Start)}
		back.Start.SpaceID, back.Start.Sheet = sp.ID, true
		if sp.StartBack != nil {
			back.Failed = sp.StartBack.Failed
		}
		sp.StartBack = back
		return nil
	}
	return ErrUnknownCommand
}

func picksOf(req NewWorktree) NewWorktree {
	req.Prompt, req.Images = "", nil
	req.For, req.MovedFrom, req.Moves, req.NoTab = "", nil, false, false
	return req
}

const StartKnownFor = 30 * time.Second

const (
	WayReview = "Review…"
	WayChoose = "Choose…"
)

type KnownStop struct {
	Words   string
	Way     string
	Network bool
}

func (s *State) StartKnownStop(space, remEnv ID, sandbox *SandboxType, now time.Time) (KnownStop, bool) {
	sp := s.space(space)
	if sp == nil {
		return KnownStop{}, false
	}
	if w := s.StartStops(space); w != nil {
		return KnownStop{Words: w.Space + "'s space.yml waits for your answer: nothing starts in " + w.Space + " until you answer.", Way: WayReview}, true
	}
	if remEnv == "" {
		t := sp.Sandbox.Type
		if sandbox == nil || *sandbox == t {
			if t.Containers() && sp.Sandbox.Network == NetUnset {
				return KnownStop{Words: t.Name() + " has no network in " + sp.Name + ": nothing starts there until you choose one.", Way: WayChoose, Network: true}, true
			}
		}
		return KnownStop{}, false
	}
	f, ok := s.Reached(remEnv)
	h, known := s.RemEnv(remEnv)
	if !ok || !known || !f.Down() || f.At.IsZero() || now.Sub(f.At) > StartKnownFor {
		return KnownStop{}, false
	}
	words := ReachTitle(h.Name, f)
	if f.Phase == ReachRefused {
		words = ReachRefusedTitle(h.Name)
	}
	if why := strings.TrimSpace(f.Why); why != "" {
		words += ": " + why
	}
	return KnownStop{Words: words + ". Nothing starts there until it answers.", Way: WayChoose}, true
}

func (s *State) FirstTab(space ID, branch string) (NewWorktree, bool) {
	first, ok := s.FirstTabs[firstTabKey(space, branch)]
	return first, ok
}
