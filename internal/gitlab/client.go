package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type Client struct {
	Host  string
	Token string
	Base  string
	HTTP  *http.Client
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
	req.Header.Set("Authorization", "Bearer "+c.Token)
}

func (c *Client) send(req *http.Request) (int, []byte, error) {
	if c.Token == "" {
		return 0, nil, forge.ErrUnauthorized
	}
	c.authorize(req)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("reading GitLab's answer: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return resp.StatusCode, raw, forge.ErrUnauthorized
	}
	if resp.StatusCode >= 400 {
		return resp.StatusCode, raw, &forge.Error{Host: "GitLab", Status: resp.StatusCode, Message: messageOf(raw)}
	}
	return resp.StatusCode, raw, nil
}

func messageOf(raw []byte) string {
	var e struct {
		Message json.RawMessage `json:"message"`
		Error   string          `json:"error"`
		Desc    string          `json:"error_description"`
	}
	if json.Unmarshal(raw, &e) == nil {
		var s string
		switch {
		case len(e.Message) > 0 && json.Unmarshal(e.Message, &s) == nil && s != "":
			return s
		case len(e.Message) > 0 && string(e.Message) != "null":
			return string(e.Message)
		case e.Desc != "":
			return e.Desc
		case e.Error != "":
			return e.Error
		}
	}
	return strings.TrimSpace(string(raw))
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
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/api/graphql", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	_, raw, err := c.send(req)
	if err != nil {
		return err
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("GitLab's GraphQL answer: %w", err)
	}
	hasData := len(envelope.Data) > 0 && string(envelope.Data) != "null"
	if hasData && out != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("GitLab's GraphQL answer: %w", err)
		}
	}
	if len(envelope.Errors) > 0 {
		return &forge.Error{Host: "GitLab", Message: envelope.Errors[0].Message}
	}
	if !hasData {
		return &forge.Error{Host: "GitLab", Message: "GitLab answered without data"}
	}
	return nil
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
		return "", forge.ErrUnauthorized
	}
	return out.CurrentUser.Username, nil
}
