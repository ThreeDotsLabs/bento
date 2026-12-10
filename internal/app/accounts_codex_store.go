package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/pelletier/go-toml/v2"
)

func codexStoreKey(fsys files.FS, home string) string {
	if canonical, err := fsys.EvalSymlinks(home); err == nil {
		home = canonical
	}
	sum := sha256.Sum256([]byte(home))
	return "cli|" + hex.EncodeToString(sum[:])[:16]
}

func readCodexStoredAuth(fsys files.FS, ctx context.Context, home string, keyring func(context.Context, string) ([]byte, error)) ([]byte, error) {
	var config struct {
		Store string `toml:"cli_auth_credentials_store"`
	}
	if b, err := fsys.ReadFile(filepath.Join(home, "config.toml")); err == nil {
		if err := toml.Unmarshal(b, &config); err != nil {
			return nil, errors.New("Codex's credential-store configuration does not read")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("Codex's credential-store configuration is unavailable")
	}
	file := func() ([]byte, error) { return fsys.ReadFile(filepath.Join(home, "auth.json")) }
	switch config.Store {
	case "", "file":
		return file()
	case "keyring", "auto":
		b, err := keyring(ctx, codexStoreKey(fsys, home))
		if err == nil && len(b) > 0 {
			return b, nil
		}
		if config.Store == "auto" {
			return file()
		}
		return nil, errors.New("Codex's selected Keychain sign-in is unavailable")
	case "ephemeral":
		return nil, errors.New("Codex's in-memory sign-in cannot be shared with bento; choose a persistent account")
	default:
		return nil, fmt.Errorf("unsupported Codex credential store %q", config.Store)
	}
}

func readCodexKeychain(ctx context.Context, progs Programs, account string) ([]byte, error) {
	if runtime.GOOS != "darwin" {
		return nil, errors.New("Codex Keychain access is available on macOS")
	}
	out, err := progs.Command(ctx, "security", "find-generic-password", "-s", "Codex Auth", "-a", account, "-w").Output()
	if err != nil {
		return nil, errors.New("Codex's selected Keychain sign-in is unavailable")
	}
	return []byte(strings.TrimSpace(string(out))), nil
}
