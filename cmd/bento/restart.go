package main

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

func appBundle(exe string) string {
	macos := filepath.Dir(exe)
	contents := filepath.Dir(macos)
	bundle := filepath.Dir(contents)
	if filepath.IsAbs(exe) && filepath.Base(macos) == "MacOS" && filepath.Base(contents) == "Contents" && filepath.Ext(bundle) == ".app" {
		return bundle
	}
	return ""
}

var openProgram = "/usr/bin/open"

const relaunchScript = `while kill -0 "$1" 2>/dev/null; do sleep 0.1; done
shift
exec "$@"`

func bundleRelaunch(exe string, args []string, pid int) *exec.Cmd {
	bundle := appBundle(exe)
	if bundle == "" {
		return nil
	}
	argv := append([]string{"-c", relaunchScript, "sh", strconv.Itoa(pid), openProgram, "-n", bundle, "--args"}, args...)
	cmd := exec.Command("/bin/sh", argv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}
