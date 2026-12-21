package remenvserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const AgentCAPath = "/run/bento/ca.pem"

const (
	caCertName = "agents-ca.pem"
	caKeyName  = "agents-ca-key.pem"
)

type agentCA struct {
	once sync.Once
	ca   *httpsroute.CA
	file string
	err  error
}

func (s *Server) agentCA() (*httpsroute.CA, string, error) {
	s.ca.once.Do(func() {
		s.ca.ca, s.ca.file, s.ca.err = loadOrMakeCA(StateDir(s.Home))
	})
	return s.ca.ca, s.ca.file, s.ca.err
}

func loadOrMakeCA(dir string) (*httpsroute.CA, string, error) {
	if err := privateDir(dir); err != nil {
		return nil, "", err
	}
	certFile, keyFile := filepath.Join(dir, caCertName), filepath.Join(dir, caKeyName)
	cert, cerr := os.ReadFile(certFile)
	key, kerr := os.ReadFile(keyFile)
	if cerr == nil && kerr == nil {
		ca, err := httpsroute.ParseCA(cert, key)
		if err == nil {
			return ca, certFile, nil
		}
	}
	cert, key, err := httpsroute.MakeCA()
	if err != nil {
		return nil, "", fmt.Errorf("making the agents' certificate authority: %w", err)
	}
	if err := writeFileAtomic(keyFile, key, 0o600); err != nil {
		return nil, "", err
	}
	if err := writeFileAtomic(certFile, cert, 0o644); err != nil {
		return nil, "", err
	}
	ca, err := httpsroute.ParseCA(cert, key)
	return ca, certFile, err
}

func writeFileAtomic(name string, b []byte, mode os.FileMode) error {
	tmp := name + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

func opensAnthropic(r *remenvv1.StartAgentRequest) bool {
	if r.GetShell() {
		return signInAccount(r.GetAccount())
	}
	if codexStart(r) || ownTypeStart(r) || r.GetOpencodeConfig() != "" || len(r.GetProviders()) > 0 {
		return false
	}
	return signInAccount(r.GetAccount())
}

type anthropicOpened struct {
	s      *Server
	device string
	route  modelRoute
}

func (s *Server) openedFor(device string, route modelRoute) *anthropicOpened {
	return &anthropicOpened{s: s, device: device, route: route}
}

var anthropicUpstream = func(host string) *url.URL {
	if strings.EqualFold(host, anthropicAPIHost) {
		u, _ := url.Parse(modelUpstream)
		return u
	}
	return &url.URL{Scheme: "https", Host: host}
}

const anthropicAPIHost = "api.anthropic.com"

var anthropicPassiveTransport http.RoundTripper = &http.Transport{
	Proxy:               nil,
	DialContext:         (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout: 15 * time.Second,
	MaxIdleConns:        32,
	IdleConnTimeout:     90 * time.Second,
	DisableCompression:  true,
}

func (o *anthropicOpened) passiveHandler(host string) http.Handler {
	up := anthropicUpstream(host)
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host = up.Scheme, up.Host
			pr.Out.Host = pr.In.Host
		},
		Transport:     anthropicPassiveTransport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			if errors.Is(req.Context().Err(), context.Canceled) {
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(w, `{"type":"error","error":{"type":"api_error","message":%q}}`, "bento: the remote environment couldn't reach "+host+": "+err.Error())
		},
	}
	var inner http.Handler = rp
	if strings.EqualFold(host, anthropicAPIHost) {
		inner = o.s.countedAnswers(o.device, o.route.owner, o.route.acc.GetId(), intercept.Claude{}, anthropicAnswer, rp)
		inner = o.s.gatedAnswers(o.route.owner, inner)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxModelBody)
		inner.ServeHTTP(w, r)
	})
}

func (o *anthropicOpened) handler(host string) http.Handler {
	return o.passiveHandler(host)
}

func serveOpened(ca *httpsroute.CA, host string, c net.Conn, br io.Reader, h http.Handler) {
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	ended := make(chan struct{})
	httpsroute.Open(ca, host, &endedConn{Conn: c, r: br, ended: ended}, h)
	<-ended
}

type endedConn struct {
	net.Conn
	r     io.Reader
	once  sync.Once
	ended chan struct{}
}

func (c *endedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *endedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { close(c.ended) })
	return err
}
