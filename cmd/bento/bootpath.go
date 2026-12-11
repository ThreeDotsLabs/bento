package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

var launchdPath = []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}

func startPath(fsys files.FS, home, path string) string {
	for _, dir := range filepath.SplitList(path) {
		if dir != "" && !slices.Contains(launchdPath, dir) {
			return ""
		}
	}
	var dirs []string
	add := func(dir string) {
		if dir != "" && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range []string{"/opt/homebrew/bin", "/opt/homebrew/sbin", filepath.Join(home, ".local", "bin")} {
		if fi, err := fsys.Stat(dir); err == nil && fi.IsDir() {
			add(dir)
		}
	}
	sources := []string{"/etc/paths"}
	if entries, err := fsys.ReadDir("/etc/paths.d"); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				sources = append(sources, filepath.Join("/etc/paths.d", e.Name()))
			}
		}
	}
	for _, src := range sources {
		data, err := fsys.ReadFile(src)
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(data)) {
			add(strings.TrimSpace(line))
		}
	}
	for _, dir := range filepath.SplitList(path) {
		add(dir)
	}
	return strings.Join(dirs, string(filepath.ListSeparator))
}

func setStartPath() error {
	home, err := macFiles.UserHomeDir()
	if err != nil {
		return fmt.Errorf("the home folder for PATH: %w", err)
	}
	path := startPath(macFiles, home, macFiles.Getenv("PATH"))
	if path == "" {
		return nil
	}
	if err := os.Setenv("PATH", path); err != nil {
		return fmt.Errorf("setting PATH: %w", err)
	}
	return nil
}

func startDir(wd, home string) string {
	if wd == "/" {
		return home
	}
	return ""
}

func setStartDir() error {
	wd, err := macFiles.Getwd()
	if err != nil {
		return fmt.Errorf("the folder bento started in: %w", err)
	}
	home, err := macFiles.UserHomeDir()
	if err != nil {
		return fmt.Errorf("the home folder to start in: %w", err)
	}
	dir := startDir(wd, home)
	if dir == "" {
		return nil
	}
	if err := os.Chdir(dir); err != nil {
		return fmt.Errorf("starting in %s: %w", dir, err)
	}
	return nil
}
