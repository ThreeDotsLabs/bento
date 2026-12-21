package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const TypedPath = "/typed"

var TypedAgents = []string{"claude", "codex", "opencode"}

const TypedWait = 40 * time.Second

var ErrTypedLate = errors.New("bento couldn't start it in time")

type TypedRequest struct {
	Agent   string   `json:"agent"`
	Program string   `json:"program,omitempty"`
	Args    []string `json:"args"`
	Dir     string   `json:"dir"`
	Files   []string `json:"files,omitempty"`
}

type TypedLaunch struct {
	Plain       bool     `json:"plain,omitempty"`
	Argv        []string `json:"argv,omitempty"`
	Unset       []string `json:"unset,omitempty"`
	Env         []string `json:"env,omitempty"`
	KeyVariable string   `json:"keyVariable,omitempty"`
	Note        string   `json:"note,omitempty"`
	Stop        bool     `json:"stop,omitempty"`
}

type TypedStopped struct{ Agent, Why string }

func (e *TypedStopped) Error() string { return e.Agent + " didn't start: " + e.Why }

var (
	claudeNotSessions = []string{"mcp", "config", "update", "upgrade", "doctor", "install", "setup-token", "plugin", "plugins", "migrate-installer", "auth", "agents", "attach", "auto-mode", "gateway", "import", "logs", "project", "respawn", "rm", "stop", "kill", "ultrareview"}
	codexSubcommands  = []string{"exec", "e", "review", "login", "logout", "mcp", "mcp-server", "app-server", "apply", "a", "completion", "sandbox", "debug", "help", "cloud", "features", "proto", "generate-ts", "responses-api-proxy", "stdio-to-uds", "resume", "fork"}
	codexSessions     = []string{"resume", "fork"}
	claudeValueFlags  = []string{"--model", "--settings", "--mcp-config", "--session-id", "--permission-mode", "--add-dir", "--allowedTools", "--allowed-tools", "--disallowedTools", "--disallowed-tools", "--append-system-prompt", "--system-prompt", "--fallback-model", "--agents", "--agent", "--setting-sources", "--effort", "--output-format", "--input-format", "--plugin-dir", "--betas", "--tools"}
	codexValueFlags   = []string{"-c", "--config", "-m", "--model", "-p", "--profile", "-s", "--sandbox", "-a", "--ask-for-approval", "-C", "--cd", "-i", "--image", "--local-provider", "--enable", "--disable", "--add-dir", "--remote"}
)

func TypedSession(agent string, args []string) bool {
	switch agent {
	case "opencode":
		_, ok := ParseTypedOpencode(args)
		return ok
	case "claude":
		for _, a := range args {
			switch a {
			case "-p", "--print", "-v", "--version", "-h", "--help":
				return false
			}
		}
		return !slices.Contains(claudeNotSessions, firstWord(args, claudeValueFlags))
	case "codex":
		for _, a := range args {
			switch a {
			case "-V", "--version", "-h", "--help":
				return false
			}
		}
		sub := firstWord(args, codexValueFlags)
		return !slices.Contains(codexSubcommands, sub) || slices.Contains(codexSessions, sub)
	}
	return false
}

func firstWord(args, valueFlags []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return ""
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			return a
		}
		if !strings.Contains(a, "=") && slices.Contains(valueFlags, a) {
			i++
		}
	}
	return ""
}

func ClaudeResumes(args []string) bool {
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		switch name {
		case "-r", "--resume", "-c", "--continue", "--session-id", "--fork-session", "--from-pr":
			return true
		}
	}
	return false
}

type TypedRun struct {
	Files   files.FS
	Environ []string
	Dir     string
	Exec    func(path string, argv, env []string) error
	Client  *http.Client
	Stderr  io.Writer
	ByHand  func(env []string) bool
	Wait    time.Duration
	As      string
	Ask     func(req TypedRequest, wait time.Duration) (TypedLaunch, error)
}

func (run TypedRun) wait(agent string) time.Duration {
	switch {
	case run.Wait > 0:
		return run.Wait
	case agent == "opencode":
		return TypedOpencodeWait
	}
	return TypedWait
}

const TypedShellParent = "BENTO_SHELL_PARENT"

func TypedByHand(env []string) bool {
	if envValue(env, "TMUX") != "" || envValue(env, "STY") != "" {
		return false
	}
	if init := envValue(env, TypedShellParent); init != "" {
		return parentOf(os.Getppid()) == init
	}
	sid, err := unix.Getsid(0)
	return err == nil && os.Getppid() == sid
}

func parentOf(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	return statParent(string(b))
}

func statParent(stat string) string {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return ""
	}
	fields := strings.Fields(stat[i+1:])
	if len(fields) < 2 {
		return ""
	}
	return fields[1]
}

func RunTyped(agent string, args []string, run TypedRun) error {
	if run.Exec == nil {
		run.Exec = syscall.Exec
	}
	if run.Stderr == nil {
		run.Stderr = os.Stderr
	}
	if run.ByHand == nil {
		run.ByHand = TypedByHand
	}
	plain := func() error { return execIn(run, append([]string{agent}, args...), run.Environ) }
	base := envValue(run.Environ, "BENTO_HOOK_URL")
	ask := run.Ask
	if ask == nil && base != "" {
		ask = func(req TypedRequest, wait time.Duration) (TypedLaunch, error) { return askTyped(run, base, req, wait) }
	}
	kind, program := agent, ""
	if run.As != "" {
		kind, program = run.As, agent
	}
	if !TypedSession(kind, args) || ask == nil || !run.ByHand(run.Environ) {
		return plain()
	}
	if kind == "opencode" && !opencodeFolderOK(run.Dir, args) {
		return plain()
	}
	l, err := ask(TypedRequest{Agent: kind, Program: program, Args: args, Dir: run.Dir}, run.wait(kind))
	if err != nil {
		sayNotStarted(run.Stderr, agent, err)
		return plain()
	}
	if l.Stop {
		return &TypedStopped{Agent: agent, Why: l.Note}
	}
	if l.Note != "" {
		fmt.Fprintln(run.Stderr, "bento: "+l.Note)
	}
	if l.Plain || len(l.Argv) == 0 {
		return plain()
	}
	env := slices.DeleteFunc(slices.Clone(run.Environ), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(l.Unset, name) || slices.ContainsFunc(l.Env, func(set string) bool { return strings.HasPrefix(set, name+"=") })
	})
	env = append(env, l.Env...)
	if l.KeyVariable != "" {
		if base == "" {
			return &TypedNotStarted{Agent: agent, Why: "bento hands this shell no key for this account"}
		}
		key, err := fetchTypedKey(run, base)
		if err != nil {
			return &TypedNotStarted{Agent: agent, Why: "bento didn't answer for this account's key", Err: err}
		}
		env = append(slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, l.KeyVariable+"=") }), l.KeyVariable+"="+key)
	}
	argv := l.Argv
	if name := filepath.Base(argv[0]); (name == "claude" || kind == "claude" && name == program) && run.Files != nil {
		var problem string
		if argv, problem = MergeSettingsArgs(run.Files, run.Dir, argv); problem != "" {
			fmt.Fprintln(run.Stderr, "bento: "+problem+": Claude Code reads one --settings, so bento's hooks aren't added and this tab won't show claude's status")
		}
	}
	return execIn(run, argv, env)
}

func opencodeFolderOK(dir string, args []string) bool {
	t, _ := ParseTypedOpencode(args)
	if t.Folder == "" {
		return true
	}
	folder := t.Folder
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(dir, folder)
	}
	st, err := os.Stat(folder)
	return err == nil && st.IsDir()
}

func typedRefusal(err error) string {
	out := ""
	var started *StartFailed
	var kept interface{ KeptOutput() string }
	switch {
	case errors.As(err, &started):
		out = started.Output
	case errors.As(err, &kept):
		out = kept.KeptOutput()
	}
	if out = strings.TrimRight(out, "\n"); out != "" {
		return err.Error() + "\n" + out
	}
	return err.Error()
}

func sayNotStarted(w io.Writer, agent string, err error) {
	why, out, _ := strings.Cut(err.Error(), "\n")
	first, _ := utf8.DecodeRuneInString(why)
	if !unicode.IsUpper(first) {
		fmt.Fprintf(w, "bento: %s starts as typed: %s\n", agent, why)
		if out != "" {
			fmt.Fprintln(w, out)
		}
		return
	}
	fmt.Fprintf(w, "bento: %s\n", why)
	if out != "" {
		fmt.Fprintln(w, out)
	}
	fmt.Fprintf(w, "bento: %s starts as typed.\n", agent)
}

type TypedNotStarted struct {
	Agent, Why string
	Err        error
}

func (e *TypedNotStarted) Error() string { return e.Agent + " didn't start: " + e.Why }
func (e *TypedNotStarted) Unwrap() error { return e.Err }

func TypedFailedLine(agent string, err error) string {
	var stopped *TypedStopped
	if errors.As(err, &stopped) {
		return "bento: " + stopped.Error() + "."
	}
	var e *TypedNotStarted
	if errors.As(err, &e) {
		return "bento: " + e.Error() + ". Run it again."
	}
	return "bento: " + agent + " didn't start: " + strings.TrimSuffix(said.Of(err), ".") + "."
}

func askTyped(run TypedRun, base string, req TypedRequest, wait time.Duration) (TypedLaunch, error) {
	var l TypedLaunch
	body, _ := json.Marshal(req)
	client := run.Client
	if client == nil {
		client = &http.Client{Timeout: wait}
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, base+TypedPath, bytes.NewReader(body))
	if err != nil {
		return l, err
	}
	hr.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(hr)
	if err != nil {
		var timeout interface{ Timeout() bool }
		if ctx.Err() != nil || errors.As(err, &timeout) && timeout.Timeout() {
			return l, ErrTypedLate
		}
		return l, errors.New("bento didn't answer")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		if msg := strings.TrimSpace(string(b)); msg != "" && resp.StatusCode != http.StatusNotFound {
			return l, errors.New(msg)
		}
		return l, fmt.Errorf("bento doesn't know this tab (%s)", resp.Status)
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return l, errors.New("bento's answer doesn't read")
	}
	return l, nil
}

func fetchTypedKey(run TypedRun, base string) (string, error) {
	client := run.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Get(base + "/key")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", errors.New(strings.TrimSpace(string(b)))
	}
	return strings.TrimSpace(string(b)), nil
}

func execIn(run TypedRun, argv, env []string) error {
	path, err := lookPathIn(argv[0], env, envValue(env, "BENTO_TYPED_DIR"))
	if err != nil {
		return err
	}
	return run.Exec(path, argv, env)
}

func lookPathIn(name string, env []string, skip string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	for _, dir := range filepath.SplitList(envValue(env, "PATH")) {
		if dir == "" {
			dir = "."
		}
		if skip != "" && filepath.Clean(dir) == filepath.Clean(skip) {
			continue
		}
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

func (l Launch) Typed(userArgs []string) TypedLaunch {
	r := l.Resolve(Provenance{})
	inv := r.Invocation
	argv := append(append([]string{inv.Program}, inv.Own...), r.args...)
	argv = append(argv, userArgs...)
	return TypedLaunch{Argv: argv, Env: append(slices.Clone(r.env), r.key.Env...), Unset: slices.Clone(r.key.Clear), KeyVariable: r.key.Variable}
}

type TypedCommand struct {
	Name string
	As   string
	Args []string
}

var TypedUsage = "typed-agent " + strings.Join(TypedAgents, "|") + " [arguments], or typed-agent --as " + strings.Join(TypedAgents, "|") + " <launch script> [arguments]"

func ParseTypedCommand(args []string) (c TypedCommand, ok bool) {
	if len(args) >= 3 && args[0] == "--as" {
		if !slices.Contains(TypedAgents, args[1]) || !plainProgramName(args[2]) {
			return TypedCommand{}, false
		}
		return TypedCommand{Name: args[2], As: args[1], Args: slices.Clip(args[3:])}, true
	}
	if len(args) == 0 || !slices.Contains(TypedAgents, args[0]) {
		return TypedCommand{}, false
	}
	return TypedCommand{Name: args[0], Args: slices.Clip(args[1:])}, true
}

func plainProgramName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}
