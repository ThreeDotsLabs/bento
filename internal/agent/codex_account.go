package agent

import (
	"strings"
)

type CodexProvider struct {
	Proxy       bool
	BaseURL     string
	Model       string
	EnvKey      string
	Helper      string
	KeepMinutes int
}

const CodexHeldIdleMs = 12 * 60 * 60 * 1000

const CodexProviderID = "bento"

func (p CodexProvider) Overrides() []string {
	fields := []string{
		"name=" + tomlString("bento account"),
		"base_url=" + tomlString(CodexBaseURL(p.BaseURL)),
		`wire_api="responses"`,
	}
	if p.Proxy {
		fields = append(fields, "supports_websockets=false")
		fields = append(fields, "stream_idle_timeout_ms="+itoa(CodexHeldIdleMs))
	}
	if p.EnvKey != "" {
		fields = append(fields, "env_key="+tomlString(p.EnvKey))
	} else {
		refresh := 0
		if p.KeepMinutes > 0 {
			refresh = p.KeepMinutes * 60 * 1000
		}
		fields = append(fields, "auth={command="+tomlString("sh")+",args=["+tomlString("-c")+","+tomlString(p.Helper)+"],timeout_ms=30000,refresh_interval_ms="+itoa(refresh)+"}")
	}
	out := []string{
		"model_provider=" + tomlString(CodexProviderID),
		"model_providers." + CodexProviderID + "={" + strings.Join(fields, ",") + "}",
	}
	if p.Model != "" {
		out = append(out, "model="+tomlString(p.Model))
	}
	return out
}

func CodexBaseURL(url string) string {
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	if url == "" {
		return "https://api.openai.com/v1"
	}
	if !strings.HasSuffix(url, "/v1") {
		url += "/v1"
	}
	return url
}
