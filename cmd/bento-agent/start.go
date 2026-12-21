package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe/attempt"
	"github.com/ThreeDotsLabs/bento/internal/shellinteg"
)

type env interface {
	Getenv(string) string
	Environ() []string
}

type realEnv struct{}

func (realEnv) Getenv(k string) string { return os.Getenv(k) }
func (realEnv) Environ() []string      { return os.Environ() }

type execFn func(argv0 string, argv, env []string) error

func syscallExec(argv0 string, argv, env []string) error {
	path, err := lookPath(argv0, env)
	if err != nil {
		return err
	}
	return syscall.Exec(path, argv, env)
}

func lookPath(name string, env []string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	for _, kv := range env {
		p, ok := strings.CutPrefix(kv, "PATH=")
		if !ok {
			continue
		}
		for _, dir := range filepath.SplitList(p) {
			full := filepath.Join(dir, name)
			if st, err := os.Stat(full); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return full, nil
			}
		}
	}
	return exec.LookPath(name)
}

var shellDir = sandbox.ShellDir

var out io.Writer = os.Stderr

func note(n launchnote.Note) { _, _ = io.WriteString(out, n.String()) }

func warn(what string, err error) {
	note(launchnote.Note{Kind: launchnote.KindWarning, Warning: what, Line: err.Error()})
}

type failure struct{ note launchnote.Note }

func (f *failure) Error() string {
	if f.note.Words != "" {
		return f.note.Words
	}
	return f.note.Line
}

func failed(cause, words string, err error) error {
	n := launchnote.Note{Kind: launchnote.KindFailed, Cause: cause, Words: words}
	if err != nil {
		n.Line = err.Error()
	} else {
		n.Line = words
	}
	return &failure{note: n}
}

func noteOf(err error) launchnote.Note {
	var f *failure
	if errors.As(err, &f) {
		return f.note
	}
	return launchnote.Note{Kind: launchnote.KindFailed, Cause: launchnote.CauseOther, Line: err.Error()}
}

func handOver() { note(launchnote.Note{Kind: launchnote.KindExec}) }

func start(kind string, e env, execute execFn) error {
	if kind == "agent" || kind == "shell" {
		note(launchnote.Note{Kind: launchnote.KindAsking})
	}
	boot, err := fetchBoot(e.Getenv("BENTO_BOOT_URL"))
	if err != nil {
		return err
	}
	home := e.Getenv("HOME")
	vars := environ(e.Environ())
	for k, v := range boot.Env {
		vars[k] = v
	}
	for _, f := range boot.Files {
		if err := writeFile(f); err != nil {
			return failed(launchnote.CauseOther, "", err)
		}
	}
	base := vars["PATH"]
	if base == "" {
		base = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	}
	path := base
	if tools := vars["BENTO_TOOLS_PATH"]; tools != "" {
		path = tools + ":" + base
	}
	switch {
	case boot.Agent.Kind == "codex":
		path = sandbox.HelperDir + ":" + sandbox.CodexDir + ":" + path
	case boot.Agent.Kind == "opencode":
		path = sandbox.HelperDir + ":" + sandbox.OpencodeDir + ":" + path
	case boot.Agent.Kind == sandbox.CommandAgent || boot.OwnClaude:
		path = sandbox.HelperDir + ":" + path
	case kind == "shell":
		path = sandbox.HelperDir + ":" + sandbox.ClaudeDir + ":" + sandbox.CodexDir + ":" + sandbox.OpencodeDir + ":" + path
	default:
		path = sandbox.HelperDir + ":" + sandbox.ClaudeDir + ":" + path
	}
	if kind == "agent" || kind == "shell" {
		tmp := e.Getenv("TMPDIR")
		if tmp == "" {
			tmp = "/tmp"
		}
		if p, err := sudoPath(path, boot.Root, filepath.Join(tmp, "bento-sudo")); err == nil {
			path = p
		} else {
			warn(launchnote.WarnSudo, err)
		}
	}
	if kind == "shell" && boot.ShellIntegration {
		typed := shellinteg.Typed(shellDir)
		if st, err := os.Stat(typed); err == nil && st.IsDir() {
			path = typed + ":" + path
			vars["BENTO_TYPED_AGENT"], vars["BENTO_TYPED_DIR"] = sandbox.Helper, typed
		}
	}
	if kind == "shell" {
		if first, _, ok := strings.Cut(path, ":"+base); ok {
			vars["BENTO_PATH_FIRST"] = first
		}
	}
	vars["PATH"] = path
	list := flatten(vars)
	switch kind {
	case "agent":
		sandboxMCP := ""
		if claudeKind(boot.Agent.Kind) {
			if err := setupHome(home, boot.Home); err != nil {
				warn(launchnote.WarnClaudeConfig, err)
			}
			dir, _ := os.Getwd()
			sandboxMCP = proxySandboxServers(filepath.Join(home, ".claude.json"), dir, vars["BENTO_HOOK_URL"], boot.Agent, boot.Home.ClaudeJSON)
		}
		if err := runSetup(boot.Setup, list, true); err != nil {
			return err
		}
		if boot.Agent.Kind == "codex" && boot.Agent.Controlled {
			handOver()
			return runCodex(boot.Agent, vars, list)
		}
		switch agentRunner(boot.Agent.Kind) {
		case "opencode":
			handOver()
			return agentinit.BoxOpencode{Program: filepath.Join(sandbox.OpencodeDir, "opencode"), Env: list, Settings: sandbox.OpencodeSettings, Carried: sandbox.OpencodeCarried + "/opencode.json"}.Start()
		case sandbox.CommandAgent:
			return runCommand(boot.Agent.Argv, list, execute)
		}
		configDir := vars["CLAUDE_CONFIG_DIR"]
		if boot.Agent.Kind == "codex" {
			configDir = vars["CODEX_HOME"]
		}
		if boot.Agent.Kind != "codex" {
			joinFormers(home, configDir, boot.Agent)
		}
		if err := mustFind(home, configDir, boot.Agent); err != nil {
			return err
		}
		argv := agentArgv(home, configDir, boot.Agent)
		if sandboxMCP != "" {
			argv = withMCPConfig(argv, sandboxMCP)
		}
		if boot.Agent.Kind != "codex" {
			dir, _ := os.Getwd()
			var problem string
			if argv, problem = agent.MergeSettingsArgs(files.OS{}, dir, argv); problem != "" {
				warn(launchnote.WarnSettings, errors.New(problem))
			}
		}
		handOver()
		return execute(argv[0], argv, list)
	case "shell":
		_ = runSetup(boot.Setup, list, false)
		argv := boot.Shell
		if len(argv) == 0 {
			argv, list = userShell(loginShell(), boot.ShellIntegration, list)
		}
		startPasswordWatch(e.Getenv)
		handOver()
		return execute(argv[0], argv, list)
	case "verify":
		if boot.Verify == nil {
			return errors.New("no attempts in the boot")
		}
		if err := os.Setenv("PATH", path); err != nil {
			return err
		}
		return attempt.Run(*boot.Verify, os.Stdout)
	}
	return fmt.Errorf("unknown kind %q", kind)
}

var bootWait = 30 * time.Second

const bootTry = 10 * time.Second

func fetchBoot(url string) (sandbox.Boot, error) {
	var boot sandbox.Boot
	if url == "" {
		return boot, failed(launchnote.CauseOther, "BENTO_BOOT_URL is not set: bento starts this container", nil)
	}
	began := time.Now()
	deadline := began.Add(bootWait)
	var last error
	for {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		client := &http.Client{Timeout: min(bootTry, left)}
		resp, err := client.Get(url)
		if err == nil {
			b, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && rerr == nil {
				if err := json.Unmarshal(b, &boot); err != nil {
					return boot, failed(launchnote.CauseOther, "", fmt.Errorf("reading the boot: %w", err))
				}
				return boot, nil
			}
			if resp.StatusCode == http.StatusNotFound {
				return boot, failed(launchnote.CauseUnknown, "bento doesn't know this start any more: restart the tab", nil)
			}
			if resp.StatusCode == http.StatusServiceUnavailable && len(bytes.TrimSpace(b)) > 0 {
				return boot, failed(launchnote.CauseOther, strings.TrimSpace(string(b)), nil)
			}
			last = fmt.Errorf("bento answered %s", resp.Status)
		} else {
			last = err
		}
		time.Sleep(min(250*time.Millisecond, max(time.Until(deadline), 0)))
	}
	why := strings.ReplaceAll(fmt.Sprint(last), url, redact(url))
	f := failed(launchnote.CauseNoAnswer, "", fmt.Errorf("can't reach bento at %s: %s", redact(url), why)).(*failure)
	f.note.Waited = time.Since(began)
	return boot, f
}

func redact(url string) string {
	if i := strings.LastIndex(url, "/"); i > 0 {
		return url[:i] + "/…"
	}
	return url
}

func writeFile(f sandbox.BootFile) error {
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return fmt.Errorf("writing %s: %w", f.Path, err)
	}
	mode := os.FileMode(f.Mode)
	if mode == 0 {
		mode = 0o600
	}
	tmp := f.Path + ".bento"
	if err := os.WriteFile(tmp, []byte(f.Content), mode); err != nil {
		return fmt.Errorf("writing %s: %w", f.Path, err)
	}
	return os.Rename(tmp, f.Path)
}

func runSetup(scripts []string, env []string, stop bool) error {
	for _, c := range scripts {
		cmd := exec.Command("/bin/sh", "-e", "-c", c)
		cmd.Env, cmd.Stdout, cmd.Stderr = env, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			}
			words := setupWords(firstWords(c), code)
			if !stop {
				fmt.Fprintln(out, "bento: "+words)
			}
			f := failed(launchnote.CauseSetup, words, fmt.Errorf("setup %q failed: %w", firstWords(c), err)).(*failure)
			f.note.Command, f.note.Code = firstWords(c), code
			return f
		}
	}
	return nil
}

func setupWords(command string, code int) string {
	if code > 0 {
		return fmt.Sprintf("the space's setup script stopped at %q: it ended with exit code %d.", command, code)
	}
	return fmt.Sprintf("the space's setup script couldn't run %q.", command)
}

func firstWords(s string) string {
	f := strings.Fields(s)
	if len(f) > 3 {
		f = append(f[:3], "…")
	}
	return strings.Join(f, " ")
}

func agentArgv(home, configDir string, a sandbox.BootAgent) []string {
	argv := append([]string(nil), a.Argv...)
	if len(argv) == 0 {
		program := "claude"
		if a.Kind == "codex" {
			program = "codex"
		}
		argv = []string{program}
	}
	if a.Kind == "codex" {
		if a.Resume && a.SessionID != "" && codexTranscriptExists(home, configDir, a.SessionID) {
			argv = append(argv[:1], append([]string{"resume", a.SessionID}, argv[1:]...)...)
		}
		return append(argv, a.Flags...)
	}
	switch {
	case a.SessionID != "" && a.ForkFrom != "" && !transcriptExists(home, configDir, a.SessionID):
		argv = append(argv, "--resume", a.ForkFrom, "--fork-session", "--session-id", a.SessionID)
	case a.SessionID != "" && (a.Resume || a.ForkFrom != "") && transcriptExists(home, configDir, a.SessionID):
		argv = append(argv, "--resume", a.SessionID)
	case a.SessionID != "":
		argv = append(argv, "--session-id", a.SessionID)
	}
	return append(argv, a.Flags...)
}

func mustFind(home, configDir string, a sandbox.BootAgent) error {
	if a.ForkFrom != "" && a.Kind != "codex" && a.SessionID != "" {
		if transcriptExists(home, configDir, a.SessionID) || transcriptExists(home, configDir, a.ForkFrom) {
			return nil
		}
		return failed(launchnote.CauseOther, fmt.Sprintf("claude's conversation %s, which this tab goes on with, isn't in this sandbox's home, so it can't go on here; bento starts no new one in its place", a.ForkFrom), nil)
	}
	if !a.MustResume || !a.Resume || a.SessionID == "" {
		return nil
	}
	if a.Kind == "codex" && codexTranscriptExists(home, configDir, a.SessionID) || a.Kind != "codex" && transcriptExists(home, configDir, a.SessionID) {
		return nil
	}
	name := "claude"
	if a.Kind == "codex" {
		name = "codex"
	}
	return failed(launchnote.CauseOther, fmt.Sprintf("%s's conversation %s isn't in this sandbox's home, so it can't be resumed here; bento starts no new one in its place", name, a.SessionID), nil)
}

func codexTranscriptExists(home, configDir, id string) bool {
	if configDir == "" {
		configDir = filepath.Join(home, ".codex")
	}
	for _, pattern := range []string{
		filepath.Join(configDir, "sessions", "*", "*", "*", "rollout-*-"+id+".jsonl"),
		filepath.Join(configDir, "sessions", "*", "*", "*", "rollout-*-"+id+"_*.jsonl"),
		filepath.Join(configDir, "archived_sessions", "rollout-*-"+id+".jsonl"),
	} {
		if matches, err := filepath.Glob(pattern); err == nil && len(matches) > 0 {
			return true
		}
	}
	return false
}

func transcriptExists(home, configDir, id string) bool {
	dir := configDir
	if dir == "" {
		dir = filepath.Join(home, ".claude")
	}
	return len(agent.TranscriptFiles(files.OS{}, dir, id+".jsonl")) > 0
}

func userShell(sh string, integrate bool, env []string) (argv, out []string) {
	argv = []string{sh, "-l"}
	if !integrate {
		return argv, env
	}
	if _, err := os.Stat(filepath.Join(sandbox.ShellDir, "zsh", ".zshenv")); err != nil {
		return argv, env
	}
	return userShellIn(sandbox.ShellDir, sh, env)
}

func userShellIn(dir, sh string, env []string) (argv, out []string) {
	vars := environ(env)
	st, ok := shellinteg.ForLogin(dir, sh, func(k string) string { return vars[k] })
	if !ok {
		return []string{sh, "-l"}, env
	}
	for _, kv := range st.Env {
		k, v, _ := strings.Cut(kv, "=")
		vars[k] = v
	}
	return append([]string{sh}, st.Args...), flatten(vars)
}

func loginShell() string {
	for _, s := range []string{"/bin/bash", "/bin/zsh", "/bin/sh"} {
		if _, err := os.Stat(s); err == nil {
			return s
		}
	}
	return "/bin/sh"
}

func environ(list []string) map[string]string {
	out := map[string]string{}
	for _, kv := range list {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	delete(out, "BENTO_BOOT_URL")
	return out
}

func flatten(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+m[k])
	}
	return out
}

func setupHome(home string, h sandbox.BootHome) error {
	claude := filepath.Join(home, ".claude")
	switch h.Mode {
	case "live":
		if err := os.MkdirAll(claude, 0o700); err != nil {
			return err
		}
		if h.Settings != "" {
			if err := writeFile(sandbox.BootFile{Path: filepath.Join(claude, "settings.json"), Mode: 0o600, Content: h.Settings}); err != nil {
				return err
			}
		}
		return mergeClaudeJSON(filepath.Join(home, ".claude.json"), h.ClaudeJSON)
	case "shared":
		return sharedHome(home, h, claudeJSONPatience)
	}
	return mergeClaudeJSON(filepath.Join(home, ".claude.json"), h.ClaudeJSON)
}

func mergeClaudeJSON(path, keys string) error {
	if keys == "" {
		return nil
	}
	var add map[string]json.RawMessage
	if err := json.Unmarshal([]byte(keys), &add); err != nil {
		return err
	}
	cur := map[string]json.RawMessage{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &cur)
	}
	for k, v := range add {
		if k != "projects" {
			cur[k] = v
			continue
		}
		var have, extra map[string]json.RawMessage
		_ = json.Unmarshal(cur["projects"], &have)
		_ = json.Unmarshal(v, &extra)
		if have == nil {
			have = map[string]json.RawMessage{}
		}
		for p, pv := range extra {
			have[p] = mergeObject(have[p], pv)
		}
		b, _ := json.Marshal(have)
		cur["projects"] = b
	}
	b, err := json.MarshalIndent(cur, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(sandbox.BootFile{Path: path, Mode: 0o600, Content: string(b)})
}

func mergeObject(a, b json.RawMessage) json.RawMessage {
	var x, y map[string]json.RawMessage
	_ = json.Unmarshal(a, &x)
	if json.Unmarshal(b, &y) != nil {
		return b
	}
	if x == nil {
		x = map[string]json.RawMessage{}
	}
	for k, v := range y {
		x[k] = v
	}
	out, _ := json.Marshal(x)
	return out
}

func claudeKind(kind string) bool { return agentRunner(kind) == "claude" }

func agentRunner(kind string) string {
	switch kind {
	case "codex", "opencode", sandbox.CommandAgent:
		return kind
	}
	return "claude"
}

func runCommand(argv, env []string, execute execFn) error {
	if len(argv) == 0 {
		return failed(launchnote.CauseOther, "this agent type has no command", nil)
	}
	if _, err := lookPath(argv[0], env); err != nil {
		return failed(launchnote.CauseOther, fmt.Sprintf("%s isn't installed in this sandbox: add it in the space's settings, under Tools or Packages, or use an image that has it", argv[0]), nil)
	}
	handOver()
	return execute(argv[0], argv, env)
}
