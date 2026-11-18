package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

var sourceDir string
var updatedExecutable string

var appVersion, appCommit string

type appUpdates struct {
	source ui.UpdateSource
	bundle string
	build  func()
}

func startUpdates(wake func()) (appUpdates, func()) {
	none := func() {}
	if runtime.GOOS != "darwin" {
		return appUpdates{}, none
	}
	exe, _ := os.Executable()
	if resolved, err := macFiles.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if dir := sourceCheckout(); dir != "" {
		home, err := macFiles.UserHomeDir()
		if err != nil {
			return appUpdates{}, none
		}
		bundle := filepath.Join(home, "Applications", "Bento.app")
		if installed := appBundle(exe); installed != "" {
			bundle = installed
		}
		u := selfupdate.New(macFiles, dir, filepath.Join(home, ".local", "bin", "bento"), bundle, wake)
		return appUpdates{source: u, bundle: bundle, build: u.StartBuild}, runUpdates(u.Run)
	}
	brew := brewPath()
	if appVersion == "" || brew == "" || !caskInstalled(brew) {
		return appUpdates{}, none
	}
	bundle := appBundle(exe)
	if bundle == "" {
		bundle = "/Applications/Bento.app"
	}
	b := selfupdate.NewBrew(macFiles, appVersion, bundle, brew, wake)
	return appUpdates{source: b, bundle: bundle}, runUpdates(b.Run)
}

func sourceCheckout() string {
	if sourceDir != "" {
		return sourceDir
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(file) {
		return ""
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
}

func brewPath() string {
	if p, err := exec.LookPath("brew"); err == nil {
		return p
	}
	if _, err := macFiles.Stat("/opt/homebrew/bin/brew"); err == nil {
		return "/opt/homebrew/bin/brew"
	}
	return ""
}

func caskInstalled(brew string) bool {
	prefix := filepath.Dir(filepath.Dir(brew))
	_, err := macFiles.Stat(filepath.Join(prefix, "Caskroom", "bento"))
	return err == nil
}

func runUpdates(run func(context.Context)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	crash.Go("checking app updates", func() { defer close(done); run(ctx) })
	var once sync.Once
	return func() { once.Do(func() { cancel(); <-done }) }
}
