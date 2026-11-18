package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

func anthropicHost(host string) bool {
	switch strings.ToLower(host) {
	case "api.anthropic.com", "claude.ai", "platform.claude.com", "mcp-proxy.anthropic.com":
		return true
	}
	return strings.HasSuffix(strings.ToLower(host), ".mcp.claude.com")
}

func openAISignInHost(host string) bool {
	return strings.EqualFold(host, "auth.openai.com")
}

func refusedCall(method, path string) string {
	p := strings.ToLower(path)
	write := method != http.MethodGet && method != http.MethodHead
	switch {
	case strings.Contains(p, "create_api_key"):
		return "creating an API key"
	case strings.HasPrefix(p, "/v1/oauth/token"), strings.HasPrefix(p, "/v1/token"):
		return "exchanging a token"
	case strings.HasPrefix(p, "/api/oauth/local_pairing"), strings.Contains(p, "trusted_device"):
		return "pairing a device"
	case write && strings.HasPrefix(p, "/v1/organizations/"):
		return "an organization's administration"
	case write && strings.HasPrefix(p, "/api/oauth/organizations/") && billingPath(p):
		return "an organization's billing"
	}
	return ""
}

func billingPath(p string) bool {
	for _, w := range []string{"/payment_method", "/setup_overage_billing", "/overage_spend_limit", "/overage_credit_grant", "/prepaid", "/contracts/", "/billing/"} {
		if strings.Contains(p, w) {
			return true
		}
	}
	return false
}

type tunnelRule struct {
	mode   core.NetworkMode
	except []string
	ports  []int
}

var localRanges = func() []*net.IPNet {
	var out []*net.IPNet
	for _, r := range []string{
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10", "198.18.0.0/15", "0.250.250.0/24",
		"fc00::/7", "fe80::/10",
	} {
		_, n, _ := net.ParseCIDR(r)
		out = append(out, n)
	}
	return out
}()

func (r tunnelRule) allows(ip net.IP, port int) bool {
	if ip == nil {
		return false
	}
	switch r.mode {
	case core.NetListed:
		if port == 443 {
			return true
		}
		return ip.IsLoopback() && containsInt(r.ports, port)
	case core.NetNoLocal:
		if !ip.IsLoopback() && !ip.IsUnspecified() && !inRanges(ip) {
			return true
		}
		for _, e := range r.except {
			if exceptionMatches(e, ip, port) {
				return true
			}
		}
		return false
	}
	return true
}

func inRanges(ip net.IP) bool {
	for _, n := range localRanges {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func exceptionMatches(e string, ip net.IP, port int) bool {
	addr, want := strings.TrimSpace(e), 0
	if h, p, err := net.SplitHostPort(addr); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil {
			return false
		}
		addr, want = h, n
	}
	if want != 0 && want != port {
		return false
	}
	if _, n, err := net.ParseCIDR(addr); err == nil {
		return n.Contains(ip)
	}
	if a := net.ParseIP(addr); a != nil {
		return a.Equal(ip)
	}
	if addr == "localhost" || addr == "host.docker.internal" {
		return ip.IsLoopback()
	}
	ips, _ := net.LookupIP(addr)
	for _, a := range ips {
		if a.Equal(ip) {
			return true
		}
	}
	return false
}

var errBeyondSandbox = errors.New("beyond what the tab's sandbox reaches")

func (r tunnelRule) dial(ctx context.Context, host string, port int) (net.Conn, error) {
	d := net.Dialer{Timeout: 15 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		h, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if !r.allows(net.ParseIP(h), port) {
			return errBeyondSandbox
		}
		return nil
	}}
	return d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
}

func (a *App) agentConnect(paneID core.ID, w http.ResponseWriter, req *http.Request) {
	if t, ok := a.tapOf(paneID); ok {
		a.tapConnect(paneID, t, w, req)
		return
	}
	a.keys.mu.Lock()
	b, ok := a.keys.panes[paneID]
	a.keys.mu.Unlock()
	if !ok || !b.proxy {
		http.Error(w, "bento: this tab doesn't go through bento; restart it", http.StatusForbidden)
		return
	}
	host, ps, err := net.SplitHostPort(req.Host)
	port, perr := strconv.Atoi(ps)
	if err != nil || perr != nil {
		http.Error(w, "bento: CONNECT needs a host and a port", http.StatusBadRequest)
		return
	}
	if openAISignInHost(host) {
		a.agentSignedInItself(paneID, b)
		http.Error(w, "bento: "+b.account.Name+" signs in through bento, not inside an agent: sign it in again from bento's balloon or Settings › Accounts", http.StatusForbidden)
		return
	}
	ca := a.agentCA()
	if anthropicHost(host) && port == 443 && ca.CertPath() != "" {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		if rw.Flush() != nil {
			conn.Close()
			return
		}
		a.openAnthropic(paneID, host, &bufferedConn{Conn: conn, r: rw.Reader})
		return
	}
	up, err := b.net.dial(req.Context(), host, port)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, errBeyondSandbox) {
			code = http.StatusForbidden
		}
		http.Error(w, "bento: "+req.Host+": "+err.Error(), code)
		return
	}
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		up.Close()
		return
	}
	_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
	if rw.Flush() != nil {
		conn.Close()
		up.Close()
		return
	}
	splice(&bufferedConn{Conn: conn, r: rw.Reader}, up)
}

func splice(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		if c, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = c.CloseWrite()
		} else {
			_ = dst.Close()
		}
		done <- struct{}{}
	}
	crash.Go("an agent's tunnel, in", func() { cp(a, b) })
	crash.Go("an agent's tunnel, out", func() { cp(b, a) })
	<-done
	<-done
	a.Close()
	b.Close()
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *bufferedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Conn.Close()
}

func (a *App) openAnthropic(paneID core.ID, host string, conn net.Conn) {
	ca := a.agentCA()
	tconn := tls.Server(conn, &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return ca.leaf(host)
		},
	})
	srv := &http.Server{
		Handler:           a.openedHandler(paneID, host),
		ReadHeaderTimeout: 30 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	_ = srv.Serve(&oneConn{c: tconn})
}

type oneConn struct {
	c    net.Conn
	done bool
}

func (l *oneConn) Accept() (net.Conn, error) {
	if l.done {
		return nil, io.EOF
	}
	l.done = true
	return l.c, nil
}

func (l *oneConn) Close() error   { return nil }
func (l *oneConn) Addr() net.Addr { return l.c.LocalAddr() }

func (a *App) openedHandler(paneID core.ID, host string) http.Handler {
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = "https", host, host
			if u, ok := a.Accounts.OpenedURL[host]; ok {
				if to, err := url.Parse(u); err == nil {
					pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
				}
			}
			pr.Out.Header.Del("Proxy-Authorization")
		},
		Transport:     &keyTransport{a: a, paneID: paneID},
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(r.Context().Err(), context.Canceled) {
				return
			}
			var ke keyError
			if errors.As(err, &ke) {
				proxyRefuse(w, http.StatusUnauthorized, "authentication_error", ke.Error())
				return
			}
			proxyRefuse(w, http.StatusBadGateway, "api_error", "bento couldn't reach "+host+": "+err.Error())
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if why := refusedCall(r.Method, r.URL.Path); why != "" {
			if strings.HasPrefix(strings.ToLower(r.URL.Path), "/v1/oauth/token") {
				a.keys.mu.Lock()
				b, ok := a.keys.panes[paneID]
				a.keys.mu.Unlock()
				if ok && b.proxy {
					a.agentSignedInItself(paneID, b)
				}
			}
			proxyRefuse(w, http.StatusForbidden, "permission_error", "bento doesn't let an agent's key be used for "+why+" ("+r.Method+" "+r.URL.Path+")")
			return
		}
		if b, ok := a.modelBinding(paneID, host, r); ok {
			a.modelProxy(paneID, b, r.URL.Path, w, r)
			return
		}
		rp.ServeHTTP(w, r)
	})
}

func (a *App) modelBinding(paneID core.ID, host string, r *http.Request) (keyBinding, bool) {
	if !strings.EqualFold(host, anthropicHostName) || !modelCall(r.Method, r.URL.Path) || !hasStandIn(r.Header) {
		return keyBinding{}, false
	}
	a.keys.mu.Lock()
	b, ok := a.keys.panes[paneID]
	a.keys.mu.Unlock()
	if !ok || !b.proxy {
		return keyBinding{}, false
	}
	return b, true
}

type keyError struct{ msg string }

func (e keyError) Error() string { return e.msg }

type keyTransport struct {
	a      *App
	paneID core.ID
}

func (t *keyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	a := t.a
	a.keys.mu.Lock()
	b, ok := a.keys.panes[t.paneID]
	a.keys.mu.Unlock()
	if !ok || !b.proxy {
		return nil, keyError{"bento: this tab doesn't go through bento; restart it"}
	}
	if !hasStandIn(req.Header) || b.account.Kind == core.AccountGateway {
		return proxyTransport.RoundTrip(req)
	}
	key, _, err := a.proxyKey(req.Context(), b, false)
	if err != nil {
		if !b.test {
			a.keyFailed(b.account, t.paneID, err)
		}
		return nil, keyError{"bento couldn't get " + b.account.Name + "'s key: " + err.Error() + ". Settings › Accounts › " + b.account.Name + "."}
	}
	if !b.test {
		a.keyCame(b.account)
	}
	var body []byte
	again := req.Header.Get("Upgrade") == "" && req.ContentLength >= 0 && req.ContentLength <= proxyMaxBody
	if again && req.Body != nil && req.Body != http.NoBody {
		body, err = io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
	}
	send := func(key secrets.Value) (*http.Response, error) {
		out := req.Clone(req.Context())
		putKey(out.Header, key)
		if again {
			out.Body = io.NopCloser(bytes.NewReader(body))
			if body == nil {
				out.Body = http.NoBody
			}
		}
		return proxyTransport.RoundTrip(out)
	}
	resp, err := send(key)
	if err == nil && again && resp.StatusCode == http.StatusUnauthorized {
		if fresh, _, ferr := a.proxyKey(req.Context(), b, true); ferr == nil && fresh.Reveal() != key.Reveal() {
			resp.Body.Close()
			resp, err = send(fresh)
		}
	}
	return resp, err
}

func hasStandIn(h http.Header) bool {
	return strings.Contains(h.Get("Authorization"), proxyStandIn) || strings.Contains(h.Get("X-Api-Key"), proxyStandIn)
}

func putKey(h http.Header, key secrets.Value) {
	for _, name := range []string{"Authorization", "X-Api-Key"} {
		if v := h.Get(name); strings.Contains(v, proxyStandIn) {
			h.Set(name, strings.ReplaceAll(v, proxyStandIn, key.Reveal()))
		}
	}
}

var proxyTransport = &http.Transport{
	Proxy:                 nil,
	DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	TLSHandshakeTimeout:   15 * time.Second,
	MaxIdleConns:          32,
	IdleConnTimeout:       90 * time.Second,
	ResponseHeaderTimeout: 0,
}

func (a *App) agentCA() *agentCA {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if a.Accounts.CADir == "" {
		return nil
	}
	if a.keys.ca == nil {
		a.keys.ca = &agentCA{dir: a.Accounts.CADir, fsys: a.Files}
	}
	return a.keys.ca
}

const sandboxCAPath = "/tmp/bento/agents-ca.pem"

func tunnelRuleOf(sb core.Sandbox) tunnelRule {
	r := tunnelRule{mode: sb.Network}
	for _, e := range sb.Except {
		r.except = append(r.except, e.Address)
	}
	for _, p := range sb.Ports {
		r.ports = append(r.ports, p.Port)
	}
	return r
}

func (a *App) setTunnelRule(paneID core.ID, r tunnelRule) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if b, ok := a.keys.panes[paneID]; ok {
		b.net = r
		a.keys.panes[paneID] = b
	}
}
