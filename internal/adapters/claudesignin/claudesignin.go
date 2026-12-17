package claudesignin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/noio"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

var ErrUnreadable = errors.New("bento can't read who is signed in")

var ErrOtherName = errors.New("claude named another account than the one signed in")

type Reader struct {
	Program func() string
	Environ func() []string
}

var notForARead = []string{"HTTPS_PROXY", "https_proxy", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"}

func (r Reader) ReadSignIn(ctx context.Context, configDir, sessionsDir string) (core.SignInReading, error) {
	noio.Check("exec")
	prog := "claude"
	if r.Program != nil {
		prog = r.Program()
	}
	cmd := exec.CommandContext(ctx, prog, "auth", "status", "--json")
	cmd.Env = readEnv(r.environ(), configDir, sessionsDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	code := 0
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		return core.SignInReading{}, fmt.Errorf("reading who is signed in: starting %s: %w", prog, err)
	}
	return ParseRun(prog, out, code, stderr.String())
}

func ParseRun(prog string, out []byte, code int, stderr string) (core.SignInReading, error) {
	if code != 0 && code != 1 {
		return core.SignInReading{}, fmt.Errorf("reading who is signed in: %s auth status exited with %d%s", prog, code, itSaid(stderr))
	}
	reading, err := Parse(out)
	if err != nil {
		return core.SignInReading{}, fmt.Errorf("%s auth status: %w%s", prog, err, itSaid(stderr))
	}
	return reading, nil
}

func (r Reader) environ() []string {
	if r.Environ == nil {
		return nil
	}
	return r.Environ()
}

func readEnv(env []string, configDir, sessionsDir string) []string {
	drop := notForARead
	if configDir != "" {
		drop = append(drop[:len(drop):len(drop)], "CLAUDE_CONFIG_DIR", "CLAUDE_SECURESTORAGE_CONFIG_DIR")
	}
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		dropped := false
		for _, d := range drop {
			dropped = dropped || name == d
		}
		if !dropped {
			out = append(out, kv)
		}
	}
	if configDir != "" {
		out = append(out, "CLAUDE_CONFIG_DIR="+configDir)
		if sessionsDir != "" {
			out = append(out, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+sessionsDir)
		}
	}
	return out
}

type status struct {
	LoggedIn         *bool  `json:"loggedIn"`
	AuthMethod       string `json:"authMethod"`
	Email            string `json:"email"`
	OrgID            string `json:"orgId"`
	OrgName          string `json:"orgName"`
	SubscriptionType string `json:"subscriptionType"`
	StoredOrg        string `json:"storedLoginOrganizationUuid"`
}

const claudeAI = "claude.ai"

func Parse(out []byte) (core.SignInReading, error) {
	var s status
	if err := json.Unmarshal(bytes.TrimSpace(out), &s); err != nil {
		return core.SignInReading{}, fmt.Errorf("%w: its answer isn't JSON (%s)", ErrUnreadable, answered(string(out)))
	}
	if s.LoggedIn == nil {
		return core.SignInReading{}, fmt.Errorf("%w: its answer has no loggedIn", ErrUnreadable)
	}
	if !*s.LoggedIn || s.AuthMethod != claudeAI {
		return core.SignInReading{}, nil
	}
	if s.StoredOrg != "" && s.OrgID != "" && s.StoredOrg != s.OrgID {
		return core.SignInReading{}, fmt.Errorf("%w: %s's organisation is %s, the session's %s", ErrOtherName, s.Email, s.OrgID, s.StoredOrg)
	}
	return core.SignInReading{SignedIn: true, Email: s.Email, OrgID: s.OrgID, OrgName: s.OrgName, Subscription: s.SubscriptionType}, nil
}

func itSaid(stderr string) string {
	if why := said.Why(stderr); why != "" {
		return ": it said " + why
	}
	return ""
}

func answered(out string) string {
	if why := said.Why(out); why != "" {
		return why
	}
	return "empty"
}
