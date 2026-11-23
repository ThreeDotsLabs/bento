package osdirs

import (
	"path/filepath"
	"runtime"
)

type layout interface {
	logs(home string) string
	logsShown() string
}

type mac struct{}

func (mac) logs(home string) string { return filepath.Join(home, "Library", "Logs", "bento") }
func (mac) logsShown() string       { return "~/Library/Logs/bento" }

type xdg struct{}

func (xdg) logs(home string) string { return filepath.Join(home, ".local", "state", "bento") }
func (xdg) logsShown() string       { return "~/.local/state/bento" }

var system = layoutOf(runtime.GOOS)

func UseMac() (restore func()) {
	prev := system
	system = mac{}
	return func() { system = prev }
}

func layoutOf(goos string) layout {
	if goos == "darwin" {
		return mac{}
	}
	return xdg{}
}

func Logs(home string) string { return system.logs(home) }

func Log(home, name string) string { return filepath.Join(system.logs(home), name) }

func LogShown(name string) string { return system.logsShown() + "/" + name }
