package agent

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"
)

type OpencodeDraft string

func (d OpencodeDraft) Folders() []string {
	return []string{d.data(), d.configDir(), d.part("state"), d.part("cache")}
}

func (d OpencodeDraft) part(name string) string { return filepath.Join(string(d), name) }
func (d OpencodeDraft) data() string            { return d.part("data") }
func (d OpencodeDraft) configDir() string       { return filepath.Join(d.part("config"), "opencode") }

func (d OpencodeDraft) Env() []string {
	return []string{
		"XDG_DATA_HOME=" + d.data(),
		"XDG_CONFIG_HOME=" + d.part("config"),
		"XDG_STATE_HOME=" + d.part("state"),
		"XDG_CACHE_HOME=" + d.part("cache"),
		"OPENCODE_CONFIG_DIR=" + d.configDir(),
		"OPENCODE_DISABLE_PROJECT_CONFIG=1",
		"OPENCODE_CONFIG_PROJECT_DISABLE=1",
		"OPENCODE_DISABLE_CLAUDE_CODE=1",
		"OPENCODE_DISABLE_AUTOUPDATE=1",
	}
}

func (d OpencodeDraft) Over(env []string) []string {
	out := make([]string, 0, len(env)+len(d.Env()))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "XDG_") || strings.HasPrefix(name, "OPENCODE_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, d.Env()...)
}

func (d OpencodeDraft) shellLine() string {
	line := "unset " + strings.Join(opencodeRestrictedUnset, " ") + "; export"
	for _, kv := range d.Env() {
		k, v, _ := strings.Cut(kv, "=")
		line += " " + k + "=" + shellQuote(v)
	}
	return line + "; "
}

func AccountSignInOf(creds []OpencodeCredential) (OpencodeCredential, bool) {
	for _, c := range creds {
		if _, ok := StandInOf(c); ok && RefreshOf(c) != "" {
			return c, true
		}
	}
	return OpencodeCredential{}, false
}

func RefreshOf(c OpencodeCredential) string {
	var v struct {
		Type    string `json:"type"`
		Refresh string `json:"refresh"`
	}
	if json.Unmarshal(c.Value, &v) != nil || v.Type != "oauth" {
		return ""
	}
	return v.Refresh
}

func RenewedTo(c OpencodeCredential, access, refresh string, expires time.Time) (OpencodeCredential, error) {
	var v map[string]any
	if err := json.Unmarshal(c.Value, &v); err != nil {
		return c, err
	}
	v["access"] = access
	if refresh != "" {
		v["refresh"] = refresh
	}
	v["expires"] = expires.UnixMilli()
	b, err := json.Marshal(v)
	if err != nil {
		return c, err
	}
	c.Value = b
	return c, nil
}
