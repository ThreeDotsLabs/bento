package httpsroute

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
)

func AnthropicHost(host string) bool {
	return strings.EqualFold(host, "api.anthropic.com")
}

func OpenAISignInHost(host string) bool {
	return strings.EqualFold(host, "auth.openai.com")
}

func TokenExchange(path string) bool {
	p := strings.ToLower(path)
	return strings.HasPrefix(p, "/v1/oauth/token") || strings.HasPrefix(p, "/v1/token")
}

func KeyGoes(path string, h http.Header, standIn string) bool {
	return HasStandIn(h, standIn) && !TokenExchange(path)
}

func RefusedCall(method, path string) string {
	p := strings.ToLower(path)
	write := method != http.MethodGet && method != http.MethodHead
	switch {
	case strings.Contains(p, "create_api_key"):
		return "creating an API key"
	case strings.HasPrefix(p, "/api/oauth/local_pairing"), strings.Contains(p, "trusted_device"):
		return "pairing a device"
	case write && strings.HasPrefix(p, "/v1/organizations/"):
		return "an organization's administration"
	case write && strings.HasPrefix(p, "/api/oauth/organizations/") && billingPath(p):
		return "an organization's billing"
	}
	return ""
}

func Refused(why, method, path string) string {
	return "bento doesn't let an agent's key be used for " + why + " (" + method + " " + path + ")"
}

func billingPath(p string) bool {
	for _, w := range []string{"/payment_method", "/setup_overage_billing", "/overage_spend_limit", "/overage_credit_grant", "/prepaid", "/contracts/", "/billing/"} {
		if strings.Contains(p, w) {
			return true
		}
	}
	return false
}

const (
	NetOpen    = "open"
	NetHost    = "host"
	NetNoLocal = string(netgate.NoLocal)
	NetListed  = string(netgate.Listed)
)

type TunnelRule struct {
	Mode    string
	Except  []string
	Ports   []int
	LAN     bool
	SignIns []string
	Reach   func(ctx context.Context, host string, port int) (net.Conn, error) `json:"-"`
}

func (r TunnelRule) signsInAt(host string) bool {
	for _, h := range r.SignIns {
		if strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}

var Anywhere = TunnelRule{Mode: NetOpen}

var OwnAddresses = func() []net.IP {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			out = append(out, n.IP)
		}
	}
	return out
}

func (r TunnelRule) OnlyListed() bool {
	p, _, ok := r.parts()
	return ok && p.Internet == netgate.OnlyListed
}

func OwnCredentials(h http.Header, standIn string) bool {
	for _, name := range []string{"Authorization", "X-Api-Key"} {
		for _, v := range h.Values(name) {
			if v != "" && !strings.Contains(v, standIn) {
				return false
			}
		}
	}
	return true
}

func Bearer(h http.Header) string {
	v := h.Get("Authorization")
	if len(v) > 7 && strings.EqualFold(v[:7], "bearer ") {
		return strings.TrimSpace(v[7:])
	}
	return ""
}

func (r TunnelRule) parts() (p netgate.Parts, anywhere, ok bool) {
	if r.Mode == NetOpen || r.Mode == NetHost {
		return netgate.Parts{}, true, true
	}
	p, ok = netgate.Mode(r.Mode).Parts()
	if r.LAN && p.Internet != netgate.OnlyListed {
		p.Local = true
	}
	return p, ok && p.Internet == netgate.EveryPort && p.MacPorts && p.Local, ok
}

func (r TunnelRule) Allows(ip net.IP, port int) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	p, anywhere, known := r.parts()
	switch {
	case anywhere:
		return true
	case !known:
		return false
	}
	if port <= 0 || port > 65535 {
		return false
	}
	if a.IsLoopback() || a.IsUnspecified() || own(ip) {
		if p.MacPorts || containsInt(r.Ports, port) {
			return true
		}
		for _, e := range r.Except {
			if exceptionMatches(e, ip, port) {
				return true
			}
		}
		return false
	}
	if r.LAN && p.Internet != netgate.OnlyListed {
		v4 := a
		if netgate.NAT64.Contains(a) {
			b := a.As16()
			v4 = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
		}
		for _, n := range netgate.NeverRanges {
			if n.Contains(a) || n.Contains(v4) || own(v4.AsSlice()) {
				return false
			}
		}
		return p.Internet == netgate.EveryPort || port == 443
	}
	g := netgate.Gate{Mode: p.Mode()}
	for _, e := range r.Except {
		if ts, ok := netgate.ParseTarget(e, netip.Addr{}, lookupAddrs); ok {
			g.Allow = append(g.Allow, ts...)
		}
	}
	allowed, _ := g.Check(a, uint16(port), true)
	return allowed && !ownSpelled(a)
}

func ownSpelled(a netip.Addr) bool {
	if !netgate.NAT64.Contains(a) {
		return false
	}
	b := a.As16()
	return own(net.IPv4(b[12], b[13], b[14], b[15]))
}

func lookupAddrs(name string) ([]netip.Addr, error) {
	ips, err := net.LookupIP(name)
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, ip := range ips {
		if a, ok := netip.AddrFromSlice(ip); ok {
			out = append(out, a.Unmap())
		}
	}
	return out, nil
}

func own(ip net.IP) bool {
	for _, o := range OwnAddresses() {
		if o.Equal(ip) {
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

var ErrBeyondSandbox = errors.New("beyond what the tab's sandbox reaches")

func (r TunnelRule) Dial(ctx context.Context, host string, port int) (net.Conn, error) {
	allows := r.Allows
	if p, _, ok := r.parts(); ok && p.Internet == netgate.OnlyListed {
		switch why := r.ListedRefuses(host, port); {
		case why == "", port == 443 && r.signsInAt(host):
			allows = func(ip net.IP, port int) bool { return r.Allows(ip, port) || listedAddrAllows(p, ip, port) }
		case p.Local && netgate.LocalLets(host):
		default:
			return nil, ListedRefusal{Why: why}
		}
	}
	if r.Reach != nil {
		return r.Reach(ctx, host, port)
	}
	d := net.Dialer{Timeout: 15 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		h, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if !allows(net.ParseIP(h), port) {
			return ErrBeyondSandbox
		}
		return nil
	}}
	return d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
}

type ListedRefusal struct{ Why string }

func (e ListedRefusal) Error() string        { return ErrBeyondSandbox.Error() + ": " + e.Why }
func (e ListedRefusal) Is(target error) bool { return target == ErrBeyondSandbox }

const (
	WhyNotListed     = netgate.WhyNotListed
	WhyAddressListed = netgate.WhyAddressListed
	WhyWildcard      = netgate.WhyWildcard
	WhyModelHost     = netgate.WhyModelHost
)

func (r TunnelRule) ListedRefuses(host string, port int) string {
	return netgate.ListedRefuses(r.Except, host, port)
}

func listedAddrAllows(p netgate.Parts, ip net.IP, port int) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	if a.IsLoopback() || a.IsUnspecified() || own(ip) || ownSpelled(a) {
		return p.MacPorts
	}
	allowed, why := netgate.Gate{Mode: p.Mode()}.Check(a, uint16(port), true)
	return allowed || why == netgate.WhyOnly
}

func NotOpened(who, host string, port int, err error) string {
	to := host
	if port != 443 {
		to = net.JoinHostPort(host, strconv.Itoa(port))
	}
	var listed ListedRefusal
	if errors.As(err, &listed) {
		return who + " didn't connect to " + to + ": " + listed.Why
	}
	if errors.Is(err, ErrBeyondSandbox) {
		return who + " didn't connect to " + to + ": it is " + ErrBeyondSandbox.Error()
	}
	return who + " couldn't reach " + to + ": " + said.Of(err)
}

func HasStandIn(h http.Header, standIn string) bool {
	return strings.Contains(h.Get("Authorization"), standIn) || strings.Contains(h.Get("X-Api-Key"), standIn)
}

func PutKey(h http.Header, standIn, key string) {
	for _, name := range []string{"Authorization", "X-Api-Key"} {
		if v := h.Get(name); strings.Contains(v, standIn) {
			h.Set(name, strings.ReplaceAll(v, standIn, key))
		}
	}
}

func Splice(a, b net.Conn, spawn func(name string, f func())) {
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
	spawn("an agent's tunnel, in", func() { cp(a, b) })
	spawn("an agent's tunnel, out", func() { cp(b, a) })
	<-done
	<-done
	a.Close()
	b.Close()
}

func MakeCA() (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "bento's agents (this Mac only)", Organization: []string{"bento"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), nil
}

type CA struct {
	Cert *x509.Certificate
	Key  *ecdsa.PrivateKey

	mu     sync.Mutex
	leaves map[string]*tls.Certificate
}

func ParseCA(certPEM, keyPEM []byte) (*CA, error) {
	cp, _ := pem.Decode(certPEM)
	kp, _ := pem.Decode(keyPEM)
	if cp == nil || kp == nil {
		return nil, errors.New("not PEM")
	}
	cert, err := x509.ParseCertificate(cp.Bytes)
	if err != nil {
		return nil, err
	}
	key, err := x509.ParseECPrivateKey(kp.Bytes)
	if err != nil {
		return nil, err
	}
	return &CA{Cert: cert, Key: key}, nil
}

func (c *CA) Leaf(host string) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if l, ok := c.leaves[host]; ok && time.Now().Before(l.Leaf.NotAfter.Add(-time.Hour)) {
		return l, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(0, 0, 7),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, c.Cert, &key.PublicKey, c.Key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	l := &tls.Certificate{Certificate: [][]byte{der, c.Cert.Raw}, PrivateKey: key, Leaf: leaf}
	if c.leaves == nil {
		c.leaves = map[string]*tls.Certificate{}
	}
	c.leaves[host] = l
	return l, nil
}

func serial() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		panic(err)
	}
	return n
}

func Open(ca *CA, host string, conn net.Conn, h http.Handler) {
	tconn := tls.Server(conn, &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return ca.Leaf(host)
		},
	})
	srv := &http.Server{
		Handler:           h,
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
