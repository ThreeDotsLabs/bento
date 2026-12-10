package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

var errCommandNotConcierge = errors.New("a command you write runs on the Mac only for the Concierge: ask the user to run it in a shell, or propose it as the space's run: (propose_settings, key run)")

var errCommandsOff = errors.New("commands the Concierge writes are Off in Settings › Concierge › Commands on your Mac: ask the user to run it in a shell, or to turn them on there")

const commandStopGrace = runStopGrace

const commandTailLines = 200

func (a *App) commandRow(row *core.ApprovalItem) error {
	p := row.Params
	text := strings.TrimSpace(p[core.RunParamCommand])
	switch {
	case text == "":
		return errors.New("command is the shell line to run, as the user would type it")
	case strings.ContainsAny(text, "\r\n"):
		return errors.New("command is one shell line: join the steps with && or ;")
	case strings.TrimSpace(p[core.HandParamWhy]) == "":
		return errors.New("why is required: one sentence the user reads under the command, in your words")
	}
	in := cmp.Or(strings.TrimSpace(p[core.RunParamIn]), "~")
	dir := filepath.Clean(expandPath(a.Files, in))
	st, err := a.Files.Stat(dir)
	switch {
	case err != nil:
		return errors.New(core.FolderMissing(in))
	case !st.IsDir():
		return errors.New(core.FolderIsFile(in))
	}
	p[core.RunParamCommand], p[core.RunParamIn] = text, in
	p[core.HandParamWhy] = strings.TrimSpace(p[core.HandParamWhy])
	if also := strings.TrimSpace(p[core.RunParamAlso]); also != "" {
		p[core.RunParamAlso] = also
	} else {
		delete(p, core.RunParamAlso)
	}
	p[core.HandParamWhere] = "in " + in + " · " + core.AsYouOnTheMac
	if d := core.CommandDanger(text, dir, expandPath(a.Files, "~")); len(d) > 0 {
		p[core.RunParamDanger] = strings.Join(d, "\n")
	} else {
		delete(p, core.RunParamDanger)
	}
	row.Title = text
	row.Editable = []string{core.RunParamCommand}
	return nil
}

func (a *App) stageCommand(caller core.ID, row *core.ApprovalItem, args runArgs) error {
	if caller != core.CallerConcierge {
		return errCommandNotConcierge
	}
	if a.State.Settings.Concierge.CommandsOff {
		return errCommandsOff
	}
	row.Params[core.RunParamCommand] = args.Command
	row.Params[core.RunParamIn] = args.In
	row.Params[core.RunParamAlso] = args.Also
	return a.commandRow(row)
}

type commandRun struct {
	card, item core.ID
	started    time.Time
	mu         sync.Mutex
	out        bytes.Buffer
	line       string
	posted     bool
}

func (r *commandRun) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.out.Write(b)
	if l := commandLine(r.out.String()); l != "" {
		r.line = l
	}
	return len(b), nil
}

func commandLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n\r "), "\n")
	l := lines[len(lines)-1]
	if i := strings.LastIndex(l, "\r"); i >= 0 {
		l = l[i+1:]
	}
	return strings.TrimSpace(l)
}

func (a *App) runCommand(now time.Time, it core.ApprovalItem, done rowDone) {
	card, _ := a.cardOfItem(it.ID)
	cardID := card.ID
	text := it.Param(core.RunParamCommand)
	dir := filepath.Clean(expandPath(a.Files, cmp.Or(it.Param(core.RunParamIn), "~")))
	shell := cmp.Or(a.Shell, a.Files.Getenv("SHELL"), "/bin/sh")
	run := &commandRun{card: cardID, item: it.ID, started: now}
	ctx, cancel := context.WithCancel(context.Background())
	if a.rowStops == nil {
		a.rowStops = map[core.ID]context.CancelFunc{}
	}
	a.rowStops[it.ID] = cancel
	a.commandProgress(run)
	cmd := a.programs().Command(ctx, shell, "-lc", text)
	cmd.Dir = dir
	cmd.Env = append(cmd.Env, core.NoTrackEnv(a.State.Settings.AskNotToTrack)...)
	cmd.Env = append(cmd.Env, a.ExtraEnv...)
	cmd.Stdout, cmd.Stderr = run, run
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		pid := cmd.Process.Pid
		_ = syscall.Kill(-pid, syscall.SIGTERM)
		time.AfterFunc(commandStopGrace, func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
		return nil
	}
	ticker := time.NewTicker(time.Second)
	stop := make(chan struct{})
	crash.Go("app: ticking a Mac command's row", func() {
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				run.mu.Lock()
				post := !run.posted
				run.posted = true
				run.mu.Unlock()
				if post {
					a.post(func() { a.commandProgress(run) })
				}
			}
		}
	})
	a.background(func() {
		err := cmd.Run()
		ticker.Stop()
		close(stop)
		a.post(func() {
			delete(a.rowStops, it.ID)
			cancelled := ctx.Err() != nil
			cancel()
			a.commandRunEnded(run, err, cancelled, done)
		})
	})
}

func (a *App) commandProgress(run *commandRun) {
	run.mu.Lock()
	run.posted = false
	line, out := run.line, run.out.String()
	run.mu.Unlock()
	a.apply(a.now(), core.SetRowProgress{CardID: run.card, ItemID: run.item, Progress: core.RowProgress{
		Doing: "Running", Line: line, Output: said.Tail(out, commandTailLines), Started: run.started,
		Cancel: core.CancelRow{CardID: run.card, ItemID: run.item},
	}})
}

func (a *App) commandRunEnded(run *commandRun, err error, cancelled bool, done rowDone) {
	run.mu.Lock()
	out := run.out.String()
	run.mu.Unlock()
	took := a.now().Sub(run.started).Round(time.Second)
	lines := strings.Count(strings.TrimRight(out, "\n"), "\n") + 1
	if strings.TrimSpace(out) == "" {
		lines = 0
	}
	tail := said.Tail(out, commandTailLines)
	if lines > commandTailLines {
		tail = fmt.Sprintf("(the last %d of %d lines)\n", commandTailLines, lines) + tail
	}
	switch {
	case cancelled:
		done(rowResult{Cancelled: true, Err: fmt.Errorf("stopped by the user after %s", took), Output: tail})
	case err != nil && exited(err):
		code := exitCode(err)
		why := "exit " + strconv.Itoa(code) + " after " + took.String()
		if askedForInput(out) {
			why += ": it asked for input, which nobody can type there; ask the user to run it in a shell"
		}
		done(rowResult{Err: errors.New(why), Output: tail, NoRetry: askedForInput(out), RetryWhy: "it asks for input again"})
	case err != nil:
		done(rowResult{Err: fmt.Errorf("it didn't start: %w", err), Output: tail})
	default:
		done(rowResult{Note: "exit 0 after " + took.String(), Output: tail})
	}
}

func askedForInput(out string) bool {
	l := strings.ToLower(out)
	for _, w := range []string{"a terminal is required", "no tty present", "password:", "not a tty", "inappropriate ioctl for device"} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}
