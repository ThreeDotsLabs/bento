package langkit

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

func Node(ctx context.Context, env server.Env, minMajor int) (string, error) {
	needs := &server.Needs{How: "runs on", What: fmt.Sprintf("node %d or newer", minMajor), Short: "node"}
	node, err := env.LookPath("node")
	if err != nil {
		needs.Found = NotOnPath("node")
		return "", needs
	}
	out, err := Output(ctx, env, node, "--version")
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(out)
	major, ok := Major(v)
	if !ok {
		return "", fmt.Errorf("node --version said %q", v)
	}
	if major < minMajor {
		needs.Found = "this Mac has node " + v
		return "", needs
	}
	return node, nil
}

func Major(v string) (int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	head, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(head)
	return n, err == nil
}

var versionRE = regexp.MustCompile(`\d+\.\d+(?:\.\d+)*`)

func VersionIn(out string) string { return versionRE.FindString(out) }

func NpmInstallCommand(ctx context.Context, env server.Env, npm, dir, spec string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, npm, "install", "--ignore-scripts", "--no-fund", "--no-audit", "--loglevel", "info", "--prefix", dir, spec)
	cmd.Env = env.CommandEnv()
	return cmd
}

func NpmInstall(ctx context.Context, env server.Env, dir, spec string, progress func(string)) error {
	npm, err := env.LookPath("npm")
	if err != nil {
		return errors.New("npm was not found on PATH")
	}
	if err := env.Files.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tail, err := RunStreaming(NpmInstallCommand(ctx, env, npm, dir, spec), progress)
	if err != nil {
		return &InstallFailed{Program: "npm", Err: err, Output: tail}
	}
	return nil
}
