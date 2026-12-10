package agent

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	RemEnvToolsPath = "/mcp"
	RemEnvProxyPath = "/mcp-proxy/"
)

const MaxRemEnvToolBody = 4 << 20

const maxServerName = 128

func (r *Receiver) RemEnvToolsOf(paneID core.ID) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		t, _ := r.TokensOf(paneID)
		r.RemEnvTools(t).ServeHTTP(w, req)
	})
}

func (r *Receiver) RemEnvTools(t Tokens) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet, http.MethodPost, http.MethodDelete:
		default:
			http.Error(w, "bento's tools take GET, POST and DELETE", http.StatusMethodNotAllowed)
			return
		}
		var to, agentPath string
		switch p := req.URL.Path; {
		case strings.HasPrefix(p, "/.well-known/") && strings.Count(p, "/") == 4 && strings.Contains(p, RemEnvProxyPath):
			kind, name, _ := strings.Cut(strings.TrimPrefix(p, "/.well-known/"), RemEnvProxyPath)
			if !proxyName(name) || strings.ContainsAny(kind, "/\\.") {
				http.Error(w, "no such server", http.StatusNotFound)
				return
			}
			to, agentPath = "/.well-known/"+kind+"/hook/"+t.Hook+MCPProxyPath+name, RemEnvProxyPath+name
		case p == RemEnvToolsPath:
			if t.Tools == "" {
				http.Error(w, "bento gives this agent no tools", http.StatusNotFound)
				return
			}
			to = "/mcp/" + t.Tools
		case strings.HasPrefix(p, RemEnvProxyPath):
			name, sub, _ := strings.Cut(strings.TrimPrefix(p, RemEnvProxyPath), "/")
			if !proxyName(name) || strings.Contains(sub, "..") {
				http.Error(w, "no such server", http.StatusNotFound)
				return
			}
			to, agentPath = "/hook/"+t.Hook+MCPProxyPath+name, RemEnvProxyPath+name
			if sub != "" {
				to += "/" + sub
			}
		default:
			http.Error(w, "bento serves an agent in a remote environment its tools and its MCP servers only", http.StatusNotFound)
			return
		}
		if t.Hook == "" {
			http.NotFound(w, req)
			return
		}
		if req.ContentLength > MaxRemEnvToolBody {
			http.Error(w, "the request is over bento's 4 MiB for a tool call", http.StatusRequestEntityTooLarge)
			return
		}
		body, err := io.ReadAll(io.LimitReader(req.Body, MaxRemEnvToolBody+1))
		if err != nil {
			http.Error(w, "reading the request: "+err.Error(), http.StatusBadRequest)
			return
		}
		if len(body) > MaxRemEnvToolBody {
			http.Error(w, "the request is over bento's 4 MiB for a tool call", http.StatusRequestEntityTooLarge)
			return
		}
		in := req.Clone(context.WithValue(req.Context(), agentPathKey{}, agentPath))
		in.URL.Path, in.URL.RawPath, in.RequestURI = to, "", ""
		in.Body, in.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		r.serve(w, in)
	})
}

func proxyName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= maxServerName && !strings.ContainsAny(name, "/\\\x00")
}
