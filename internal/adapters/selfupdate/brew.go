package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	BrewCask    = "threedotslabs/tap/bento"
	BrewCaskURL = "https://bento.threedots.tech/brew/bento.rb"
)

const brewCheckEvery = 30 * time.Minute

type Brew struct {
	runner
	Version, Bundle string
	Cask, CaskURL   string
	Fetch           func(ctx context.Context, url string) ([]byte, error)
	Brew            func(ctx context.Context, args ...string) ([]byte, error)

	fsys   files.FS
	latest string
	hold   func() (leave func(failed string))
}

func (b *Brew) HoldQuit(hold func() (leave func(failed string))) {
	b.mu.Lock()
	b.hold = hold
	b.mu.Unlock()
}

func (b *Brew) holdQuit() func(failed string) {
	b.mu.Lock()
	hold := b.hold
	b.mu.Unlock()
	if hold == nil {
		return func(string) {}
	}
	return hold()
}

func NewBrew(fsys files.FS, version, bundle, brewPath string, wake func()) *Brew {
	b := &Brew{
		Version: version, Bundle: bundle,
		Cask: BrewCask, CaskURL: BrewCaskURL,
		Fetch: fetchURL,
		Brew:  runBrew(fsys, brewPath),
		fsys:  fsys,
	}
	b.Wake, b.request = wake, make(chan struct{}, 1)
	b.refresh, b.install = b.checkTap, b.upgrade
	return b
}

func (b *Brew) Check(ctx context.Context) (latest string, newer bool, err error) {
	cask, err := b.Fetch(ctx, b.CaskURL)
	if err != nil {
		return "", false, err
	}
	latest, err = caskVersion(cask)
	if err != nil {
		return "", false, err
	}
	return latest, newerVersion(latest, b.Version), nil
}

func (b *Brew) checkTap(ctx context.Context) error {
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

func (b *Brew) upgrade(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if b.stopped() {
		return errCancelled
	}
	b.set(func(s *Status) { s.Stage = "Updating Homebrew" })
	update, stop := context.WithCancel(ctx)
	b.stoppable(stop)
	out, err := b.Brew(update, "update")
	b.stoppable(nil)
	stop()
	if b.stopped() {
		return errCancelled
	}
	var updateErr error
	if err != nil {
		updateErr = failedBecause(WhyHomebrew, &Failed{Sentence: "Homebrew installed nothing new, because it couldn't update its list of releases.", Program: "brew", Output: kept(string(out)), Err: err})
	}
	b.set(func(s *Status) { s.Stage = "Installing" })
	leave, left := b.holdQuit(), false
	defer func() {
		if !left {
			leave("bento stopped on an error of its own")
		}
	}()
	verb := "upgrade"
	if b.Force {
		verb = "reinstall"
	}
	out, err = b.Brew(ctx, verb, "--cask", b.Cask)
	left = true
	if err != nil {
		f := &Failed{Sentence: "Homebrew didn't install the new bento.", Program: "brew", Output: kept(string(out)), Err: err}
		leave(f.Sentence)
		return failedBecause(WhyHomebrew, f)
	}
	leave("")
	installed, err := b.installedVersion()
	if err != nil {
		return err
	}
	if !newerVersion(installed, b.Version) && !b.Force {
		b.mu.Lock()
		latest := b.latest
		b.mu.Unlock()
		if updateErr != nil {
			return updateErr
		}
		return failedBecause(WhyNothingNewer, fmt.Errorf("Homebrew installed nothing new: %s has bento %s, the tap offers %s.", b.Bundle, installed, latest))
	}
	return nil
}

var plistVersion = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]+)</string>`)

func (b *Brew) installedVersion() (string, error) {
	data, err := b.fsys.ReadFile(filepath.Join(b.Bundle, "Contents", "Info.plist"))
	if err != nil {
		return "", fmt.Errorf("reading the installed app's version: %w", err)
	}
	m := plistVersion.FindSubmatch(data)
	if m == nil {
		return "", fmt.Errorf("no CFBundleShortVersionString in %s", filepath.Join(b.Bundle, "Contents", "Info.plist"))
	}
	return strings.TrimSpace(string(m[1])), nil
}

var caskVersionLine = regexp.MustCompile(`(?m)^\s*version\s+"([^"]+)"`)

func caskVersion(cask []byte) (string, error) {
	m := caskVersionLine.FindSubmatch(cask)
	if m == nil {
		return "", errors.New("no version line in the cask")
	}
	return string(m[1]), nil
}

func newerVersion(a, b string) bool {
	an, apre, aok := parseVersion(a)
	bn, bpre, bok := parseVersion(b)
	if !aok || !bok {
		return a != b
	}
	for i := 0; i < max(len(an), len(bn)); i++ {
		var x, y int
		if i < len(an) {
			x = an[i]
		}
		if i < len(bn) {
			y = bn[i]
		}
		if x != y {
			return x > y
		}
	}
	if apre == bpre {
		return false
	}
	if apre == "" || bpre == "" {
		return apre == ""
	}
	return apre > bpre
}

func parseVersion(v string) (nums []int, pre string, ok bool) {
	v = strings.TrimPrefix(v, "v")
	v, _, _ = strings.Cut(v, "+")
	v, pre, _ = strings.Cut(v, "-")
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, "", false
		}
		nums = append(nums, n)
	}
	return nums, pre, true
}

func fetchURL(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func runBrew(fsys files.FS, path string) func(ctx context.Context, args ...string) ([]byte, error) {
	return func(ctx context.Context, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Env = append(fsys.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ENV_HINTS=1", "NONINTERACTIVE=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = 5 * time.Second
		return cmd.CombinedOutput()
	}
}
