package main

import (
	"net"
	"os/exec"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/pasteboard"
)

var desktop desktopOS = macDesktop{}

type macDesktop struct{}

func (macDesktop) version() string {
	v, err := syscall.Sysctl("kern.osproductversion")
	if err != nil || v == "" {
		return "macOS"
	}
	return "macOS " + v
}

func (macDesktop) open(target string) *exec.Cmd { return exec.Command("open", target) }

func (macDesktop) openInEditor(path string) *exec.Cmd { return exec.Command("open", "-t", path) }

func (macDesktop) reveal(path string) *exec.Cmd { return exec.Command("open", "-R", path) }

func (macDesktop) fileManager() string { return "Finder" }

func (macDesktop) notificationSettings() (*exec.Cmd, error) {
	return exec.Command("open", "x-apple.systempreferences:com.apple.Notifications-Settings.extension"), nil
}

func (macDesktop) containerGateways() []string { return nil }

func (macDesktop) receiverSocket() (net.Listener, error) { return nil, nil }

func (macDesktop) pasteboard() app.Pasteboard { return pasteboard.Mac{} }

func (macDesktop) picker() filepick.Picker { return filepick.System() }

func (macDesktop) register(string) error { return nil }
