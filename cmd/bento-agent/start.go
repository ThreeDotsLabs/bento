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

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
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

func start(kind string, e env, execute execFn) error {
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
			return err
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
	if boot.Agent.Kind == "codex" {
		path = sandbox.HelperDir + ":" + sandbox.CodexDir + ":" + path
	} else if boot.OwnClaude {
		path = sandbox.HelperDir + ":" + path
	} else {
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
			fmt.Fprintln(os.Stderr, "bento: the sudo note: "+err.Error())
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
		if boot.Agent.Kind != "codex" {
			if err := setupHome(home, boot.Home); err != nil {
				fmt.Fprintln(os.Stderr, "bento: preparing the Claude configuration: "+err.Error())
			}
		}
		if err := runSetup(boot.Setup, list); err != nil {
			return err
		}
		if boot.Agent.Kind == "codex" && boot.Agent.Controlled {
			return runCodex(boot.Agent, vars, list)
		}
		configDir := vars["CLAUDE_CONFIG_DIR"]
		if boot.Agent.Kind == "codex" {
			configDir = vars["CODEX_HOME"]
		}
		if err := mustFind(home, configDir, boot.Agent); err != nil {
			return err
		}
		argv := agentArgv(home, configDir, boot.Agent)
		if boot.Agent.Kind != "codex" {
			dir, _ := os.Getwd()
			var problem string
			if argv, problem = agent.MergeSettingsArgs(files.OS{}, dir, argv); problem != "" {
				fmt.Fprintln(os.Stderr, "bento: "+problem+": Claude Code reads one --settings, so bento's hooks aren't added and this tab won't show claude's status")
			}
		}
		return execute(argv[0], argv, list)
	case "shell":
		_ = runSetup(boot.Setup, list)
		argv := boot.Shell
		if len(argv) == 0 {
			argv, list = userShell(loginShell(), boot.ShellIntegration, list)
		}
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

func fetchBoot(url string) (sandbox.Boot, error) {
	var boot sandbox.Boot
	if url == "" {
		return boot, errors.New("BENTO_BOOT_URL is not set: bento starts this container")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	var last error
	for try := 0; try < 20; try++ {
		resp, err := client.Get(url)
		if err == nil {
			b, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && rerr == nil {
				if err := json.Unmarshal(b, &boot); err != nil {
					return boot, fmt.Errorf("reading the boot: %w", err)
				}
				return boot, nil
			}
			if resp.StatusCode == http.StatusNotFound {
				return boot, errors.New("bento doesn't know this start any more: restart the tab")
			}
			if resp.StatusCode == http.StatusServiceUnavailable && len(bytes.TrimSpace(b)) > 0 {
				return boot, errors.New(strings.TrimSpace(string(b)))
			}
			last = fmt.Errorf("bento answered %s", resp.Status)
		} else {
			last = err
		}
		time.Sleep(250 * time.Millisecond)
	}
	return boot, fmt.Errorf("can't reach bento at %s: %w", redact(url), last)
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

const SetupFailed = "The agent was not started. Fix the script in .bento/space.yml (a line that may fail says so with `|| true`), then restart the tab."

func runSetup(scripts []string, env []string) error {
	for _, c := range scripts {
		cmd := exec.Command("/bin/sh", "-e", "-c", c)
		cmd.Env, cmd.Stdout, cmd.Stderr = env, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "bento: setup %q failed: %v\n", firstWords(c), err)
			return fmt.Errorf("the setup script failed (%v). %s", err, SetupFailed)
		}
	}
	return nil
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
		return fmt.Errorf("claude's conversation %s, which this tab goes on with, isn't in this sandbox's home, so it can't go on here; bento starts no new one in its place", a.ForkFrom)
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
	return fmt.Errorf("%s's conversation %s isn't in this sandbox's home, so it can't be resumed here; bento starts no new one in its place", name, a.SessionID)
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
	m, err := filepath.Glob(filepath.Join(dir, "projects", "*", id+".jsonl"))
	return err == nil && len(m) > 0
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
	return nil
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
