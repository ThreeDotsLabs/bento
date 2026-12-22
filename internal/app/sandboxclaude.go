package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/claudesignin"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/seatbelt"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type SandboxClaude interface {
	Type() core.SandboxType
	ReadSignIn(ctx context.Context, sessions string) (core.SignInReading, error)
	Terminal(ctx context.Context, sessions string, args []string, cols, rows int) (signInTerminal, error)
}

type signInTerminal struct {
	opts       term.Options
	stop       func()
	readBeside func(ctx context.Context) (core.SignInReading, error)
}

const readBesideFor = 20 * time.Second

const signInSessionsIn = sandbox.ClaudeSessionsDir

const signInHome = "/tmp/bento-sign-in"

type containerClaude struct {
	typ       core.SandboxType
	eng       sandbox.Engine
	image     string
	user      string
	claudeDir string
	owner     string
	attach    func(endpoint, id string) term.Options
}

func (c containerClaude) Type() core.SandboxType { return c.typ }

func signInContainer(image, user, claudeDir, sessions, owner string, args []string) sandbox.Plan {
	program := "claude"
	mounts := []sandbox.Mount{{Kind: sandbox.Bind, Source: sessions, Target: signInSessionsIn, Why: "your Claude plan's sign-in for sandboxes on this Mac"}}
	if claudeDir != "" {
		program = path.Join(sandbox.ClaudeDir, "claude")
		mounts = append(mounts, sandbox.Mount{Kind: sandbox.Bind, Source: claudeDir, Target: sandbox.ClaudeDir, ReadOnly: true, Why: "Claude Code, the version on your Mac"})
	}
	return sandbox.Plan{
		Kind: sandbox.KindSignIn, Image: image, User: user, Home: signInHome, WorkDir: "/tmp",
		Entrypoint: []string{program}, Cmd: args,
		Env:     signInEnv(signInSessionsIn, signInHome),
		Mounts:  mounts,
		Network: core.NetOpen,
		Labels:  map[string]string{sandbox.LabelManaged: "true", sandbox.LabelKind: sandbox.KindSignIn, sandbox.LabelOwner: owner},
	}
}

func signInEnv(sessions, home string) []string {
	return []string{
		"CLAUDE_CONFIG_DIR=" + sessions,
		"CLAUDE_SECURESTORAGE_CONFIG_DIR=" + sessions,
		"HOME=" + home,
		"DISABLE_AUTOUPDATER=1",
		"TERM=xterm-256color",
	}
}

func (c containerClaude) ReadSignIn(ctx context.Context, sessions string) (core.SignInReading, error) {
	p := signInContainer(c.image, c.user, c.claudeDir, sessions, c.owner, []string{"auth", "status", "--json"})
	code, out, err := c.eng.RunOnce(ctx, sandbox.OneShot{Image: p.Image, User: p.User, Entrypoint: p.Entrypoint, Cmd: p.Cmd, Mounts: p.Mounts, Env: p.Env, Labels: p.Labels})
	if err != nil {
		return core.SignInReading{}, fmt.Errorf("reading who is signed in for sandboxes: %w", err)
	}
	return statusAnswer(code, out)
}

func statusAnswer(code int, out string) (core.SignInReading, error) {
	if code != 0 && code != 1 {
		return core.SignInReading{}, fmt.Errorf("reading who is signed in: claude auth status exited with %d: %s", code, said.Why(out))
	}
	return claudesignin.Parse([]byte(jsonPart(out)))
}

func jsonPart(out string) string {
	i := strings.Index(out, "{")
	if i < 0 {
		return out
	}
	var obj json.RawMessage
	if err := json.NewDecoder(strings.NewReader(out[i:])).Decode(&obj); err != nil {
		return out[i:]
	}
	return string(obj)
}

func (c containerClaude) Terminal(ctx context.Context, sessions string, args []string, cols, rows int) (signInTerminal, error) {
	p := signInContainer(c.image, c.user, c.claudeDir, sessions, c.owner, args)
	name := fmt.Sprintf("bento-sign-in-%d", time.Now().UnixNano()%1000000)
	id, err := c.eng.Create(ctx, name, p, sandbox.TermSize{Cols: cols, Rows: rows})
	if err != nil {
		return signInTerminal{}, fmt.Errorf("the sign-in's container wasn't created: %w", err)
	}
	stop := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = c.eng.Remove(ctx, id)
	}
	opts := c.attach(c.eng.Endpoint(), id)
	opts.Cols, opts.Rows = cols, rows
	beside := func(ctx context.Context) (core.SignInReading, error) {
		if got, ok := c.readIn(ctx, id, p.Entrypoint); ok {
			return got, nil
		}
		return c.ReadSignIn(ctx, sessions)
	}
	return signInTerminal{opts: opts, stop: stop, readBeside: beside}, nil
}

func (c containerClaude) readIn(ctx context.Context, id string, program []string) (core.SignInReading, bool) {
	ctx, cancel := context.WithTimeout(ctx, readBesideFor)
	defer cancel()
	code, out, err := c.eng.Exec(ctx, id, c.user, append(slices.Clone(program), "auth", "status", "--json"))
	if err != nil {
		return core.SignInReading{}, false
	}
	got, err := statusAnswer(code, out)
	return got, err == nil && got.SignedIn
}

type seatbeltClaude struct {
	programs               Programs
	fsys                   files.FS
	claude, home, profiles string
}

func (s seatbeltClaude) program() string {
	if s.claude != "" {
		return s.claude
	}
	return agent.ResolveClaude(s.fsys)
}

func (s seatbeltClaude) Type() core.SandboxType { return core.SandboxMac }

func signInPolicy(sessions, claudeDir, home string) seatbelt.Policy {
	return seatbelt.Policy{
		Worktree: sessions,
		Home:     home,
		Reads:    []string{claudeDir},
		Network:  core.NetOpen,
	}
}

func (s seatbeltClaude) profile(sessions string) (string, error) {
	if err := s.fsys.MkdirAll(s.profiles, 0o700); err != nil {
		return "", fileFailed("bento couldn't write the Mac sandbox's profile", err)
	}
	p := filepath.Join(s.profiles, "sign-in.sb")
	body := seatbelt.Profile(signInPolicy(sessions, filepath.Dir(s.program()), s.home))
	if err := s.fsys.WriteFile(p, []byte(body), 0o600); err != nil {
		return "", fileFailed("bento couldn't write the Mac sandbox's profile", err)
	}
	return p, nil
}

func signInSeatbelt(profile, claude string, args []string) []string {
	return append([]string{"-f", profile, claude}, args...)
}

func (s seatbeltClaude) ReadSignIn(ctx context.Context, sessions string) (core.SignInReading, error) {
	profile, err := s.profile(sessions)
	if err != nil {
		return core.SignInReading{}, err
	}
	cmd := s.programs.Command(ctx, SandboxExec, signInSeatbelt(profile, s.program(), []string{"auth", "status", "--json"})...)
	cmd.Env = macSignInEnv(sessions)
	out, err := cmd.Output()
	code := 0
	if err != nil {
		var exit interface{ ExitCode() int }
		if !errors.As(err, &exit) {
			return core.SignInReading{}, fmt.Errorf("reading who is signed in for sandboxes: %w", err)
		}
		code = exit.ExitCode()
	}
	return statusAnswer(code, string(out))
}

func (s seatbeltClaude) Terminal(_ context.Context, sessions string, args []string, cols, rows int) (signInTerminal, error) {
	profile, err := s.profile(sessions)
	if err != nil {
		return signInTerminal{}, err
	}
	opts := term.Options{Command: SandboxExec, Args: signInSeatbelt(profile, s.program(), args), Env: macSignInEnv(sessions), OnlyEnv: true, Dir: sessions, Cols: cols, Rows: rows}
	return signInTerminal{opts: opts, stop: func() {}}, nil
}

func macSignInEnv(sessions string) []string {
	return append(signInEnv(sessions, sessions), "PATH=/usr/bin:/bin:/usr/sbin:/sbin")
}

type readerInSandbox struct {
	typ     core.SandboxType
	reader  ClaudeSignIns
	program string
}

func ClaudeInSandboxFake(typ core.SandboxType, r ClaudeSignIns, program string) SandboxClaude {
	return readerInSandbox{typ: typ, reader: r, program: program}
}

func (f readerInSandbox) Type() core.SandboxType { return f.typ }

func (f readerInSandbox) ReadSignIn(ctx context.Context, sessions string) (core.SignInReading, error) {
	return f.reader.ReadSignIn(ctx, sessions, sessions)
}

func (f readerInSandbox) Terminal(_ context.Context, sessions string, args []string, cols, rows int) (signInTerminal, error) {
	if f.program == "" {
		return signInTerminal{}, errors.New("this world runs no claude in a sandbox")
	}
	opts := term.Options{Command: f.program, Args: args, Env: signInEnv(sessions, sessions), Dir: sessions, Cols: cols, Rows: rows}
	return signInTerminal{opts: opts, stop: func() {}}, nil
}
