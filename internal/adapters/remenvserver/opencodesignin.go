package remenvserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const opencodeHost = "opencode.ai"

var (
	opencodeUpstream *url.URL
	opencodeConsole  = "https://" + opencodeHost + "/console"
)

var opencodeTransport http.RoundTripper = &http.Transport{
	Proxy:               nil,
	DialContext:         (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout: 15 * time.Second,
	MaxIdleConns:        32,
	IdleConnTimeout:     90 * time.Second,
}

var opencodeRenewClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

const (
	opencodeRenewBefore = 5 * time.Minute
	opencodeRenewAhead  = 2 * chatgptRenewEvery
	opencodeForcedEvery = time.Minute
	opencodeClientID    = "opencode-cli"
)

var errOpencodeGone = errors.New("this remote environment's OpenCode sign-in can't be renewed any more: sign in again on its page")

type opencodeOpened struct {
	s       *Server
	device  string
	account string
}

func (s *Server) opencodeOpenedFor(device, account string) (*opencodeOpened, error) {
	if !remenv.ValidItemID(account) {
		return nil, errors.New("an OpenCode sign-in's account is 1 to 64 letters, digits, - or _")
	}
	k, ok := s.keys.get(device, account)
	if !ok || k.kind != remenv.KeyOpencode {
		return nil, errors.New("this remote environment holds no OpenCode sign-in of this Mac's: sign in on its page")
	}
	return &opencodeOpened{s: s, device: device, account: account}, nil
}

func (p *netProxy) opensOpencode(target string) bool {
	if p.opencode == nil || p.ca == nil {
		return false
	}
	host, port, err := net.SplitHostPort(target)
	return err == nil && port == "443" && strings.EqualFold(host, opencodeHost)
}

func (o *opencodeOpened) handler() http.Handler {
	h := agent.ThroughBentoHandler(opencodeHost, opencodeUpstream, opencodeTransport, o.access, refuseOpencode)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxModelBody)
		h.ServeHTTP(w, r)
	})
}

func (o *opencodeOpened) access(ctx context.Context, id string, fresh bool) (string, error) {
	k, ok := o.s.keys.get(o.device, o.account)
	if !ok || k.kind != remenv.KeyOpencode {
		return "", errors.New("bento: this remote environment holds no OpenCode sign-in of this Mac's any more: sign in on its page")
	}
	if id != k.accountID {
		return "", errors.New("bento: this stand-in isn't the OpenCode sign-in this remote environment holds")
	}
	return o.s.opencodeAccess(ctx, o.device, o.account, fresh)
}

func refuseOpencode(w http.ResponseWriter, code int, kind, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": msg}})
}

func opencodeDue(expires, now time.Time, ahead time.Duration) bool {
	return !expires.IsZero() && expires.Sub(now) < ahead
}

func (s *Server) opencodeAccess(ctx context.Context, device, account string, forced bool) (string, error) {
	return s.opencodeRenewIf(ctx, device, account, forced, opencodeRenewBefore)
}

func (s *Server) opencodeRenewIf(ctx context.Context, device, account string, forced bool, ahead time.Duration) (string, error) {
	mu := s.keys.renewLock(device, account)
	mu.Lock()
	defer mu.Unlock()
	s.keys.renewing.RLock()
	defer s.keys.renewing.RUnlock()
	k, ok := s.keys.get(device, account)
	if !ok || k.kind != remenv.KeyOpencode {
		return "", errOpencodeGone
	}
	now := time.Now()
	due := opencodeDue(k.expires, now, ahead) || forced && now.Sub(k.lastRefresh) >= opencodeForcedEvery
	if !due {
		return k.key, nil
	}
	renewed, err := renewOpencode(context.WithoutCancel(ctx), k.refresh)
	switch {
	case errors.Is(err, errOpencodeGone):
		s.keys.forget(device, account)
		s.keys.notify(device, &remenvv1.KeyRenewed{Account: account, Gone: true})
		s.logf("an OpenCode sign-in can't be renewed any more: forgotten")
		return "", err
	case err != nil:
		return k.key, nil
	}
	if cur, ok := s.keys.get(device, account); !ok || cur.refresh != k.refresh {
		return "", errOpencodeGone
	}
	k.key, k.refresh, k.expires, k.lastRefresh = renewed.access, renewed.refresh, renewed.expires, now
	_ = s.keys.put(device, account, k)
	s.keys.notify(device, &remenvv1.KeyRenewed{Account: account, AccessToken: k.key, RefreshToken: k.refresh,
		LastRefresh: timestamppb.New(k.lastRefresh), Expires: timestamppb.New(k.expires)})
	s.logf("an OpenCode sign-in was renewed (kept in memory only)")
	return k.key, nil
}

type opencodeRenewed struct {
	access, refresh string
	expires         time.Time
}

func renewOpencode(ctx context.Context, refresh string) (opencodeRenewed, error) {
	body, _ := json.Marshal(map[string]string{"grant_type": "refresh_token", "refresh_token": refresh, "client_id": opencodeClientID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, opencodeConsole+"/auth/device/token", bytes.NewReader(body))
	if err != nil {
		return opencodeRenewed{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := opencodeRenewClient.Do(req)
	if err != nil {
		return opencodeRenewed{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && (e.Error == "invalid_grant" || e.Error == "unauthorized_client" || e.Error == "access_denied") {
			return opencodeRenewed{}, errOpencodeGone
		}
	}
	if resp.StatusCode != http.StatusOK {
		return opencodeRenewed{}, fmt.Errorf("OpenCode's console answered %d", resp.StatusCode)
	}
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		In      int64  `json:"expires_in"`
	}
	if json.Unmarshal(b, &t) != nil || checkKey(t.Access) != nil {
		return opencodeRenewed{}, errors.New("OpenCode's console answered no access token")
	}
	out := opencodeRenewed{access: t.Access, refresh: t.Refresh, expires: time.Now().Add(time.Duration(t.In) * time.Second)}
	if out.refresh == "" {
		out.refresh = refresh
	}
	if t.In <= 0 {
		out.expires = time.Now().Add(time.Hour)
	}
	return out, nil
}
