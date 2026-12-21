package claudebin

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
)

func (s Store) Latest(ctx context.Context, now time.Time) (string, error) {
	base := s.Base
	if base == "" {
		base = DefaultBase
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	valid := func(v string) bool { return v != "" && ParseVersion(v) == v }
	return release.Latest(ctx, s.Files, filepath.Join(s.Dir, "latest"), now, valid, func(ctx context.Context) (string, error) {
		resp, err := release.Get(ctx, client, base+"/stable")
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 64))
		if err != nil {
			return "", release.NotRead("Claude Code's stable version", err)
		}
		return strings.TrimSpace(string(b)), nil
	})
}
