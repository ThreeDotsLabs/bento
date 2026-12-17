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
	"sync"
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
	Version, Bundle string
	Cask, CaskURL   string
	Wake            func()
	Fetch           func(ctx context.Context, url string) ([]byte, error)
	Brew            func(ctx context.Context, args ...string) ([]byte, error)
	Force           bool

	fsys      files.FS
	mu        sync.Mutex
	status    Status
	latest    string
	request   chan struct{}
	cancelled bool
	stop      func()
	hold      func() (leave func(failed string))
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
	return &Brew{
		Version: version, Bundle: bundle,
		Cask: BrewCask, CaskURL: BrewCaskURL,
		Wake:    wake,
		Fetch:   fetchURL,
		Brew:    runBrew(fsys, brewPath),
		fsys:    fsys,
		request: make(chan struct{}, 1),
	}
}

func (b *Brew) Snapshot() Status { b.mu.Lock(); defer b.mu.Unlock(); return b.status }

func (b *Brew) set(f func(*Status)) {
	b.mu.Lock()
	f(&b.status)
	b.mu.Unlock()
	if b.Wake != nil {
		b.Wake()
	}
}

func (b *Brew) Start() {
	b.mu.Lock()
	if b.status.Busy || b.status.Ready {
		b.mu.Unlock()
		return
	}
	b.status.Busy = true
	b.status.Error, b.status.Output = "", ""
	b.status.Stage = "Preparing"
	b.status.Since = time.Now()
	b.cancelled = false
	b.mu.Unlock()
	b.request <- struct{}{}
	if b.Wake != nil {
		b.Wake()
	}
}

func (b *Brew) StartBuild() { b.Start() }

func (b *Brew) Cancel() {
	b.mu.Lock()
	if !b.status.Busy || b.cancelled {
		b.mu.Unlock()
		return
	}
	b.cancelled = true
	b.status.Cancelling = true
	stop := b.stop
	b.mu.Unlock()
	if stop != nil {
		stop()
	}
	if b.Wake != nil {
		b.Wake()
	}
}

func (b *Brew) stopped() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.cancelled }

func (b *Brew) stoppable(stop func()) {
	b.mu.Lock()
	b.stop = stop
	cancelled := b.cancelled
	b.mu.Unlock()
	if cancelled && stop != nil {
		stop()
	}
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

func (b *Brew) refresh(ctx context.Context) {
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	latest, newer, err := b.Check(c)
	if err != nil || ctx.Err() != nil {
		return
	}
	b.mu.Lock()
	b.latest = latest
	b.mu.Unlock()
	b.set(func(s *Status) { s.Available = newer || b.Force })
}

func (b *Brew) Run(ctx context.Context) {
	tick := time.NewTicker(brewCheckEvery)
	defer tick.Stop()
	b.refresh(ctx)
	for {
		select {
		case <-b.request:
			err := b.upgrade(ctx)
			b.set(func(s *Status) {
				s.Busy, s.Cancelling = false, false
				s.Stage, s.Since = "", time.Time{}
				switch {
				case errors.Is(err, errCancelled):
				case err != nil:
					s.Error, s.Output = err.Error(), outputOf(err)
				default:
					s.Ready = true
					s.Available = false
				}
			})
		case <-tick.C:
			if !b.Snapshot().Ready {
				b.refresh(ctx)
			}
		case <-ctx.Done():
			return
		}
	}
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
	var updateErr *Failed
	if err != nil {
		updateErr = &Failed{Sentence: "Homebrew installed nothing new, because it couldn't update its list of releases.", Program: "brew", Output: kept(string(out)), Err: err}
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
		return f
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
		return fmt.Errorf("Homebrew installed nothing new: %s has bento %s, the tap offers %s.", b.Bundle, installed, latest)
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
