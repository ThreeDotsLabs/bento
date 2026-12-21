package agentinit

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ControlDir     = "/tmp/bento-opencode"
	ControlSocket  = ControlDir + "/control.sock"
	PortFile       = ControlDir + "/port"
	ControlCommand = "opencode-control"
)

var held struct {
	mu  sync.Mutex
	srv *Served
}

type BoxOpencode struct {
	Program    string
	Env        []string
	Dir        string
	Settings   string
	Keyless    string
	Carried    string
	ScreenArgs []string
	Wait       time.Duration
	Run        func(path string, argv, env []string) error
}

const TypedCommand = "opencode-typed"

const KeylessEnv = "BENTO_OPENCODE_SETTINGS"

func (b BoxOpencode) Start() error {
	dir := b.Dir
	if dir == "" {
		dir = ControlDir
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("OpenCode's control folder: %w", err)
	}
	sock := filepath.Join(dir, filepath.Base(ControlSocket))
	if err := os.Remove(sock); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	env, err := b.ownFolders(dir)
	if err != nil {
		return err
	}
	wait := b.Wait
	if wait <= 0 {
		wait = time.Minute
	}
	srv, err := Serve(b.Program, env, wait)
	if err != nil {
		return err
	}
	held.mu.Lock()
	held.srv = srv
	held.mu.Unlock()
	_ = os.WriteFile(filepath.Join(dir, filepath.Base(PortFile)), []byte(srv.Base.Port()+"\n"), 0o600)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return fmt.Errorf("OpenCode's control socket: %w", err)
	}
	sessions := make(chan string, 1)
	go ServeControl(ln, srv.Base.Host, sessions)
	id := <-sessions
	run := b.Run
	if run == nil {
		run = RunChild
	}
	argv := append(append([]string{"opencode"}, b.ScreenArgs...), "--server", srv.Base.String(), "--session", id)
	return run(b.Program, argv,
		append(env, `OPENCODE_CLI_CONFIG_CONTENT={"tabs":{"mode":"off"}}`))
}

func (b BoxOpencode) ownFolders(dir string) ([]string, error) {
	env := slices.Clone(b.Env)
	for _, f := range []struct{ name, env string }{{"config", "OPENCODE_CONFIG_DIR"}, {"state", "XDG_STATE_HOME"}, {"cache", "XDG_CACHE_HOME"}} {
		p := filepath.Join(dir, f.name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			return nil, fmt.Errorf("OpenCode's %s folder: %w", f.name, err)
		}
		env = append(env, f.env+"="+p)
	}
	own := filepath.Join(dir, "config", "opencode.json")
	switch st, err := os.Stat(filepath.Dir(b.Carried)); {
	case b.Carried != "" && err == nil && st.IsDir():
		if err := os.Remove(own); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("OpenCode's settings: %w", err)
		}
		if err := os.Symlink(b.Carried, own); err != nil {
			return nil, fmt.Errorf("OpenCode's settings: %w", err)
		}
	case b.Keyless != "":
		if err := os.WriteFile(own, []byte(b.Keyless), 0o600); err != nil {
			return nil, fmt.Errorf("OpenCode's settings: %w", err)
		}
	}
	if b.Settings == "" {
		return env, nil
	}
	entries, err := os.ReadDir(b.Settings)
	if err != nil {
		return env, nil
	}
	for _, e := range entries {
		link := filepath.Join(dir, "config", e.Name())
		if _, err := os.Lstat(link); err == nil {
			continue
		}
		if err := os.Symlink(filepath.Join(b.Settings, e.Name()), link); err != nil {
			return nil, err
		}
	}
	return env, nil
}

func ServerPort() int {
	b, err := os.ReadFile(PortFile)
	if err != nil {
		return 0
	}
	p, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return p
}

func DialControl() (net.Conn, error) {
	c, err := net.DialTimeout("unix", ControlSocket, 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("OpenCode isn't started in this sandbox: %w", err)
	}
	return c, nil
}
