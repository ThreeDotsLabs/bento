package selfupdate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/changelog"
	"github.com/ThreeDotsLabs/bento/internal/files"
	gitport "github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/procargs"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Status struct {
	Available  bool
	Busy       bool
	Stage      string
	Since      time.Time
	Error      string
	Output     string
	Why        Why
	Ready      bool
	Build      bool
	Cancelling bool
	Latest     string
	Commits    int
	Pending    changelog.Release
	Recovered  Note
	UpToDateAt time.Time
}

type Note struct {
	Title, Body string
}

type Failed struct {
	Sentence, Program, Output string
	Err                       error
}

func (e *Failed) Error() string {
	if why := said.Why(e.Output); why != "" {
		return e.Sentence + " " + e.Program + " said: " + why
	}
	w := said.Of(e.Err)
	if rest, ok := strings.CutPrefix(w, "it "); ok {
		return e.Sentence + " " + e.Program + " " + rest + " and said nothing."
	}
	return e.Sentence + " " + e.Program + " said nothing (" + w + ")."
}

func (e *Failed) Unwrap() error { return e.Err }

const maxOutput = 16 << 10

func kept(out string) string {
	if over := len(out) - maxOutput; over > 0 {
		return out[over:]
	}
	return out
}

func outputOf(err error) string {
	var f *Failed
	if errors.As(err, &f) {
		return f.Output
	}
	return ""
}

var compilerLine = regexp.MustCompile(`^\S+\.go:\d+(:\d+)?: `)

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
	u.status.clearFailure()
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
	var commits int
	var pending changelog.Release
	if err == nil && available {
		commits, pending = u.pending(c)
	}
	u.set(func(s *Status) {
		if err == nil {
			s.Available = available || u.unbuilt
			s.Commits, s.Pending = commits, pending
		}
	})
}

func (u *Updater) pending(ctx context.Context) (int, changelog.Release) {
	out, err := u.git(ctx, "log", "--format=%B%x00", "HEAD..refs/bento-update/main")
	if err != nil {
		return 0, changelog.Release{}
	}
	var messages []string
	for _, m := range strings.Split(out, "\x00") {
		if m = strings.TrimSpace(m); m != "" {
			messages = append(messages, m)
		}
	}
	return len(messages), changelog.Pending(messages)
}

func (u *Updater) Run(ctx context.Context) {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	if n := u.Recover(ctx); n != (Note{}) {
		u.set(func(s *Status) { s.Recovered = n })
	}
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
					s.failed(err)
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
	out, errOut, err := gitcmd.Spawn(u.fsys, u.Dir, args...).OutputContext(ctx)
	if err != nil {
		return "", &Failed{Sentence: "The app update's git " + subcommand(args) + " didn't work.", Program: "git", Output: kept(string(out) + string(errOut)), Err: err}
	}
	return strings.TrimSpace(string(out)), nil
}

func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-c":
			i++
		case !strings.HasPrefix(args[i], "-"):
			return args[i]
		}
	}
	return "git"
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
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	if u.stopped() {
		return errCancelled
	}
	if err = u.validate(ctx, pull); err != nil {
		return err
	}
	release, e := u.lock(ctx)
	if e != nil {
		return e
	}
	defer release()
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
	cmd.Env = append(u.fsys.Environ(), "ADHOC=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	output, err := cmd.CombinedOutput()
	if err != nil {
		if u.stopped() {
			return errCancelled
		}
		f := &Failed{Sentence: "The app update didn't build.", Program: "make", Output: kept(string(output)), Err: err}
		if compilerLine.MatchString(said.Why(f.Output)) {
			f.Program = "go"
		}
		return f
	}
	u.mu.Lock()
	u.unbuilt = false
	u.mu.Unlock()
	return nil
}

const runTimeout = 30 * time.Minute

const staleLockAge = runTimeout + 5*time.Minute

func (u *Updater) lockPath(ctx context.Context) (string, error) {
	p, err := u.git(ctx, "rev-parse", "--git-path", "bento-update.lock")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(u.Dir, p)
	}
	return p, nil
}

func lockName() string {
	pid := os.Getpid()
	stamp, _ := procargs.Stamp(pid)
	return strconv.Itoa(pid) + " " + strconv.FormatInt(stamp, 10) + "\n"
}

func (u *Updater) lock(ctx context.Context) (func(), error) {
	p, err := u.lockPath(ctx)
	if err != nil {
		return nil, err
	}
	me := lockName()
	release := func() {
		if b, err := u.fsys.ReadFile(p); err == nil && string(b) == me {
			_ = u.fsys.Remove(p)
		}
	}
	for try := 0; try < 3; try++ {
		err := u.createLock(p, me)
		if err == nil {
			return release, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if !u.lockDead(p) {
			return nil, u.lockHeld(p)
		}
		taking := p + ".taking"
		if err := u.createLock(taking, me); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				return nil, err
			}
			if dead, held := u.lockDeadHolding(taking); dead && u.removeStill(taking, held) {
				continue
			}
			return nil, u.lockHeld(taking, p)
		}
		took, err := u.takeOver(p, me)
		_ = u.fsys.Remove(taking)
		if err != nil {
			return nil, err
		}
		if took {
			return release, nil
		}
	}
	return nil, u.lockHeld(p)
}

func (u *Updater) takeOver(p, me string) (bool, error) {
	if _, err := u.fsys.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		err := u.createLock(p, me)
		return err == nil, nil
	}
	if !u.lockDead(p) {
		return false, nil
	}
	tmp := p + ".new"
	if err := u.fsys.WriteFile(tmp, []byte(me), 0o600); err != nil {
		return false, fmt.Errorf("taking over the lock %s of an update that ended: %w", p, err)
	}
	if err := u.fsys.Rename(tmp, p); err != nil {
		_ = u.fsys.Remove(tmp)
		return false, fmt.Errorf("taking over the lock %s of an update that ended: %w", p, err)
	}
	return true, nil
}

func (u *Updater) createLock(p, name string) error {
	f, err := u.fsys.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return err
		}
		return fmt.Errorf("writing the update's lock %s: %w", p, err)
	}
	_, err = f.Write([]byte(name))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = u.fsys.Remove(p)
		return fmt.Errorf("writing the update's lock %s: %w", p, err)
	}
	return nil
}

func (u *Updater) lockHeld(paths ...string) error {
	for wait := 0; wait < 50; wait++ {
		for _, p := range paths {
			b, err := u.fsys.ReadFile(p)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if pid, _, _ := strings.Cut(strings.TrimSpace(string(b)), " "); pid != "" {
				return fmt.Errorf("another update is running (pid %s): %s", pid, p)
			}
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	return fmt.Errorf("another update is running: %s", paths[len(paths)-1])
}

func (u *Updater) lockDead(p string) bool {
	dead, _ := u.lockDeadHolding(p)
	return dead
}

func (u *Updater) lockDeadHolding(p string) (bool, []byte) {
	b, err := u.fsys.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, nil
	}
	return u.deadHolding(p, b), b
}

func (u *Updater) removeStill(p string, held []byte) bool {
	b, err := u.fsys.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil || !bytes.Equal(b, held) {
		return false
	}
	err = u.fsys.Remove(p)
	return err == nil || errors.Is(err, os.ErrNotExist)
}

func (u *Updater) deadHolding(p string, b []byte) bool {
	fields := strings.Fields(string(b))
	var pid int
	if len(fields) > 0 {
		pid, _ = strconv.Atoi(fields[0])
	}
	if pid > 0 && errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return true
	}
	if pid > 0 && len(fields) > 1 {
		stamp, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || stamp == 0 {
			return false
		}
		now, err := procargs.Stamp(pid)
		return err == nil && now != stamp
	}
	fi, err := u.fsys.Lstat(p)
	return err == nil && time.Since(fi.ModTime()) > staleLockAge
}

const stashMark = "bento-update.stash"

func (u *Updater) markPath(ctx context.Context) (string, error) {
	p, err := u.git(ctx, "rev-parse", "--git-path", stashMark)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(u.Dir, p)
	}
	return p, nil
}

func (u *Updater) Recover(ctx context.Context) Note {
	mark, err := u.markPath(ctx)
	if err != nil {
		return Note{}
	}
	b, err := u.fsys.ReadFile(mark)
	if err != nil {
		return Note{}
	}
	lock, err := u.lockPath(ctx)
	if err != nil {
		return Note{}
	}
	if dead, held := u.lockDeadHolding(lock); !dead || !u.removeStill(lock, held) {
		return Note{}
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	stash := strings.TrimSpace(lines[0])
	at := "an earlier start"
	if len(lines) > 1 {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(lines[1])); err == nil {
			at = t.Local().Format("Jan 2, 15:04")
		}
	}
	n := Note{Title: "bento's update on " + at + " left your uncommitted files in a stash"}
	listed, err := u.git(ctx, "stash", "list", "--format=%H %gd")
	if err != nil {
		n.Body = "bento couldn't read the stashes of " + u.Dir + ": " + said.Of(err)
		return n
	}
	ref := ""
	for _, line := range strings.Split(listed, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == stash {
			ref = f[1]
		}
	}
	if ref == "" || u.alreadyIn(ctx, stash) {
		_ = u.fsys.Remove(mark)
		return Note{}
	}
	if clash, err := u.applyStash(ctx, stash); err != nil || len(clash) > 0 {
		n.Body = notPutBack(u.Dir, stash, clash, err)
		return n
	}
	_, _ = u.git(ctx, "stash", "drop", ref)
	_ = u.fsys.Remove(mark)
	n.Body = "They are back in " + u.Dir + " as they were."
	return n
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
		mark, e := u.markPath(ctx)
		if e == nil {
			e = u.fsys.WriteFile(mark, []byte(stash+"\n"+time.Now().UTC().Format(time.RFC3339)+"\n"), 0o600)
		}
		restore = func() error {
			ctx, done := context.WithTimeout(context.Background(), 2*time.Minute)
			defer done()
			u.set(func(s *Status) { s.Stage = "Restoring local changes" })
			if clash, e := u.applyStash(ctx, stash); e != nil || len(clash) > 0 {
				why := notPutBack(u.Dir, stash, clash, e)
				if e != nil {
					return fmt.Errorf("local changes remain in stash %s: %s: %w", stash, why, e)
				}
				return fmt.Errorf("local changes remain in stash %s: %s", stash, why)
			}
			defer u.fsys.Remove(mark)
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
		if e != nil {
			return restore, fmt.Errorf("bento couldn't note where it put your local changes: %w", e)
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
	if _, err = u.git(ctx, "fetch", "--no-tags", "--no-recurse-submodules", "origin", "+refs/heads/main:refs/bento-update/main"); err != nil {
		return restore, err
	}
	if err = u.lookBeforePull(ctx); err != nil {
		return restore, err
	}
	if _, err = u.git(ctx, gitport.UpdateArgs(gitport.MergeFastForward, "refs/bento-update/main", gitport.UpdateOpts{})...); err != nil {
		return restore, err
	}
	return restore, nil
}

func (u *Updater) applyStash(ctx context.Context, stash string) (clash []string, err error) {
	base, err := u.git(ctx, "rev-parse", stash+"^1")
	if err != nil {
		return nil, err
	}
	tracked, err := u.names(ctx, "diff", "--name-only", "--no-renames", "-z", base, stash)
	if err != nil {
		return nil, err
	}
	staged, err := u.names(ctx, "diff", "--name-only", "--no-renames", "-z", base, stash+"^2")
	if err != nil {
		return nil, err
	}
	var untracked []string
	if _, err := u.git(ctx, "rev-parse", "-q", "--verify", stash+"^3"); err == nil {
		if untracked, err = u.names(ctx, "ls-tree", "-r", "-z", "--name-only", stash+"^3"); err != nil {
			return nil, err
		}
	}
	touched := map[string]bool{}
	for _, f := range append(append(slices.Clone(tracked), staged...), untracked...) {
		touched[f] = true
	}
	st, err := u.names(ctx, "status", "--porcelain", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, e := range st {
		if len(e) > 3 && touched[e[3:]] {
			in[e[3:]] = true
		}
	}
	for _, f := range untracked {
		if _, err := u.fsys.Lstat(filepath.Join(u.Dir, filepath.FromSlash(f))); err == nil {
			in[f] = true
		}
	}
	head, err := u.git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	if head != base {
		for _, f := range u.mergeClash(ctx, base, head, stash, tracked, staged) {
			in[f] = true
		}
	}
	if len(in) > 0 {
		return slices.Sorted(maps.Keys(in)), nil
	}
	_, err = u.git(ctx, "stash", "apply", "--index", stash)
	return nil, err
}

func (u *Updater) mergeClash(ctx context.Context, base, head, stash string, tracked, staged []string) []string {
	var clash []string
	for _, side := range []string{stash, stash + "^2"} {
		out, _, err := gitcmd.Spawn(u.fsys, u.Dir, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", head, side).OutputContext(ctx)
		switch code, exited := spawn.ExitCodeOf(err); {
		case err == nil:
		case exited && code == 1:
			names := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
			if len(names) > 1 {
				clash = append(clash, names[1:]...)
			}
		default:
			moved, err := u.names(ctx, "diff", "--name-only", "--no-renames", "-z", base, head)
			if err != nil {
				return append(slices.Clone(tracked), staged...)
			}
			for _, f := range append(slices.Clone(tracked), staged...) {
				if slices.Contains(moved, f) {
					clash = append(clash, f)
				}
			}
			return clash
		}
	}
	slices.Sort(clash)
	return slices.Compact(clash)
}

func (u *Updater) alreadyIn(ctx context.Context, stash string) bool {
	patch, _, err := gitcmd.Spawn(u.fsys, u.Dir, "diff", "--binary", "--no-ext-diff", "--no-textconv", stash+"^1", stash).OutputContext(ctx)
	if err != nil {
		return false
	}
	if len(patch) > 0 {
		check := gitcmd.Spawn(u.fsys, u.Dir, "apply", "--check", "--reverse")
		check.Stdin = strings.NewReader(string(patch))
		if _, _, err := check.OutputContext(ctx); err != nil {
			return false
		}
	}
	if _, err := u.git(ctx, "rev-parse", "-q", "--verify", stash+"^3"); err != nil {
		return true
	}
	untracked, err := u.names(ctx, "ls-tree", "-r", "-z", "--name-only", stash+"^3")
	if err != nil {
		return false
	}
	for _, f := range untracked {
		want, _, err := gitcmd.Spawn(u.fsys, u.Dir, "cat-file", "blob", stash+"^3:"+f).OutputContext(ctx)
		if err != nil {
			return false
		}
		got, err := u.fsys.ReadFile(filepath.Join(u.Dir, filepath.FromSlash(f)))
		if err != nil || string(got) != string(want) {
			return false
		}
	}
	return true
}

func (u *Updater) names(ctx context.Context, args ...string) ([]string, error) {
	out, errOut, err := gitcmd.Spawn(u.fsys, u.Dir, args...).OutputContext(ctx)
	if err != nil {
		return nil, &Failed{Sentence: "The app update's git " + subcommand(args) + " didn't work.", Program: "git", Output: kept(string(out) + string(errOut)), Err: err}
	}
	var names []string
	for _, n := range strings.Split(string(out), "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

func notPutBack(dir, stash string, clash []string, err error) string {
	why := "git couldn't put them back: " + said.Of(err)
	if len(clash) > 0 {
		what := strings.Join(clash, ", ")
		if len(clash) > 3 {
			what = strings.Join(clash[:3], ", ") + fmt.Sprintf(" and %d more", len(clash)-3)
		}
		why = what + " changed there since, and putting them back would leave conflicts"
	}
	return "bento didn't put them back in " + dir + ": " + why + ". They stay in a stash (" + stash + "); bento tries again at the next start, or run git stash apply --index " + stash + " there once that is out of the way."
}

func (u *Updater) lookBeforePull(ctx context.Context) error {
	r, err := gitport.OpenReal(u.fsys, u.Dir)
	if err != nil {
		return err
	}
	h, err := r.Head(ctx)
	if err != nil {
		return err
	}
	main, err := u.git(ctx, "rev-parse", "--verify", "refs/bento-update/main^{commit}")
	if err != nil {
		return err
	}
	files, err := r.InTheWay(ctx, h.Oid, gitport.Oid(main), gitport.MergeFastForward)
	if err != nil || len(files) == 0 {
		return err
	}
	way := gitport.WayPaths(files)
	is := "is"
	if len(way) > 1 {
		is = "are"
	}
	return fmt.Errorf("%s in %s %s ignored by git and main has a file there now: move it away, then update", strings.Join(way, ", "), u.Dir, is)
}
