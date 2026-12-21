package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/hookevent"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

func post(base, event string, in io.Reader) {
	toBento(func() error { return ensureForward(os.Getenv) }, func() {
		body, _ := io.ReadAll(io.LimitReader(in, 1<<20))
		if !postHook(base, event, bytes.NewReader(body), os.Stdout, os.Getenv("BENTO_AGENT") == "codex") && event == hookevent.UserPromptSubmit {
			sendLate(body)
		}
	})
}

func statusLine(base string, l statusline.Line, in io.Reader, out io.Writer) {
	home, _ := os.UserHomeDir()
	statusline.Run{
		Line: l, Home: home, Shell: spawn.Shell("/bin/sh", os.Environ()), Stat: os.Stat, LookPath: exec.LookPath,
		Report: func(body []byte, out io.Writer) {
			toBento(func() error { return ensureForward(os.Getenv) }, func() {
				postHook(base, "statusline", bytes.NewReader(body), out, false)
			})
		},
	}.Do(in, out)
}

func toBento(ensure func() error, ask func()) {
	_ = ensure()
	ask()
}

var (
	hookWait = 2 * time.Second
	lateWait = 30 * time.Second
)

func postHook(base, event string, in io.Reader, out io.Writer, codex bool) bool {
	body, _ := io.ReadAll(io.LimitReader(in, 1<<20))
	deny := func() {
		if codex && event == "PreToolUse" {
			_, _ = io.WriteString(out, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"bento could not check this tool's permissions; reconnect bento and try again"}}`)
		}
	}
	if base == "" {
		deny()
		return true
	}
	timeout := hookWait
	switch {
	case event == "PermissionRequest" || (codex && event == "PreToolUse"):
		timeout = 24 * time.Hour
	case event == hookevent.PromptLate:
		timeout = lateWait
	}
	c := &http.Client{Timeout: timeout}
	resp, err := c.Post(base+"/"+event, "application/json", bytes.NewReader(body))
	if err != nil {
		deny()
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		reply, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if err != nil || (codex && event == "PreToolUse" && len(bytes.TrimSpace(reply)) > 0 && !json.Valid(reply)) {
			deny()
			return true
		}
		_, _ = out.Write(reply)
	} else {
		deny()
	}
	return true
}

var sendLate = func(body []byte) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "hook", hookevent.PromptLate)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	if cmd.Start() != nil {
		return
	}
	_, _ = stdin.Write(body)
	_ = stdin.Close()
	_ = cmd.Process.Release()
}

func checkHooks(base string) error {
	if base == "" {
		return fmt.Errorf("no BENTO_HOOK_URL: this agent was not started by bento")
	}
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Post(base+"/"+hookevent.Check, "application/json", strings.NewReader("{}"))
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("bento didn't answer: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bento refused it (%d): this tab's hooks token isn't bento's any more", resp.StatusCode)
	}
	return nil
}

func fetchKey(base string, out io.Writer) error {
	if base == "" {
		return fmt.Errorf("no BENTO_HOOK_URL: this agent was not started by bento")
	}
	c := &http.Client{Timeout: 25 * time.Second}
	resp, err := c.Get(base + "/key")
	if err != nil {
		return fmt.Errorf("bento didn't answer for the key: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("no key for this account: %s", strings.TrimSpace(string(body)))
	}
	_, err = out.Write(body)
	return err
}

func whoami(w io.Writer) error {
	u, err := user.Current()
	if err != nil {
		return whoamiFailed(err, os.Getuid(), user.LookupId)
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	musl := false
	for _, p := range []string{"/lib/ld-musl-aarch64.so.1", "/lib/ld-musl-x86_64.so.1"} {
		if _, err := os.Stat(p); err == nil {
			musl = true
		}
	}
	return json.NewEncoder(w).Encode(sandbox.Whoami{User: u.Username, UID: uid, GID: gid, Home: u.HomeDir, Musl: musl, Arch: runtime.GOARCH})
}

func whoamiFailed(err error, uid int, lookup func(uid string) (*user.User, error)) error {
	var unknown user.UnknownUserIdError
	if _, lerr := lookup(strconv.Itoa(uid)); errors.As(lerr, &unknown) {
		return fmt.Errorf("the image has no user with uid %d in /etc/passwd", uid)
	}
	return err
}

func prepare(args []string) error {
	uid, gid := -1, -1
	var own, dirs, files, copies []string
	for i := 0; i < len(args); i++ {
		if i+1 >= len(args) {
			return fmt.Errorf("%s needs a value", args[i])
		}
		v := args[i+1]
		switch args[i] {
		case "--uid":
			uid, _ = strconv.Atoi(v)
		case "--gid":
			gid, _ = strconv.Atoi(v)
		case "--own":
			own = append(own, v)
		case "--dir":
			dirs = append(dirs, v)
		case "--file":
			files = append(files, v)
		case "--copy":
			copies = append(copies, v)
		default:
			return fmt.Errorf("unknown flag %s", args[i])
		}
		i++
	}
	if uid < 0 || gid < 0 {
		return errors.New("prepare needs --uid and --gid")
	}
	for _, p := range own {
		if st, err := os.Stat(p); err == nil {
			if s, ok := st.Sys().(*syscall.Stat_t); ok && s.Uid == 0 {
				if err := os.Chown(p, uid, gid); err != nil {
					return err
				}
			}
		}
	}
	for _, c := range copies {
		from, to, ok := strings.Cut(c, ":")
		if !ok {
			return fmt.Errorf("--copy %s: want from:to", c)
		}
		if err := copyTree(from, to, uid, gid, nil); err != nil {
			return err
		}
	}
	for _, d := range dirs {
		if err := mkdirOwned(d, uid, gid); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err := mkdirOwned(filepath.Dir(f), uid, gid); err != nil {
			return err
		}
		if _, err := os.Stat(f); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(f, nil, 0o600); err != nil {
				return err
			}
			if err := os.Chown(f, uid, gid); err != nil {
				return err
			}
		}
	}
	return nil
}

func mkdirOwned(dir string, uid, gid int) error {
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		if s, ok := st.Sys().(*syscall.Stat_t); ok && s.Uid == 0 && uid != 0 {
			return os.Chown(dir, uid, gid)
		}
		return nil
	}
	if err := mkdirOwned(filepath.Dir(dir), uid, gid); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return os.Chown(dir, uid, gid)
}

func copyTree(from, to string, uid, gid int, skip map[string]bool) error {
	return filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(from, p)
		if skip[rel] {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		dst := filepath.Join(to, rel)
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return nil
			}
			_ = os.Remove(dst)
			if err := os.Symlink(target, dst); err != nil {
				return nil
			}
		case info.IsDir():
			if err := os.MkdirAll(dst, info.Mode().Perm()|0o700); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			if err := os.WriteFile(dst, b, info.Mode().Perm()); err != nil {
				return err
			}
		default:
			return nil
		}
		if uid >= 0 {
			_ = os.Lchown(dst, uid, gid)
		}
		return nil
	})
}

func sharedHome(home string, h sandbox.BootHome, patience time.Duration) error {
	claude := filepath.Join(home, ".claude")
	host := filepath.Join(home, ".claude-host")
	lock, err := os.OpenFile(filepath.Join(claude, ".entrypoint.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	settings := filepath.Join(claude, "settings.json")
	if _, err := os.Stat(settings); errors.Is(err, os.ErrNotExist) {
		if st, err := os.Stat(host); err == nil && st.IsDir() {
			if err := copyTree(host, claude, -1, -1, map[string]bool{".credentials.json": true}); err != nil {
				return err
			}
		}
	}
	defaults, _ := os.ReadFile("/etc/claude-defaults.json")
	current, _ := os.ReadFile(settings)
	merged, err := mergeSettings(defaults, current, h.StripHooks)
	if err != nil {
		return err
	}
	if merged != nil {
		if err := writeFile(sandbox.BootFile{Path: settings, Mode: 0o600, Content: string(merged)}); err != nil {
			return err
		}
	}
	_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	target := filepath.Join(home, ".claude.json")
	b, err := readJSON(filepath.Join(home, ".claude.json.host"), patience)
	switch {
	case err == nil:
		if err := writeFile(sandbox.BootFile{Path: target, Mode: 0o600, Content: string(b)}); err != nil {
			return err
		}
	case !errors.Is(err, os.ErrNotExist):
		warn(launchnote.WarnClaudeJSON, err)
	}
	if err := mergeClaudeJSON(target, h.ClaudeJSON); err != nil {
		return err
	}
	return mergeClaudeJSON(target, `{"tipsHistory":{"terminal-setup":99999999}}`+"\n")
}

const claudeJSONPatience = 2 * time.Second

func readJSON(path string, patience time.Duration) ([]byte, error) {
	deadline := time.Now().Add(patience)
	for {
		b, err := os.ReadFile(path)
		if err == nil && !json.Valid(b) {
			err = errors.New("not whole JSON")
		}
		if err == nil || errors.Is(err, os.ErrNotExist) || time.Now().After(deadline) {
			return b, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func mergeSettings(defaults, settings []byte, strip string) ([]byte, error) {
	if len(defaults) == 0 && len(settings) == 0 {
		return nil, nil
	}
	var d, s map[string]any
	if len(defaults) > 0 {
		if err := json.Unmarshal(defaults, &d); err != nil {
			return nil, fmt.Errorf("/etc/claude-defaults.json: %w", err)
		}
	}
	if len(settings) > 0 {
		if err := json.Unmarshal(settings, &s); err != nil {
			return nil, fmt.Errorf("settings.json: %w", err)
		}
	}
	m := deepMerge(d, s)
	if strip != "" {
		stripHooks(m, strip)
	}
	return json.MarshalIndent(m, "", "  ")
}

func deepMerge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		if bm, ok := v.(map[string]any); ok {
			if am, ok := out[k].(map[string]any); ok {
				out[k] = deepMerge(am, bm)
				continue
			}
		}
		out[k] = v
	}
	return out
}

func stripHooks(m map[string]any, strip string) {
	hooks, ok := m["hooks"].(map[string]any)
	if !ok {
		return
	}
	for event, v := range hooks {
		groups, _ := v.([]any)
		var keep []any
		for _, g := range groups {
			gm, ok := g.(map[string]any)
			if !ok {
				continue
			}
			list, _ := gm["hooks"].([]any)
			var kept []any
			for _, h := range list {
				hm, _ := h.(map[string]any)
				cmd, _ := hm["command"].(string)
				if !strings.Contains(cmd, strip) {
					kept = append(kept, h)
				}
			}
			if len(kept) > 0 {
				gm["hooks"] = kept
				keep = append(keep, gm)
			}
		}
		if len(keep) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = keep
		}
	}
}

func copyOut(base string, in io.Reader, stderr io.Writer) int {
	if base == "" {
		return nothingCopied(stderr, "this agent wasn't started by bento.")
	}
	body, err := io.ReadAll(io.LimitReader(in, 1<<20))
	if err != nil {
		return nothingCopied(stderr, "it couldn't be read ("+said.Of(err)+").")
	}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Post(base+"/clipboard", "application/json", bytes.NewReader(body))
	if err != nil {
		return nothingCopied(stderr, "bento didn't take it ("+said.Of(err)+").")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nothingCopied(stderr, fmt.Sprintf("bento didn't take it (it answered %d).", resp.StatusCode))
	}
	return 0
}

func nothingCopied(stderr io.Writer, why string) int {
	_, _ = fmt.Fprintln(stderr, "Nothing was copied: "+why)
	return 1
}

func clipboard(name string, args []string) int {
	joined := " " + strings.Join(args, " ") + " "
	in := name == "wl-copy" || name == "pbcopy" || strings.Contains(joined, " -i ") || strings.Contains(joined, " --input ") ||
		(name == "xclip" && !strings.Contains(joined, " -o ") && !strings.Contains(joined, " -out "))
	if name == "xsel" {
		in = strings.Contains(joined, " -i ") || strings.Contains(joined, " --input ")
	}
	if in {
		return copyOut(os.Getenv("BENTO_HOOK_URL"), os.Stdin, os.Stderr)
	}
	image := filepath.Join(sandbox.PasteDir, "latest.png")
	fresh := false
	if st, err := os.Stat(image); err == nil && time.Since(st.ModTime()) < 2*time.Minute {
		fresh = true
	}
	switch {
	case strings.Contains(joined, "TARGETS") || strings.Contains(joined, "--list-types") || strings.Contains(joined, " -l "):
		if fresh {
			fmt.Println("image/png")
			return 0
		}
		fmt.Println("text/plain")
		return 0
	case strings.Contains(joined, "image/"):
		if !fresh {
			return 1
		}
		b, err := os.ReadFile(image)
		if err != nil {
			return 1
		}
		_, _ = os.Stdout.Write(b)
		return 0
	}
	return 1
}

func printGID(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("no owner")
	}
	fmt.Println(s.Gid)
	return nil
}
