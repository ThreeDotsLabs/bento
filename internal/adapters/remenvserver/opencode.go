package remenvserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/hookevent"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const AgentControlSocket = "/run/bento/control.sock"

const agentOpencodePath = "/opt/bento/opencode"

const agentOpencode = "opencode"

const opencodeData = AgentConfigDir + "/opencode"

var errNoOpencode = errors.New("OpenCode in this remote environment isn't the one this Mac checked: it is sent again")

var (
	opencodePasswordRe = regexp.MustCompile(`^[0-9a-f]{32,128}$`)
)

const maxOpencodeConfig = 256 << 10

type opencodeGrant struct {
	Config    string              `json:"config,omitempty"`
	Password  string              `json:"password"`
	Providers []string            `json:"providers,omitempty"`
	SignIn    bool                `json:"signIn,omitempty"`
	Models    map[string][]string `json:"models,omitempty"`
	Account   bool                `json:"account,omitempty"`
}

const maxOpencodeModels = 256

func checkOpencodeModels(names []string) error {
	if len(names) > maxOpencodeModels {
		return fmt.Errorf("a provider lists %d of its own models at most", maxOpencodeModels)
	}
	for _, m := range names {
		if m == "" || len(m) > 200 || strings.ContainsFunc(m, func(c rune) bool { return c <= ' ' || c == 0x7f }) {
			return errors.New("a gateway's model name is up to 200 characters, no spaces")
		}
	}
	return nil
}

func checkOpencodeStart(r *remenvv1.StartAgentRequest) error {
	switch {
	case !versionRe.MatchString(r.GetOpencodeVersion()):
		return fmt.Errorf("%q is no OpenCode version", r.GetOpencodeVersion())
	case !sha256Re.MatchString(r.GetOpencodeSha256()):
		return errors.New("OpenCode's SHA-256 is 64 hex digits")
	case !opencodeOnKeys(r) && !opencodeOnSignInAlone(r):
		return errors.New("OpenCode in a remote environment runs on an account's key alone: hand one over on its page")
	case r.GetOpencodeAccount() != "" && !remenv.ValidItemID(r.GetOpencodeAccount()):
		return errors.New("an OpenCode sign-in's account is 1 to 64 letters, digits, - or _")
	case !opencodePasswordRe.MatchString(r.GetOpencodePassword()):
		return errors.New("OpenCode's password is 32 to 128 hex digits")
	}
	return checkOpencodeConfig(r)
}

func checkOpencodeConfig(r *remenvv1.StartAgentRequest) error {
	if len(r.GetOpencodeConfig()) > maxOpencodeConfig {
		return errors.New("OpenCode's configuration is over 256 KiB")
	}
	for _, p := range r.GetProviders() {
		if err := checkOpencodeModels(p.GetModels()); err != nil {
			return err
		}
	}
	if c := r.GetOpencodeConfig(); c != "" {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(c), &m); err != nil {
			return errors.New("OpenCode's configuration is no JSON object")
		}
		for _, k := range []string{"providers", "enabled_providers", "disabled_providers"} {
			if _, ok := m[k]; ok {
				return errors.New("OpenCode's providers are the server's to give")
			}
		}
	}
	return nil
}

func opencodeOnKeys(r *remenvv1.StartAgentRequest) bool {
	if len(r.GetProviders()) == 0 {
		return opencodeKey(r.GetAccount())
	}
	for _, p := range r.GetProviders() {
		if !opencodeKey(p.GetAccount()) {
			return false
		}
	}
	return true
}

func opencodeOnSignInAlone(r *remenvv1.StartAgentRequest) bool {
	return r.GetOpencodeAccount() != "" && len(r.GetProviders()) == 0 && r.GetAccount() == nil
}

func opencodeKey(acc *remenvv1.AgentAccount) bool {
	return keyAccount(acc) && acc.GetKind() != remenv.KeyChatGPT
}

func opencodeProviders(r *remenvv1.StartAgentRequest) []string {
	var out []string
	for _, p := range r.GetProviders() {
		out = append(out, p.GetProvider())
	}
	return out
}

func opencodeModels(r *remenvv1.StartAgentRequest) map[string][]string {
	var out map[string][]string
	for _, p := range r.GetProviders() {
		if len(p.GetModels()) == 0 {
			continue
		}
		if out == nil {
			out = map[string][]string{}
		}
		out[p.GetProvider()] = p.GetModels()
	}
	return out
}

func (s *Server) opencodeProgram(r *remenvv1.StartAgentRequest) (string, error) {
	p := path.Join(s.Home, remenv.OpencodePath(r.GetOpencodeVersion()))
	if fileSum(p) != r.GetOpencodeSha256() {
		return "", errNoOpencode
	}
	return p, nil
}

func (s *Server) controlSocket(uid uint32) (string, *agentTools, func(), error) {
	ln, p, remove, err := s.agentSocket("control", "c.sock", uid)
	if err != nil {
		return "", nil, nil, err
	}
	hub := &agentTools{conns: make(chan net.Conn), done: make(chan struct{})}
	s.socks.hold(p, hub)
	go s.acceptTools(ln, uid, hub)
	return p, hub, func() {
		hub.end()
		remove()
	}, nil
}

func (s *Server) controlOf(id string) (*agentTools, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.control[id]
	return c, ok
}

func opencodeConfig(fromMac, modelAddr string, providers []string, signIn bool) (string, error) {
	return opencodeConfigOf(fromMac, modelAddr, providers, nil, signIn)
}

func opencodeConfigOf(fromMac, modelAddr string, providers []string, models map[string][]string, signIn bool) (string, error) {
	return opencodeConfigWith(fromMac, modelAddr, providers, models, signIn, false)
}

var opencodeAccountProviders = []string{"opencode", "opencode-go"}

func opencodeConfigWith(fromMac, modelAddr string, providers []string, models map[string][]string, signIn, account bool) (string, error) {
	cfg := map[string]any{}
	if fromMac != "" {
		if err := json.Unmarshal([]byte(fromMac), &cfg); err != nil {
			return "", errors.New("OpenCode's configuration is no JSON object")
		}
	}
	given, enabled := map[string]any{}, []string{}
	if len(providers) == 0 && !account {
		given["anthropic"] = map[string]any{"settings": map[string]any{"baseURL": "http://" + modelAddr + "/v1", "apiKey": AgentStandIn}}
		enabled = append(enabled, "anthropic")
	}
	for _, p := range providers {
		switch p {
		case ProviderAnthropic:
			given["anthropic"] = map[string]any{"settings": map[string]any{"baseURL": "http://" + modelAddr + "/anthropic/v1", "apiKey": AgentStandIn}}
			enabled = append(enabled, "anthropic")
		case ProviderResponses:
			given["openai"] = map[string]any{"settings": map[string]any{"baseURL": "http://" + modelAddr + "/responses/v1", "apiKey": AgentStandIn, "transport": "http"}}
			enabled = append(enabled, "openai")
		}
	}
	for p, names := range models {
		key := p
		if p == ProviderResponses {
			key = "openai"
		}
		entry, ok := given[key].(map[string]any)
		if !ok || len(names) == 0 {
			continue
		}
		list := map[string]any{}
		for _, n := range names {
			list[n] = map[string]any{"name": n}
		}
		entry["models"] = list
	}
	cfg["providers"] = given
	if account {
		enabled = append(enabled, opencodeAccountProviders...)
	}
	if !signIn {
		cfg["enabled_providers"] = enabled
	}
	b, err := json.Marshal(cfg)
	return string(b), err
}

func opencodeOwnDir(root string) (string, error) {
	dir, err := os.MkdirTemp(root, "bento-opencode-")
	if err != nil {
		return "", err
	}
	for _, d := range []string{"config", "state", "cache"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func opencodeEnv(base []string, password, config, own string) []string {
	var env []string
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "ANTHROPIC_") || strings.HasPrefix(k, "CLAUDE_") || strings.HasPrefix(k, "BENTO_") || strings.HasPrefix(k, "OPENCODE_") || strings.HasPrefix(k, "XDG_") {
			continue
		}
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			kv = "PATH=" + remenv.ShimDir + ":" + p
		}
		env = append(env, kv)
	}
	return append(env,
		"OPENCODE_PASSWORD="+password,
		"OPENCODE_CONFIG_CONTENT="+config,
		"OPENCODE_CONFIG_DIR="+own+"/config",
		"XDG_DATA_HOME="+opencodeData+"/data",
		"XDG_STATE_HOME="+own+"/state",
		"XDG_CACHE_HOME="+own+"/cache",
		"OPENCODE_DISABLE_AUTOUPDATE=1",
		"OPENCODE_DISABLE_FREE_MODELS=1",
	)
}

var opencodeOwnVars = []string{"OPENCODE_PASSWORD", "OPENCODE_CONFIG_CONTENT", "OPENCODE_CONFIG_DIR", "OPENCODE_CLI_CONFIG_CONTENT",
	"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "OPENCODE_DISABLE_AUTOUPDATE", "OPENCODE_DISABLE_MODELS_FETCH", "OPENCODE_DISABLE_FREE_MODELS"}

func opencodeWithMac(env, mac []string) []string {
	var keep []string
	for _, kv := range mac {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains(opencodeOwnVars, name) {
			keep = append(keep, kv)
		}
	}
	return withMacEnv(env, keep)
}

func opencodeInit(g *opencodeGrant, modelAddr string, mac []string) error {
	if !opencodePasswordRe.MatchString(g.Password) {
		return errors.New("the remote environment handed this agent no password for OpenCode's server")
	}
	config, err := opencodeConfigWith(g.Config, modelAddr, g.Providers, g.Models, g.SignIn, g.Account)
	if err != nil {
		return err
	}
	return runOpencode(config, g.Password, mac, true, nil, initHandsOver)
}

func OpencodeTyped(screen []string) error {
	password := os.Getenv("OPENCODE_PASSWORD")
	if !opencodePasswordRe.MatchString(password) {
		return initWords("bento gave this opencode no password for its server")
	}
	b, err := os.ReadFile(remenv.AgentStartOpencode)
	if err != nil || !json.Valid(b) {
		return initWords("this shell started without bento's OpenCode: a new shell tab has it")
	}
	return runOpencode(string(b), password, nil, false, screen, func() {})
}

func runOpencode(config, password string, mac []string, follow bool, screen []string, handOver func()) error {
	if err := os.MkdirAll(opencodeData+"/data", 0o700); err != nil {
		return err
	}
	own, err := opencodeOwnDir(os.TempDir())
	if err != nil {
		return fmt.Errorf("OpenCode's own folders in this container: %w", err)
	}
	env := withToolsPath(opencodeWithMac(opencodeEnv(os.Environ(), password, config, own), mac))
	base, err := startOpencodeServe(agentOpencodePath, env, 60*time.Second, handOver)
	if err != nil {
		return err
	}
	sessions := make(chan string, 1)
	go keepControl(context.Background(), AgentControlSocket, base.Host, sessions)
	id := <-sessions
	if follow {
		go agent.FollowOpencodeState(context.Background(), strings.TrimSuffix(base.String(), "/"), password, id, stateSayer(AgentHooksSocket))
	}
	argv := append(append([]string{"opencode"}, screen...), "--server", base.String(), "--session", id)
	return runChild(agentOpencodePath, argv, append(env, `OPENCODE_CLI_CONFIG_CONTENT={"tabs":{"mode":"off"}}`))
}

func stateSayer(sock string) func(hook string) {
	last := ""
	return func(hook string) {
		st := hookevent.Status(hook)
		if st == "" || st == last {
			return
		}
		last = st
		body, _ := json.Marshal(map[string]string{"state": st})
		_, _ = askAppAt(sock, agentStateEvent, body)
	}
}

var heldServe struct {
	mu    sync.Mutex
	cmd   *exec.Cmd
	input io.WriteCloser
}

func startOpencodeServe(program string, env []string, wait time.Duration, handOver func()) (*url.URL, error) {
	srv, err := agentinit.Serve(program, env, wait)
	if err != nil {
		return nil, err
	}
	handOver()
	heldServe.mu.Lock()
	heldServe.cmd, heldServe.input = srv.Cmd, srv.Input
	heldServe.mu.Unlock()
	return srv.Base, nil
}

func opencodeAddress(stdout io.Reader, wait time.Duration) (*url.URL, error) {
	return agentinit.Address(stdout, wait)
}

const controlIdle = 2

func keepControl(ctx context.Context, sock, target string, sessions chan<- string) {
	free := make(chan struct{}, controlIdle)
	for range controlIdle {
		free <- struct{}{}
	}
	backoff := 200 * time.Millisecond
	for ctx.Err() == nil {
		<-free
		var d net.Dialer
		c, err := d.DialContext(ctx, "unix", sock)
		if err != nil {
			free <- struct{}{}
			time.Sleep(backoff)
			backoff = min(backoff*2, 5*time.Second)
			continue
		}
		backoff = 200 * time.Millisecond
		go func() {
			defer c.Close()
			br := bufio.NewReader(c)
			if _, err := br.Peek(1); err != nil {
				free <- struct{}{}
				return
			}
			free <- struct{}{}
			controlConn(c, br, target, sessions)
		}()
	}
}

func controlConn(c net.Conn, br *bufio.Reader, target string, sessions chan<- string) {
	agentinit.ControlConn(c, br, target, sessions)
}
