package claudebin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
)

const DefaultBase = "https://downloads.claude.ai/claude-code-releases"

type Store struct {
	Dir    string
	Base   string
	Client *http.Client
	Files  files.FS
}

var versionRe = regexp.MustCompile(`\d+\.\d+\.\d+`)

func ParseVersion(out string) string { return versionRe.FindString(out) }

func Platform(arch string, musl bool) string {
	p := "linux-x64"
	switch arch {
	case "arm64", "aarch64":
		p = "linux-arm64"
	}
	if musl {
		p += "-musl"
	}
	return p
}

func (s Store) Path(version, platform string) string {
	return filepath.Join(s.Dir, version, platform, "claude")
}

func (s Store) Ensure(ctx context.Context, version, platform string, progress func(done, total int64)) (string, error) {
	if version == "" {
		return "", errors.New(oswords.Say("The Claude Code version on this Mac is unknown."))
	}
	path := s.Path(version, platform)
	if st, err := s.Files.Stat(path); err == nil && st.Mode()&0o100 != 0 {
		return filepath.Dir(path), nil
	}
	base := s.Base
	if base == "" {
		base = DefaultBase
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	sum, size, err := s.checksum(ctx, client, base, version, platform)
	if err != nil {
		return "", err
	}
	if err := s.Files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", notKept(version, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+version+"/"+platform+"/claude", nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("Claude Code %s for Linux didn't download. %w", version, release.Unreached{Host: req.URL.Hostname(), Err: err})
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Claude Code %s for Linux (%s) didn't download. %w", version, platform, release.Read(resp))
	}
	tmp, err := s.Files.CreateTemp(filepath.Dir(path), "claude-*.part")
	if err != nil {
		return "", notKept(version, err)
	}
	defer s.Files.Remove(tmp.Name())
	h := sha256.New()
	var done int64
	buf := make([]byte, 1<<20)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := tmp.Write(buf[:n]); err != nil {
				tmp.Close()
				return "", notKept(version, err)
			}
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil {
				progress(done, size)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			tmp.Close()
			return "", release.NotDownloaded("Claude Code "+version+" for Linux", rerr)
		}
	}
	if err := tmp.Close(); err != nil {
		return "", notKept(version, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		return "", fmt.Errorf("Claude Code %s for %s doesn't match its checksum, so bento didn't use it.", version, platform)
	}
	if err := s.Files.Chmod(tmp.Name(), 0o755); err != nil {
		return "", notKept(version, err)
	}
	if err := s.Files.Rename(tmp.Name(), path); err != nil {
		return "", notKept(version, err)
	}
	return filepath.Dir(path), nil
}

func (s Store) checksum(ctx context.Context, client *http.Client, base, version, platform string) (string, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+version+"/manifest.json", nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("bento couldn't read Claude Code %s's manifest. %w", version, release.Unreached{Host: req.URL.Hostname(), Err: err})
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("bento couldn't read Claude Code %s's manifest. %w", version, release.Read(resp))
	}
	var m struct {
		Platforms map[string]struct {
			Checksum string `json:"checksum"`
			Size     int64  `json:"size"`
		} `json:"platforms"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&m); err != nil {
		return "", 0, release.NotRead("Claude Code "+version+"'s manifest", err)
	}
	p, ok := m.Platforms[platform]
	if !ok || len(p.Checksum) != 64 {
		return "", 0, fmt.Errorf("Claude Code %s has no build for %s.", version, platform)
	}
	return p.Checksum, p.Size, nil
}

func notKept(version string, err error) error {
	return release.NotKept("Claude Code "+version+" for Linux", err)
}
