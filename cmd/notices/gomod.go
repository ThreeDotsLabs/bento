package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

type module struct {
	Path, Version, Dir string
	Replace            string
}

type target struct {
	goos, goarch string
	cgo          bool
	mains        []string
}

var targets = []target{
	{"darwin", "arm64", true, []string{"./cmd/bento"}},
	{"linux", "arm64", true, []string{"./cmd/bento"}},
	{"linux", "amd64", true, []string{"./cmd/bento"}},
	{"linux", "arm64", false, []string{"./cmd/bento-agent", "./cmd/bento-server"}},
	{"linux", "amd64", false, []string{"./cmd/bento-agent", "./cmd/bento-server"}},
}

type modules interface {
	list(ctx context.Context, root string) ([]module, error)
	goroot(ctx context.Context, root string) (dir, version string, err error)
}

type goList struct{}

const listFormat = `{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{"\t"}}{{with .Replace}}{{.Path}}{{end}}{{end}}{{end}}`

func (goList) list(ctx context.Context, root string) ([]module, error) {
	byPath := map[string]module{}
	for _, t := range targets {
		cgo := "0"
		if t.cgo {
			cgo = "1"
		}
		args := append([]string{"list", "-deps", "-f", listFormat}, t.mains...)
		out, err := goCmd(ctx, root, []string{"GOOS=" + t.goos, "GOARCH=" + t.goarch, "CGO_ENABLED=" + cgo}, args...)
		if err != nil {
			return nil, fmt.Errorf("modules of %s for %s/%s: %w", strings.Join(t.mains, " "), t.goos, t.goarch, err)
		}
		mods, err := parseList(out)
		if err != nil {
			return nil, err
		}
		for _, m := range mods {
			byPath[m.Path] = m
		}
	}
	all := make([]module, 0, len(byPath))
	for _, m := range byPath {
		all = append(all, m)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Path < all[j].Path })
	return all, nil
}

func (goList) goroot(ctx context.Context, root string) (string, string, error) {
	out, err := goCmd(ctx, root, nil, "env", "GOROOT", "GOVERSION")
	if err != nil {
		return "", "", err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return "", "", fmt.Errorf("go env GOROOT GOVERSION said %q", out)
	}
	return lines[0], lines[1], nil
}

func parseList(out []byte) ([]module, error) {
	var mods []module
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			return nil, fmt.Errorf("go list wrote %q", line)
		}
		if f[2] == "" {
			return nil, fmt.Errorf("module %s %s: not in the module cache", f[0], f[1])
		}
		mods = append(mods, module{Path: f[0], Version: f[1], Dir: f[2], Replace: f[3]})
	}
	return mods, nil
}

func goCmd(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
