package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

type Transport string

const (
	HTTP  Transport = "http"
	SSE   Transport = "sse"
	Stdio Transport = "stdio"
)

type Source string

const (
	FromProject Source = "project"
	FromUser    Source = "user"
	FromLocal   Source = "local"
	FromBento   Source = "bento"
	FromSandbox Source = "sandbox"
)

type Server struct {
	Name      string
	Source    Source
	Transport Transport
	URL       string
	Headers   map[string]string
	Command   string
	Args      []string
	Env       map[string]string
	OAuth     *App
}

func (s Server) Remote() bool { return s.Transport == HTTP || s.Transport == SSE }

func (s Server) Hash() string {
	h := sha256.New()
	write := func(parts ...string) {
		for _, p := range parts {
			h.Write([]byte(p))
			h.Write([]byte{0})
		}
	}
	write(string(s.Transport), s.URL, s.Command)
	write(s.Args...)
	write(slices.Sorted(maps.Keys(s.Headers))...)
	write(slices.Sorted(maps.Keys(s.Env))...)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func (s Server) Host() string {
	if !s.Remote() {
		return ""
	}
	u := Shown(s.URL)
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	return u
}

func (s Server) CommandLine() string {
	if s.Remote() {
		return ""
	}
	return strings.TrimSpace(strings.Join(append([]string{s.Command}, s.Args...), " "))
}

func (s Server) Sends() string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(s.Headers)) {
		v := s.Headers[k]
		if !variable.MatchString(v) {
			v = "a value written in its file"
		}
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, " · ")
}

type definition struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	OAuth   *struct {
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
		CallbackPort int    `json:"callbackPort"`
	} `json:"oauth"`
}

func ParseServers(raw json.RawMessage, src Source) []Server {
	var defs map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &defs) != nil {
		return nil
	}
	var out []Server
	for _, name := range slices.Sorted(maps.Keys(defs)) {
		var d definition
		if json.Unmarshal(defs[name], &d) != nil {
			continue
		}
		s := Server{Name: name, Source: src, URL: d.URL, Headers: d.Headers, Command: d.Command, Args: d.Args, Env: d.Env}
		if d.OAuth != nil && strings.TrimSpace(d.OAuth.ClientID) != "" {
			s.OAuth = &App{ClientID: strings.TrimSpace(d.OAuth.ClientID), Secret: d.OAuth.ClientSecret, Port: d.OAuth.CallbackPort, From: AppFromConfig}
			if src == FromSandbox {
				s.OAuth.From = AppFromSandbox
			}
		}
		switch strings.ToLower(d.Type) {
		case "http", "streamable-http", "streamable_http":
			s.Transport = HTTP
		case "sse":
			s.Transport = SSE
		case "stdio":
			s.Transport = Stdio
		case "":
			s.Transport = Stdio
			if d.URL != "" {
				s.Transport = HTTP
			}
		default:
			continue
		}
		out = append(out, s)
	}
	return out
}

func ParseMCPJSON(b []byte) []Server {
	var f struct {
		Servers json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	return ParseServers(f.Servers, FromProject)
}

func Shown(s string) string {
	return variable.ReplaceAllStringFunc(s, func(m string) string {
		if parts := variable.FindStringSubmatch(m); parts[2] != "" {
			return parts[3]
		}
		return m
	})
}
