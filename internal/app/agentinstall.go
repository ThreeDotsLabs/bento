package app

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const agentInstallTimeout = 10 * time.Minute

type agentInstallWait struct {
	ended  time.Time
	ctx    context.Context
	npmBin string
}

func (a *App) installAgent(ev core.AgentInstallAsked) {
	name := a.State.AgentWordName(ev.Word)
	ctx := a.actorCtx()
	a.background(func() {
		env := a.userShellEnv()
		if why := a.agentInstallCantRun(ev.Word, ev.Line, env); why != "" {
			a.post(func() { a.endAgentInstall(ctx, ev, installMissingProgram, why) })
			return
		}
		out := &installOutput{}
		out.notify = func() {
			a.post(func() { a.apply(a.now(), core.AgentInstallPrinted{Word: ev.Word, Output: out.take()}) })
		}
		run := a.RunInstall
		if run == nil {
			run = a.runInstall
		}
		runCtx, cancel := context.WithTimeout(context.Background(), agentInstallTimeout)
		err := run(runCtx, ev.Line, env, out)
		cancel()
		printed := out.String()
		npmBin := ""
		if err == nil && npmLine(ev.Line) {
			npmBin = a.npmBin(env)
		}
		a.post(func() {
			if err != nil {
				how, why := agentInstallFailure(name, printed, err, runCtx.Err())
				a.endAgentInstall(ctx, ev, how, why)
				a.RefreshInstalledAgents()
				return
			}
			if a.agentInstallWaits == nil {
				a.agentInstallWaits = map[string]agentInstallWait{}
			}
			a.agentInstallWaits[ev.Word] = agentInstallWait{ended: a.now(), ctx: ctx, npmBin: npmBin}
			a.rereadShellEnv(a.RefreshInstalledAgents)
		})
	})
}

func (a *App) settleAgentInstalls(began time.Time) {
	for word, w := range a.agentInstallWaits {
		if began.Before(w.ended) {
			continue
		}
		delete(a.agentInstallWaits, word)
		in, ok := a.State.AgentInstallOf(word)
		if !ok || !in.Running {
			continue
		}
		ev := core.AgentInstallAsked{Word: word, Line: in.Line, From: in.From}
		ctx := w.ctx
		if fd, _ := a.State.FoundAgentOf(word); fd.Installed() {
			a.endAgentInstall(ctx, ev, installFound, "")
			continue
		}
		a.endAgentInstall(ctx, ev, installNotFound, a.agentNotFoundWhy(word, w.npmBin))
	}
}

type installHow int

const (
	installFound installHow = iota
	installNotFound
	installMissingProgram
	installNpmDenied
	installTimedOut
	installFailed
)

func (h installHow) end() core.AgentInstallEnd {
	switch h {
	case installFound:
		return core.AgentInstalled
	case installNotFound:
		return core.AgentInstallNotFound
	}
	return core.AgentInstallFailed
}

var installCounts = [...]func(*reportpb.Usage){
	installFound:          func(u *reportpb.Usage) { u.NewSpace.AgentInstall.Installed++ },
	installNotFound:       func(u *reportpb.Usage) { u.NewSpace.AgentInstall.NotFoundAfter++ },
	installMissingProgram: func(u *reportpb.Usage) { u.NewSpace.AgentInstall.FailedProgramMissing++ },
	installNpmDenied:      func(u *reportpb.Usage) { u.NewSpace.AgentInstall.FailedNpmDenied++ },
	installTimedOut:       func(u *reportpb.Usage) { u.NewSpace.AgentInstall.FailedTimedOut++ },
	installFailed:         func(u *reportpb.Usage) { u.NewSpace.AgentInstall.FailedOther++ },
}

func (a *App) endAgentInstall(ctx context.Context, ev core.AgentInstallAsked, how installHow, why string) {
	a.apply(a.now(), core.AgentInstallEnded{Word: ev.Word, End: how.end(), Why: why})
	a.Analytics.Count(ctx, func(u *reportpb.Usage) {
		if ev.From == core.AgentInstallFromStartScreen {
			u.NewSpace.AgentInstall.FromStartScreen++
		} else {
			u.NewSpace.AgentInstall.FromNewSpace++
		}
		installCounts[how](u)
	})
}

func (a *App) agentInstallCantRun(word, line string, env []string) string {
	name := a.State.AgentWordName(word)
	switch {
	case npmLine(line) && a.findTool("npm", env) == "":
		return name + " installs with npm, which isn't on this Mac. " + a.State.AgentWordName(withoutNpm()) + " doesn't need it."
	case strings.Contains(line, "curl ") && a.findTool("curl", env) == "":
		return "curl isn't on this Mac: " + name + "'s install downloads with it. Install curl, then try again."
	case strings.Contains(line, "| bash") && a.findTool("bash", env) == "":
		return "bash isn't on this Mac: " + name + "'s install runs in it. Install bash, then try again."
	}
	return ""
}

func (a *App) findTool(name string, env []string) string {
	if a.FindProgram != nil {
		return a.FindProgram(name)
	}
	return a.findProgramOn(name, env)
}

func withoutNpm() string {
	for _, k := range core.BuiltInAgents {
		if l := core.AgentInstallLine(string(k)); l != "" && !npmLine(l) {
			return string(k)
		}
	}
	return ""
}

func npmLine(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "npm ") }

func agentInstallFailure(name, printed string, err, timeout error) (installHow, string) {
	switch {
	case errors.Is(timeout, context.DeadlineExceeded):
		return installTimedOut, "Installing " + name + " took over 10 minutes, so bento stopped it."
	case strings.Contains(printed, "EACCES"):
		return installNpmDenied, "npm can't write its global folder (EACCES), and bento doesn't use sudo. Claude Code installs into ~/.local/bin, without npm."
	}
	last := ""
	for _, l := range strings.Split(strings.TrimSpace(printed), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasSuffix(l, "…") || strings.HasSuffix(l, "...") {
			continue
		}
		last = l
	}
	if last == "" {
		last = err.Error()
	}
	return installFailed, "Couldn't install " + name + ": " + last
}

func (a *App) agentNotFoundWhy(word, npmBin string) string {
	home, _ := a.Files.UserHomeDir()
	var shown []string
	for _, d := range programDirs(home, word) {
		shown = append(shown, tildePath(a.Files, d))
	}
	why := "Installed, but bento doesn't find " + word + ": it looks in " + strings.Join(shown, ", ") + " and on your shell's PATH."
	if npmBin != "" {
		why += " npm put it in " + tildePath(a.Files, npmBin) + ", which isn't on that PATH."
	}
	return why
}

func (a *App) npmBin(env []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := a.programs().Command(ctx, "npm", "prefix", "-g")
	if env != nil {
		cmd.Env = env
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	prefix := strings.TrimSpace(string(out))
	if prefix == "" {
		return ""
	}
	return filepath.Join(prefix, "bin")
}

func (a *App) runInstall(ctx context.Context, line string, env []string, out io.Writer) error {
	cmd := a.programs().Command(ctx, "bash", "-c", "set -o pipefail; "+line)
	if env != nil {
		cmd.Env = env
	}
	if bash := a.findProgramOn("bash", env); bash != "" {
		cmd.Path = bash
	}
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	crash.Go("an agent's install", func() {
		err := cmd.Wait()
		pw.Close()
		done <- err
	})
	_, _ = io.Copy(out, pr)
	return <-done
}

type installOutput struct {
	mu      sync.Mutex
	b       strings.Builder
	waiting bool
	notify  func()
}

const installOutputKept = 16 << 10

func (o *installOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	o.b.Write(p)
	if o.b.Len() > 2*installOutputKept {
		s := o.b.String()
		o.b.Reset()
		o.b.WriteString(s[len(s)-installOutputKept:])
	}
	tell := !o.waiting
	o.waiting = true
	o.mu.Unlock()
	if tell && o.notify != nil {
		o.notify()
	}
	return len(p), nil
}

func (o *installOutput) take() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.waiting = false
	return o.b.String()
}

func (o *installOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}
