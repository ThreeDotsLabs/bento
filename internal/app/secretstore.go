package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type secretStore interface {
	find(service, account string) (string, error)
	add(service, account, secret string) error
	remove(service, account string) error
	where() string
}

var errNoSecret = errors.New("no such secret")

type storeRefused struct {
	where, program, out string
	err                 error
}

func (e *storeRefused) Error() string { return e.where + " refused it: " + strings.TrimSpace(e.out) }
func (e *storeRefused) Unwrap() error { return e.err }

func (e *storeRefused) words() string {
	s := upperFirst(e.where) + " refused it."
	if p := e.programSaid(); p != "" {
		return s + " " + p
	}
	return s
}

func (e *storeRefused) programSaid() string {
	if line := strings.TrimPrefix(said.Why(e.out), e.program+": "); line != "" {
		return e.program + " said: " + line
	}
	return said.Nothing(e.program, e.err)
}

func secretFailed(sentence string, err error) string {
	var refused *storeRefused
	var by interface {
		Program() string
		KeptOutput() string
	}
	if !errors.As(err, &refused) && errors.As(err, &by) {
		refused = &storeRefused{program: by.Program(), out: by.KeptOutput()}
		if u, ok := by.(interface{ Unwrap() error }); ok {
			refused.err = u.Unwrap()
		}
	}
	if refused != nil {
		if p := refused.programSaid(); p != "" {
			return sentence + ". " + p
		}
		return sentence + "."
	}
	return sentence + ". " + wordsSentence(said.Of(pathless(err)))
}

func gitHubTokenNotSaved(err error) error {
	return secretFailedErr("Signed in, but the token could not be saved", err)
}

func secretFailedErr(sentence string, err error) error {
	return sentenceErr{text: secretFailed(sentence, err), err: err}
}

func (a *App) secrets() secretStore {
	a.secretsOnce.Do(func() {
		a.secretStore = systemSecrets(runtime.GOOS, a.programs(), a.Files)
	})
	return a.secretStore
}

type keychainStore struct{ progs Programs }

func (k keychainStore) find(service, account string) (string, error) {
	args := []string{"find-generic-password", "-s", service}
	if account != "" {
		args = append(args, "-a", account)
	}
	out, _, err := k.progs.Spawn(spawn.Cmd{Path: "security", Args: append(args, "-w")})
	if err != nil {
		return "", errNoSecret
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (k keychainStore) add(service, account, secret string) error {
	args, stdin, err := keychainAddCommand(service, account, secret)
	if err != nil {
		return err
	}
	cmd := k.progs.Command(context.Background(), "security", args...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		return &storeRefused{where: "the Keychain", program: "security", out: string(out), err: err}
	}
	return nil
}

func (k keychainStore) remove(service, account string) error {
	args := []string{"delete-generic-password", "-s", service}
	if account != "" {
		args = append(args, "-a", account)
	}
	err := k.progs.Command(context.Background(), "security", args...).Run()
	if exited(err) {
		return nil
	}
	return err
}

func (keychainStore) where() string { return "Keychain" }

type keyringStore struct {
	progs Programs
	name  string
}

func (k keyringStore) find(service, account string) (string, error) {
	out, _, err := k.progs.Spawn(spawn.Cmd{Path: "secret-tool", Args: []string{"lookup", "service", service, "account", account}})
	if err != nil {
		return "", errNoSecret
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (k keyringStore) add(service, account, secret string) error {
	label := "bento: " + service
	if account != "" {
		label += " (" + account + ")"
	}
	cmd := k.progs.Command(context.Background(), "secret-tool", "store", "--label="+label, "service", service, "account", account)
	cmd.Stdin = strings.NewReader(secret)
	if out, err := cmd.CombinedOutput(); err != nil {
		return &storeRefused{where: k.name, program: "secret-tool", out: string(out), err: err}
	}
	return nil
}

func (k keyringStore) remove(service, account string) error {
	err := k.progs.Command(context.Background(), "secret-tool", "clear", "service", service, "account", account).Run()
	if exited(err) {
		return nil
	}
	return err
}

func (k keyringStore) where() string { return k.name }

type fileStore struct {
	fsys files.FS
	path string
	mu   *sync.Mutex
}

func (f fileStore) read() (map[string]string, error) {
	st, err := f.fsys.Stat(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if st.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s can be read by others (%v): bento uses it only once it is 0600", f.path, st.Mode().Perm())
	}
	b, err := f.fsys.ReadFile(f.path)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", f.path, err)
	}
	return m, nil
}

func (f fileStore) write(m map[string]string) error {
	if err := f.fsys.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return f.fsys.WriteFile(f.path, b, 0o600)
}

func secretKey(service, account string) string { return service + "\x00" + account }

func (f fileStore) find(service, account string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.read()
	if err != nil {
		return "", err
	}
	v, ok := m[secretKey(service, account)]
	if !ok {
		return "", errNoSecret
	}
	return v, nil
}

func (f fileStore) add(service, account, secret string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.read()
	if err != nil {
		return err
	}
	m[secretKey(service, account)] = secret
	return f.write(m)
}

func (f fileStore) remove(service, account string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.read()
	if err != nil {
		return err
	}
	if _, ok := m[secretKey(service, account)]; !ok {
		return nil
	}
	delete(m, secretKey(service, account))
	return f.write(m)
}

func (f fileStore) where() string { return f.path }

type absentKeyring struct{ name string }

func (k absentKeyring) err() error {
	return fmt.Errorf("%s isn't running in this session: bento keeps its secrets there", k.name)
}
func (k absentKeyring) find(string, string) (string, error) { return "", k.err() }
func (k absentKeyring) add(string, string, string) error    { return k.err() }
func (k absentKeyring) remove(string, string) error         { return k.err() }
func (k absentKeyring) where() string                       { return k.name }

func systemSecrets(goos string, progs Programs, fsys files.FS) secretStore {
	if goos == "darwin" {
		return keychainStore{progs: progs}
	}
	home, _ := fsys.UserHomeDir()
	dir := filepath.Join(home, ".local", "share", "bento")
	file := fileStore{fsys: fsys, path: filepath.Join(dir, "secrets.json"), mu: &sync.Mutex{}}
	marker := filepath.Join(dir, "secrets-in-keyring")
	keyring := keyringStore{progs: progs, name: oswords.Keyring()}
	if keyringAnswers(progs) {
		moveIntoKeyring(file, keyring)
		_ = fsys.MkdirAll(dir, 0o700)
		_ = fsys.WriteFile(marker, []byte(keyring.name+"\n"), 0o600)
		return keyring
	}
	if _, err := fsys.Stat(marker); err == nil {
		return absentKeyring{name: keyring.name}
	}
	return file
}

func keyringAnswers(progs Programs) bool {
	err := progs.Command(context.Background(), "secret-tool", "lookup", "service", "bento", "account", "probe").Run()
	var exit interface{ ExitCode() int }
	return err == nil || errors.As(err, &exit) && exit.ExitCode() == 1
}

func moveIntoKeyring(file fileStore, keyring secretStore) {
	m, err := file.read()
	if err != nil || len(m) == 0 {
		return
	}
	for k, v := range m {
		service, account, _ := strings.Cut(k, "\x00")
		if keyring.add(service, account, v) != nil {
			return
		}
	}
	_ = file.fsys.Remove(file.path)
}
