package lsp

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

func (c *Client) answer(m *message) {
	id := *m.ID
	switch m.Method {
	case "window/workDoneProgress/create", "client/unregisterCapability",
		"workspace/diagnostic/refresh", "workspace/semanticTokens/refresh",
		"workspace/inlayHint/refresh", "workspace/codeLens/refresh":
		c.reply(id, nil)
	case "window/showMessageRequest":
		c.ask(id, m.Params)
	case "client/registerCapability":
		c.registered(m.Params)
		c.reply(id, nil)
	case "workspace/configuration":
		var p struct {
			Items []struct {
				Section string `json:"section"`
			} `json:"items"`
		}
		_ = json.Unmarshal(m.Params, &p)
		c.mu.Lock()
		settings := c.settings
		c.mu.Unlock()
		out := make([]any, len(p.Items))
		for i, item := range p.Items {
			out[i] = section(settings, item.Section)
		}
		c.reply(id, out)
	case "workspace/workspaceFolders":
		c.mu.Lock()
		folders := append([]WorkspaceFolder{}, c.folders...)
		c.mu.Unlock()
		c.reply(id, folders)
	case "window/showDocument":
		c.reply(id, map[string]bool{"success": false})
	default:
		if c.h.Notify != nil {
			c.h.Notify(m.Method, m.Params)
		}
		c.replyError(id, CodeMethodNotFound, "bento does not handle "+m.Method)
	}
}

func (c *Client) ask(id json.RawMessage, params json.RawMessage) {
	var p struct {
		Type    int    `json:"type"`
		Message string `json:"message"`
		Actions []struct {
			Title string `json:"title"`
		} `json:"actions"`
	}
	_ = json.Unmarshal(params, &p)
	if c.h.Ask == nil {
		c.reply(id, nil)
		return
	}
	titles := make([]string, len(p.Actions))
	for i, a := range p.Actions {
		titles[i] = a.Title
	}
	var once sync.Once
	c.h.Ask(p.Type, p.Message, titles, func(title string) {
		once.Do(func() {
			if title == "" || !slices.Contains(titles, title) {
				c.reply(id, nil)
				return
			}
			c.reply(id, map[string]string{"title": title})
		})
	})
}

func (c *Client) registered(params json.RawMessage) {
	var p struct {
		Registrations []struct {
			Method          string `json:"method"`
			RegisterOptions struct {
				Watchers []struct {
					GlobPattern json.RawMessage `json:"globPattern"`
				} `json:"watchers"`
			} `json:"registerOptions"`
		} `json:"registrations"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	var globs []string
	for _, r := range p.Registrations {
		if r.Method != "workspace/didChangeWatchedFiles" {
			continue
		}
		for _, w := range r.RegisterOptions.Watchers {
			if g := globOf(w.GlobPattern); g != "" {
				globs = append(globs, g)
			}
		}
	}
	if len(globs) > 0 && c.h.RegisterWatchers != nil {
		c.h.RegisterWatchers(globs)
	}
}

func globOf(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var rel struct {
		BaseURI json.RawMessage `json:"baseUri"`
		Pattern string          `json:"pattern"`
	}
	if json.Unmarshal(raw, &rel) != nil || rel.Pattern == "" {
		return ""
	}
	var base string
	if json.Unmarshal(rel.BaseURI, &base) != nil {
		var f WorkspaceFolder
		_ = json.Unmarshal(rel.BaseURI, &f)
		base = f.URI
	}
	dir := Path(base)
	if dir == "" {
		return rel.Pattern
	}
	return strings.TrimSuffix(dir, "/") + "/" + rel.Pattern
}

func (c *Client) notification(m *message) {
	switch m.Method {
	case "textDocument/publishDiagnostics":
		var p struct {
			URI         string       `json:"uri"`
			Version     *int         `json:"version"`
			Diagnostics []Diagnostic `json:"diagnostics"`
		}
		if json.Unmarshal(m.Params, &p) == nil && c.h.Diagnostics != nil {
			c.h.Diagnostics(p.URI, p.Version, p.Diagnostics)
		}
	case "$/progress":
		var p struct {
			Token json.RawMessage `json:"token"`
			Value struct {
				Kind       string `json:"kind"`
				Title      string `json:"title"`
				Message    string `json:"message"`
				Percentage *int   `json:"percentage"`
			} `json:"value"`
		}
		if json.Unmarshal(m.Params, &p) == nil && p.Value.Kind != "" && c.h.Progress != nil {
			c.h.Progress(tokenString(p.Token), p.Value.Kind, p.Value.Title, p.Value.Message, p.Value.Percentage)
		}
	case "window/showMessage", "window/logMessage":
		var p struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		if json.Unmarshal(m.Params, &p) != nil {
			return
		}
		if m.Method == "window/showMessage" && c.h.ShowMessage != nil {
			c.h.ShowMessage(p.Type, p.Message)
		}
		if m.Method == "window/logMessage" && c.h.LogMessage != nil {
			c.h.LogMessage(p.Type, p.Message)
		}
	default:
		if c.h.Notify != nil {
			c.h.Notify(m.Method, m.Params)
		}
	}
}

func tokenString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func section(settings any, name string) any {
	if name == "" {
		return settings
	}
	cur := settings
	for _, key := range strings.Split(name, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return settings
		}
		if cur, ok = m[key]; !ok {
			return settings
		}
	}
	return cur
}
