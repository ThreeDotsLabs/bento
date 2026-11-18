package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type TokenSource string

const (
	SourceNone     TokenSource = ""
	SourceEnv      TokenSource = "environment"
	SourceGH       TokenSource = "gh"
	SourceKeychain TokenSource = "keychain"
)

func FindToken(fsys files.FS, host string) (string, TokenSource) {
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if v := strings.TrimSpace(fsys.Getenv(k)); v != "" {
			return v, SourceEnv
		}
	}
	if tok := ghToken(fsys, host); tok != "" {
		return tok, SourceGH
	}
	if tok, err := (Keychain{Files: fsys}).Get(host); err == nil && tok != "" {
		return tok, SourceKeychain
	}
	return "", SourceNone
}

func ghToken(fsys files.FS, host string) string {
	dir := fsys.Getenv("GH_CONFIG_DIR")
	if dir == "" {
		home, _ := fsys.UserHomeDir()
		dir = filepath.Join(home, ".config", "gh")
	}
	data, err := fsys.ReadFile(filepath.Join(dir, "hosts.yml"))
	if err != nil {
		return ""
	}
	user, token := parseHostsYAML(string(data), host)
	if token != "" {
		return token
	}
	if user == "" {
		return ""
	}
	if runtime.GOOS == "darwin" {
		if v, err := securityFind(fsys, "gh:"+host, user); err == nil {
			if strings.HasPrefix(v, "go-keyring-base64:") {
				if b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, "go-keyring-base64:")); err == nil {
					v = string(b)
				}
			}
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		}
	}
	if gh, err := exec.LookPath("gh"); err == nil {
		cmd := exec.Command(gh, "auth", "token", "--hostname", host)
		cmd.Env = fsys.Environ()
		out, err := cmd.Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

func parseHostsYAML(text, host string) (user, token string) {
	inHost := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " "))
		switch {
		case indent == 0 && strings.HasSuffix(trimmed, ":"):
			inHost = strings.TrimSuffix(trimmed, ":") == host
		case inHost && strings.HasPrefix(trimmed, "user:"):
			user = strings.TrimSpace(strings.TrimPrefix(trimmed, "user:"))
		case inHost && strings.HasPrefix(trimmed, "oauth_token:") && token == "":
			token = strings.TrimSpace(strings.TrimPrefix(trimmed, "oauth_token:"))
		}
	}
	return user, token
}

type Keychain struct {
	Files files.FS
	Dir   string
}

const keychainService = "bento GitHub"

func (k Keychain) file(host string) string {
	dir := k.Dir
	if dir == "" {
		base, _ := k.Files.UserConfigDir()
		dir = filepath.Join(base, "bento")
	}
	return filepath.Join(dir, "github-"+host+".token")
}

func (k Keychain) Get(host string) (string, error) {
	if runtime.GOOS == "darwin" && k.Dir == "" {
		v, err := securityFind(k.Files, keychainService, host)
		if err == nil {
			return strings.TrimSpace(v), nil
		}
	}
	b, err := k.Files.ReadFile(k.file(host))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func (k Keychain) Set(host, token string) error {
	if runtime.GOOS == "darwin" && k.Dir == "" {
		cmd := exec.Command("security", "add-generic-password", "-U", "-s", keychainService, "-a", host, "-w", token)
		cmd.Env = k.Files.Environ()
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("security: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	if err := k.Files.MkdirAll(filepath.Dir(k.file(host)), 0o700); err != nil {
		return err
	}
	return k.Files.WriteFile(k.file(host), []byte(token+"\n"), 0o600)
}

func (k Keychain) Delete(host string) error {
	if runtime.GOOS == "darwin" && k.Dir == "" {
		cmd := exec.Command("security", "delete-generic-password", "-s", keychainService, "-a", host)
		cmd.Env = k.Files.Environ()
		_ = cmd.Run()
		return nil
	}
	err := k.Files.Remove(k.file(host))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func securityFind(fsys files.FS, service, account string) (string, error) {
	out, _, err := spawn.Cmd{Path: "security", Args: []string{"find-generic-password", "-s", service, "-a", account, "-w"}, Env: fsys.Environ()}.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

var ClientID = "178c6fc778ccc68e1d6a"

var Scopes = "repo read:org"

type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

func (c *Client) StartDeviceFlow(ctx context.Context) (DeviceCode, error) {
	form := url.Values{"client_id": {ClientID}, "scope": {Scopes}}
	var dc DeviceCode
	if err := c.postForm(ctx, c.web()+"/login/device/code", form, &dc); err != nil {
		return DeviceCode{}, err
	}
	if dc.Interval == 0 {
		dc.Interval = 5
	}
	return dc, nil
}

var ErrPending = errors.New("authorization pending")

var ErrDenied = errors.New("access denied")

var ErrExpired = errors.New("device code expired")

func (c *Client) PollDeviceFlow(ctx context.Context, dc DeviceCode) (token string, interval int, err error) {
	form := url.Values{"client_id": {ClientID}, "device_code": {dc.DeviceCode}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
		Interval    int    `json:"interval"`
	}
	if err := c.postForm(ctx, c.web()+"/login/oauth/access_token", form, &out); err != nil {
		return "", dc.Interval, err
	}
	interval = dc.Interval
	if out.Interval > 0 {
		interval = out.Interval
	}
	switch out.Error {
	case "":
		if out.AccessToken == "" {
			return "", interval, errors.New("GitHub returned no token")
		}
		return out.AccessToken, interval, nil
	case "authorization_pending":
		return "", interval, ErrPending
	case "slow_down":
		return "", interval + 5, ErrPending
	case "access_denied":
		return "", interval, ErrDenied
	case "expired_token":
		return "", interval, ErrExpired
	}
	return "", interval, fmt.Errorf("GitHub: %s", firstNonEmpty(out.Description, out.Error))
}

func (c *Client) postForm(ctx context.Context, u string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return &Error{Status: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
	}
	return json.Unmarshal(bytes.TrimSpace(raw), out)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func Interval(seconds int) time.Duration {
	if seconds <= 0 {
		seconds = 5
	}
	return time.Duration(seconds) * time.Second
}
