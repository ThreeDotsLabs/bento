package gitlab

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const SourceGlab = forge.TokenSource("glab")

func FindToken(fsys files.FS, host string) (string, forge.TokenSource) {
	return Provider{}.FindToken(fsys, host)
}

func (p Provider) FindToken(fsys files.FS, host string) (string, forge.TokenSource) {
	if strings.EqualFold(host, envHost(fsys)) {
		for _, k := range []string{"GITLAB_TOKEN", "GITLAB_ACCESS_TOKEN", "OAUTH_TOKEN"} {
			if v := strings.TrimSpace(fsys.Getenv(k)); v != "" {
				return v, forge.SourceEnv
			}
		}
	}
	text, ok := glabConfig(fsys)
	if !ok {
		return "", forge.SourceNone
	}
	h := parseGlabHost(text, host)
	if !h.known {
		return "", forge.SourceNone
	}
	if h.oauth {
		_, _ = p.glab()(fsys, "auth", "status", "--hostname", host)
	}
	if h.token != "" && !h.oauth {
		return h.token, SourceGlab
	}
	if v, err := p.keyring()(fsys, "glab:"+host+":token"); err == nil {
		if v = keyringValue(v); v != "" {
			return v, SourceGlab
		}
	}
	if v, err := p.glab()(fsys, "config", "get", "token", "--host", host); err == nil {
		if v = strings.TrimSpace(v); v != "" {
			return v, SourceGlab
		}
	}
	return "", forge.SourceNone
}

func envHost(fsys files.FS) string {
	for _, k := range []string{"GITLAB_HOST", "GL_HOST"} {
		if v := strings.TrimSpace(fsys.Getenv(k)); v != "" {
			if !strings.Contains(v, "://") {
				v = "https://" + v
			}
			if u, err := url.Parse(v); err == nil && u.Hostname() != "" {
				return u.Hostname()
			}
			return ""
		}
	}
	return "gitlab.com"
}

type Keyring func(fsys files.FS, service string) (string, error)

type GlabRun func(fsys files.FS, args ...string) (string, error)

func (p Provider) keyring() Keyring {
	if p.Keyring != nil {
		return p.Keyring
	}
	return func(fsys files.FS, service string) (string, error) {
		if runtime.GOOS != "darwin" {
			return "", errors.ErrUnsupported
		}
		out, _, err := spawn.Cmd{Path: "security", Args: []string{"find-generic-password", "-s", service, "-w"}, Env: fsys.Environ()}.Output()
		return string(out), err
	}
}

func (p Provider) glab() GlabRun {
	if p.Glab != nil {
		return p.Glab
	}
	return func(fsys files.FS, args ...string) (string, error) {
		out, _, err := spawn.Cmd{Path: "glab", Args: args, Env: fsys.Environ()}.Output()
		return string(out), err
	}
}

func keyringValue(v string) string {
	v = strings.TrimSpace(v)
	if b64, ok := strings.CutPrefix(v, "go-keyring-base64:"); ok {
		b, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return ""
		}
		v = string(b)
	}
	return strings.TrimSpace(v)
}

func glabConfig(fsys files.FS) (string, bool) {
	if d := fsys.Getenv("GLAB_CONFIG_DIR"); d != "" {
		b, err := fsys.ReadFile(filepath.Join(d, "config.yml"))
		return string(b), err == nil
	}
	var dirs []string
	home, err := fsys.UserHomeDir()
	if err == nil {
		dirs = append(dirs, filepath.Join(home, ".config", "glab-cli"))
	}
	if d := fsys.Getenv("XDG_CONFIG_HOME"); d != "" {
		dirs = append(dirs, filepath.Join(d, "glab-cli"))
	}
	if err == nil {
		dirs = append(dirs, filepath.Join(home, "Library", "Application Support", "glab-cli"))
	}
	for _, d := range dirs {
		if b, err := fsys.ReadFile(filepath.Join(d, "config.yml")); err == nil {
			return string(b), true
		}
	}
	return "", false
}

func GlabHosts(fsys files.FS) []string {
	text, ok := glabConfig(fsys)
	if !ok {
		return nil
	}
	return parseGlabHosts(text)
}

func parseGlabHosts(text string) []string {
	var out []string
	inHosts := false
	hostIndent := -1
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		switch {
		case indent == 0:
			inHosts, hostIndent = trimmed == "hosts:", -1
		case inHosts && (hostIndent < 0 || indent <= hostIndent):
			hostIndent = indent
			key, _, _ := strings.Cut(trimmed, ":")
			if h := strings.ToLower(yamlScalar(key)); h != "" {
				out = append(out, h)
			}
		}
	}
	return out
}

type glabHost struct {
	known, oauth bool
	token        string
}

func parseGlabHost(text, host string) glabHost {
	var h glabHost
	inHosts, inHost := false, false
	hostIndent := -1
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		switch {
		case indent == 0:
			inHosts, inHost, hostIndent = trimmed == "hosts:", false, -1
		case inHosts && (hostIndent < 0 || indent <= hostIndent):
			hostIndent = indent
			key, _, _ := strings.Cut(trimmed, ":")
			inHost = strings.EqualFold(yamlScalar(key), host)
			h.known = h.known || inHost
		case inHost:
			key, value, _ := strings.Cut(trimmed, ":")
			switch strings.TrimSpace(key) {
			case "token":
				h.token = yamlScalar(value)
			case "is_oauth2":
				h.oauth = yamlScalar(value) == "true"
			}
		}
	}
	return h
}

func yamlScalar(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimSpace(strings.TrimPrefix(v, "!!null"))
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		v = v[1 : len(v)-1]
	}
	return v
}

func (c *Client) StartDeviceFlow(context.Context) (forge.DeviceCode, error) {
	return forge.DeviceCode{}, fmt.Errorf("signing in to GitLab from bento goes through glab or a token: run glab auth login, or paste a token in Settings › GitLab: %w", forge.ErrUnsupported)
}

func (c *Client) PollDeviceFlow(_ context.Context, dc forge.DeviceCode) (string, int, error) {
	return "", dc.Interval, fmt.Errorf("signing in to GitLab from bento goes through glab or a token: %w", forge.ErrUnsupported)
}
