package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/pelletier/go-toml/v2"
)

func codexStoreKey(fsys files.FS, home string) string {
	if canonical, err := fsys.EvalSymlinks(home); err == nil {
		home = canonical
	}
	sum := sha256.Sum256([]byte(home))
	return "cli|" + hex.EncodeToString(sum[:])[:16]
}

func codexStore(fsys files.FS, home string) (string, error) {
	var config struct {
		Store string `toml:"cli_auth_credentials_store"`
	}
	b, err := fsys.ReadFile(filepath.Join(home, "config.toml"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "file", nil
	case err != nil:
		return "", errors.New("Codex's credential-store configuration is unavailable")
	}
	if err := toml.Unmarshal(b, &config); err != nil {
		return "", errors.New("Codex's credential-store configuration does not read")
	}
	return cmp.Or(config.Store, "file"), nil
}

var errNoCodexKeyring = errors.New("bento reads Codex's sign-in from a keyring on macOS only")

func codexSignInHere(fsys files.FS, home string, has func(account string) (bool, error)) (hidden bool, why error) {
	missing := signInMissing(core.AgentCodex.Display() + oswords.Say(" isn't signed in on this Mac"))
	inFile := func() error {
		if codexSignedIn(fsys, home) {
			return nil
		}
		return missing
	}
	store, err := codexStore(fsys, home)
	if err != nil || store != "keyring" && store != "auto" {
		return false, inFile()
	}
	found, err := has(codexStoreKey(fsys, home))
	if found && err == nil || store == "auto" && inFile() == nil {
		return false, nil
	}
	if err == nil {
		return false, missing
	}
	keeps := "keeps"
	if store == "auto" {
		keeps = "may keep"
	}
	if errors.Is(err, errNoCodexKeyring) {
		return true, signInMissing(`Codex ` + keeps + ` its sign-in in the keyring, which bento can't read on Linux. Set cli_auth_credentials_store to "file" in ` + tildeHome(fsys, filepath.Join(home, "config.toml")) + ` and sign in again`)
	}
	return true, signInMissing("Codex " + keeps + " its sign-in in the Keychain, and bento couldn't look there: " + said.Of(err))
}

func codexKeychainHas(goos string, progs Programs) func(account string) (bool, error) {
	return func(account string) (bool, error) {
		if goos != "darwin" {
			return false, errNoCodexKeyring
		}
		err := progs.Command(context.Background(), "security", "find-generic-password", "-s", "Codex Auth", "-a", account).Run()
		if exited(err) && exitCode(err) == keychainNoItem {
			return false, nil
		}
		return err == nil, err
	}
}

const keychainNoItem = 44

func (a *App) codexSignInProblem() (hidden bool, why error) {
	return codexSignInHere(a.Files, a.terminalCodexHome(), codexKeychainHas(cmp.Or(a.LocalOS, runtime.GOOS), a.programs()))
}

func readCodexStoredAuth(fsys files.FS, ctx context.Context, home string, keyring func(context.Context, string) ([]byte, error)) ([]byte, error) {
	store, err := codexStore(fsys, home)
	if err != nil {
		return nil, err
	}
	file := func() ([]byte, error) { return fsys.ReadFile(filepath.Join(home, "auth.json")) }
	switch store {
	case "file":
		return file()
	case "keyring", "auto":
		b, err := keyring(ctx, codexStoreKey(fsys, home))
		if err == nil && len(b) > 0 {
			return b, nil
		}
		if store == "auto" {
			return file()
		}
		if errors.Is(err, errNoCodexKeyring) {
			return nil, err
		}
		return nil, errors.New("Codex's selected Keychain sign-in is unavailable")
	case "ephemeral":
		return nil, errors.New("Codex's in-memory sign-in cannot be shared with bento; choose a persistent account")
	default:
		return nil, fmt.Errorf("unsupported Codex credential store %q", store)
	}
}

func readCodexKeychain(ctx context.Context, progs Programs, account string) ([]byte, error) {
	if runtime.GOOS != "darwin" {
		return nil, errNoCodexKeyring
	}
	out, err := progs.Command(ctx, "security", "find-generic-password", "-s", "Codex Auth", "-a", account, "-w").Output()
	if err != nil {
		return nil, errors.New("Codex's selected Keychain sign-in is unavailable")
	}
	return []byte(strings.TrimSpace(string(out))), nil
}
