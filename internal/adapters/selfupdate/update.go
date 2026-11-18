package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Status struct {
	Available  bool
	Busy       bool
	Stage      string
	Since      time.Time
	Error      string
	Ready      bool
	Build      bool
	Cancelling bool
}

type Updater struct {
	fsys                files.FS
	Dir, Binary, Bundle string
	Wake                func()
	mu                  sync.Mutex
	status              Status
	request             chan bool
	cancelled           bool
	stop                func()
	unbuilt             bool
}

var errCancelled = errors.New("the update was cancelled")

func New(fsys files.FS, dir, binary, bundle string, wake func()) *Updater {
	return &Updater{fsys: fsys, Dir: dir, Binary: binary, Bundle: bundle, Wake: wake, request: make(chan bool, 1)}
}
func (u *Updater) Snapshot() Status { u.mu.Lock(); defer u.mu.Unlock(); return u.status }
func (u *Updater) set(f func(*Status)) {
	u.mu.Lock()
	f(&u.status)
	u.mu.Unlock()
	if u.Wake != nil {
		u.Wake()
	}
}

func (u *Updater) Start() { u.start(true) }

func (u *Updater) StartBuild() { u.start(false) }

func (u *Updater) start(pull bool) {
	u.mu.Lock()
	if u.status.Busy || u.status.Ready {
		u.mu.Unlock()
		return
	}
	u.status.Busy = true
	u.status.Error = ""
	u.status.Build = !pull
	u.status.Stage = "Preparing"
	u.status.Since = time.Now()
	u.cancelled = false
	u.mu.Unlock()
	u.request <- pull
	if u.Wake != nil {
		u.Wake()
	}
}

func (u *Updater) Cancel() {
	u.mu.Lock()
	if !u.status.Busy || u.cancelled {
		u.mu.Unlock()
		return
	}
	u.cancelled = true
	u.status.Cancelling = true
	stop := u.stop
	u.mu.Unlock()
	if stop != nil {
		stop()
	}
	if u.Wake != nil {
		u.Wake()
	}
}

func (u *Updater) stopped() bool { u.mu.Lock(); defer u.mu.Unlock(); return u.cancelled }

func (u *Updater) building(stop func()) {
	u.mu.Lock()
	u.stop = stop
	cancelled := u.cancelled
	u.mu.Unlock()
	if cancelled && stop != nil {
		stop()
	}
}

func (u *Updater) refresh(ctx context.Context) {
	c, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	available, err := u.Check(c)
	if ctx.Err() != nil {
		return
	}
	u.set(func(s *Status) {
		if err == nil {
			s.Available = available || u.unbuilt
		}
	})
}

func (u *Updater) Run(ctx context.Context) {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	u.refresh(ctx)
	for {
		select {
		case pull := <-u.request:
			err := u.run(pull)
			u.set(func(s *Status) {
				s.Busy, s.Cancelling = false, false
				s.Stage, s.Since = "", time.Time{}
				switch {
				case err == errCancelled:
					s.Available = s.Available || u.unbuilt
				case err != nil:
					s.Error = err.Error()
				default:
					s.Ready = true
					s.Available = false
				}
			})
		case <-tick.C:
			if !u.Snapshot().Ready {
				u.refresh(ctx)
			}
		case <-ctx.Done():
			select {
			case pull := <-u.request:
				_ = u.run(pull)
			default:
			}
			return
		}
	}
}
func (u *Updater) git(ctx context.Context, args ...string) (string, error) {
	out, err := gitcmd.CommandContext(u.fsys, ctx, u.Dir, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func (u *Updater) validate(ctx context.Context, pull bool) error {
	data, err := u.fsys.ReadFile(filepath.Join(u.Dir, "go.mod"))
	if err != nil || !strings.HasPrefix(string(data), "module github.com/ThreeDotsLabs/bento\n") {
		return fmt.Errorf("application source checkout unavailable: %s", u.Dir)
	}
	if !pull {
		return nil
	}
	branch, err := u.git(ctx, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	if branch != "main" {
		return fmt.Errorf("switch the application source checkout to main before updating (currently %s)", branch)
	}
	return nil
}
func (u *Updater) Check(ctx context.Context) (bool, error) {
	if err := u.validate(ctx, true); err != nil {
		return false, err
	}
	if _, err := u.git(ctx, "fetch", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules", "origin", "+refs/heads/main:refs/bento-update/main"); err != nil {
		return false, err
	}
	count, err := u.git(ctx, "rev-list", "--count", "HEAD..refs/bento-update/main")
	return count != "0" && count != "", err
}

func (u *Updater) Update() error { return u.run(true) }

func (u *Updater) Build() error { return u.run(false) }

func (u *Updater) run(pull bool) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if u.stopped() {
		return errCancelled
	}
	if err = u.validate(ctx, pull); err != nil {
		return err
	}
	lock := gitcmd.CommandContext(u.fsys, ctx, u.Dir, "rev-parse", "--git-path", "bento-update.lock")
	out, e := lock.Output()
	if e != nil {
		return e
	}
	lockPath := strings.TrimSpace(string(out))
	if !filepath.IsAbs(lockPath) {
		lockPath = filepath.Join(u.Dir, lockPath)
	}
	f, e := u.fsys.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("another update may be running (%s): %w", lockPath, e)
	}
	f.Close()
	defer u.fsys.Remove(lockPath)
	if pull {
		restore, e := u.pull(ctx)
		if restore != nil {
			defer func() {
				if e := restore(); e != nil {
					err = errors.Join(err, e)
				}
			}()
		}
		if e != nil {
			return e
		}
		u.mu.Lock()
		u.unbuilt = true
		u.mu.Unlock()
	}
	if u.stopped() {
		return errCancelled
	}
	build, stop := context.WithCancel(ctx)
	defer stop()
	u.building(stop)
	defer u.building(nil)
	u.set(func(s *Status) { s.Stage = "Building" })
	cmd := exec.CommandContext(build, "make", "app", "BIN="+u.Binary, "APP="+u.Bundle)
	cmd.Dir = u.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	output, err := cmd.CombinedOutput()
	if err != nil {
		if u.stopped() {
			return errCancelled
		}
		if len(output) > 16000 {
			output = output[len(output)-16000:]
		}
		return fmt.Errorf("make app: %w\n%s", err, output)
	}
	u.mu.Lock()
	u.unbuilt = false
	u.mu.Unlock()
	return nil
}

func (u *Updater) pull(ctx context.Context) (restore func() error, err error) {
	dirty, err := u.git(ctx, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	if dirty != "" {
		u.set(func(s *Status) { s.Stage = "Saving local changes" })
		previous, _ := u.git(ctx, "rev-parse", "--verify", "refs/stash")
		if _, err = u.git(ctx, "stash", "push", "--include-untracked", "-m", "bento self-update"); err != nil {
			return nil, err
		}
		stash, e := u.git(ctx, "rev-parse", "refs/stash")
		if e != nil {
			return nil, e
		}
		if stash == previous {
			return nil, fmt.Errorf("local changes could not be stashed; check for modified submodules")
		}
		restore = func() error {
			ctx, done := context.WithTimeout(context.Background(), 2*time.Minute)
			defer done()
			u.set(func(s *Status) { s.Stage = "Restoring local changes" })
			if _, e := u.git(ctx, "stash", "apply", "--index", stash); e != nil {
				return fmt.Errorf("local changes remain in stash %s; resolve the restoration manually: %w", stash, e)
			}
			entries, e := u.git(ctx, "stash", "list", "--format=%H %gd")
			if e != nil {
				return e
			}
			for _, line := range strings.Split(entries, "\n") {
				fields := strings.Fields(line)
				if len(fields) == 2 && fields[0] == stash {
					_, e = u.git(ctx, "stash", "drop", fields[1])
					return e
				}
			}
			return nil
		}
	}
	remaining, err := u.git(ctx, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return restore, err
	}
	if remaining != "" {
		return restore, fmt.Errorf("source checkout still has changes after stashing; check modified submodules or concurrent edits")
	}
	if u.stopped() {
		return restore, errCancelled
	}
	u.set(func(s *Status) { s.Stage = "Pulling main" })
	if _, err = u.git(ctx, "pull", "--ff-only", "--no-rebase", "origin", "main"); err != nil {
		return restore, err
	}
	return restore, nil
}
