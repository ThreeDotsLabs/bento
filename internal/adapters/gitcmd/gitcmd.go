package gitcmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/noio"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Setting struct{ Key, Value string }

var Hardened = []Setting{
	{"core.fsmonitor", "false"},
	{"core.hooksPath", "/dev/null"},
	{"protocol.ext.allow", "never"},
	{"core.checkStat", "minimal"},
	{"core.trustctime", "false"},
	{"log.showSignature", "false"},
	{"diff.ignoreSubmodules", "dirty"},
	{"submodule.recurse", "false"},
}

var user = []Setting{
	{"core.fsmonitor", "false"},
	{"protocol.ext.allow", "never"},
}

func Args(args ...string) []string {
	out := make([]string, 0, 2*len(Hardened)+len(args)+4)
	for _, s := range Hardened {
		out = append(out, "-c", s.Key+"="+s.Value)
	}
	return append(out, after(args, func(cmd string) []string {
		var pins []string
		switch cmd {
		case "diff", "log", "show":
			pins = append(pins, "--no-ext-diff", "--no-textconv")
		}
		return append(pins, submodulePins(cmd)...)
	})...)
}

func submodulePins(cmd string) []string {
	switch cmd {
	case "status", "diff", "diff-index", "diff-files":
		return []string{"--ignore-submodules=dirty"}
	case "fetch", "pull", "push":
		return []string{"--no-recurse-submodules"}
	}
	return nil
}

func after(args []string, pins func(cmd string) []string) []string {
	i := command(args)
	if i < 0 {
		return slices.Clone(args)
	}
	p := pins(args[i])
	out := make([]string, 0, len(args)+len(p))
	out = append(out, args[:i+1]...)
	out = append(out, p...)
	return append(out, args[i+1:]...)
}

func command(args []string) int {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-c" || a == "-C" || a == "--git-dir" || a == "--work-tree" || a == "--namespace" || a == "--config-env" || a == "--attr-source":
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return i
		}
	}
	return -1
}

const PipeWait = 5 * time.Second

type Elsewhere interface {
	Elsewhere(dir string, args, env []string, asked bool) (path string, rargs, renv []string, ok bool)
}

func route(fsys files.FS, cmd *exec.Cmd, asked bool) *exec.Cmd {
	e, ok := fsys.(Elsewhere)
	if !ok {
		return cmd
	}
	p, args, env, ok := e.Elsewhere(cmd.Dir, cmd.Args[1:], cmd.Env, asked)
	if !ok {
		return cmd
	}
	cmd.Path, cmd.Args, cmd.Dir, cmd.Env, cmd.Err = p, append([]string{p}, args...), "/", env, nil
	return cmd
}

type CommitsElsewhere interface {
	CommitsAs(dir string) (name, email string, ok bool)
}

func CommitEnv(fsys files.FS, dir string, env []string) []string {
	e, ok := fsys.(CommitsElsewhere)
	if !ok {
		return env
	}
	name, email, _ := e.CommitsAs(dir)
	return append(slices.Clone(env), IdentityEnv(name, email)...)
}

func IdentityEnv(name, email string) []string {
	var env []string
	if name != "" {
		env = append(env, "GIT_AUTHOR_NAME="+name, "GIT_COMMITTER_NAME="+name)
	}
	if email != "" {
		env = append(env, "GIT_AUTHOR_EMAIL="+email, "GIT_COMMITTER_EMAIL="+email)
	}
	return env
}

type RunsElsewhere interface {
	GitRunner(dir string) (spawn.Runner, bool)
}

func Route(fsys files.FS, c spawn.Cmd) spawn.Cmd {
	if r, ok := fsys.(RunsElsewhere); ok {
		if run, ok := r.GitRunner(c.Dir); ok {
			c.Runner = run
			return c
		}
	}
	e, ok := fsys.(Elsewhere)
	if !ok {
		return c
	}
	if p, args, env, ok := e.Elsewhere(c.Dir, c.Args, c.Env, false); ok {
		c.Path, c.Args, c.Dir, c.Env = p, args, "/", env
	}
	return c
}

func Command(fsys files.FS, dir string, args ...string) *exec.Cmd {
	noio.Check("exec git")
	cmd := exec.Command("git", Args(args...)...)
	cmd.Dir = dir
	cmd.Env = environ(fsys.Environ(), false, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.WaitDelay = PipeWait
	return route(fsys, cmd, false)
}

func CommandContext(fsys files.FS, ctx context.Context, dir string, args ...string) *exec.Cmd {
	noio.Check("exec git")
	cmd := exec.CommandContext(ctx, "git", Args(args...)...)
	cmd.Dir = dir
	cmd.Env = environ(fsys.Environ(), false, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.WaitDelay = PipeWait
	return route(fsys, cmd, false)
}

func UserCommandContext(fsys files.FS, ctx context.Context, dir string, args ...string) *exec.Cmd {
	noio.Check("exec git")
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = environ(fsys.Environ(), true, append(UserEnv(), "GIT_TERMINAL_PROMPT=0")...)
	cmd.WaitDelay = PipeWait
	return cmd
}

const MaxRunning = 4

var running = make(chan struct{}, MaxRunning)

type Placed interface {
	GitPlace(dir string) (place string, ok bool)
}

var elsewhere = struct {
	sync.Mutex
	by map[string]chan struct{}
}{by: map[string]chan struct{}{}}

func slotsFor(fsys files.FS, dir string) chan struct{} {
	p, ok := fsys.(Placed)
	if !ok {
		return running
	}
	place, ok := p.GitPlace(dir)
	if !ok {
		return running
	}
	elsewhere.Lock()
	defer elsewhere.Unlock()
	s, ok := elsewhere.by[place]
	if !ok {
		s = make(chan struct{}, MaxRunning)
		elsewhere.by[place] = s
	}
	return s
}

func Turn(ctx context.Context) (release func(), err error) {
	return turnOf(ctx, running)
}

func TurnFor(ctx context.Context, fsys files.FS, dir string) (release func(), err error) {
	return turnOf(ctx, slotsFor(fsys, dir))
}

func turnOf(ctx context.Context, slots chan struct{}) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func Run(fsys files.FS, dir string, args ...string) (string, error) {
	slots := slotsFor(fsys, dir)
	slots <- struct{}{}
	defer func() { <-slots }()
	c := Spawn(fsys, dir, args...)
	c.Low = true
	return output(c, args)
}

func RunNow(fsys files.FS, dir string, args ...string) (string, error) {
	return output(Spawn(fsys, dir, args...), args)
}

func output(c spawn.Cmd, args []string) (string, error) {
	out, stderr, err := c.Output()
	if err != nil {
		return "", &Error{Args: args, Err: err, Stderr: string(stderr)}
	}
	return string(out), nil
}

type Error struct {
	Args   []string
	Err    error
	Stderr string
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: %v: %s", strings.Join(e.Args, " "), e.Err, Said(e.Stderr))
}

func (e *Error) Unwrap() error { return e.Err }

func Spawn(fsys files.FS, dir string, args ...string) spawn.Cmd {
	return Route(fsys, spawn.Cmd{
		Path:     "git",
		Args:     Args(args...),
		Dir:      dir,
		Env:      environ(fsys.Environ(), false, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"),
		PipeWait: PipeWait,
	})
}

func Said(stderr string) string {
	s := strings.TrimSpace(stderr)
	if i := strings.Index(s, "usage: "); i == 0 || i > 0 && s[i-1] == '\n' {
		before := strings.TrimSpace(s[:i])
		if before != "" {
			return before
		}
		first, _, _ := strings.Cut(s, "\n")
		return strings.TrimSpace(first)
	}
	return s
}

func Fetch(fsys files.FS, dir string, args ...string) *exec.Cmd {
	return remote(fsys, dir, Hardened, false, args)
}

func SpawnFetch(fsys files.FS, dir string, args ...string) (spawn.Cmd, error) {
	cmd := Fetch(fsys, dir, args...)
	if cmd.Err != nil {
		return spawn.Cmd{}, cmd.Err
	}
	return spawn.Cmd{Path: cmd.Path, Args: cmd.Args[1:], Dir: cmd.Dir, Env: cmd.Env, PipeWait: cmd.WaitDelay}, nil
}

func Push(fsys files.FS, dir string, args ...string) *exec.Cmd {
	return remote(fsys, dir, user, true, args)
}

func Commit(fsys files.FS, dir string, env []string, args ...string) *exec.Cmd {
	if env == nil {
		env = fsys.Environ()
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = environ(env, true, append(UserEnv(), "GIT_TERMINAL_PROMPT=0")...)
	cmd.WaitDelay = PipeWait
	return route(fsys, cmd, true)
}

func HooksDir(fsys files.FS, dir string) string {
	cmd := exec.Command("git", "rev-parse", "--git-path", "hooks")
	cmd.Dir = dir
	cmd.Env = environ(fsys.Environ(), false, append(UserEnv(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")...)
	cmd.WaitDelay = PipeWait
	out, err := route(fsys, cmd, true).Output()
	if err != nil {
		return filepath.Join(dir, ".git", "hooks")
	}
	p := strings.TrimSpace(string(out))
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return p
}

const ReuseFor = 60 * time.Second

var reuseDir atomic.Pointer[string]

func ReuseConnections(dir string) {
	reuseDir.Store(&dir)
}

func ReuseDir() string {
	return filepath.Join("/tmp", "bento-"+strconv.Itoa(os.Getuid()))
}

func reuseOptions(fsys files.FS) string {
	p := reuseDir.Load()
	if p == nil || *p == "" {
		return ""
	}
	dir := *p
	if err := fsys.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return ""
	}
	if !ownFolder(fsys, dir) || len(dir) > maxReuseDir || strings.ContainsAny(dir, " '\"") {
		return ""
	}
	return " -o ControlMaster=auto -o ControlPath=" + dir + "/%C -o ControlPersist=" + strconv.Itoa(int(ReuseFor/time.Second))
}

const maxReuseDir = 104 - 1 - 40 - 17 - 1

func pinPrograms(args []string) []string {
	return after(args, func(cmd string) []string {
		var pin string
		switch cmd {
		case "fetch", "ls-remote", "pull", "clone":
			pin = "--upload-pack=git-upload-pack"
		case "push":
			pin = "--receive-pack=git-receive-pack"
		default:
			return nil
		}
		return append([]string{pin}, submodulePins(cmd)...)
	})
}

func remote(fsys files.FS, dir string, settings []Setting, asked bool, args []string) *exec.Cmd {
	u := userNet{ssh: "ssh"}
	if !elsewhereDir(fsys, dir) {
		u = readUser(fsys, dir)
	}
	goesTo := func() []string { return talksTo(fsys, dir, args) }
	if asked && !isPush(args) || elsewhereDir(fsys, dir) {
		goesTo = nil
	}
	cred, credEnv := credentialArgs(fsys, u, goesTo)
	if elsewhereDir(fsys, dir) {
		cred, credEnv = []string{"-c", "credential.helper="}, nil
	}
	pre := make([]string, 0, 2*len(settings)+len(cred)+8)
	for _, s := range settings {
		pre = append(pre, "-c", s.Key+"="+s.Value)
	}
	pre = append(pre, cred...)
	pre = append(pre,
		"-c", "remote.origin.uploadpack=git-upload-pack",
		"-c", "remote.origin.receivepack=git-receive-pack",
		"-c", "protocol.git.allow=never",
		"-c", "submodule.recurse=false",
	)
	cmd := exec.Command("git", append(pre, pinPrograms(args)...)...)
	cmd.Dir = dir
	cmd.WaitDelay = PipeWait
	cmd.Env = environ(fsys.Environ(), asked, append([]string{
		"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=false", "SSH_ASKPASS=false",
		"GIT_SSH_COMMAND=" + u.ssh + " -o BatchMode=yes -o ConnectTimeout=10" + reuseOptions(fsys)}, credEnv...)...)
	return route(fsys, cmd, asked)
}

func isPush(args []string) bool {
	i := command(args)
	return i >= 0 && args[i] == "push"
}

func Env() []string { return envOf(Hardened) }

func UserEnv() []string { return envOf(user) }

func HooksIn(folder string) []Setting {
	if folder == "" {
		return nil
	}
	return []Setting{{"core.hooksPath", folder}}
}

func HooksArgs(folder string) []string {
	var out []string
	for _, s := range HooksIn(folder) {
		out = append(out, "-c", s.Key+"="+s.Value)
	}
	return out
}

func UserEnvHooks(folder string) []string {
	return envOf(append(slices.Clone(user), HooksIn(folder)...))
}

func envOf(settings []Setting) []string {
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(settings))}
	for i, s := range settings {
		n := strconv.Itoa(i)
		env = append(env, "GIT_CONFIG_KEY_"+n+"="+s.Key, "GIT_CONFIG_VALUE_"+n+"="+s.Value)
	}
	return env
}

func UserConfig(fsys files.FS, scope string, args ...string) (string, error) {
	return userGit(fsys, scope, args...)
}

func userGit(fsys files.FS, scope string, args ...string) (string, error) {
	out, _, err := spawn.Cmd{Path: "git", Args: append([]string{"config", scope}, args...), Dir: fsys.TempDir(), Env: environ(fsys.Environ(), false)}.Output()
	return string(out), err
}
