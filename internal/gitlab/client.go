package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type Client struct {
	Host    string
	Token   string
	Base    string
	HTTP    *http.Client
	Machine string
	Renew   func(ctx context.Context) string

	mu sync.Mutex
}

func notSignedIn(rejected bool) error {
	if rejected {
		return &forge.Error{Host: "GitLab", Status: http.StatusUnauthorized, Message: "the token was rejected: sign in again in Settings › GitLab"}
	}
	return &forge.Error{Host: "GitLab", Status: http.StatusUnauthorized, Message: "not signed in"}
}

func (c *Client) token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Token
}

func (c *Client) base() string {
	if c.Base != "" {
		return strings.TrimSuffix(c.Base, "/")
	}
	return "https://" + c.Host
}

func (c *Client) origin() string {
	u, err := url.Parse(c.base())
	if err != nil || u.Host == "" {
		return c.base()
	}
	return u.Scheme + "://" + u.Host
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *Client) authorize(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+c.token())
}

func (c *Client) send(req *http.Request) (int, []byte, error) {
	if c.token() == "" {
		return 0, nil, notSignedIn(false)
	}
	status, raw, hdr, err := c.do(req)
	if status == http.StatusUnauthorized && c.Renew != nil && (req.Body == nil || req.GetBody != nil) {
		old := c.token()
		if tok := c.Renew(req.Context()); tok != "" && tok != old {
			c.mu.Lock()
			c.Token = tok
			c.mu.Unlock()
			again := req.Clone(req.Context())
			if req.GetBody != nil {
				if again.Body, err = req.GetBody(); err != nil {
					return 0, nil, err
				}
			}
			status, raw, hdr, err = c.do(again)
		}
	}
	if err != nil {
		return status, raw, err
	}
	if status == http.StatusUnauthorized {
		return status, raw, notSignedIn(true)
	}
	if status >= 400 {
		return status, raw, (&forge.Error{Host: "GitLab", Status: status, Message: messageOf(raw, status),
			Asked: req.Method + " " + strings.TrimPrefix(req.URL.EscapedPath(), "/api/v4")}).Limited(hdr.Get, time.Now())
	}
	return status, raw, nil
}

func (c *Client) do(req *http.Request) (int, []byte, http.Header, error) {
	c.authorize(req)
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, raw, err := forge.Exchange(c.http(), req, 32<<20)
	if resp == nil {
		return 0, nil, nil, unreached(req.Context(), c.Machine, err, start)
	}
	if err != nil {
		return resp.StatusCode, nil, resp.Header, fmt.Errorf("reading GitLab's answer: %w", err)
	}
	return resp.StatusCode, raw, resp.Header, nil
}

func messageOf(raw []byte, status int) string {
	var e struct {
		Message json.RawMessage `json:"message"`
		Error   string          `json:"error"`
		Desc    string          `json:"error_description"`
	}
	if json.Unmarshal(raw, &e) == nil {
		if m := messageWords(e.Message); m != "" {
			return m
		}
		switch {
		case e.Desc != "":
			return e.Desc
		case e.Error != "":
			return e.Error
		}
	}
	return bodyWords(raw, status)
}

func (c *Client) rest(ctx context.Context, method, path string, body, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base()+"/api/v4"+path, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, raw, err := c.send(req)
	if err != nil {
		return status, err
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return status, fmt.Errorf("GitLab's answer to %s %s: %w", method, path, err)
		}
	}
	return status, nil
}

func (c *Client) restRaw(ctx context.Context, path string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+"/api/v4"+path, nil)
	if err != nil {
		return 0, nil, err
	}
	return c.send(req)
}

func (c *Client) graphQL(ctx context.Context, query string, vars map[string]any, out any) error {
	if strings.HasPrefix(query, "mutation") {
		_, err := c.graphQLOnce(ctx, query, vars, out)
		return err
	}
	for {
		dropped := lacks.at(c.base())
		undefined, err := c.graphQLOnce(ctx, without(query, dropped), vars, out)
		if !canDrop(undefined, dropped) {
			return err
		}
		lacks.add(c.base(), undefined)
	}
}

func (c *Client) graphQLOnce(ctx context.Context, query string, vars map[string]any, out any) (undefined []string, err error) {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/api/graphql", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	_, raw, err := c.send(forge.ReadsOnly(req, query))
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message    string `json:"message"`
			Extensions struct {
				Code  string `json:"code"`
				Type  string `json:"typeName"`
				Field string `json:"fieldName"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("GitLab's GraphQL answer: %w", err)
	}
	hasData := len(envelope.Data) > 0 && string(envelope.Data) != "null"
	if hasData && out != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return nil, fmt.Errorf("GitLab's GraphQL answer: %w", err)
		}
	}
	if len(envelope.Errors) > 0 {
		var said []string
		for _, e := range envelope.Errors {
			if !slices.Contains(said, e.Message) {
				said = append(said, e.Message)
			}
			if e.Extensions.Code == "undefinedField" {
				undefined = append(undefined, e.Extensions.Type+"."+e.Extensions.Field)
			}
		}
		if len(undefined) < len(envelope.Errors) {
			undefined = nil
		}
		return undefined, &forge.Error{Host: "GitLab", Message: strings.Join(said, "; "), Said: true}
	}
	if !hasData {
		return nil, &forge.Error{Host: "GitLab", Message: "GitLab answered without data"}
	}
	return nil, nil
}

func mutationErrors(what string, errs []string) error {
	if len(errs) == 0 {
		return nil
	}
	return &forge.Error{Host: "GitLab", Message: what + ": " + strings.Join(errs, "; ")}
}

func projectPath(fullPath string) string {
	return "/projects/" + url.PathEscape(fullPath)
}

func mrPath(fullPath string, iid int) string {
	return fmt.Sprintf("%s/merge_requests/%d", projectPath(fullPath), iid)
}

func (c *Client) Viewer(ctx context.Context) (string, error) {
	var out struct {
		CurrentUser *struct {
			Username string `json:"username"`
		} `json:"currentUser"`
	}
	if err := c.graphQL(ctx, `query glViewer{currentUser{username}}`, nil, &out); err != nil {
		return "", err
	}
	if out.CurrentUser == nil {
		return "", notSignedIn(true)
	}
	return out.CurrentUser.Username, nil
}
