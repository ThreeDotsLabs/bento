package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const keychainService = "Claude Code-credentials"

type Credentials struct {
	AccessToken  string
	ExpiresAt    time.Time
	Subscription string
	Tier         string
}

func (c Credentials) Plan() string {
	sub := strings.TrimSpace(c.Subscription)
	if sub == "" {
		return ""
	}
	name := strings.ToUpper(sub[:1]) + sub[1:]
	if i := strings.LastIndex(c.Tier, "_"+sub+"_"); i >= 0 {
		if mult := c.Tier[i+len(sub)+2:]; strings.HasSuffix(mult, "x") {
			return name + " " + mult
		}
	}
	return name
}

func ReadCredentials(fsys files.FS) (Credentials, error) {
	if b, err := fsys.ReadFile(credentialsFile(fsys, fsys.Getenv)); err == nil {
		return parseCredentials(b)
	}
	if runtime.GOOS != "darwin" {
		return Credentials{}, ErrNoCredentials
	}
	b, err := readKeychain(fsys)
	if err != nil {
		return Credentials{}, err
	}
	return parseCredentials(b)
}

func readKeychain(fsys files.FS) ([]byte, error) {
	out, stderr, err := spawn.Cmd{Path: "security", Args: []string{"find-generic-password", "-s", keychainService, "-w"}, Env: fsys.Environ()}.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			msg := strings.TrimSpace(string(stderr))
			if strings.Contains(msg, "could not be found") {
				return nil, ErrNoCredentials
			}
			return nil, fmt.Errorf("claude usage: keychain: %s", msg)
		}
		return nil, fmt.Errorf("claude usage: keychain: %w", err)
	}
	return out, nil
}

func credentialsFile(fsys files.FS, getenv func(string) string) string {
	dir := getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home := getenv("HOME")
		if home == "" {
			home, _ = fsys.UserHomeDir()
		}
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Join(dir, ".credentials.json")
}

func parseCredentials(b []byte) (Credentials, error) {
	var raw struct {
		OAuth *struct {
			AccessToken      string  `json:"accessToken"`
			ExpiresAt        float64 `json:"expiresAt"`
			SubscriptionType string  `json:"subscriptionType"`
			RateLimitTier    string  `json:"rateLimitTier"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Credentials{}, fmt.Errorf("claude usage: credentials: %w", err)
	}
	if raw.OAuth == nil || strings.TrimSpace(raw.OAuth.AccessToken) == "" {
		return Credentials{}, ErrNoCredentials
	}
	c := Credentials{
		AccessToken:  strings.TrimSpace(raw.OAuth.AccessToken),
		Subscription: raw.OAuth.SubscriptionType,
		Tier:         raw.OAuth.RateLimitTier,
	}
	if raw.OAuth.ExpiresAt > 0 {
		c.ExpiresAt = time.UnixMilli(int64(raw.OAuth.ExpiresAt))
	}
	return c, nil
}
