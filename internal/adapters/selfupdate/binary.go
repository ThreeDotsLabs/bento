package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	DownloadURL      = "https://bento.threedots.tech/dl"
	BinaryNoCheckEnv = "BENTO_NO_UPDATE_CHECK"
	binaryTempPrefix = ".bento-update-"
)

type Binary struct {
	runner
	Version, Target string
	OS, Arch        string
	Asset           func(version string) string
	Unpack          func(asset []byte) ([]byte, error)
	Latest          func(ctx context.Context) (string, error)
	Fetch           func(ctx context.Context, url string) ([]byte, error)
	Verify          func(sums, sig []byte) error

	latest   string
	disabled bool
}

func NewBinary(fsys files.FS, version, target, goos, goarch string, wake func()) *Binary {
	b := &Binary{
		Version: version, Target: target, OS: goos, Arch: goarch,
		Asset:  func(version string) string { return fmt.Sprintf("bento-%s-%s-%s.tar.gz", version, goos, goarch) },
		Unpack: extractBinary,
		Latest: latestRelease,
		Fetch:  fetchBig,
		Verify: ReleaseVerifier,
	}
	b.Wake, b.request = wake, make(chan struct{}, 1)
	b.refresh, b.install = b.check, b.update
	b.disabled = checkDisabled(fsys)
	return b
}

func NewAppImage(fsys files.FS, version, target, goarch string, wake func()) *Binary {
	b := NewBinary(fsys, version, target, "linux", goarch, wake)
	b.Asset = func(string) string { return "bento-linux-" + goarch + ".AppImage" }
	b.Unpack = func(image []byte) ([]byte, error) { return image, nil }
	return b
}

func checkDisabled(fsys files.FS) bool {
	for _, kv := range fsys.Environ() {
		if v, ok := strings.CutPrefix(kv, BinaryNoCheckEnv+"="); ok && v != "" {
			return true
		}
	}
	return false
}

func releaseFile(version, name string) string {
	return DownloadURL + "/v" + version + "/" + name
}

func (b *Binary) Check(ctx context.Context) (latest string, newer bool, err error) {
	latest, err = b.Latest(ctx)
	if err != nil {
		return "", false, err
	}
	return latest, newerVersion(latest, b.Version), nil
}

func (b *Binary) check(ctx context.Context) error {
	if b.disabled {
		return errors.New(BinaryNoCheckEnv + " is set")
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	latest, newer, err := b.Check(c)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	b.latest = latest
	b.mu.Unlock()
	b.set(func(s *Status) { s.Available, s.Latest = newer || b.Force, strings.TrimPrefix(latest, "v") })
	return nil
}

func (b *Binary) update(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	b.mu.Lock()
	version := strings.TrimPrefix(b.latest, "v")
	b.mu.Unlock()
	if version == "" {
		return failedBecause(WhyNothingNewer, errors.New("no newer release is known to download"))
	}
	if b.stopped() {
		return errCancelled
	}
	b.removeStale()

	archive := b.Asset(version)
	sumsName := fmt.Sprintf("bento-%s-checksums.txt", b.OS)

	b.set(func(s *Status) { s.Stage = "Downloading" })
	dl, stop := context.WithCancel(ctx)
	b.stoppable(stop)
	defer func() { b.stoppable(nil); stop() }()
	get := func(name string) ([]byte, error) {
		data, err := b.Fetch(dl, releaseFile(version, name))
		if err != nil {
			if b.stopped() {
				return nil, errCancelled
			}
			return nil, failedBecause(WhyDownload, &Failed{Sentence: "bento couldn't download " + name + ".", Program: "the download", Err: err})
		}
		return data, nil
	}
	sums, err := get(sumsName)
	if err != nil {
		return err
	}
	if b.Verify != nil {
		sig, err := get(sumsName + ".sig")
		if err != nil {
			return err
		}
		if err := b.Verify(sums, sig); err != nil {
			return failedBecause(WhyChecksum, fmt.Errorf("The release's checksums are not signed by bento's key, so nothing was installed: %w", err))
		}
	}
	data, err := get(archive)
	if err != nil {
		return err
	}
	if b.stopped() {
		return errCancelled
	}
	b.set(func(s *Status) { s.Stage = "Checking" })
	want, ok := checksumOf(sums, archive)
	if !ok {
		return failedBecause(WhyChecksum, fmt.Errorf("The release's checksums don't list %s.", archive))
	}
	if err := checkSum(data, want, archive); err != nil {
		return err
	}
	return b.replace(data)
}

func checkSum(data []byte, want, name string) error {
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		return failedBecause(WhyChecksum, fmt.Errorf("%s doesn't match its checksum, so it was not installed.", name))
	}
	return nil
}

func (b *Binary) replace(asset []byte) (err error) {
	bin, err := b.Unpack(asset)
	if err != nil {
		return err
	}
	dir := filepath.Dir(b.Target)
	tmp, err := os.CreateTemp(dir, binaryTempPrefix+"*")
	if err != nil {
		return failedBecause(WhyReplace, fmt.Errorf("bento couldn't write the new version into %s: %w", dir, err))
	}
	renamed := false
	defer func() {
		if !renamed {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	b.set(func(s *Status) { s.Stage = "Installing" })
	if _, err := tmp.Write(bin); err != nil {
		return failedBecause(WhyReplace, fmt.Errorf("bento couldn't write the new version: %w", err))
	}
	if err := tmp.Chmod(0o755); err != nil {
		return failedBecause(WhyReplace, err)
	}
	if err := tmp.Close(); err != nil {
		return failedBecause(WhyReplace, err)
	}
	if b.stopped() {
		return errCancelled
	}
	if err := os.Rename(tmp.Name(), b.Target); err != nil {
		return failedBecause(WhyReplace, fmt.Errorf("bento couldn't replace %s: %w", b.Target, err))
	}
	renamed = true
	return nil
}

func (b *Binary) removeStale() {
	stale, _ := filepath.Glob(filepath.Join(filepath.Dir(b.Target), binaryTempPrefix+"*"))
	for _, p := range stale {
		os.Remove(p)
	}
}

func checksumOf(sums []byte, name string) (string, bool) {
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}

func extractBinary(archive []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("the release archive isn't a gzip file: %w", err)
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New("the release archive holds no bento")
		}
		if err != nil {
			return nil, fmt.Errorf("reading the release archive: %w", err)
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == "bento" {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

func latestRelease(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, DownloadURL+"/latest", nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	return versionOfRedirect(resp.Header.Get("Location"))
}

func versionOfRedirect(location string) (string, error) {
	tag, ok := strings.CutPrefix(path.Base(location), "v")
	if !ok {
		return "", fmt.Errorf("the latest release redirects to %q, not to a tag", location)
	}
	if _, _, ok := parseVersion(tag); !ok {
		return "", fmt.Errorf("the latest release's tag %q is not a version", tag)
	}
	return tag, nil
}
