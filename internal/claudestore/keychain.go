package claudestore

import (
	"errors"
	"os/exec"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
)

type Security struct {
	Run func(spawn.Cmd) (stdout, stderr []byte, err error)
}

func (s Security) Find(account, service string) Found {
	out, stderr, err := s.Run(spawn.Cmd{Path: "security", Args: []string{"find-generic-password", "-a", account, "-w", "-s", service}})
	if err == nil {
		return Found{Secret: out, Stderr: stderr}
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return Found{Stderr: stderr, Code: exit.ExitCode()}
	}
	return Found{Stderr: stderr, Code: -1, Err: err}
}

type Fake struct {
	mu    sync.Mutex
	items map[[2]string]string
	fail  *Found
	asked [][2]string
}

func NewFake() *Fake { return &Fake{items: map[[2]string]string{}} }

func (f *Fake) Find(account, service string) Found {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, [2]string{account, service})
	if f.fail != nil {
		return *f.fail
	}
	v, ok := f.items[[2]string{account, service}]
	if !ok {
		return Found{Stderr: []byte("security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.\n"), Code: CodeNoItem}
	}
	return Found{Secret: []byte(v + "\n")}
}

func (f *Fake) Put(account, service, secret string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[[2]string{account, service}] = secret
}

func (f *Fake) Delete(account, service string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.items, [2]string{account, service})
}

func (f *Fake) Login(env Env, credentials string) {
	f.Put(Account(env), Service(env), credentials)
}

func (f *Fake) Lock() {
	f.Failing(Found{Stderr: []byte("security: SecKeychainSearchCopyNext: User interaction is not allowed.\n"), Code: CodeInteractionNotAllowed})
}

func (f *Fake) Failing(found Found) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if found.Code == 0 && found.Err == nil {
		f.fail = nil
		return
	}
	f.fail = &found
}

func (f *Fake) Asked() [][2]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][2]string(nil), f.asked...)
}
