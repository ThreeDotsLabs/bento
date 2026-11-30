package app

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/claudestore"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

const refreshStandIn = "bento-keeps-this-sign-ins-refresh-token"

type heldSignIn struct {
	AccessToken  string   `json:"accessToken"`
	RefreshToken string   `json:"refreshToken,omitempty"`
	ExpiresAt    int64    `json:"expiresAt,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
	Email        string   `json:"email,omitempty"`
	AccountUUID  string   `json:"accountUuid,omitempty"`
	OrgUUID      string   `json:"organizationUuid,omitempty"`
	OrgName      string   `json:"organizationName,omitempty"`
	ClientID     string   `json:"clientId,omitempty"`
	TokenURL     string   `json:"tokenUrl,omitempty"`
}

func readHeld(raw string) heldSignIn {
	raw = strings.TrimSpace(raw)
	var h heldSignIn
	if strings.HasPrefix(raw, "{") && json.Unmarshal([]byte(raw), &h) == nil {
		return h
	}
	return heldSignIn{AccessToken: raw}
}

func (h heldSignIn) expires() time.Time {
	if h.ExpiresAt <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(h.ExpiresAt)
}

func (a *App) heldSignInOf(id core.ID) (heldSignIn, bool) {
	raw, err := a.accountTokens().Get(id)
	if err != nil || strings.TrimSpace(raw) == "" {
		return heldSignIn{}, false
	}
	return readHeld(raw), true
}

func (a *App) keepHeld(id core.ID, h heldSignIn) error {
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := a.accountTokens().Set(id, string(b)); err != nil {
		return err
	}
	a.forgetKey(id)
	return nil
}

type signInTap struct {
	account core.Account
	want    string
	renew   bool
	done    func(tapResult)
	mu      sync.Mutex
	took    string
}

type tapResult struct {
	held    heldSignIn
	other   bool
	unread  string
	details string
}

func (a *App) tapSignIn(r *sheetRun, acc core.Account) ([]string, error) {
	ca := a.agentCA()
	if a.hooks == nil || ca.CertPath() == "" {
		return nil, errString("bento's HTTPS proxy is off in this build: the sign-in can't go through bento")
	}
	t := &signInTap{account: acc}
	if held, ok := a.heldSignInOf(acc.ID); ok {
		t.want = held.AccountUUID
	}
	gen := r.gen
	t.done = func(res tapResult) { a.post(func() { a.signInTook(r, gen, res) }) }
	r.binding = core.ID(fmt.Sprintf("sign-in-%d", r.gen))
	return a.bindTap(r.binding, t)
}

func (a *App) bindTap(binding core.ID, t *signInTap) ([]string, error) {
	ca := a.agentCA()
	if a.hooks == nil || ca.CertPath() == "" {
		return nil, errString("bento's HTTPS proxy is off in this build: the sign-in can't go through bento")
	}
	a.keys.mu.Lock()
	if a.keys.taps == nil {
		a.keys.taps = map[core.ID]*signInTap{}
	}
	a.keys.taps[binding] = t
	a.keys.mu.Unlock()
	hook := a.hooks.Issue(binding, false).HookURL(a.hooks.Base())
	env := agent.HTTPSEnv(hook, ca.CertPath())
	if len(env) == 0 {
		a.unbindTap(binding)
		return nil, errString("bento's HTTPS proxy has no address for the sign-in")
	}
	return env, nil
}

func (a *App) untapSignIn(r *sheetRun) {
	if r.binding != "" {
		a.unbindTap(r.binding)
		r.binding = ""
	}
}

func (a *App) unbindTap(binding core.ID) {
	a.keys.mu.Lock()
	delete(a.keys.taps, binding)
	a.keys.mu.Unlock()
	if a.hooks != nil {
		a.hooks.Unregister(binding)
	}
}

func (a *App) tapOf(binding core.ID) (*signInTap, bool) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	t, ok := a.keys.taps[binding]
	return t, ok
}

func (a *App) signInTook(r *sheetRun, gen uint64, res tapResult) {
	if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
		return
	}
	now := a.clock()
	switch {
	case res.unread != "":
		a.endSignInRun(r)
		r.view.State = core.SignInUnread
		r.view.Why, r.view.Details = res.unread, res.details
		a.countSignIn(r)
		a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
		a.signInChanged()
	case res.other:
		a.endSignInRun(r)
		r.view.State = core.SignInOther
		r.view.Email, r.view.Org = res.held.Email, firstNonEmpty(res.held.OrgName, res.held.OrgUUID)
		a.countSignIn(r)
		a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
		a.signInChanged()
	case r.view.Adding:
		if _, err := a.addSignedIn(now, r, func(acc core.Account) error { return a.keepHeld(acc.ID, res.held) }); err != nil {
			a.stopSignIn(now, r, firstLine(err.Error())+" · nothing kept")
			return
		}
		a.verifySignIn(now, r, secrets.NewValue(res.held.AccessToken), signInWho{email: res.held.Email, org: firstNonEmpty(res.held.OrgName, res.held.OrgUUID)}, core.SignInTrouble{})
	default:
		if err := a.keepHeld(r.view.Account.ID, res.held); err != nil {
			a.stopSignIn(now, r, "bento couldn't keep the sign-in in the Keychain: "+firstLine(err.Error()))
			return
		}
		a.verifySignIn(now, r, secrets.NewValue(res.held.AccessToken), signInWho{email: res.held.Email, org: firstNonEmpty(res.held.OrgName, res.held.OrgUUID)}, core.SignInTrouble{})
	}
}

func (a *App) tapConnect(binding core.ID, t *signInTap, w http.ResponseWriter, req *http.Request) {
	host, ps, err := net.SplitHostPort(req.Host)
	port, perr := strconv.Atoi(ps)
	if err != nil || perr != nil {
		http.Error(w, "bento: CONNECT needs a host and a port", http.StatusBadRequest)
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
		tconn := tls.Server(&bufferedConn{Conn: conn, r: rw.Reader}, &tls.Config{
			MinVersion: tls.VersionTLS12,
			NextProtos: []string{"http/1.1"},
			GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
				return ca.leaf(host)
			},
		})
		srv := &http.Server{Handler: a.tapHandler(binding, host), ReadHeaderTimeout: 30 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
		_ = srv.Serve(&oneConn{c: tconn})
		return
	}
	up, err := tunnelRule{}.dial(req.Context(), host, port)
	if err != nil {
		http.Error(w, "bento: "+req.Host+": "+err.Error(), http.StatusBadGateway)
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

func (a *App) tapHandler(binding core.ID, host string) http.Handler {
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host, pr.Out.Host = "https", host, host
			if u, ok := a.Accounts.OpenedURL[host]; ok {
				if to, err := url.Parse(u); err == nil {
					pr.Out.URL.Scheme, pr.Out.URL.Host = to.Scheme, to.Host
				}
			}
			pr.Out.Header.Del("Proxy-Authorization")
			if t, ok := a.tapOf(binding); ok {
				if v := pr.Out.Header.Get("Authorization"); strings.Contains(v, proxyStandIn) && t.taken() != "" {
					pr.Out.Header.Set("Authorization", strings.ReplaceAll(v, proxyStandIn, t.taken()))
				}
			}
		},
		Transport:     proxyTransport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t, ok := a.tapOf(binding)
		if !ok {
			proxyRefuse(w, http.StatusForbidden, "permission_error", "bento: this sign-in ended; start it again from its tab")
			return
		}
		if r.Method == http.MethodPost && strings.HasPrefix(strings.ToLower(r.URL.Path), "/v1/oauth/token") {
			a.tapExchange(t, host, w, r)
			return
		}
		rp.ServeHTTP(w, r)
	})
}

func (t *signInTap) taken() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.took
}

func (t *signInTap) take(token string) {
	t.mu.Lock()
	t.took = token
	t.mu.Unlock()
}

func (a *App) tapExchange(t *signInTap, host string, w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		proxyRefuse(w, http.StatusBadRequest, "invalid_request_error", "bento couldn't read the sign-in's request")
		return
	}
	target := "https://" + host
	if u, ok := a.Accounts.OpenedURL[host]; ok {
		target = strings.TrimRight(u, "/")
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target+r.URL.RequestURI(), bytes.NewReader(body))
	if err != nil {
		proxyRefuse(w, http.StatusBadGateway, "api_error", err.Error())
		return
	}
	for k, vs := range r.Header {
		if !hopByHop(k) && http.CanonicalHeaderKey(k) != "Content-Length" && http.CanonicalHeaderKey(k) != "Accept-Encoding" {
			out.Header[k] = vs
		}
	}
	resp, err := proxyTransport.RoundTrip(out)
	if err != nil {
		proxyRefuse(w, http.StatusBadGateway, "api_error", "bento couldn't reach "+host+": "+err.Error())
		return
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		proxyRefuse(w, http.StatusBadGateway, "api_error", "bento couldn't read "+host+"'s answer: "+err.Error())
		return
	}
	if resp.StatusCode != http.StatusOK {
		copyAnswer(w, resp, answer)
		return
	}
	res, given := readTokenAnswer(answer, body, target+r.URL.Path, a.clock(), !t.renew)
	if t.renew && res.unread == "" && res.held.AccountUUID == "" {
		res.held.AccountUUID = t.want
	}
	if res.unread == "" && t.want != "" && res.held.AccountUUID != t.want {
		res.other = true
	}
	if res.unread == "" && !res.other {
		t.take(res.held.AccessToken)
	}
	if given == nil {
		given = answer
	}
	resp.Header.Del("Content-Length")
	copyAnswer(w, resp, given)
	crash.Guard("taking a sign-in", func() { t.done(res) })
}

func copyAnswer(w http.ResponseWriter, resp *http.Response, body []byte) {
	for k, vs := range resp.Header {
		if !hopByHop(k) && http.CanonicalHeaderKey(k) != "Content-Length" && http.CanonicalHeaderKey(k) != "Content-Encoding" {
			w.Header()[k] = vs
		}
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
}

func readTokenAnswer(answer, request []byte, tokenURL string, now time.Time, needAccount bool) (res tapResult, given []byte) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(answer, &fields); err != nil || fields == nil {
		return tapResult{unread: "the answer isn't JSON", details: "POST " + tokenURL + ": the answer isn't JSON (" + strconv.Itoa(len(answer)) + " bytes)"}, nil
	}
	var a struct {
		Access  string  `json:"access_token"`
		Refresh string  `json:"refresh_token"`
		Expires float64 `json:"expires_in"`
		Scope   string  `json:"scope"`
		Account struct {
			UUID  string `json:"uuid"`
			Email string `json:"email_address"`
		} `json:"account"`
		Org struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		} `json:"organization"`
	}
	_ = json.Unmarshal(answer, &a)
	var req struct {
		ClientID string `json:"client_id"`
	}
	_ = json.Unmarshal(request, &req)
	for _, f := range []string{"access_token", "refresh_token"} {
		if _, ok := fields[f]; ok {
			fields[f], _ = json.Marshal(map[string]string{"access_token": proxyStandIn, "refresh_token": refreshStandIn}[f])
		}
	}
	given, _ = json.Marshal(fields)
	var missing []string
	for _, m := range []struct {
		name string
		ok   bool
	}{{"access_token", a.Access != ""}, {"refresh_token", a.Refresh != ""}, {"expires_in", a.Expires > 0}, {"account.uuid", a.Account.UUID != "" || !needAccount}} {
		if !m.ok {
			missing = append(missing, m.name)
		}
	}
	held := heldSignIn{
		AccessToken: a.Access, RefreshToken: a.Refresh,
		Scopes: strings.Fields(a.Scope), Email: a.Account.Email, AccountUUID: a.Account.UUID,
		OrgUUID: a.Org.UUID, OrgName: a.Org.Name, ClientID: req.ClientID, TokenURL: tokenURL,
	}
	if a.Expires > 0 {
		held.ExpiresAt = now.Add(time.Duration(a.Expires * float64(time.Second))).UnixMilli()
	}
	if len(missing) > 0 {
		var names []string
		for k := range fields {
			names = append(names, k)
		}
		return tapResult{held: held, unread: "the answer has no " + strings.Join(missing, ", "),
			details: fmt.Sprintf("POST %s: 200, the answer has no %s; its fields: %s", tokenURL, strings.Join(missing, ", "), strings.Join(slices.Sorted(slices.Values(names)), ", "))}, given
	}
	return tapResult{held: held}, given
}

func claudeKeychainItem(dir string) string { return claudestore.ServiceOf(dir) }

func (a *App) removeSignInDir(dir string, claude bool) {
	_ = a.Files.RemoveAll(dir)
	a.forgetSignInKeychain(dir, claude)
}

func (a *App) forgetSignInKeychain(dir string, claude bool) {
	if claude && a.Accounts.ForgetKeychain != nil {
		_ = a.Accounts.ForgetKeychain(claudeKeychainItem(dir))
	}
}

func (a *App) sweepSignInDirs() {
	if a.Accounts.SignInDir != "" {
		entries, _ := a.Files.ReadDir(a.Accounts.SignInDir)
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), signInDirPrefix) {
				a.removeSignInDir(filepath.Join(a.Accounts.SignInDir, e.Name()), true)
			}
		}
	}
	if a.Accounts.CodexHomes != "" {
		entries, _ := a.Files.ReadDir(a.Accounts.CodexHomes)
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), signInDirPrefix) {
				_ = a.Files.RemoveAll(filepath.Join(a.Accounts.CodexHomes, e.Name()))
			}
		}
	}
}

func ForgetKeychainItem(progs Programs, service string) error {
	err := progs.Command(context.Background(), "security", "delete-generic-password", "-s", service).Run()
	if exited(err) {
		return nil
	}
	return err
}

func (a *App) heldKey(ctx context.Context, acc core.Account, h heldSignIn) (secrets.Value, error) {
	if h.AccessToken == "" {
		return secrets.Value{}, analytics.WrapFailure(signInMissing("bento holds no sign-in for it"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.BentoSignInMissing++ })
	}
	now := a.clock()
	if exp := h.expires(); !exp.IsZero() && exp.Sub(now) < renewBefore && h.RefreshToken != "" && a.renewDue(acc.ID, now) {
		renewed, err := a.renewHeld(ctx, acc, h)
		if err == nil {
			if err := a.keepHeld(acc.ID, renewed); err != nil {
				return secrets.Value{}, err
			}
			h = renewed
		} else if !now.Before(exp) {
			return secrets.Value{}, analytics.WrapFailure(signInMissing("its sign-in ran out and couldn't be renewed ("+firstLine(err.Error())+")"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInExpired++ })
		}
	}
	if exp := h.expires(); !exp.IsZero() && !now.Before(exp) {
		return secrets.Value{}, analytics.WrapFailure(signInMissing("its sign-in ran out"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInExpired++ })
	}
	return secrets.NewValue(h.AccessToken), nil
}

func (a *App) renewDue(id core.ID, now time.Time) bool {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if last, ok := a.keys.heldRenew[id]; ok && now.Sub(last) < renewEvery {
		return false
	}
	if a.keys.heldRenew == nil {
		a.keys.heldRenew = map[core.ID]time.Time{}
	}
	a.keys.heldRenew[id] = now
	return true
}

func (a *App) renewHeld(ctx context.Context, acc core.Account, h heldSignIn) (heldSignIn, error) {
	dir, err := a.Files.MkdirTemp(a.signInRoot(), signInDirPrefix)
	if err != nil {
		return heldSignIn{}, err
	}
	defer a.removeSignInDir(dir, true)
	got := make(chan tapResult, 1)
	t := &signInTap{account: acc, want: h.AccountUUID, renew: true, done: func(res tapResult) {
		select {
		case got <- res:
		default:
		}
	}}
	binding := core.ID("renew-" + string(acc.ID))
	https, err := a.bindTap(binding, t)
	if err != nil {
		return heldSignIn{}, err
	}
	defer a.unbindTap(binding)
	cmd := a.programs().Command(ctx, a.signInProgram(core.AgentClaude), "auth", "login")
	env := withoutVars(a.Files.Environ(), "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL",
		"CLAUDE_CONFIG_DIR", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy")
	env = append(env, a.ExtraEnv...)
	env = append(env, "CLAUDE_CONFIG_DIR="+dir, "CLAUDE_CODE_OAUTH_REFRESH_TOKEN="+h.RefreshToken, "CLAUDE_CODE_OAUTH_SCOPES="+strings.Join(h.Scopes, " "))
	cmd.Env, cmd.Dir, cmd.Stdin = append(env, https...), dir, nil
	cmd.WaitDelay = 2 * time.Second
	out, runErr := cmd.CombinedOutput()
	var res tapResult
	select {
	case res = <-got:
	default:
		why := firstLine(strings.ReplaceAll(string(out), h.RefreshToken, "••••"))
		if why == "" && runErr != nil {
			why = runErr.Error()
		}
		return heldSignIn{}, errors.New("Claude Code couldn't renew " + acc.Name + "'s sign-in: " + firstNonEmpty(why, "no token answer came"))
	}
	switch {
	case res.unread != "" && (res.held.AccessToken == "" || res.held.RefreshToken == ""):
		return heldSignIn{}, errors.New("bento couldn't read the renewed sign-in: " + res.unread)
	case res.unread != "":
		if res.held.ExpiresAt == 0 {
			res.held.ExpiresAt = a.clock().Add(renewBefore + renewEvery).UnixMilli()
		}
	case res.other:
		return heldSignIn{}, errors.New("the renewal came back as another account")
	}
	n := res.held
	n.Email = firstNonEmpty(n.Email, h.Email)
	n.OrgName = firstNonEmpty(n.OrgName, h.OrgName)
	if len(n.Scopes) == 0 {
		n.Scopes = h.Scopes
	}
	return n, nil
}
