package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

var sourceDir string
var updatedExecutable string

var appVersion, appCommit string

var forceUpdate bool

type appUpdates struct {
	source     ui.UpdateSource
	bundle     string
	executable string
	build      func()
	held       core.UpdateHeld
}

func startUpdates(wake func()) (appUpdates, func()) {
	none := func() {}
	if runtime.GOOS == "linux" {
		return startBinaryUpdates(wake)
	}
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
	if appVersion == "" {
		return appUpdates{}, none
	}
	held := updateHeld(exe)
	brew := brewPath()
	if held.EachStart() || brew == "" || !caskInstalled(brew) {
		return startAppZipUpdates(exe, held, wake)
	}
	bundle := appBundle(exe)
	if bundle == "" {
		bundle = "/Applications/Bento.app"
	}
	b := selfupdate.NewBrew(macFiles, appVersion, bundle, brew, wake)
	b.Force = forceUpdate
	return appUpdates{source: b, bundle: bundle}, runUpdates(b.Run)
}

func startAppZipUpdates(exe string, held core.UpdateHeld, wake func()) (appUpdates, func()) {
	bundle := appBundle(exe)
	if bundle == "" || runtime.GOARCH != "arm64" {
		return appUpdates{}, func() {}
	}
	a := selfupdate.NewAppZip(appVersion, bundle, wake)
	a.Force = forceUpdate
	return appUpdates{source: a, bundle: bundle, held: held}, runUpdates(a.Run)
}

func startBinaryUpdates(wake func()) (appUpdates, func()) {
	none := func() {}
	if appVersion == "" || sourceCheckout() != "" {
		return appUpdates{}, none
	}
	exe, err := os.Executable()
	if err != nil {
		return appUpdates{}, none
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return appUpdates{}, none
	}
	if kind := bentoPackage(exe, os.ReadFile); kind != "" {
		p := selfupdate.NewPackage(macFiles, appVersion, kind, exe, runtime.GOARCH, func() (string, error) {
			said, err := readyMacVersion(exe)
			return said.App, err
		}, wake)
		p.Force = forceUpdate
		return appUpdates{source: p, executable: exe}, runUpdates(p.Run)
	}
	if appImage != "" {
		if !dirWritable(filepath.Dir(appImage)) {
			return appUpdates{}, none
		}
		b := selfupdate.NewAppImage(macFiles, appVersion, appImage, runtime.GOARCH, wake)
		b.Force = forceUpdate
		return appUpdates{source: b, executable: appImage}, runUpdates(b.Run)
	}
	if packageManaged(exe) || !dirWritable(filepath.Dir(exe)) {
		return appUpdates{}, none
	}
	b := selfupdate.NewBinary(macFiles, appVersion, exe, runtime.GOOS, runtime.GOARCH, wake)
	b.Force = forceUpdate
	return appUpdates{source: b, executable: exe}, runUpdates(b.Run)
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

func readyMacVersionOf(program string, stat func(string) (fs.FileInfo, error), read func(string) (core.MacVersionSaid, error)) func() (core.MacVersionSaid, error) {
	var (
		mu   sync.Mutex
		key  string
		said core.MacVersionSaid
		err  error
	)
	return func() (core.MacVersionSaid, error) {
		mu.Lock()
		defer mu.Unlock()
		info, statErr := stat(program)
		if statErr != nil {
			return core.MacVersionSaid{}, fmt.Errorf("%s didn't say its version: %w", program, statErr)
		}
		if k := program + "@" + info.ModTime().String(); k != key {
			said, err = read(program)
			key = k
		}
		return said, err
	}
}

func readyMacVersion(program string) (core.MacVersionSaid, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, "--mac-version").Output()
	if err != nil {
		return core.MacVersionSaid{}, fmt.Errorf("%s didn't say its version: %w", program, err)
	}
	return core.ReadMacVersion(out)
}
