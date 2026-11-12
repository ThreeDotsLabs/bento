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
)

type Repo struct {
	Host  string
	Owner string
	Name  string
}

func (r Repo) String() string { return r.Owner + "/" + r.Name }

func (r Repo) URL() string { return "https://" + r.Host + "/" + r.Owner + "/" + r.Name }

var scpLike = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

func ParseRemote(raw string) (Repo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Repo{}, errors.New("empty remote")
	}
	var host, p string
	switch {
	case strings.Contains(raw, "://"):
		u, err := url.Parse(raw)
		if err != nil {
			return Repo{}, err
		}
		host, p = u.Hostname(), u.Path
	default:
		m := scpLike.FindStringSubmatch(raw)
		if m == nil {
			return Repo{}, fmt.Errorf("not a git remote: %q", raw)
		}
		host, p = m[1], m[2]
	}
	host = strings.ToLower(strings.TrimPrefix(host, "www."))
	p = strings.TrimSuffix(strings.Trim(p, "/"), ".git")
	parts := strings.Split(p, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return Repo{}, fmt.Errorf("remote %q has no owner/repo", raw)
	}
	return Repo{Host: host, Owner: parts[len(parts)-2], Name: parts[len(parts)-1]}, nil
}

type Client struct {
	Token   string
	API     string
	Web     string
	Uploads string
	HTTP    *http.Client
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

type Error struct {
	Status  int
	Message string
	SAML    bool
	SSOURL  string
}

func (e *Error) Error() string {
	if e.SAML {
		return "the organization's single sign-on blocks this token: authorise it on GitHub"
	}
	if e.Status != 0 {
		return fmt.Sprintf("GitHub: %s (HTTP %d)", e.Message, e.Status)
	}
	return "GitHub: " + e.Message
}

var ErrUnauthorized = &Error{Status: 401, Message: "not signed in"}

func (c *Client) GraphQL(ctx context.Context, query string, vars map[string]any, out any) error {
	if c.Token == "" {
		return ErrUnauthorized
	}
	body, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api()+"/graphql", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return &Error{Status: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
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
		e := &Error{Message: envelope.Errors[0].Message}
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
		return 0, ErrUnauthorized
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
	resp, err := c.http().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return resp.StatusCode, ErrUnauthorized
	}
	if sso := resp.Header.Get("X-GitHub-SSO"); strings.HasPrefix(sso, "required") {
		e := &Error{Status: resp.StatusCode, SAML: true}
		if _, u, ok := strings.Cut(sso, "url="); ok {
			e.SSOURL = strings.TrimSpace(u)
		}
		return resp.StatusCode, e
	}
	if resp.StatusCode >= 400 {
		var ge struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &ge)
		if ge.Message == "" {
			ge.Message = strings.TrimSpace(string(raw))
		}
		return resp.StatusCode, &Error{Status: resp.StatusCode, Message: ge.Message}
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
