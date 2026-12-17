package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/procargs"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

var ServiceWait = 30 * time.Second

type serviceProc struct {
	command string
	log     string
	cmd     *programCmd
	started time.Time
	pid     int
	stamp   int64
	adopted bool
	exited  bool
	code    int
	noCode  bool
	up      bool
}

func (p *serviceProc) same() bool {
	if !p.adopted {
		return true
	}
	st, err := procargs.Stamp(p.pid)
	return err == nil && st == p.stamp
}

func serviceKey(space core.ID, name string) string { return string(space) + "\x00" + name }

func answers(url string) bool {
	c := &http.Client{Timeout: time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode < 400
}

func (a *App) ensureServices(ctx context.Context, sp core.Space, main string, settings core.SandboxSettings, update func(func(*core.PaneSandbox))) []string {
	var problems []string
	for _, svc := range sp.Sandbox.Services {
		if p := a.ensureService(ctx, sp, main, settings, svc, update); p != "" {
			problems = append(problems, p)
		}
	}
	return problems
}

func (a *App) ensureService(ctx context.Context, sp core.Space, main string, settings core.SandboxSettings, svc core.Service, update func(func(*core.PaneSandbox))) string {
	if svc.Health != "" && answers(svc.Health) {
		return ""
	}
	key := serviceKey(sp.ID, svc.Name)
	a.sbx.svcStart.Lock()
	a.sbx.svcMu.Lock()
	p := a.sbx.services[key]
	stale := p == nil || p.exited || p.command != svc.Command
	a.sbx.svcMu.Unlock()
	without := ""
	if stale {
		if update != nil {
			update(func(ps *core.PaneSandbox) { ps.Progress = "Starting " + svc.Name + " on your Mac" })
		}
		var missing []string
		var err error
		p, missing, err = a.startService(ctx, sp, main, settings, svc)
		if err != nil {
			a.sbx.svcStart.Unlock()
			return "Service " + svc.Name + " didn't start: " + err.Error()
		}
		if len(missing) > 0 {
			without = "Service " + svc.Name + " started without " + strings.Join(missing, ", ")
		}
	}
	a.sbx.svcStart.Unlock()
	if svc.Health == "" {
		return without
	}
	deadline := a.now().Add(ServiceWait)
	for a.now().Before(deadline) {
		if answers(svc.Health) {
			a.sbx.svcMu.Lock()
			p.up = true
			a.sbx.svcMu.Unlock()
			return without
		}
		a.sbx.svcMu.Lock()
		exited, code := p.exited, p.code
		a.sbx.svcMu.Unlock()
		if exited {
			return fmt.Sprintf("Service %s stopped (exit code %d): its log is in Space Settings › Sandbox", svc.Name, code)
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(300 * time.Millisecond):
		}
	}
	return "Service " + svc.Name + " isn't answering at " + svc.Health + " yet: its log is in Space Settings › Sandbox"
}

func (a *App) startService(ctx context.Context, sp core.Space, main string, settings core.SandboxSettings, svc core.Service) (p *serviceProc, missing []string, err error) {
	if !settings.Granted(core.GrantCommand, sp.ID, sp.Repo(), svc.Command) {
		return nil, nil, errors.New("its command isn't approved on this Mac")
	}
	if err := spacesettings.AllowedSandbox(sp, settings, core.Sandbox{Services: []core.Service{svc}}); err != nil {
		return nil, nil, err
	}
	env := a.Files.Environ()
	may := secretsMay(sp, settings)
	for _, name := range svc.Secrets {
		sec, ok := sp.Sandbox.Secret(name)
		if !ok {
			missing = append(missing, name+" (not one of the space's secrets)")
			continue
		}
		v, st := a.resolver().Resolve(ctx, sp.ID, main, sec, may, false)
		if v.Empty() {
			missing = append(missing, name+" ("+st.Err+")")
			continue
		}
		env = append(env, name+"="+v.Reveal())
	}
	dir := filepath.Join(a.sandboxCache(), "services")
	if err := a.Files.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	log := filepath.Join(dir, fileSafe(string(sp.ID)+"-"+svc.Name)+".log")
	f, err := a.Files.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, err
	}
	fmt.Fprintf(f, "\n--- %s bento starts: %s\n", a.now().Format(time.RFC3339), svc.Command)
	shell := a.Shell
	if shell == "" {
		shell = a.Files.Getenv("SHELL")
	}
	if shell == "" {
		shell = "/bin/zsh"
	}
	cmd := a.programs().Command(context.Background(), shell, "-lc", svc.Command)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = main, env, f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	p = &serviceProc{command: svc.Command, log: log, cmd: cmd, started: a.now(), pid: cmd.Process.Pid}
	p.stamp, _ = procargs.Stamp(p.pid)
	a.sbx.svcMu.Lock()
	if a.sbx.services == nil {
		a.sbx.services = map[string]*serviceProc{}
	}
	a.sbx.services[serviceKey(sp.ID, svc.Name)] = p
	a.sbx.svcMu.Unlock()
	crash.Go("watching a service", func() {
		_ = cmd.Wait()
		_ = f.Close()
		a.sbx.svcMu.Lock()
		p.exited, p.code = true, cmd.ProcessState.ExitCode()
		a.sbx.svcMu.Unlock()
	})
	return p, missing, nil
}

func fileSafe(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			return r
		}
		return '_'
	}, s)
}

func stopService(p *serviceProc, grace time.Duration, exited func() bool) {
	if p == nil || p.pid == 0 || !p.same() {
		return
	}
	pid := p.pid
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) {
		if exited() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	if p.same() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}

func (a *App) stopServices() {
	kept := a.keptServiceSpaces()
	a.sbx.svcMu.Lock()
	var running []*serviceProc
	var left []core.KeptService
	for key, p := range a.sbx.services {
		if p.exited {
			continue
		}
		if space, name, _ := strings.Cut(key, "\x00"); kept[core.ID(space)] {
			if p.stamp != 0 {
				left = append(left, core.KeptService{SpaceID: core.ID(space), Name: name, Command: p.command, PID: p.pid, Stamp: p.stamp, Began: p.started, Log: p.log})
			}
			continue
		}
		running = append(running, p)
	}
	a.sbx.svcMu.Unlock()
	if len(left) > 0 || len(a.State.Sandboxing.KeptServices) > 0 {
		slices.SortFunc(left, func(x, y core.KeptService) int {
			return strings.Compare(string(x.SpaceID)+x.Name, string(y.SpaceID)+y.Name)
		})
		a.apply(a.now(), core.SetKeptServices{Services: left})
	}
	done := make(chan struct{})
	for _, p := range running {
		crash.Go("stopping a service", func() {
			stopService(p, 2*time.Second, func() bool {
				a.sbx.svcMu.Lock()
				defer a.sbx.svcMu.Unlock()
				return p.exited
			})
			done <- struct{}{}
		})
	}
	for range running {
		<-done
	}
}

func (a *App) restartService(spaceID core.ID, name string) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	if w := a.fileWaits(sp.ID); w != nil {
		a.apply(a.now(), fileWaitsNotice(sp, "Service "+name, w))
		return
	}
	var svc core.Service
	found := false
	for _, s := range sp.Sandbox.Services {
		if s.Name == name {
			svc, found = s, true
		}
	}
	if !found {
		return
	}
	settings := settingsSnapshot(a.State.Sandboxing)
	main := expandPath(a.Files, sp.Path)
	a.background(func() {
		key := serviceKey(sp.ID, name)
		a.sbx.svcMu.Lock()
		p := a.sbx.services[key]
		a.sbx.svcMu.Unlock()
		if p != nil {
			stopService(p, 2*time.Second, func() bool {
				a.sbx.svcMu.Lock()
				defer a.sbx.svcMu.Unlock()
				return p.exited
			})
		}
		ctx, cancel := context.WithTimeout(context.Background(), ServiceWait+10*time.Second)
		defer cancel()
		problem := a.ensureService(ctx, sp, main, settings, svc, nil)
		a.post(func() {
			if problem != "" {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Service " + name, Body: problem}})
			}
		})
	})
}

func (a *App) SandboxServices(spaceID core.ID) []sandbox.ServiceStatus {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return nil
	}
	a.sbx.svcMu.Lock()
	defer a.sbx.svcMu.Unlock()
	var out []sandbox.ServiceStatus
	for _, svc := range sp.Sandbox.Services {
		st := sandbox.ServiceStatus{Name: svc.Name}
		if p := a.sbx.services[serviceKey(spaceID, svc.Name)]; p != nil && p.command == svc.Command {
			st.Started, st.Running, st.Up, st.Code, st.NoCode, st.Log = p.started, !p.exited, p.up && !p.exited, p.code, p.noCode, p.log
		}
		out = append(out, st)
	}
	return out
}

const adoptPoll = 500 * time.Millisecond

func (a *App) adoptKeptServices(now time.Time) {
	kept := a.State.Sandboxing.KeptServices
	if len(kept) == 0 {
		return
	}
	a.apply(now, core.SetKeptServices{})
	for _, k := range kept {
		if k.PID <= 0 || k.Stamp == 0 {
			continue
		}
		p := &serviceProc{command: k.Command, log: k.Log, started: k.Began, pid: k.PID, stamp: k.Stamp, adopted: true}
		if !p.same() {
			continue
		}
		a.sbx.svcMu.Lock()
		if a.sbx.services == nil {
			a.sbx.services = map[string]*serviceProc{}
		}
		a.sbx.services[serviceKey(k.SpaceID, k.Name)] = p
		a.sbx.svcMu.Unlock()
		health := ""
		if sp, ok := a.State.Space(k.SpaceID); ok {
			for _, svc := range sp.Sandbox.Services {
				if svc.Name == k.Name {
					health = svc.Health
				}
			}
		}
		crash.Go("watching an adopted service", func() {
			if health != "" && answers(health) {
				a.sbx.svcMu.Lock()
				p.up = true
				a.sbx.svcMu.Unlock()
			}
			for p.same() {
				time.Sleep(adoptPoll)
			}
			a.sbx.svcMu.Lock()
			p.exited, p.noCode = true, true
			a.sbx.svcMu.Unlock()
		})
	}
}
