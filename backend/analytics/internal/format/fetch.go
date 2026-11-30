package format

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const DefaultURL = "https://github.com/ThreeDotsLabs/homebrew-tap/releases/download/v{version}/report-format.binpb"

const maxSize = 2 << 20

type HTTPFetcher struct {
	URL    string
	Client *http.Client
}

func (h HTTPFetcher) Fetch(ctx context.Context, version string) ([]byte, error) {
	url := strings.ReplaceAll(h.URL, "{version}", version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: %s answered %s", ErrMissing, url, resp.Status)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s answered %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", url, err)
	}
	if len(b) > maxSize {
		return nil, fmt.Errorf("%w: %s is over %d bytes", ErrMissing, url, maxSize)
	}
	return b, nil
}
