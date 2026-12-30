package core

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type RemEnvInk uint8

const (
	RemEnvInkText RemEnvInk = iota
	RemEnvInkDim
	RemEnvInkAmber
	RemEnvInkRed
)

const (
	SetUpLabel         = "Set Up…"
	ContinueSetupLabel = "Continue Setup"
	ShowSetupLabel     = "Show Setup"
)

const RemoveServerAgainLabel = "Remove bento's Server…"

type RemEnvStateFacts struct {
	Cut        string
	Reach      ReachFact
	Reached    bool
	ReadFailed bool
	UpdateDue  bool
}

type RemEnvFactsSource interface {
	RemEnvLive(id ID) (remenv.Live, bool)
	RemEnvServerAskOn(id ID) (ServerRemoveAsk, bool)
	RemEnvCarried(arch string) remenv.Carried
}

func (s *State) RemEnvStateFactsOf(h RemEnv, src RemEnvFactsSource) RemEnvStateFacts {
	var f RemEnvStateFacts
	f.Reach, f.Reached = s.Reached(h.ID)
	if src == nil {
		return f
	}
	l, _ := src.RemEnvLive(h.ID)
	f.ReadFailed = l.Problem != ""
	if _, asked := src.RemEnvServerAskOn(h.ID); h.ServerRemoval != nil && !asked && l.Doing == "" {
		f.Cut = CutServerRemovalLine(h.Name, *h.ServerRemoval)
	}
	if h.Revision != 0 {
		due, _ := remenv.UpdateDue(src.RemEnvCarried(h.Facts.Arch), h.Revision, l.Hello)
		f.UpdateDue = due && l.Doing == ""
	}
	return f
}

type RemEnvState struct {
	Words        string
	Ink          RemEnvInk
	Setup        string
	Button       string
	NotAnswering bool
	Unread       bool
}

func RemEnvStateOf(h RemEnv, f RemEnvStateFacts) RemEnvState {
	st := setupStateOf(h)
	if f.Reached && f.Reach.Down() && f.Reach.Shown() {
		st.Words, st.Ink, st.NotAnswering = "Doesn't answer · "+ReachToolWords(f.Reach), RemEnvInkRed, true
	}
	if f.Cut != "" {
		st.Words, st.Ink, st.Button = f.Cut, RemEnvInkText, RemoveServerAgainLabel
		return st
	}
	if st.Words == "Ready" {
		switch {
		case f.ReadFailed:
			st.Words, st.Ink, st.Unread = "Can't be read now", RemEnvInkRed, true
		case f.UpdateDue:
			st.Words = "Ready · an update of bento's server waits"
		}
	}
	return st
}

func setupStateOf(h RemEnv) RemEnvState {
	switch h.Setup.State {
	case SetupRunning:
		w := "Setting up"
		if i, s, ok := h.Setup.stepAt(StepNow, StepWaits); ok {
			w += fmt.Sprintf(" · step %d of %d: %s", i+1, len(h.Setup.Steps), s.Name)
		}
		return RemEnvState{Words: w, Setup: ShowSetupLabel, Button: ShowSetupLabel}
	case SetupWaits:
		w := "Setup waits for you"
		if i, _, ok := h.Setup.stepAt(StepWaits); ok {
			w += fmt.Sprintf(" at step %d", i+1)
		}
		return RemEnvState{Words: w, Ink: RemEnvInkAmber, Setup: ContinueSetupLabel, Button: ContinueSetupLabel}
	case SetupFailed:
		w := "Setup stopped"
		if i, s, ok := h.Setup.stepAt(StepFailed); ok {
			w += fmt.Sprintf(" at step %d: %s", i+1, s.Name)
		}
		return RemEnvState{Words: w, Ink: RemEnvInkRed, Setup: ContinueSetupLabel, Button: ContinueSetupLabel}
	case SetupDone:
		return RemEnvState{Words: "Ready", Setup: ShowSetupLabel}
	}
	if !h.Setup.anyDone() {
		return RemEnvState{Words: "Not set up yet", Setup: SetUpLabel, Button: SetUpLabel}
	}
	w := "Not set up yet"
	if why := h.NotYet(); why != "" {
		w = strings.ToUpper(why[:1]) + why[1:]
	}
	return RemEnvState{Words: w, Setup: ContinueSetupLabel, Button: ContinueSetupLabel}
}

func (st RemEnvSetup) stepAt(states ...StepState) (int, RemEnvStep, bool) {
	for i, s := range st.Steps {
		for _, want := range states {
			if s.State == want {
				return i, s, true
			}
		}
	}
	return 0, RemEnvStep{}, false
}

func (st RemEnvSetup) anyDone() bool {
	_, _, ok := st.stepAt(StepDone)
	return ok
}
