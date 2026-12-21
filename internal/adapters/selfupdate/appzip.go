package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const ReleaseTeamID = "73R7RBM63J"

const appZipTempPrefix = ".bento-update-"

type AppZip struct {
	runner
	Version, Bundle string
	CaskURL         string
	Fetch           func(ctx context.Context, url string) ([]byte, error)
	Program         func(ctx context.Context, name string, args ...string) ([]byte, error)

	latest, sum string
	hold        func() (leave func(failed string))
}

func NewAppZip(version, bundle string, wake func()) *AppZip {
	a := &AppZip{
		Version: version, Bundle: bundle, CaskURL: BrewCaskURL,
		Fetch: fetchBig,
		Program: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
	a.Wake, a.request = wake, make(chan struct{}, 1)
	a.refresh, a.install = a.check, a.update
	return a
}

func (a *AppZip) HoldQuit(hold func() (leave func(failed string))) {
	a.mu.Lock()
	a.hold = hold
	a.mu.Unlock()
}

func (a *AppZip) holdQuit() func(failed string) {
	a.mu.Lock()
	hold := a.hold
	a.mu.Unlock()
	if hold == nil {
		return func(string) {}
	}
	return hold()
}

var teamLine = regexp.MustCompile(`(?m)^TeamIdentifier=(\S+)\s*$`)

var caskSumLine = regexp.MustCompile(`(?m)^\s*sha256\s+"([0-9a-fA-F]{64})"`)

func (a *AppZip) Check(ctx context.Context) (latest, sum string, newer bool, err error) {
	cask, err := a.Fetch(ctx, a.CaskURL)
	if err != nil {
		return "", "", false, err
	}
	latest, err = caskVersion(cask)
	if err != nil {
		return "", "", false, err
	}
	m := caskSumLine.FindSubmatch(cask)
	if m == nil {
		return "", "", false, errors.New("no sha256 line in the cask")
	}
	return latest, strings.ToLower(string(m[1])), newerVersion(latest, a.Version), nil
}

func (a *AppZip) check(ctx context.Context) error {
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	latest, sum, newer, err := a.Check(c)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	a.latest, a.sum = latest, sum
	a.mu.Unlock()
	a.set(func(s *Status) { s.Available, s.Latest = newer || a.Force, strings.TrimPrefix(latest, "v") })
	return nil
}

func (a *AppZip) update(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	a.mu.Lock()
	version, want := a.latest, a.sum
	a.mu.Unlock()
	if version == "" {
		return failedBecause(WhyNothingNewer, errors.New("no newer release is known to download"))
	}
	if a.stopped() {
		return errCancelled
	}
	parent := filepath.Dir(a.Bundle)
	stale, _ := filepath.Glob(filepath.Join(parent, appZipTempPrefix+"*"))
	for _, p := range stale {
		os.RemoveAll(p)
	}

	a.set(func(s *Status) { s.Stage = "Downloading" })
	dl, stop := context.WithCancel(ctx)
	a.stoppable(stop)
	defer func() { a.stoppable(nil); stop() }()
	name := fmt.Sprintf("Bento-%s-arm64.zip", version)
	zip, err := a.Fetch(dl, releaseFile(version, name))
	if err != nil {
		if a.stopped() {
			return errCancelled
		}
		return failedBecause(WhyDownload, &Failed{Sentence: "bento couldn't download the new version.", Program: "the download", Err: err})
	}
	if a.stopped() {
		return errCancelled
	}
	a.set(func(s *Status) { s.Stage = "Checking" })
	if err := checkSum(zip, want, name); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, appZipTempPrefix+"*")
	if err != nil {
		return failedBecause(WhyReplace, fmt.Errorf("bento couldn't write the new version into %s: %w", parent, err))
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmp)
		}
	}()
	zipPath := filepath.Join(tmp, name)
	if err := os.WriteFile(zipPath, zip, 0o644); err != nil {
		return failedBecause(WhyReplace, fmt.Errorf("bento couldn't write the new version: %w", err))
	}
	unpacked := filepath.Join(tmp, "new")
	if out, err := a.Program(dl, "ditto", "-x", "-k", zipPath, unpacked); err != nil {
		if a.stopped() {
			return errCancelled
		}
		return &Failed{Sentence: "bento couldn't unpack the new version.", Program: "ditto", Output: kept(string(out)), Err: err}
	}
	app := filepath.Join(unpacked, "Bento.app")
	if err := a.checkApp(dl, app); err != nil {
		return err
	}
	if a.stopped() {
		return errCancelled
	}
	err, keep = a.swap(app, filepath.Join(tmp, "old"))
	return err
}

func (a *AppZip) checkApp(ctx context.Context, app string) error {
	bad := func(what, program string, out []byte, err error) error {
		return failedBecause(WhyChecksum, &Failed{Sentence: "The new bento " + what + ", so it was not installed.", Program: program, Output: kept(string(out)), Err: err})
	}
	if out, err := a.Program(ctx, "codesign", "--verify", "--deep", "--strict", app); err != nil {
		return bad("has a broken signature", "codesign", out, err)
	}
	out, err := a.Program(ctx, "codesign", "--display", "--verbose=2", app)
	if err != nil {
		return bad("has no readable signature", "codesign", out, err)
	}
	if m := teamLine.FindSubmatch(out); m == nil || string(m[1]) != ReleaseTeamID {
		return bad("isn't signed by bento's team", "codesign", out, errors.New("another Team ID"))
	}
	if out, err := a.Program(ctx, "spctl", "--assess", "--type", "execute", app); err != nil {
		return bad("isn't accepted by macOS", "spctl", out, err)
	}
	return nil
}

func (a *AppZip) swap(app, aside string) (err error, stuck bool) {
	a.set(func(s *Status) { s.Stage = "Installing" })
	leave, left := a.holdQuit(), false
	defer func() {
		if !left {
			leave("bento stopped on an error of its own")
		}
	}()
	if err := os.Rename(a.Bundle, aside); err != nil {
		left = true
		leave("couldn't replace the app")
		return failedBecause(WhyReplace, fmt.Errorf("bento couldn't replace %s: %w", a.Bundle, err)), false
	}
	if err := os.Rename(app, a.Bundle); err != nil {
		if back := os.Rename(aside, a.Bundle); back != nil {
			err = fmt.Errorf("%w, and the old one is left at %s: %v", err, aside, back)
			stuck = true
		}
		left = true
		leave("couldn't replace the app")
		return failedBecause(WhyReplace, fmt.Errorf("bento couldn't replace %s: %w", a.Bundle, err)), stuck
	}
	left = true
	leave("")
	return nil, false
}
