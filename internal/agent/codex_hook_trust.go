package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (b *CodexBackend) hookTrustRequest(method string, raw json.RawMessage) map[string]string {
	if method != "config/batchWrite" {
		return nil
	}
	b.mu.Lock()
	l := b.pane
	b.mu.Unlock()
	if l.Restricted || l.SourceConfigHome == "" || l.PrivateCodexHome == "" || filepath.Clean(l.SourceConfigHome) == filepath.Clean(l.PrivateCodexHome) {
		return nil
	}
	return codexHookTrustRequest(raw)
}

func (b *CodexBackend) finishHookTrust(original codexForward, response map[string]json.RawMessage) {
	crash.Go("saving Codex's approved hook trust", func() {
		b.mu.Lock()
		l := b.pane
		var env []string
		if b.cmd != nil {
			env = append([]string(nil), b.cmd.Env...)
		}
		b.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := b.keepHookTrust(ctx, l, env, original.HookTrust); err != nil {
			delete(response, "result")
			response["error"], _ = json.Marshal(map[string]any{"code": -32603, "message": fmt.Sprintf("hooks are trusted for this session, but bento couldn't save their trust in %s for future sessions: %v; correct the source configuration and restart the agent to review them again", CodexConfigPath(l.SourceConfigHome), err)})
		}
		data, _ := json.Marshal(response)
		_ = b.writeFrontend(original.Owner, data)
	})
}

func codexHookTrustRequest(raw json.RawMessage) map[string]string {
	var p struct {
		Edits []struct {
			KeyPath, MergeStrategy string
			Value                  map[string]json.RawMessage
		}
	}
	if json.Unmarshal(raw, &p) != nil {
		return nil
	}
	trust := map[string]string{}
	for _, edit := range p.Edits {
		if edit.KeyPath != "hooks.state" || edit.MergeStrategy != "upsert" {
			continue
		}
		for key, raw := range edit.Value {
			var state map[string]json.RawMessage
			if json.Unmarshal(raw, &state) != nil || len(state) != 1 {
				continue
			}
			var hash string
			if json.Unmarshal(state["trusted_hash"], &hash) == nil && hash != "" {
				trust[key] = hash
			}
		}
	}
	return trust
}

type codexListedHook struct {
	Key, CurrentHash string
	IsManaged        bool
}
type codexHookList struct {
	Data []struct{ Hooks []codexListedHook }
}
type codexConfigCall func(context.Context, string, any, any) error

func (b *CodexBackend) keepHookTrust(ctx context.Context, l Launch, env []string, trust map[string]string) error {
	var runtime codexHookList
	if err := b.Call(ctx, "hooks/list", map[string]any{"cwds": []string{l.Dir}}, &runtime); err != nil {
		return err
	}
	approved, err := codexApprovedHookTrust(l, runtime, trust)
	if err != nil {
		return err
	}
	if len(approved) == 0 {
		return nil
	}
	return withCodexTrustLock(ctx, l.Files, l.SourceConfigHome, func() error {
		return withCodexConfig(ctx, l, env, func(call codexConfigCall) error {
			return saveCodexHookTrust(ctx, call, l.Files, l.Dir, approved)
		})
	})
}

func codexApprovedHookTrust(l Launch, listing codexHookList, trust map[string]string) (map[string]string, error) {
	approved := map[string]string{}
	seen := map[string]bool{}
	for _, data := range listing.Data {
		for _, hook := range data.Hooks {
			hash, ok := trust[hook.Key]
			if !ok {
				continue
			}
			seen[hook.Key] = true
			if hook.IsManaged || hash != hook.CurrentHash {
				return nil, errors.New("a reviewed hook changed; review it again")
			}
			key, err := codexSourceHookKey(l.Files, hook.Key, l.PrivateCodexHome, l.SourceConfigHome)
			if err != nil {
				return nil, err
			}
			if strings.HasPrefix(key, codexSessionFlagsSource+":") {
				continue
			}
			approved[key] = hash
		}
	}
	if len(seen) != len(trust) {
		return nil, errors.New("a reviewed hook is no longer present; review it again")
	}
	return approved, nil
}

func codexSourceHookKey(fsys files.FS, key, private, source string) (string, error) {
	at := len(key)
	for range 3 {
		next := strings.LastIndex(key[:at], ":")
		if next < 0 {
			return "", errors.New("Codex returned an invalid hook key")
		}
		at = next
	}
	path, suffix := key[:at], key[at:]
	canonical := func(p string) string {
		if !filepath.IsAbs(p) {
			return p
		}
		if v, err := fsys.EvalSymlinks(p); err == nil {
			return v
		}
		return filepath.Clean(p)
	}
	private = canonical(private)
	path = canonical(path)
	if private != "." && filepath.Dir(path) == private {
		name := filepath.Base(path)
		if name != "config.toml" && name != "hooks.json" && !strings.HasSuffix(name, ".config.toml") {
			return "", errors.New("the reviewed hook isn't from a copied Codex configuration")
		}
		path = canonical(filepath.Join(source, name))
	}
	return path + suffix, nil
}

func saveCodexHookTrust(ctx context.Context, call codexConfigCall, fsys files.FS, cwd string, approved map[string]string) error {
	var source codexHookList
	if err := call(ctx, "hooks/list", map[string]any{"cwds": []string{cwd}}, &source); err != nil {
		return err
	}
	remaining := make(map[string]string, len(approved))
	for k, v := range approved {
		remaining[k] = v
	}
	validated := map[string]string{}
	for _, data := range source.Data {
		for _, hook := range data.Hooks {
			key, err := codexSourceHookKey(fsys, hook.Key, "", "")
			if err != nil {
				return err
			}
			if hash, ok := remaining[key]; ok && hash == hook.CurrentHash && !hook.IsManaged {
				delete(remaining, key)
				validated[hook.Key] = hash
			}
		}
	}
	if len(remaining) > 0 {
		return errors.New("the source hooks differ from the reviewed copy; restart the agent and review them again")
	}
	var config struct {
		Layers []struct {
			Name    struct{ Type string }
			Version string
		}
	}
	if err := call(ctx, "config/read", map[string]any{"includeLayers": true, "cwd": cwd}, &config); err != nil {
		return err
	}
	params := map[string]any{"reloadUserConfig": false}
	for _, layer := range config.Layers {
		if layer.Name.Type == "user" {
			params["expectedVersion"] = layer.Version
		}
	}
	var edits []any
	for key, hash := range validated {
		edits = append(edits, map[string]any{"keyPath": "hooks.state." + tomlString(key), "value": map[string]any{"trusted_hash": hash}, "mergeStrategy": "upsert"})
	}
	params["edits"] = edits
	return call(ctx, "config/batchWrite", params, nil)
}

var codexTrustMu sync.Mutex

func withCodexTrustLock(ctx context.Context, fsys files.FS, home string, write func() error) error {
	lock, err := fsys.OpenFile(filepath.Join(home, ".bento-hook-trust.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	info, err := lock.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return errors.New("Codex's hook trust lock is not a private regular file")
	}
	if f, ok := lock.(interface{ Fd() uintptr }); ok {
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				break
			}
			if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
		}
		defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	} else {
		codexTrustMu.Lock()
		defer codexTrustMu.Unlock()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return write()
}

func withCodexConfig(ctx context.Context, l Launch, env []string, use func(codexConfigCall) error) error {
	program := l.Command
	if program == "codex" {
		program = ResolveCodex(l.Files)
	}
	cmd := exec.CommandContext(ctx, program, "app-server")
	cmd.Dir = l.Dir
	cmd.Env = replaceEnv(env, "CODEX_HOME", l.SourceConfigHome)
	cmd.Stderr = io.Discard
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("opening Codex's source configuration: %w", err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	encoder, decoder := json.NewEncoder(in), json.NewDecoder(io.LimitReader(out, 16<<20))
	id := 0
	call := func(_ context.Context, method string, params, result any) error {
		id++
		if err := encoder.Encode(map[string]any{"id": id, "method": method, "params": params}); err != nil {
			return err
		}
		for {
			var response codexRPC
			if err := decoder.Decode(&response); err != nil {
				return fmt.Errorf("reading Codex's configuration response: %w", err)
			}
			if string(response.ID) != fmt.Sprint(id) {
				continue
			}
			if response.Error != nil {
				return fmt.Errorf("Codex %s: %s", method, response.Error.Message)
			}
			if result != nil {
				return json.Unmarshal(response.Result, result)
			}
			return nil
		}
	}
	if err := call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "bento-hook-trust", "version": "1"}, "capabilities": map[string]bool{"experimentalApi": true}}, nil); err != nil {
		return err
	}
	if err := encoder.Encode(map[string]any{"method": "initialized"}); err != nil {
		return err
	}
	return use(call)
}
