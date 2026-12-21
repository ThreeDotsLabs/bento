package release

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const LatestFor = 24 * time.Hour

func Latest(ctx context.Context, fsys files.FS, file string, now time.Time, valid func(string) bool, fetch func(context.Context) (string, error)) (string, error) {
	kept, at := readLatest(fsys, file)
	if !valid(kept) {
		kept = ""
	}
	if kept != "" && !at.After(now) && now.Sub(at) < LatestFor {
		return kept, nil
	}
	version, err := fetch(ctx)
	if err == nil && !valid(version) {
		err = fmt.Errorf("its release named %q, which isn't a version", version)
	}
	if err != nil {
		if kept != "" {
			return kept, nil
		}
		return "", err
	}
	if err := fsys.MkdirAll(filepath.Dir(file), 0o755); err == nil {
		_ = fsys.WriteFile(file, []byte(version+"\n"+now.UTC().Format(time.RFC3339)+"\n"), 0o644)
	}
	return version, nil
}

func readLatest(fsys files.FS, file string) (string, time.Time) {
	b, err := fsys.ReadFile(file)
	if err != nil {
		return "", time.Time{}
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 {
		return "", time.Time{}
	}
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(lines[1]))
	if err != nil {
		return "", time.Time{}
	}
	return strings.TrimSpace(lines[0]), at
}

func GitHubLatestTag(ctx context.Context, client *http.Client, tags string) (string, error) {
	url := strings.TrimSuffix(strings.TrimRight(tags, "/"), "/tags") + "/latest"
	resp, err := Get(ctx, client, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var latest struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&latest); err != nil {
		return "", NotRead("the newest release", err)
	}
	return latest.Tag, nil
}
