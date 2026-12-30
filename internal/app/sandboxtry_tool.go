package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

const tryPoll = 250 * time.Millisecond

const tryLogTail = 4 << 10

type sandboxTried struct {
	Space   string      `json:"space"`
	Sandbox string      `json:"sandbox"`
	Agent   string      `json:"agent"`
	Steps   []triedStep `json:"steps"`
	Ended   string      `json:"ended"`
	Says    string      `json:"says"`
	Reason  string      `json:"reason,omitempty"`
	LogTail string      `json:"log_tail,omitempty"`
}

type triedStep struct {
	Step  string `json:"step"`
	State string `json:"state"`
	Took  string `json:"took,omitempty"`
}

func (a *App) checkSandbox(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Space string `json:"space"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sp, err := a.toolSpace(ctx, caller, args.Space)
	if err != nil {
		return nil, err
	}
	var pane core.ID
	if lerr := a.onLoop(ctx, func() {
		if t, ok := a.State.SandboxTryOf(sp.ID); ok && t.Going() {
			pane = t.PaneID()
			return
		}
		if err = a.trySandbox(a.configureNow(), sp.ID, a.tryAgainAsk(sp.ID, core.TryByTool)); err != nil {
			return
		}
		t, _ := a.State.SandboxTryOf(sp.ID)
		pane = t.PaneID()
	}); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	for {
		var out sandboxTried
		var over, gone bool
		if lerr := a.onLoop(ctx, func() {
			t, ok := a.State.SandboxTryOf(sp.ID)
			if !ok || t.PaneID() != pane {
				gone = true
				return
			}
			over = !t.Going() || t.Waits()
			if over {
				out = a.triedOut(sp.Name, t)
				if t.End == core.TryFailed && a.outsideItsSpace(a.scopeOf(caller.ID), sp.ID) {
					out.Reason, out.LogTail = "", ""
					out.Says += " Why it failed stays in " + sp.Name + ": the user reads it in Settings › " + sp.Name + " › Sandbox."
				}
			}
		}); lerr != nil {
			return nil, lerr
		}
		if gone {
			return nil, errors.New("the try stopped before its end: the user closed it, or the space's sandbox changed again")
		}
		if over {
			return out, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(tryPoll):
		}
	}
}

func (a *App) triedOut(space string, t *core.SandboxTry) sandboxTried {
	out := sandboxTried{Space: space, Sandbox: core.SandboxTypeWords(t.Sandbox.Type), Agent: t.Agent, Steps: []triedStep{}, Reason: t.Problem}
	for _, st := range t.Steps() {
		step := triedStep{Step: oswords.Say(core.StartStepWords(st.Name, t.Agent)), State: triedState(st.State)}
		if st.Took > 0 {
			step.Took = st.Took.Round(100 * time.Millisecond).String()
		}
		out.Steps = append(out.Steps, step)
	}
	switch t.End {
	case core.TryWorks:
		out.Ended, out.Says = "works", a.State.SandboxTryEndWords(t)
	case core.TryFailed:
		out.Ended, out.Says = "failed", a.State.SandboxTryEndWords(t)
		out.LogTail = lastBytes(t.Log(), tryLogTail)
	default:
		out.Ended, out.Says = "waits_for_the_user", a.State.SandboxTryWaitWords(t)
	}
	out.Says = oswords.Say(out.Says)
	return out
}

func triedState(s core.StepState) string {
	switch s {
	case core.StepDone:
		return "done"
	case core.StepNow:
		return "under way"
	case core.StepWaitsForYou:
		return "waits for the user"
	case core.StepFailed:
		return "failed"
	}
	return "not begun"
}

func lastBytes(text string, n int) string {
	if len(text) <= n {
		return text
	}
	text = text[len(text)-n:]
	if _, rest, ok := strings.Cut(text, "\n"); ok {
		return rest
	}
	return strings.ToValidUTF8(text, "")
}
