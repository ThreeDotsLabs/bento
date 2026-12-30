package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/cmdresult"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/shellinteg"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const shellOutputKeep = 3

type shellOutput struct {
	seq     int
	line    string
	shell   string
	at      time.Time
	lines   []string
	dropped int
}

type endFrom uint8

const (
	fromMarks endFrom = iota
	fromPolling
	fromProcess
)

type commandEnd struct {
	from        endFrom
	line        string
	start       time.Time
	hasCode     bool
	code        int
	signal      int
	output      []byte
	dropped     int
	process     bool
	whileClosed bool
}

const lostAfter = 2 * time.Second

type lostEnd struct {
	argv  []string
	since time.Time
	at    time.Time
}

func (a *App) takeShellKeys(now time.Time) {
	for id, s := range a.sessions.each() {
		if s.agent || s.exited || s.term == nil || !s.term.TakeInput() {
			continue
		}
		s.keyAt = now
		if s.waiting {
			a.endWait(now, id, s)
		}
	}
}

func (a *App) tickShellEnds(now time.Time) {
	for id, s := range a.sessions.each() {
		if s.agent || s.exited || s.term == nil {
			continue
		}
		if _, out := s.term.Cost(); out != s.outSeen {
			s.outSeen, s.outAt, s.waitRead = out, now, false
			if s.waiting {
				a.endWait(now, id, s)
			}
		}
		for _, ev := range s.term.TakeCommands() {
			switch ev.Kind {
			case term.CommandStarted:
				s.cmdOpen, s.cmdAt, s.outAt, s.waitRead, s.waiting = true, now, now, false, false
				a.apply(now, core.ShellCommandStarted{PaneID: id, Line: ev.Line})
				a.watchTyped(now, id, s, ev.Line)
			case term.CommandEnded:
				if s.keptCmd != nil && ev.Line == s.keptCmd.Line {
					kept := ev
					s.keptEnd = &kept
					s.cmdOpen, s.lost, s.waiting, s.typed = false, nil, false, nil
					continue
				}
				start := s.cmdAt
				s.cmdOpen, s.lastEndAt, s.lost, s.waiting = false, now, nil, false
				s.typed = nil
				if start.IsZero() {
					start = now
				}
				a.commandEnded(now, id, s, commandEnd{from: fromMarks, line: ev.Line, start: start, hasCode: ev.HasCode, code: ev.Code, output: ev.Output, dropped: ev.Dropped})
				if ev.HasCode {
					a.blocksFromShell(now, id, ev.Line, ev.Code, ev.Output)
				}
			}
		}
		a.keptCmdSettled(now, id, s)
		a.integrationLost(now, id, s)
		a.guessWait(now, id, s)
	}
	a.sweepOutputs(now)
}

func (a *App) sweepOutputs(now time.Time) {
	if len(a.shellOutputs) == 0 || now.Sub(a.outputsSwept) < time.Second {
		return
	}
	a.outputsSwept = now
	for id, outs := range a.shellOutputs {
		if _, ok := a.anyPane(id); ok || len(outs) == 0 || outs[0].lines == nil {
			continue
		}
		a.shellOutputs[id] = []shellOutput{{shell: outs[0].shell}}
	}
}

func (a *App) shellWakeAt() (t time.Time, ok bool) {
	for _, s := range a.sessions.each() {
		if s.agent || s.exited || s.waiting || s.waitRead || !(s.cmdOpen || s.running) || s.outAt.IsZero() {
			continue
		}
		due := s.outAt.Add(cmdresult.Quiet)
		if !ok || due.Before(t) {
			t, ok = due, true
		}
	}
	return t, ok
}

func (a *App) guessWait(now time.Time, id core.ID, s *session) {
	if s.waiting || s.waitRead || !(s.cmdOpen || s.running) || s.outAt.IsZero() || now.Sub(s.outAt) < cmdresult.Quiet {
		return
	}
	s.waitRead = true
	if s.cmdOpen && s.keyAt.After(s.cmdAt) && s.outAt.Sub(s.keyAt) < time.Second {
		return
	}
	line, atEnd := cursorLine(s.term.Snapshot())
	if !cmdresult.MayWait(line, atEnd, now.Sub(s.outAt)) {
		return
	}
	p, ok := a.anyPane(id)
	if !ok || p.Kind != core.PaneShell {
		return
	}
	f := core.EndFacts{End: now, KeyAt: s.keyAt, OnScreen: a.paneOnScreen(id), Front: a.windowFocused, HandsAt: a.HandsAt}
	if !f.Missable() {
		return
	}
	s.waiting = true
	a.apply(now, core.ShellMayWait{PaneID: id, Line: line})
	a.ringShell(now, id, nil, line)
}

func (a *App) endWait(now time.Time, id core.ID, s *session) {
	s.waiting = false
	a.apply(now, core.ShellMayWait{PaneID: id})
}

func cursorLine(sn term.Snapshot) (string, bool) {
	if sn.ScrollOffset != 0 || sn.CursorRow < 0 || sn.CursorRow >= sn.Rows || sn.Cols <= 0 || len(sn.Cells) < (sn.CursorRow+1)*sn.Cols {
		return "", false
	}
	row := sn.Cells[sn.CursorRow*sn.Cols : (sn.CursorRow+1)*sn.Cols]
	var b strings.Builder
	last := -1
	for i, c := range row {
		if c.Text != "" && c.Text != " " {
			last = i
		}
	}
	for i := 0; i <= last; i++ {
		if row[i].Continuation {
			continue
		}
		if row[i].Text == "" {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(row[i].Text)
	}
	return strings.TrimSpace(b.String()), sn.CursorCol > last
}

func (a *App) shellRunEnded(now time.Time, id core.ID, s *session, argv []string, since time.Time) {
	if s.exited || s.agent || !s.lastEndAt.Before(since) {
		return
	}
	if s.cmdOpen {
		s.lost = &lostEnd{argv: argv, since: since, at: now}
		return
	}
	if p, ok := a.anyPane(id); !ok || p.Kind != core.PaneShell {
		return
	}
	a.commandEnded(now, id, s, commandEnd{from: fromPolling, line: core.ShellRun{Argv: argv}.Line(), start: since})
}

func (a *App) integrationLost(now time.Time, id core.ID, s *session) {
	l := s.lost
	if l == nil || now.Sub(l.at) < lostAfter {
		return
	}
	if p, ok := a.anyPane(id); !ok || !p.Running.None() {
		return
	}
	s.lost = nil
	if !s.cmdOpen {
		return
	}
	s.cmdOpen, s.waiting = false, false
	s.term.ForgetCommand()
	a.commandEnded(now, id, s, commandEnd{from: fromPolling, line: core.ShellRun{Argv: l.argv}.Line(), start: l.since})
}

func (a *App) runAgain(now time.Time, ev core.ShellRunAgainRequested) {
	p, ok := a.anyPane(ev.PaneID)
	if !ok {
		return
	}
	if p.Kind == core.PaneRun {
		if _, wt, _, ok := a.State.Pane(ev.PaneID); ok {
			a.apply(now, core.Run{WorktreeID: wt.ID})
		}
		return
	}
	if s, ok := a.sessions.lookup(ev.PaneID); ok && !s.exited && s.term.PromptEmpty() && !a.atPassword(ev.PaneID) {
		_ = s.term.Write([]byte(ev.Line + "\r"))
		return
	}
	a.apply(now, core.OfferRerun{PaneID: ev.PaneID, Line: ev.Line})
	if tab, ok := a.State.TabOfPane(ev.PaneID); ok {
		if a.State.InTerminalWindow(ev.PaneID) {
			a.apply(now, core.ShowTerminalTab{ID: tab.ID})
		} else {
			a.apply(now, core.SelectTab{ID: tab.ID})
		}
	}
}

func (a *App) installShellIntegration() {
	dir := a.ShellIntegrationDir
	if dir == "" || a.shellInteg.Load() {
		return
	}
	a.background(func() {
		if err := shellinteg.Install(a.Files, dir); err != nil {
			log.Printf("shell integration: %v", err)
			return
		}
		a.shellInteg.Store(true)
		a.post(a.writeTypedWrappers)
	})
}

func (a *App) writeTypedWrappers() {
	dir := a.ShellIntegrationDir
	if dir == "" || !a.shellInteg.Load() {
		return
	}
	wrappers := map[string]string{}
	for _, t := range a.State.Settings.AgentTypes {
		if t.Provider.BuiltIn() && t.Command != "" {
			wrappers[t.Command] = t.Provider.Name()
		}
	}
	a.background(func() {
		if err := shellinteg.Wrappers(a.Files, dir, wrappers); err != nil {
			log.Printf("shell integration: launch scripts: %v", err)
		}
	})
}

func (a *App) shellIntegration() (shellinteg.Start, bool) {
	if a.State.Settings.ShellIntegrationOff || !a.shellInteg.Load() {
		return shellinteg.Start{}, false
	}
	return shellinteg.For(a.ShellIntegrationDir, a.shellPath(), a.childGetenv)
}

func (a *App) childGetenv(key string) string {
	for i := len(a.ExtraEnv) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(a.ExtraEnv[i], key+"="); ok {
			return v
		}
	}
	return a.Files.Getenv(key)
}

func (a *App) processEnded(now time.Time, id core.ID, s *session, p core.Pane, code int) {
	sig, _ := s.term.ExitSignal()
	start := s.started
	if !s.cmdAt.IsZero() && p.Kind == core.PaneRun {
		start = s.cmdAt
	}
	line := p.Command
	if p.Kind == core.PaneShell {
		line = shellinteg.Name(a.shellPath())
	}
	a.commandEnd(now, id, s, p, commandEnd{from: fromProcess, line: line, start: start, hasCode: sig == 0 && code >= 0, code: code, signal: sig, process: p.Kind == core.PaneShell})
}

func (a *App) commandEnded(now time.Time, id core.ID, s *session, e commandEnd) {
	p, ok := a.anyPane(id)
	if !ok || p.Kind != core.PaneShell && p.Kind != core.PaneRun {
		return
	}
	a.commandEnd(now, id, s, p, e)
	a.readIdentities()
}

func (a *App) commandEnd(now time.Time, id core.ID, s *session, p core.Pane, e commandEnd) {
	a.setupEnded(id, e)
	run := p.Kind == core.PaneRun
	why, plain := cmdresult.PlainNo(e.line)
	kind := core.KindOf(run, e.hasCode, e.code, e.signal, plain && !run)
	end := core.CommandEnd{Line: e.line, Start: e.start, End: now, Code: e.code, HasCode: e.hasCode, Signal: e.signal, Kind: kind, Process: e.process, WhileClosed: e.whileClosed}
	if !run {
		end.Shell = shellinteg.Name(a.shellPath())
	}
	switch kind {
	case core.EndPlain:
		end.Why = why
	case core.EndUnknown:
		switch {
		case e.from == fromMarks:
			end.Why = "the shell said it ended, without its exit code"
		case s.term.ShellIntegrated():
			end.Why = "this shell stopped reporting exit codes"
		default:
			end.Why = "this shell doesn't report exit codes"
		}
	}
	f := core.EndFacts{End: now, Ran: end.Ran(), Kind: kind, Code: e.code, Signal: e.signal, Stopped: run && s.stopping,
		KeyAt: s.keyAt, OnScreen: a.paneOnScreen(id), Front: a.windowFocused, HandsAt: a.HandsAt}
	if e.whileClosed {
		f.OnScreen, f.Front = false, false
	}
	end.Told = f.Reported()
	if run && f.OnScreen && f.Front {
		end.Told = false
	}
	s.stopping = false
	a.apply(now, core.ShellCommandEnded{PaneID: id, End: end})
	after, ok := a.anyPane(id)
	if !ok || after.Ended == nil || after.Ended.End != now || after.Ended.Line != end.Line {
		return
	}
	seq := after.Ended.Seq
	failed := kind.Failure() || kind == core.EndUnknown
	t := s.term
	a.background(func() {
		var lines []string
		dropped := e.dropped
		if e.from == fromMarks {
			lines = cmdresult.Lines(e.output)
		} else {
			lines = cmdresult.Lines([]byte(t.History()))
			if len(lines) > historyTail {
				lines = lines[len(lines)-historyTail:]
			}
		}
		pick := cmdresult.PickRows(end.Line, lines, failed)
		a.post(func() {
			a.apply(a.now(), core.ShellEndRows{PaneID: id, Seq: seq, Rows: pick.Rows, Picked: pick.Picked, Lines: len(lines) + dropped})
			a.keepOutput(id, shellOutput{seq: seq, line: end.Line, shell: cmpOrShell(end.Shell), at: now, lines: lines, dropped: dropped})
			if end.Told {
				p, ok := a.anyPane(id)
				if ok && p.Ended != nil && p.Ended.Seq == seq {
					a.ringShell(now, id, p.Ended, pick.Line)
				}
			}
		})
	})
}

const historyTail = 400

func (a *App) keepOutput(id core.ID, out shellOutput) {
	if a.shellOutputs == nil {
		a.shellOutputs = map[core.ID][]shellOutput{}
	}
	kept := slices.DeleteFunc(a.shellOutputs[id], func(o shellOutput) bool { return o.seq == out.seq || o.lines == nil && o.seq == 0 })
	kept = append(kept, out)
	var keep []shellOutput
	for i, o := range kept {
		if i >= len(kept)-shellOutputKeep || a.State.ShellGranted(id, o.seq) {
			keep = append(keep, o)
		}
	}
	a.shellOutputs[id] = keep
}

func (a *App) paneOnScreen(id core.ID) bool {
	tab, ok := a.State.TabOfPane(id)
	if !ok || tab.ID == "" {
		return false
	}
	if a.State.InTerminalWindow(id) {
		return a.State.TerminalShown() && tab.ID == a.State.Terminal.ActiveTabID
	}
	return tab.ID == a.State.ShownTab()
}

func (a *App) shellPath() string {
	return firstNonEmpty(a.Shell, a.Files.Getenv("SHELL"), "/bin/sh")
}

func (a *App) ringShell(now time.Time, id core.ID, end *core.CommandEnd, line string) {
	sp, wt, p, ok := a.State.Pane(id)
	news := &core.ShellNews{Worktree: wt.DisplayName()}
	if !ok {
		if p, ok = a.anyPane(id); !ok {
			return
		}
		news.Worktree = core.TerminalName
	}
	if p.Kind == core.PaneShell {
		news.Shell = shellinteg.Name(a.shellPath())
	}
	if p.InSandbox {
		news.Sandbox = a.paneSandbox(sp, p).Type.Name()
	}
	title, verdict := "", ""
	if end != nil {
		news.End = *end
		title, verdict = end.Line, end.Word()
	} else {
		news.Wait = line
		title, verdict = p.Running.Line(), "may be waiting"
		if p.Cmd != nil && p.Cmd.Line != "" {
			title = p.Cmd.Line
		}
	}
	ping := core.Ping{ID: core.ShellPingID(id), Kind: core.PingShell, PaneID: id, Title: title, Where: news.Where(), What: verdict, Shell: news}
	toastTitle := title + " " + verdict
	if end != nil {
		toastTitle = title + " " + end.Verdict()
		if c := end.CodeWord(); c != "" {
			toastTitle += " · " + c
		}
	}
	r := ringing{ping: ping, sound: notify.Done, custom: a.State.Settings.SoundDone,
		toast: notify.Toast{ID: string(ping.ID), Title: toastTitle, Subtitle: news.Where(), Body: line}}
	r.always = end == nil || end.Kind.Failure()
	if a.State.Overview.Open && a.windowFocused && !a.State.InTerminalWindow(id) {
		if end != nil && end.Kind.Failure() {
			r.balloon = true
		}
		if !a.HandsAt.IsZero() && now.Sub(a.HandsAt) < core.ShellAway || a.State.InFront() != "" {
			r.silent = true
		}
	}
	a.ring(now, r)
}

func (a *App) readShellOutput(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Shell   string `json:"shell"`
		Command int    `json:"command"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	pane := core.ID(args.Shell)
	_, _, p, open := a.State.Pane(pane)
	outs := a.shellOutputs[pane]
	if !open {
		if len(outs) > 0 {
			return nil, fmt.Errorf("the %s tab was closed: its output went with it", outs[0].shell)
		}
		return nil, fmt.Errorf("no shell %q: use the call the user's note names", args.Shell)
	}
	ag, ok := a.State.AgentForPane(caller.ID)
	if !caller.Agent() || !ok {
		return nil, errors.New("only the agent the user sent this output to may read it")
	}
	if !a.State.ShellGranted(pane, args.Command, ag.ID) {
		for _, g := range a.State.ShellGrants {
			if g.PaneID != pane || g.Seq != args.Command {
				continue
			}
			who := "another agent"
			if other, ok := a.State.Agent(g.AgentID); ok {
				_, wt, _, _ := a.State.Pane(other.PaneID)
				who = other.Name + " in " + wt.DisplayName()
			}
			return nil, fmt.Errorf("only %s may read it; ask the user to send it to you", who)
		}
		for _, g := range a.State.GrantsOf(ag.ID) {
			if g.PaneID == pane {
				return nil, fmt.Errorf("you may read only the output of %s (%s), the command the user sent you; ask them to send this one", g.Line, g.End.Local().Format("15:04"))
			}
		}
		return nil, errors.New("the user hasn't sent you this command's output, or took it back; ask them to send it (Send to " + ag.Name + "… on its notice)")
	}
	for _, o := range outs {
		if o.seq != args.Command {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s, ended %s in %s (%d lines)\n", o.line, o.at.Local().Format("15:04"), shellPlace(p), len(o.lines)+o.dropped)
		if o.dropped > 0 {
			fmt.Fprintf(&b, "The first %s lines are gone: bento keeps the last %d MB of a command's output.\n", groupDigits(o.dropped), term.OutputKeep>>20)
		}
		b.WriteString("\n")
		for _, l := range o.lines {
			b.WriteString(l)
			b.WriteByte('\n')
		}
		text, hidden := hideTerminal(b.String(), a.terminalHides(a.scopeOf(caller.ID)), nil)
		if words := hiddenWords(hidden); len(words) > 0 {
			text += "\nbento hid: " + strings.Join(words, ", ") + "\n"
		}
		return text, nil
	}
	return nil, errors.New("bento no longer holds that output")
}

func shellPlace(p core.Pane) string {
	if p.Ended != nil && p.Ended.Shell != "" {
		return p.Ended.Shell
	}
	if p.Kind == core.PaneRun {
		return "the Run"
	}
	return "the shell"
}

func groupDigits(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func cmpOrShell(shell string) string {
	if shell == "" {
		return "Run"
	}
	return shell
}

func envLookup(env []string) func(string) string {
	return func(key string) string {
		for i := len(env) - 1; i >= 0; i-- {
			if v, ok := strings.CutPrefix(env[i], key+"="); ok {
				return v
			}
		}
		return ""
	}
}

func (a *App) mutedShellNotice(now time.Time, r ringing) bool {
	p := r.ping
	if a.State.Settings.NoticeOff || r.balloon || !(a.windowFocused || r.always) {
		return false
	}
	p.At, p.Shown = now, true
	if fades(p) {
		p.Until = now.Add(core.PingFade)
	}
	a.apply(now, core.Ring{Ping: p})
	return true
}
