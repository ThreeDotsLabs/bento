package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/codexbin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/pelletier/go-toml/v2"
)

func (s *sandboxStart) agentKind() core.AgentKind {
	if s.provider != "" {
		return s.provider
	}
	return core.AgentKindOf(s.command)
}

func (a *App) macCodexControlDir(s *sandboxStart) (string, error) {
	sum := sha256.Sum256([]byte(a.sandboxCache() + "\x00" + string(s.sp.ID)))
	dir := filepath.Join("/tmp", fmt.Sprintf("bento-control-%x", sum[:8]))
	if err := a.Files.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return "", err
	}
	st, err := a.Files.Lstat(dir)
	if err != nil {
		return "", err
	}
	owner, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0o077 != 0 || !ok || owner.Uid != uint32(os.Getuid()) {
		return "", fmt.Errorf("Codex's control directory is not a private folder owned by you: %s", dir)
	}
	return dir, nil
}

func (a *App) codexState(s *sandboxStart) string { return a.codexStateOf(s.sp.ID, s.sb.Home) }

func (a *App) codexStateOf(spaceID core.ID, home core.HomeMode) string {
	key := string(spaceID)
	if home == core.HomeShared {
		key = "shared"
	}
	return filepath.Join(a.sandboxCache(), "codex-state", key)
}

func codexConfig(fsys files.FS, home, dir string, mode core.HomeMode, swapped map[string]bool) ([]sandbox.HomeEntry, error) {
	if err := fsys.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	settings := map[string]any{}
	var entries []sandbox.HomeEntry
	if mode != core.HomeNone {
		if b, err := fsys.ReadFile(filepath.Join(home, "config.toml")); err == nil {
			if err := toml.Unmarshal(b, &settings); err != nil {
				return nil, fmt.Errorf("reading Codex configuration: %w", err)
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		profiles, err := fsys.Glob(filepath.Join(home, "*.config.toml"))
		if err != nil {
			return nil, err
		}
		for _, path := range profiles {
			data, err := fsys.ReadFile(path)
			if err != nil {
				return nil, err
			}
			profile := map[string]any{}
			if err := toml.Unmarshal(data, &profile); err != nil {
				return nil, fmt.Errorf("reading Codex's %s: %w", filepath.Base(path), err)
			}
			stripCodexModelAuth(profile)
			data, err = toml.Marshal(profile)
			if err != nil {
				return nil, err
			}
			data, err = agent.MCPKindOf(core.AgentCodex).Swap(data, "", swapped)
			if err != nil {
				return nil, err
			}
			if err := replaceNoFollow(fsys, filepath.Join(dir, filepath.Base(path)), data); err != nil {
				return nil, err
			}
		}
		for _, name := range inspect.CodexNames {
			path := filepath.Join(home, name)
			if st, err := fsys.Stat(path); err == nil {
				e := sandbox.HomeEntry{Name: name, Source: path, Dir: st.IsDir()}
				if e.Dir {
					e.Links = inspect.Links(fsys, path)
				}
				entries = append(entries, e)
			}
		}
	}
	stripCodexModelAuth(settings)
	b, err := toml.Marshal(settings)
	if err != nil {
		return nil, err
	}
	b, err = agent.MCPKindOf(core.AgentCodex).Swap(b, "", swapped)
	if err != nil {
		return nil, err
	}
	if err := replaceNoFollow(fsys, filepath.Join(dir, "config.toml"), b); err != nil {
		return nil, err
	}
	return entries, nil
}

func stripCodexModelAuth(settings map[string]any) {
	for _, key := range []string{"model_providers", "model_provider", "cli_auth_credentials_store", "hooks"} {
		delete(settings, key)
	}
	for _, value := range settings {
		if nested, ok := value.(map[string]any); ok {
			stripCodexModelAuth(nested)
		}
	}
}

func (a *App) codexForSandbox(ctx context.Context, who sandbox.Whoami, update func(func(*core.PaneSandbox))) (dir, version string, err error) {
	version = a.Sandbox.CodexVersion
	if version == "" {
		out, e := a.programs().Command(ctx, agent.ResolveCodex(a.Files), "--version").Output()
		if e != nil {
			return "", "", fmt.Errorf("asking your Mac's Codex version: %w", e)
		}
		version = codexbin.ParseVersion(string(out))
	}
	platform, err := codexbin.Platform(who.Arch)
	if err != nil {
		return "", version, err
	}
	store := a.Sandbox.Codex
	store.Files = a.Files
	if store.Dir == "" {
		store.Dir = filepath.Join(a.sandboxCache(), "codex")
	}
	dir, err = once(&a.sbx.flight, "codex:"+version+":"+platform, func() (string, error) {
		return store.Ensure(ctx, version, platform, func(done, total int64) {
			if total > 0 {
				update(func(p *core.PaneSandbox) {
					p.Progress = fmt.Sprintf("Downloading Codex %s for Linux · %d%%", version, done*100/total)
				})
			}
		})
	})
	return dir, version, err
}

func codexEnvWithoutHome(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, "CODEX_HOME=") {
			out = append(out, kv)
		}
	}
	return out
}
