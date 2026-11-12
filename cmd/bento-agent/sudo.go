package main

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
)

func sudoPath(path string, root bool, dir string) (string, error) {
	has := inPath("sudo", path)
	var msg string
	switch {
	case root && !has:
		name := "agent"
		if u, err := user.Current(); err == nil {
			name = u.Username
		}
		msg = "sudo: this image has no sudo. Root is allowed in this container: add sudo to the space's image (its Dockerfile):\n" +
			"  RUN apt-get update && apt-get install -y sudo \\\n" +
			"   && echo '" + name + " ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/" + name + "\n"
	case !root && has:
		msg = "sudo: root isn't allowed in this space's container.\n" +
			"To allow it, tick Allow sudo in the container in the space's Settings › Sandbox (or write sandbox.allow-sudo: true in .bento/space.yml), then start this tab again: root inside this container only, never your Mac.\n" +
			"Or install without root (pip install --user, npm with a prefix in your home, go install), or add what you need to the space's image.\n"
	default:
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return path, err
	}
	script := "#!/bin/sh\ncat >&2 <<'BENTO'\n" + strings.TrimSuffix(msg, "\n") + "\nBENTO\nexit 1\n"
	tmp := filepath.Join(dir, fmt.Sprintf(".sudo-%d", os.Getpid()))
	if err := os.WriteFile(tmp, []byte(script), 0o755); err != nil {
		return path, err
	}
	if err := os.Rename(tmp, filepath.Join(dir, "sudo")); err != nil {
		return path, err
	}
	if root {
		return path + ":" + dir, nil
	}
	return dir + ":" + path, nil
}

func inPath(name, path string) bool {
	for _, dir := range filepath.SplitList(path) {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}
