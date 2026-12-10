package opencodebin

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

const DefaultBase = "https://api.github.com/repos/anomalyco/opencode/releases/tags"

const (
	maxArchive = 512 << 20
	maxProgram = 1 << 30
)

type Store struct {
	Dir, Base string
	Client    *http.Client
	Files     files.FS
}

var versionRE = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,6}$`)

func Platform(arch string) (string, error) {
	switch arch {
	case "arm64", "aarch64":
		return "linux-arm64", nil
	case "amd64", "x86_64", "x64":
		return "linux-x64", nil
	}
	return "", fmt.Errorf("OpenCode has no Linux build for %q.", arch)
}

func (s Store) Path(version, platform string) string {
	return filepath.Join(s.Dir, version, platform, "opencode")
}

func (s Store) Ensure(ctx context.Context, version, platform string, progress func(done, total int64)) (string, error) {
	if !versionRE.MatchString(version) || strings.ContainsAny(platform, "/\\") || platform == "" {
		return "", errors.New("The OpenCode version or platform is invalid.")
	}
	path := s.Path(version, platform)
	if st, err := s.Files.Stat(path); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
		return path, nil
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	base := strings.TrimRight(s.Base, "/")
	if base == "" {
		base = DefaultBase
	}
	url, sum, err := s.asset(ctx, client, base+"/v"+version, "opencode-"+platform+".tar.gz")
	var unread unreadList
	if errors.As(err, &unread) {
		return "", release.NotRead("OpenCode "+version+"'s release", unread.err)
	}
	if errors.Is(err, errNoChecksum) {
		return "", release.NoChecksum("OpenCode "+version, platform)
	}
	if err != nil {
		return "", fmt.Errorf("bento couldn't read OpenCode %s's release. %w", version, err)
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
	resp, err := get(ctx, client, url)
	if err != nil {
		return "", fmt.Errorf("%s didn't download. %w", what(version), err)
	}
	defer resp.Body.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(archive, h, progressOf(progress, resp.ContentLength)), io.LimitReader(resp.Body, maxArchive+1))
	if err != nil {
		return "", release.Downloaded(what(version), err)
	}
	if n > maxArchive {
		return "", release.NotDownloaded(what(version), release.ErrTooBig)
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return "", fmt.Errorf("OpenCode %s for Linux doesn't match its checksum, so bento didn't use it.", version)
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return "", notKept(version, err)
	}
	return path, s.unpack(archive, path, version)
}

func (s Store) asset(ctx context.Context, client *http.Client, url, name string) (string, string, error) {
	resp, err := get(ctx, client, url)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var release struct {
		Assets []struct {
			Name, Digest string
			URL          string `json:"browser_download_url"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&release); err != nil {
		return "", "", unreadList{err}
	}
	for _, a := range release.Assets {
		if a.Name != name {
			continue
		}
		sum := strings.TrimPrefix(a.Digest, "sha256:")
		if b, err := hex.DecodeString(sum); err != nil || len(b) != sha256.Size || a.URL == "" {
			break
		}
		return a.URL, sum, nil
	}
	return "", "", errNoChecksum
}

var errNoChecksum = errors.New("the release names no checksum for the archive")

func (s Store) unpack(archive io.Reader, path, version string) error {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return release.NotUnpacked(what(version), err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return release.NotUnpacked(what(version), errors.New("it has no opencode in it"))
		}
		if err != nil {
			return release.NotUnpacked(what(version), err)
		}
		if header.Typeflag != tar.TypeReg || filepath.Base(header.Name) != "opencode" {
			continue
		}
		if header.Size <= 0 || header.Size > maxProgram {
			return release.NotUnpacked(what(version), errors.New("its opencode has a size bento doesn't take"))
		}
		part, err := s.Files.CreateTemp(filepath.Dir(path), "opencode-*.part")
		if err != nil {
			return notKept(version, err)
		}
		defer s.Files.Remove(part.Name())
		_, copyErr := io.CopyN(part, tr, header.Size)
		closeErr := part.Close()
		if copyErr != nil {
			return copied(version, copyErr)
		}
		if closeErr != nil {
			return notKept(version, closeErr)
		}
		if err := s.Files.Chmod(part.Name(), 0o755); err != nil {
			return notKept(version, err)
		}
		return notKept(version, s.Files.Rename(part.Name(), path))
	}
}

func progressOf(progress func(done, total int64), total int64) io.Writer {
	var done int64
	return writerFunc(func(p []byte) (int, error) {
		done += int64(len(p))
		if progress != nil {
			progress(done, total)
		}
		return len(p), nil
	})
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func notKept(version string, err error) error {
	return release.NotKept(what(version), err)
}

func copied(version string, err error) error {
	return release.Unpacked(what(version), err)
}

func what(version string) string { return "OpenCode " + version + " for Linux" }

type unreadList struct{ err error }

func (u unreadList) Error() string { return u.err.Error() }

func (u unreadList) Unwrap() error { return u.err }

func get(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	return release.Get(ctx, client, url)
}
