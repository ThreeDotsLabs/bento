package opencodebin

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
)

func (s Store) Latest(ctx context.Context, now time.Time) (string, error) {
	base := strings.TrimRight(s.Base, "/")
	if base == "" {
		base = DefaultBase
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return release.Latest(ctx, s.Files, filepath.Join(s.Dir, "latest"), now, versionRE.MatchString, func(ctx context.Context) (string, error) {
		tag, err := release.GitHubLatestTag(ctx, client, base)
		return strings.TrimPrefix(tag, "v"), err
	})
}
