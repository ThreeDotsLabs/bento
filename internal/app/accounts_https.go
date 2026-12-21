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
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

type tunnelRule = httpsroute.TunnelRule

func (a *App) agentConnect(paneID core.ID, w http.ResponseWriter, req *http.Request) {
	b, own, ok := a.tunnelBinding(paneID)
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
	if httpsroute.OpenAISignInHost(host) && b.account.ID != "" {
		a.agentSignedInItself(paneID, b)
		http.Error(w, "bento: "+b.account.Name+" signs in through bento, not inside an agent: sign in on bento's balloon, or Settings › Accounts", http.StatusForbidden)
		return
	}
	if port == 443 && a.carriesOwnSignInAt(paneID, host) && a.agentCA().CertPath() != "" {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		if rw.Flush() != nil {
			conn.Close()
			return
		}
		a.openThroughBento(host, &bufferedConn{Conn: conn, r: rw.Reader})
		return
	}
	signIn := own && b.passive && b.net.OnlyListed() && agent.RenewsSignInAt(host)
	opens := own && httpsroute.AnthropicHost(host) || signIn
	ca := a.agentCA()
	if opens && port == 443 && ca.CertPath() != "" {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		if rw.Flush() != nil {
			conn.Close()
			return
		}
		if signIn {
			a.openSignInHost(paneID, host, &bufferedConn{Conn: conn, r: rw.Reader})
			return
		}
		a.openAnthropic(paneID, host, &bufferedConn{Conn: conn, r: rw.Reader})
		return
	}
	dialHost, dialPort := host, port
	if to, ok := a.Accounts.TunnelTo[host]; ok {
		if h, ps, err := net.SplitHostPort(to); err == nil {
			if p, err := strconv.Atoi(ps); err == nil {
				dialHost, dialPort = h, p
			}
		}
	}
	up, err := b.net.Dial(req.Context(), dialHost, dialPort)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, httpsroute.ErrBeyondSandbox) {
			code = http.StatusForbidden
		}
		http.Error(w, httpsroute.NotOpened("bento", host, port, err), code)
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

func splice(a, b net.Conn) { httpsroute.Splice(a, b, crash.Go) }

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
	ca, err := a.agentCA().shared()
	if err != nil {
		conn.Close()
		return
	}
	httpsroute.Open(ca, host, conn, a.openedHandler(paneID, host))
}

func (a *App) openSignInHost(paneID core.ID, host string, conn net.Conn) {
	ca, err := a.agentCA().shared()
	if err != nil {
		conn.Close()
		return
	}
	httpsroute.Open(ca, host, conn, httpsroute.SignInOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := a.passiveBinding(paneID)
		if !ok {
			proxyRefuse(w, http.StatusForbidden, "permission_error", "bento: this tab doesn't go through bento; restart it")
			return
		}
		a.passOn(paneID, b, host, w, r)
	})))
}

const WhyNotOwnAccount = httpsroute.WhyNotOwnKey

func ownKeyRefuses(b keyBinding, h http.Header) string {
	if !b.net.OnlyListed() || b.passive || httpsroute.OwnCredentials(h, proxyStandIn) {
		return ""
	}
	return WhyNotOwnAccount
}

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
			proxyRefuse(w, http.StatusBadGateway, "api_error", unreached(host, err))
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.keys.mu.Lock()
		bound, ok := a.keys.panes[paneID]
		a.keys.mu.Unlock()
		if ok {
			if why := ownKeyRefuses(bound, r.Header); why != "" {
				proxyRefuse(w, http.StatusForbidden, "permission_error", "bento: "+why)
				return
			}
		}
		if b, ok := a.passiveBinding(paneID); ok {
			a.passOn(paneID, b, host, w, r)
			return
		}
		if httpsroute.KeyGoes(r.URL.Path, r.Header, proxyStandIn) {
			if why := httpsroute.RefusedCall(r.Method, r.URL.Path); why != "" {
				proxyRefuse(w, http.StatusForbidden, "permission_error", httpsroute.Refused(why, r.Method, r.URL.Path))
				return
			}
		}
		if b, ok := a.modelBinding(paneID, host, r); ok {
			a.modelProxy(paneID, b, r.URL.Path, w, r)
			return
		}
		rp.ServeHTTP(w, r)
	})
}

func (a *App) modelBinding(paneID core.ID, host string, r *http.Request) (keyBinding, bool) {
	if !strings.EqualFold(host, anthropicHostName) || !modelRequest(r) || !hasStandIn(r.Header) {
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

func (a *App) passiveBinding(paneID core.ID) (keyBinding, bool) {
	a.keys.mu.Lock()
	b, ok := a.keys.panes[paneID]
	a.keys.mu.Unlock()
	return b, ok && b.proxy && b.passive
}

func (a *App) passOn(paneID core.ID, b keyBinding, host string, w http.ResponseWriter, r *http.Request) {
	if strings.EqualFold(host, anthropicHostName) && modelRequest(r) {
		a.modelProxy(paneID, b, r.URL.Path, w, r)
		return
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = "https", host, pr.In.Host
			if u, ok := a.Accounts.OpenedURL[host]; ok {
				if to, err := url.Parse(u); err == nil {
					pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
				}
			}
		},
		Transport:     passiveTransport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(r.Context().Err(), context.Canceled) {
				return
			}
			proxyRefuse(w, http.StatusBadGateway, "api_error", unreached(host, err))
		},
	}
	rp.ServeHTTP(w, r)
}

func (a *App) passiveSend(req *http.Request, acc core.Account, path string, body []byte) (*http.Response, error) {
	target := a.proxyBase(acc) + path
	if req.URL.RawQuery != "" {
		target += "?" + req.URL.RawQuery
	}
	out, err := http.NewRequestWithContext(req.Context(), req.Method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out.Host = req.Host
	for k, vs := range req.Header {
		if !hopByHop(k) {
			out.Header[k] = vs
		}
	}
	if _, ok := req.Header["User-Agent"]; !ok {
		out.Header["User-Agent"] = []string{""}
	}
	return passiveTransport.RoundTrip(out)
}

var passiveTransport = &http.Transport{
	Proxy:                 nil,
	DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	TLSHandshakeTimeout:   15 * time.Second,
	MaxIdleConns:          32,
	IdleConnTimeout:       90 * time.Second,
	ResponseHeaderTimeout: 0,
	DisableCompression:    true,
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
	if !httpsroute.KeyGoes(req.URL.Path, req.Header, proxyStandIn) || b.account.Kind == core.AccountGateway {
		return proxyTransport.RoundTrip(req)
	}
	key, _, err := a.proxyKey(req.Context(), b, false)
	if err != nil {
		if !b.test {
			a.keyFailed(b.account, t.paneID, err)
		}
		return nil, keyError{keyRefusal(b.account, err, core.SignInTrouble{})}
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

func hasStandIn(h http.Header) bool { return httpsroute.HasStandIn(h, proxyStandIn) }

func putKey(h http.Header, key secrets.Value) { httpsroute.PutKey(h, proxyStandIn, key.Reveal()) }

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
	run := sandbox.NetworkRun(sb.Type, sb.Net())
	if !sb.On() || run.Parts.Open() {
		return httpsroute.Anywhere
	}
	parts := run.Parts
	r := tunnelRule{}
	if sb.Type == core.SandboxMac {
		if parts.Internet != core.InternetListed {
			r.LAN, parts.Local = true, false
		}
		for _, p := range sb.Ports {
			r.Ports = append(r.Ports, p.Port)
		}
	}
	r.Mode = string(sandbox.GateParts(parts).Mode())
	if sb.Type == core.SandboxMac && parts.Internet != core.InternetListed {
		return r
	}
	for _, e := range sb.Except {
		r.Except = append(r.Except, e.Address)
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
	for p, b := range a.keys.providers[paneID] {
		b.net = r
		a.keys.providers[paneID][p] = b
	}
}

func (a *App) tunnelBinding(paneID core.ID) (b keyBinding, own, ok bool) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if b, ok := a.keys.panes[paneID]; ok {
		return b, true, true
	}
	for _, p := range core.Providers {
		if b, ok := a.keys.providers[paneID][p]; ok {
			return b, false, true
		}
	}
	if r, ok := a.keys.tunnels[paneID]; ok {
		return keyBinding{proxy: true, net: r}, false, true
	}
	return keyBinding{}, false, false
}
