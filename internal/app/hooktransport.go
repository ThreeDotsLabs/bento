package app

import (
	"cmp"
	"log"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/helperbin"
)

type hostReach struct {
	mu       sync.Mutex
	helper   string
	err      error
	chosen   agent.HookTransport
	checking bool
}

func (a *App) hookTransport() agent.HookTransport {
	if cmp.Or(a.LocalOS, runtime.GOOS) != "linux" {
		return agent.MacHooks
	}
	a.reach.mu.Lock()
	chosen, checking := a.reach.chosen, a.reach.checking
	a.reach.checking = true
	a.reach.mu.Unlock()
	if !checking {
		a.background(func() { a.resolveHookTransport() })
	}
	if chosen == nil {
		return a.expectedHookTransport()
	}
	return chosen
}

func (a *App) expectedHookTransport() agent.HookTransport {
	if dir := a.Sandbox.HelperDir; dir != "" {
		return agent.HelperHooks{Path: filepath.Join(dir, helperbin.Name)}
	}
	if _, err := helperbin.Binary(runtime.GOARCH); err != nil {
		return agent.CurlHooks{Path: "curl"}
	}
	return agent.HelperHooks{Path: filepath.Join(a.sandboxCache(), "helper", runtime.GOARCH, helperbin.Name)}
}

func (a *App) resolveHookTransport() agent.HookTransport {
	t := a.lookHookTransport()
	a.reach.mu.Lock()
	a.reach.chosen, a.reach.checking = t, false
	a.reach.mu.Unlock()
	return t
}

func (a *App) lookHookTransport() agent.HookTransport {
	a.reach.mu.Lock()
	had, hadErr := a.reach.helper, a.reach.err
	a.reach.mu.Unlock()
	if had != "" {
		if _, err := a.Files.Stat(had); err == nil {
			return agent.HelperHooks{Path: had}
		}
	}
	dir := a.Sandbox.HelperDir
	var err error
	if dir == "" {
		dir, err = helperbin.Install(a.Files, filepath.Join(a.sandboxCache(), "helper"), runtime.GOARCH)
	}
	if err == nil {
		_, err = a.Files.Stat(filepath.Join(dir, helperbin.Name))
	}
	if err != nil {
		if hadErr == nil {
			log.Printf("agents post their hooks with curl: bento couldn't install its helper: %v", err)
		}
		curl := a.hostCurl()
		a.reach.mu.Lock()
		a.reach.helper, a.reach.err = "", err
		a.reach.mu.Unlock()
		return agent.CurlHooks{Path: curl}
	}
	path := filepath.Join(dir, helperbin.Name)
	a.reach.mu.Lock()
	a.reach.helper, a.reach.err = path, nil
	a.reach.mu.Unlock()
	return agent.HelperHooks{Path: path}
}

func (a *App) hostCurl() string {
	if p, err := agent.LookPath(a.Files, "curl"); err == nil {
		return p
	}
	return agent.MacCurl
}

func (a *App) readyHookTransport() {
	if cmp.Or(a.LocalOS, runtime.GOOS) != "linux" {
		return
	}
	a.reach.mu.Lock()
	a.reach.checking = true
	a.reach.mu.Unlock()
	a.background(func() { a.resolveHookTransport() })
}
