package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const moveSettleLimit = 30 * time.Second

func MoveRanThereTitle(agent, to string) string {
	return "bento quit while " + agent + " moved to " + to + ": it was already working there, so the move is finished"
}

type convAt struct {
	remEnv  core.RemEnv
	cfg     string
	mac     []string
	project string
	pinned  bool
	not     string
	name    string
}

func (a *App) convAtOfSource(pane core.ID, pc core.PendingContinue, agent string) (convAt, bool) {
	if _, _, _, open := a.State.Pane(pane); open {
		return a.convAtOf(pane)
	}
	sp, wt, ok := a.worktreeOf(pc.From)
	if !ok || !core.PlainSessionID(pc.Session) || core.AgentKindOfName(agent) != core.AgentClaude {
		return convAt{}, false
	}
	c := convAt{name: pc.Session + ".jsonl"}
	if _, there := a.State.RemEnv(wt.RemEnv); there {
		h, cp, ok := a.remEnvCopyIn(wt, "", false, core.AgentClaude, false)
		if !ok {
			return convAt{}, false
		}
		c.remEnv, c.cfg, c.project = h, cp.cfg, cp.folder
		return c, true
	}
	c.mac = []string{a.macDirs(sp.ID).claude}
	if home, err := a.macClaudeHome(); err == nil {
		c.mac = append(c.mac, home)
	}
	c.project = sandbox.ProjectDirName(expandHome(a.Files, wt.Path))
	return c, true
}

func (a *App) convAtOf(pane core.ID) (convAt, bool) {
	_, wt, p, ok := a.State.Pane(pane)
	if !ok || !core.PlainSessionID(p.SessionID) || a.paneAgentKind(pane) != core.AgentClaude {
		return convAt{}, false
	}
	c := convAt{name: p.SessionID + ".jsonl"}
	if _, there := a.State.RemEnv(wt.RemEnv); there {
		h, cp, ok := a.remEnvCopyOf(pane)
		if !ok {
			return convAt{}, false
		}
		c.remEnv, c.cfg, c.project = h, cp.cfg, cp.folder
		return c, true
	}
	place, ok := a.convPlaceOf(pane)
	if !ok {
		return convAt{}, false
	}
	c.mac, c.project = place.Mac, sandbox.ProjectDirName(expandHome(a.Files, wt.Path))
	return c, true
}

func (a *App) convSize(ctx context.Context, c convAt) (int64, error) {
	size, _, err := a.convSizeFound(ctx, c)
	return size, err
}

func (a *App) convSizeFound(ctx context.Context, c convAt) (int64, bool, error) {
	var most int64
	found := false
	if c.remEnv.ID != "" {
		api, release, err := a.remEnvAPIWithin(ctx, c.remEnv, a.remEnvAPI)
		if err != nil {
			return 0, false, err
		}
		defer release()
		cfg := c.cfg
		projects := []string{c.project}
		if !c.pinned {
			list, err := api.ListDir(ctx, path.Join(cfg, "projects"))
			if errors.Is(err, fs.ErrNotExist) {
				return 0, false, nil
			}
			if err != nil {
				return 0, false, err
			}
			projects = projects[:0]
			for _, fi := range list {
				if fi.Mode.IsDir() && fi.Name != c.not {
					projects = append(projects, fi.Name)
				}
			}
		}
		for _, pr := range projects {
			st, err := api.StatFile(ctx, path.Join(cfg, "projects", pr, c.name), true)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return 0, false, err
			}
			most, found = max(most, st.Size), true
		}
		return most, found, nil
	}
	for _, dir := range c.mac {
		files := []string{filepath.Join(dir, "projects", c.project, c.name)}
		if !c.pinned {
			m := agent.TranscriptFiles(a.Files, dir, c.name)
			files = files[:0]
			for _, f := range m {
				if filepath.Base(filepath.Dir(f)) != c.not {
					files = append(files, f)
				}
			}
		}
		for _, f := range files {
			info, err := a.Files.Stat(f)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return 0, false, err
			}
			most, found = max(most, info.Size()), true
		}
	}
	return most, found, nil
}

func (a *App) targetRuns(ctx context.Context, wt core.Worktree, o stopOwner, others map[string]bool) (bool, error) {
	var api remenv.API
	term := o.helperTerm
	inFolder := func(listed string) bool {
		at := listedPath(listPlace{remEnv: wt.RemEnv}, listed)
		return listed != "" && (at == wt.Path || at == expandHome(a.Files, wt.Path))
	}
	if h, ok := a.State.RemEnv(wt.RemEnv); ok {
		if a.reachTold(h.ID) {
			return false, errors.New(h.Name + " isn't reached")
		}
		got, release, err := a.remEnvAPIWithin(ctx, h, a.remEnvAPI)
		if err != nil {
			return false, err
		}
		defer release()
		api, term = got, o.remTerm
	} else {
		if a.Helper == nil {
			return false, nil
		}
		got, release, err := a.helperAPI(ctx)
		if err != nil {
			return false, err
		}
		defer release()
		api = got
	}
	listed, err := api.ListAgents(ctx)
	if err != nil {
		return false, err
	}
	for _, ag := range listed {
		if term != "" && ag.TerminalID == term || term == "" && inFolder(ag.WorktreeDir) && !others[ag.TerminalID] {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) termsBut(pane core.ID) map[string]bool {
	terms := map[string]bool{}
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					if p.ID == pane {
						continue
					}
					for _, id := range []string{p.RemEnvTerm, p.HelperTerm} {
						if id != "" {
							terms[id] = true
						}
					}
				}
			}
		}
	}
	return terms
}

func (a *App) settleCutMove(ev core.MoveSettleAsked) {
	c := ev.Continue
	c.Settling, c.Finishing = false, false
	agent := cmp.Or(ev.Agent, string(core.AgentClaude))
	cut := core.ContinueDidntRun{PaneID: ev.PaneID, Agent: agent, Continue: c}
	_, twt, tp, ok := a.State.Pane(c.Pane)
	if !ok {
		_ = a.Dispatch(a.now(), core.SetMoveSettled{Move: ev.Move, Undo: true})
		a.moveCutOff(cut)
		a.startHeld(ev.PaneID)
		return
	}
	to := a.State.PlaceName(twt.RemEnv)
	switch ev.Way {
	case core.MoveSettleForward:
		a.settleForward(cut, "")
		return
	case core.MoveSettleUndo:
		a.settleUndo(cut, to)
		return
	}
	o := a.stopOwnerOf(c.Pane, tp)
	others := a.termsBut(c.Pane)
	src, srcKnown := a.convAtOfSource(ev.PaneID, c, agent)
	dst, dstKnown := a.convAtOf(c.Pane)
	facts, _ := core.FactsOf(core.AgentKindOfName(agent))
	exported := facts.CarriedByExport
	esrc, esrcKnown := a.exportConvOf(ev.PaneID)
	edst, edstKnown := a.exportConvOf(c.Pane)
	readLen := a.exportConvLen()
	run := &continueRun{caller: ev.PaneID, pc: c}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), moveSettleLimit)
		defer cancel()
		runs, err := a.targetRuns(ctx, twt, o, others)
		grew, unread := false, error(nil)
		switch {
		case err != nil || runs:
		case exported:
			grew, unread = exportConvGrew(ctx, readLen, esrc, esrcKnown, edst, edstKnown)
		default:
			grew, unread = a.convGrew(ctx, src, srcKnown, dst, dstKnown)
		}
		a.post(func() {
			switch {
			case err != nil:
				a.logMove(run, "settle after a cut", err)
				a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Waits++ })
				_ = a.Dispatch(a.now(), core.SetMoveSettled{Move: ev.Move})
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{
					Title:   "bento quit while " + agent + " moved to " + to + " and can't tell how far it got",
					Body:    to + " isn't responding. Nothing has been removed on either side.",
					Actions: []core.NoticeAction{{Label: "Try Again", Cmd: core.SettleCutMove{Move: ev.Move}}}}})
			case runs || grew:
				a.logMove(run, "settle after a cut: it works there", nil)
				a.settleForward(cut, MoveRanThereTitle(agent, to))
			case unread != nil:
				a.logMove(run, "settle after a cut", unread)
				a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Waits++ })
				_ = a.Dispatch(a.now(), core.SetMoveSettled{Move: ev.Move})
				a.apply(a.now(), core.AddNotice{Notice: a.cantTellNotice(ev.PaneID, c, agent, to, unread)})
			default:
				a.logMove(run, "settle after a cut: nothing works there", nil)
				a.settleUndo(cut, to)
			}
		})
	})
}

func (a *App) convGrew(ctx context.Context, src convAt, srcKnown bool, dst convAt, dstKnown bool) (bool, error) {
	if !srcKnown || !dstKnown {
		return false, errors.New("bento doesn't know where its conversation is")
	}
	src.pinned = true
	if dst.remEnv.ID == src.remEnv.ID {
		dst.not = src.project
	}
	sent, err := a.convSize(ctx, src)
	if err != nil {
		return false, err
	}
	there, err := a.convSize(ctx, dst)
	if err != nil {
		return false, err
	}
	return there > sent, nil
}

type exportConv struct {
	data, session string
}

func (a *App) exportConvOf(pane core.ID) (exportConv, bool) {
	sp, wt, p, ok := a.State.Pane(pane)
	if !ok || !a.State.WorktreePlace(wt).KeepsConversationsOnThisMac() || p.SessionID == "" {
		return exportConv{}, false
	}
	c := exportConv{session: agent.ServerConversationID(a.paneAgentKind(pane), p.SessionID)}
	switch sb := a.paneSandbox(sp, p); {
	case !sb.On():
	case sb.Type == core.SandboxMac:
		c.data = filepath.Join(a.macDirs(sp.ID).root, "opencode", "data")
	default:
		c.data = a.opencodeStateOf(sp.ID)
	}
	return c, true
}

func (a *App) exportConvLen() func(ctx context.Context, c exportConv) (int, bool, error) {
	base, read := a.opencodeMacLaunch(), a.ReadConversationLength
	if read == nil {
		read = agent.ServerConversationLength
	}
	return func(ctx context.Context, c exportConv) (int, bool, error) {
		return read(ctx, c.launch(base), c.session)
	}
}

func (a *App) exportConvStored(c exportConv) func(ctx context.Context) (json.RawMessage, bool, error) {
	base, read := a.opencodeMacLaunch(), a.ReadStoredConversation
	if read == nil {
		read = agent.ServerConversationExport
	}
	return func(ctx context.Context) (json.RawMessage, bool, error) {
		return read(ctx, c.launch(base), c.session)
	}
}

func (c exportConv) launch(base agent.Launch) agent.Launch {
	l := base
	if data := c.data; data != "" {
		l.ServerWrap = func(o term.Options) term.Options {
			o.Env = append(o.Env, "XDG_DATA_HOME="+data, "OPENCODE_DISABLE_AUTOUPDATE=1")
			return o
		}
	}
	return l
}

func exportConvGrew(ctx context.Context, read func(context.Context, exportConv) (int, bool, error), src exportConv, srcKnown bool, dst exportConv, dstKnown bool) (bool, error) {
	if !srcKnown || !dstKnown {
		return false, errors.New("bento doesn't know where its conversation is")
	}
	sent, found, err := read(ctx, src)
	if err != nil {
		return false, err
	}
	if !found {
		return false, errors.New("its conversation isn't where it was moved from")
	}
	there, found, err := read(ctx, dst)
	if err != nil || !found {
		return false, err
	}
	return there > sent, nil
}

func (a *App) cantTellNotice(pane core.ID, c core.PendingContinue, agent, to string, why error) core.Notice {
	from := a.State.PlaceName(c.To)
	if own, ok := a.moveSourceOf(pane, c); ok {
		from = a.State.PlaceName(own.RemEnv)
	}
	return core.Notice{
		Title: "bento quit while " + agent + " moved to " + to + " and can't tell how far it got",
		Body:  to + " answered, but " + agent + "'s conversation there couldn't be read (" + said.Of(why) + "). Nothing is removed on either side meanwhile.",
		Actions: []core.NoticeAction{
			{Label: "Finish the Move", Cmd: core.SettleCutMove{Move: c.ID, Way: core.MoveSettleForward}, Plain: true,
				Line: agent + " goes on on " + to + "; the files it took leave " + from + "."},
			{Label: "Undo It", Cmd: core.SettleCutMove{Move: c.ID, Way: core.MoveSettleUndo}, Plain: true,
				Line: agent + "'s program on " + to + " is ended first; " + agent + " stays on " + from + " as it was."},
		}}
}

func (a *App) settleForward(cut core.ContinueDidntRun, title string) {
	if err := a.Dispatch(a.now(), core.SetMoveSettled{Move: cut.Continue.ID, Forward: true}); err != nil {
		a.logMove(&continueRun{caller: cut.PaneID, pc: cut.Continue}, "settle after a cut", err)
		return
	}
	cut.Continue.Phase = core.MoveLeaving
	a.startHeld(cut.Continue.Pane)
	a.rollForward(cut, title)
}

func (a *App) settleUndo(cut core.ContinueDidntRun, to string) {
	_, _, tp, _ := a.State.Pane(cut.Continue.Pane)
	o := a.stopOwnerOf(cut.Continue.Pane, tp)
	run := &continueRun{caller: cut.PaneID, pc: cut.Continue}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), core.MoveStopAnswer)
		defer cancel()
		var err error
		if o.remTerm != "" || o.helperTerm != "" {
			err = a.endOwner(ctx, o)
		}
		var unknown errStopTermUnknown
		if errors.As(err, &unknown) {
			err = nil
		}
		a.post(func() {
			if err != nil {
				a.logMove(run, "undo after a cut", err)
				a.cutEnded(cut.Continue, cut.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Waits++ })
				_ = a.Dispatch(a.now(), core.SetMoveSettled{Move: cut.Continue.ID})
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{
					Title:   "Couldn't undo " + cut.Agent + "'s move to " + to + ": " + to + " didn't confirm " + cut.Agent + " stopped there",
					Body:    stopWhy(err) + ". Nothing changed on either side.",
					Actions: []core.NoticeAction{{Label: "Try Again", Cmd: core.SettleCutMove{Move: cut.Continue.ID}}}}})
				return
			}
			_ = a.Dispatch(a.now(), core.SetMoveSettled{Move: cut.Continue.ID, Undo: true})
			a.moveCutOff(cut)
			a.startHeld(cut.PaneID)
		})
	})
}

func (a *App) startHeld(pane core.ID) {
	if _, _, p, ok := a.State.Pane(pane); !ok || p.Kind != core.PaneAgent {
		return
	}
	if ag, ok := a.State.AgentForPane(pane); ok && ag.Asleep {
		return
	}
	if st, ok := a.startOf(pane); ok && st.Active() {
		return
	}
	if _, ok := a.sessions.lookup(pane); ok {
		return
	}
	a.startAgent(a.now(), pane, true)
}
