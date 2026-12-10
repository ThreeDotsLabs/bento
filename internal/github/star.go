package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var ErrNotPublic = errors.New("the repository isn't public")

func (c *Client) Star(ctx context.Context, repo string) error {
	_, err := c.REST(ctx, http.MethodPut, "/user/starred/"+repo, nil, nil)
	return err
}

func (c *Client) Unstar(ctx context.Context, repo string) error {
	_, err := c.REST(ctx, http.MethodDelete, "/user/starred/"+repo, nil, nil)
	return err
}

func (c *Client) StarCount(ctx context.Context, repo string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api()+"/repos/"+repo, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	start := time.Now()
	resp, err := c.http().Do(req)
	if err != nil {
		return 0, unreached(ctx, c.Machine, err, start)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return 0, ErrNotPublic
	case resp.StatusCode != http.StatusOK:
		return 0, fmt.Errorf("GitHub: %s", restWords(raw, resp.StatusCode))
	}
	var out struct {
		Stars int `json:"stargazers_count"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return 0, fmt.Errorf("GitHub: %w", err)
	}
	return out.Stars, nil
}
