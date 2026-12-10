package main

import "strings"

func openBentoCommand(exe, statePath string) (string, []string) {
	if i := strings.Index(exe, ".app/Contents/MacOS/"); i >= 0 {
		return "/usr/bin/open", []string{"-n", exe[:i+len(".app")]}
	}
	if statePath != "" {
		return exe, []string{"-state", statePath}
	}
	return exe, nil
}
