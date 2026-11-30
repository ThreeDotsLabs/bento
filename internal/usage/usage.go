package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Source interface {
	Fetch(ctx context.Context) (core.UsageSnapshot, error)
}

type AccountSource interface {
	FetchAs(ctx context.Context, creds Credentials) (core.UsageSnapshot, error)
}

var (
	ErrUnauthorized  = errors.New("claude usage: token rejected, run claude to sign in again")
	ErrForbidden     = errors.New("claude usage: the sign-in may not read usage")
	ErrNoCredentials = errors.New("claude usage: no Claude Code login found")
	ErrExpired       = errors.New("claude usage: Claude Code login expired, run claude to refresh it")
)

type RateLimited struct{ RetryAfter time.Time }

func (e *RateLimited) Error() string {
	return "claude usage: endpoint rate limited until " + e.RetryAfter.Format(time.Kitchen)
}

const (
	defaultBaseURL  = "https://api.anthropic.com"
	usagePath       = "/api/oauth/usage"
	betaHeader      = "oauth-2025-04-20"
	fallbackVersion = "2.1.273"
)

type Fetcher struct {
	Client      *http.Client
	BaseURL     string
	Credentials func() (Credentials, error)
	ClaudePath  string
	Version     string
	Now         func() time.Time

	versionOnce sync.Once
	version     string
}

func New(fsys files.FS, claudePath string) *Fetcher {
	return &Fetcher{
		Client:      &http.Client{Timeout: 30 * time.Second},
		BaseURL:     defaultBaseURL,
		Credentials: func() (Credentials, error) { return ReadCredentials(fsys) },
		ClaudePath:  claudePath,
		Now:         time.Now,
	}
}

func (f *Fetcher) Fetch(ctx context.Context) (core.UsageSnapshot, error) {
	creds, err := f.Credentials()
	if err != nil {
		return core.UsageSnapshot{}, err
	}
	return f.FetchAs(ctx, creds)
}

func (f *Fetcher) FetchAs(ctx context.Context, creds Credentials) (core.UsageSnapshot, error) {
	now := f.Now()
	if !creds.ExpiresAt.IsZero() && !now.Before(creds.ExpiresAt) {
		return core.UsageSnapshot{}, ErrExpired
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.BaseURL+usagePath, nil)
	if err != nil {
		return core.UsageSnapshot{}, err
	}
	req.Header.Set("Authorization", "Bearer "+creds.AccessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("anthropic-beta", betaHeader)
	req.Header.Set("User-Agent", "claude-code/"+f.claudeVersion())
	resp, err := f.Client.Do(req)
	if err != nil {
		return core.UsageSnapshot{}, fmt.Errorf("claude usage: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return core.UsageSnapshot{}, fmt.Errorf("claude usage: reading response: %w", err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return core.UsageSnapshot{}, ErrUnauthorized
	case http.StatusTooManyRequests:
		return core.UsageSnapshot{}, &RateLimited{RetryAfter: retryAfter(resp.Header.Get("Retry-After"), now)}
	case http.StatusForbidden:
		return core.UsageSnapshot{}, fmt.Errorf("%w: HTTP 403 %s", ErrForbidden, shortBody(body))
	default:
		return core.UsageSnapshot{}, fmt.Errorf("claude usage: HTTP %d %s", resp.StatusCode, shortBody(body))
	}
	snap, err := Parse(body)
	if err != nil {
		return core.UsageSnapshot{}, err
	}
	snap.At = now
	snap.Plan = creds.Plan()
	return snap, nil
}

func shortBody(body []byte) string {
	msg := strings.TrimSpace(string(body))
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return msg
}

func retryAfter(h string, now time.Time) time.Time {
	h = strings.TrimSpace(h)
	if secs, err := strconv.Atoi(h); err == nil && secs >= 0 {
		return now.Add(time.Duration(secs) * time.Second)
	}
	if t, err := http.ParseTime(h); err == nil {
		return t
	}
	return now.Add(5 * time.Minute)
}

func (f *Fetcher) claudeVersion() string {
	f.versionOnce.Do(func() {
		f.version = fallbackVersion
		if f.Version != "" {
			f.version = f.Version
			return
		}
		path := f.ClaudePath
		if path == "" {
			path = "claude"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, path, "--version").Output()
		if err != nil {
			return
		}
		if v := strings.Fields(string(out)); len(v) > 0 && strings.Count(v[0], ".") >= 1 {
			f.version = v[0]
		}
	})
	return f.version
}

func Parse(body []byte) (core.UsageSnapshot, error) {
	var raw struct {
		Limits []struct {
			Kind     string  `json:"kind"`
			Percent  float64 `json:"percent"`
			ResetsAt string  `json:"resets_at"`
			Scope    *struct {
				Model *struct {
					DisplayName string `json:"display_name"`
				} `json:"model"`
			} `json:"scope"`
		} `json:"limits"`
		FiveHour  *flatWindow `json:"five_hour"`
		SevenDay  *flatWindow `json:"seven_day"`
		Breakdown *struct {
			Rows []struct {
				Key         string  `json:"key"`
				DisplayName string  `json:"display_name"`
				Percent     float64 `json:"percent"`
			} `json:"rows"`
		} `json:"seven_day_breakdown"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return core.UsageSnapshot{}, fmt.Errorf("claude usage: response: %w", err)
	}
	var snap core.UsageSnapshot
	for _, l := range raw.Limits {
		if l.Kind == "" {
			continue
		}
		lim := core.UsageLimit{Kind: l.Kind, Percent: l.Percent, ResetsAt: parseTime(l.ResetsAt)}
		if l.Scope != nil && l.Scope.Model != nil {
			lim.Scope = l.Scope.Model.DisplayName
		}
		snap.Limits = append(snap.Limits, lim)
	}
	if len(snap.Limits) == 0 {
		if raw.FiveHour != nil {
			snap.Limits = append(snap.Limits, core.UsageLimit{Kind: "session", Percent: raw.FiveHour.Utilization, ResetsAt: parseTime(raw.FiveHour.ResetsAt)})
		}
		if raw.SevenDay != nil {
			snap.Limits = append(snap.Limits, core.UsageLimit{Kind: "weekly_all", Percent: raw.SevenDay.Utilization, ResetsAt: parseTime(raw.SevenDay.ResetsAt)})
		}
	}
	if len(snap.Limits) == 0 {
		return core.UsageSnapshot{}, errors.New("claude usage: response carries no limits")
	}
	if raw.Breakdown != nil {
		for _, r := range raw.Breakdown.Rows {
			snap.Breakdown = append(snap.Breakdown, core.UsageRow{Key: r.Key, Name: r.DisplayName, Percent: r.Percent})
		}
	}
	return snap, nil
}

type flatWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    string  `json:"resets_at"`
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
