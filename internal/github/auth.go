package github

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func FindToken(fsys files.FS, host string) (string, forge.TokenSource) {
	if envHost(host) {
		for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
			if v := strings.TrimSpace(fsys.Getenv(k)); v != "" {
				return v, forge.SourceEnv
			}
		}
	}
	if tok := ghToken(fsys, host); tok != "" {
		return tok, forge.SourceGH
	}
	if tok, err := (Keychain{Files: fsys}).Get(host); err == nil && tok != "" {
		return tok, forge.SourceKeychain
	}
	return "", forge.SourceNone
}

func envHost(host string) bool {
	host = strings.ToLower(host)
	return host == "github.com" || strings.HasSuffix(host, ".ghe.com")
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

func GHHosts(fsys files.FS) []string {
	text, ok := ghHostsConfig(fsys)
	if !ok {
		return nil
	}
	return parseGHHosts(text)
}

func ghHostsConfig(fsys files.FS) (string, bool) {
	if d := fsys.Getenv("GH_CONFIG_DIR"); d != "" {
		b, err := fsys.ReadFile(filepath.Join(d, "hosts.yml"))
		return string(b), err == nil
	}
	var dirs []string
	if d := fsys.Getenv("XDG_CONFIG_HOME"); d != "" {
		dirs = append(dirs, filepath.Join(d, "gh"))
	}
	if home, err := fsys.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".config", "gh"))
	}
	for _, d := range dirs {
		if b, err := fsys.ReadFile(filepath.Join(d, "hosts.yml")); err == nil {
			return string(b), true
		}
	}
	return "", false
}

func parseGHHosts(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent != 0 || !strings.HasSuffix(trimmed, ":") {
			continue
		}
		key := strings.TrimSpace(strings.TrimSuffix(trimmed, ":"))
		if len(key) >= 2 && (key[0] == '"' || key[0] == '\'') && key[len(key)-1] == key[0] {
			key = key[1 : len(key)-1]
		}
		h := strings.ToLower(strings.TrimSpace(key))
		if h == "" || h == "github.com" || seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, h)
	}
	return out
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
	Files   files.FS
	Dir     string
	Service string
}

const keychainService = "bento GitHub"

func (k Keychain) service() string { return cmp.Or(k.Service, keychainService) }

func (k Keychain) file(host string) string {
	dir := k.Dir
	if dir == "" {
		base, _ := k.Files.UserConfigDir()
		dir = filepath.Join(base, "bento")
	}
	prefix := strings.ToLower(strings.TrimPrefix(k.service(), "bento ")) + "-"
	return filepath.Join(dir, prefix+host+".token")
}

func (k Keychain) Get(host string) (string, error) {
	if runtime.GOOS == "darwin" && k.Dir == "" {
		v, err := securityFind(k.Files, k.service(), host)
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
		cmd := exec.Command("security", "add-generic-password", "-U", "-s", k.service(), "-a", host, "-w", token)
		cmd.Env = k.Files.Environ()
		if out, err := cmd.CombinedOutput(); err != nil {
			return &KeychainRefused{Out: string(out), Err: err}
		}
		return nil
	}
	if err := k.Files.MkdirAll(filepath.Dir(k.file(host)), 0o700); err != nil {
		return err
	}
	return k.Files.WriteFile(k.file(host), []byte(token+"\n"), 0o600)
}

type KeychainRefused struct {
	Out string
	Err error
}

func (e *KeychainRefused) Error() string {
	return "security: " + strings.TrimPrefix(strings.TrimSpace(e.Out), "security: ")
}
func (e *KeychainRefused) Unwrap() error { return e.Err }

func (e *KeychainRefused) Program() string { return "security" }

func (e *KeychainRefused) KeptOutput() string { return e.Out }

func (k Keychain) Delete(host string) error {
	if runtime.GOOS == "darwin" && k.Dir == "" {
		cmd := exec.Command("security", "delete-generic-password", "-s", k.service(), "-a", host)
		cmd.Env = k.Files.Environ()
		_ = cmd.Run()
		return nil
	}
	err := k.Files.Remove(k.file(host))
	if errors.Is(err, fs.ErrNotExist) {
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

func (c *Client) StartDeviceFlow(ctx context.Context) (forge.DeviceCode, error) {
	form := url.Values{"client_id": {ClientID}, "scope": {Scopes}}
	var dc forge.DeviceCode
	if err := c.postForm(ctx, c.web()+"/login/device/code", form, &dc); err != nil {
		return forge.DeviceCode{}, err
	}
	if dc.Interval == 0 {
		dc.Interval = 5
	}
	return dc, nil
}

func (c *Client) PollDeviceFlow(ctx context.Context, dc forge.DeviceCode) (token string, interval int, err error) {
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
		return "", interval, forge.ErrPending
	case "slow_down":
		return "", interval + 5, forge.ErrPending
	case "access_denied":
		return "", interval, forge.ErrDenied
	case "expired_token":
		return "", interval, forge.ErrExpired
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
		return &forge.Error{Status: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
	}
	return json.Unmarshal(bytes.TrimSpace(raw), out)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
