package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/chatgptauth"
	"github.com/ThreeDotsLabs/bento/internal/adapters/sshremenv"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/serverbin"
)

func remEnvsWorld() (app.RemEnvsConfig, *sshremenv.SSH) {
	self, _ := os.Executable()
	mac := macName()
	s := &sshremenv.SSH{
		ControlBase:    "/tmp",
		AskpassProgram: self,
		Files:          macFiles,
	}
	return app.RemEnvsConfig{
		Link: sshremenv.Link{SSH: s, Client: mac},
		Carried: func(arch string) (remenv.Build, error) {
			b, err := serverbin.Carried(arch)
			if err != nil {
				return remenv.Build{}, err
			}
			return remenv.Build{Revision: b.Revision, Platform: b.Platform, Program: b.Program, SHA256: b.SHA256, Signed: b.Signed, Version: b.Version, ServerVersion: b.ServerVersion}, nil
		},
		MacName:       mac,
		SSHConfig:     func() ([]remenv.ConfigHost, error) { return sshremenv.SSHHosts(macFiles) },
		CodexSignIn:   codexRemEnvSignIn,
		RevokeChatGPT: chatgptauth.Revoke,
		Wakes:         sshremenv.Wakes,
	}, s
}

func codexRemEnvSignIn(ctx context.Context) ([]byte, error) {
	dir, err := macFiles.MkdirTemp("", "bento-remenv-sign-in-")
	if err != nil {
		return nil, err
	}
	defer macFiles.RemoveAll(dir)
	var env []string
	for _, kv := range macFiles.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "CODEX_HOME", "OPENAI_API_KEY", "CODEX_API_KEY":
			continue
		}
		env = append(env, kv)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, agent.ResolveCodex(macFiles), "-c", `cli_auth_credentials_store="file"`, "login")
	cmd.Env = append(env, "CODEX_HOME="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return nil, ctx.Err()
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return nil, errors.New("Codex's sign-in in the browser took more than 10 minutes.")
		}
		return nil, remenv.FailedBy("Codex's sign-in didn't finish.", "codex", string(out), err)
	}
	return macFiles.ReadFile(filepath.Join(dir, "auth.json"))
}

func macName() string {
	user := macFiles.Getenv("USER")
	remEnv, _ := os.Hostname()
	remEnv, _, _ = strings.Cut(remEnv, ".")
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
				return r
			}
			return -1
		}, s)
	}
	user, remEnv = clean(user), clean(remEnv)
	if user == "" {
		user = "bento"
	}
	if remEnv == "" {
		remEnv = "mac"
	}
	return user + "@" + remEnv
}
