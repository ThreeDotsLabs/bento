package main

import (
	"fmt"
	"net"
	"os"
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

func (macDesktop) reveal(paths ...string) *exec.Cmd {
	if len(paths) == 1 {
		return exec.Command("open", "-R", paths[0])
	}
	script := `on run argv
	set fs to {}
	repeat with p in argv
		set end of fs to (POSIX file (p as text))
	end repeat
	tell application "Finder"
		reveal fs
		activate
	end tell
end run`
	return exec.Command("osascript", append([]string{"-e", script}, paths...)...)
}

func (macDesktop) fileManager() string { return "Finder" }

func (macDesktop) notificationSettings() (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("finding the executable: %w", err)
	}
	return exec.Command("open", notificationSettingsPage(exe)), nil
}

const bundleID = "com.threedotslabs.bento"

func notificationSettingsPage(exe string) string {
	const page = "x-apple.systempreferences:com.apple.Notifications-Settings.extension"
	if appBundle(exe) == "" {
		return page
	}
	return page + "?id=" + bundleID
}

func (macDesktop) localNetworkSettings() (*exec.Cmd, error) {
	return exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork"), nil
}

func (macDesktop) containerGateways() []string { return nil }

func (macDesktop) receiverSocket() (net.Listener, error) { return nil, nil }

func (macDesktop) pasteboard() app.Pasteboard { return pasteboard.Mac{} }

func (macDesktop) picker() filepick.Picker { return filepick.System() }

func (macDesktop) register(string) error { return nil }
