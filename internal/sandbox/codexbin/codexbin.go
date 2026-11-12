package codexbin

import (
	"archive/tar"
	"compress/gzip"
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
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const DefaultBase = "https://api.github.com/repos/openai/codex/releases/tags"

type Store struct {
	Dir, Base string
	Client    *http.Client
	Files     files.FS
}

var versionRE = regexp.MustCompile(`\d+\.\d+\.\d+(?:-[A-Za-z0-9.-]+)?`)

func ParseVersion(out string) string { return versionRE.FindString(out) }

func Platform(arch string) (string, error) {
	switch arch {
	case "arm64", "aarch64":
		return "aarch64-unknown-linux-musl", nil
	case "amd64", "x86_64", "x64":
		return "x86_64-unknown-linux-musl", nil
	default:
		return "", fmt.Errorf("Codex has no supported Linux build for %q", arch)
	}
}

func (s Store) Ensure(ctx context.Context, version, platform string, progress func(done, total int64)) (string, error) {
	dir, err := s.ensureExecutable(ctx, version, platform, "codex", progress)
	if err != nil {
		return "", err
	}
	if _, err := s.ensureExecutable(ctx, version, platform, "codex-code-mode-host", progress); err != nil {
		return "", err
	}
	return dir, nil
}

func (s Store) ensureExecutable(ctx context.Context, version, platform, executable string, progress func(done, total int64)) (string, error) {
	if version == "" || ParseVersion(version) != version || strings.ContainsAny(platform, "/\\") {
		return "", errors.New("the Codex release version or platform is invalid")
	}
	path := filepath.Join(s.Dir, version, platform, executable)
	if st, err := s.Files.Stat(path); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
		return filepath.Dir(path), nil
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	base := strings.TrimRight(s.Base, "/")
	if base == "" {
		base = DefaultBase
	}
	resp, err := get(ctx, client, base+"/rust-v"+version)
	if err != nil {
		return "", fmt.Errorf("reading Codex %s's release: %w", version, err)
	}
	var release struct {
		Assets []struct {
			Name, Digest string
			URL          string `json:"browser_download_url"`
			Size         int64
		}
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&release)
	resp.Body.Close()
	if err != nil {
		return "", fmt.Errorf("reading Codex release: %w", err)
	}
	name := executable + "-" + platform + ".tar.gz"
	url, sum := "", ""
	found := false
	var size int64
	for _, a := range release.Assets {
		if a.Name == name {
			found = true
			url, sum, size = a.URL, strings.TrimPrefix(a.Digest, "sha256:"), a.Size
		}
	}
	if !found && executable != "codex" {
		return filepath.Dir(path), nil
	}
	decoded, err := hex.DecodeString(sum)
	if url == "" || err != nil || len(decoded) != sha256.Size {
		return "", fmt.Errorf("Codex %s has no checksummed %s release asset", version, platform)
	}
	if err := s.Files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	archive, err := s.Files.CreateTemp(filepath.Dir(path), "download-*.tar.gz")
	if err != nil {
		return "", err
	}
	defer s.Files.Remove(archive.Name())
	defer archive.Close()
	resp, err = get(ctx, client, url)
	if err != nil {
		return "", fmt.Errorf("downloading Codex: %w", err)
	}
	defer resp.Body.Close()
	h := sha256.New()
	var done int64
	buf := make([]byte, 1<<20)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > 512<<20 {
				return "", errors.New("Codex release archive exceeds 512 MB")
			}
			if _, err := archive.Write(buf[:n]); err != nil {
				return "", err
			}
			h.Write(buf[:n])
			if progress != nil {
				progress(done, size)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return "", errors.New("Codex release does not match its checksum; not used")
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return "", errors.New("Codex release archive has no executable")
		}
		if err != nil {
			return "", err
		}
		if header.Typeflag != tar.TypeReg || (filepath.Base(header.Name) != executable && filepath.Base(header.Name) != executable+"-"+platform) {
			continue
		}
		if header.Size <= 0 || header.Size > 512<<20 {
			return "", errors.New("Codex executable has an invalid size")
		}
		binary, err := s.Files.CreateTemp(filepath.Dir(path), executable+"-*.part")
		if err != nil {
			return "", err
		}
		defer s.Files.Remove(binary.Name())
		_, copyErr := io.CopyN(binary, tr, header.Size)
		closeErr := binary.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if err := s.Files.Chmod(binary.Name(), 0o755); err != nil {
			return "", err
		}
		if err := s.Files.Rename(binary.Name(), path); err != nil {
			return "", err
		}
		return filepath.Dir(path), nil
	}
}

func get(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "bento")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s", resp.Status)
	}
	return resp, nil
}
