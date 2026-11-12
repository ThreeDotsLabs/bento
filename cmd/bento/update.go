package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/selfupdate"
)

var sourceDir string
var updatedExecutable string

func startUpdates(wake func()) (*selfupdate.Updater, func()) {
	if runtime.GOOS != "darwin" {
		return nil, func() {}
	}
	dir := sourceDir
	if dir == "" {
		_, file, _, ok := runtime.Caller(0)
		if !ok || !filepath.IsAbs(file) {
			return nil, func() {}
		}
		dir = filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	}
	home, err := macFiles.UserHomeDir()
	if err != nil {
		return nil, func() {}
	}
	bundle := filepath.Join(home, "Applications", "Bento.app")
	if exe, err := os.Executable(); err == nil {
		if installed := appBundle(exe); installed != "" {
			bundle = installed
		}
	}
	u := selfupdate.New(macFiles, dir, filepath.Join(home, ".local", "bin", "bento"), bundle, wake)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	crash.Go("checking app updates", func() { defer close(done); u.Run(ctx) })
	var once sync.Once
	return u, func() { once.Do(func() { cancel(); <-done }) }
}
