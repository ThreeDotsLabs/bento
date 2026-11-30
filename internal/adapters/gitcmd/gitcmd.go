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
}

var user = []Setting{
	{"core.fsmonitor", "false"},
	{"protocol.ext.allow", "never"},
}

func Args(args ...string) []string {
	out := make([]string, 0, 2*len(Hardened)+len(args)+2)
	for _, s := range Hardened {
		out = append(out, "-c", s.Key+"="+s.Value)
	}
	if len(args) == 0 {
		return out
	}
	out = append(out, args[0])
	switch args[0] {
	case "diff", "log", "show":
		out = append(out, "--no-ext-diff", "--no-textconv")
	}
	return append(out, args[1:]...)
}

const PipeWait = 5 * time.Second

func Command(fsys files.FS, dir string, args ...string) *exec.Cmd {
	noio.Check("exec git")
	cmd := exec.Command("git", Args(args...)...)
	cmd.Dir = dir
	cmd.Env = append(fsys.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.WaitDelay = PipeWait
	return cmd
}

func CommandContext(fsys files.FS, ctx context.Context, dir string, args ...string) *exec.Cmd {
	noio.Check("exec git")
	cmd := exec.CommandContext(ctx, "git", Args(args...)...)
	cmd.Dir = dir
	cmd.Env = append(fsys.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.WaitDelay = PipeWait
	return cmd
}

const MaxRunning = 4

var running = make(chan struct{}, MaxRunning)

func Turn(ctx context.Context) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case running <- struct{}{}:
		return func() { <-running }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func Run(fsys files.FS, dir string, args ...string) (string, error) {
	running <- struct{}{}
	defer func() { <-running }()
	return RunNow(fsys, dir, args...)
}

func RunNow(fsys files.FS, dir string, args ...string) (string, error) {
	out, stderr, err := Spawn(fsys, dir, args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, Said(string(stderr)))
	}
	return string(out), nil
}

func Spawn(fsys files.FS, dir string, args ...string) spawn.Cmd {
	return spawn.Cmd{
		Path:     "git",
		Args:     Args(args...),
		Dir:      dir,
		Env:      append(fsys.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"),
		PipeWait: PipeWait,
	}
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
	return remote(fsys, dir, Hardened, args)
}

func Push(fsys files.FS, dir string, args ...string) *exec.Cmd {
	return remote(fsys, dir, user, args)
}

func Commit(fsys files.FS, dir string, env []string, args ...string) *exec.Cmd {
	if env == nil {
		env = fsys.Environ()
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(append(append([]string{}, env...), UserEnv()...), "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = PipeWait
	return cmd
}

func HooksDir(fsys files.FS, dir string) string {
	cmd := exec.Command("git", "rev-parse", "--git-path", "hooks")
	cmd.Dir = dir
	cmd.Env = append(append(fsys.Environ(), UserEnv()...), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.WaitDelay = PipeWait
	out, err := cmd.Output()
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
	for i, a := range args {
		var pin string
		switch a {
		case "fetch", "ls-remote", "pull":
			pin = "--upload-pack=git-upload-pack"
		case "push":
			pin = "--receive-pack=git-receive-pack"
		default:
			continue
		}
		return append(append(slices.Clone(args[:i+1]), pin), args[i+1:]...)
	}
	return args
}

func remote(fsys files.FS, dir string, settings []Setting, args []string) *exec.Cmd {
	u := userConfig(fsys)
	pre := make([]string, 0, 2*len(settings)+2*len(u.helpers)+8)
	for _, s := range settings {
		pre = append(pre, "-c", s.Key+"="+s.Value)
	}
	pre = append(pre, "-c", "credential.helper=")
	for _, h := range u.helpers {
		pre = append(pre, "-c", h.Key+"="+h.Value)
	}
	pre = append(pre,
		"-c", "remote.origin.uploadpack=git-upload-pack",
		"-c", "remote.origin.receivepack=git-receive-pack",
		"-c", "protocol.git.allow=never",
	)
	cmd := exec.Command("git", append(pre, pinPrograms(args)...)...)
	cmd.Dir = dir
	cmd.WaitDelay = PipeWait
	cmd.Env = append(fsys.Environ(),
		"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true", "SSH_ASKPASS=true",
		"GIT_SSH_COMMAND="+u.ssh+" -o BatchMode=yes -o ConnectTimeout=10"+reuseOptions(fsys))
	return cmd
}

func Env() []string { return envOf(Hardened) }

func UserEnv() []string { return envOf(user) }

func envOf(settings []Setting) []string {
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(settings))}
	for i, s := range settings {
		n := strconv.Itoa(i)
		env = append(env, "GIT_CONFIG_KEY_"+n+"="+s.Key, "GIT_CONFIG_VALUE_"+n+"="+s.Value)
	}
	return env
}

type userSettings struct {
	ssh     string
	helpers []Setting
}

var (
	userOnce sync.Once
	userVal  userSettings
)

func userConfig(fsys files.FS) userSettings {
	userOnce.Do(func() { userVal = readUserConfig(fsys) })
	return userVal
}

func ResetUserConfig() {
	userOnce = sync.Once{}
}

func readUserConfig(fsys files.FS) userSettings {
	u := userSettings{ssh: "ssh"}
	for _, scope := range []string{"--system", "--global"} {
		if out, err := userGit(fsys, scope, "--get", "core.sshCommand"); err == nil && strings.TrimSpace(out) != "" {
			u.ssh = strings.TrimSpace(out)
		}
		out, err := userGit(fsys, scope, "--get-regexp", `^credential\..*helper$`)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			key, value, ok := strings.Cut(line, " ")
			if !ok || key == "" {
				continue
			}
			u.helpers = append(u.helpers, Setting{key, value})
		}
	}
	return u
}

func UserConfig(fsys files.FS, scope string, args ...string) (string, error) {
	return userGit(fsys, scope, args...)
}

func userGit(fsys files.FS, scope string, args ...string) (string, error) {
	out, _, err := spawn.Cmd{Path: "git", Args: append([]string{"config", scope}, args...), Dir: fsys.TempDir(), Env: fsys.Environ()}.Output()
	return string(out), err
}
