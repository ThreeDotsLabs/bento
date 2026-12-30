package machelper

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func connectOf(c net.Conn, br *bufio.Reader) (token string, ok bool) {
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = c.SetReadDeadline(time.Time{}) }()
	if b, err := br.Peek(len(http.MethodConnect) + 1); err != nil || string(b) != http.MethodConnect+" " {
		return "", false
	}
	head, ok := peekUntil(br, "\r\n\r\n", 16<<10)
	if !ok {
		return "", false
	}
	req, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(head)))
	if err != nil {
		return "", false
	}
	user, pass, ok := proxyAuth(req.Header.Get("Proxy-Authorization"))
	if !ok || user != agent.ProxyUser || pass == "" {
		return "", false
	}
	return pass, true
}

func peekUntil(br *bufio.Reader, sep string, max int) ([]byte, bool) {
	for {
		b, _ := br.Peek(br.Buffered())
		if i := bytes.Index(b, []byte(sep)); i >= 0 {
			return b[:i+len(sep)], true
		}
		if len(b) >= max {
			return nil, false
		}
		if _, err := br.Peek(len(b) + 1); err != nil {
			return nil, false
		}
	}
}

func proxyAuth(h string) (user, pass string, ok bool) {
	req := http.Request{Header: http.Header{"Authorization": {h}}}
	return req.BasicAuth()
}

func (r *relay) serveConnect(c net.Conn, br *bufio.Reader, k helper.KeptKey) {
	ctx, done := r.answering(c)
	end := func() {
		done()
		_ = c.Close()
	}
	req, err := http.ReadRequest(br)
	if err != nil {
		end()
		return
	}
	refuse := func(code int, msg string) {
		_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", code, http.StatusText(code), len(msg), msg)
		end()
	}
	host, ps, err := net.SplitHostPort(req.Host)
	port, perr := strconv.Atoi(ps)
	if err != nil || perr != nil {
		refuse(http.StatusBadRequest, "bento: CONNECT needs a host and a port")
		return
	}
	shell := k.Kind == helper.KeyTunnel
	if !shell && httpsroute.OpenAISignInHost(host) {
		refuse(http.StatusForbidden, "bento: "+k.Name+" signs in through bento, not inside an agent: sign in on bento's balloon, or Settings › Accounts")
		return
	}
	in := &peeked{Conn: c, r: br}
	r.mu.Lock()
	ca := r.ca
	r.mu.Unlock()
	if port == 443 && ca != nil && slices.ContainsFunc(k.Carries, func(h string) bool { return strings.EqualFold(h, host) }) {
		if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			end()
			return
		}
		var to *url.URL
		if k.Kind == helper.KeyTunnel && k.Base != "" {
			to, _ = url.Parse(k.Base)
		}
		httpsroute.Open(ca, host, &onClose{Conn: in, f: done}, agent.ThroughBentoHandler(host, to, httppool.PassThrough(), r.carriedAccess, modelroute.Refuse))
		return
	}
	signIn := !shell && k.Kind == helper.KeyPassive && k.Net.OnlyListed() && agent.RenewsSignInAt(host)
	opens := !shell && httpsroute.AnthropicHost(host) || signIn
	if opens && port == 443 && ca != nil {
		if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			end()
			return
		}
		h := r.openedHandler(host, k)
		if signIn {
			h = httpsroute.SignInOnly(r.passiveHandler(host, k))
		}
		httpsroute.Open(ca, host, &onClose{Conn: in, f: done}, h)
		return
	}
	up, err := dialTunnel(k.Net, ctx, host, port)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, httpsroute.ErrBeyondSandbox) {
			code = http.StatusForbidden
		}
		refuse(code, httpsroute.NotOpened("Bento's daemon", host, port, err))
		return
	}
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		up.Close()
		end()
		return
	}
	httpsroute.Splice(in, up, func(_ string, f func()) { go f() })
	done()
}

var dialTunnel = httpsroute.TunnelRule.Dial

func (r *relay) carriedAccess(ctx context.Context, id string, _ bool) (string, error) {
	r.mu.Lock()
	c, ok := r.carried[id]
	r.mu.Unlock()
	if !ok {
		return "", errors.New("bento's daemon holds no token of this sign-in of this Mac's: open bento")
	}
	now := time.Now()
	if c.ExpiresAt.IsZero() || now.Add(carriedRenewAhead).Before(c.ExpiresAt) {
		return c.Access, nil
	}
	access, err := r.macSignIns.Access(ctx, id, false, now, now.Add(time.Minute), agent.ReadThisMacsSignIns, agent.Launch{Files: files.OS{}})
	if err != nil {
		if now.Before(c.ExpiresAt) {
			return c.Access, nil
		}
		return "", fmt.Errorf("this Mac's sign-in ran out while bento was closed, and bento's daemon couldn't read it again on this Mac (%v): open bento", err)
	}
	return access, nil
}

const carriedRenewAhead = 5 * time.Minute

func (r *relay) openedHandler(host string, k helper.KeptKey) http.Handler {
	h := r.openedHandlerOf(host, k)
	if !k.Net.OnlyListed() {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if why := r.ownAccountRefuses(k, req); why != "" {
			modelroute.Refuse(w, http.StatusForbidden, "permission_error", why)
			return
		}
		h.ServeHTTP(w, req)
	})
}

func (r *relay) ownAccountRefuses(k helper.KeptKey, req *http.Request) string {
	if k.Kind == helper.KeyPassive || httpsroute.OwnCredentials(req.Header, modelroute.StandIn) {
		return ""
	}
	return "bento: " + httpsroute.WhyNotOwnKey
}

func (r *relay) openedHandlerOf(host string, k helper.KeptKey) http.Handler {
	if k.Kind == helper.KeyPassive {
		return r.passiveHandler(host, k)
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = "https", host, host
			if strings.EqualFold(host, anthropicAPI) && k.Kind == helper.KeyAPI {
				if to, err := url.Parse(k.Base); err == nil {
					pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
				}
			}
			pr.Out.Header.Del("Proxy-Authorization")
			if k.Kind == helper.KeyAPI {
				key := k.Key
				if nk, ok := r.keyOfTerm(k.Term, k.Kind); ok && nk.Account == "" && nk.Key != "" {
					key = nk.Key
				}
				httpsroute.PutKey(pr.Out.Header, modelroute.StandIn, key)
			}
		},
		Transport:     againOn401{r: r, k: k, base: openedTransport, put: func(h http.Header, key string) { httpsroute.PutKey(h, modelroute.StandIn, key) }},
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			if errors.Is(req.Context().Err(), context.Canceled) {
				return
			}
			modelroute.Refuse(w, http.StatusBadGateway, "api_error", "Bento's daemon couldn't reach "+host+": "+said.Of(err))
		},
	}
	untouched := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = "https", host, host
			if strings.EqualFold(host, anthropicAPI) && k.Kind == helper.KeyAPI {
				if to, err := url.Parse(k.Base); err == nil {
					pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
				}
			}
			pr.Out.Header.Del("Proxy-Authorization")
		},
		Transport:     openedTransport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler:  rp.ErrorHandler,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !httpsroute.KeyGoes(req.URL.Path, req.Header, modelroute.StandIn) {
			untouched.ServeHTTP(w, req)
			return
		}
		if why := httpsroute.RefusedCall(req.Method, req.URL.Path); why != "" {
			modelroute.Refuse(w, http.StatusForbidden, "permission_error", httpsroute.Refused(why, req.Method, req.URL.Path))
			return
		}
		if strings.EqualFold(host, anthropicAPI) && k.Kind == helper.KeyAPI {
			if req.Body != nil && req.Body != http.NoBody {
				body, err := io.ReadAll(io.LimitReader(req.Body, maxModelBody+1))
				_ = req.Body.Close()
				if err != nil || len(body) > maxModelBody {
					modelroute.Refuse(w, http.StatusBadRequest, "invalid_request_error", "bento: could not read the model request within its size limit")
					return
				}
				req.Body = io.NopCloser(bytes.NewReader(body))
				req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
			}
			r.counted(k, false, rp).ServeHTTP(w, req)
			return
		}
		rp.ServeHTTP(w, req)
	})
}

func (r *relay) passiveHandler(host string, k helper.KeptKey) http.Handler {
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = "https", host, pr.In.Host
			if strings.EqualFold(host, anthropicAPI) {
				if to, err := url.Parse(k.Base); err == nil && to.Host != "" {
					pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
				}
			}
			if u, ok := r.openedURL[host]; ok {
				if to, err := url.Parse(u); err == nil {
					pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
				}
			}
		},
		Transport:     passiveTransport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			if errors.Is(req.Context().Err(), context.Canceled) {
				return
			}
			modelroute.Refuse(w, http.StatusBadGateway, "api_error", "Bento's daemon couldn't reach "+host+": "+said.Of(err))
		},
	}
	if !strings.EqualFold(host, anthropicAPI) {
		return rp
	}
	return r.counted(k, false, rp)
}

var passiveTransport = &http.Transport{
	Proxy:               nil,
	DialContext:         (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout: 15 * time.Second,
	MaxIdleConns:        32,
	IdleConnTimeout:     90 * time.Second,
	DisableCompression:  true,
}

const anthropicAPI = "api.anthropic.com"

var openedTransport = &http.Transport{
	Proxy:               nil,
	DialContext:         (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout: 15 * time.Second,
	MaxIdleConns:        32,
	IdleConnTimeout:     90 * time.Second,
}

type peeked struct {
	net.Conn
	r *bufio.Reader
}

func (c *peeked) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *peeked) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Conn.Close()
}

type onClose struct {
	net.Conn
	f    func()
	once sync.Once
}

func (c *onClose) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.f)
	return err
}

func keyAskOf(c net.Conn, br *bufio.Reader) (token string, ok bool) {
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = c.SetReadDeadline(time.Time{}) }()
	line, ok := peekUntil(br, "\r\n", 4096)
	if !ok {
		return "", false
	}
	method, rest, _ := strings.Cut(string(line[:len(line)-2]), " ")
	target, _, _ := strings.Cut(rest, " ")
	parts := strings.Split(strings.TrimPrefix(target, "/"), "/")
	if method != http.MethodGet || len(parts) != 3 || parts[0] != "hook" || parts[2] != "key" {
		return "", false
	}
	return parts[1], true
}

func answerKeyAsk(c net.Conn, br *bufio.Reader) {
	defer c.Close()
	if _, err := http.ReadRequest(br); err != nil {
		return
	}
	_, _ = fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nCache-Control: no-store\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(modelroute.StandIn), modelroute.StandIn)
}
