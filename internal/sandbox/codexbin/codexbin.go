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
	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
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
		return "", fmt.Errorf("Codex has no supported Linux build for %q.", arch)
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

func (s Store) Held(version, platform string) (string, bool) {
	if version == "" || ParseVersion(version) != version || strings.ContainsAny(platform, "/\\") {
		return "", false
	}
	dir := filepath.Join(s.Dir, version, platform)
	for _, exe := range []string{"codex", "codex-code-mode-host"} {
		st, err := s.Files.Stat(filepath.Join(dir, exe))
		if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
			return "", false
		}
	}
	return dir, true
}

func (s Store) ensureExecutable(ctx context.Context, version, platform, executable string, progress func(done, total int64)) (string, error) {
	if version == "" || ParseVersion(version) != version || strings.ContainsAny(platform, "/\\") {
		return "", errors.New("The Codex release version or platform is invalid.")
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
		return "", fmt.Errorf("bento couldn't read Codex %s's release. %w", version, err)
	}
	var listed struct {
		Assets []struct {
			Name, Digest string
			URL          string `json:"browser_download_url"`
			Size         int64
		}
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&listed)
	resp.Body.Close()
	if err != nil {
		return "", release.NotRead("Codex "+version+"'s release", err)
	}
	name := executable + "-" + platform + ".tar.gz"
	url, sum := "", ""
	found := false
	var size int64
	for _, a := range listed.Assets {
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
		return "", release.NoChecksum("Codex "+version, platform)
	}
	if err := s.Files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", notKept(version, err)
	}
	archive, err := s.Files.CreateTemp(filepath.Dir(path), "download-*.tar.gz")
	if err != nil {
		return "", notKept(version, err)
	}
	defer s.Files.Remove(archive.Name())
	defer archive.Close()
	resp, err = get(ctx, client, url)
	if err != nil {
		return "", fmt.Errorf("%s didn't download. %w", what(version), err)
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
				return "", release.NotDownloaded(what(version), release.ErrTooBig)
			}
			if _, err := archive.Write(buf[:n]); err != nil {
				return "", notKept(version, err)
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
			return "", release.NotDownloaded(what(version), readErr)
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return "", fmt.Errorf("Codex %s for Linux doesn't match its checksum, so bento didn't use it.", version)
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return "", notKept(version, err)
	}
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return "", release.NotUnpacked(what(version), err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return "", release.NotUnpacked(what(version), errors.New("it has no "+executable+" in it"))
		}
		if err != nil {
			return "", release.NotUnpacked(what(version), err)
		}
		if header.Typeflag != tar.TypeReg || (filepath.Base(header.Name) != executable && filepath.Base(header.Name) != executable+"-"+platform) {
			continue
		}
		if header.Size <= 0 || header.Size > 512<<20 {
			return "", release.NotUnpacked(what(version), errors.New("its "+executable+" has a size bento doesn't take"))
		}
		binary, err := s.Files.CreateTemp(filepath.Dir(path), executable+"-*.part")
		if err != nil {
			return "", notKept(version, err)
		}
		defer s.Files.Remove(binary.Name())
		_, copyErr := io.CopyN(binary, tr, header.Size)
		closeErr := binary.Close()
		if copyErr != nil {
			return "", copied(version, copyErr)
		}
		if closeErr != nil {
			return "", notKept(version, closeErr)
		}
		if err := s.Files.Chmod(binary.Name(), 0o755); err != nil {
			return "", notKept(version, err)
		}
		if err := s.Files.Rename(binary.Name(), path); err != nil {
			return "", notKept(version, err)
		}
		return filepath.Dir(path), nil
	}
}

func notKept(version string, err error) error {
	return release.NotKept(what(version), err)
}

func copied(version string, err error) error {
	return release.Unpacked(what(version), err)
}

func what(version string) string { return "Codex " + version + " for Linux" }

func get(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	return release.Get(ctx, client, url)
}
