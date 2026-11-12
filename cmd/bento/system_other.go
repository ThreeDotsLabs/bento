//go:build !darwin

package main

import (
	"path/filepath"
	"runtime"
	"time"
)

func systemVersion() string { return runtime.GOOS }

func showInFinder(path string) { _ = openTarget(filepath.Dir(path)) }

func processStart() time.Time { return time.Time{} }
