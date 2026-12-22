package remenvserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/adapters/chatgptauth"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const maxKeysPerDevice = 16

type secret struct {
	kind                        string
	agent                       string
	key                         string
	gateway                     *url.URL
	refresh, idToken, accountID string
	lastRefresh                 time.Time
	expires                     time.Time
}

type keys struct {
	mu        sync.Mutex
	by        map[string]map[string]secret
	locks     map[string]*sync.Mutex
	watchers  map[string]map[chan *remenvv1.KeyRenewed]bool
	renewOnce sync.Once
	renewing  sync.RWMutex
}

func (k *keys) get(device, account string) (secret, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	h, ok := k.by[device][account]
	return h, ok && h.key != ""
}

func (k *keys) put(device, account string, h secret) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.by == nil {
		k.by = map[string]map[string]secret{}
	}
	d := k.by[device]
	if d == nil {
		if len(k.by) >= maxSignIns {
			return fmt.Errorf("this remote environment's server keeps the keys of %d Macs at most", maxSignIns)
		}
		d = map[string]secret{}
		k.by[device] = d
	}
	if _, ok := d[account]; !ok && len(d) >= maxKeysPerDevice {
		return fmt.Errorf("this remote environment's server keeps %d accounts' keys of one Mac at most: take one back first", maxKeysPerDevice)
	}
	d[account] = h
	return nil
}

func (k *keys) forget(device, account string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.by[device], account)
}

func (k *keys) forgetAll(device string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.by, device)
}

func (k *keys) held(device string) *remenvv1.KeysHeld {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := &remenvv1.KeysHeld{}
	for a := range k.by[device] {
		out.Accounts = append(out.Accounts, a)
	}
	slices.Sort(out.Accounts)
	return out
}

func checkKey(key string) error {
	if key == "" || len(key) > 4096 || strings.ContainsFunc(key, func(c rune) bool { return c <= ' ' || c == 0x7f }) {
		return errors.New("a key is up to 4 KiB of text, no spaces")
	}
	return nil
}

func (x accountsService) PutKey(_ context.Context, r *remenvv1.PutKeyRequest) (*remenvv1.KeysHeld, error) {
	if err := x.s.refuseTakenBack(r.GetDevice().GetId()); err != nil {
		return nil, err
	}
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	if !remenv.ValidItemID(r.GetAccount()) {
		return nil, status.Error(codes.InvalidArgument, "an account's id is 1 to 64 letters, digits, - or _")
	}
	if err := checkKey(r.GetKey()); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	h := secret{kind: r.GetKind(), key: r.GetKey(), agent: cmpOr(r.GetAgent(), "claude")}
	if h.agent != "claude" && h.agent != "codex" && (h.agent != agentOpencode || h.kind != remenv.KeyOpencode) {
		return nil, status.Error(codes.InvalidArgument, "a key is Claude Code's or Codex's, or OpenCode's own sign-in")
	}
	switch r.GetKind() {
	case remenv.KeyOpencode:
		if h.agent != agentOpencode || checkKey(r.GetRefreshToken()) != nil || r.GetAccountId() == "" || len(r.GetAccountId()) > 128 || r.GetExpires() == nil {
			return nil, status.Error(codes.InvalidArgument, "an OpenCode sign-in is OpenCode's, with its refresh token, its id and when it ends")
		}
		h.refresh, h.accountID, h.expires = r.GetRefreshToken(), r.GetAccountId(), r.GetExpires().AsTime()
	case remenv.KeyChatGPT:
		if h.agent != "codex" || checkKey(r.GetRefreshToken()) != nil || r.GetAccountId() == "" || len(r.GetAccountId()) > 128 || len(r.GetIdToken()) > 16<<10 {
			return nil, status.Error(codes.InvalidArgument, "a ChatGPT sign-in is Codex's, with its refresh token and its account's id")
		}
		h.refresh, h.idToken, h.accountID = r.GetRefreshToken(), r.GetIdToken(), r.GetAccountId()
		if r.GetLastRefresh() != nil {
			h.lastRefresh = r.GetLastRefresh().AsTime()
		}
	case remenv.KeyAPIKey:
		if r.GetGatewayUrl() != "" {
			return nil, status.Error(codes.InvalidArgument, "an API key goes to Anthropic: no gateway's address")
		}
	case remenv.KeyGateway:
		u, err := remenv.CheckGatewayURL(r.GetGatewayUrl())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		h.gateway = u
	default:
		return nil, status.Error(codes.InvalidArgument, "a key is an API key's, a gateway's, a ChatGPT sign-in or an OpenCode sign-in")
	}
	if err := x.s.storeUnlessTakenBack(dev, func() error {
		if err := x.s.keys.put(dev, r.GetAccount(), h); err != nil {
			return status.Error(codes.ResourceExhausted, err.Error())
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if h.kind == remenv.KeyChatGPT || h.kind == remenv.KeyOpencode {
		x.s.startRenewing()
	}
	x.s.noteDevice(r.GetDevice())
	x.s.logf("an account's key was handed over (kept in memory only)")
	return x.s.keys.held(dev), nil
}

func (x accountsService) ForgetKey(_ context.Context, r *remenvv1.KeyRequest) (*remenvv1.KeysHeld, error) {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	mu := x.s.keys.renewLock(dev, r.GetAccount())
	mu.Lock()
	k, had := x.s.keys.get(dev, r.GetAccount())
	x.s.keys.forget(dev, r.GetAccount())
	mu.Unlock()
	revoked := false
	if had && k.kind == remenv.KeyChatGPT {
		revoked = chatgptauth.Revoke(context.Background(), k.refresh) == nil
	}
	x.s.logf("an account's key was forgotten")
	held := x.s.keys.held(dev)
	held.Revoked = revoked
	return held, nil
}

func (x accountsService) HeldKeys(_ context.Context, r *remenvv1.TokenStateRequest) (*remenvv1.KeysHeld, error) {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	return x.s.keys.held(dev), nil
}

func (s *Server) logf(format string, args ...any) {
	if s.Log != nil {
		s.Log.Printf(format, args...)
	}
}

func keyAccount(a *remenvv1.AgentAccount) bool {
	return a != nil && (a.GetKind() == remenv.KeyAPIKey || a.GetKind() == remenv.KeyGateway || a.GetKind() == remenv.KeyChatGPT)
}

func checkAgentAccount(a *remenvv1.AgentAccount) error {
	if a == nil {
		return nil
	}
	if !keyAccount(a) && !signInAccount(a) || !remenv.ValidItemID(a.GetId()) {
		return errors.New("an agent's account is an API key's, a gateway's, a Claude plan's signed in here or a ChatGPT sign-in, by its id")
	}
	switch a.GetAgent() {
	case "", "claude":
		if a.GetKind() == remenv.KeyChatGPT {
			return errors.New("a ChatGPT sign-in is Codex's")
		}
	case "codex":
		if signInAccount(a) {
			return errors.New("a Claude plan is Claude Code's")
		}
	default:
		return errors.New("an agent's account is Claude Code's or Codex's")
	}
	for _, m := range []string{a.GetOpus(), a.GetSonnet(), a.GetHaiku()} {
		if len(m) > 200 || strings.ContainsFunc(m, func(c rune) bool { return c <= ' ' || c == 0x7f }) {
			return errors.New("a gateway's model name is up to 200 characters, no spaces")
		}
	}
	return nil
}

func accountRunArgs(a *remenvv1.AgentAccount) []string {
	if !keyAccount(a) {
		return nil
	}
	out := []string{"--env", "BENTO_KEY_KIND=" + a.GetKind()}
	for _, m := range [][2]string{{"BENTO_MODEL_OPUS", a.GetOpus()}, {"BENTO_MODEL_SONNET", a.GetSonnet()}, {"BENTO_MODEL_HAIKU", a.GetHaiku()}} {
		if m[1] != "" {
			out = append(out, "--env", m[0]+"="+m[1])
		}
	}
	return out
}

var (
	gatewayResolve func(ctx context.Context, remEnv string) ([]netip.Addr, error)
	gatewayDialTo  func(ctx context.Context, ap netip.AddrPort) (net.Conn, error)
	gatewayTLS     *tls.Config
)

func gatewayGate() remenv.NetGate {
	g, _ := remenv.CompileNetRule(remenv.NetRule{Mode: remenv.NetNoLocal}, func(string) ([]netip.Addr, error) { return nil, errors.New("none") })
	return g
}

func gatewayTransport() *http.Transport {
	g := gatewayGate()
	dial := gatewayDialTo
	if dial == nil {
		dial = dialChecked(g)
	}
	return &http.Transport{
		Proxy:                 nil,
		TLSClientConfig:       gatewayTLS,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 0,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			remEnv, portS, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, err := strconv.ParseUint(portS, 10, 16)
			if err != nil {
				return nil, err
			}
			resolve := gatewayResolve
			if resolve == nil {
				resolve = func(ctx context.Context, h string) ([]netip.Addr, error) {
					return net.DefaultResolver.LookupNetIP(ctx, "ip", h)
				}
			}
			addrs, err := resolve(ctx, remEnv)
			if err != nil {
				return nil, err
			}
			own, err := remEnvAddrs()
			if err != nil {
				return nil, errors.New("bento: " + ownUnread)
			}
			gate := g
			gate.Own = own
			for _, a := range addrs {
				if ok, _ := gate.Allows(a, uint16(port)); ok {
					return dial(ctx, netip.AddrPortFrom(a.Unmap(), uint16(port)))
				}
			}
			return nil, fmt.Errorf("bento: %s resolves to no address on the internet", remEnv)
		},
	}
}
