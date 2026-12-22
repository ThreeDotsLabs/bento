package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
)

type launcherState struct {
	chains       map[core.ID]*launcherChain
	asked        map[core.ID]bool
	warned       map[core.ID][]string
	unanswered   []core.ID
	unansweredAt time.Time
	bootRows     map[core.ID]string
	bootFaults   map[core.ID]*core.NetFault
}

type launcherChain struct {
	tries int
	began time.Time
	auto  bool
}

const unansweredTogether = 2 * time.Minute

func (s *session) launcherNotes() []launchnote.Note {
	t := s.terminal()
	if t == nil {
		return nil
	}
	return launchnote.ParseAll(t.LauncherNotes())
}

func (a *App) readLauncher(now time.Time, id core.ID, s *session) {
	notes := s.launcherNotes()
	if len(notes) == 0 {
		return
	}
	if _, ok := launchnote.Last(notes, launchnote.KindAsking); ok && !a.launchers.asked[id] {
		if a.launchers.asked == nil {
			a.launchers.asked = map[core.ID]bool{}
		}
		a.launchers.asked[id] = true
		a.setTailWait(now, id, core.StepWait{What: "The container asked bento what to start", Who: "bento", Since: now})
	}
	a.launcherWarnings(now, id, notes)
}

func (a *App) launcherWarnings(now time.Time, id core.ID, notes []launchnote.Note) {
	for _, n := range notes {
		if n.Kind != launchnote.KindWarning || n.Warning == "" || slices.Contains(a.launchers.warned[id], n.Warning) {
			continue
		}
		if a.launchers.warned == nil {
			a.launchers.warned = map[core.ID][]string{}
		}
		a.launchers.warned[id] = append(a.launchers.warned[id], n.Warning)
		a.logLauncher(now, id, n)
		a.apply(now, core.LauncherWarned{PaneID: id, Warning: n.Warning})
	}
}

func (a *App) launcherUp(id core.ID) {
	delete(a.launchers.chains, id)
	delete(a.launchers.asked, id)
}

func (a *App) launcherFailed(now time.Time, id core.ID, s *session, n launchnote.Note, startBy analytics.Actor, restart, starting bool) {
	delete(a.launchers.asked, id)
	a.launcherWarnings(now, id, s.launcherNotes())
	a.logLauncher(now, id, n)
	if a.launchers.chains == nil {
		a.launchers.chains = map[core.ID]*launcherChain{}
	}
	ch := a.launchers.chains[id]
	if ch == nil {
		ch = &launcherChain{}
		a.launchers.chains[id] = ch
	}
	began := s.endedStart.Began
	if ch.auto && !ch.began.IsZero() {
		began = ch.began
	}
	ch.tries++
	ch.auto = false
	cause := a.launcherCause(id, n)
	if ch.tries == 1 && (n.Cause == launchnote.CauseNoAnswer || n.Cause == launchnote.CauseUnknown) {
		ch.auto, ch.began = true, began
		a.startAgent(now, id, s.resume)
		if n.Cause == launchnote.CauseNoAnswer {
			a.secondTry(now, id, n.Waited)
		}
		return
	}
	words := a.launcherWords(id, cause, n)
	row, fault := a.launchers.bootRows[id], a.launchers.bootFaults[id]
	delete(a.launchers.bootRows, id)
	delete(a.launchers.bootFaults, id)
	a.apply(now, core.SetPaneStart{PaneID: id, Error: words, Output: launcherOutput(s.screen(), n), Cause: cause, Tries: ch.tries, Began: began, At: now, Row: row, NetFault: fault})
	if starting {
		a.startFailed(startBy, restart, countNetFault(errors.New(words), fault))
	}
	if cause == core.LauncherNoAnswer || cause == core.LauncherHelper {
		a.noteUnanswered(now, id)
	}
}

func (a *App) bootRefused(id core.ID, row string, fault *core.NetFault) {
	if row == "" {
		delete(a.launchers.bootRows, id)
		delete(a.launchers.bootFaults, id)
		return
	}
	if a.launchers.bootRows == nil {
		a.launchers.bootRows, a.launchers.bootFaults = map[core.ID]string{}, map[core.ID]*core.NetFault{}
	}
	a.launchers.bootRows[id], a.launchers.bootFaults[id] = row, fault
}

func (a *App) secondTry(now time.Time, id core.ID, waited time.Duration) {
	st, ok := a.startOf(id)
	if !ok || !st.Active() {
		return
	}
	st.Try = 2
	st.Retry = "bento didn't answer the first container in " + clockWords(waited) + ". Trying once more with a new one."
	a.setStart(now, id, st)
}

func clockWords(d time.Duration) string {
	sec := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func (a *App) launcherCause(id core.ID, n launchnote.Note) string {
	if n.Cause == launchnote.CauseNoAnswer {
		if _, _, p, ok := a.State.Pane(id); ok && p.HelperTerm != "" {
			return core.LauncherHelper
		}
	}
	return n.Cause
}

func (a *App) launcherWords(id core.ID, cause string, n launchnote.Note) string {
	where, container := "this Mac", false
	if _, wt, p, ok := a.State.Pane(id); ok {
		pl := a.State.WorktreePlace(wt)
		if pl.ReachedThroughItsServer() {
			where = a.State.PlaceName(wt.RemEnv)
		}
		container = pl.SandboxIsAContainer() || p.Sandbox.Type.Containers()
	}
	return launcherSentence(cause, where, container, n)
}

func launcherSentence(cause, where string, container bool, n launchnote.Note) string {
	switch cause {
	case core.LauncherNoAnswer:
		return "Its container started, but bento on " + where + " didn't answer when it asked what to run."
	case core.LauncherHelper:
		return "Its container started, but bento-agent didn't pass its request on to Bento."
	case core.LauncherUnknown:
		return "Its container started, but bento on " + where + " no longer knew this start."
	case core.LauncherSetup:
		if n.Words != "" {
			return sentenceCap(fullStop(n.Words))
		}
		return fmt.Sprintf("The space's setup script stopped at %q: it ended with exit code %d.", n.Command, n.Code)
	case core.LauncherAttach:
		return "Its container started, but bento couldn't connect this tab to it."
	case core.LauncherSignIn:
		return where + " has no sign-in for this agent's account."
	case core.LauncherKey:
		return "bento didn't answer for this account's key."
	}
	if n.Words != "" {
		return sentenceCap(fullStop(n.Words))
	}
	if container {
		return "Its container started, but bento's launcher in it stopped before the agent ran."
	}
	return "bento's launcher stopped before the agent ran."
}

func launcherOutput(screen string, n launchnote.Note) string {
	line := strings.TrimSpace(n.Line)
	if line == "" {
		return screen
	}
	line = "bento's launcher said: " + line
	if strings.TrimSpace(screen) == "" {
		return line
	}
	return screen + "\n" + line
}

func (a *App) noteUnanswered(now time.Time, id core.ID) {
	l := &a.launchers
	if now.Sub(l.unansweredAt) > unansweredTogether {
		l.unanswered = nil
	}
	l.unansweredAt = now
	if !slices.Contains(l.unanswered, id) {
		l.unanswered = append(l.unanswered, id)
	}
	a.apply(now, core.StartsUnanswered{PaneIDs: slices.Clone(l.unanswered)})
}

type LauncherLogEntry struct {
	At       time.Time `json:"at"`
	Pane     core.ID   `json:"pane"`
	Agent    string    `json:"agent,omitempty"`
	Space    string    `json:"space,omitempty"`
	Worktree string    `json:"worktree,omitempty"`
	Kind     string    `json:"kind"`
	Cause    string    `json:"cause,omitempty"`
	Warning  string    `json:"warning,omitempty"`
	Waited   int64     `json:"waitedMs,omitempty"`
	Line     string    `json:"line,omitempty"`
}

func (a *App) logLauncher(now time.Time, id core.ID, n launchnote.Note) {
	log := a.LauncherLog
	if log == nil {
		return
	}
	e := LauncherLogEntry{At: now, Pane: id, Kind: n.Kind, Cause: n.Cause, Warning: n.Warning, Waited: n.Waited.Milliseconds(), Line: n.Line}
	if ag, ok := a.State.AgentForPane(id); ok {
		sp, wt := a.whereIs(ag)
		e.Agent, e.Space, e.Worktree = agentName(ag), sp.Name, wt.DisplayName()
	}
	a.background(func() { log.Record(e) })
}

func DefaultLauncherLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "launchers.jsonl")
}
