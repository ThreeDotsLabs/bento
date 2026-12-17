package main

import (
	"context"
	"errors"
	"log"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"
)

func closedWith(quitErr, windowErr error, restarting bool) error {
	if quitErr != nil || windowErr == nil || restarting {
		return quitErr
	}
	if runtime.GOOS != "linux" {
		return windowErr
	}
	osRelease, err := macFiles.ReadFile("/etc/os-release")
	if err != nil {
		log.Print(err)
	}
	words := noWindowWords(windowErr, string(osRelease))
	notifyNoWindow(words)
	return &noWindowError{words: words, err: windowErr}
}

type noWindowError struct {
	words string
	err   error
}

func (e *noWindowError) Error() string { return e.words }
func (e *noWindowError) Unwrap() error { return e.err }

func noWindowWords(err error, osRelease string) string {
	if !strings.Contains(err.Error(), "no OpenGL implementation could be loaded") {
		return "bento can't open its window: " + err.Error()
	}
	const missing = "bento can't open its window: this computer has no OpenGL ES library (libGLESv2.so.2). Install it "
	var ids []string
	for line := range strings.Lines(osRelease) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		if k == "ID" || k == "ID_LIKE" {
			ids = append(ids, strings.Fields(strings.Trim(v, `"'`))...)
		}
	}
	for _, s := range []struct{ id, command string }{
		{"debian", "sudo apt install libgles2"},
		{"ubuntu", "sudo apt install libgles2"},
		{"fedora", "sudo dnf install libglvnd-gles"},
		{"rhel", "sudo dnf install libglvnd-gles"},
		{"suse", "sudo zypper install 'libGLESv2.so.2()(64bit)'"},
		{"arch", "sudo pacman -S libglvnd"},
	} {
		if slices.Contains(ids, s.id) {
			return missing + "with: " + s.command
		}
	}
	return missing + "with your system's package manager."
}

func notifyNoWindow(words string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	title, body, _ := strings.Cut(words, ": ")
	err := exec.CommandContext(ctx, "notify-send", "--app-name=bento", "--urgency=critical", title, body).Run()
	if err != nil && !errors.Is(err, exec.ErrNotFound) {
		log.Printf("notify-send: %v", err)
	}
}
