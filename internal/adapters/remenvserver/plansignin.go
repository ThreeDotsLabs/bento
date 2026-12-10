package remenvserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const planSessionsName = "claude-sessions"

const planStatusMax = 64 << 10

const planStatusFor = 30 * time.Second

func signInAccount(a *remenvv1.AgentAccount) bool {
	return a != nil && a.GetKind() == remenv.KeySignIn
}

func (s *Server) planFolder(account string) (string, error) {
	if !remenv.ValidItemID(account) {
		return "", fmt.Errorf("%q is no account's id", account)
	}
	root := filepath.Join(StateDir(s.Home), planSessionsName)
	if err := privateDir(root); err != nil {
		return "", err
	}
	dir := filepath.Join(root, account)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return "", fmt.Errorf("%s belongs to uid %d, not to this account", dir, st.Uid)
	}
	return dir, nil
}

func (s *Server) planClaude(r *remenvv1.ClaudeSignInRequest) (string, error) {
	if !versionRe.MatchString(r.GetClaudeVersion()) || !sha256Re.MatchString(r.GetClaudeSha256()) {
		return "", status.Error(codes.InvalidArgument, "Claude Code's version is digits and dots, its SHA-256 64 hex digits")
	}
	program := filepath.Join(s.Home, remenv.ClaudePath(r.GetClaudeVersion()))
	if fileSum(program) != r.GetClaudeSha256() {
		return "", status.Error(codes.NotFound, errNoClaude.Error())
	}
	return program, nil
}

func (s *Server) planEnv(dir string) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN",
			"CLAUDE_CODE_OAUTH_REFRESH_TOKEN", "CLAUDE_CODE_OAUTH_SCOPES", "CLAUDE_CONFIG_DIR", "CLAUDE_SECURESTORAGE_CONFIG_DIR",
			"TERM", "HOME":
			return true
		}
		return false
	})
	return append(env, "TERM=xterm-256color", "HOME="+s.Home, "CLAUDE_CONFIG_DIR="+dir, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+dir)
}

func (s *Server) claudeSignIn(r *remenvv1.ClaudeSignInRequest) (string, error) {
	dir, err := s.planFolder(r.GetAccount())
	if err != nil {
		return "", status.Error(codes.InvalidArgument, err.Error())
	}
	program, err := s.planClaude(r)
	if err != nil {
		return "", err
	}
	argv, what := []string{program, "auth", "login", "--claudeai"}, "sign-in"
	if r.GetSignOut() {
		argv, what = []string{program, "auth", "logout"}, "sign-out"
	}
	t, err := s.startTerminalWith(s.Home, argv, s.planEnv(dir), true, uint16(min(r.GetCols(), 1000)), uint16(min(r.GetRows(), 1000)))
	if err != nil {
		return "", err
	}
	s.logf("a Claude plan's %s runs on its folder here", what)
	return t.id, nil
}

func (s *Server) claudeSignInStatus(ctx context.Context, r *remenvv1.ClaudeSignInRequest) (*remenvv1.ClaudeSignInStatusReply, error) {
	dir, err := s.planFolder(r.GetAccount())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	program, err := s.planClaude(r)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, planStatusFor)
	defer cancel()
	c := exec.CommandContext(ctx, program, "auth", "status", "--json")
	c.Dir, c.Env = s.Home, s.planEnv(dir)
	var out, errOut bytes.Buffer
	c.Stdout, c.Stderr = &limited{w: &out, n: planStatusMax}, &limited{w: &errOut, n: planStatusMax}
	err = c.Run()
	code := 0
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		return nil, status.Errorf(codes.Unavailable, "claude didn't run here: %v", err)
	}
	return &remenvv1.ClaudeSignInStatusReply{Output: out.Bytes(), Code: int32(code), Said: remenv.Line(said.Why(errOut.String()), remenv.MaxDetail)}, nil
}

type limited struct {
	w io.Writer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		_, _ = l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

func (x accountsService) ClaudeSignIn(_ context.Context, r *remenvv1.ClaudeSignInRequest) (*remenvv1.ClaudeSignInReply, error) {
	id, err := x.s.claudeSignIn(r)
	if err != nil {
		return nil, err
	}
	return &remenvv1.ClaudeSignInReply{TerminalId: id}, nil
}

func (x accountsService) ClaudeSignInStatus(ctx context.Context, r *remenvv1.ClaudeSignInRequest) (*remenvv1.ClaudeSignInStatusReply, error) {
	return x.s.claudeSignInStatus(ctx, r)
}

func (s *Server) planMount(ctx context.Context, account string, uid uint32) (args []string, dir string, err error) {
	dir, err = s.planFolder(account)
	if err != nil {
		return nil, "", err
	}
	if me := uint32(os.Getuid()); uid != me {
		if out, err := exec.CommandContext(ctx, "setfacl", "-R", "-m", fmt.Sprintf("u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", me), dir).CombinedOutput(); err != nil {
			return nil, "", fmt.Errorf("letting the sandbox's user at its Claude plan's sign-in: %s", aclWhy(out, err))
		}
	}
	return []string{"--mount", "type=bind,src=" + dir + ",dst=" + remenv.AgentSessionsDir,
		"--env", "CLAUDE_SECURESTORAGE_CONFIG_DIR=" + remenv.AgentSessionsDir}, dir, nil
}

func withOAuthAccount(path string, account json.RawMessage) ([]byte, error) {
	doc := map[string]json.RawMessage{}
	if b, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
	}
	doc["oauthAccount"] = account
	return json.MarshalIndent(doc, "", "  ")
}
