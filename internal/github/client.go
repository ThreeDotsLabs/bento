package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

var scpLike = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

func ParseRemote(raw string) (forge.Repo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return forge.Repo{}, errors.New("empty remote")
	}
	var host, p string
	switch {
	case strings.Contains(raw, "://"):
		u, err := url.Parse(raw)
		if err != nil {
			return forge.Repo{}, err
		}
		host, p = u.Hostname(), u.Path
	default:
		m := scpLike.FindStringSubmatch(raw)
		if m == nil {
			return forge.Repo{}, fmt.Errorf("not a git remote: %q", raw)
		}
		host, p = m[1], m[2]
	}
	host = strings.ToLower(strings.TrimPrefix(host, "www."))
	p = strings.TrimSuffix(strings.Trim(p, "/"), ".git")
	parts := strings.Split(p, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return forge.Repo{}, fmt.Errorf("remote %q has no owner/repo", raw)
	}
	kind := forge.KindUnknown
	if host == "github.com" {
		kind = forge.KindGitHub
	}
	return forge.Repo{Kind: kind, Host: host, Owner: parts[len(parts)-2], Name: parts[len(parts)-1]}, nil
}

type Client struct {
	Token   string
	API     string
	Web     string
	Uploads string
	HTTP    *http.Client
	Machine string
}

func (c *Client) api() string {
	if c.API != "" {
		return strings.TrimSuffix(c.API, "/")
	}
	return "https://api.github.com"
}

func (c *Client) web() string {
	if c.Web != "" {
		return strings.TrimSuffix(c.Web, "/")
	}
	return "https://github.com"
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *Client) checkRepo(repo forge.Repo) error {
	if repo.Kind != forge.KindUnknown && repo.Kind != forge.KindGitHub {
		return fmt.Errorf("GitHub client refused %s repository %s", repo.Kind, repo.Host)
	}
	if repo.Host != "" && !strings.EqualFold(repo.Host, "github.com") {
		return fmt.Errorf("GitHub client refused repository on %s", repo.Host)
	}
	return nil
}

func (c *Client) GraphQL(ctx context.Context, query string, vars map[string]any, out any) error {
	if c.Token == "" {
		return forge.ErrUnauthorized
	}
	body, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api()+"/graphql", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := c.http().Do(req)
	if err != nil {
		return unreached(ctx, c.Machine, err, start)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return forge.ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return (&forge.Error{Status: resp.StatusCode, Message: restWords(raw, resp.StatusCode)}).Limited(resp.Header.Get, time.Now())
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message    string `json:"message"`
			Type       string `json:"type"`
			Extensions struct {
				SAML bool `json:"saml_failure"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("GitHub: %w", err)
	}
	if len(envelope.Errors) > 0 {
		e := &forge.Error{Message: envelope.Errors[0].Message, Said: true}
		for _, ge := range envelope.Errors {
			if ge.Extensions.SAML {
				e.SAML = true
			}
		}
		if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
			return e
		}
		if out != nil {
			_ = json.Unmarshal(envelope.Data, out)
		}
		return e
	}
	if out != nil {
		return json.Unmarshal(envelope.Data, out)
	}
	return nil
}

func (c *Client) REST(ctx context.Context, method, path string, body any, out any) (int, error) {
	if c.Token == "" {
		return 0, forge.ErrUnauthorized
	}
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.api()+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	start := time.Now()
	resp, err := c.http().Do(req)
	if err != nil {
		return 0, unreached(ctx, c.Machine, err, start)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return resp.StatusCode, forge.ErrUnauthorized
	}
	if sso := resp.Header.Get("X-GitHub-SSO"); strings.HasPrefix(sso, "required") {
		e := &forge.Error{Status: resp.StatusCode, SAML: true}
		if _, u, ok := strings.Cut(sso, "url="); ok {
			e.SSOURL = strings.TrimSpace(u)
		}
		return resp.StatusCode, e
	}
	if resp.StatusCode >= 400 {
		return resp.StatusCode, (&forge.Error{Status: resp.StatusCode, Message: restWords(raw, resp.StatusCode), Asked: method + " " + path}).Limited(resp.Header.Get, time.Now())
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("GitHub: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func (c *Client) Viewer(ctx context.Context) (string, error) {
	var out struct {
		Viewer struct {
			Login string `json:"login"`
		} `json:"viewer"`
	}
	if err := c.GraphQL(ctx, `query { viewer { login } }`, nil, &out); err != nil {
		return "", err
	}
	return out.Viewer.Login, nil
}
