package remenvserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const AgentNetSocket = "/run/bento/net.sock"

const RefusedHeader = "X-Bento-Refused"

const (
	netConns    = 256
	netHead     = 64 << 10
	netHeadWait = 30 * time.Second
	netDialWait = 15 * time.Second
)

type netProxy struct {
	gate     remenv.NetGate
	resolve  func(ctx context.Context, remEnv string) ([]netip.Addr, error)
	dial     func(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
	own      func() ([]netip.Addr, error)
	refused  func(r refusal)
	byNames  bool
	names    []string
	opened   *anthropicOpened
	opencode *opencodeOpened
	ca       *httpsroute.CA

	mu     sync.Mutex
	open   map[net.Conn]struct{}
	closed bool
}

type refusal struct {
	Addr  netip.AddrPort
	Asked string
}

func newNetProxy(g remenv.NetGate, refused func(refusal)) *netProxy {
	return &netProxy{
		gate: g,
		resolve: func(ctx context.Context, remEnv string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", remEnv)
		},
		dial:    dialChecked(g),
		own:     remEnvAddrs,
		refused: refused,
	}
}

func dialChecked(g remenv.NetGate) func(context.Context, netip.AddrPort) (net.Conn, error) {
	return func(ctx context.Context, ap netip.AddrPort) (net.Conn, error) {
		d := net.Dialer{Timeout: netDialWait, Control: func(_, address string, _ syscall.RawConn) error {
			got, err := netip.ParseAddrPort(address)
			if err != nil || got.Addr().Unmap() != ap.Addr().Unmap() || got.Port() != ap.Port() {
				return fmt.Errorf("bento: dialled %s, not %s", address, ap)
			}
			own, err := remEnvAddrs()
			if err != nil {
				return errors.New("bento: " + ownUnread)
			}
			gate := g
			gate.Own = own
			check := gate.Allows
			if named, _ := ctx.Value(listedNameKey{}).(bool); named {
				check = gate.AllowsListedName
			}
			if ok, why := check(got.Addr(), got.Port()); !ok {
				return errors.New("bento: " + why)
			}
			return nil
		}}
		return d.DialContext(ctx, "tcp", ap.String())
	}
}

type listedNameKey struct{}

const ownUnread = "the remote environment's own addresses can't be read, so nothing goes"

func remEnvAddrs() ([]netip.Addr, error) {
	as, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, a := range as {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, p.Addr())
		}
	}
	return out, nil
}

func (s *Server) netSocket(uid uint32, rule remenv.NetRule, refused func(refusal)) (string, func(), error) {
	g, err := compileNetRule(rule)
	if err != nil {
		return "", nil, err
	}
	return s.serveNetProxy(uid, newNetProxy(g, refused))
}

func compileNetRule(rule remenv.NetRule) (remenv.NetGate, error) {
	return remenv.CompileNetRule(rule, func(name string) ([]netip.Addr, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	})
}

func (s *Server) serveNetProxy(uid uint32, p *netProxy) (string, func(), error) {
	ln, path, remove, err := s.agentSocket("net", "n.sock", uid)
	if err != nil {
		return "", nil, err
	}
	s.socks.hold(path, p)
	stop := p.serveOn(s, ln, uid)
	return path, func() {
		stop()
		remove()
	}, nil
}

func (p *netProxy) serveOn(s *Server, ln net.Listener, uid uint32) (stop func()) {
	p.open = map[net.Conn]struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	slots := make(chan struct{}, netConns)
	go func() {
		defer s.recovered("an agent's network socket", func() { _ = ln.Close() })
		pl := peerOnly{ln, uid}
		for {
			c, err := pl.Accept()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				_ = c.Close()
				continue
			}
			go func() {
				defer func() { <-slots }()
				defer s.recovered("an agent's network connection", func() { _ = c.Close() })
				p.serve(ctx, c)
			}()
		}
	}()
	return func() {
		cancel()
		_ = ln.Close()
		p.closeAll()
	}
}

func (p *netProxy) track(c net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.open[c] = struct{}{}
	return true
}

func (p *netProxy) untrack(c net.Conn) {
	p.mu.Lock()
	delete(p.open, c)
	p.mu.Unlock()
}

func (p *netProxy) closeAll() {
	p.mu.Lock()
	p.closed = true
	open := p.open
	p.open = map[net.Conn]struct{}{}
	p.mu.Unlock()
	for c := range open {
		_ = c.Close()
	}
}

func (p *netProxy) serve(ctx context.Context, c net.Conn) {
	if !p.track(c) {
		_ = c.Close()
		return
	}
	defer func() {
		p.untrack(c)
		_ = c.Close()
	}()
	head := &io.LimitedReader{R: c, N: netHead}
	br := bufio.NewReader(head)
	_ = c.SetReadDeadline(time.Now().Add(netHeadWait))
	req, err := http.ReadRequest(br)
	if err != nil {
		answer(c, http.StatusBadRequest, "", "bento's network gate reads one HTTP request")
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	head.N = 1<<63 - 1
	var target string
	switch {
	case req.Method == http.MethodConnect && p.opensOpencode(req.URL.Host):
		serveOpened(p.ca, opencodeHost, c, br, p.opencode.handler())
		return
	case req.Method == http.MethodConnect && p.opensRemEnv(req.URL.Host) != "":
		remEnv := p.opensRemEnv(req.URL.Host)
		h := p.opened.handler(remEnv)
		if agent.RenewsSignInAt(remEnv) {
			h = httpsroute.SignInOnly(p.opened.handler(remEnv))
		}
		serveOpened(p.ca, remEnv, c, br, h)
		return
	case req.Method == http.MethodConnect:
		target = req.URL.Host
	case req.URL.IsAbs() && req.URL.Scheme == "http" && req.URL.Host != "":
		target = req.URL.Host
		if req.URL.Port() == "" {
			target = net.JoinHostPort(req.URL.Hostname(), "80")
		}
	default:
		answer(c, http.StatusBadRequest, "", "bento's network gate takes CONNECT and http:// requests")
		return
	}
	up, ref, why, err := p.connect(ctx, target)
	if why != "" {
		if p.refused != nil && ref.Addr.IsValid() {
			p.refused(ref)
		}
		answer(c, http.StatusForbidden, why, "bento: this space's network rule doesn't let "+target+" through: "+why)
		return
	}
	if err != nil {
		answer(c, http.StatusBadGateway, "", "bento: "+target+": "+err.Error())
		return
	}
	if !p.track(up) {
		_ = up.Close()
		return
	}
	defer func() {
		p.untrack(up)
		_ = up.Close()
	}()
	if req.Method == http.MethodConnect {
		if _, err := io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
			return
		}
		splice(c, br, up)
		return
	}
	req.Header.Del("Proxy-Connection")
	req.Header.Del("Proxy-Authorization")
	req.Host = req.URL.Host
	req.RequestURI = ""
	upgrade := req.Header.Get("Upgrade") != ""
	if !upgrade {
		req.Close = true
	}
	if err := req.Write(up); err != nil {
		return
	}
	if upgrade {
		splice(c, br, up)
		return
	}
	_, _ = io.Copy(c, up)
}

func (p *netProxy) opensRemEnv(target string) string {
	if p.opened == nil || p.ca == nil {
		return ""
	}
	remEnv, port, err := net.SplitHostPort(target)
	switch {
	case err != nil || port != "443":
		return ""
	case strings.EqualFold(remEnv, anthropicAPIHost):
	case p.gate.OnlyListed() && agent.RenewsSignInAt(remEnv):
	default:
		return ""
	}
	return strings.ToLower(remEnv)
}

func (p *netProxy) connect(ctx context.Context, target string) (net.Conn, refusal, string, error) {
	remEnv, portS, err := net.SplitHostPort(target)
	if err != nil {
		return nil, refusal{}, "no port", nil
	}
	port, err := strconv.ParseUint(portS, 10, 16)
	if err != nil || port == 0 {
		return nil, refusal{}, "no port", nil
	}
	var addrs []netip.Addr
	asked := ""
	listed := p.gate.OnlyListed() && !p.byNames
	if listed {
		if why := p.gate.ListedRefuses(remEnv, uint16(port)); why != "" {
			if !p.gate.LocalLets(remEnv) {
				return nil, refusal{}, why, nil
			}
			listed = false
		}
	}
	if a, err := netip.ParseAddr(remEnv); err == nil {
		listed = false
		if p.byNames {
			return nil, refusal{}, "not a download host of the tools' lock", nil
		}
		if a.Zone() != "" {
			return nil, refusal{}, "an address with a zone", nil
		}
		addrs = []netip.Addr{a}
	} else {
		name := strings.ToLower(strings.TrimSuffix(remEnv, "."))
		if !remenv.ValidHostName(name) || numericName(name) {
			return nil, refusal{}, "not an address or a name", nil
		}
		asked = name
		if p.byNames && !slices.Contains(p.names, name) {
			return nil, refusal{}, "not a download host of the tools' lock", nil
		}
		rctx, cancel := context.WithTimeout(ctx, netDialWait)
		addrs, err = p.resolve(rctx, name)
		cancel()
		if err != nil || len(addrs) == 0 {
			return nil, refusal{}, notInternet, nil
		}
	}
	own, err := p.own()
	if err != nil {
		return nil, refusal{Addr: netip.AddrPortFrom(addrs[0].Unmap(), uint16(port)), Asked: asked}, ownUnread, nil
	}
	g := p.gate
	g.Own = own
	var refused refusal
	why := ""
	var last error
	for _, a := range addrs {
		ok, w := g.Allows(a, uint16(port))
		if listed {
			ok, w = g.AllowsListedName(a, uint16(port))
		}
		if !ok {
			if why == "" {
				why, refused = w, refusal{Addr: netip.AddrPortFrom(a.Unmap(), uint16(port)), Asked: asked}
			}
			continue
		}
		dctx, cancel := context.WithTimeout(ctx, netDialWait)
		if listed {
			dctx = context.WithValue(dctx, listedNameKey{}, true)
		}
		c, err := p.dial(dctx, netip.AddrPortFrom(a.Unmap(), uint16(port)))
		cancel()
		if err == nil {
			return c, refusal{}, "", nil
		}
		last = err
	}
	if last != nil {
		return nil, refusal{}, "", last
	}
	if asked != "" {
		why = notInternet
	}
	return nil, refused, why, nil
}

const notInternet = "not an address on the internet"

func numericName(name string) bool {
	labels := strings.Split(name, ".")
	last := labels[len(labels)-1]
	if strings.HasPrefix(last, "0x") {
		return true
	}
	for _, c := range last {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func forwardNet(ctx context.Context, ln net.Listener, sock string) {
	defer keptOn(func() { _ = ln.Close() })
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer keptOn(nil)
			defer c.Close()
			var d net.Dialer
			up, err := d.DialContext(ctx, "unix", sock)
			if err != nil {
				return
			}
			defer up.Close()
			splice(c, bufio.NewReader(c), up)
		}()
	}
}

func answer(c net.Conn, code int, refused, msg string) {
	extra := ""
	if refused != "" {
		extra = RefusedHeader + ": " + refused + "\r\n"
	}
	_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: text/plain\r\nConnection: close\r\n%sContent-Length: %d\r\n\r\n%s\n",
		code, http.StatusText(code), extra, len(msg)+1, msg)
}

func splice(c net.Conn, br *bufio.Reader, up net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(up, br)
		if cw, ok := up.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(c, up)
		if cw, ok := c.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		done <- struct{}{}
	}()
	<-done
	<-done
}

func (s *Server) agentNet(uid uint32, rule *remenvv1.NetworkRule, hub *agentHooks, opened *anthropicOpened, avoid ...uint32) (run, init []string, port uint32, done func(), err error) {
	return s.agentNetWith(uid, rule, hub, opened, nil, avoid...)
}

func (s *Server) agentNetWith(uid uint32, rule *remenvv1.NetworkRule, hub *agentHooks, opened *anthropicOpened, oc *opencodeOpened, avoid ...uint32) (run, init []string, port uint32, done func(), err error) {
	if rule == nil && opened == nil && oc == nil {
		return nil, nil, 0, func() {}, nil
	}
	report := newBlockedReport(hub)
	g := remenv.OpenNetGate()
	if rule != nil {
		g, err = compileNetRule(NetRuleIn(rule))
		if err != nil {
			return nil, nil, 0, nil, err
		}
	}
	p := newNetProxy(g, report.add)
	if opened != nil || oc != nil {
		if p.ca, _, err = s.agentCA(); err != nil {
			return nil, nil, 0, nil, err
		}
		p.opened, p.opencode = opened, oc
	}
	sock, stop, err := s.serveNetProxy(uid, p)
	if err != nil {
		return nil, nil, 0, nil, err
	}
	port = uint32(20000 + mrand.IntN(40000))
	for slices.Contains(avoid, port) {
		port = uint32(20000 + mrand.IntN(40000))
	}
	proxy := "http://127.0.0.1:" + strconv.FormatUint(uint64(port), 10)
	run = []string{"--mount", "type=bind,src=" + sock + ",dst=" + AgentNetSocket}
	for _, kv := range proxyEnv(proxy) {
		run = append(run, "--env", kv)
	}
	init = []string{"--net-port", strconv.FormatUint(uint64(port), 10)}
	return run, init, port, func() { report.stop(); stop() }, nil
}

func NetRuleIn(r *remenvv1.NetworkRule) remenv.NetRule {
	return remenv.NetRule{Mode: r.GetMode(), Allow: r.GetAllow()}
}

func proxyEnv(proxy string) []string {
	return []string{
		"HTTPS_PROXY=" + proxy, "https_proxy=" + proxy,
		"HTTP_PROXY=" + proxy, "http_proxy=" + proxy,
		"NO_PROXY=127.0.0.1,localhost,::1", "no_proxy=127.0.0.1,localhost,::1",
		"NODE_USE_ENV_PROXY=1",
	}
}

type blockedReport struct {
	hub     *agentHooks
	mu      sync.Mutex
	counts  map[netip.AddrPort]int
	asked   map[netip.AddrPort]string
	pending bool
	ended   bool
}

const (
	blockedEvery = time.Second
	blockedMost  = 256
)

func newBlockedReport(hub *agentHooks) *blockedReport {
	return &blockedReport{hub: hub, counts: map[netip.AddrPort]int{}, asked: map[netip.AddrPort]string{}}
}

func (b *blockedReport) add(r refusal) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ended || !r.Addr.IsValid() {
		return
	}
	if _, ok := b.counts[r.Addr]; ok || len(b.counts) < blockedMost {
		b.counts[r.Addr]++
		if r.Asked != "" && remenv.ValidHostName(r.Asked) {
			b.asked[r.Addr] = r.Asked
		}
	}
	if !b.pending {
		b.pending = true
		time.AfterFunc(blockedEvery, b.send)
	}
}

func (b *blockedReport) stop() {
	b.mu.Lock()
	b.ended = true
	b.mu.Unlock()
}

func (b *blockedReport) send() {
	b.mu.Lock()
	b.pending = false
	if b.ended || b.hub == nil {
		b.mu.Unlock()
		return
	}
	seen := make([]blockedTarget, 0, len(b.counts))
	for a, n := range b.counts {
		seen = append(seen, blockedTarget{Addr: a.String(), Asked: b.asked[a], Count: n})
	}
	b.mu.Unlock()
	slices.SortFunc(seen, func(x, y blockedTarget) int {
		if x.Count != y.Count {
			return y.Count - x.Count
		}
		return strings.Compare(x.Addr, y.Addr)
	})
	body, _ := json.Marshal(seen)
	b.hub.call(remenv.HookBlocked, body)
}

type blockedTarget struct {
	Addr  string `json:"addr"`
	Asked string `json:"asked,omitempty"`
	Count int    `json:"count"`
}
