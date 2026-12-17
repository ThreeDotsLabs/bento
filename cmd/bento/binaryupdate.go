package main

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
)

func bentoPackage(exe string, read func(string) ([]byte, error)) string {
	if exe != selfupdate.PackageExecutable {
		return ""
	}
	kind, err := read(selfupdate.PackageMarker)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(kind))
}

func packageManaged(exe string) bool {
	p := filepath.ToSlash(exe)
	for _, dir := range []string{"/linuxbrew/", "/homebrew/", "/Cellar/", "/nix/store/"} {
		if strings.Contains(p, dir) {
			return true
		}
	}
	return false
}

func dirWritable(dir string) bool {
	return unix.Access(dir, unix.W_OK) == nil
}
